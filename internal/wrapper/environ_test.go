package wrapper_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/secret"
	"github.com/rhuss/aprofile/internal/wrapper"
)

// envySrc is a data-only harness with every part of the environment contract: a
// config_env redirect, model and endpoint variables, two auth kinds and auth_clears.
const envySrc = `name: envy
binary: env
wrapper_prefix: envy
config_env:
  ENVY_DIR: "."
model_var: ENVY_MODEL
endpoint_var: ENVY_URL
auth_clears: [ENVY_USE_CLOUD, ENVY_REGION]
auth_kinds:
  - name: key
    vars: { ENVY_KEY: ref }
  - name: login
    vars: {}
default_auth_kind: key
`

// envDef is the envy harness. Its binary is env, so running the wrapper prints what
// the harness would see.
func envDef(t *testing.T) *harness.Definition {
	t.Helper()
	return loadEnvy(t, envySrc)
}

// envYoloDef is the envy harness with an effort and a yolo option. Its binary is
// envy-run, which runYoloStub puts on PATH: env would take the options the wrapper
// adds as a command.
func envYoloDef(t *testing.T) *harness.Definition {
	t.Helper()
	return loadEnvy(t, strings.Replace(envySrc, "binary: env\n", "binary: envy-run\n", 1)+
		"effort_arg: [\"--effort\", \"{effort}\"]\neffort_values: [low, high]\n"+
		"yolo:\n  args: [\"--envy-yolo\"]\n  description: skips every prompt\n")
}

func loadEnvy(t *testing.T, src string) *harness.Definition {
	t.Helper()
	set := harness.LoadFromBytes(map[string][]byte{"envy.yaml": []byte(src)})
	d, ok := set.Get("envy")
	if !ok {
		t.Fatalf("load: %v", set.Errors())
	}
	return d
}

// envyRunDir returns a directory with envy-run, a harness stub that ignores its
// arguments and prints its environment.
func envyRunDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "envy-run"), []byte("#!/bin/sh\nexec /usr/bin/env\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func mustRef(t *testing.T, s string) secret.Reference {
	t.Helper()
	r, err := secret.ParseReference(s)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// runScript writes the wrapper for p and runs it with exactly env, returning the
// environment the harness (env) printed.
func runScript(t *testing.T, p *profile.Profile, def *harness.Definition, cfg string, opts wrapper.RenderOptions, env []string) map[string]string {
	t.Helper()
	s, err := wrapper.RenderWith(p, def, cfg, opts)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "w")
	if err := os.WriteFile(path, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", path)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("wrapper failed: %v\n%s", err, out)
	}
	m := map[string]string{}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if i := strings.IndexByte(line, '='); i > 0 {
			m[line[:i]] = line[i+1:]
		}
	}
	return m
}

func toMap(kvs []string) map[string]string {
	m := map[string]string{}
	for _, kv := range kvs {
		if i := strings.IndexByte(kv, '='); i > 0 {
			m[kv[:i]] = kv[i+1:]
		}
	}
	return m
}

// M8: Environ (the login environment) is the environment the rendered wrapper gives
// the harness, for the same caller environment, including the exec-hook env
// variables, the nested-session cleanup and APROFILE_SET_VARS.
func TestEnvironMatchesRenderedWrapper(t *testing.T) {
	def := envDef(t)
	cfg := t.TempDir()
	keyFile := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(keyFile, []byte("filekey\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := &profile.Profile{Harness: "envy", Name: "work", AuthKind: "key", Model: "m1", Endpoint: "https://e",
		Color: "#112233", Icon: "x", HerdrAgent: "agent",
		AuthRefs: map[string]secret.Reference{"ENVY_KEY": mustRef(t, "file:"+keyFile)},
		ExtraEnv: []profile.ExtraEnvVar{
			{Name: "TEAM", Value: "platform", Literal: true},
			{Name: "FROM_SRC", Value: "env:SRC"},
			{Name: "ENVY_REGION", Value: "env:ENVY_REGION"},
		}}
	opts := wrapper.RenderOptions{HookEnv: []harness.EnvVar{{Name: "HOOK_LIT", Value: "hv"}, {Name: "HOOK_REF", Value: "env:SRC2"}}}

	callers := map[string][]string{
		"plain": {"PATH=/usr/bin:/bin", "SRC=s1", "SRC2=s2", "ENVY_REGION=us-east", "ENVY_USE_CLOUD=1", "ENVY_KEY=leak", "TEAM="},
		"nested": {"PATH=/usr/bin:/bin", "SRC=s1", "SRC2=s2", "ENVY_REGION=eu",
			"APROFILE_NAME=other", "APROFILE_HARNESS=envy", "APROFILE_SET_VARS=ENVY_MODEL OTHER_ONLY TEAM",
			"ENVY_MODEL=other-model", "ENVY_URL=https://other", "OTHER_ONLY=x", "TEAM=other"},
		"same-profile overrides": {"PATH=/usr/bin:/bin", "SRC=s1", "SRC2=s2", "ENVY_REGION=ap",
			"APROFILE_NAME=work", "APROFILE_HARNESS=envy", "ENVY_MODEL=mine", "HOOK_LIT=mine"},
		// Spec 007: started from a flavored session with an empty APROFILE_FLAVOR.
		"nested flavor": {"PATH=/usr/bin:/bin", "SRC=s1", "SRC2=s2", "ENVY_REGION=eu",
			"APROFILE_FLAVOR=", "APROFILE_ACTIVE_FLAVOR=outer", "APROFILE_FLAVOR_VARS=OUTER_A TEAM PATH ENVY_DIR",
			"OUTER_A=1", "TEAM=outer"},
	}
	// Review R-16: the same parity for a profile with flavors and yolo on, whose
	// wrapper builds the harness arguments with set -- and carries the flavor arms
	// and the yolo scan; started without a flavor, its environment is still the one
	// Environ computes (login applies no flavor and no yolo).
	flavored := *p
	flavored.Yolo = true
	flavored.Flavors = []profile.Flavor{
		{Name: "deep", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "FLAVOR_LIT", Value: "1", Literal: true}, {Name: "FLAVOR_REF", Value: "env:SRC3"}}},
		{Name: "careful", Yolo: boolp(false)},
	}
	for _, prof := range []struct {
		name string
		p    *profile.Profile
		def  *harness.Definition
		path string
	}{
		{"plain", p, def, "/usr/bin:/bin"},
		{"flavors and yolo", &flavored, envYoloDef(t), envyRunDir(t) + ":/usr/bin:/bin"},
	} {
		for name, base := range callers {
			// The same caller, with the harness stub on PATH and the flavor's source set.
			caller := []string{"PATH=" + prof.path, "SRC3=s3"}
			for _, kv := range base {
				if !strings.HasPrefix(kv, "PATH=") {
					caller = append(caller, kv)
				}
			}
			parity(t, prof.name+"/"+name, prof.p, prof.def, cfg, opts, caller)
		}
	}
}

// parity runs the wrapper for p with exactly caller and compares the environment the
// harness sees with Environ's, and checks that neither passes the flavor selection
// or an outer flavor's contract variables and names on.
func parity(t *testing.T, name string, p *profile.Profile, def *harness.Definition, cfg string, opts wrapper.RenderOptions, caller []string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		got := runScript(t, p, def, cfg, opts, caller)
		env, err := wrapper.Environ(p, def, cfg, opts, caller)
		if err != nil {
			t.Fatalf("Environ: %v", err)
		}
		want := toMap(env)
		for _, shellOnly := range []string{"PWD", "OLDPWD", "SHLVL", "_"} {
			delete(got, shellOnly)
			delete(want, shellOnly)
		}
		var diffs []string
		for k, v := range want {
			if g, ok := got[k]; !ok || g != v {
				diffs = append(diffs, k+": Environ="+v+" wrapper="+g)
			}
		}
		for k, v := range got {
			if _, ok := want[k]; !ok {
				diffs = append(diffs, k+": only in wrapper ("+v+")")
			}
		}
		sort.Strings(diffs)
		if len(diffs) > 0 {
			t.Errorf("Environ differs from the wrapper:\n  %s", strings.Join(diffs, "\n  "))
		}
		// Spec 007: neither the wrapper nor login passes the flavor selection or an
		// outer flavor's contract variables and names on.
		for _, v := range []string{"APROFILE_FLAVOR", "APROFILE_ACTIVE_FLAVOR", "APROFILE_FLAVOR_VARS", "OUTER_A", "FLAVOR_LIT", "FLAVOR_REF"} {
			if _, ok := want[v]; ok {
				t.Errorf("Environ keeps %s", v)
			}
			if _, ok := got[v]; ok {
				t.Errorf("wrapper keeps %s", v)
			}
		}
	})
}

// Corr8: an extra variable that passes a cleared variable through from the caller
// (`--env ENVY_REGION=env:ENVY_REGION`) reads the caller's value from before the
// auth clears, in the wrapper and in the login environment.
func TestExtraReferenceToClearedVariable(t *testing.T) {
	def := envDef(t)
	cfg := t.TempDir()
	p := &profile.Profile{Harness: "envy", Name: "c", AuthKind: "login",
		ExtraEnv: []profile.ExtraEnvVar{{Name: "ENVY_REGION", Value: "env:ENVY_REGION"}, {Name: "R2", Value: "env:ENVY_USE_CLOUD"}}}
	caller := []string{"PATH=/usr/bin:/bin", "ENVY_REGION=us-east5", "ENVY_USE_CLOUD=1"}

	got := runScript(t, p, def, cfg, wrapper.RenderOptions{}, caller)
	if got["ENVY_REGION"] != "us-east5" || got["R2"] != "1" {
		t.Errorf("wrapper: ENVY_REGION=%q R2=%q, want us-east5 and 1", got["ENVY_REGION"], got["R2"])
	}
	if _, has := got["ENVY_USE_CLOUD"]; has {
		t.Error("the cleared ENVY_USE_CLOUD must stay cleared")
	}
	for k := range got {
		if strings.HasPrefix(k, "_aprofile") {
			t.Errorf("wrapper leaks its temporary %s", k)
		}
	}
	env, err := wrapper.Environ(p, def, cfg, wrapper.RenderOptions{}, caller)
	if err != nil {
		t.Fatalf("Environ: %v", err)
	}
	m := toMap(env)
	if m["ENVY_REGION"] != "us-east5" || m["R2"] != "1" {
		t.Errorf("Environ: ENVY_REGION=%q R2=%q, want us-east5 and 1", m["ENVY_REGION"], m["R2"])
	}
	if _, has := m["ENVY_USE_CLOUD"]; has {
		t.Error("Environ: the cleared ENVY_USE_CLOUD must stay cleared")
	}

	// Unset in the caller: both fail closed naming the reference.
	if _, err := wrapper.Environ(p, def, cfg, wrapper.RenderOptions{}, []string{"PATH=/usr/bin:/bin", "ENVY_USE_CLOUD=1"}); err == nil ||
		!strings.Contains(err.Error(), "env:ENVY_REGION") {
		t.Errorf("Environ with the source unset: want an error naming env:ENVY_REGION, got %v", err)
	}
}
