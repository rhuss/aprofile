package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Feature 008 T004: the exports settings section loads leniently (FR-002,
// FR-010, research R3): a malformed entry is a problem line and a skipped
// target, never a load failure.

func writeSettings(t *testing.T, content string) string {
	t.Helper()
	h := testutil.HermeticHome(t)
	dir := filepath.Join(h.ConfigHome, "aprofile")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestExportSettingsValid(t *testing.T) {
	dir := writeSettings(t, "bin_dir: /some/bin\nexports:\n  corgi:\n    - /bin/adapter\n    - --flag\n  zeta: [/bin/z]\n  alpha: [/bin/a]\n")
	s, err := config.LoadSettings(dir)
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if got := s.ExportNames(); !reflect.DeepEqual(got, []string{"alpha", "corgi", "zeta"}) {
		t.Errorf("ExportNames = %v, want sorted [alpha corgi zeta]", got)
	}
	cmd, ok := s.ExportCommand("corgi")
	if !ok || !reflect.DeepEqual(cmd, []string{"/bin/adapter", "--flag"}) {
		t.Errorf("ExportCommand(corgi) = %q, %v; want the configured argv", cmd, ok)
	}
	if _, ok := s.ExportCommand("missing"); ok {
		t.Error("ExportCommand(missing) found a command, want none")
	}
	if s.BinDir != "/some/bin" || len(s.ExportProblems) != 0 {
		t.Errorf("other settings keys disturbed: BinDir=%q problems=%v", s.BinDir, s.ExportProblems)
	}
}

func TestExportSettingsMalformedEntryLenient(t *testing.T) {
	// A shell string where an argument array belongs must not fail the load:
	// every aprofile command reads settings (research R3), so the entry becomes
	// a problem line and a skipped target instead.
	dir := writeSettings(t, "default_share: none\nexports:\n  corgi: /bin/adapter --flag\n  good: [/bin/g]\n")
	s, err := config.LoadSettings(dir)
	if err != nil {
		t.Fatalf("LoadSettings failed on a malformed exports entry: %v", err)
	}
	if got := s.ExportNames(); !reflect.DeepEqual(got, []string{"good"}) {
		t.Errorf("ExportNames = %v, want only [good]; the malformed target is skipped", got)
	}
	if len(s.ExportProblems) != 1 || !strings.Contains(s.ExportProblems[0], "exports.corgi") {
		t.Errorf("ExportProblems = %v, want one line naming exports.corgi", s.ExportProblems)
	}
	if _, ok := s.ExportCommand("corgi"); ok {
		t.Error("the malformed entry yields a command, want none")
	}
	if s.DefaultShare != "none" {
		t.Errorf("DefaultShare = %q, want none (the rest of settings loads)", s.DefaultShare)
	}
}

func TestExportSettingsInvalidNameKeyLenient(t *testing.T) {
	// An exports key that is itself an invalid target name (review round 3)
	// can never match a valid marker, so like the malformed entry above it is a
	// problem line and a skipped target, never a load failure.
	dir := writeSettings(t, "default_share: none\nexports:\n  \"bad name\": [/bin/adapter]\n  good: [/bin/g]\n")
	s, err := config.LoadSettings(dir)
	if err != nil {
		t.Fatalf("LoadSettings failed on an invalid exports key: %v", err)
	}
	if got := s.ExportNames(); !reflect.DeepEqual(got, []string{"good"}) {
		t.Errorf("ExportNames = %v, want only [good]; the invalid-named target is skipped", got)
	}
	if len(s.ExportProblems) != 1 {
		t.Fatalf("ExportProblems = %v, want one line", s.ExportProblems)
	}
	if p := s.ExportProblems[0]; !strings.Contains(p, "exports.bad name") || !strings.Contains(p, "invalid target name") {
		t.Errorf("ExportProblems[0] = %q, want a line naming exports.bad name with the invalid-name reason", p)
	}
	if got := s.ExportInvalidNames(); !reflect.DeepEqual(got, []string{"bad name"}) {
		t.Errorf("ExportInvalidNames = %v, want [bad name]", got)
	}
	if _, ok := s.ExportCommand("bad name"); ok {
		t.Error("the invalid-named entry yields a command, want none")
	}
	if s.DefaultShare != "none" {
		t.Errorf("DefaultShare = %q, want none (the rest of settings loads)", s.DefaultShare)
	}
}

func TestExportSettingsAbsence(t *testing.T) {
	for _, content := range []string{"", "bin_dir: /some/bin\n"} {
		dir := writeSettings(t, content)
		s, err := config.LoadSettings(dir)
		if err != nil {
			t.Fatalf("LoadSettings(%q): %v", content, err)
		}
		if names := s.ExportNames(); len(names) != 0 {
			t.Errorf("ExportNames = %v, want none", names)
		}
		if _, ok := s.ExportCommand("corgi"); ok {
			t.Error("ExportCommand found a command where none is configured")
		}
		if len(s.ExportProblems) != 0 {
			t.Errorf("ExportProblems = %v, want none", s.ExportProblems)
		}
	}
}
