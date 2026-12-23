package sync

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
)

func setup(t *testing.T, defs map[string]string) (*config.Paths, *harness.Set, *profile.Store) {
	t.Helper()
	testutil.HermeticHome(t)
	t.Setenv("PATH", t.TempDir()+string(os.PathListSeparator)+"/usr/bin:/bin")
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for name, src := range defs {
		files[name+".yaml"] = []byte(src)
	}
	set := harness.LoadFromBytes(files)
	return paths, set, profile.NewStore(paths)
}

func count(list []string, sub string) int {
	n := 0
	for _, s := range list {
		if strings.Contains(s, sub) {
			n++
		}
	}
	return n
}

func hookDef(ops string) string {
	return "name: hooky\nbinary: sh\nwrapper_prefix: hooky\nconfig_env:\n  HOOKY_DIR: \".\"\nexec_hook:\n  operations: [" + ops + "]\n"
}

// Prod8: a declared hook that is not installed is reported once per harness and
// operation in the run's notes, not once per profile; each profile's plan still
// carries it.
func TestSyncReportsMissingHookOncePerHarness(t *testing.T) {
	paths, set, store := setup(t, map[string]string{"hooky": hookDef("pre-launch, write-config")})
	for _, n := range []string{"pa", "pb", "pc"} {
		if err := store.Save(&profile.Profile{Harness: "hooky", Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Run(paths, set, store, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(res.Notes, "aprofile-harness-hooky"); n != 2 {
		t.Errorf("want one note per missing operation (pre-launch, write-config), got %d:\n%s", n, strings.Join(res.Notes, "\n"))
	}
	for _, pp := range res.Profiles {
		if count(pp.Notes, "aprofile-harness-hooky") != 2 {
			t.Errorf("profile %s plan should carry both notes: %v", pp.Profile, pp.Notes)
		}
	}
}

// Prod8: a missing env hook fails every profile of the harness (wrappers kept), but
// the run reports it once.
func TestSyncReportsMissingEnvHookOncePerHarness(t *testing.T) {
	paths, set, store := setup(t, map[string]string{"hooky": hookDef("env")})
	for _, n := range []string{"pa", "pb"} {
		if err := store.Save(&profile.Profile{Harness: "hooky", Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Run(paths, set, store, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(res.Problems, "aprofile-harness-hooky"); n != 1 {
		t.Errorf("want the missing env hook reported once, got %d:\n%s", n, strings.Join(res.Problems, "\n"))
	}
	for _, pp := range res.Profiles {
		if pp.Status != StatusFailed || count(pp.Problems, "aprofile-harness-hooky") != 1 {
			t.Errorf("profile %s: status %s problems %v; want failed with the hook problem", pp.Profile, pp.Status, pp.Problems)
		}
	}
}

// CodeRabbit: wrappers of a harness without a usable definition are kept only while a
// profile (loaded or failing to load) still names that harness; otherwise they are
// stale and removed.
func TestSyncKeepsWrappersOfUnresolvedHarnessOnlyWithProfiles(t *testing.T) {
	paths, set, store := setup(t, map[string]string{"hooky": hookDef("auth-status")})
	if err := os.MkdirAll(paths.BinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, h string) {
		testutil.WriteFile(t, filepath.Join(paths.BinDir, name), "#!/bin/sh\n# aprofile:wrapper harness="+h+" profile=px\n")
	}
	write("gone-px", "gone")     // no definition, no profile: stale
	write("orphan-px", "orphan") // no definition, but a profile names it: kept
	write("broken-px", "broken") // no definition, a profile that fails to load names it: kept
	if err := store.Save(&profile.Profile{Harness: "orphan", Name: "px"}); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, store.Path("broken", "px"), "harness: [not valid\n")

	res, err := Run(paths, set, store, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.WrappersRemoved, ",") != "gone-px" {
		t.Errorf("removed = %v, want [gone-px]", res.WrappersRemoved)
	}
	for _, kept := range []string{"orphan-px", "broken-px"} {
		if _, err := os.Stat(filepath.Join(paths.BinDir, kept)); err != nil {
			t.Errorf("%s must be kept: %v", kept, err)
		}
	}
}

// M9: a profile whose file fails to load still claims its wrapper name, so a loaded
// profile with the same wrapper name is skipped, not written over it.
func TestSyncWrapperClashCountsLoadFailures(t *testing.T) {
	paths, set, store := setup(t, map[string]string{
		"ha": "name: ha\nbinary: sh\nwrapper_prefix: foo\nconfig_env:\n  A_DIR: \".\"\n",
		"hb": "name: hb\nbinary: sh\nwrapper_prefix: foo-bar\nconfig_env:\n  B_DIR: \".\"\n",
	})
	if err := store.Save(&profile.Profile{Harness: "ha", Name: "bar-px"}); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, store.Path("hb", "px"), "harness: [not valid\n")

	res, err := Run(paths, set, store, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.BinDir, "foo-bar-px")); err == nil {
		t.Error("the loaded profile's wrapper must not be written over the failing profile's wrapper name")
	}
	if count(res.Problems, `"foo-bar-px"`) != 1 || count(res.Problems, "hb/px") == 0 {
		t.Errorf("want a clash problem naming the wrapper and hb/px:\n%s", strings.Join(res.Problems, "\n"))
	}
}

// linkedDef keeps everything sync writes in the unclassified container conf:
// settings with launch entries and a config patch, hooks and a skills directory. The
// exec hook writes there too.
const linkedDef = `name: nest
binary: sh
wrapper_prefix: nest
config_env: { NEST_HOME: "." }
default_config_location: "~/.nest"
model_var: NEST_MODEL
default_auth_kind: login
auth_kinds: [{ name: login, vars: {} }]
auth_clears: [NEST_SWITCH]
folder_launch: { env: "conf/settings.json#env" }
classification:
  - { entry: "conf/settings.json", layer: settings }
  - { entry: "conf/skills/", layer: content }
  - { entry: "own/", layer: settings }
  - { entry: "notes/", layer: content }
config_patches:
  - { file: "conf/settings.json", merge: { patched: true } }
  - { file: "conf/absent.json", merge: { patched: true } }
hooks: { location: "conf/hooks.json#hooks", form: event-groups }
exec_hook: { operations: [write-config] }
`

// Spec 010 DD 6, SC-002: with a linked parent sync changes nothing below it and does
// not run write-config; with --fix-links the dry run lists what the real run does,
// launch entries, patches and recorded hooks included, and the next sync changes
// nothing.
func TestSyncLinkedParent(t *testing.T) {
	paths, set, store := setup(t, map[string]string{"nest": linkedDef})
	def, ok := set.Get("nest")
	if !ok {
		t.Fatal(set.Errors())
	}
	bin := t.TempDir()
	calls := filepath.Join(t.TempDir(), "calls")
	testutil.WriteFile(t, filepath.Join(bin, "aprofile-harness-nest"), "#!/bin/sh\necho \"$1\" >> '"+calls+"'\necho changed=false\n")
	if err := os.Chmod(filepath.Join(bin, "aprofile-harness-nest"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := filepath.Dir(def.DefaultPath("x"))
	testutil.WriteFile(t, filepath.Join(home, "conf", "settings.json"), `{"a":1}`)
	testutil.WriteFile(t, filepath.Join(home, "conf", "skills", "s", "SKILL.md"), "# s\n")
	testutil.WriteFile(t, filepath.Join(home, "notes", "n.md"), "# n\n")
	testutil.WriteFile(t, filepath.Join(paths.HooksDir(), "base.yaml"),
		"name: base\nbodies:\n  nest:\n    Stop: [{ matcher: m, hooks: [{ type: command, command: base-hook }] }]\n")
	p := &profile.Profile{Harness: "nest", Name: "work", Share: profile.ShareContent, AuthKind: "login", Model: "m", HookSets: []string{"base"}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	run := func(opts Options) *Result {
		t.Helper()
		res, err := Run(paths, set, store, nil, opts)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Problems) != 0 {
			t.Fatalf("problems: %v", res.Problems)
		}
		return res
	}
	run(Options{})
	dir := paths.ProfileConfigDir("nest", "work")
	// The user's own notes: a needs-confirm step at --relink, skipped by sync.
	if err := os.Remove(filepath.Join(dir, "notes")); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Join(dir, "notes", "mine.md"), "mine")
	settings, err := os.ReadFile(filepath.Join(dir, "conf", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(dir, "conf")
	if err := os.RemoveAll(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "conf"), link); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(home, "conf", "settings.json"))
	_ = os.Remove(calls)
	run(Options{}) // the wrapper takes over the settings the folder no longer carries
	for _, dry := range []bool{true, false} {
		res := run(Options{DryRun: dry})
		if res.Changed() || count(res.Notes, "leaking-link") != 1 || count(res.Notes, "exec hook write-config was not run") != 1 {
			t.Errorf("dry run %v: changes %v, notes %v", dry, res.Changes, res.Notes)
		}
		if n := count(res.Notes, "conf/") + count(res.Notes, "config patch"); n != 0 {
			t.Errorf("dry run %v: entries below the link are reported: %v", dry, res.Notes)
		}
	}
	if _, err := os.Stat(calls); err == nil {
		t.Error("write-config ran with a linked parent")
	}
	if b, _ := os.ReadFile(filepath.Join(home, "conf", "settings.json")); string(b) != string(before) {
		t.Errorf("the default setup changed: %s", b)
	}

	withoutHookSteps := func(res *Result) ([]StepPlan, []StepPlan) {
		var steps []StepPlan
		for _, s := range res.Profiles[0].ConfigDir.Steps {
			if s.Action != ActionWriteConfig {
				steps = append(steps, s)
			}
		}
		return steps, res.Profiles[0].Hooks
	}
	opts := Options{FixLinks: true, Relink: true}
	plan := run(Options{FixLinks: true, Relink: true, DryRun: true})
	real := run(opts)
	planSteps, planHooks := withoutHookSteps(plan)
	realSteps, realHooks := withoutHookSteps(real)
	if !reflect.DeepEqual(planSteps, realSteps) || !reflect.DeepEqual(planHooks, realHooks) {
		t.Errorf("dry run and real run differ:\nplan %+v\n     %+v\nreal %+v\n     %+v", planSteps, planHooks, realSteps, realHooks)
	}
	if len(realHooks) != 1 || count(real.Notes, "diverged") != 0 {
		t.Errorf("the recorded hook is placed again: %+v %v", realHooks, real.Notes)
	}
	if plan.Profiles[0].Wrapper != real.Profiles[0].Wrapper {
		t.Errorf("wrapper: plan %+v, real %+v", plan.Profiles[0].Wrapper, real.Profiles[0].Wrapper)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "conf", "settings.json")); string(b) != string(settings) {
		t.Errorf("settings after the repair:\n%s\nwant\n%s", b, settings)
	}
	if _, err := os.Stat(calls); err != nil {
		t.Error("write-config runs again after the repair")
	}
	if again := run(opts); again.Changed() {
		t.Errorf("the next sync changes nothing: %v", again.Changes)
	}
}

// Checkpoint 1: a run that repairs a linked parent and then fails must not leave a
// record that makes the next sync take the hooks below it for removed by hand.
func TestSyncRepairThenFailureKeepsHooksWanted(t *testing.T) {
	paths, set, store := setup(t, map[string]string{"nest": strings.Replace(linkedDef, "exec_hook: { operations: [write-config] }\n", "", 1)})
	def, ok := set.Get("nest")
	if !ok {
		t.Fatal(set.Errors())
	}
	testutil.WriteFile(t, filepath.Join(paths.HooksDir(), "base.yaml"),
		"name: base\nbodies:\n  nest:\n    Stop: [{ matcher: m, hooks: [{ type: command, command: base-hook }] }]\n")
	if err := store.Save(&profile.Profile{Harness: "nest", Name: "work", Share: profile.ShareContent, AuthKind: "login", HookSets: []string{"base"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(paths, set, store, nil, Options{}); err != nil {
		t.Fatal(err)
	}
	dir := paths.ProfileConfigDir("nest", "work")
	if err := os.RemoveAll(filepath.Join(dir, "conf")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "conf")); err != nil {
		t.Fatal(err)
	}
	// A step after the repair fails: own/ is copied, but one file cannot be read.
	if err := os.RemoveAll(filepath.Join(dir, "own")); err != nil {
		t.Fatal(err)
	}
	defaultOwn := def.DefaultPath("own")
	testutil.WriteFile(t, filepath.Join(defaultOwn, "f"), "x")
	if err := os.Chmod(filepath.Join(defaultOwn, "f"), 0); err != nil {
		t.Fatal(err)
	}
	res, err := Run(paths, set, store, nil, Options{FixLinks: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Problems) == 0 {
		t.Skip("the unreadable file was copied (running as root)")
	}
	if fi, err := os.Lstat(filepath.Join(dir, "conf")); err != nil || !fi.IsDir() {
		t.Fatalf("the link was repaired before the failure: %v %v", fi, err)
	}
	if err := os.Chmod(filepath.Join(defaultOwn, "f"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = Run(paths, set, store, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.HookChanges != 1 || count(res.Notes, "diverged") != 0 {
		t.Errorf("the hooks are placed again: %v %v", res.Changes, res.Notes)
	}
}

// A repair replaces the settings file as well, so what the launch record says about
// the old one no longer holds: disabling a feature later leaves the new copy's value,
// and a feature disabled while the directory was linked takes nothing out of it.
func TestSyncRepairForgetsLaunchRecord(t *testing.T) {
	const at = "NEST_LOG"
	def := strings.Replace(linkedDef, "exec_hook: { operations: [write-config] }\n", "", 1) +
		"features:\n  automode-log:\n    place:\n      - { file: conf/settings.json, location: env." + at + ", value: \"1\" }\n"
	for _, disableFirst := range []bool{false, true} {
		paths, set, store := setup(t, map[string]string{"nest": def})
		d, ok := set.Get("nest")
		if !ok {
			t.Fatal(set.Errors())
		}
		defaults := d.DefaultPath("conf/settings.json")
		testutil.WriteFile(t, defaults, `{"env":{"`+at+`":"old"}}`)
		p := &profile.Profile{Harness: "nest", Name: "work", Share: profile.ShareContent, AuthKind: "login",
			Features: []profile.FeatureState{{Feature: "automode-log"}}}
		run := func(opts Options) *Result {
			t.Helper()
			res, err := Run(paths, set, store, nil, opts)
			if err != nil || len(res.Problems) != 0 {
				t.Fatalf("%v %v", err, res.Problems)
			}
			return res
		}
		save := func() {
			t.Helper()
			if err := store.Save(p); err != nil {
				t.Fatal(err)
			}
		}
		save()
		run(Options{})
		testutil.WriteFile(t, defaults, `{"env":{"`+at+`":"new"}}`)
		link := filepath.Join(paths.ProfileConfigDir("nest", "work"), "conf")
		if err := os.RemoveAll(link); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Dir(defaults), link); err != nil {
			t.Fatal(err)
		}
		if disableFirst {
			p.Features = nil
			save()
		}
		plan, real := run(Options{FixLinks: true, DryRun: true}), run(Options{FixLinks: true})
		if !reflect.DeepEqual(plan.Changes, real.Changes) {
			t.Errorf("disable first %v: plan %+v, real %+v", disableFirst, plan.Changes, real.Changes)
		}
		p.Features = nil
		save()
		run(Options{})
		got, err := os.ReadFile(filepath.Join(link, "settings.json"))
		if err != nil || !strings.Contains(string(got), `"`+at+`": "new"`) {
			t.Errorf("disable first %v: want the default's new value: %s %v", disableFirst, got, err)
		}
	}
}

// A hook record that cannot be read stops the repair of its profile: the dry run says
// so as well, and the message names the way out.
func TestSyncRepairUnreadableHookRecord(t *testing.T) {
	paths, set, store := setup(t, map[string]string{"nest": strings.Replace(linkedDef, "exec_hook: { operations: [write-config] }\n", "", 1)})
	if err := store.Save(&profile.Profile{Harness: "nest", Name: "work", Share: profile.ShareContent, AuthKind: "login"}); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(paths.ProfileConfigDir("nest", "work"), "conf")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, paths.ManagedHooksPath("nest", "work"), "{bad")
	for _, dry := range []bool{true, false} {
		res, err := Run(paths, set, store, nil, Options{FixLinks: true, DryRun: dry})
		if err != nil {
			t.Fatal(err)
		}
		if count(res.Problems, "nothing was repaired") != 1 || count(res.Problems, "remove the record file") != 1 || len(res.Profiles[0].ConfigDir.Steps) != 0 {
			t.Errorf("dry run %v: problems %v, steps %v", dry, res.Problems, res.Profiles[0].ConfigDir.Steps)
		}
	}
}

// FR-017: a private directory that stays open is a problem, never a change.
func TestTightenPrivateDirsFailureIsProblem(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	data := filepath.Join(t.TempDir(), "aprofile")
	if err := os.MkdirAll(filepath.Join(data, "profiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(data, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(data, 0o755) })
	res := &Result{}
	tightenPrivateDirs(&config.Paths{DataDir: data}, false, res)
	if len(res.Problems) != 3 || !strings.Contains(res.Problems[0], "access for group and others could not be removed") {
		t.Errorf("problems: %q", res.Problems)
	}
	if len(res.PrivateDirs)+len(res.Changes) != 0 || res.Changed() || !res.HasProblems() {
		t.Errorf("a failure is reported as a change: %+v", res)
	}
}
