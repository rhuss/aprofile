package launch

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/profile"
)

// This file serves the commands that change a profile's folder_launch files by
// other means than the planner: copy reads source settings without aprofile's
// placements (WithoutPlacements) and writes the target under its lock
// (UpdateRecord), settings pull merges the default setup's settings and places
// the launch entries again under one lock (EditApply, RefreshOriginals).

// EditApply runs edit, which writes the profile's folder_launch files by other
// means than the planner (settings pull merges the default setup's settings into
// them) and may update the record loaded for it (RefreshOriginals), saves that
// record, and places the launch entries again as ApplyWith does, all under one
// hold of the per-profile lock: a concurrent sync never plans against files of
// one state and a record of another (spec 006 FR-010). An error from edit
// returns before anything is saved or placed. edit must not call ApplyWith,
// UpdateRecord, Move, Delete or EditApply for the same record: the lock is not
// reentrant.
func EditApply(p *profile.Profile, def *harness.Definition, configDir, recPath string, hookEnv []harness.EnvVar, edit func(rec *Record) error) (Result, error) {
	lock, err := lockRecord(recPath)
	if err != nil {
		return Result{}, err
	}
	defer lock.Close()
	rec, err := Load(recPath)
	if err != nil {
		return Result{}, err
	}
	if err := edit(&rec); err != nil {
		return Result{}, err
	}
	if _, err := rec.Save(recPath); err != nil {
		return Result{}, fmt.Errorf("save launch record: %w", err)
	}
	return applyLocked(p, def, configDir, recPath, rec, hookEnv)
}

// RefreshOriginals updates the recovery data of rec's feature entries whose value
// another writer changed between before and after (the files as read before and
// after it wrote): the value now in the file becomes what a disable restores, and
// a value the writer removed leaves nothing to restore (spec 006 SC-002). An
// entry whose value the writer left unchanged keeps its snapshot, and entries
// that are not feature entries never get one.
func RefreshOriginals(rec *Record, def *harness.Definition, before, after Doc) error {
	featLocs := featureLocationSet(def)
	for i, e := range rec.Entries {
		if !featLocs[e.File+"#"+e.Location] && !e.HasOriginal() {
			continue
		}
		was, wasSet, err := originalAt(before.Files[e.File], e.File, e.Location)
		if err != nil {
			return err
		}
		now, nowSet, err := originalAt(after.Files[e.File], e.File, e.Location)
		if err != nil {
			return err
		}
		if wasSet == nowSet && was == now {
			continue
		}
		rec.Entries[i].Original = now
	}
	return nil
}

// originalAt returns the value at a location of a parsed file in the encoding an
// entry's Original uses (raw JSON, or a TOML value document), and whether the
// location is set. An absent file sets nothing.
func originalAt(fd FileDoc, file, loc string) (string, bool, error) {
	if !fd.Exists {
		return "", false, nil
	}
	if fd.Err != nil {
		return "", false, fmt.Errorf("%s: cannot read the value at %s: %v", file, loc, fd.Err)
	}
	switch harness.FormatOf(file) {
	case harness.FormatTOML:
		v, ok := getTOMLPath(fd.TOML, strings.Split(loc, "."))
		if !ok {
			return "", false, nil
		}
		enc, err := encodeTOMLSubtree(v)
		if err != nil {
			return "", false, fmt.Errorf("%s: cannot encode the value at %s: %v", file, loc, err)
		}
		return enc, true, nil
	case harness.FormatJSON:
	default:
		return "", false, fmt.Errorf("%s: cannot read the value at %s: %v", file, loc, errUnknownFormat)
	}
	top := fd.JSON
	obj, name, nested := strings.Cut(loc, ".")
	if nested {
		raw, ok := top[obj]
		if !ok {
			return "", false, nil
		}
		sub, err := layer.DecodeJSONObject(raw)
		if err != nil {
			return "", false, nil // not an object: nothing set at the location
		}
		top, loc = sub, name
	}
	raw, ok := top[loc]
	if !ok {
		return "", false, nil
	}
	return string(bytes.TrimSpace(raw)), true, nil
}

// WithoutPlacements returns the content the files the record lists have with
// every entry aprofile placed removed and every value a placed entry replaced
// restored, as disabling everything and syncing would leave them, without
// writing anything (copy reads source settings this way, spec 006 FR-010). def
// names the feature locations, so their entries are removed as a disable removes
// them. A file that needs no change, does not exist or is linked is not in the
// map.
func WithoutPlacements(def *harness.Definition, doc Doc, rec Record) (map[string][]byte, error) {
	if err := rec.validatePaths(); err != nil {
		return nil, err
	}
	rec = rec.migrated()
	var files []string
	seen := map[string]bool{}
	for _, e := range rec.Entries {
		if !seen[e.File] {
			seen[e.File] = true
			files = append(files, e.File)
		}
	}
	sort.Strings(files)
	res := Result{NewRecord: Record{FormatVersion: RecordFormatVersion}}
	fl := &harness.FolderLaunch{}
	featLocs := featureLocationSet(def)
	for _, f := range files {
		fd := doc.Files[f]
		if !fd.Exists || fd.Linked {
			continue
		}
		if fd.Err != nil {
			return nil, fmt.Errorf("%s: cannot remove aprofile's launch entries: %v", f, fd.Err)
		}
		var err error
		switch harness.FormatOf(f) {
		case harness.FormatTOML:
			err = planTOML(&res, fl, f, fd, rec, desired{}, false, featLocs, nil)
		case harness.FormatJSON:
			err = planJSON(&res, nil, fl, f, fd, rec, desired{}, false, false, nil, nil)
		default:
			err = fmt.Errorf("%s: cannot remove aprofile's launch entries: %v", f, errUnknownFormat)
		}
		if err != nil {
			return nil, err
		}
	}
	return res.Writes(), nil
}
