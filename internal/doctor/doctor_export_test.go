package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/profile"
)

// Feature 008 T024 (US5): doctor reports markers without a configured command
// and malformed exports entries (FR-010).

func TestDoctorExportMarkerWithoutCommand(t *testing.T) {
	paths, set, store := flavorDoctor(t, &profile.Profile{
		Harness: "claude", Name: "work", AuthKind: "oauth-login", ExportTo: []string{"herdr"},
	})
	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, f := range findings {
		if f.Profile == "claude/work" && strings.Contains(f.Message, "herdr") && strings.Contains(f.Message, "exports.herdr") {
			found = true
			if f.Severity != SeverityProblem {
				t.Errorf("severity = %q, want problem: the push silently does nothing for that marker (f.Message: %s)", f.Severity, f.Message)
			}
			if !strings.Contains(f.Fix, "settings.yaml") {
				t.Errorf("fix should name the settings entry to add: %q", f.Fix)
			}
		}
	}
	if !found {
		t.Errorf("no finding for the unconfigured marker; findings: %+v", findings)
	}

	// Configuring the target makes the finding disappear (US5 scenario).
	if err := os.MkdirAll(paths.ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.ConfigDir, "settings.yaml"),
		[]byte("exports:\n  herdr: [/bin/true]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, err = Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		if f.Profile == "claude/work" && strings.Contains(f.Message, "exports.herdr") {
			t.Errorf("finding persisted after configuring the target: %+v", f)
		}
	}
}

func TestDoctorExportMalformedEntry(t *testing.T) {
	paths, set, store := flavorDoctor(t, &profile.Profile{
		Harness: "claude", Name: "work", AuthKind: "oauth-login", ExportTo: []string{"t"},
	})
	if err := os.MkdirAll(paths.ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.ConfigDir, "settings.yaml"),
		[]byte("exports:\n  t: /bin/adapter --flag\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The lenient load makes the entry a problem line; doctor surfaces it.
	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, f := range findings {
		if f.Profile == "" && strings.Contains(f.Message, "exports.t") && strings.Contains(f.Message, "list of arguments") {
			found = true
		}
	}
	if !found {
		t.Errorf("no configuration finding for the malformed entry; findings: %+v", findings)
	}
	// The marker also finds no valid command (the malformed entry was skipped).
	var markedMissing bool
	for _, f := range findings {
		if f.Profile == "claude/work" && strings.Contains(f.Message, "exports.t") {
			markedMissing = true
		}
	}
	if !markedMissing {
		t.Errorf("no marker finding for the malformed entry; findings: %+v", findings)
	}
}

func TestDoctorExportCleanSetupIsSilent(t *testing.T) {
	paths, set, store := flavorDoctor(t, &profile.Profile{
		Harness: "claude", Name: "work", AuthKind: "oauth-login", ExportTo: []string{"t"},
	})
	if err := os.MkdirAll(paths.ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.ConfigDir, "settings.yaml"),
		[]byte("exports:\n  t: [/bin/true]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		if strings.Contains(f.Message, "exports.") {
			t.Errorf("clean setup produced an export finding: %+v", f)
		}
	}
}
