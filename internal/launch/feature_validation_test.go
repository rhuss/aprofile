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

func TestPlanRejectsHarnessInvalidStoredFeatureBeforeRemovingEntries(t *testing.T) {
	d := builtin(t, "codex")
	p := codexFeatureProfile(t, map[string]string{"traces": "on", "endpoint": "https://e"})
	good := plan(t, p, d, codexDoc(t, ""), launch.Record{})
	p.Features[0].Params["protocol"] = "http/protobuf"
	res, err := launch.Plan(p, d, codexDoc(t, string(good.Writes()["config.toml"])), good.NewRecord)
	if err == nil {
		t.Fatalf("invalid stored protocol silently planned changes: %+v", res.Steps)
	}
	for _, want := range []string{"http/protobuf", "codex", "aprofile features codex/work-glm"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if len(res.Writes()) != 0 {
		t.Errorf("invalid state planned writes: %v", res.Writes())
	}
}

// FINDING-32/34: a stored telemetry state without an endpoint, or with both
// signals off, passed the param check, resolved no value for its rules and was
// planned as a removal of every placed entry while the feature still showed as
// enabled. It must be an error naming the param and the fix, with no step.
func TestPlanRejectsStoredFeatureBreakingConstraintsBeforeRemovingEntries(t *testing.T) {
	type harnessCase struct {
		name    string
		def     *harness.Definition
		profile func(map[string]string) *profile.Profile
		doc     func(string) launch.Doc
		file    string
	}
	harnesses := []harnessCase{
		{"claude", builtin(t, "claude"), func(m map[string]string) *profile.Profile { return featureProfile(t, m) },
			func(s string) launch.Doc { return settingsDoc(t, s) }, "settings.json"},
		{"codex", builtin(t, "codex"), func(m map[string]string) *profile.Profile { return codexFeatureProfile(t, m) },
			func(s string) launch.Doc { return codexDoc(t, s) }, "config.toml"},
	}
	corruptions := []struct {
		name   string
		mutate func(map[string]string)
		want   []string
	}{
		{"endpoint deleted", func(m map[string]string) { delete(m, "endpoint") }, []string{"endpoint"}},
		{"endpoint empty", func(m map[string]string) { m["endpoint"] = "" }, []string{"endpoint"}},
		{"both signals off", func(m map[string]string) { m["traces"], m["logs"] = "off", "off" }, []string{"traces", "logs"}},
	}
	for _, h := range harnesses {
		for _, c := range corruptions {
			t.Run(h.name+"/"+c.name, func(t *testing.T) {
				p := h.profile(map[string]string{"traces": "on", "logs": "on", "endpoint": "https://otlp.example.com"})
				empty := "{}"
				if h.file == "config.toml" {
					empty = ""
				}
				good := plan(t, p, h.def, h.doc(empty), launch.Record{})
				placed := string(good.Writes()[h.file])
				c.mutate(p.Features[0].Params)
				if err := launch.ValidateFeatures(h.def, p); err == nil {
					t.Fatal("ValidateFeatures accepted the invalid stored state")
				}
				res, err := launch.Plan(p, h.def, h.doc(placed), good.NewRecord)
				if err == nil {
					t.Fatalf("invalid stored state planned as a disable: %+v", res.Steps)
				}
				for _, want := range append(c.want, "telemetry", "aprofile features "+p.ID()) {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error %q lacks %q", err, want)
					}
				}
				if len(res.Steps) != 0 || len(res.Writes()) != 0 {
					t.Errorf("invalid state planned steps %+v, writes %v", res.Steps, res.Writes())
				}
				if got := launch.FeatureDesired(h.def, p); len(got) != 0 {
					t.Errorf("FeatureDesired resolved entries for an invalid state: %+v", got)
				}
			})
		}
	}
}

// FINDING-34/35: a harnesses.d mapping whose switch has no case for a value the
// mapping accepts (the loader rejects it; an in-memory definition can still hold
// it) must be an error naming the param, never a silent removal.
func TestPlanRejectsSwitchValueWithoutCase(t *testing.T) {
	d := *builtin(t, "codex")
	p := codexFeatureProfile(t, map[string]string{"traces": "on", "logs": "on", "endpoint": "https://e", "protocol": "otlp-grpc"})
	good := plan(t, p, &d, codexDoc(t, ""), launch.Record{})
	fm := d.Features["telemetry"]
	place := make([]harness.FeaturePlace, len(fm.Place))
	for i, r := range fm.Place {
		if r.Value.Switch != "" {
			cases := map[string]harness.FeatureValue{}
			for k, v := range r.Value.Cases {
				if k != "otlp-grpc" {
					cases[k] = v
				}
			}
			r.Value.Cases = cases
		}
		place[i] = r
	}
	fm.Place = place
	d.Features = map[string]harness.FeatureMapping{"telemetry": fm}
	res, err := launch.Plan(p, &d, codexDoc(t, string(good.Writes()["config.toml"])), good.NewRecord)
	if err == nil {
		t.Fatalf("a switch value without a case planned changes: %+v", res.Steps)
	}
	for _, want := range []string{"protocol", "otlp-grpc", "aprofile features codex/work-glm"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if len(res.Steps) != 0 {
		t.Errorf("planned steps: %+v", res.Steps)
	}
}

// FINDING-40: feature state on a profile at share level all (stored outside
// edit) is an inconsistent state the planner reports, naming the way out, before
// it derives any placement; Codex's config.toml is owned and never hits the
// linked-file guard, so without the check sync kept placing telemetry.
func TestPlanRejectsFeatureStateAtShareLevelAll(t *testing.T) {
	d := builtin(t, "codex")
	p := codexFeatureProfile(t, map[string]string{"traces": "on", "logs": "on", "endpoint": "https://e"})
	p.Share = profile.ShareAll
	res, err := launch.Plan(p, d, codexDoc(t, ""), launch.Record{})
	if err == nil {
		t.Fatalf("feature state at share level all planned: %+v", res.Steps)
	}
	for _, want := range []string{"share level all", "telemetry", "aprofile edit codex/work-glm --share all", "--share content"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if len(res.Writes()) != 0 {
		t.Errorf("planned writes: %v", res.Writes())
	}
}

// R3-8: record entries left from an older definition in a file of another
// format (here old.jsonc) that is gone, and that the definition no longer
// names, are dropped from the record instead of blocking every plan. A file of
// that format that still exists is refused as before (TestPlanRefusesFileOfUnknownFormat
// covers a file the definition names).
func TestPlanDropsStaleRecordEntriesInGoneFileOfUnknownFormat(t *testing.T) {
	d := builtin(t, "claude")
	p := claudeProfile(t)
	rec := launch.Record{FormatVersion: launch.RecordFormatVersion, Entries: []launch.Entry{
		{File: "old.jsonc", Location: "env.X"}, {File: "old.jsonc", Location: "env.Y"}}}
	res, err := launch.Plan(p, d, settingsDoc(t, `{}`), rec)
	if err != nil {
		t.Fatalf("stale entries of a gone file blocked the plan: %v", err)
	}
	for _, e := range res.NewRecord.Entries {
		if e.File == "old.jsonc" {
			t.Errorf("the new record keeps a stale entry: %+v", e)
		}
	}
	removed := 0
	for _, s := range res.Steps {
		if s.File == "old.jsonc" && s.Kind == launch.StepRemove {
			removed++
		}
	}
	if removed != 2 {
		t.Errorf("want one remove step per stale entry, got %+v", res.Steps)
	}
	if _, ok := res.Writes()["old.jsonc"]; ok {
		t.Error("planned a write into the gone file")
	}

	doc := settingsDoc(t, `{}`)
	doc.Files["old.jsonc"] = launch.ParseFileDoc("old.jsonc", []byte(`{"env":{"X":"1"}}`))
	if _, err := launch.Plan(p, d, doc, rec); err == nil || !strings.Contains(err.Error(), "old.jsonc") {
		t.Errorf("a file of unknown format that still exists must be refused, got %v", err)
	}

	// A real run saves the record without them, and the next run is a no-op.
	e := newApplyEnv(t)
	if err := os.WriteFile(filepath.Join(e.cfg, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := rec.Save(e.rec); err != nil {
		t.Fatal(err)
	}
	if _, err := applyProfile(p, d, e.cfg, e.rec, false); err != nil {
		t.Fatalf("apply: %v", err)
	}
	saved, err := launch.Load(e.rec)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Has("old.jsonc", "env.X") || saved.Has("old.jsonc", "env.Y") {
		t.Errorf("the saved record keeps the stale entries: %+v", saved)
	}
	again, err := applyProfile(p, d, e.cfg, e.rec, true)
	if err != nil || again.Stale() {
		t.Errorf("the next run is not a no-op: %v %+v", err, again.Steps)
	}
}

// R2-15: the planner switches on the file format and never parses or writes a
// file that is neither JSON nor TOML as JSON (the loader rejects such a
// folder_launch file; a record entry left from an older definition can still
// name one). Nothing is written and the error names the file.
func TestPlanRefusesFileOfUnknownFormat(t *testing.T) {
	d := *builtin(t, "claude")
	d.FolderLaunch = &harness.FolderLaunch{Env: "settings.jsonc#env"}
	p := claudeProfile(t)
	fd := launch.ParseFileDoc("settings.jsonc", []byte(`{}`))
	if fd.Err == nil || fd.JSON != nil {
		t.Fatalf("ParseFileDoc parsed a .jsonc file: %+v", fd)
	}
	for name, doc := range map[string]launch.Doc{
		"existing": {Files: map[string]launch.FileDoc{"settings.jsonc": fd}},
		"absent":   {Files: map[string]launch.FileDoc{}},
	} {
		res, err := launch.Plan(p, &d, doc, launch.Record{})
		if err == nil || !strings.Contains(err.Error(), "settings.jsonc") || !strings.Contains(err.Error(), "not a .json or .toml file") {
			t.Errorf("%s: want an error naming the file and its format, got %v", name, err)
		}
		if len(res.Writes()) != 0 {
			t.Errorf("%s: planned writes into a file of unknown format: %v", name, res.Writes())
		}
	}
	rec := launch.Record{Entries: []launch.Entry{{File: "old.jsonc", Location: "env.X"}}}
	doc := launch.Doc{Files: map[string]launch.FileDoc{"old.jsonc": launch.ParseFileDoc("old.jsonc", []byte(`{"env":{"X":"1"}}`))}}
	if _, err := launch.WithoutPlacements(&d, doc, rec); err == nil {
		t.Error("WithoutPlacements read a file of unknown format as JSON")
	}
}
