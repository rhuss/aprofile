package launch_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/profile"
)

// WithoutPlacements returns the recorded files as they are without aprofile's
// entries (replaced values restored, feature tables pruned as a disable prunes
// them) and writes nothing.
func TestWithoutPlacements(t *testing.T) {
	t.Run("claude", func(t *testing.T) {
		e := newApplyEnv(t)
		def := builtin(t, "claude")
		settings := filepath.Join(e.cfg, "settings.json")
		if err := os.WriteFile(settings, []byte(`{"env":{"KEEP":"user","AUTOMODE_DECISION_LOG":"original"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		p := &profile.Profile{Harness: "claude", Name: "work", AuthKind: "oauth-login", Share: profile.ShareContent, Model: "m",
			Features: []profile.FeatureState{{Feature: "automode-log"}}}
		if _, err := launch.Apply(p, def, e.cfg, e.rec, false); err != nil {
			t.Fatal(err)
		}
		placed, err := os.ReadFile(settings)
		if err != nil {
			t.Fatal(err)
		}
		rec, err := launch.Load(e.rec)
		if err != nil {
			t.Fatal(err)
		}
		out, err := launch.WithoutPlacements(def, launch.ReadDocFor(def, e.cfg, rec), rec)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct{ Env map[string]any }
		if err := json.Unmarshal(out["settings.json"], &doc); err != nil {
			t.Fatalf("%v\n%s", err, out["settings.json"])
		}
		if want := map[string]any{"KEEP": "user", "AUTOMODE_DECISION_LOG": "original"}; !reflect.DeepEqual(doc.Env, want) {
			t.Errorf("env = %v, want %v", doc.Env, want)
		}
		if now, _ := os.ReadFile(settings); !bytes.Equal(now, placed) {
			t.Error("WithoutPlacements wrote the file")
		}
	})
	t.Run("codex", func(t *testing.T) {
		e := newApplyEnv(t)
		def := builtin(t, "codex")
		cfg := filepath.Join(e.cfg, "config.toml")
		if err := os.WriteFile(cfg, []byte("model = \"user\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		p := &profile.Profile{Harness: "codex", Name: "work", AuthKind: "chatgpt-login", Share: profile.ShareContent,
			Features: []profile.FeatureState{{Feature: "telemetry", Params: map[string]string{"traces": "on", "endpoint": "https://e"}}}}
		if _, err := launch.Apply(p, def, e.cfg, e.rec, false); err != nil {
			t.Fatal(err)
		}
		rec, err := launch.Load(e.rec)
		if err != nil {
			t.Fatal(err)
		}
		out, err := launch.WithoutPlacements(def, launch.ReadDocFor(def, e.cfg, rec), rec)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := toml.Unmarshal(out["config.toml"], &doc); err != nil {
			t.Fatalf("%v\n%s", err, out["config.toml"])
		}
		if want := map[string]any{"model": "user"}; !reflect.DeepEqual(doc, want) {
			t.Errorf("config.toml = %v, want %v (the emptied [otel] table pruned)", doc, want)
		}
	})
}

// RefreshOriginals takes the value another writer left at a feature entry's
// location as what a disable restores, clears it for a value the writer
// removed, and leaves untouched locations and non-feature entries alone.
func TestRefreshOriginals(t *testing.T) {
	def := builtin(t, "claude")
	rec := launch.Record{Entries: []launch.Entry{
		{File: "settings.json", Location: "env.OTEL_TRACES_EXPORTER", Original: `"console"`},
		{File: "settings.json", Location: "env.OTEL_LOGS_EXPORTER", Original: `"keep"`},
		{File: "settings.json", Location: "env.CLAUDE_CODE_ENABLE_TELEMETRY", Original: `"0"`},
		{File: "settings.json", Location: "env.OTEL_EXPORTER_OTLP_ENDPOINT"},
		{File: "settings.json", Location: "env.ANTHROPIC_MODEL"},
	}}
	before := settingsDoc(t, `{"env":{"OTEL_TRACES_EXPORTER":"otlp","OTEL_LOGS_EXPORTER":"otlp","CLAUDE_CODE_ENABLE_TELEMETRY":"1","OTEL_EXPORTER_OTLP_ENDPOINT":"https://m","ANTHROPIC_MODEL":"m"}}`)
	after := settingsDoc(t, `{"env":{"OTEL_TRACES_EXPORTER":"none","OTEL_LOGS_EXPORTER":"otlp","OTEL_EXPORTER_OTLP_ENDPOINT":"https://pulled","ANTHROPIC_MODEL":"other"}}`)
	if err := launch.RefreshOriginals(&rec, def, before, after); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"env.OTEL_TRACES_EXPORTER":         `"none"`,
		"env.OTEL_LOGS_EXPORTER":           `"keep"`,
		"env.CLAUDE_CODE_ENABLE_TELEMETRY": "",
		"env.OTEL_EXPORTER_OTLP_ENDPOINT":  `"https://pulled"`,
		"env.ANTHROPIC_MODEL":              "",
	}
	for _, e := range rec.Entries {
		if e.Original != want[e.Location] {
			t.Errorf("%s: Original = %q, want %q", e.Location, e.Original, want[e.Location])
		}
	}
}

// A dry run plans against the content a caller's own dry-run steps would give a
// file that does not exist yet (sync's preparation copies settings.json from the
// default setup), so a user entry there is a replacement, not a new entry.
func TestApplyWithProjectedDryRun(t *testing.T) {
	e := newApplyEnv(t)
	def := builtin(t, "claude")
	p := &profile.Profile{Harness: "claude", Name: "work", AuthKind: "oauth-login", Share: profile.ShareContent, Endpoint: "http://gw"}
	projected := func(file string) ([]byte, bool) {
		if file == "settings.json" {
			return []byte(`{"env":{"ANTHROPIC_BASE_URL":"http://user"}}`), true
		}
		return nil, false
	}
	res, err := launch.ApplyWith(p, def, e.cfg, e.rec, launch.ApplyOptions{DryRun: true, Projected: projected})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range res.Steps {
		if s.Location == "env.ANTHROPIC_BASE_URL" {
			found = true
			if s.Kind != launch.StepReplaceUser {
				t.Errorf("step = %+v, want a replace-user step", s)
			}
		}
	}
	if !found {
		t.Errorf("no step for env.ANTHROPIC_BASE_URL: %+v", res.Steps)
	}
	if _, err := os.Stat(filepath.Join(e.cfg, "settings.json")); !os.IsNotExist(err) {
		t.Errorf("a dry run wrote settings.json: %v", err)
	}
}
