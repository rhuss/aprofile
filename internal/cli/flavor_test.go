package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Feature 007: the aprofile flavor command group.

// loadProfile reads a profile from the hermetic store.
func loadProfile(t *testing.T, h, n string) *profile.Profile {
	t.Helper()
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	p, err := profile.NewStore(paths).Load(h, n)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// wrapperBytes returns the wrapper file of a profile ("" when absent).
func wrapperBytes(t *testing.T, name string) string {
	t.Helper()
	paths, _ := config.ResolvePaths()
	data, _ := os.ReadFile(filepath.Join(paths.BinDir, name))
	return string(data)
}

func flavorSetup(t *testing.T) {
	t.Helper()
	testutil.HermeticHome(t)
	t.Setenv("PATH", "/usr/bin:/bin")
	mustCLI(t, "add", "claude/work", "--auth-kind", "oauth-login", "--model", "sonnet", "--env-literal", "TEAM=platform")
	mustCLI(t, "add", "opencode/main")
	mustCLI(t, "sync")
}

// --- T014: flavor add (US1) ---

func TestFlavorAdd(t *testing.T) {
	flavorSetup(t)
	before := wrapperBytes(t, "claude-work")
	if before == "" {
		t.Fatal("sync wrote no wrapper")
	}
	out := mustCLI(t, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high",
		"--env", "REGION=env:CLOUD_REGION", "--env-literal", "MAX_THINKING_TOKENS=32000")
	if !strings.Contains(out, "(run: aprofile sync)") || !strings.Contains(out, "deep") {
		t.Errorf("flavor add output = %q", out)
	}
	if after := wrapperBytes(t, "claude-work"); after != before {
		t.Error("flavor add must not write the wrapper (only sync does)")
	}
	p := loadProfile(t, "claude", "work")
	f, ok := p.Flavor("deep")
	if !ok {
		t.Fatalf("flavor deep not stored: %+v", p.Flavors)
	}
	want := profile.Flavor{Name: "deep", Model: "opus", Effort: "high", Env: []profile.ExtraEnvVar{
		{Name: "REGION", Value: "env:CLOUD_REGION"}, {Name: "MAX_THINKING_TOKENS", Value: "32000", Literal: true},
	}}
	if !reflect.DeepEqual(*f, want) {
		t.Errorf("stored flavor = %+v, want %+v", *f, want)
	}
	// A second flavor with only an effort.
	mustCLI(t, "flavor", "add", "claude/work", "quick", "--effort", "low")
	if p := loadProfile(t, "claude", "work"); len(p.Flavors) != 2 {
		t.Errorf("flavors = %+v", p.Flavors)
	}
}

func TestFlavorAddRefusals(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--effort", "high")
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"claude/work", "deep", "--effort", "low"}, "profile claude/work already has flavor deep"},
		{[]string{"claude/work", "Deep", "--effort", "low"}, "flavor name Deep must match ^[a-z][a-z0-9-]{0,62}[a-z0-9]$ and not be default"},
		{[]string{"claude/work", "default", "--effort", "low"}, "flavor name default must match ^[a-z][a-z0-9-]{0,62}[a-z0-9]$ and not be default"},
		{[]string{"claude/work", "empty"}, "flavor empty must set at least one of --model, --effort, --yolo/--no-yolo, --env"},
		{[]string{"claude/work", "turbo", "--effort", "turbo"}, "effort turbo is not accepted by claude; accepted: low, medium, high, xhigh, max"},
		{[]string{"opencode/main", "deep", "--model", "m"}, "harness opencode has no flavor model option; --model is not supported for it"},
		{[]string{"opencode/main", "deep", "--effort", "high"}, "harness opencode has no effort option; --effort is not supported for it"},
		{[]string{"claude/work", "bad", "--env", "ANTHROPIC_MODEL=x"}, "variable ANTHROPIC_MODEL is managed by aprofile for this profile (model variable); a flavor cannot set it"},
		{[]string{"claude/work", "bad", "--env-literal", "TEAM=x"}, "variable TEAM is managed by aprofile for this profile"},
		{[]string{"claude/work", "bad", "--env", "APROFILE_MINE=x"}, "variable APROFILE_MINE is managed by aprofile for this profile"},
		{[]string{"claude/work", "bad", "--env", "CLAUDE_CONFIG_DIR=/x"}, "variable CLAUDE_CONFIG_DIR is managed by aprofile for this profile"},
		{[]string{"claude/work", "bad", "--env", "TOKEN=sk-abc"}, "looks like a secret"},
		{[]string{"claude/work", "bad", "--env", "1BAD=x"}, "invalid env var name: it must match"},
		{[]string{"claude/nope", "deep", "--effort", "low"}, "claude/nope"},
	}
	for _, c := range cases {
		out, err := runCLI(t, append([]string{"flavor", "add"}, c.args...)...)
		if err == nil {
			t.Errorf("flavor add %v: want an error, got none:\n%s", c.args, out)
			continue
		}
		if msg := out + err.Error(); !strings.Contains(msg, c.want) {
			t.Errorf("flavor add %v: message lacks %q:\n%s", c.args, c.want, msg)
		}
	}
	if p := loadProfile(t, "claude", "work"); len(p.Flavors) != 1 {
		t.Errorf("refused adds changed the profile: %+v", p.Flavors)
	}
	if p := loadProfile(t, "opencode", "main"); len(p.Flavors) != 0 {
		t.Errorf("refused adds changed opencode/main: %+v", p.Flavors)
	}
}

func TestFlavorNoSubcommandPrintsHelp(t *testing.T) {
	testutil.HermeticHome(t)
	out, err := runCLI(t, "flavor")
	if err != nil {
		t.Fatalf("aprofile flavor: %v\n%s", err, out)
	}
	for _, want := range []string{"add", "APROFILE_FLAVOR"} {
		if !strings.Contains(out, want) {
			t.Errorf("help lacks %q:\n%s", want, out)
		}
	}
}

// --- T020: --yolo and --no-yolo on flavor add (US2) ---

func TestFlavorYoloFlags(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "flavor", "add", "claude/work", "fast", "--yolo")
	mustCLI(t, "flavor", "add", "claude/work", "careful", "--no-yolo")
	p := loadProfile(t, "claude", "work")
	if f, _ := p.Flavor("fast"); f == nil || f.Yolo == nil || !*f.Yolo {
		t.Errorf("fast = %+v", f)
	}
	if f, _ := p.Flavor("careful"); f == nil || f.Yolo == nil || *f.Yolo {
		t.Errorf("careful = %+v", f)
	}
	// Review R-14: cobra's mutual exclusion refuses both flags, with its message, on
	// add and on edit.
	mutex := "if any flags in the group [yolo no-yolo] are set none of the others can be; [no-yolo yolo] were all set"
	for _, args := range [][]string{
		{"flavor", "add", "claude/work", "both", "--yolo", "--no-yolo"},
		{"flavor", "edit", "claude/work", "fast", "--no-yolo", "--yolo"},
	} {
		if out, err := runCLI(t, args...); err == nil || !strings.Contains(out+err.Error(), mutex) {
			t.Errorf("%v: err %v, out %q, want %q", args, err, out, mutex)
		}
	}
	if f, _ := loadProfile(t, "claude", "work").Flavor("fast"); f == nil || f.Yolo == nil || !*f.Yolo {
		t.Errorf("a refused edit changed fast: %+v", f)
	}
	for _, flag := range []string{"--yolo", "--no-yolo"} {
		out, err := runCLI(t, "flavor", "add", "opencode/main", "yo", flag)
		if err == nil || !strings.Contains(out+err.Error(), "harness opencode has no yolo option; "+flag+" is not supported for it") {
			t.Errorf("flavor add opencode %s: %v\n%s", flag, err, out)
		}
	}
}

// --- T026: flavor edit, remove and list (US4) ---

func TestFlavorEdit(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high", "--env-literal", "A=1", "--env-literal", "B=2")
	mustCLI(t, "sync")
	before := wrapperBytes(t, "claude-work")
	out := mustCLI(t, "flavor", "edit", "claude/work", "deep", "--effort", "xhigh")
	if !strings.Contains(out, "(run: aprofile sync)") {
		t.Errorf("flavor edit output = %q", out)
	}
	if wrapperBytes(t, "claude-work") != before {
		t.Error("flavor edit must not write the wrapper")
	}
	f, _ := loadProfile(t, "claude", "work").Flavor("deep")
	if f.Effort != "xhigh" || f.Model != "opus" || len(f.Env) != 2 {
		t.Errorf("after --effort: %+v", f)
	}
	mustCLI(t, "flavor", "edit", "claude/work", "deep", "--unset", "model", "--unset-env", "A", "--yolo")
	f, _ = loadProfile(t, "claude", "work").Flavor("deep")
	if f.Model != "" || len(f.Env) != 1 || f.Env[0].Name != "B" || f.Yolo == nil || !*f.Yolo {
		t.Errorf("after --unset model --unset-env A --yolo: %+v", f)
	}
	mustCLI(t, "flavor", "edit", "claude/work", "deep", "--unset", "yolo", "--unset", "effort", "--env", "C=env:SRC", "--env-literal", "B=3")
	f, _ = loadProfile(t, "claude", "work").Flavor("deep")
	if f.Yolo != nil || f.Effort != "" || len(f.Env) != 2 || f.Env[0].Value != "3" || f.Env[1].Name != "C" {
		t.Errorf("after --unset yolo --unset effort --env C --env-literal B=3: %+v", f)
	}

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"deep", "--unset-env", "B", "--unset-env", "C"}, "flavor deep must set at least one of --model, --effort, --yolo/--no-yolo, --env (use: aprofile flavor remove claude/work deep)"},
		{[]string{"deep", "--effort", "high", "--unset", "effort"}, "flavor deep: --effort and --unset effort together"},
		{[]string{"deep", "--yolo", "--unset", "yolo"}, "flavor deep: --yolo and --unset yolo together"},
		{[]string{"deep", "--no-yolo", "--unset", "yolo"}, "flavor deep: --no-yolo and --unset yolo together"},
		{[]string{"deep", "--env", "C=1", "--unset-env", "C"}, "flavor deep: --env C and --unset-env C together"},
		{[]string{"deep", "--unset", "model"}, "flavor deep does not set model"},
		{[]string{"deep", "--unset-env", "NOPE"}, "flavor deep does not set NOPE"},
		{[]string{"deep", "--unset", "colour"}, "--unset colour: must be model, effort or yolo"},
		{[]string{"nope", "--effort", "low"}, "profile claude/work has no flavor nope"},
		{[]string{"deep"}, "nothing to change"},
		{[]string{"deep", "--effort", "turbo"}, "effort turbo is not accepted by claude"},
		{[]string{"deep", "--env", "ANTHROPIC_MODEL=x"}, "variable ANTHROPIC_MODEL is managed by aprofile for this profile"},
	}
	for _, c := range cases {
		out, err := runCLI(t, append([]string{"flavor", "edit", "claude/work"}, c.args...)...)
		if err == nil || !strings.Contains(out+err.Error(), c.want) {
			t.Errorf("flavor edit %v: want %q, got %v\n%s", c.args, c.want, err, out)
		}
	}
	if g, _ := loadProfile(t, "claude", "work").Flavor("deep"); !reflect.DeepEqual(g, f) {
		t.Errorf("refused edits changed the flavor: %+v", g)
	}

	// --unset yolo always works, also on a harness without a yolo option.
	handEdit(t, "opencode", "main", "", "flavors:\n  - name: deep\n    yolo: true\n    env:\n      - name: FOO\n        value: \"1\"\n")
	mustCLI(t, "flavor", "edit", "opencode/main", "deep", "--unset", "yolo")
	if g, _ := loadProfile(t, "opencode", "main").Flavor("deep"); g.Yolo != nil {
		t.Errorf("--unset yolo on opencode: %+v", g)
	}
}

func TestFlavorRemoveAndList(t *testing.T) {
	flavorSetup(t)
	if out := mustCLI(t, "flavor", "list", "claude/work"); !strings.Contains(out, "claude/work has no flavors") {
		t.Errorf("empty list = %q", out)
	}
	mustCLI(t, "flavor", "add", "claude/work", "quick", "--effort", "low")
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high", "--no-yolo", "--env", "R=env:SRC", "--env-literal", "L=v")
	if out, want := mustCLI(t, "flavor", "list", "claude/work"), "deep   model opus, effort high, yolo off, env R, L\nquick  effort low\n"; out != want {
		t.Errorf("flavor list = %q, want %q", out, want)
	}
	js := mustCLI(t, "flavor", "list", "claude/work", "--json")
	var got struct {
		FormatVersion int    `json:"format_version"`
		Profile       string `json:"profile"`
		Flavors       []struct {
			Name   string           `json:"name"`
			Model  string           `json:"model"`
			Effort string           `json:"effort"`
			Yolo   *bool            `json:"yolo"`
			Env    []map[string]any `json:"env"`
		} `json:"flavors"`
	}
	if err := json.Unmarshal([]byte(js), &got); err != nil {
		t.Fatalf("flavor list --json: %v\n%s", err, js)
	}
	if got.FormatVersion != 1 || got.Profile != "claude/work" || len(got.Flavors) != 2 {
		t.Fatalf("flavor list --json = %+v", got)
	}
	d, q := got.Flavors[0], got.Flavors[1]
	if d.Name != "deep" || d.Model != "opus" || d.Effort != "high" || d.Yolo == nil || *d.Yolo || q.Yolo != nil {
		t.Errorf("json flavors = %+v", got.Flavors)
	}
	wantEnv := []map[string]any{{"name": "R", "kind": "reference", "reference": "env:SRC"}, {"name": "L", "kind": "literal"}}
	if !reflect.DeepEqual(d.Env, wantEnv) || q.Env == nil || len(q.Env) != 0 {
		t.Errorf("json env = %v and %v, want %v and []", d.Env, q.Env, wantEnv)
	}
	if strings.Contains(js, `"v"`) {
		t.Errorf("a literal value is withheld from --json:\n%s", js)
	}
	for _, raw := range []string{`"yolo": null`, `"yolo": false`} {
		if !strings.Contains(js, raw) {
			t.Errorf("--json lacks %s:\n%s", raw, js)
		}
	}

	mustCLI(t, "sync")
	before := wrapperBytes(t, "claude-work")
	out := mustCLI(t, "flavor", "remove", "claude/work", "quick")
	if !strings.Contains(out, "(run: aprofile sync)") {
		t.Errorf("flavor remove output = %q", out)
	}
	if wrapperBytes(t, "claude-work") != before {
		t.Error("flavor remove must not write the wrapper")
	}
	if p := loadProfile(t, "claude", "work"); len(p.Flavors) != 1 || p.Flavors[0].Name != "deep" {
		t.Errorf("after remove: %+v", p.Flavors)
	}
	if out, err := runCLI(t, "flavor", "remove", "claude/work", "quick"); err == nil || !strings.Contains(out+err.Error(), "profile claude/work has no flavor quick") {
		t.Errorf("removing an unknown flavor: %v\n%s", err, out)
	}
}

// Rename keeps a profile's flavors and yolo setting.
func TestRenameKeepsFlavors(t *testing.T) {
	flavorSetup(t)
	fakeRunning(t, false, true)
	mustCLI(t, "edit", "claude/work", "--yolo")
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--effort", "high")
	mustCLI(t, "rename", "claude/work", "team")
	p := loadProfile(t, "claude", "team")
	if !p.Yolo || len(p.Flavors) != 1 || p.Flavors[0].Name != "deep" {
		t.Errorf("renamed profile = yolo %v, flavors %+v", p.Yolo, p.Flavors)
	}
}

// Review fixes: values that would change a profile or flavor without saying so
// are refused (an explicit --yolo=false would leave a flavor inheriting the
// profile's bypass mode), and the flavor contract names are reserved for the
// wrapper (FR-009, FR-012).
func TestFlavorFlagValuesRefused(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "edit", "claude/work", "--yolo")
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"edit", "claude/work", "--yolo=false"}, "--yolo takes no value"},
		{[]string{"add", "claude/other", "--no-yolo=false"}, "--no-yolo takes no value"},
		{[]string{"flavor", "add", "claude/work", "nofalse", "--yolo=false", "--effort", "low"}, "--yolo takes no value"},
		{[]string{"flavor", "edit", "claude/work", "deep", "--no-yolo=false"}, "--no-yolo takes no value"},
		{[]string{"flavor", "add", "claude/work", "empty", "--model", "", "--effort", "low"}, "--model needs a value"},
		{[]string{"flavor", "edit", "claude/work", "deep", "--effort", ""}, "--effort needs a value; to fall back to the profile, use --unset effort"},
		{[]string{"edit", "claude/work", "--env-literal", "APROFILE_FLAVOR=deep"}, `profile claude/work: extra env "APROFILE_FLAVOR" is reserved for the flavor contract`},
		{[]string{"edit", "claude/work", "--env", "APROFILE_ACTIVE_FLAVOR=x"}, `"APROFILE_ACTIVE_FLAVOR" is reserved`},
		{[]string{"add", "claude/other", "--auth-kind", "oauth-login", "--env-literal", "APROFILE_FLAVOR_VARS=FOO"}, `profile claude/other: extra env "APROFILE_FLAVOR_VARS" is reserved`},
	} {
		out, err := runCLI(t, c.args...)
		if err == nil || !strings.Contains(out+err.Error(), c.want) {
			t.Errorf("%v: err %v, out %q, want %q", c.args, err, out, c.want)
		}
	}
	p := loadProfile(t, "claude", "work")
	deep, _ := p.Flavor("deep")
	if !p.Yolo || len(p.Flavors) != 1 || deep.Effort != "high" || deep.Yolo != nil || len(p.ExtraEnv) != 1 {
		t.Errorf("a refused command changed the profile: %+v", p)
	}
}

// A refused reserved name leaves every profile unchanged, including another
// profile's primary flag (the refusal comes before any write).
func TestReservedProfileVarRefusedBeforeWrites(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "add", "claude/other", "--auth-kind", "oauth-login", "--primary")
	if _, err := runCLI(t, "edit", "claude/work", "--primary", "--env-literal", "APROFILE_FLAVOR=deep"); err == nil {
		t.Fatal("the reserved name was accepted")
	}
	if !loadProfile(t, "claude", "other").Primary || loadProfile(t, "claude", "work").Primary {
		t.Error("the refused edit moved the primary flag")
	}
}

// Review R-20: add and edit refuse a profile variable named like one of the
// wrapper's _aprofile_ temporaries before anything is written, as they refuse the
// flavor contract names.
func TestWrapperTempProfileVarRefused(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "add", "claude/other", "--auth-kind", "oauth-login", "--primary")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"add", "claude/third", "--auth-kind", "oauth-login", "--env-literal", "_aprofile_flavor=careful"},
			`profile claude/third: extra env "_aprofile_flavor" is reserved: _aprofile_ names are the wrapper's own temporaries`},
		{[]string{"add", "claude/third", "--auth-kind", "oauth-login", "--env", "_aprofile_yolo=env:X"}, `extra env "_aprofile_yolo" is reserved`},
		{[]string{"edit", "claude/work", "--primary", "--env-literal", "_aprofile_flavor=careful"},
			`profile claude/work: extra env "_aprofile_flavor" is reserved: _aprofile_ names are the wrapper's own temporaries`},
		{[]string{"edit", "claude/work", "--primary", "--env", "_aprofile_caller_yolo=1"}, `extra env "_aprofile_caller_yolo" is reserved`},
	} {
		out, err := runCLI(t, c.args...)
		if err == nil || !strings.Contains(out+err.Error(), c.want) {
			t.Errorf("%v: err %v, out %q, want %q", c.args, err, out, c.want)
		}
	}
	paths, _ := config.ResolvePaths()
	if _, err := os.Stat(paths.ProfileStorePath("claude", "third")); !os.IsNotExist(err) {
		t.Errorf("a refused add created the profile: %v", err)
	}
	if work := loadProfile(t, "claude", "work"); work.Primary || len(work.ExtraEnv) != 1 {
		t.Errorf("a refused edit changed claude/work: primary %v, env %+v", work.Primary, work.ExtraEnv)
	}
	if !loadProfile(t, "claude", "other").Primary {
		t.Error("a refused edit moved the primary flag")
	}
}

// Review R-23: flavor list and flavor remove need only the profile, so they work
// when the profile's harness definition is gone (for example a removed harnesses.d
// file); add and edit check settings against the definition and still need it.
func TestFlavorListRemoveWithoutDefinition(t *testing.T) {
	h := testutil.HermeticHome(t)
	t.Setenv("PATH", "/usr/bin:/bin")
	def := filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "cx.yaml")
	testutil.WriteFile(t, def, "name: cx\nbinary: cx\nwrapper_prefix: cx\nconfig_env:\n  CX_DIR: \".\"\n")
	mustCLI(t, "add", "cx/aa")
	mustCLI(t, "flavor", "add", "cx/aa", "one", "--env-literal", "FOO=1")
	mustCLI(t, "flavor", "add", "cx/aa", "two", "--env-literal", "BAR=2")
	if err := os.Remove(def); err != nil {
		t.Fatal(err)
	}

	if out, want := mustCLI(t, "flavor", "list", "cx/aa"), "one  env FOO\ntwo  env BAR\n"; out != want {
		t.Errorf("flavor list without the definition = %q, want %q", out, want)
	}
	if js := mustCLI(t, "flavor", "list", "cx/aa", "--json"); !strings.Contains(js, `"name": "two"`) {
		t.Errorf("flavor list --json without the definition:\n%s", js)
	}
	if out := mustCLI(t, "flavor", "remove", "cx/aa", "one"); !strings.Contains(out, "removed flavor one from cx/aa") {
		t.Errorf("flavor remove without the definition = %q", out)
	}
	if p := loadProfile(t, "cx", "aa"); len(p.Flavors) != 1 || p.Flavors[0].Name != "two" {
		t.Errorf("after remove: %+v", p.Flavors)
	}
	for _, args := range [][]string{
		{"flavor", "add", "cx/aa", "three", "--env-literal", "BAZ=3"},
		{"flavor", "edit", "cx/aa", "two", "--env-literal", "BAR=3"},
	} {
		out, err := runCLI(t, args...)
		if err == nil || !strings.Contains(out+err.Error(), `unknown harness "cx"`) {
			t.Errorf("%v without the definition: err %v, out %q", args, err, out)
		}
	}
}
