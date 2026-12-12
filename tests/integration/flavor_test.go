package integration

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 007 T045: the quickstart scenarios end to end with the built binary and the
// stub harness (STUB_ARGS, STUB_ENV).

// stubArgs returns the argument list the stub printed ("[a b c]").
func stubArgs(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if a, ok := strings.CutPrefix(l, "STUB_ARGS: "); ok {
			return a
		}
	}
	return ""
}

// stubEnv returns the environment the stub printed.
func stubEnv(out string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if kv, ok := strings.CutPrefix(l, "STUB_ENV: "); ok {
			if i := strings.IndexByte(kv, '='); i > 0 {
				m[kv[:i]] = kv[i+1:]
			}
		}
	}
	return m
}

func (e *env) mustWrapper(name string, extra []string, args ...string) string {
	e.t.Helper()
	out, err := e.runWrapper(name, extra, args...)
	if err != nil {
		e.t.Fatalf("%s: %v\n%s", name, err, out)
	}
	return out
}

// Quickstart 1 (US1, SC-001): add, sync, start.
func TestFlavorQuickstartStart(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude/work", "--model", "sonnet", "--share", "none", "--auth-kind", "oauth-login")
	e.run(nil, "sync")
	plain := e.mustWrapper("claude-work", nil, "--print", "hi")
	e.run(nil, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high")
	e.run(nil, "sync")
	out := e.mustWrapper("claude-work", []string{"APROFILE_FLAVOR=deep"}, "--print", "hi")
	if got := stubArgs(out); got != "[--model opus --effort high --print hi]" {
		t.Errorf("flavor args = %s", got)
	}
	env := stubEnv(out)
	if env["APROFILE_ACTIVE_FLAVOR"] != "deep" {
		t.Errorf("APROFILE_ACTIVE_FLAVOR = %q", env["APROFILE_ACTIVE_FLAVOR"])
	}
	if _, ok := env["APROFILE_FLAVOR"]; ok {
		t.Error("APROFILE_FLAVOR reached the harness")
	}
	// SC-002: without the variable, the same argv and environment as before the flavor.
	after := e.mustWrapper("claude-work", nil, "--print", "hi")
	if stubArgs(after) != stubArgs(plain) || !sameEnv(stubEnv(after), stubEnv(plain)) {
		t.Errorf("a start without a flavor changed:\nbefore %s %v\nafter  %s %v", stubArgs(plain), stubEnv(plain), stubArgs(after), stubEnv(after))
	}
}

// sameEnv compares two stub environments without the shell's own variables.
func sameEnv(a, b map[string]string) bool {
	for _, m := range []map[string]string{a, b} {
		for _, k := range []string{"PWD", "OLDPWD", "SHLVL", "_"} {
			delete(m, k)
		}
	}
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// Quickstart 2 (US2, SC-004): the yolo matrix through the CLI, a caller's own yolo
// option once, and a caller option that sets another permission mode without the
// wrapper's yolo option (FR-013).
func TestFlavorQuickstartYolo(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude/work", "--share", "none", "--auth-kind", "oauth-login")
	e.run(nil, "edit", "claude/work", "--yolo")
	e.run(nil, "flavor", "add", "claude/work", "careful", "--no-yolo")
	e.run(nil, "flavor", "add", "claude/work", "fast", "--effort", "low")
	e.run(nil, "sync")
	for _, c := range []struct {
		flavor, want string
		args         []string
	}{
		{"", "[--dangerously-skip-permissions]", nil},
		{"fast", "[--dangerously-skip-permissions --effort low]", nil},
		{"careful", "[]", nil},
		{"", "[--dangerously-skip-permissions]", []string{"--dangerously-skip-permissions"}},
		{"", "[--permission-mode plan]", []string{"--permission-mode", "plan"}},
		{"fast", "[--effort low --permission-mode=acceptEdits]", []string{"--permission-mode=acceptEdits"}},
	} {
		out := e.mustWrapper("claude-work", []string{"APROFILE_FLAVOR=" + c.flavor}, c.args...)
		if got := stubArgs(out); got != c.want {
			t.Errorf("flavor %q args %v: %s, want %s", c.flavor, c.args, got, c.want)
		}
	}
	e.run(nil, "add", "codex/work", "--yolo")
	e.run(nil, "sync")
	for _, c := range []struct{ args []string }{
		{[]string{"--yolo"}}, {[]string{"-a", "never"}}, {[]string{"--sandbox=read-only"}}, {[]string{"exec", "--full-auto", "x"}},
	} {
		out := e.mustWrapper("codex-work", nil, c.args...)
		if got, want := stubArgs(out), "["+strings.Join(c.args, " ")+"]"; got != want {
			t.Errorf("codex caller %v: %s, want %s", c.args, got, want)
		}
	}
}

// Quickstart 3 (US3, SC-003): unknown flavor, exit 2, even with a missing folder.
func TestFlavorQuickstartUnknown(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude/work", "--share", "none", "--auth-kind", "oauth-login")
	e.run(nil, "flavor", "add", "claude/work", "deep", "--effort", "high")
	e.run(nil, "flavor", "add", "claude/work", "quick", "--effort", "low")
	e.run(nil, "sync")
	if err := os.RemoveAll(e.configDir("claude", "work")); err != nil {
		t.Fatal(err)
	}
	out, err := e.runWrapper("claude-work", []string{"APROFILE_FLAVOR=dep"})
	if code := exitStatus(err); code != 2 {
		t.Fatalf("exit %d, want 2:\n%s", code, out)
	}
	if out != "aprofile: profile claude/work has no flavor 'dep'; its flavors: deep, quick (after changing flavors, run: aprofile sync)\n" {
		t.Errorf("output = %q", out)
	}
}

func exitStatus(err error) int {
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee):
		return ee.ExitCode()
	}
	return -1
}

// Quickstart 4 (SC-006): a start from inside a flavored session inherits none of the
// flavor's variables and contract variables.
func TestFlavorQuickstartNested(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude/work", "--share", "none", "--auth-kind", "oauth-login")
	e.run(nil, "add", "codex/work")
	e.run(nil, "flavor", "add", "claude/work", "deep", "--env-literal", "FOO=1")
	e.run(nil, "sync")
	outer := stubEnv(e.mustWrapper("claude-work", []string{"APROFILE_FLAVOR=deep"}))
	if outer["FOO"] != "1" || outer["APROFILE_FLAVOR_VARS"] != "FOO" {
		t.Fatalf("outer start: %v", outer)
	}
	var session []string
	for k, v := range outer {
		switch k {
		case "PATH", "HOME", "PWD", "OLDPWD", "SHLVL", "_":
			continue
		}
		session = append(session, k+"="+v)
	}
	inner := stubEnv(e.mustWrapper("codex-work", session))
	for _, v := range []string{"FOO", "APROFILE_ACTIVE_FLAVOR", "APROFILE_FLAVOR_VARS"} {
		if val, ok := inner[v]; ok {
			t.Errorf("%s=%q leaked into the nested start", v, val)
		}
	}
}

// Quickstart 5 and 6 (US4): management, show, doctor and the refusals.
func TestFlavorQuickstartManage(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude/work", "--share", "none", "--auth-kind", "oauth-login", "--yolo")
	e.run(nil, "add", "opencode/main")
	e.run(nil, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high")
	e.run(nil, "sync")
	if out := e.run(nil, "flavor", "list", "claude/work", "--json"); !strings.Contains(out, `"name": "deep"`) {
		t.Errorf("flavor list --json:\n%s", out)
	}
	// US4 AS1 (review R-15): an edit changes only the given setting, and after the sync
	// the next start of the flavor uses both the kept model and the new effort.
	e.run(nil, "flavor", "edit", "claude/work", "deep", "--effort", "xhigh")
	e.run(nil, "sync")
	if got := stubArgs(e.mustWrapper("claude-work", []string{"APROFILE_FLAVOR=deep"}, "x")); got != "[--dangerously-skip-permissions --model opus --effort xhigh x]" {
		t.Errorf("deep after the edit: %s", got)
	}
	e.run(nil, "flavor", "edit", "claude/work", "deep", "--unset", "model")
	show := e.run(nil, "show", "claude/work")
	for _, want := range []string{"on (wrapper-only: claude skips every permission prompt)", "deep: effort xhigh"} {
		if !strings.Contains(show, want) {
			t.Errorf("show lacks %q:\n%s", want, show)
		}
	}
	if out, _ := e.tryRun(nil, "doctor"); !strings.Contains(out, `wrapper "claude-work" is stale`) {
		t.Errorf("doctor does not report the stale wrapper:\n%s", out)
	}
	e.run(nil, "sync")
	if out, _ := e.tryRun(nil, "doctor"); strings.Contains(out, `wrapper "claude-work" is stale`) {
		t.Errorf("doctor still reports the wrapper stale after sync:\n%s", out)
	}
	// US4 AS2: with the model unset the flavor starts on the profile's model.
	if got := stubArgs(e.mustWrapper("claude-work", []string{"APROFILE_FLAVOR=deep"})); got != "[--dangerously-skip-permissions --effort xhigh]" {
		t.Errorf("deep after --unset model: %s", got)
	}

	// US4 AS3 (review R-15): a removed flavor disappears from list and show and, after
	// the sync, starting it fails as an unknown flavor.
	e.run(nil, "flavor", "add", "claude/work", "quick", "--effort", "low")
	e.run(nil, "sync")
	if got := stubArgs(e.mustWrapper("claude-work", []string{"APROFILE_FLAVOR=quick"})); got != "[--dangerously-skip-permissions --effort low]" {
		t.Errorf("quick before the removal: %s", got)
	}
	e.run(nil, "flavor", "remove", "claude/work", "quick")
	e.run(nil, "sync")
	if out := e.run(nil, "flavor", "list", "claude/work"); out != "deep  effort xhigh\n" {
		t.Errorf("flavor list after the removal = %q", out)
	}
	if out := e.run(nil, "show", "claude/work"); strings.Contains(out, "quick") {
		t.Errorf("show still lists quick:\n%s", out)
	}
	out, err := e.runWrapper("claude-work", []string{"APROFILE_FLAVOR=quick"})
	if code := exitStatus(err); code != 2 || out != "aprofile: profile claude/work has no flavor 'quick'; its flavors: deep (after changing flavors, run: aprofile sync)\n" {
		t.Errorf("starting the removed flavor: exit %d, output %q", code, out)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"flavor", "add", "claude/work", "bad", "--effort", "turbo"}, "accepted: low, medium, high, xhigh, max"},
		{[]string{"flavor", "add", "claude/work", "x1", "--env", "ANTHROPIC_MODEL=y"}, "managed by aprofile"},
		{[]string{"flavor", "add", "opencode/main", "deep", "--model", "m"}, "no flavor model option"},
		{[]string{"flavor", "add", "claude/work", "default", "--effort", "low"}, "not be default"},
	} {
		out, err := e.tryRun(nil, c.args...)
		if err == nil || !strings.Contains(out, c.want) {
			t.Errorf("%v: %v\n%s", c.args, err, out)
		}
	}
}

// SC-005: a harnesses.d override gives OpenCode an effort and a yolo option; the
// CLI accepts them and the wrapper passes them, with no code change.
func TestFlavorHarnessesDOverride(t *testing.T) {
	e := newEnv(t)
	e.writeHarness("opencode.yaml", "name: opencode\neffort_arg: [\"--variant\", \"{effort}\"]\neffort_values: [fast, slow]\n"+
		"yolo:\n  args: [\"--auto\"]\n  description: approves everything\n")
	if out, err := e.tryRun(nil, "flavor", "add", "opencode/main", "fast", "--effort", "fast"); err == nil {
		t.Fatalf("flavor add before the profile exists must fail:\n%s", out)
	}
	e.run(nil, "add", "opencode/main", "--yolo")
	e.run(nil, "flavor", "add", "opencode/main", "fast", "--effort", "fast")
	if out, err := e.tryRun(nil, "flavor", "add", "opencode/main", "odd", "--effort", "high"); err == nil || !strings.Contains(out, "accepted: fast, slow") {
		t.Errorf("an effort the override does not list: %v\n%s", err, out)
	}
	e.run(nil, "sync")
	stub := filepath.Dir(testutil.BuildBinary(t, "github.com/rhuss/aprofile/tests/fixtures/stub", "opencode"))
	path := "PATH=" + stub + string(os.PathListSeparator) + pathOf(e)
	out := e.mustWrapper("opencode-main", []string{path, "APROFILE_FLAVOR=fast"}, "run")
	if got := stubArgs(out); got != "[--auto --variant fast run]" {
		t.Errorf("opencode args = %s, want [--auto --variant fast run]", got)
	}
}

// pathOf returns the PATH of the hermetic environment.
func pathOf(e *env) string {
	for _, kv := range e.vars {
		if p, ok := strings.CutPrefix(kv, "PATH="); ok {
			return p
		}
	}
	return ""
}

// FR-024: yolo and flavors never reach the profile folder's harness settings: after
// edit --yolo, flavor add and sync, settings.json and config.toml are byte-identical.
func TestFlavorNotInFolder(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude/work", "--share", "content", "--auth-kind", "oauth-login", "--model", "sonnet", "--env-literal", "TEAM=a")
	e.run(nil, "add", "codex/work", "--share", "content", "--model", "gpt-a")
	e.run(nil, "sync")
	// Codex creates config.toml on its first start; give the folder one so the
	// comparison covers it.
	writeFile(t, filepath.Join(e.configDir("codex", "work"), "config.toml"), "model_provider = \"openai\"\n")
	e.run(nil, "sync")
	files := []string{
		filepath.Join(e.configDir("claude", "work"), "settings.json"),
		filepath.Join(e.configDir("codex", "work"), "config.toml"),
	}
	before := map[string][]byte{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil || len(data) == 0 {
			t.Fatalf("%s must exist before the change: %v", f, err)
		}
		before[f] = data
	}
	for _, id := range []string{"claude/work", "codex/work"} {
		e.run(nil, "edit", id, "--yolo")
		e.run(nil, "flavor", "add", id, "deep", "--model", "m2", "--effort", "high", "--env-literal", "FOO=1")
		e.run(nil, "flavor", "add", id, "careful", "--no-yolo")
	}
	e.run(nil, "sync")
	for _, f := range files {
		after, err := os.ReadFile(f)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if !bytes.Equal(before[f], after) {
			t.Errorf("%s changed:\nbefore %s\nafter  %s", f, before[f], after)
		}
	}
}
