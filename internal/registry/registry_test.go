package registry_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/registry"
	"github.com/rhuss/aprofile/internal/testutil"
)

func sampleEntries() []registry.Entry {
	return []registry.Entry{
		{Harness: "claude", Name: "work", Label: "Work", Color: "blue", Icon: "W", AuthKind: "oauth-token", Primary: true, ConfigDir: "/d/work", WrapperPath: "/b/claude-work"},
		{Harness: "claude", Name: "private", Label: "Private", Color: "red", Icon: "P", AuthKind: "oauth-login", ConfigDir: "/d/private", WrapperPath: "/b/claude-private"},
	}
}

func TestMarshalDeterministicAndSorted(t *testing.T) {
	a, err := registry.Marshal(sampleEntries())
	if err != nil {
		t.Fatal(err)
	}
	// Reversed input yields identical bytes (sorted by harness,name).
	rev := sampleEntries()
	rev[0], rev[1] = rev[1], rev[0]
	b, err := registry.Marshal(rev)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Errorf("marshal not order-independent:\n%s\n---\n%s", a, b)
	}
	// private sorts before work.
	if strings.Index(string(a), `"name": "private"`) > strings.Index(string(a), `"name": "work"`) {
		t.Error("entries not sorted by name")
	}
	if !strings.Contains(string(a), `"format_version": 1`) {
		t.Error("missing format_version")
	}
}

func TestWriteIdempotent(t *testing.T) {
	h := testutil.HermeticHome(t)
	path := filepath.Join(h.DataHome, "aprofile", "registry.json")

	changed, err := registry.Write(path, sampleEntries())
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Error("first write should report changed")
	}
	info1, _ := os.Stat(path)

	changed2, err := registry.Write(path, sampleEntries())
	if err != nil {
		t.Fatal(err)
	}
	if changed2 {
		t.Error("second identical write should report no change (SC-003)")
	}
	info2, _ := os.Stat(path)
	if !info1.ModTime().Equal(info2.ModTime()) {
		t.Error("unchanged write must not rewrite the file")
	}
}

func TestNoSecretsInRegistry(t *testing.T) {
	data, err := registry.Marshal(sampleEntries())
	if err != nil {
		t.Fatal(err)
	}
	// Ensure the record only has the documented keys.
	var raw struct {
		Profiles []map[string]any `json:"profiles"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{
		"harness": true, "name": true, "label": true, "color": true, "icon": true,
		"auth_kind": true, "model": true, "primary": true, "config_dir": true, "wrapper_path": true, "share": true,
		"history_group": true,
		"export_to":     true, "yolo": true, "flavors": true,
	}
	for _, p := range raw.Profiles {
		for k := range p {
			if !allowed[k] {
				t.Errorf("unexpected registry field %q (possible secret leak)", k)
			}
		}
	}
}

// TestRegistrySchemaMatchesContract pins the public registry schema documented in
// contracts/registry-and-env.md (FR-030): the top level is exactly
// {format_version, profiles}, and each profile carries exactly the documented
// fields (share was added additively by feature 002, history_group by feature 003 and
// model by feature 004, and export_to, yolo and flavors by spec 008,
// all at format_version 1). A change here is a breaking change that must bump FormatVersion.
func TestRegistrySchemaMatchesContract(t *testing.T) {
	data, err := registry.Marshal(sampleEntries())
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		t.Fatal(err)
	}
	if len(top) != 2 || top["format_version"] == nil || top["profiles"] == nil {
		t.Errorf("top-level keys must be exactly {format_version, profiles}, got %d keys", len(top))
	}

	var reg struct {
		FormatVersion int                          `json:"format_version"`
		Profiles      []map[string]json.RawMessage `json:"profiles"`
	}
	if err := json.Unmarshal(data, &reg); err != nil {
		t.Fatal(err)
	}
	if reg.FormatVersion != registry.FormatVersion {
		t.Errorf("format_version = %d, want %d", reg.FormatVersion, registry.FormatVersion)
	}
	wantFields := []string{"harness", "name", "label", "color", "icon", "auth_kind", "model", "primary", "config_dir", "wrapper_path", "share", "history_group", "export_to", "yolo", "flavors"}
	for _, p := range reg.Profiles {
		if len(p) != len(wantFields) {
			t.Errorf("profile has %d fields, want exactly %d (%v): %v", len(p), len(wantFields), wantFields, keysOf(p))
		}
		for _, f := range wantFields {
			if _, ok := p[f]; !ok {
				t.Errorf("registry entry missing documented field %q", f)
			}
		}
	}
}

func keysOf(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestRoundTrip(t *testing.T) {
	h := testutil.HermeticHome(t)
	path := filepath.Join(h.DataHome, "aprofile", "registry.json")
	if _, err := registry.Write(path, sampleEntries()); err != nil {
		t.Fatal(err)
	}
	reg, err := registry.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if reg.FormatVersion != registry.FormatVersion || len(reg.Profiles) != 2 {
		t.Errorf("round-trip mismatch: %+v", reg)
	}
}

func TestReadMissingFile(t *testing.T) {
	h := testutil.HermeticHome(t)
	reg, err := registry.Read(filepath.Join(h.DataHome, "aprofile", "nope.json"))
	if err != nil {
		t.Fatalf("missing registry should not error: %v", err)
	}
	if len(reg.Profiles) != 0 {
		t.Error("missing registry should be empty")
	}
}

// Feature 004 FR-018: model sits after auth_kind, is "" when unset, and the format
// version stays 1.
func TestRegistryModelField(t *testing.T) {
	entries := []registry.Entry{
		{Harness: "claude", Name: "a", AuthKind: "api-key", Model: "gw-model"},
		{Harness: "claude", Name: "b", AuthKind: "oauth-login"},
	}
	data, err := registry.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if registry.FormatVersion != 1 {
		t.Errorf("format version = %d, want 1", registry.FormatVersion)
	}
	if !strings.Contains(s, `"model": "gw-model"`) || !strings.Contains(s, `"model": ""`) {
		t.Errorf("model field missing or not empty when unset:\n%s", s)
	}
	if i, j, k := strings.Index(s, `"auth_kind"`), strings.Index(s, `"model"`), strings.Index(s, `"primary"`); !(i < j && j < k) {
		t.Errorf("field order: model must follow auth_kind and precede primary:\n%s", s)
	}
}

// Feature 008 T009: the additive entry fields export_to, yolo and flavors
// (FR-011), present at format_version 1.

func TestRegistryEntryExtension(t *testing.T) {
	entries := []registry.Entry{
		{
			Harness: "claude", Name: "work", ConfigDir: "/d/work", WrapperPath: "/b/claude-work",
			ExportTo: []string{"herdr", "corgi", "corgi"},
			Yolo:     true,
			Flavors: []registry.RegFlavor{
				{Name: "quick", Label: "Work · quick", Yolo: true},
				{Name: "deep", Label: "Work · deep", Yolo: true},
			},
		},
	}
	data, err := registry.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	str := string(data)
	for _, want := range []string{`"export_to"`, `"yolo": true`, `"flavors"`, `"name": "deep"`, `"name": "quick"`, `"label": "Work · deep"`} {
		if !strings.Contains(str, want) {
			t.Errorf("marshal lacks %s:\n%s", want, data)
		}
	}
	// The flavor's yolo is the effective value (research R8); the entry carries
	// it as a plain bool.
	if !strings.Contains(str, `"yolo": true`) {
		t.Errorf("deep's effective yolo missing:\n%s", data)
	}
	// export_to is emitted sorted with duplicates collapsed; flavors sorted by
	// name; identical input in another order marshals identically (R5/R6).
	var doc struct {
		Profiles []struct {
			ExportTo []string `json:"export_to"`
			Flavors  []struct {
				Name string `json:"name"`
			} `json:"flavors"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.Profiles) != 1 {
		t.Fatalf("marshal did not parse: %v\n%s", err, data)
	}
	if !reflect.DeepEqual(doc.Profiles[0].ExportTo, []string{"corgi", "herdr"}) {
		t.Errorf("export_to = %v, want sorted [corgi herdr] with duplicates collapsed", doc.Profiles[0].ExportTo)
	}
	if !reflect.DeepEqual(doc.Profiles[0].Flavors, []struct {
		Name string `json:"name"`
	}{{Name: "deep"}, {Name: "quick"}}) {
		t.Errorf("flavors not sorted by name: %+v", doc.Profiles[0].Flavors)
	}
	rev := []registry.Entry{{
		Harness: "claude", Name: "work", ConfigDir: "/d/work", WrapperPath: "/b/claude-work",
		ExportTo: []string{"corgi", "herdr"},
		Yolo:     true,
		Flavors: []registry.RegFlavor{
			{Name: "deep", Label: "Work · deep", Yolo: true},
			{Name: "quick", Label: "Work · quick", Yolo: true},
		},
	}}
	other, err := registry.Marshal(rev)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(other) {
		t.Errorf("marshal not order-independent for the extension fields:\n%s\n---\n%s", data, other)
	}
}

func TestRegistryEntryExtensionEmptyDefaults(t *testing.T) {
	data, err := registry.Marshal(sampleEntries())
	if err != nil {
		t.Fatal(err)
	}
	// A profile with no marker, yolo or flavors carries the empty forms, so the
	// fields are always present (additive, never optional).
	str := string(data)
	if !strings.Contains(str, `"export_to": []`) || !strings.Contains(str, `"yolo": false`) || !strings.Contains(str, `"flavors": []`) {
		t.Errorf("empty extension fields missing their empty forms:\n%s", data)
	}
}
