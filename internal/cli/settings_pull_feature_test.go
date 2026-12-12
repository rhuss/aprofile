package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 006 SC-002 after settings pull: a value the pull writes at an active
// feature's location is what disabling the feature restores (not the value from
// before the pull), a value the pull removes leaves nothing to restore, and the
// snapshot of a location the pull leaves alone stays.
func TestSettingsPullRefreshesFeatureRecovery(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		endpoint any // OTEL_EXPORTER_OTLP_ENDPOINT after the disable; nil: absent
	}{
		{"merge", nil, "https://orig.example"},
		{"replace", []string{"--replace"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := testutil.HermeticHome(t)
			testutil.SeedDefaults(t, h, "claude")
			defaultSettings := testutil.DefaultDir(t, h.Root, "claude") + "/settings.json"
			testutil.WriteFile(t, defaultSettings, `{"env":{"OTEL_TRACES_EXPORTER":"console","OTEL_EXPORTER_OTLP_ENDPOINT":"https://orig.example"}}`)
			paths, err := config.ResolvePaths()
			if err != nil {
				t.Fatal(err)
			}
			settings := filepath.Join(paths.ProfileConfigDir("claude", "work"), "settings.json")
			envOf := func() map[string]any {
				t.Helper()
				data, err := os.ReadFile(settings)
				if err != nil {
					t.Fatal(err)
				}
				var doc struct {
					Env map[string]any `json:"env"`
				}
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Fatalf("%v\n%s", err, data)
				}
				return doc.Env
			}

			mustCLI(t, "add", "claude", "work", "--auth-kind", "oauth-login", "--share", "content")
			mustCLI(t, "sync")
			mustCLI(t, "features", "claude/work", "--enable", "telemetry", "--traces", "on", "--endpoint", "https://managed.example")
			mustCLI(t, "sync")
			if env := envOf(); env["OTEL_TRACES_EXPORTER"] != "otlp" || env["OTEL_EXPORTER_OTLP_ENDPOINT"] != "https://managed.example" {
				t.Fatalf("telemetry not placed: %v", env)
			}

			// The default setup now exports nothing.
			testutil.WriteFile(t, defaultSettings, `{"env":{"OTEL_TRACES_EXPORTER":"none"}}`)
			mustCLI(t, append([]string{"settings", "pull", "claude/work", "--yes"}, tc.args...)...)
			if env := envOf(); env["OTEL_TRACES_EXPORTER"] != "otlp" || env["OTEL_EXPORTER_OTLP_ENDPOINT"] != "https://managed.example" {
				t.Fatalf("the active feature's entries are not placed again after the pull: %v", env)
			}

			mustCLI(t, "features", "claude/work", "--disable", "telemetry")
			mustCLI(t, "sync")
			env := envOf()
			if env["OTEL_TRACES_EXPORTER"] != "none" {
				t.Errorf("disable restored OTEL_TRACES_EXPORTER = %v, want the pulled none", env["OTEL_TRACES_EXPORTER"])
			}
			if got := env["OTEL_EXPORTER_OTLP_ENDPOINT"]; got != tc.endpoint {
				t.Errorf("disable left OTEL_EXPORTER_OTLP_ENDPOINT = %v, want %v", got, tc.endpoint)
			}
		})
	}
}

// pullFixture sets up claude/work at share level content with telemetry enabled
// and placed, then changes the default settings so a pull has a step. It returns
// the paths of the profile's settings.json and managed-launch record.
func pullFixture(t *testing.T, h testutil.Home) (settings, record string) {
	t.Helper()
	testutil.SeedDefaults(t, h, "claude")
	defaultSettings := testutil.DefaultDir(t, h.Root, "claude") + "/settings.json"
	testutil.WriteFile(t, defaultSettings, `{"env":{"OTEL_TRACES_EXPORTER":"console"}}`)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	mustCLI(t, "add", "claude", "work", "--auth-kind", "oauth-login", "--share", "content")
	mustCLI(t, "sync")
	mustCLI(t, "features", "claude/work", "--enable", "telemetry", "--traces", "on", "--endpoint", "https://managed.example")
	mustCLI(t, "sync")
	testutil.WriteFile(t, defaultSettings, `{"env":{"OTEL_TRACES_EXPORTER":"none","PULLED":"yes"}}`)
	return filepath.Join(paths.ProfileConfigDir("claude", "work"), "settings.json"), paths.ManagedLaunchPath("claude", "work")
}

// readOrEmpty returns a file's content, or "" when it does not exist.
func readOrEmpty(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// FR-018 fix: a failing env hook stops settings pull before the pull, so the
// profile's settings and launch record stay as they were.
func TestSettingsPullFailingEnvHookChangesNothing(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "claude.yaml"),
		"name: claude\nexec_hook:\n  operations: [env]\n")
	installCLIHook(t, "claude", "#!/bin/sh\nexit 0\n")
	settings, record := pullFixture(t, h)
	before, recBefore := readOrEmpty(t, settings), readOrEmpty(t, record)

	installCLIHook(t, "claude", "#!/bin/sh\nexit 3\n")
	out, err := runCLI(t, "settings", "pull", "claude/work", "--yes")
	if err == nil {
		t.Fatalf("settings pull should fail when the env hook fails:\n%s", out)
	}
	if !strings.Contains(err.Error(), `exec hook "claude" env`) || !strings.Contains(err.Error(), "nothing changed") {
		t.Errorf("error should name the hook and say nothing changed: %v", err)
	}
	if strings.Contains(out, "updated the settings") {
		t.Errorf("a failed pull reported an update:\n%s", out)
	}
	if got := readOrEmpty(t, settings); got != before {
		t.Errorf("settings.json changed:\nbefore %s\nafter  %s", before, got)
	}
	if got := readOrEmpty(t, record); got != recBefore {
		t.Errorf("the launch record changed:\nbefore %s\nafter  %s", recBefore, got)
	}
}

// When the launch record cannot be loaded, EditApply fails before the pull runs:
// the command says nothing changed and never claims the settings were pulled, in
// text or in --json.
func TestSettingsPullUnreadableRecordSaysNothingChanged(t *testing.T) {
	for name, args := range map[string][]string{"text": nil, "json": {"--json"}} {
		t.Run(name, func(t *testing.T) {
			h := testutil.HermeticHome(t)
			settings, record := pullFixture(t, h)
			testutil.WriteFile(t, record, "{not json")
			before := readOrEmpty(t, settings)

			out, err := runCLI(t, append([]string{"settings", "pull", "claude/work", "--yes"}, args...)...)
			if err == nil {
				t.Fatalf("settings pull should fail on an unreadable launch record:\n%s", out)
			}
			if !strings.Contains(err.Error(), "nothing changed") || strings.Contains(err.Error(), "were pulled") {
				t.Errorf("error should say nothing changed, not that the settings were pulled: %v", err)
			}
			if strings.Contains(out, "updated the settings") || strings.Contains(out, `"dry_run": false`) {
				t.Errorf("a pull that never ran reported an update:\n%s", out)
			}
			if got := readOrEmpty(t, settings); got != before || strings.Contains(got, "PULLED") {
				t.Errorf("settings.json changed:\nbefore %s\nafter  %s", before, got)
			}
		})
	}
}

// A pull that fails before writing anything (its backup cannot be made) does
// not place pending launch settings either: the failed command changes nothing.
func TestSettingsPullBackupFailurePlacesNothing(t *testing.T) {
	h := testutil.HermeticHome(t)
	settings, record := pullFixture(t, h)
	// A pending change: the next placement would rewrite the endpoint.
	mustCLI(t, "features", "claude/work", "--endpoint", "https://pending.example")
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	// The backup directory cannot be created below a regular file.
	testutil.WriteFile(t, filepath.Join(paths.BackupsDir, "claude", "work"), "not a directory")
	before, recBefore := readOrEmpty(t, settings), readOrEmpty(t, record)

	out, err := runCLI(t, "settings", "pull", "claude/work", "--yes")
	if err == nil || !strings.Contains(err.Error(), "back up") {
		t.Fatalf("settings pull should fail on the backup: %v\n%s", err, out)
	}
	if strings.Contains(out, "launch settings:") || strings.Contains(out, "updated the settings") {
		t.Errorf("a failed pull reported changes:\n%s", out)
	}
	if got := readOrEmpty(t, settings); got != before {
		t.Errorf("settings.json changed (pending launch settings placed by a failed pull):\nbefore %s\nafter  %s", before, got)
	}
	if got := readOrEmpty(t, record); got != recBefore {
		t.Errorf("the launch record changed:\nbefore %s\nafter  %s", recBefore, got)
	}
}
