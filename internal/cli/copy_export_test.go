package cli

import (
	"reflect"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/profile"
)

// Feature 008 T002: copy carries the export target marker like the rest of the
// profile, same-harness and cross-harness (key entity rule).

// markForExport sets the marker directly in the store (the edit flags are another
// feature's concern; this test is about copy).
func markForExport(t *testing.T, h, n string, targets ...string) {
	t.Helper()
	p := loadProfile(t, h, n)
	p.ExportTo = targets
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	if err := profile.NewStore(paths).Save(p); err != nil {
		t.Fatal(err)
	}
}

func TestCopyCarriesExportTo(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi", "herdr")

	mustCLI(t, "copy", "claude/work", "claude/twin")
	if got := loadProfile(t, "claude", "twin").ExportTo; !reflect.DeepEqual(got, []string{"corgi", "herdr"}) {
		t.Errorf("same-harness copy target = %v, want [corgi herdr]", got)
	}
	mustCLI(t, "copy", "claude/work", "codex/twin")
	if got := loadProfile(t, "codex", "twin").ExportTo; !reflect.DeepEqual(got, []string{"corgi", "herdr"}) {
		t.Errorf("cross-harness copy target = %v, want [corgi herdr] (the marker is a target fact, not a harness fact)", got)
	}

	// A deep copy: changing the target's marker leaves the source alone.
	markForExport(t, "codex", "twin", "proof")
	if got := loadProfile(t, "claude", "work").ExportTo; !reflect.DeepEqual(got, []string{"corgi", "herdr"}) {
		t.Errorf("editing the copy changed the source: %v", got)
	}
}
