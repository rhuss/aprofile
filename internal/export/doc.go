// Package export builds the versioned document a configured export target
// receives on stdin after every registry rewrite (spec 008, FR-005) and runs
// the target commands (FR-006, FR-007). The document is a public interface
// (constitution V): additive changes keep version 1; breaking changes bump it.
package export

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// DocumentVersion is the export document schema version (spec 008, FR-005).
const DocumentVersion = 1

// Document is the top-level export document, built per target from the profile
// store (never the registry; spec clarification of 2026-12-13).
type Document struct {
	Version  int        `json:"version"`
	Target   string     `json:"target"`
	Profiles []DProfile `json:"profiles"`
}

// DProfile is one marked profile as a target sees it (FR-005): display and
// location fields only. Never model, effort, environment, endpoint, auth, color,
// icon, share level, secrets or secret references.
type DProfile struct {
	Harness     string    `json:"harness"`
	Name        string    `json:"name"`
	Label       string    `json:"label"`
	ConfigDir   string    `json:"config_dir"`
	WrapperPath string    `json:"wrapper_path"`
	Yolo        bool      `json:"yolo"`
	Flavors     []DFlavor `json:"flavors"`
}

// DFlavor is one launch variant a target can start through the wrapper with
// APROFILE_FLAVOR. Its model, effort and variables stay with the wrapper
// (spec 007), so the target needs only the display name, the label and the
// effective yolo.
type DFlavor struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Yolo  bool   `json:"yolo"`
}

// Marshal renders the document deterministically: struct key order, profiles
// and flavors sorted by the builder, two-space indent, SetEscapeHTML(false)
// and a trailing newline, exactly like registry.Marshal (research R5), so
// identical profile state always yields a byte-identical document. A profile
// without flavors carries an empty array, never null, the same shape the
// registry's entries guarantee. Adapters that keep a copy of their last push
// and diff it against the target's state depend on this.
func Marshal(d Document) ([]byte, error) {
	if d.Version == 0 {
		d.Version = DocumentVersion
	}
	if d.Profiles == nil {
		d.Profiles = []DProfile{}
	}
	for i := range d.Profiles {
		if d.Profiles[i].Flavors == nil {
			d.Profiles[i].Flavors = []DFlavor{}
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(d); err != nil {
		return nil, fmt.Errorf("encode export document: %w", err)
	}
	return buf.Bytes(), nil
}
