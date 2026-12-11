package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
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
