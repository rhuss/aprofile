// Package launch decides which carrier supplies each launch setting of a profile
// (the profile folder or the wrapper) and places the folder-carried ones into the
// harness's own files (feature 004, specs/004-corgi-integration). sync, its dry
// run, show, doctor, list, edit and settings pull all use the one planner here, so
// they cannot drift; the wrapper renderer takes the same Decide result, so a
// setting is never carried twice or not at all.
//
// Every harness difference is definition data (Constitution Principle I): the
// folder locations come from folder_launch, the key command form is a named form
// (shell, provider-auth). No value of a key is ever written or printed
// (Principle IV): key commands hold a path or a variable name only.
package launch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/profile"
)

// Doc is the parsed content of the files the definition's folder_launch names,
// read once.
type Doc struct {
	Files map[string]FileDoc // keyed by profile-relative file name
}

// FileDoc is one parsed folder_launch file.
type FileDoc struct {
	// Exists is true when the file exists (through a link, too).
	Exists bool
	// Linked is true when the file, or a directory on its path below the config dir,
	// is a link (into the default setup): aprofile never writes through it.
	Linked bool
	// LinkedAt is the directory on that path which is the link, relative to the
	// config dir ("" when the file itself is one, or nothing is).
	LinkedAt string
	JSON     map[string]json.RawMessage // settings.json-style files
	TOML     map[string]any             // config.toml-style files
	Err      error                      // parse error, reported with file and key
	// Mode is the file's permission bits (0 when absent).
	Mode os.FileMode
}

// ParseFileDoc parses file content as the file's format (JSON object or TOML) into
// an existing, unlinked FileDoc. An empty document parses to an empty object.
// A file of any other format (harness.FormatOf) is not parsed: its Err says so.
func ParseFileDoc(file string, data []byte) FileDoc {
	fd := FileDoc{Exists: true}
	switch harness.FormatOf(file) {
	case harness.FormatTOML:
		fd.TOML = map[string]any{}
		if len(bytes.TrimSpace(data)) > 0 {
			if err := toml.Unmarshal(data, &fd.TOML); err != nil {
				fd.Err = fmt.Errorf("not valid TOML: %w", err)
				fd.TOML = nil
			}
		}
	case harness.FormatJSON:
		m, err := layer.DecodeJSONObject(data)
		if err != nil {
			fd.Err = fmt.Errorf("not a valid JSON object: %w", err)
			return fd
		}
		fd.JSON = m
	default:
		fd.Err = errUnknownFormat
	}
	return fd
}

// errUnknownFormat is the error of a folder_launch file that is neither JSON nor
// TOML by its extension; the loader rejects such a definition, so only a record
// entry left from an older definition can name one.
var errUnknownFormat = errors.New("not a .json or .toml file; launch settings are placed only in JSON and TOML files")

// leakingDir returns the directory above the file that is a leaking link of the
// profile (spec 010), or "". Nothing is placed, removed or reported in such a file:
// the link is reported as a whole.
func (fd FileDoc) leakingDir(p *profile.Profile, def *harness.Definition) string {
	if fd.LinkedAt == "" || !layer.HistoryOf(p).Leaks(def, fd.LinkedAt, "") {
		return ""
	}
	return fd.LinkedAt
}

// Project returns the document with each file that does not exist, is not linked
// and was read without error replaced by the content projected gives it
// (ok=true), parsed as its format. A dry run plans the launch entries and renders
// the wrapper from it, so both see the files its own preparation steps would
// create (spec 004 FR-021). repaired are the directories whose leaking link those
// steps replace (layer.RepairedDirs): a file below one is missing afterwards. With a
// nil projected and nothing repaired the document is returned as it is.
func (d Doc) Project(projected func(file string) ([]byte, bool), repaired []string) Doc {
	if projected == nil && len(repaired) == 0 {
		return d
	}
	out := Doc{Files: make(map[string]FileDoc, len(d.Files))}
	for f, fd := range d.Files {
		if slices.ContainsFunc(repaired, func(dir string) bool { return layer.Below(f, dir) }) {
			fd = FileDoc{}
		}
		if projected != nil && !fd.Exists && !fd.Linked && fd.Err == nil {
			if data, ok := projected(f); ok {
				fd = ParseFileDoc(f, data)
			}
		}
		out.Files[f] = fd
	}
	return out
}

// files returns the profile-relative files fl names, de-duplicated, in a fixed
// order (env file first), plus the files the definition's feature placement
// rules name (spec 006). fl is the definition's folder_launch, or the empty one
// the planner uses when an override removed it.
func files(fl *harness.FolderLaunch, def *harness.Definition) []string {
	var out []string
	seen := map[string]bool{}
	add := func(f string) {
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	if fl != nil {
		if fl.Env != "" {
			add(fl.EnvFile())
		}
		if kc := fl.KeyCommand; kc != nil {
			add(kc.File())
		}
	}
	for _, f := range featureFiles(def) {
		add(f)
	}
	return out
}

// ReadDoc reads each folder_launch file of the definition once from configDir and
// records whether it exists, whether it is linked, and a parse error.
func ReadDoc(def *harness.Definition, configDir string) Doc {
	doc := Doc{Files: map[string]FileDoc{}}
	for _, f := range files(def.FolderLaunch, def) {
		doc.Files[f] = readFileDoc(configDir, f)
	}
	return doc
}

// ReadDocFor is ReadDoc plus every file the record lists, so entries placed at a
// location the definition no longer names (a harnesses.d override removed or moved
// it) are read and can be removed (FR-005). A recorded path that is not a plain
// relative path inside the profile dir is skipped (the record lives on disk).
func ReadDocFor(def *harness.Definition, configDir string, rec Record) Doc {
	doc := ReadDoc(def, configDir)
	for _, e := range rec.Entries {
		if _, ok := doc.Files[e.File]; ok || !relPathSafe(e.File) {
			continue
		}
		doc.Files[e.File] = readFileDoc(configDir, e.File)
	}
	return doc
}

// relPathSafe reports whether file is a relative path with no empty, "." or ".."
// segment.
func relPathSafe(file string) bool {
	if file == "" || filepath.IsAbs(file) {
		return false
	}
	for _, seg := range strings.Split(filepath.ToSlash(file), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func readFileDoc(configDir, file string) FileDoc {
	path := filepath.Join(configDir, filepath.FromSlash(file))
	linkedAt, _, linked := layer.FirstLink(configDir, file)
	if !linked {
		lfi, err := os.Lstat(path)
		linked = err == nil && lfi.Mode()&os.ModeSymlink != 0
	}
	fi, err := os.Stat(path)
	if err != nil {
		fd := FileDoc{Linked: linked, LinkedAt: linkedAt}
		if !errors.Is(err, os.ErrNotExist) {
			fd.Err = err
		}
		return fd
	}
	if !fi.Mode().IsRegular() {
		return FileDoc{Exists: true, Linked: linked, LinkedAt: linkedAt, Err: fmt.Errorf("not a regular file")}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return FileDoc{Exists: true, Linked: linked, LinkedAt: linkedAt, Err: err}
	}
	fd := ParseFileDoc(file, data)
	fd.Linked, fd.LinkedAt = linked, linkedAt
	fd.Mode = fi.Mode().Perm()
	return fd
}
