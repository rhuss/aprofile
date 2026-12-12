package sync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/secret"
	"github.com/rhuss/aprofile/internal/testutil"
)

// toyLaunchDef is a harness whose folder carries the model variable in
// settings.json and whose exec hook declares the env operation.
const toyLaunchDef = "name: toy\nbinary: sh\nwrapper_prefix: toy\nconfig_env:\n  TOY_DIR: \".\"\nmodel_var: TOY_MODEL\n" +
	"classification:\n  - { entry: settings.json, layer: settings }\n" +
	"folder_launch:\n  env: settings.json#env\n" +
	"exec_hook:\n  operations: [env]\n"

// R2-1: sync lists the profiles before it takes a profile's launch lock. A copy
// that saves the profile in between (here: the exec hook's env operation, which
// runs after the listing, saves a new model) must not be planned from the stale
// profile: sync places nothing for it and reports a problem; the next sync places
// the profile as stored.
func TestSyncRevalidatesProfileUnderLaunchLock(t *testing.T) {
	paths, set, store := setup(t, map[string]string{"toy": toyLaunchDef})
	stale := &profile.Profile{Harness: "toy", Name: "work", Share: profile.ShareContent, Model: "stale-model"}
	current := &profile.Profile{Harness: "toy", Name: "work", Share: profile.ShareContent, Model: "current-model"}
	if err := store.Save(current); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(t.TempDir(), "next.yaml")
	data, err := os.ReadFile(store.Path("toy", "work"))
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, next, string(data))
	if err := store.Save(stale); err != nil {
		t.Fatal(err)
	}
	hookDir := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))[0]
	hook := filepath.Join(hookDir, harness.HookExecutable("toy"))
	testutil.WriteFile(t, hook, "#!/bin/sh\ncat >/dev/null\ncp "+secret.ShellQuote(next)+" "+secret.ShellQuote(store.Path("toy", "work"))+"\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := Run(paths, set, store, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(paths.ProfileConfigDir("toy", "work"), "settings.json")
	if env := envOf(t, settings); env["TOY_MODEL"] == "stale-model" {
		t.Fatalf("sync placed the profile it listed before another command saved it: %v", env)
	}
	if count(res.Problems, "toy/work was changed by another aprofile command") != 1 {
		t.Errorf("want a problem naming the changed profile:\n%s", strings.Join(res.Problems, "\n"))
	}

	res, err = Run(paths, set, store, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.HasProblems() {
		t.Fatalf("second sync: %v", res.Problems)
	}
	if env := envOf(t, settings); env["TOY_MODEL"] != "current-model" {
		t.Errorf("the next sync should place the stored profile: %v", env)
	}
}

// R3-4: a profile whose stored feature state has several invalid params loads
// with one warning per param. Loading it again under the launch lock must not
// take it for a profile another command saved, on any run.
func TestSyncKeepsProfileWithInvalidFeatureParams(t *testing.T) {
	paths, set, store := setup(t, map[string]string{"toy": toyLaunchDef})
	testutil.WriteFile(t, store.Path("toy", "work"), "harness: toy\nname: work\nshare: content\nmodel: m1\nfeatures:\n"+
		"  - feature: telemetry\n    params:\n      aaa: x\n      bbb: y\n      ccc: z\n      ddd: w\n")
	hookDir := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))[0]
	hook := filepath.Join(hookDir, harness.HookExecutable("toy"))
	testutil.WriteFile(t, hook, "#!/bin/sh\ncat >/dev/null\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		res, err := Run(paths, set, store, nil, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if n := count(res.Problems, "changed by another aprofile command"); n != 0 {
			t.Fatalf("sync %d took the unchanged profile for a changed one:\n%s", i, strings.Join(res.Problems, "\n"))
		}
	}
	settings := filepath.Join(paths.ProfileConfigDir("toy", "work"), "settings.json")
	if env := envOf(t, settings); env["TOY_MODEL"] != "m1" {
		t.Errorf("the profile's model is not placed: %v", env)
	}
}

// R2-23: sync --dry-run renders the expected wrapper from the same projected
// files the launch plan uses. A synced Codex profile that lost its config.toml
// gets it back from the default setup, whose selected provider lets the folder
// carry the key: the preview plans the auth block and must not report a wrapper
// rewrite the real sync does not make.
func TestSyncDryRunRendersWrapperFromProjectedFiles(t *testing.T) {
	h := testutil.HermeticHome(t)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	set, err := harness.LoadBuiltins()
	if err != nil {
		t.Fatal(err)
	}
	store := profile.NewStore(paths)
	testutil.WriteFile(t, filepath.Join(h.Root, ".codex", "config.toml"),
		"model_provider = \"gw\"\n\n[model_providers.gw]\nname = \"gw\"\nbase_url = \"http://127.0.0.1:1\"\nenv_key = \"OPENAI_API_KEY\"\n")
	ref, err := secret.ParseReference("file:" + filepath.Join(h.Root, "keys", "codex"))
	if err != nil {
		t.Fatal(err)
	}
	p := &profile.Profile{Harness: "codex", Name: "work", Share: profile.ShareContent, AuthKind: "api-key",
		AuthRefs: map[string]secret.Reference{"OPENAI_API_KEY": ref}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	if res, err := Run(paths, set, store, nil, Options{}); err != nil || res.HasProblems() {
		t.Fatalf("first sync: %v %v", err, res.Problems)
	}
	cfg := filepath.Join(paths.ProfileConfigDir("codex", "work"), "config.toml")
	if data, err := os.ReadFile(cfg); err != nil || !strings.Contains(string(data), "auth") {
		t.Fatalf("the first sync did not place the auth block: %s %v", data, err)
	}
	if err := os.Remove(cfg); err != nil {
		t.Fatal(err)
	}

	res, err := Run(paths, set, store, nil, Options{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	pp := planOf(t, res, "codex/work")
	planned := false
	for _, s := range pp.ConfigDir.Steps {
		if s.Action == ActionLaunchSet && s.Note == "model_providers.gw.auth" {
			planned = true
		}
	}
	if !planned {
		t.Fatalf("the dry run does not plan the auth block in the projected config.toml: %+v", pp.ConfigDir.Steps)
	}
	if pp.Wrapper.Action != ActionUnchanged {
		t.Errorf("dry-run wrapper action = %s; the real sync leaves the wrapper unchanged", pp.Wrapper.Action)
	}

	res, err = Run(paths, set, store, nil, Options{})
	if err != nil || res.HasProblems() {
		t.Fatalf("real sync: %v %v", err, res.Problems)
	}
	if pp := planOf(t, res, "codex/work"); pp.Wrapper.Action != ActionUnchanged {
		t.Errorf("real sync wrapper action = %s", pp.Wrapper.Action)
	}
}

// R3-9: a config patch of the definition changes the provider a restored
// config.toml selects. The real sync copies the file from the default setup and
// then patches it, so the dry run plans the launch entries and renders the
// wrapper from the patched projection: the default selects the custom gw
// provider (whose auth block the folder could carry), the patch selects the
// built-in openai provider, and the preview must match the real run.
func TestSyncDryRunProjectsConfigPatches(t *testing.T) {
	h := testutil.HermeticHome(t)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	set, err := harness.LoadBuiltins()
	if err != nil {
		t.Fatal(err)
	}
	def, ok := set.Get("codex")
	if !ok {
		t.Fatal("no codex definition")
	}
	def.ConfigPatches = []harness.ConfigPatch{{File: "config.toml", Merge: map[string]any{"model_provider": "openai"}}}
	store := profile.NewStore(paths)
	testutil.WriteFile(t, filepath.Join(h.Root, ".codex", "config.toml"),
		"model_provider = \"gw\"\n\n[model_providers.gw]\nname = \"gw\"\nbase_url = \"http://127.0.0.1:1\"\nenv_key = \"OPENAI_API_KEY\"\n")
	ref, err := secret.ParseReference("file:" + filepath.Join(h.Root, "keys", "codex"))
	if err != nil {
		t.Fatal(err)
	}
	p := &profile.Profile{Harness: "codex", Name: "work", Share: profile.ShareContent, AuthKind: "api-key",
		AuthRefs: map[string]secret.Reference{"OPENAI_API_KEY": ref}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	if res, err := Run(paths, set, store, nil, Options{}); err != nil || res.HasProblems() {
		t.Fatalf("first sync: %v %v", err, res.Problems)
	}
	cfg := filepath.Join(paths.ProfileConfigDir("codex", "work"), "config.toml")
	data, err := os.ReadFile(cfg)
	if err != nil || !strings.Contains(string(data), `model_provider = 'openai'`) && !strings.Contains(string(data), `model_provider = "openai"`) {
		t.Fatalf("the first sync did not patch the provider: %s %v", data, err)
	}
	if err := os.Remove(cfg); err != nil {
		t.Fatal(err)
	}

	launchSteps := func(pp ProfilePlan) []string {
		var out []string
		for _, s := range pp.ConfigDir.Steps {
			if strings.HasPrefix(s.Action, "launch-") {
				out = append(out, s.Action+" "+s.Note)
			}
		}
		return out
	}
	res, err := Run(paths, set, store, nil, Options{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	dry := planOf(t, res, "codex/work")
	res, err = Run(paths, set, store, nil, Options{})
	if err != nil || res.HasProblems() {
		t.Fatalf("real sync: %v %v", err, res.Problems)
	}
	real := planOf(t, res, "codex/work")
	if got, want := strings.Join(launchSteps(dry), "\n"), strings.Join(launchSteps(real), "\n"); got != want {
		t.Errorf("dry-run launch steps differ from the real run:\ndry run:\n%s\nreal run:\n%s", got, want)
	}
	if dry.Wrapper.Action != real.Wrapper.Action {
		t.Errorf("dry-run wrapper action = %s, real run = %s", dry.Wrapper.Action, real.Wrapper.Action)
	}
}

func planOf(t *testing.T, res *Result, id string) ProfilePlan {
	t.Helper()
	for _, pp := range res.Profiles {
		if pp.Profile == id {
			return pp
		}
	}
	t.Fatalf("no plan for %s", id)
	return ProfilePlan{}
}

func envOf(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	env, _ := m["env"].(map[string]any)
	return env
}
