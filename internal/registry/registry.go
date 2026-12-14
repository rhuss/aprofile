// Package registry writes the machine-readable registry other tools read to learn
// which profile a pane runs (FR-030). It is a public interface (Constitution V):
// breaking changes require a bumped FormatVersion. The registry carries only
// display and location fields, never secrets (FR-014, FR-028).
package registry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sort"

	"github.com/rhuss/aprofile/internal/config"
)

// FormatVersion is the registry schema version.
const FormatVersion = 1

// Registry is the top-level registry document.
type Registry struct {
	FormatVersion int     `json:"format_version"`
	Profiles      []Entry `json:"profiles"`
}

// Entry is one profile's registry record. No credentials, no references (FR-014).
type Entry struct {
	Harness  string `json:"harness"`
	Name     string `json:"name"`
	Label    string `json:"label"`
	Color    string `json:"color"`
	Icon     string `json:"icon"`
	AuthKind string `json:"auth_kind"`
	// Model is the profile's configured model from the profile store, "" when unset
	// (feature 004, FR-018). Never read from a harness file. Added additively at
	// format_version 1.
	Model       string `json:"model"`
	Primary     bool   `json:"primary"`
	ConfigDir   string `json:"config_dir"`
	WrapperPath string `json:"wrapper_path"`
	// Share is the profile's share level (feature 002, FR-019): all, content or
	// none. Added additively at format_version 1.
	Share string `json:"share"`
	// HistoryGroup is the profile's history group (feature 003, FR-024), empty for
	// an isolated profile. Added additively at format_version 1.
	HistoryGroup string `json:"history_group"`
	// ExportTo names the export targets the profile is marked for (spec 008,
	// FR-011), sorted with duplicates collapsed, empty when none. Added additively
	// at format_version 1.
	ExportTo []string `json:"export_to"`
	// Yolo is the profile's full-bypass setting (spec 007 FR-001, surfaced in the
	// registry by spec 008 FR-011). Added additively at format_version 1.
	Yolo bool `json:"yolo"`
	// Flavors are the profile's named launch variants as pull-readers list them
	// (spec 008 FR-011), each with its effective yolo. Sorted by name. Added
	// additively at format_version 1.
	Flavors []RegFlavor `json:"flavors"`
}

// RegFlavor is one flavor of a registry entry (spec 008, FR-011). Exported: the
// entry type is a public interface.
type RegFlavor struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Yolo  bool   `json:"yolo"`
}

// Equal reports whether two entries carry the same data. Spec 008's additive
// fields made Entry a struct with slices, so == no longer works; sync compares
// old and new entries to decide update against unchanged. slices.Equal holds
// nil and empty equal, so an entry read from a pre-008 registry (that lacks the
// fields) equals one written with empty marker, yolo and flavors.
func (e Entry) Equal(other Entry) bool {
	return e.Harness == other.Harness && e.Name == other.Name && e.Label == other.Label &&
		e.Color == other.Color && e.Icon == other.Icon && e.AuthKind == other.AuthKind &&
		e.Model == other.Model && e.Primary == other.Primary && e.ConfigDir == other.ConfigDir &&
		e.WrapperPath == other.WrapperPath && e.Share == other.Share &&
		e.HistoryGroup == other.HistoryGroup && e.Yolo == other.Yolo &&
		slices.Equal(e.ExportTo, other.ExportTo) && slices.Equal(e.Flavors, other.Flavors)
}

// Marshal renders the registry JSON deterministically: entries sorted by
// (harness, name) and no timestamps or volatile fields, so an unchanged registry
// serializes byte-for-byte identically (FR-030).
func Marshal(entries []Entry) ([]byte, error) {
	sorted := append([]Entry(nil), entries...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Harness != sorted[j].Harness {
			return sorted[i].Harness < sorted[j].Harness
		}
		return sorted[i].Name < sorted[j].Name
	})
	for i := range sorted {
		sorted[i].normalizeExtension()
	}
	if sorted == nil {
		sorted = []Entry{}
	}
	reg := Registry{FormatVersion: FormatVersion, Profiles: sorted}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(reg); err != nil {
		return nil, fmt.Errorf("encode registry: %w", err)
	}
	return buf.Bytes(), nil
}

// Write writes the registry atomically to path, but only when its content differs
// from what is already there. It reports whether it changed anything, so an
// unchanged sync writes 0 files (SC-003, FR-030).
func Write(path string, entries []Entry) (changed bool, err error) {
	data, err := Marshal(entries)
	if err != nil {
		return false, err
	}
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		return false, nil
	}
	if err := config.WriteFileAtomic(path, data, 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// normalizeExtension sorts and de-duplicates the additive extension fields
// (spec 008, FR-011), so the registry document is deterministic whatever the
// caller passed, exactly as the profile store normalizes the same lists. The
// lists are rebuilt, never sorted in place: a struct copy still shares slice
// backing arrays, and serializing must not rewrite the caller's data.
func (e *Entry) normalizeExtension() {
	if len(e.ExportTo) == 0 {
		e.ExportTo = []string{}
	} else {
		seen := map[string]bool{}
		out := make([]string, 0, len(e.ExportTo))
		for _, n := range e.ExportTo {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
		sort.Strings(out)
		e.ExportTo = out
	}
	if len(e.Flavors) == 0 {
		e.Flavors = []RegFlavor{}
		return
	}
	// A fresh slice here too (review round 3): sorting in place would reorder
	// the caller's backing array, the same aliasing the ExportTo fix removed.
	sorted := make([]RegFlavor, len(e.Flavors))
	copy(sorted, e.Flavors)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	e.Flavors = sorted
}

// Read parses a registry file. A missing file yields an empty registry.
func Read(path string) (*Registry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Registry{FormatVersion: FormatVersion, Profiles: []Entry{}}, nil
		}
		return nil, fmt.Errorf("read registry %s: %w", path, err)
	}
	var reg Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("parse registry %s: %w", path, err)
	}
	return &reg, nil
}
