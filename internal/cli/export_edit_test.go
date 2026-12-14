package cli

import (
	"reflect"
	"strings"
	"testing"
)

// Feature 008 T011: the edit flags for the export marker (FR-003).

func TestEditExportToSetsCompleteList(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "old")

	out := mustCLI(t, "edit", "claude/work", "--export-to", "corgi", "--export-to", "herdr")
	if !strings.Contains(out, "(run: aprofile sync)") {
		t.Errorf("edit leaves the change unsynced like the other flags; output:\n%s", out)
	}
	if got := loadProfile(t, "claude", "work").ExportTo; !reflect.DeepEqual(got, []string{"corgi", "herdr"}) {
		t.Errorf("marker = %v, want the complete list [corgi herdr] (the flag replaces it)", got)
	}
}

func TestEditUnsetExportTo(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi", "herdr")

	mustCLI(t, "edit", "claude/work", "--unset-export-to")
	if got := loadProfile(t, "claude", "work").ExportTo; len(got) != 0 {
		t.Errorf("marker = %v, want cleared", got)
	}
}

func TestEditExportToFlagsExclusive(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "old")

	out, err := runCLIInput(t, "", "edit", "claude/work", "--export-to", "corgi", "--unset-export-to")
	if err == nil || !strings.Contains(out+err.Error(), "unset-export-to") {
		t.Errorf("the two flags are mutually exclusive; got err %v, out:\n%s", err, out)
	}
	if got := loadProfile(t, "claude", "work").ExportTo; !reflect.DeepEqual(got, []string{"old"}) {
		t.Errorf("a refused edit changed the marker: %v", got)
	}
}

// Comma is a regular character in a target name (FR-001): --export-to is
// StringArray, so a comma-bearing value is one literal name, never split.
func TestEditExportToCommaNameStaysSingle(t *testing.T) {
	flavorSetup(t)

	mustCLI(t, "edit", "claude/work", "--export-to", "prod,eu")
	if got := loadProfile(t, "claude", "work").ExportTo; !reflect.DeepEqual(got, []string{"prod,eu"}) {
		t.Errorf("marker = %v, want the single literal name [prod,eu] (no comma split)", got)
	}
}

func TestEditExportToValidatesBeforeWrite(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi")

	out, err := runCLIInput(t, "", "edit", "claude/work", "--export-to", "cor gi")
	if err == nil || !strings.Contains(out+err.Error(), "without whitespace or control characters") {
		t.Errorf("a whitespace target name must be refused with the rule; got err %v, out:\n%s", err, out)
	}
	if got := loadProfile(t, "claude", "work").ExportTo; !reflect.DeepEqual(got, []string{"corgi"}) {
		t.Errorf("a refused edit changed the marker: %v", got)
	}
}
