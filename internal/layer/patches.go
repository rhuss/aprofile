package layer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/rhuss/aprofile/internal/harness"
)

// Config patches (FR-019, T071) are the definition's merge-only writes into
// structured files of a profile config dir. A patch sets the keys it names, merging
// nested maps key by key, and leaves every other key of the file as it was. It never
// removes a key, never creates an absent file, never writes through a link (a linked
// entry belongs to the default setup, which sync never modifies, Principle II), and
// writes a file only when its content changes, keeping the file's mode. JSON files
// keep untouched values byte for byte (key order and indentation are normalized when
// the file is rewritten); TOML files are re-encoded, so comments are lost on the
// first write that changes the file.

// PatchOutcome is the result of one config patch.
type PatchOutcome struct {
	// File is the profile-relative path the patch targets.
	File string
	// Keys lists the dotted key paths whose value the patch set; empty when the
	// file already held every patched value.
	Keys []string
	// Changed is true when the file was written (or, in a dry run, would be).
	Changed bool
	// Skipped says why the patch was not applied: the file is absent or a link.
	Skipped string
	// Err is set when the file could not be read, parsed or written; the file is
	// then left as it was.
	Err error
}

// patchDoc is one target file, loaded once and shared by every patch naming it.
type patchDoc struct {
	path   string
	toml   bool
	mode   os.FileMode
	orig   []byte
	json   map[string]json.RawMessage
	tomlM  map[string]any
	err    error
	skip   string
	result []int // indexes of the outcomes for this file
}

// ApplyConfigPatches applies the definition's config_patches to the profile config
// dir in declaration order and returns one outcome per patch. With dryRun nothing is
// written; the outcomes say what would change. Patches of the same file are merged
// in memory and the file is written at most once; a set of patches whose net effect
// leaves the file as it was reports no change.
func ApplyConfigPatches(def *harness.Definition, configDir string, dryRun bool) []PatchOutcome {
	return ApplyConfigPatchesWith(def, configDir, PatchOptions{DryRun: dryRun})
}

// PatchOptions adjusts ApplyConfigPatchesWith.
type PatchOptions struct {
	// DryRun writes nothing; the outcomes say what would change.
	DryRun bool
	// Repaired, under DryRun, are the directories whose leaking link the preparation
	// of the same run replaces (RepairedDirs): a file below one has the content
	// Projected gives it, or does not exist.
	Repaired  []string
	Projected func(file string) ([]byte, bool)
}

// ApplyConfigPatchesWith is ApplyConfigPatches with options.
func ApplyConfigPatchesWith(def *harness.Definition, configDir string, opts PatchOptions) []PatchOutcome {
	if len(def.ConfigPatches) == 0 {
		return nil
	}
	out := make([]PatchOutcome, len(def.ConfigPatches))
	docs := map[string]*patchDoc{}
	var order []string
	for i, cp := range def.ConfigPatches {
		out[i].File = cp.File
		doc, ok := docs[cp.File]
		if !ok {
			doc = opts.load(configDir, cp.File)
			docs[cp.File] = doc
			order = append(order, cp.File)
		}
		doc.result = append(doc.result, i)
		if doc.skip != "" || doc.err != nil {
			continue
		}
		var keys []string
		var err error
		if doc.toml {
			keys, err = mergeTOML(doc.tomlM, cp.Merge, "")
		} else {
			keys, err = mergeJSONObject(doc.json, cp.Merge, "")
		}
		if err != nil {
			out[i].Err = fmt.Errorf("config patch %s: %w", cp.File, err)
			continue
		}
		sort.Strings(keys)
		out[i].Keys = keys
	}

	for _, file := range order {
		doc := docs[file]
		if doc.skip != "" || doc.err != nil {
			for _, i := range doc.result {
				out[i].Skipped, out[i].Err = doc.skip, doc.err
			}
			continue
		}
		data, changed, err := doc.encode()
		if err == nil && changed && !opts.DryRun {
			err = WriteFileGuarded(configDir, doc.path, data, doc.mode)
		}
		for _, i := range doc.result {
			switch {
			case err != nil:
				out[i].Keys, out[i].Err = nil, fmt.Errorf("config patch %s: %w", file, err)
			case !changed:
				out[i].Keys = nil
			default:
				out[i].Changed = len(out[i].Keys) > 0
			}
		}
	}
	return out
}

// load is loadPatchDoc, following the repairs a dry run plans.
func (o PatchOptions) load(configDir, file string) *patchDoc {
	for _, dir := range o.Repaired {
		if !Below(file, dir) {
			continue
		}
		doc := &patchDoc{toml: strings.EqualFold(filepath.Ext(file), ".toml"), skip: patchFileMissing}
		if o.Projected != nil {
			if data, ok := o.Projected(file); ok {
				doc.orig, doc.skip = data, ""
				doc.parse(file)
			}
		}
		return doc
	}
	return loadPatchDoc(configDir, file)
}

// patchFileMissing is why a patch of an absent file is skipped.
const patchFileMissing = "the file does not exist (patches merge into existing files only)"

// loadPatchDoc reads and parses a patch target, or records why it is skipped.
func loadPatchDoc(configDir, file string) *patchDoc {
	doc := &patchDoc{path: filepath.Join(configDir, filepath.FromSlash(file)),
		toml: strings.EqualFold(filepath.Ext(file), ".toml")}
	// Walk the path below the config dir: a link anywhere on it points outside the
	// profile (a shared entry), so the patch is skipped rather than written through.
	cur := configDir
	for _, seg := range strings.Split(filepath.ToSlash(file), "/") {
		cur = filepath.Join(cur, seg)
		fi, err := os.Lstat(cur)
		switch {
		case errors.Is(err, os.ErrNotExist):
			doc.skip = patchFileMissing
			return doc
		case err != nil:
			doc.err = fmt.Errorf("config patch %s: %w", file, err)
			return doc
		case fi.Mode()&os.ModeSymlink != 0:
			doc.skip = "it is a link into the default setup, which sync never modifies"
			return doc
		}
	}
	fi, err := os.Stat(doc.path)
	if err == nil && !fi.Mode().IsRegular() {
		err = fmt.Errorf("not a regular file")
	}
	if err != nil {
		doc.err = fmt.Errorf("config patch %s: %w", file, err)
		return doc
	}
	doc.mode = fi.Mode().Perm()
	if doc.orig, err = os.ReadFile(doc.path); err != nil {
		doc.err = fmt.Errorf("config patch %s: %w", file, err)
		return doc
	}
	doc.parse(file)
	return doc
}

// parse decodes the document's original content as its format.
func (d *patchDoc) parse(file string) {
	if d.toml {
		d.tomlM = map[string]any{}
		if len(bytes.TrimSpace(d.orig)) > 0 {
			if err := toml.Unmarshal(d.orig, &d.tomlM); err != nil {
				d.err = fmt.Errorf("config patch %s: not valid TOML, left unchanged: %w", file, err)
			}
		}
		return
	}
	var err error
	if d.json, err = DecodeJSONObject(d.orig); err != nil {
		d.err = fmt.Errorf("config patch %s: not a valid JSON object, left unchanged: %w", file, err)
	}
}

// PatchContent returns data, the content of the profile-relative file, with
// the definition's config patches of that file merged in, as
// ApplyConfigPatches writes them. A real sync creates a missing file first and
// then patches it, so sync --dry-run passes the content its preparation would
// create (ProjectedContent) through it before the launch planner and the
// wrapper renderer read it (spec 004 FR-021). Content that does not parse, or
// patches that leave it as it was, return data unchanged; a patch that fails
// is merged as far as ApplyConfigPatches merges it.
func PatchContent(def *harness.Definition, file string, data []byte) []byte {
	file = filepath.ToSlash(file)
	doc := &patchDoc{toml: strings.EqualFold(filepath.Ext(file), ".toml"), orig: data}
	patched := false
	for _, cp := range def.ConfigPatches {
		if filepath.ToSlash(cp.File) != file {
			continue
		}
		if !patched {
			if doc.parse(file); doc.err != nil {
				return data
			}
			patched = true
		}
		if doc.toml {
			_, _ = mergeTOML(doc.tomlM, cp.Merge, "")
		} else {
			_, _ = mergeJSONObject(doc.json, cp.Merge, "")
		}
	}
	if !patched {
		return data
	}
	out, changed, err := doc.encode()
	if err != nil || !changed {
		return data
	}
	return out
}

// encode renders the merged document and reports whether it differs semantically
// from the file's original content.
func (d *patchDoc) encode() ([]byte, bool, error) {
	if d.toml {
		var orig map[string]any
		if len(bytes.TrimSpace(d.orig)) > 0 {
			if err := toml.Unmarshal(d.orig, &orig); err != nil {
				return nil, false, err
			}
		}
		if tomlEqual(orig, d.tomlM) {
			return nil, false, nil
		}
		data, err := toml.Marshal(d.tomlM)
		return data, true, err
	}
	data, err := EncodeJSON(d.json)
	if err != nil {
		return nil, false, err
	}
	if len(bytes.TrimSpace(d.orig)) > 0 && canonicalJSONEqual(d.orig, data) {
		return nil, false, nil
	}
	return data, true, nil
}

// mergeJSONObject merges patch into dst in place and returns the dotted paths of
// the values it set. A patch map merges into an existing JSON object key by key;
// any other value replaces the key's value.
func mergeJSONObject(dst map[string]json.RawMessage, patch map[string]any, prefix string) ([]string, error) {
	var changed []string
	for _, k := range sortedPatchKeys(patch) {
		path := joinKey(prefix, k)
		pv := patch[k]
		if pm, ok := pv.(map[string]any); ok {
			if raw, exists := dst[k]; exists && isJSONObject(raw) {
				sub, err := DecodeJSONObject(raw)
				if err != nil {
					return nil, err
				}
				subChanged, err := mergeJSONObject(sub, pm, path)
				if err != nil {
					return nil, err
				}
				if len(subChanged) > 0 {
					enc, err := EncodeJSONCompact(sub)
					if err != nil {
						return nil, err
					}
					dst[k] = enc
					changed = append(changed, subChanged...)
				}
				continue
			}
		}
		enc, err := EncodeJSONCompact(pv)
		if err != nil {
			return nil, fmt.Errorf("key %s: %w", path, err)
		}
		if raw, exists := dst[k]; exists && canonicalJSONEqual(raw, enc) {
			continue
		}
		dst[k] = enc
		changed = append(changed, path)
	}
	return changed, nil
}

// mergeTOML is mergeJSONObject for a decoded TOML document.
func mergeTOML(dst map[string]any, patch map[string]any, prefix string) ([]string, error) {
	var changed []string
	for _, k := range sortedPatchKeys(patch) {
		path := joinKey(prefix, k)
		pv := patch[k]
		if pm, ok := pv.(map[string]any); ok {
			if sub, ok := dst[k].(map[string]any); ok {
				subChanged, err := mergeTOML(sub, pm, path)
				if err != nil {
					return nil, err
				}
				changed = append(changed, subChanged...)
				continue
			}
		}
		if cur, exists := dst[k]; exists && tomlEqual(cur, pv) {
			continue
		}
		dst[k] = deepCopyPatch(pv) // never alias the definition's data
		changed = append(changed, path)
	}
	return changed, nil
}

// deepCopyPatch copies the maps and lists of a patch value.
func deepCopyPatch(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, e := range t {
			m[k] = deepCopyPatch(e)
		}
		return m
	case []any:
		l := make([]any, len(t))
		for i, e := range t {
			l[i] = deepCopyPatch(e)
		}
		return l
	}
	return v
}

func isJSONObject(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && t[0] == '{'
}

// canonicalJSONEqual compares two JSON documents ignoring whitespace and key order,
// keeping numbers exact (no float conversion).
func canonicalJSONEqual(a, b []byte) bool {
	ca, err1 := canonicalJSON(a)
	cb, err2 := canonicalJSON(b)
	if err1 != nil || err2 != nil {
		return bytes.Equal(a, b)
	}
	return bytes.Equal(ca, cb)
}

func canonicalJSON(data []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// tomlEqual compares two TOML values by their encoding, so an int from the
// definition equals the int64 a decoded file holds.
func tomlEqual(a, b any) bool {
	ea, err1 := toml.Marshal(map[string]any{"v": a})
	eb, err2 := toml.Marshal(map[string]any{"v": b})
	return err1 == nil && err2 == nil && bytes.Equal(ea, eb)
}

func sortedPatchKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func joinKey(prefix, k string) string {
	if prefix == "" {
		return k
	}
	return prefix + "." + k
}
