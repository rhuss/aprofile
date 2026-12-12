package launch_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/profile"
)

// automodeProfile is a login profile (no launch variables of its own) with
// automode-log enabled.
func automodeProfile() *profile.Profile {
	p := loginProfile(profile.ShareContent)
	p.Features = []profile.FeatureState{{Feature: "automode-log"}}
	return p
}

// FINDING-36/37/38: a non-string value at an env.NAME location in the env file
// is not dropped without a word: it reaches the JSON planner, which reports it.
func TestPlanNonStringFeatureEnvValueIsAnError(t *testing.T) {
	d := *builtin(t, "claude")
	d.Features = map[string]harness.FeatureMapping{"automode-log": {Place: []harness.FeaturePlace{{
		File: "settings.json", Location: "env.AUTOMODE_DECISION_LOG",
		Value: harness.FeatureValue{IsStruct: true, Struct: map[string]any{"a": "b"}},
	}}}}
	res, err := launch.Plan(automodeProfile(), &d, settingsDoc(t, `{}`), launch.Record{})
	if err == nil {
		t.Fatalf("a non-string env value placed nothing without an error: steps %+v, record %+v", res.Steps, res.NewRecord)
	}
	for _, want := range []string{"settings.json", "env.AUTOMODE_DECISION_LOG", "string"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

// FINDING-45: an explicit empty (or null) env value a feature replaces is an
// original like any other: disabling restores it instead of deleting the key.
func TestPlanFeatureRestoresExplicitEmptyOriginal(t *testing.T) {
	d := builtin(t, "claude")
	for _, original := range []string{`""`, `null`} {
		p := automodeProfile()
		src := `{"env":{"AUTOMODE_DECISION_LOG":` + original + `}}`
		res := plan(t, p, d, settingsDoc(t, src), launch.Record{})
		e, ok := res.NewRecord.Get("settings.json", "env.AUTOMODE_DECISION_LOG")
		if !ok || e.Original != original {
			t.Fatalf("%s: original not recorded: %+v", original, e)
		}
		if got := envOf(t, res)["AUTOMODE_DECISION_LOG"]; got != "1" {
			t.Fatalf("%s: feature value not placed: %v", original, got)
		}
		p.Features = nil
		res2 := plan(t, p, d, launch.Doc{Files: map[string]launch.FileDoc{"settings.json": launch.ParseFileDoc("settings.json", res.Writes()["settings.json"])}}, res.NewRecord)
		var m struct {
			Env map[string]json.RawMessage `json:"env"`
		}
		if err := json.Unmarshal(res2.Writes()["settings.json"], &m); err != nil {
			t.Fatal(err)
		}
		if got, has := m.Env["AUTOMODE_DECISION_LOG"]; !has || string(got) != original {
			t.Errorf("%s: disable left %q (present %v), want the original restored", original, got, has)
		}
	}

	// TOML: an explicit empty string in config.toml is restored too.
	dc := builtin(t, "codex")
	p := codexFeatureProfile(t, map[string]string{"traces": "on", "logs": "on", "endpoint": "https://e"})
	res := plan(t, p, dc, codexDoc(t, "[otel]\nexporter = \"\"\n"), launch.Record{})
	if e, _ := res.NewRecord.Get("config.toml", "otel.exporter"); !e.HasOriginal() {
		t.Fatalf("empty TOML original not recorded: %+v", e)
	}
	p.Features = nil
	res2 := plan(t, p, dc, codexDoc(t, string(res.Writes()["config.toml"])), res.NewRecord)
	if got := tomlGet(t, res2.Writes()["config.toml"], "otel", "exporter"); got != "" {
		t.Errorf("empty TOML original not restored: %v", got)
	}
}

// FINDING-46: a record written before Original existed kept the whole original
// under the empty Replaced key; Load moves it to Original, and a disable still
// restores it.
func TestRecordMigratesLegacyWholeOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.json")
	legacy := `{"format_version":1,"entries":[` +
		`{"file":"config.toml","location":"model_providers.p.auth","replaced":{"env_key":"\"K\""}},` +
		`{"file":"settings.json","location":"env.AUTOMODE_DECISION_LOG","replaced":{"":"\"console\""}}]}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, err := launch.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []launch.Entry{
		{File: "config.toml", Location: "model_providers.p.auth", Replaced: map[string]string{"env_key": `"K"`}},
		{File: "settings.json", Location: "env.AUTOMODE_DECISION_LOG", Original: `"console"`},
	}
	if !reflect.DeepEqual(rec.Entries, want) {
		t.Fatalf("migrated entries = %+v, want %+v", rec.Entries, want)
	}

	// The in-memory planner migrates as well, and restores the legacy original.
	p := loginProfile(profile.ShareContent)
	legacyRec := launch.Record{FormatVersion: 1, Entries: []launch.Entry{{File: "settings.json", Location: "env.AUTOMODE_DECISION_LOG", Replaced: map[string]string{"": `"console"`}}}}
	res := plan(t, p, builtin(t, "claude"), settingsDoc(t, `{"env":{"AUTOMODE_DECISION_LOG":"1"}}`), legacyRec)
	if got := envOf(t, res)["AUTOMODE_DECISION_LOG"]; got != "console" {
		t.Errorf("legacy original not restored: %v", got)
	}
}

// FINDING-41/42/43: the feature env entries the folder places are listed in the
// APROFILE_SET_VARS the folder carries, also for a profile with no launch
// variable of its own, so a profile launched from inside the session clears them.
func TestPlanFeatureEnvListedInSetVars(t *testing.T) {
	d := builtin(t, "claude")
	p := loginProfile(profile.ShareContent)
	p.Features = []profile.FeatureState{
		{Feature: "automode-log"},
		{Feature: "telemetry", Params: map[string]string{"traces": "on", "logs": "on", "endpoint": "https://collector-a"}},
	}
	doc := settingsDoc(t, `{}`)
	res := plan(t, p, d, doc, launch.Record{})
	setVars, _ := envOf(t, res)["APROFILE_SET_VARS"].(string)
	got := strings.Fields(setVars)
	want := append([]string{"AUTOMODE_DECISION_LOG"}, d.FeatureEnvNames("telemetry")...)
	for _, name := range want {
		if !strings.Contains(" "+setVars+" ", " "+name+" ") {
			t.Errorf("APROFILE_SET_VARS %q lacks %s", setVars, name)
		}
	}
	names, folder := launch.SetVars(p, d, doc, launch.Decide(p, d, doc))
	if !folder || !reflect.DeepEqual(names, got) {
		t.Errorf("SetVars = %v (folder %v), the folder places %v", names, folder, got)
	}

	// Disabling every feature removes the list again (nothing else needs it).
	p.Features = nil
	res2 := plan(t, p, d, launch.Doc{Files: map[string]launch.FileDoc{"settings.json": launch.ParseFileDoc("settings.json", res.Writes()["settings.json"])}}, res.NewRecord)
	if _, has := envOf(t, res2)["APROFILE_SET_VARS"]; has {
		t.Error("APROFILE_SET_VARS still placed after the features were disabled")
	}
	if _, folder := launch.SetVars(p, d, doc, launch.Decide(p, d, doc)); folder {
		t.Error("SetVars says the folder carries the list without any entry")
	}
}
