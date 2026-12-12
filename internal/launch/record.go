package launch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/layer"
)

// RecordFormatVersion is the managed-launch record schema version.
const RecordFormatVersion = 1

// Record lists the launch entries aprofile placed into one profile's harness files
// (feature 004, research R6, data-model.md "Launch record"). It lives at
// <data>/aprofile/managed-launch/<harness>/<name>.json, never inside the harness's
// files (FR-004). It holds locations, replaced keys and replaced originals only,
// never the value of a placed entry (Principle IV). Recovery snapshots can contain private user
// settings, including exporter credentials, and must remain private on disk.
type Record struct {
	FormatVersion int     `json:"format_version"`
	Entries       []Entry `json:"entries"`
}

// Entry is one placed entry: a profile-relative file and the location inside it
// (env.<NAME>, apiKeyHelper, model_providers.<p>.auth, otel.exporter). The same
// type names unplaced entries in reports.
type Entry struct {
	File     string `json:"file"`
	Location string `json:"location"`
	// Replaced holds, for a provider-auth block, the keys it replaced with their
	// original raw TOML value (env_key = "\"OPENAI_API_KEY\"").
	Replaced map[string]string `json:"replaced,omitempty"`
	// Original holds, for a feature entry that replaced a hand-written value, that
	// whole value, restored when the feature is disabled (spec 006 SC-002): raw JSON
	// for a JSON file ("console", null, ""), a TOML document `value = ...` for a
	// TOML file (encodeTOMLSubtree), so a nested table round-trips. It is "" when
	// the entry replaced nothing; a captured value is never "" in either encoding.
	Original string `json:"original,omitempty"`
}

// HasOriginal reports whether the entry replaced a hand-written value it
// restores on removal (Original).
func (e Entry) HasOriginal() bool { return e.Original != "" }

// legacyOriginalKey is the Replaced key under which records written before
// Original existed kept a feature entry's whole original value.
const legacyOriginalKey = ""

// migrated returns the entry with a whole original kept under the legacy empty
// Replaced key moved to Original, so records written by earlier versions keep
// restoring what their feature entries replaced.
func (e Entry) migrated() Entry {
	old, has := e.Replaced[legacyOriginalKey]
	if !has {
		return e
	}
	if e.Original == "" {
		e.Original = old
	}
	rest := make(map[string]string, len(e.Replaced))
	for k, v := range e.Replaced {
		if k != legacyOriginalKey {
			rest[k] = v
		}
	}
	if len(rest) == 0 {
		rest = nil
	}
	e.Replaced = rest
	return e
}

// migrated returns the record with every entry migrated (Entry.migrated). It
// never changes the receiver's entries.
func (r Record) migrated() Record {
	out := Record{FormatVersion: r.FormatVersion}
	if r.Entries != nil {
		out.Entries = make([]Entry, len(r.Entries))
		for i, e := range r.Entries {
			out.Entries[i] = e.migrated()
		}
	}
	return out
}

// Has reports whether the record lists file#location.
func (r Record) Has(file, location string) bool {
	_, ok := r.find(file, location)
	return ok
}

// Get returns the entry for file#location.
func (r Record) Get(file, location string) (Entry, bool) {
	if i, ok := r.find(file, location); ok {
		return r.Entries[i], true
	}
	return Entry{}, false
}

func (r Record) find(file, location string) (int, bool) {
	for i, e := range r.Entries {
		if e.File == file && e.Location == location {
			return i, true
		}
	}
	return -1, false
}

// sorted returns a copy of the record with entries in a deterministic order.
func (r Record) sorted() Record {
	out := Record{FormatVersion: RecordFormatVersion, Entries: append([]Entry(nil), r.Entries...)}
	sort.SliceStable(out.Entries, func(i, j int) bool {
		if out.Entries[i].File != out.Entries[j].File {
			return out.Entries[i].File < out.Entries[j].File
		}
		return out.Entries[i].Location < out.Entries[j].Location
	})
	return out
}

// Load reads a record; a missing file is an empty record.
func Load(path string) (Record, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Record{FormatVersion: RecordFormatVersion}, nil
		}
		return Record{}, fmt.Errorf("read managed launch record %s: %w", path, err)
	}
	var r Record
	if err := json.Unmarshal(data, &r); err != nil {
		return Record{}, fmt.Errorf("parse managed launch record %s: %w", path, err)
	}
	if r.FormatVersion == 0 {
		r.FormatVersion = RecordFormatVersion
	}
	if err := r.validatePaths(); err != nil {
		return Record{}, fmt.Errorf("managed launch record %s: %w", path, err)
	}
	return r.migrated(), nil
}

func (r Record) validatePaths() error {
	for _, e := range r.Entries {
		if !relPathSafe(e.File) {
			return fmt.Errorf("unsafe managed launch record path %q", e.File)
		}
	}
	return nil
}

// Save writes the record atomically, or removes the file when the record is empty.
// It writes only when the content changed and repairs private permissions even
// when contents match. Callers updating settings must hold lockRecord across the
// full read/plan/Save transaction; Save alone cannot protect a stale snapshot.
func (r Record) Save(path string) (changed bool, err error) {
	if err := r.validatePaths(); err != nil {
		return false, err
	}
	if len(r.Entries) == 0 {
		if _, err := os.Stat(path); err != nil {
			if os.IsNotExist(err) {
				return false, nil
			}
			return false, err
		}
		return true, os.Remove(path)
	}
	data, err := json.MarshalIndent(r.sorted(), "", "  ")
	if err != nil {
		return false, err
	}
	data = append(data, '\n')
	if err := privateRecordDir(path); err != nil {
		return false, err
	}
	if existing, err := os.ReadFile(path); err == nil && string(existing) == string(data) {
		return false, privateMode(path, 0o600)
	}
	return true, config.WriteFileAtomic(path, data, 0o600)
}

// UpdateRecord runs update with the record loaded under the per-profile lock
// ApplyWith holds, then saves the record update leaves; an error from update
// saves nothing. update may also write the profile's folder_launch files by other means
// than the planner (copy writes copied settings and forgets the recovery data of
// what it replaced): keeping the lock across the writes and the record update is
// what keeps a concurrent sync from planning against files of one state and a
// record of another (spec 006 FR-010). A caller that must place launch entries
// afterwards uses EditApply. update must not call ApplyWith, EditApply, Move,
// Delete or UpdateRecord for the same record: the lock is not reentrant.
func UpdateRecord(path string, update func(*Record) error) error {
	lock, err := lockRecord(path)
	if err != nil {
		return err
	}
	defer lock.Close()
	rec, err := Load(path)
	if err != nil {
		return err
	}
	if err := update(&rec); err != nil {
		return err
	}
	_, err = rec.Save(path)
	return err
}

// Move renames a record (profile rename). A missing record is a no-op.
func Move(from, to string) error {
	paths := []string{filepath.Clean(from), filepath.Clean(to)}
	if paths[0] == paths[1] {
		return nil
	}
	sort.Strings(paths)
	first, err := lockRecord(paths[0])
	if err != nil {
		return err
	}
	defer first.Close()
	second, err := lockRecord(paths[1])
	if err != nil {
		return err
	}
	defer second.Close()
	if _, err := os.Stat(from); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := privateMode(from, 0o600); err != nil {
		return err
	}
	return os.Rename(from, to)
}

// Delete removes a record (remove --purge, share level change to all), serialized
// with ApplyWith. A missing record is a no-op.
func Delete(path string) error {
	lock, err := lockRecord(path)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Placed returns the record's entries as the layer package's PlacedKeys (file to
// locations), so share-level reports ignore them (feature 004, T024).
func (r Record) Placed() layer.PlacedKeys {
	out := layer.PlacedKeys{}
	for _, e := range r.Entries {
		out[e.File] = append(out[e.File], e.Location)
	}
	return out
}

// LoadPlaced is Load(path).Placed(), with an unreadable record giving none.
func LoadPlaced(path string) layer.PlacedKeys {
	rec, err := Load(path)
	if err != nil {
		return nil
	}
	return rec.Placed()
}
