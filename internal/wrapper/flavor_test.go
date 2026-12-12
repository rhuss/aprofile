package wrapper_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/secret"
	"github.com/rhuss/aprofile/internal/wrapper"
)

// Feature 007: flavors and yolo in the wrapper.

func boolp(b bool) *bool { return &b }

// claudeWork is claude/work with model sonnet (wrapper-carried at share all with an
// absent settings file) and the flavors given.
func claudeWork(flavors ...profile.Flavor) *profile.Profile {
	return &profile.Profile{Harness: "claude", Name: "work", AuthKind: "oauth-login", Model: "sonnet", Flavors: flavors}
}

var deepFlavor = profile.Flavor{Name: "deep", Model: "opus", Effort: "high"}

// shellOnly drops the variables the shell itself manages and PATH (each launch has
// its own stub directory), so two launches compare.
func shellOnly(m map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		switch k {
		case "PWD", "OLDPWD", "SHLVL", "_", "PATH":
			continue
		}
		out[k] = v
	}
	return out
}

// --- T011: starting a flavor from the shell (US1) ---

func TestFlavorStartClaude(t *testing.T) {
	def := builtinDef(t, "claude")
	cfg := t.TempDir()
	p := claudeWork(deepFlavor, profile.Flavor{Name: "quick", Effort: "low"})

	l := mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep"}, "--print", "hi")
	if want := []string{"--model", "opus", "--effort", "high", "--print", "hi"}; !reflect.DeepEqual(l.args, want) {
		t.Errorf("args = %q, want %q", l.args, want)
	}
	if l.env["APROFILE_ACTIVE_FLAVOR"] != "deep" {
		t.Errorf("APROFILE_ACTIVE_FLAVOR = %q, want deep", l.env["APROFILE_ACTIVE_FLAVOR"])
	}
	if v, ok := l.env["APROFILE_FLAVOR"]; ok {
		t.Errorf("APROFILE_FLAVOR=%q reached the harness; the wrapper consumes it", v)
	}
	if l.env["CLAUDE_CONFIG_DIR"] != cfg {
		t.Errorf("CLAUDE_CONFIG_DIR = %q, want the profile folder", l.env["CLAUDE_CONFIG_DIR"])
	}

	// Review R-10: the wrapper's temporaries never reach the harness. A temporary is
	// exported only when the caller's environment already has it, so each one this
	// start uses (selection, yolo scan, env: capture, cleanup lists) is seeded there:
	// one the wrapper assigns but does not unset reaches the harness with its value.
	yp := claudeWork(profile.Flavor{Name: "deep", Model: "opus", Yolo: boolp(true),
		Env: []profile.ExtraEnvVar{{Name: "FROM_ENV", Value: "env:SRC"}}})
	caller := []string{"APROFILE_FLAVOR=deep", "SRC=s"}
	for _, v := range []string{"_aprofile_flavor", "_aprofile_yolo", "_aprofile_caller_yolo", "_aprofile_arg",
		"_aprofile_src_SRC", "_aprofile_prev_setvars", "_aprofile_prev_flavorvars"} {
		caller = append(caller, v+"=seeded")
	}
	l = mustLaunch(t, yp, def, cfg, wrapper.RenderOptions{}, caller, "x")
	if want := []string{"--dangerously-skip-permissions", "--model", "opus", "x"}; !reflect.DeepEqual(l.args, want) || l.env["FROM_ENV"] != "s" {
		t.Fatalf("seeded start: args %q, FROM_ENV %q; want %q and s (the start must use every seeded temporary)", l.args, l.env["FROM_ENV"], want)
	}
	for k, v := range l.env {
		if strings.HasPrefix(k, "_aprofile") {
			t.Errorf("wrapper leaks its temporary %s=%q", k, v)
		}
	}

	// A flavor with only an effort keeps the profile's model.
	l = mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=quick"}, "x")
	if want := []string{"--effort", "low", "x"}; !reflect.DeepEqual(l.args, want) {
		t.Errorf("quick args = %q, want %q", l.args, want)
	}
	if l.env["ANTHROPIC_MODEL"] != "sonnet" || l.env["APROFILE_ACTIVE_FLAVOR"] != "quick" {
		t.Errorf("quick: ANTHROPIC_MODEL=%q APROFILE_ACTIVE_FLAVOR=%q", l.env["ANTHROPIC_MODEL"], l.env["APROFILE_ACTIVE_FLAVOR"])
	}
}

// SC-002: without APROFILE_FLAVOR and with yolo off, every built-in harness starts
// as before spec 007. Review R-11: the argv is compared with the wrapper from before
// the feature (checked against its renderer at 6e6a3d8: the profile's model_arg
// options, then the caller's arguments), not only with the new renderer; a profile
// without flavors keeps that exec line itself; and a profile with flavors gets the
// same argv and environment.
func TestFlavorNoSelectionUnchanged(t *testing.T) {
	for _, h := range []struct {
		name string
		argv []string // before the caller's arguments
		exec string
	}{
		{"claude", nil, `exec 'claude' "$@"`},
		{"codex", []string{"-c", `model="m1"`}, `exec 'codex' '-c' 'model="m1"' "$@"`},
		{"opencode", nil, `exec 'opencode' "$@"`},
		{"pi", nil, `exec 'pi' "$@"`},
	} {
		def := builtinDef(t, h.name)
		cfg := t.TempDir()
		plain := &profile.Profile{Harness: h.name, Name: "work", Model: "m1"}
		withFlavors := &profile.Profile{Harness: h.name, Name: "work", Model: "m1", Flavors: []profile.Flavor{
			{Name: "deep", Model: "m2", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "FOO", Value: "1"}}},
			{Name: "yo", Yolo: boolp(true)},
		}}
		script, err := wrapper.RenderWith(plain, def, cfg, wrapper.RenderOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if lines := strings.Split(strings.TrimRight(script, "\n"), "\n"); lines[len(lines)-1] != h.exec || strings.Contains(script, "set -- ") {
			t.Errorf("%s: a profile without flavors and yolo must keep the pre-feature exec line %s:\n%s", h.name, h.exec, script)
		}
		wantArgs := append(append([]string(nil), h.argv...), "a b", "")
		for _, caller := range [][]string{nil, {"APROFILE_FLAVOR="}, {"APROFILE_FLAVOR=default"}, {"APROFILE_ACTIVE_FLAVOR=old", "APROFILE_FLAVOR_VARS=BAR", "BAR=x"}} {
			a := mustLaunch(t, plain, def, cfg, wrapper.RenderOptions{}, caller, "a b", "")
			b := mustLaunch(t, withFlavors, def, cfg, wrapper.RenderOptions{}, caller, "a b", "")
			for _, l := range []struct {
				which string
				args  []string
			}{{"plain", a.args}, {"with flavors", b.args}} {
				if !reflect.DeepEqual(l.args, wantArgs) {
					t.Errorf("%s %v %s: args %q, want the pre-feature %q", h.name, caller, l.which, l.args, wantArgs)
				}
			}
			if !reflect.DeepEqual(shellOnly(a.env), shellOnly(b.env)) {
				t.Errorf("%s %v: environment differs:\nplain        %v\nwith flavors %v", h.name, caller, shellOnly(a.env), shellOnly(b.env))
			}
			for _, v := range []string{"APROFILE_FLAVOR", "APROFILE_ACTIVE_FLAVOR", "APROFILE_FLAVOR_VARS", "BAR"} {
				if _, ok := b.env[v]; ok {
					t.Errorf("%s %v: %s reached the harness", h.name, caller, v)
				}
			}
		}
	}
}

// FR-010: a flavor's model takes effect when the profile folder carries the model.
func TestFlavorModelBeatsFolderModel(t *testing.T) {
	def := builtinDef(t, "claude")
	cfg := folderCfg(t)
	p := claudeWork(deepFlavor)
	p.Share = profile.ShareContent
	l := mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep"})
	if want := []string{"--model", "opus", "--effort", "high"}; !reflect.DeepEqual(l.args, want) {
		t.Errorf("args = %q, want %q", l.args, want)
	}
	if v, ok := l.env["ANTHROPIC_MODEL"]; ok {
		t.Errorf("ANTHROPIC_MODEL=%q exported although the folder carries it", v)
	}
}

// FR-011: caller arguments with spaces, empty strings and glob characters reach the
// harness unchanged after the wrapper's options, with and without a flavor.
func TestFlavorCallerArgsVerbatim(t *testing.T) {
	def := builtinDef(t, "claude")
	cfg := t.TempDir()
	p := claudeWork(deepFlavor)
	caller := []string{"a b", "", "*", "$HOME", "-", "--", "'q'"}
	l := mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep"}, caller...)
	if want := append([]string{"--model", "opus", "--effort", "high"}, caller...); !reflect.DeepEqual(l.args, want) {
		t.Errorf("args = %q, want %q", l.args, want)
	}
	l = mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, nil, caller...)
	if !reflect.DeepEqual(l.args, caller) {
		t.Errorf("no flavor args = %q, want %q", l.args, caller)
	}
}

// FR-013: Codex takes the flavor model as -m instead of the profile's -c model=...
// (never both), and the effort as a TOML string.
func TestFlavorStartCodex(t *testing.T) {
	def := builtinDef(t, "codex")
	cfg := t.TempDir()
	p := &profile.Profile{Harness: "codex", Name: "private", AuthKind: "chatgpt-login", Model: "gpt-a", Flavors: []profile.Flavor{
		{Name: "deep", Model: "gpt-b", Effort: "high"},
		{Name: "think", Effort: "xhigh"},
	}}
	l := mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep"}, "exec", "x")
	if want := []string{"-m", "gpt-b", "-c", `model_reasoning_effort="high"`, "exec", "x"}; !reflect.DeepEqual(l.args, want) {
		t.Errorf("deep args = %q, want %q", l.args, want)
	}
	l = mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=think"}, "x")
	if want := []string{"-c", `model="gpt-a"`, "-c", `model_reasoning_effort="xhigh"`, "x"}; !reflect.DeepEqual(l.args, want) {
		t.Errorf("think args = %q, want %q (profile model kept)", l.args, want)
	}
	l = mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, nil, "x")
	if want := []string{"-c", `model="gpt-a"`, "x"}; !reflect.DeepEqual(l.args, want) {
		t.Errorf("no flavor args = %q, want %q", l.args, want)
	}
}

// --- T012: flavor variables, references and nested starts ---

func flavorVarsProfile(t *testing.T, key string) *profile.Profile {
	return claudeWork(
		profile.Flavor{Name: "deep", Env: []profile.ExtraEnvVar{
			{Name: "LIT", Value: "v 1", Literal: true},
			{Name: "FROM_ENV", Value: "env:SRC"},
			{Name: "FROM_FILE", Value: "file:" + key},
		}},
		profile.Flavor{Name: "broken", Env: []profile.ExtraEnvVar{{Name: "NOPE", Value: "file:/nonexistent/aprofile-key"}}},
		profile.Flavor{Name: "quick", Effort: "low"},
	)
}

func TestFlavorVariables(t *testing.T) {
	def := builtinDef(t, "claude")
	cfg := t.TempDir()
	key := keyFile(t, "from-file\n")
	p := flavorVarsProfile(t, key)

	l := mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep", "SRC=from-env"})
	for k, want := range map[string]string{"LIT": "v 1", "FROM_ENV": "from-env", "FROM_FILE": "from-file", "SRC": "from-env"} {
		if l.env[k] != want {
			t.Errorf("%s = %q, want %q", k, l.env[k], want)
		}
	}
	names := strings.Fields(l.env["APROFILE_FLAVOR_VARS"])
	sort.Strings(names)
	if want := []string{"FROM_ENV", "FROM_FILE", "LIT"}; !reflect.DeepEqual(names, want) {
		t.Errorf("APROFILE_FLAVOR_VARS = %q, want the names %v", l.env["APROFILE_FLAVOR_VARS"], want)
	}

	// Another flavor's broken reference never blocks a start; nothing of deep is set.
	for _, caller := range [][]string{nil, {"APROFILE_FLAVOR=quick"}} {
		l = mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, caller)
		for _, v := range []string{"LIT", "FROM_ENV", "FROM_FILE", "NOPE"} {
			if _, ok := l.env[v]; ok {
				t.Errorf("%v: %s set although its flavor was not chosen", caller, v)
			}
		}
		if v, ok := l.env["APROFILE_FLAVOR_VARS"]; ok {
			t.Errorf("%v: APROFILE_FLAVOR_VARS=%q although the flavor sets no variables", caller, v)
		}
	}

	// The chosen flavor's broken reference fails closed before the harness starts.
	l, err := launch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=broken"})
	if err == nil {
		t.Fatalf("a broken reference in the chosen flavor must stop the start:\n%s", l.out)
	}
	if !strings.Contains(l.out, "aprofile: profile claude/work flavor broken: reference file:/nonexistent/aprofile-key is missing, unreadable or empty") {
		t.Errorf("failure message = %q", l.out)
	}
	if len(l.args) > 0 || l.env["CLAUDE_CONFIG_DIR"] != "" {
		t.Errorf("the harness started: %q", l.out)
	}
	// An env: source the chosen flavor needs, unset in the caller, fails closed too.
	if l, err := launch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep"}); err == nil ||
		!strings.Contains(l.out, "reference env:SRC is unset or empty") {
		t.Errorf("deep without SRC: err=%v out=%q", err, l.out)
	}
}

// SC-006: a nested start (another wrapper run inside the flavored session) inherits
// neither the flavor's variables nor APROFILE_ACTIVE_FLAVOR or APROFILE_FLAVOR_VARS.
func TestFlavorNestedStartClears(t *testing.T) {
	claude := builtinDef(t, "claude")
	outer := claudeWork(profile.Flavor{Name: "deep", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "FOO", Value: "1"}, {Name: "BAR", Value: "2"}}})
	l := mustLaunch(t, outer, claude, t.TempDir(), wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep", "HOME=/home/me"})
	if l.env["FOO"] != "1" || l.env["APROFILE_FLAVOR_VARS"] == "" {
		t.Fatalf("outer start: FOO=%q APROFILE_FLAVOR_VARS=%q", l.env["FOO"], l.env["APROFILE_FLAVOR_VARS"])
	}
	var session []string
	for k, v := range shellOnly(l.env) {
		session = append(session, k+"="+v)
	}
	codex := builtinDef(t, "codex")
	innerCfg := t.TempDir()
	for _, inner := range []*profile.Profile{
		{Harness: "codex", Name: "other", AuthKind: "chatgpt-login"},
		claudeWork(profile.Flavor{Name: "quick", Effort: "low"}),
	} {
		def := codex
		cfg := innerCfg
		if inner.Harness == "claude" {
			def, cfg = claude, t.TempDir()
		}
		in := mustLaunch(t, inner, def, cfg, wrapper.RenderOptions{}, session)
		for _, v := range []string{"FOO", "BAR", "APROFILE_ACTIVE_FLAVOR", "APROFILE_FLAVOR_VARS"} {
			if val, ok := in.env[v]; ok {
				t.Errorf("%s: %s=%q leaked into the nested start", inner.ID(), v, val)
			}
		}
		if in.env["HOME"] != "/home/me" {
			t.Errorf("%s: HOME lost", inner.ID())
		}
	}

	// SC-006 "with a flavor": an inner start that chooses its own flavor shows only
	// that flavor, and its own variables only.
	inner := claudeWork(profile.Flavor{Name: "quick", Effort: "low"},
		profile.Flavor{Name: "own", Env: []profile.ExtraEnvVar{{Name: "BAZ", Value: "3"}}})
	for _, c := range []struct{ flavor, vars string }{{"quick", ""}, {"own", "BAZ"}} {
		in := mustLaunch(t, inner, claude, t.TempDir(), wrapper.RenderOptions{}, append(append([]string(nil), session...), "APROFILE_FLAVOR="+c.flavor))
		for _, v := range []string{"FOO", "BAR"} {
			if val, ok := in.env[v]; ok {
				t.Errorf("inner flavor %s: %s=%q leaked from the outer flavor", c.flavor, v, val)
			}
		}
		if in.env["APROFILE_ACTIVE_FLAVOR"] != c.flavor {
			t.Errorf("inner flavor %s: APROFILE_ACTIVE_FLAVOR=%q", c.flavor, in.env["APROFILE_ACTIVE_FLAVOR"])
		}
		if got, ok := in.env["APROFILE_FLAVOR_VARS"]; got != c.vars || (c.vars == "" && ok) {
			t.Errorf("inner flavor %s: APROFILE_FLAVOR_VARS=%q (set %v), want %q", c.flavor, got, ok, c.vars)
		}
	}

	// The cleanup never clears protected names an inherited APROFILE_FLAVOR_VARS lists.
	in := mustLaunch(t, &profile.Profile{Harness: "codex", Name: "other", AuthKind: "chatgpt-login"}, codex, innerCfg, wrapper.RenderOptions{}, []string{
		"APROFILE_FLAVOR_VARS=PATH HOME CODEX_HOME APROFILE_NAME APROFILE_SET_VARS _aprofile_x bad-name 1X * FOO",
		"HOME=/home/me", "FOO=1", "_aprofile_x=keep",
	})
	if in.env["HOME"] != "/home/me" || in.env["PATH"] == "" || in.env["CODEX_HOME"] != innerCfg || in.env["APROFILE_NAME"] != "other" ||
		in.env["_aprofile_x"] != "keep" {
		t.Errorf("protected variables lost: %v", in.env)
	}
	if _, ok := in.env["FOO"]; ok {
		t.Error("FOO listed in APROFILE_FLAVOR_VARS reached the nested start")
	}
}

// Login (Environ) applies no flavor: it drops APROFILE_FLAVOR and
// APROFILE_ACTIVE_FLAVOR and clears the names an inherited APROFILE_FLAVOR_VARS lists.
func TestEnvironIgnoresFlavors(t *testing.T) {
	def := builtinDef(t, "claude")
	cfg := t.TempDir()
	p := flavorVarsProfile(t, keyFile(t, "k\n"))
	env, err := wrapper.Environ(p, def, cfg, wrapper.RenderOptions{}, []string{
		"PATH=/usr/bin:/bin", "APROFILE_FLAVOR=deep", "APROFILE_ACTIVE_FLAVOR=outer",
		"APROFILE_FLAVOR_VARS=OUTER_ONLY PATH", "OUTER_ONLY=x", "SRC=s",
	})
	if err != nil {
		t.Fatalf("Environ: %v", err)
	}
	m := toMap(env)
	for _, v := range []string{"APROFILE_FLAVOR", "APROFILE_ACTIVE_FLAVOR", "APROFILE_FLAVOR_VARS", "OUTER_ONLY", "LIT", "FROM_ENV", "FROM_FILE"} {
		if val, ok := m[v]; ok {
			t.Errorf("login environment has %s=%q", v, val)
		}
	}
	if m["PATH"] != "/usr/bin:/bin" {
		t.Errorf("PATH must stay protected: %q", m["PATH"])
	}
}

// --- T019: yolo on the profile and per flavor (US2, SC-004) ---

func TestYoloMatrix(t *testing.T) {
	for _, h := range []struct {
		name, opt string
	}{{"claude", "--dangerously-skip-permissions"}, {"codex", "--dangerously-bypass-approvals-and-sandbox"}} {
		def := builtinDef(t, h.name)
		cfg := t.TempDir()
		for _, c := range []struct {
			profileYolo bool
			flavorYolo  *bool
			wantYolo    bool
		}{
			{true, nil, true}, {true, boolp(true), true}, {true, boolp(false), false},
			{false, nil, false}, {false, boolp(true), true}, {false, boolp(false), false},
		} {
			p := &profile.Profile{Harness: h.name, Name: "work", Yolo: c.profileYolo,
				Flavors: []profile.Flavor{{Name: "f", Effort: "high", Yolo: c.flavorYolo}}}
			l := mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=f"}, "x")
			// Yolo on: the option exactly once, first; yolo off: nowhere.
			n := count(l.args, h.opt)
			if got := n == 1 && l.args[0] == h.opt; got != c.wantYolo || (!c.wantYolo && n != 0) {
				t.Errorf("%s profile yolo %v, flavor yolo %s: args %q, want yolo %v", h.name, c.profileYolo, tri(c.flavorYolo), l.args, c.wantYolo)
			}
		}
		// Both profile settings without a flavor.
		for _, py := range []bool{true, false} {
			p := &profile.Profile{Harness: h.name, Name: "work", Yolo: py}
			l := mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, nil, "x")
			if got := len(l.args) > 0 && l.args[0] == h.opt; got != py {
				t.Errorf("%s profile yolo %v without flavor: args %q", h.name, py, l.args)
			}
		}
	}
}

// Spec 007 FR-013 (review R-1, R-21): a caller option that already sets the
// permission mode, given exactly or (a long option) as --opt=value, stops the
// wrapper from adding its yolo option, whether the profile or the flavor turns yolo
// on. Codex then never sees the bypass together with an approval policy or a
// sandbox choice (it refuses -a with the bypass), and a Claude Code caller's
// --permission-mode is not overridden by a forced bypass.
func TestYoloCallerPermissionOptions(t *testing.T) {
	effort := map[string][]string{"claude": {"--effort", "high"}, "codex": {"-c", `model_reasoning_effort="high"`}}
	for _, c := range []struct {
		harness string
		caller  []string
	}{
		{"codex", []string{"-a", "on-request"}},
		{"codex", []string{"--ask-for-approval=never"}},
		{"codex", []string{"--ask-for-approval", "never"}},
		{"codex", []string{"--sandbox", "read-only"}},
		{"codex", []string{"--sandbox=workspace-write"}},
		{"codex", []string{"-s", "read-only"}},
		{"codex", []string{"--full-auto"}},
		{"codex", []string{"exec", "--full-auto", "x"}},
		{"codex", []string{"--approve-for-me"}},
		{"claude", []string{"--permission-mode", "plan"}},
		{"claude", []string{"--permission-mode=plan"}},
	} {
		def := builtinDef(t, c.harness)
		p := &profile.Profile{Harness: c.harness, Name: "work", Yolo: true,
			Flavors: []profile.Flavor{{Name: "y", Effort: "high", Yolo: boolp(true)}}}
		// Profile yolo without a flavor, and a flavor that turns yolo on.
		for _, sel := range []string{"", "y"} {
			l := mustLaunch(t, p, def, t.TempDir(), wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=" + sel}, c.caller...)
			want := c.caller
			if sel != "" {
				want = append(append([]string(nil), effort[c.harness]...), c.caller...)
			}
			if !reflect.DeepEqual(l.args, want) {
				t.Errorf("%s flavor %q caller %q: args %q, want %q (no yolo option of the wrapper's)", c.harness, sel, c.caller, l.args, want)
			}
		}
	}
	// Only the option itself or its --opt=value form counts: a longer option name, a
	// short option with an attached value, and an operand after "--" do not.
	def := builtinDef(t, "codex")
	p := &profile.Profile{Harness: "codex", Name: "work", Yolo: true}
	for _, caller := range [][]string{{"--sandboxed"}, {"--sandbox-x=1"}, {"-sread-only"}, {"exec", "--", "-a"}} {
		l := mustLaunch(t, p, def, t.TempDir(), wrapper.RenderOptions{}, nil, caller...)
		if want := append([]string{"--dangerously-bypass-approvals-and-sandbox"}, caller...); !reflect.DeepEqual(l.args, want) {
			t.Errorf("caller %q: args %q, want %q", caller, l.args, want)
		}
	}
}

func TestYoloCallerYoloOption(t *testing.T) {
	cases := []struct {
		harness, own string
		caller       []string
	}{
		{"claude", "--dangerously-skip-permissions", []string{"--dangerously-skip-permissions"}},
		{"codex", "--dangerously-bypass-approvals-and-sandbox", []string{"--dangerously-bypass-approvals-and-sandbox"}},
		{"codex", "--dangerously-bypass-approvals-and-sandbox", []string{"--yolo"}},
	}
	for _, c := range cases {
		def := builtinDef(t, c.harness)
		p := &profile.Profile{Harness: c.harness, Name: "work", Yolo: true}
		l := mustLaunch(t, p, def, t.TempDir(), wrapper.RenderOptions{}, nil, append([]string{"exec"}, c.caller...)...)
		want := append([]string{"exec"}, c.caller...)
		if !reflect.DeepEqual(l.args, want) {
			t.Errorf("%s caller %v: args %q, want %q (the wrapper adds no yolo of its own)", c.harness, c.caller, l.args, want)
		}
	}
	// A yolo that comes from the flavor is not added twice either.
	def := builtinDef(t, "codex")
	fp := &profile.Profile{Harness: "codex", Name: "work", Flavors: []profile.Flavor{{Name: "y", Yolo: boolp(true)}}}
	if l := mustLaunch(t, fp, def, t.TempDir(), wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=y"}, "--yolo"); count(l.args, "--dangerously-bypass-approvals-and-sandbox") != 0 {
		t.Errorf("flavor yolo with a caller --yolo: args %q", l.args)
	}
	// After "--" the caller's arguments are operands: they never suppress yolo.
	pp := &profile.Profile{Harness: "codex", Name: "work", Yolo: true}
	if l := mustLaunch(t, pp, def, t.TempDir(), wrapper.RenderOptions{}, nil, "exec", "--", "--yolo"); !reflect.DeepEqual(l.args,
		[]string{"--dangerously-bypass-approvals-and-sandbox", "exec", "--", "--yolo"}) {
		t.Errorf("operand after --: args %q", l.args)
	}
	// The scan looks only at the caller's arguments: a flavor model that equals an
	// equivalent never suppresses the wrapper's yolo option.
	p := &profile.Profile{Harness: "codex", Name: "work", Yolo: true, Flavors: []profile.Flavor{{Name: "odd", Model: "--yolo"}}}
	l := mustLaunch(t, p, def, t.TempDir(), wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=odd"}, "x")
	if want := []string{"--dangerously-bypass-approvals-and-sandbox", "-m", "--yolo", "x"}; !reflect.DeepEqual(l.args, want) {
		t.Errorf("args %q, want %q", l.args, want)
	}
}

// tri prints a three-state yolo.
func tri(b *bool) string {
	if b == nil {
		return "unset"
	}
	return fmt.Sprint(*b)
}

func count(ss []string, v string) int {
	n := 0
	for _, s := range ss {
		if s == v {
			n++
		}
	}
	return n
}

// The yolo option comes first: [yolo] [model] [effort] <caller args>.
func TestYoloArgumentOrder(t *testing.T) {
	def := builtinDef(t, "claude")
	p := claudeWork(profile.Flavor{Name: "deep", Model: "opus", Effort: "high", Yolo: boolp(true)})
	l := mustLaunch(t, p, def, t.TempDir(), wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep"}, "a b")
	if want := []string{"--dangerously-skip-permissions", "--model", "opus", "--effort", "high", "a b"}; !reflect.DeepEqual(l.args, want) {
		t.Errorf("args = %q, want %q", l.args, want)
	}
	// Codex: yolo, then the profile's model argument when the flavor sets none.
	cdef := builtinDef(t, "codex")
	cp := &profile.Profile{Harness: "codex", Name: "work", Model: "gpt-a", Yolo: true, Flavors: []profile.Flavor{{Name: "think", Effort: "xhigh"}}}
	l = mustLaunch(t, cp, cdef, t.TempDir(), wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=think"}, "x")
	if want := []string{"--dangerously-bypass-approvals-and-sandbox", "-c", `model="gpt-a"`, "-c", `model_reasoning_effort="xhigh"`, "x"}; !reflect.DeepEqual(l.args, want) {
		t.Errorf("codex args = %q, want %q", l.args, want)
	}
}

// A harness without a yolo option never gets one, whatever the profile stores.
func TestYoloIgnoredWithoutOption(t *testing.T) {
	def := builtinDef(t, "opencode")
	p := &profile.Profile{Harness: "opencode", Name: "main", Yolo: true, Flavors: []profile.Flavor{{Name: "y", Yolo: boolp(true)}}}
	for _, caller := range [][]string{nil, {"APROFILE_FLAVOR=y"}} {
		l := mustLaunch(t, p, def, t.TempDir(), wrapper.RenderOptions{}, caller, "x")
		if !reflect.DeepEqual(l.args, []string{"x"}) {
			t.Errorf("%v: args = %q", caller, l.args)
		}
	}
}

// --- T024: an unknown flavor stops the start (US3) ---

func exitCode(err error) int {
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee):
		return ee.ExitCode()
	}
	return -1
}

func TestUnknownFlavorExit2(t *testing.T) {
	def := builtinDef(t, "claude")
	cfg := t.TempDir()
	p := claudeWork(deepFlavor, profile.Flavor{Name: "quick", Effort: "low"})
	l, err := launch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=dep"})
	if code := exitCode(err); code != 2 {
		t.Fatalf("exit = %d (%v), want 2:\n%s", code, err, l.out)
	}
	if want := "aprofile: profile claude/work has no flavor 'dep'; its flavors: deep, quick (after changing flavors, run: aprofile sync)\n"; l.out != want {
		t.Errorf("output = %q, want %q", l.out, want)
	}
	l, err = launch(t, claudeWork(), def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep"})
	if want := "aprofile: profile claude/work has no flavor 'deep'; it has no flavors (after changing flavors, run: aprofile sync)\n"; exitCode(err) != 2 || l.out != want {
		t.Errorf("no flavors: exit %d, output %q, want 2 and %q", exitCode(err), l.out, want)
	}
}

// FR-008: the check runs first, so the status is 2 even when a reference does not
// resolve, the config folder or the harness binary is missing, or a pre-launch hook
// fails.
func TestUnknownFlavorCheckedFirst(t *testing.T) {
	def := builtinDef(t, "claude")
	p := claudeWork(deepFlavor)
	p.AuthKind = "api-key"
	p.AuthRefs = map[string]secret.Reference{"ANTHROPIC_API_KEY": mustRef(t, "env:UNSET_KEY")}
	p.ExtraEnv = []profile.ExtraEnvVar{{Name: "X", Value: "file:/nonexistent/aprofile"}}
	s, err := wrapper.RenderWith(p, def, filepath.Join(t.TempDir(), "missing"), wrapper.RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "w")
	if err := os.WriteFile(path, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(flavor string) (string, int) {
		cmd := exec.Command("/bin/sh", path)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "APROFILE_FLAVOR=" + flavor} // no claude on PATH
		out, err := cmd.CombinedOutput()
		return string(out), exitCode(err)
	}
	if out, code := run("nope"); code != 2 || !strings.Contains(out, "has no flavor 'nope'") {
		t.Errorf("unknown flavor: exit %d, output %q; want 2 with the unknown-flavor message", code, out)
	}
	if _, code := run("deep"); code != 1 {
		t.Errorf("a known flavor reaches the other checks: exit %d, want 1", code)
	}

	// A failing pre-launch hook.
	pd := preDef(t, "pre-launch")
	pp := &profile.Profile{Harness: "prel", Name: "demo", Flavors: []profile.Flavor{{Name: "deep", Env: []profile.ExtraEnvVar{{Name: "A", Value: "1"}}}}}
	dir := t.TempDir()
	cfg := filepath.Join(dir, "cfg")
	scripts := filepath.Join(dir, "scripts")
	for _, d := range []string{cfg, scripts} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(scripts, "prelbin"), []byte("#!/bin/sh\necho PRELBIN_RAN\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scripts, "aprofile-harness-prel"), []byte("#!/bin/sh\nexit 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ps, _ := wrapper.RenderWith(pp, pd, cfg, wrapper.RenderOptions{})
	ppath := filepath.Join(dir, "w")
	if err := os.WriteFile(ppath, []byte(ps), 0o755); err != nil {
		t.Fatal(err)
	}
	for flavor, want := range map[string]int{"nope": 2, "deep": 5} {
		cmd := exec.Command("/bin/sh", ppath)
		cmd.Env = []string{"PATH=" + scripts + ":/usr/bin:/bin", "APROFILE_FLAVOR=" + flavor}
		out, err := cmd.CombinedOutput()
		if exitCode(err) != want || strings.Contains(string(out), "PRELBIN_RAN") {
			t.Errorf("pre-launch hook failing, flavor %q: exit %d, want %d:\n%s", flavor, exitCode(err), want, out)
		}
	}
}

// Selection values are compared literally and printed as data: no glob, no command
// substitution, no printf directive takes effect.
func TestFlavorSelectionValuesLiteral(t *testing.T) {
	def := builtinDef(t, "claude")
	cfg := t.TempDir()
	p := claudeWork(deepFlavor)
	marker := filepath.Join(t.TempDir(), "ran")
	for _, v := range []string{"*", "deep;id", "$(touch " + marker + ")", "`touch " + marker + "`", "deep\nx", " deep", "deep ", "DEEP", "%s%n", "-n", "'deep'", "x\x1b[31mRED"} {
		l, err := launch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=" + v})
		if exitCode(err) != 2 {
			t.Errorf("%q: exit %d, want 2:\n%s", v, exitCode(err), l.out)
			continue
		}
		// Control characters never reach the terminal: such a name is described.
		shown := v
		if strings.ContainsAny(v, "\n\x1b") {
			shown = "(a name with unprintable characters)"
		}
		if !strings.Contains(l.out, "has no flavor '"+shown+"'; its flavors: deep") || strings.ContainsAny(l.out, "\x1b") {
			t.Errorf("%q printed as %q", v, l.out)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a flavor value ran a command")
	}
	for _, v := range []string{"", "default"} {
		l := mustLaunch(t, p, def, cfg, wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=" + v}, "x")
		if !reflect.DeepEqual(l.args, []string{"x"}) || l.env["APROFILE_ACTIVE_FLAVOR"] != "" {
			t.Errorf("%q: args %q, APROFILE_ACTIVE_FLAVOR %q", v, l.args, l.env["APROFILE_ACTIVE_FLAVOR"])
		}
		if _, ok := l.env["APROFILE_ACTIVE_FLAVOR"]; ok {
			t.Errorf("%q: APROFILE_ACTIVE_FLAVOR is set", v)
		}
	}
}

// SC-006: a value an outer flavor set never reaches a nested start through an env:
// reference either; the nested start sees the source as unset, as a direct start
// would. A caller's own value of the same name is still read.
func TestFlavorVarsNotCapturedByNestedReference(t *testing.T) {
	def := builtinDef(t, "claude")
	p := &profile.Profile{Harness: "claude", Name: "inner", AuthKind: "oauth-login",
		ExtraEnv: []profile.ExtraEnvVar{{Name: "INNER_THEME", Value: "env:THEME"}}}
	l, err := launch(t, p, def, t.TempDir(), wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR_VARS=OTHER THEME", "THEME=dark"})
	if err == nil || !strings.Contains(l.out, "reference env:THEME is unset or empty") || l.env["INNER_THEME"] != "" {
		t.Errorf("an outer flavor's THEME reached the nested start: err=%v env=%q out=%q", err, l.env["INNER_THEME"], l.out)
	}
	if l := mustLaunch(t, p, def, t.TempDir(), wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR_VARS=OTHER", "THEME=dark"}); l.env["INNER_THEME"] != "dark" {
		t.Errorf("the caller's own THEME is not read: %q", l.env["INNER_THEME"])
	}
	env, err := wrapper.Environ(p, def, t.TempDir(), wrapper.RenderOptions{}, []string{"PATH=/usr/bin:/bin", "APROFILE_FLAVOR_VARS=THEME", "THEME=dark"})
	if err == nil {
		t.Errorf("login read an outer flavor's THEME: %v", env)
	}
}

// The env: source of a folder-carried key is kept when an inherited
// APROFILE_SET_VARS lists it (spec 004), but an outer flavor's value of that name is
// not the caller's key: the nested start clears it and fails closed (FR-009).
func TestFlavorVarsClearFolderKeySource(t *testing.T) {
	def := builtinDef(t, "claude")
	fp := &profile.Profile{Harness: "claude", Name: "envkey", AuthKind: "api-key", Share: profile.ShareContent,
		AuthRefs: map[string]secret.Reference{"ANTHROPIC_API_KEY": mustRef(t, "env:MY_KEY")}}
	fcfg := folderCfg(t)
	caller := []string{"MY_KEY=outer", "APROFILE_FLAVOR_VARS=MY_KEY"}
	l, err := launch(t, fp, def, fcfg, wrapper.RenderOptions{}, caller)
	if err == nil || !strings.Contains(l.out, "reference env:MY_KEY is unset or empty") {
		t.Errorf("an outer flavor's MY_KEY was used as the key: err=%v out=%q", err, l.out)
	}
	if _, err := wrapper.Environ(fp, def, fcfg, wrapper.RenderOptions{}, append([]string{"PATH=/usr/bin:/bin"}, caller...)); err == nil {
		t.Error("login used an outer flavor's MY_KEY as the key")
	}
	// The cleanup half: the APROFILE_SET_VARS loop protects the key source, the
	// APROFILE_FLAVOR_VARS loop does not (the key check above fails first at run time).
	script, err := wrapper.RenderWith(fp, def, fcfg, wrapper.RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pattern := func(loop string) string {
		_, rest, _ := strings.Cut(script, loop)
		if lines := strings.SplitN(rest, "\n", 4); len(lines) > 2 {
			return lines[2]
		}
		return ""
	}
	if set, fl := pattern("for _v in ${_aprofile_prev_setvars}; do"), pattern("for _v in ${_aprofile_prev_flavorvars}; do"); !strings.Contains(set, "|MY_KEY|") || strings.Contains(fl, "MY_KEY") {
		t.Errorf("cleanup protections: set vars %q, flavor vars %q", set, fl)
	}
}
