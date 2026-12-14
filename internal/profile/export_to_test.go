package profile_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/profile"
)

// Feature 008 T002: the export target marker (FR-001) and the effective-yolo
// helper (research R8).

func exportProfile() *profile.Profile {
	return &profile.Profile{Harness: "claude", Name: "work", AuthKind: "oauth-login"}
}

func TestExportToValidate(t *testing.T) {
	cases := []struct {
		name  string
		valid bool
	}{
		{"corgi", true},
		{"herdr", true},
		{"status-line", true},
		{"", false},          // non-empty
		{"cor gi", false},    // no whitespace anywhere
		{" corgi", false},    // leading
		{"corgi\n", false},   // trailing
		{"corgi\t", false},   // tab
		{"cor\x1bgi", false}, // escape control character
		{"corgi\x07", false}, // bell control character
		// Unicode whitespace is whitespace too (review round 3), not just ASCII:
		{"cor\u00a0gi", false}, // non-breaking space (U+00A0)
		{"corgi\u3000", false}, // ideographic space (U+3000), trailing
		{"corgi\u2028", false}, // Unicode line separator (U+2028)
		{"corgi\u0085", false}, // NEL (U+0085), a Unicode control character
	}
	for _, c := range cases {
		p := exportProfile()
		p.ExportTo = []string{c.name}
		err := p.Validate()
		if c.valid && err != nil {
			t.Errorf("name %q: unexpected error: %v", c.name, err)
		}
		if !c.valid && err == nil {
			t.Errorf("name %q: accepted, want rejected (non-empty, no whitespace)", c.name)
		}
		if !c.valid && err != nil && !strings.Contains(err.Error(), "export target") {
			t.Errorf("name %q: error %v does not say export target", c.name, err)
		}
	}
}

func TestExportToHandEditedFileRejected(t *testing.T) {
	store := newStore(t)
	path := store.Path("claude", "work")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("harness: claude\nname: work\nexport_to:\n  - \"cor gi\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load("claude", "work"); err == nil {
		t.Error("a whitespace target name loaded, want a clear error")
	}
}

func TestExportToRoundTripSortedUnique(t *testing.T) {
	store := newStore(t)
	p := exportProfile()
	p.ExportTo = []string{"beta", "alpha", "beta", "gamma"}
	if err := store.Save(p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	out, err := store.Load("claude", "work")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []string{"alpha", "beta", "gamma"}
	if !reflect.DeepEqual(out.ExportTo, want) {
		t.Errorf("round trip = %v, want %v (sorted, duplicates collapsed)", out.ExportTo, want)
	}
	// A profile with no marker stores none and loads as an empty list.
	p2 := exportProfile()
	p2.Name = "plain"
	if err := store.Save(p2); err != nil {
		t.Fatal(err)
	}
	out2, err := store.Load("claude", "plain")
	if err != nil {
		t.Fatal(err)
	}
	if len(out2.ExportTo) != 0 {
		t.Errorf("no marker loaded as %v, want empty", out2.ExportTo)
	}
}

func TestFlavorYolo(t *testing.T) {
	cases := []struct {
		name      string
		profile   bool
		flavor    *bool
		effective bool
	}{
		{"profile on, flavor unset", true, nil, true},
		{"profile on, flavor off", true, boolPtr(false), false},
		{"profile off, flavor on", false, boolPtr(true), true},
		{"profile off, flavor unset", false, nil, false},
	}
	for _, c := range cases {
		p := exportProfile()
		p.Yolo = c.profile
		f := profile.Flavor{Name: "deep", Yolo: c.flavor}
		if got := p.FlavorYolo(f); got != c.effective {
			t.Errorf("%s: FlavorYolo = %v, want %v", c.name, got, c.effective)
		}
	}
}
