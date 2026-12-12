package launch_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/profile"
)

// FINDING-31: a profile config dir that is itself a symbolic link (for example to
// the default setup) is never written through; readFileDoc only checks the path
// below it. Sync and its dry run report it, and nothing changes.
func TestApplyRefusesSymlinkedProfileRoot(t *testing.T) {
	e := newApplyEnv(t)
	real := filepath.Join(filepath.Dir(e.cfg), "default-setup")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	const orig = `{"model":"opus"}`
	if err := os.WriteFile(filepath.Join(real, "settings.json"), []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(e.cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, e.cfg); err != nil {
		t.Fatal(err)
	}
	for _, dryRun := range []bool{true, false} {
		_, err := applyProfile(claudeProfile(t), builtin(t, "claude"), e.cfg, e.rec, dryRun)
		if err == nil || !strings.Contains(err.Error(), "symbolic link") || !strings.Contains(err.Error(), e.cfg) {
			t.Errorf("dryRun=%v: want an error naming the linked profile directory, got %v", dryRun, err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(real, "settings.json")); string(data) != orig {
		t.Errorf("settings written through the linked profile directory: %s", data)
	}
	if _, err := os.Stat(e.rec); !os.IsNotExist(err) {
		t.Errorf("record written for a refused profile directory: %v", err)
	}
}

// FINDING-27: a feature entry that replaces nothing is recorded before the
// files are written, so when a later write of the same sync fails, the entry
// already written is removed by a disable instead of being left active (or taken
// for a user's own value by a retry).
func TestApplyJournalsNewFeatureEntriesBeforeWriting(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	e := newApplyEnv(t)
	settings := filepath.Join(e.cfg, "settings.json")
	if err := os.WriteFile(settings, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(e.cfg, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// A feature writing to two files: settings.json is written first (sorted),
	// sub/other.json fails.
	d := *builtin(t, "claude")
	d.Features = map[string]harness.FeatureMapping{"automode-log": {Place: []harness.FeaturePlace{
		{File: "settings.json", Location: "env.AUTOMODE_DECISION_LOG", Value: harness.FeatureValue{Str: "1"}},
		{File: "sub/other.json", Location: "env.OTHER", Value: harness.FeatureValue{Str: "1"}},
	}}}
	p := loginProfile(profile.ShareContent)
	p.Name = "work"
	p.Features = []profile.FeatureState{{Feature: "automode-log"}}
	if err := os.Chmod(sub, 0o555); err != nil {
		t.Fatal(err)
	}
	if _, err := applyProfile(p, &d, e.cfg, e.rec, false); err == nil {
		t.Fatal("the write into the read-only directory did not fail")
	}
	if err := os.Chmod(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readFile(t, settings)), "AUTOMODE_DECISION_LOG") {
		t.Fatal("the first file was not written; the test does not exercise a partial failure")
	}
	rec, err := launch.Load(e.rec)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.Has("settings.json", "env.AUTOMODE_DECISION_LOG") {
		t.Fatalf("the entry written before the failure is not recorded: %+v", rec)
	}

	// Disabling now removes the entry already written.
	p.Features = nil
	if _, err := applyProfile(p, &d, e.cfg, e.rec, false); err != nil {
		t.Fatal(err)
	}
	env, _ := readJSON(t, settings)["env"].(map[string]any)
	if _, has := env["AUTOMODE_DECISION_LOG"]; has {
		t.Errorf("disable left the feature entry written before the failure: %v", env)
	}
}

// R2-17: only the entries the plan places for a feature are recorded before the
// writes, never every location a feature could use. With automode-log disabled,
// AUTOMODE_DECISION_LOG is an ordinary extra variable: when the write that
// replaces a hand-written value fails, the record must not claim that value, or
// a later sync that no longer places the variable would delete the user's own
// entry.
func TestApplyWriteAheadSkipsNonFeatureEntryAtFeatureLocation(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	e := newApplyEnv(t)
	settings := filepath.Join(e.cfg, "settings.json")
	const orig = `{"env":{"AUTOMODE_DECISION_LOG":"user-value"}}`
	if err := os.WriteFile(settings, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	d := builtin(t, "claude")
	if !d.SupportsFeature("automode-log") {
		t.Fatal("the claude definition no longer maps automode-log; the test needs a feature location")
	}
	p := loginProfile(profile.ShareContent)
	p.Name = "work"
	p.ExtraEnv = []profile.ExtraEnvVar{{Name: "AUTOMODE_DECISION_LOG", Value: "profile-value"}}

	// The profile directory is read-only: the record is saved ahead, then the
	// settings write fails.
	if err := os.Chmod(e.cfg, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(e.cfg, 0o755) })
	if _, err := applyProfile(p, d, e.cfg, e.rec, false); err == nil {
		t.Fatal("the write into the read-only profile directory did not fail")
	}
	if err := os.Chmod(e.cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if data := readFile(t, settings); string(data) != orig {
		t.Fatalf("settings changed by the failed run: %s", data)
	}
	rec, err := launch.Load(e.rec)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Has("settings.json", "env.AUTOMODE_DECISION_LOG") {
		t.Fatalf("the failed run recorded the user's own entry as placed: %+v", rec)
	}

	// The variable becomes a wrapper-only reference: sync leaves the user's own
	// value alone.
	p.ExtraEnv = []profile.ExtraEnvVar{{Name: "AUTOMODE_DECISION_LOG", Value: "env:MY_LOG"}}
	if _, err := applyProfile(p, d, e.cfg, e.rec, false); err != nil {
		t.Fatal(err)
	}
	env, _ := readJSON(t, settings)["env"].(map[string]any)
	if env["AUTOMODE_DECISION_LOG"] != "user-value" {
		t.Errorf("sync removed or changed the user's own entry: %v", env)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
