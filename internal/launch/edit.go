package launch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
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
// the launch entries again under one lock (PullViews, EditApply, SetOriginals).

// EditApply runs edit, which writes the profile's folder_launch files by other
// means than the planner (settings pull merges the default setup's settings into
// them) and may update the record loaded for it (SetOriginals), saves that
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

// Views are the two documents a settings pull compares (spec 010 FR-012): one JSON
// settings file of the profile and of the default setup, without the entries aprofile
// placed.
type Views struct {
	// Profile is the profile's file as the user has it: without the recorded entries,
	// with the values the feature entries replaced.
	Profile []byte
	// Default is the default setup's file without the locations at which the profile's
	// own launch entries win: its values there never apply.
	Default []byte

	placed map[string]json.RawMessage // the entries Restore puts back, by location
}

// PullViews returns the views of file. wanted is the record the launch planner would
// write now (Result.NewRecord): an entry of rec it no longer lists belongs to a
// setting the profile has dropped, so it is taken out of the profile's view as the
// next sync would, but neither hides the default setup's value nor is put back. A
// feature entry is never hidden: its previous value, or the absence of one, is what
// the pull compares (FR-014). An env object that only held placed entries is dropped
// with them, unless the default setup has an empty one on purpose.
func PullViews(def *harness.Definition, file string, profileDoc, defaultDoc []byte, rec, wanted Record) (Views, error) {
	prof, err := layer.DecodeJSONObject(profileDoc)
	if err != nil {
		return Views{}, fmt.Errorf("profile settings are not a valid JSON object: %w", err)
	}
	dflt, err := layer.DecodeJSONObject(defaultDoc)
	if err != nil {
		return Views{}, fmt.Errorf("default setup settings are not a valid JSON object: %w", err)
	}
	v := Views{placed: map[string]json.RawMessage{}}
	featLocs := featureLocationSet(def)
	var emptied []string // objects of the profile that only held placed entries
	for _, e := range recordIn(rec.migrated(), file) {
		if !isFeatureEntry(featLocs, e) && wanted.Has(file, e.Location) {
			if raw, ok := jsonAt(prof, e.Location); ok {
				v.placed[e.Location] = raw
			}
			if obj := deleteJSONAt(dflt, e.Location); obj != "" {
				delete(dflt, obj)
			}
		}
		if e.HasOriginal() {
			if err := setJSONAt(prof, e.Location, json.RawMessage(e.Original)); err != nil {
				return Views{}, err
			}
		} else if obj := deleteJSONAt(prof, e.Location); obj != "" {
			emptied = append(emptied, obj)
		}
	}
	for _, obj := range emptied {
		if _, has := dflt[obj]; !has && emptyJSONObject(prof[obj]) {
			delete(prof, obj)
		}
	}
	if v.Profile, err = layer.EncodeJSON(prof); err != nil {
		return Views{}, err
	}
	v.Default, err = layer.EncodeJSON(dflt)
	return v, err
}

// Restore puts the profile's own launch entries, with the values they have in its
// file, into the result of a merge or replace on the views, so the written file never
// lacks them. Feature entries are left to the placement after the pull, which records
// the value found there first (SetOriginals).
func (v Views) Restore(result []byte) ([]byte, error) {
	if len(v.placed) == 0 {
		return result, nil
	}
	top, err := layer.DecodeJSONObject(result)
	if err != nil {
		return nil, err
	}
	for loc, raw := range v.placed {
		if err := setJSONAt(top, loc, raw); err != nil {
			return nil, err
		}
	}
	return layer.EncodeJSON(top)
}

// SetOriginals updates rec after a pull wrote files (profile-relative files or
// directories). The value now in a file at a feature entry's location, or its
// absence, becomes what a disable restores (spec 006 SC-002, spec 010 FR-014); this
// runs before the entries are placed again. An entry of a written file that wanted
// does not list is forgotten: the pull took it out of the file, and what is at its
// location now is the user's.
func SetOriginals(rec *Record, def *harness.Definition, configDir string, wanted Record, files []string) error {
	featLocs := featureLocationSet(def)
	doc := ReadDocFor(def, configDir, *rec)
	var kept []Entry
	for _, e := range rec.Entries {
		if slices.ContainsFunc(files, func(f string) bool { return e.File == f || layer.Below(e.File, f) }) {
			if !wanted.Has(e.File, e.Location) {
				continue
			}
			if isFeatureEntry(featLocs, e) {
				now, _, err := originalAt(doc.Files[e.File], e.File, e.Location)
				if err != nil {
					return err
				}
				e.Original = now
			}
		}
		kept = append(kept, e)
	}
	rec.Entries = kept
	return nil
}

// isFeatureEntry reports whether a recorded entry was placed for a feature.
func isFeatureEntry(featLocs map[string]bool, e Entry) bool {
	return featLocs[e.File+"#"+e.Location] || e.HasOriginal()
}

// jsonAt returns the value at a location ("<object>.<name>" or a top-level key).
func jsonAt(top map[string]json.RawMessage, loc string) (json.RawMessage, bool) {
	if obj, name, nested := strings.Cut(loc, "."); nested {
		sub, err := layer.DecodeJSONObject(top[obj])
		if err != nil {
			return nil, false
		}
		top, loc = sub, name
	}
	raw, ok := top[loc]
	return raw, ok
}

// setJSONAt sets the value at a location, creating its object.
func setJSONAt(top map[string]json.RawMessage, loc string, raw json.RawMessage) error {
	obj, name, nested := strings.Cut(loc, ".")
	if !nested {
		top[loc] = raw
		return nil
	}
	sub, err := layer.DecodeJSONObject(top[obj])
	if err != nil {
		return fmt.Errorf("%s is not an object, so %s cannot be set in it", obj, loc)
	}
	sub[name] = raw
	top[obj], err = layer.EncodeJSONCompact(sub)
	return err
}

// deleteJSONAt removes the value at a location. It returns the name of the object
// that held it when the object is empty afterwards, otherwise "".
func deleteJSONAt(top map[string]json.RawMessage, loc string) (emptied string) {
	obj, name, nested := strings.Cut(loc, ".")
	if !nested {
		delete(top, loc)
		return ""
	}
	sub, err := layer.DecodeJSONObject(top[obj])
	if err != nil {
		return ""
	}
	if _, has := sub[name]; !has {
		return ""
	}
	delete(sub, name)
	enc, err := layer.EncodeJSONCompact(sub)
	if err != nil {
		return ""
	}
	top[obj] = enc
	if len(sub) == 0 {
		return obj
	}
	return ""
}

func emptyJSONObject(raw json.RawMessage) bool {
	m, err := layer.DecodeJSONObject(raw)
	return err == nil && len(m) == 0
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
