package launch_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
	"github.com/rhuss/aprofile/internal/wrapper"
)

// Spec 010 DD 5: a settings file below a leaking link. nestedSettings keeps its
// settings in conf/settings.json, with conf an unclassified container.
func nestedSettings(t *testing.T) *harness.Definition {
	t.Helper()
	set := harness.LoadFromBytes(map[string][]byte{"nest.yaml": []byte(`name: nest
binary: nest
wrapper_prefix: nest
config_env: { NEST_HOME: "." }
default_config_location: "~/.nest"
model_var: NEST_MODEL
default_auth_kind: login
auth_kinds:
  - { name: login, vars: {} }
auth_clears: [NEST_SWITCH]
folder_launch: { env: "conf/settings.json#env" }
classification:
  - { entry: "conf/settings.json", layer: settings }
features:
  automode-log:
    place:
      - { file: conf/settings.json, location: env.NEST_NO_TELEMETRY, value: "1" }
`)})
	def, ok := set.Get("nest")
	if !ok {
		t.Fatal(set.Errors())
	}
	return def
}

func TestSettingsBelowLeakingLink(t *testing.T) {
	def := nestedSettings(t)
	feature := def.SupportedFeatures()[0]
	p := &profile.Profile{Harness: "nest", Name: "w", Share: profile.ShareContent, AuthKind: "login", Model: "m",
		Features: []profile.FeatureState{{Feature: feature}}}
	dir, recPath := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "w.json")
	settings := filepath.Join(dir, "conf", "settings.json")
	testutil.WriteFile(t, settings, `{"a":1}`)
	if _, err := launch.ApplyWith(p, def, dir, recPath, launch.ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	placed, err := os.ReadFile(settings)
	if err != nil || !strings.Contains(string(placed), "NEST_NO_TELEMETRY") {
		t.Fatalf("setup: %s %v", placed, err)
	}
	rec, _ := launch.Load(recPath)
	wrapperBefore, err := wrapper.RenderWith(p, def, dir, wrapper.RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}

	// conf becomes a link to a place whose settings set entries of their own.
	target := t.TempDir()
	const theirs = `{"env":{"NEST_MODEL":"theirs"}}`
	testutil.WriteFile(t, filepath.Join(target, "settings.json"), theirs)
	if err := os.RemoveAll(filepath.Join(dir, "conf")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "conf")); err != nil {
		t.Fatal(err)
	}
	for _, dry := range []bool{true, false} {
		res, err := launch.ApplyWith(p, def, dir, recPath, launch.ApplyOptions{DryRun: dry})
		if err != nil || len(res.Steps)+len(res.Unplaced)+len(res.Notes) != 0 || !reflect.DeepEqual(res.NewRecord.Entries, rec.Entries) {
			t.Errorf("dry run %v: %+v, %v", dry, res, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(target, "settings.json")); string(b) != theirs {
		t.Errorf("written through the link: %s", b)
	}
	st, err := launch.StatusWith(p, def, dir, recPath, nil, nil)
	if err != nil || st.Sync != launch.SyncSynced || len(st.Unplaced) != 0 || st.LeakingDirs["conf/settings.json"] != "conf" {
		t.Errorf("status: %+v, %v", st, err)
	}
	for _, w := range st.Folder().WrapperOnly {
		if text := launch.ReasonText(w.Reason, p, def); !strings.Contains(text, "directory conf is a link") || strings.Contains(text, "share level") {
			t.Errorf("%s: %s", w.SettingName(), text)
		}
	}
	if len(st.Folder().WrapperOnly) != 2 { // the model and the auth clearing
		t.Errorf("wrapper-only: %+v", st.Folder().WrapperOnly)
	}

	// The dry run of a repair: conf is an empty directory and the preparation creates
	// the settings file, so the entries and the wrapper are those of the real run.
	projected := func(file string) ([]byte, bool) { return []byte(`{"a":1}`), file == "conf/settings.json" }
	res, err := launch.ApplyWith(p, def, dir, recPath, launch.ApplyOptions{DryRun: true, Projected: projected, Repaired: []string{"conf"}})
	if err != nil {
		t.Fatal(err)
	}
	script, err := wrapper.RenderWith(p, def, dir, wrapper.RenderOptions{Projected: projected, Repaired: []string{"conf"}})
	if err != nil || script != wrapperBefore {
		t.Errorf("wrapper after the repair differs (%v):\n%s", err, script)
	}
	if err := os.Remove(filepath.Join(dir, "conf")); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, settings, `{"a":1}`)
	if err := launch.ForgetRepaired(recPath, []string{"conf"}); err != nil { // as sync does before a repair
		t.Fatal(err)
	}
	real, err := launch.ApplyWith(p, def, dir, recPath, launch.ApplyOptions{})
	if err != nil || len(real.Steps) == 0 || !reflect.DeepEqual(res.Steps, real.Steps) {
		t.Errorf("dry run %+v, real run %+v, %v", res.Steps, real.Steps, err)
	}
	if b, _ := os.ReadFile(settings); string(b) != string(placed) {
		t.Errorf("settings after the repair: %s", b)
	}
}

// A file that is itself a link, or one below a link the profile has on purpose, is
// still the default setup's, not a leaking directory's.
func TestLinkedAtOnlyForDirectories(t *testing.T) {
	def := builtin(t, "claude")
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "settings.json")
	testutil.WriteFile(t, target, "{}")
	if err := os.Symlink(target, filepath.Join(dir, "settings.json")); err != nil {
		t.Fatal(err)
	}
	fd := launch.ReadDoc(def, dir).Files["settings.json"]
	if !fd.Linked || fd.LinkedAt != "" {
		t.Errorf("%+v", fd)
	}
	if (layer.HistoryOf(nil) != layer.HistoryMode{}) {
		t.Error("a nil profile is isolated")
	}
}
