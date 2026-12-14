package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// Feature 008 T024 (US5): show lists the profile's export targets (FR-004).

func TestShowListsExportTargets(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi", "herdr")

	out := mustCLI(t, "show", "claude/work")
	if !strings.Contains(out, "export targets:") || !strings.Contains(out, "corgi") || !strings.Contains(out, "herdr") {
		t.Errorf("show output lacks the export targets line:\n%s", out)
	}

	js := mustCLI(t, "show", "claude/work", "--json")
	var rep struct {
		ExportTo []string `json:"export_to"`
	}
	if err := json.Unmarshal([]byte(js), &rep); err != nil {
		t.Fatalf("show --json: %v\n%s", err, js)
	}
	if len(rep.ExportTo) != 2 || rep.ExportTo[0] != "corgi" || rep.ExportTo[1] != "herdr" {
		t.Errorf("show --json export_to = %v, want [corgi herdr]", rep.ExportTo)
	}
}

func TestShowNoExportTargetsNoLine(t *testing.T) {
	flavorSetup(t)
	out := mustCLI(t, "show", "claude/work")
	if strings.Contains(out, "export targets") {
		t.Errorf("a profile with no marker still got a targets line:\n%s", out)
	}
	// The JSON field is an empty list, not a missing one.
	js := mustCLI(t, "show", "claude/work", "--json")
	var rep struct {
		ExportTo []string `json:"export_to"`
	}
	if err := json.Unmarshal([]byte(js), &rep); err != nil || len(rep.ExportTo) != 0 {
		t.Errorf("show --json export_to = %v (%v), want an empty list", rep.ExportTo, err)
	}
}
