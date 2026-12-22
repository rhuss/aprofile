package launch_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/rhuss/aprofile/internal/harness"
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
		if _, err := applyProfile(p, def, e.cfg, e.rec, false); err != nil {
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
		if _, err := applyProfile(p, def, e.cfg, e.rec, false); err != nil {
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

// wantedOf is a plan that places the entries of rec, those at feature locations for a
// feature.
func wantedOf(def *harness.Definition, rec launch.Record) launch.Result {
	feat := map[string]bool{}
	for _, l := range def.FeatureLocations() {
		feat[l.File+"#"+l.Location] = true
	}
	return launch.Result{NewRecord: rec, FeaturePlaced: feat}
}

// SetOriginals makes the value a pull left at a feature entry's location what a
// disable restores, also when it equals the feature's own value or the old original,
// and clears it for a value the pull removed. It forgets the entries the profile no
// longer wants, and leaves other entries and files it was not told about alone.
func TestSetOriginals(t *testing.T) {
	def := builtin(t, "claude")
	dir := t.TempDir()
	entry := func(loc, original string) launch.Entry {
		return launch.Entry{File: "settings.json", Location: "env." + loc, Original: original}
	}
	rec := launch.Record{Entries: []launch.Entry{
		entry("OTEL_TRACES_EXPORTER", `"console"`),
		entry("OTEL_LOGS_EXPORTER", `"keep"`),
		entry("CLAUDE_CODE_ENABLE_TELEMETRY", ""),
		entry("OTEL_EXPORTER_OTLP_ENDPOINT", `"https://old"`),
		entry("ANTHROPIC_MODEL", ""),
		entry("ANTHROPIC_BASE_URL", ""),
	}}
	wanted := launch.Record{Entries: append([]launch.Entry(nil), rec.Entries[:5]...)}
	content := `{"env":{"OTEL_TRACES_EXPORTER":"none","OTEL_LOGS_EXPORTER":"keep","CLAUDE_CODE_ENABLE_TELEMETRY":"1","ANTHROPIC_MODEL":"other","ANTHROPIC_BASE_URL":"http://pulled"}}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	before := rec
	before.Entries = append([]launch.Entry(nil), rec.Entries...)
	if err := launch.SetOriginals(&rec, def, dir, wantedOf(def, wanted), []string{"other.json"}); err != nil || !reflect.DeepEqual(rec, before) {
		t.Fatalf("another file: %+v %v", rec, err)
	}
	if err := launch.SetOriginals(&rec, def, dir, wantedOf(def, wanted), []string{"settings.json"}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"env.OTEL_TRACES_EXPORTER":         `"none"`,
		"env.OTEL_LOGS_EXPORTER":           `"keep"`,
		"env.CLAUDE_CODE_ENABLE_TELEMETRY": `"1"`, // equal to the feature's value, still the default's
		"env.OTEL_EXPORTER_OTLP_ENDPOINT":  "",
		"env.ANTHROPIC_MODEL":              "",
	}
	if len(rec.Entries) != len(want) {
		t.Errorf("entries: %+v", rec.Entries)
	}
	for _, e := range rec.Entries {
		if w, ok := want[e.Location]; !ok || e.Original != w {
			t.Errorf("%s: Original = %q, want %q (known %v)", e.Location, e.Original, w, ok)
		}
	}
}

// PullViews (data-model.md "Pull view"): what a settings pull compares, and what it
// puts back.
func TestPullViews(t *testing.T) {
	def := builtin(t, "claude")
	recOf := func(entries ...launch.Entry) launch.Record { return launch.Record{Entries: entries} }
	at := func(loc string) launch.Entry { return launch.Entry{File: "settings.json", Location: loc} }
	orig := func(loc, original string) launch.Entry {
		return launch.Entry{File: "settings.json", Location: loc, Original: original}
	}
	for _, tc := range []struct {
		name              string
		profile, def      string
		rec               launch.Record
		wanted            *launch.Record // nil: rec
		wantProf, wantDef string
		wantRestore       string // the default view with the placed entries put back
	}{
		{name: "nothing placed", profile: `{"a":1}`, def: `{"b":2}`, wantProf: `{"a":1}`, wantDef: `{"b":2}`, wantRestore: `{"b":2}`},
		{name: "neutralizing entries only, no env in the default setup",
			profile: `{"a":1,"env":{"CLAUDE_CODE_USE_VERTEX":""}}`, def: `{"a":1}`, rec: recOf(at("env.CLAUDE_CODE_USE_VERTEX")),
			wantProf: `{"a":1}`, wantDef: `{"a":1}`, wantRestore: `{"a":1,"env":{"CLAUDE_CODE_USE_VERTEX":""}}`},
		{name: "model, endpoint and key command, other values in the default setup",
			profile:  `{"apiKeyHelper":"mine","env":{"ANTHROPIC_MODEL":"m","ANTHROPIC_BASE_URL":"http://mine","X":"1"}}`,
			def:      `{"apiKeyHelper":"theirs","env":{"ANTHROPIC_MODEL":"d","ANTHROPIC_BASE_URL":"http://theirs","X":"2"}}`,
			rec:      recOf(at("apiKeyHelper"), at("env.ANTHROPIC_MODEL"), at("env.ANTHROPIC_BASE_URL")),
			wantProf: `{"env":{"X":"1"}}`, wantDef: `{"env":{"X":"2"}}`,
			wantRestore: `{"apiKeyHelper":"mine","env":{"X":"2","ANTHROPIC_MODEL":"m","ANTHROPIC_BASE_URL":"http://mine"}}`},
		{name: "env held only placed entries on both sides",
			profile: `{"env":{"ANTHROPIC_MODEL":"m"}}`, def: `{"env":{"ANTHROPIC_MODEL":"d"}}`, rec: recOf(at("env.ANTHROPIC_MODEL")),
			wantProf: `{}`, wantDef: `{}`, wantRestore: `{"env":{"ANTHROPIC_MODEL":"m"}}`},
		{name: "env empty on purpose in the default setup",
			profile: `{"env":{"ANTHROPIC_MODEL":"m"}}`, def: `{"env":{}}`, rec: recOf(at("env.ANTHROPIC_MODEL")),
			wantProf: `{"env":{}}`, wantDef: `{"env":{}}`, wantRestore: `{"env":{"ANTHROPIC_MODEL":"m"}}`},
		{name: "feature entries: the original, or its absence, is compared and nothing is put back",
			profile: `{"env":{"OTEL_TRACES_EXPORTER":"otlp","OTEL_LOGS_EXPORTER":"none"}}`, def: `{"env":{"OTEL_TRACES_EXPORTER":"console","OTEL_LOGS_EXPORTER":"none"}}`,
			rec:      recOf(orig("env.OTEL_TRACES_EXPORTER", `"mine"`), at("env.OTEL_LOGS_EXPORTER")),
			wantProf: `{"env":{"OTEL_TRACES_EXPORTER":"mine"}}`, wantDef: `{"env":{"OTEL_TRACES_EXPORTER":"console","OTEL_LOGS_EXPORTER":"none"}}`,
			wantRestore: `{"env":{"OTEL_TRACES_EXPORTER":"console","OTEL_LOGS_EXPORTER":"none"}}`},
		{name: "a recorded entry the profile no longer wants is not hidden in the default setup and not put back",
			profile: `{"env":{"ANTHROPIC_MODEL":"old","CLAUDE_CODE_USE_VERTEX":""}}`, def: `{"env":{"ANTHROPIC_MODEL":"d"}}`,
			rec: recOf(at("env.ANTHROPIC_MODEL"), at("env.CLAUDE_CODE_USE_VERTEX")), wanted: &launch.Record{Entries: []launch.Entry{at("env.CLAUDE_CODE_USE_VERTEX")}},
			wantProf: `{"env":{}}`, wantDef: `{"env":{"ANTHROPIC_MODEL":"d"}}`, wantRestore: `{"env":{"ANTHROPIC_MODEL":"d","CLAUDE_CODE_USE_VERTEX":""}}`},
		{name: "a deleted placed entry is left to the next placement",
			profile: `{}`, def: `{"env":{"ANTHROPIC_MODEL":"d","X":"1"}}`, rec: recOf(at("env.ANTHROPIC_MODEL")),
			wantProf: `{}`, wantDef: `{"env":{"X":"1"}}`, wantRestore: `{"env":{"X":"1"}}`},
		{name: "no profile file", profile: ``, def: `{"a":1}`, rec: recOf(at("env.ANTHROPIC_MODEL")), wantProf: `{}`, wantDef: `{"a":1}`, wantRestore: `{"a":1}`},
		{name: "entries of another file", profile: `{"env":{"X":"1"}}`, def: `{"env":{"X":"1"}}`,
			rec: launch.Record{Entries: []launch.Entry{{File: "else.json", Location: "env.X"}}}, wantProf: `{"env":{"X":"1"}}`, wantDef: `{"env":{"X":"1"}}`, wantRestore: `{"env":{"X":"1"}}`},
	} {
		wanted := tc.rec
		if tc.wanted != nil {
			wanted = *tc.wanted
		}
		v, err := launch.PullViews(def, "settings.json", []byte(tc.profile), []byte(tc.def), tc.rec, wantedOf(def, wanted))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		same := func(what string, got []byte, want string) {
			t.Helper()
			var g, w any
			if len(bytes.TrimSpace(got)) == 0 {
				got = []byte("{}")
			}
			if err := json.Unmarshal(got, &g); err != nil {
				t.Errorf("%s: %s: %v", tc.name, what, err)
				return
			}
			_ = json.Unmarshal([]byte(want), &w)
			if !reflect.DeepEqual(g, w) {
				t.Errorf("%s: %s = %s, want %s", tc.name, what, got, want)
			}
		}
		same("profile view", v.Profile, tc.wantProf)
		same("default view", v.Default, tc.wantDef)
		restored, err := v.Restore(v.Default)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		same("written file", restored, tc.wantRestore)
	}
	if _, err := launch.PullViews(def, "settings.json", []byte("{not json"), []byte("{}"), launch.Record{}, launch.Result{}); err == nil {
		t.Error("an invalid profile file is an error")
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
