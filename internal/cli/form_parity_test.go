package cli

import (
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
	"github.com/rhuss/aprofile/internal/tui"
)

// newTestApp builds an app against a hermetic HOME/XDG root (Constitution VII). It
// discards command output so a test never writes to the real terminal.
func newTestApp(t *testing.T) *app {
	t.Helper()
	testutil.HermeticHome(t)
	cmd := &cobra.Command{}
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	a, err := newApp(cmd)
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	return a
}

// TestFormAddMatchesFlagAdd proves the form-driven add and the flag-driven add converge
// on the same stored profile (FR-043, SC-008): both route through createProfileFromFlags,
// so a profile entered in the form is byte-for-byte the equivalent command's profile.
func TestFormAddMatchesFlagAdd(t *testing.T) {
	a := newTestApp(t)
	def, ok := a.set.Get("claude")
	if !ok {
		t.Fatal("claude definition missing")
	}

	// Flag path: values arrive as command-line flags.
	flagF := &profileFlags{
		label: "Work", color: "blue", icon: "W",
		model: "m1", endpoint: "https://ep",
		authKind: "oauth-token", authKey: "env:TOK",
		herdrAgent: "coder",
		share:      "none",
	}
	if err := createProfileFromFlags(a, def, "claude", "viaflags", flagF); err != nil {
		t.Fatalf("flag add: %v", err)
	}

	// Form path: the same values arrive as tui.FormValues and are mapped onto the
	// shared flags with the same helper the interactive path uses.
	v := tui.FormValues{
		Label: "Work", Color: "blue", Icon: "W",
		Model: "m1", Endpoint: "https://ep",
		AuthKind: "oauth-token", AuthKey: "env:TOK",
		HerdrAgent: "coder",
		Share:      "none",
	}
	formF := &profileFlags{}
	applyFormValues(formF, v)
	if err := createProfileFromFlags(a, def, "claude", "viaform", formF); err != nil {
		t.Fatalf("form add: %v", err)
	}

	pFlag, err := a.store.Load("claude", "viaflags")
	if err != nil {
		t.Fatalf("load flag profile: %v", err)
	}
	pForm, err := a.store.Load("claude", "viaform")
	if err != nil {
		t.Fatalf("load form profile: %v", err)
	}
	// Compare every field except the name (the only intentional difference).
	pFlag.Name = ""
	pForm.Name = ""
	if !reflect.DeepEqual(pFlag, pForm) {
		t.Errorf("form-add and flag-add produced different profiles:\nflag: %+v\nform: %+v", pFlag, pForm)
	}
}

// TestRequiredAddFlags checks what counts as a missing required value: the auth key is
// required for an auth kind that declares variables and not for an interactive kind or
// a harness with no auth kinds (so the non-TTY error and the form trigger correctly).
func TestRequiredAddFlags(t *testing.T) {
	a := newTestApp(t)
	claude, _ := a.set.Get("claude")

	// Default kind (auth-token declares a variable) with no key: required.
	if got := requiredAddFlags(claude, &profileFlags{}); len(got) != 1 || got[0] != "--auth-key" {
		t.Errorf("claude default without key: got %v, want [--auth-key]", got)
	}
	// A key supplied: nothing required.
	if got := requiredAddFlags(claude, &profileFlags{authKey: "env:TOK"}); got != nil {
		t.Errorf("claude with key: got %v, want nil", got)
	}
	// An interactive kind (oauth-login declares no variable): nothing required.
	if got := requiredAddFlags(claude, &profileFlags{authKind: "oauth-login"}); got != nil {
		t.Errorf("claude oauth-login: got %v, want nil", got)
	}
}

// TestFormOffersShareLevels checks the form's share choice (US2 AS2): every level
// with its single-source description and at least one use case, the current one
// first.
func TestFormOffersShareLevels(t *testing.T) {
	a := newTestApp(t)
	def, _ := a.set.Get("claude")
	cfg := profileFormConfig(a, def, &profileFlags{share: "none"})
	if len(cfg.ShareOptions) != 3 || cfg.ShareOptions[0].Value != "none" {
		t.Fatalf("share options = %+v", cfg.ShareOptions)
	}
	for _, o := range cfg.ShareOptions {
		if o.Description != levelDescription(profile.Share(o.Value)) || len(o.UseCases) == 0 {
			t.Errorf("option %s lacks its description or use cases: %+v", o.Value, o)
		}
	}
}

// spec 003 T034 (FR-027): the form offers isolated, home and the harness's own
// groups, never the default setup as a choice, and a form-chosen group stores the
// same profile as --group.
func TestFormGroupChoiceMatchesFlag(t *testing.T) {
	a := newTestApp(t)
	testutil.SeedDefaultsAt(t, a.paths.Home, "claude")
	if _, err := a.groups().Create("claude", "work", time.Now()); err != nil {
		t.Fatal(err)
	}
	def, _ := a.set.Get("claude")
	cfg := profileFormConfig(a, def, &profileFlags{})
	var values []string
	for _, o := range cfg.GroupOptions {
		values = append(values, o.Value)
		if strings.Contains(strings.ToLower(o.Value), "default") {
			t.Errorf("the default setup is offered as a group choice: %+v", o)
		}
	}
	if strings.Join(values, ",") != ",home,work" {
		t.Errorf("group options = %q, want isolated, home, work", values)
	}
	oc, _ := a.set.Get("opencode")
	if cfg := profileFormConfig(a, oc, &profileFlags{}); len(cfg.GroupOptions) != 0 {
		t.Errorf("opencode must not offer groups: %+v", cfg.GroupOptions)
	}

	if err := createProfileFromFlags(a, def, "claude", "viaflags", &profileFlags{authKind: "oauth-login", share: "all", group: "work"}); err != nil {
		t.Fatalf("flag add: %v", err)
	}
	formF := &profileFlags{}
	applyFormValues(formF, tui.FormValues{AuthKind: "oauth-login", Share: "all", HistoryGroup: "work"})
	if err := createProfileFromFlags(a, def, "claude", "viaform", formF); err != nil {
		t.Fatalf("form add: %v", err)
	}
	pFlag, _ := a.store.Load("claude", "viaflags")
	pForm, _ := a.store.Load("claude", "viaform")
	pFlag.Name, pForm.Name = "", ""
	if !reflect.DeepEqual(pFlag, pForm) || pForm.HistoryGroup != "work" {
		t.Errorf("form and flag add differ:\nflag: %+v\nform: %+v", pFlag, pForm)
	}
	if got := formEditDefaults(pForm).group; got != "work" {
		t.Errorf("edit form pre-fill group = %q", got)
	}
}

// Spec 007 T037: the yolo toggle gives the same profile as --yolo, the edit form
// clears it like --no-yolo, and the toggle is offered only where the harness has a
// yolo option.
func TestFormYoloMatchesFlag(t *testing.T) {
	a := newTestApp(t)
	def, _ := a.set.Get("claude")
	if err := createProfileFromFlags(a, def, "claude", "viaflags", &profileFlags{authKind: "oauth-login", share: "none", yolo: true}); err != nil {
		t.Fatalf("flag add: %v", err)
	}
	formF := &profileFlags{}
	applyFormValues(formF, tui.FormValues{AuthKind: "oauth-login", Share: "none", Yolo: true})
	if err := createProfileFromFlags(a, def, "claude", "viaform", formF); err != nil {
		t.Fatalf("form add: %v", err)
	}
	pFlag, _ := a.store.Load("claude", "viaflags")
	pForm, _ := a.store.Load("claude", "viaform")
	pFlag.Name, pForm.Name = "", ""
	if !pForm.Yolo || !reflect.DeepEqual(pFlag, pForm) {
		t.Errorf("form and flag add differ:\nflag: %+v\nform: %+v", pFlag, pForm)
	}
	if !formEditDefaults(pForm).yolo {
		t.Error("the edit form is not pre-filled with yolo on")
	}
	p, _ := a.store.Load("claude", "viaform")
	cmd := &cobra.Command{}
	cmd.SetOut(io.Discard)
	v := formValuesFromFlags(formEditDefaults(p))
	v.Yolo = false
	if err := applyEditForm(a, cmd, p, def, v); err != nil {
		t.Fatalf("edit form: %v", err)
	}
	if p, _ := a.store.Load("claude", "viaform"); p.Yolo {
		t.Error("turning the toggle off in the edit form did not clear yolo")
	}
	if !profileFormConfig(a, def, &profileFlags{}).SupportsYolo {
		t.Error("claude's form must offer the yolo toggle")
	}
	oc, _ := a.set.Get("opencode")
	if profileFormConfig(a, oc, &profileFlags{}).SupportsYolo {
		t.Error("opencode's form must not offer the yolo toggle")
	}
}

// The flavor form's values give the same flavor as flavor add, it offers the
// definition's effort values, and its validation refuses what flavor add refuses
// with the CLI's messages.
func TestFlavorFormMatchesFlavorAdd(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high", "--no-yolo",
		"--env", "R=env:SRC", "--env-literal", "L="+strings.Repeat("x", 40))
	a := currentApp(t)
	p, def, err := loadForFlavor(a, "claude/work")
	if err != nil {
		t.Fatal(err)
	}
	cfg := flavorFormConfig(p, def, nil)
	if !reflect.DeepEqual(cfg.EffortValues, def.EffortValues) || !cfg.HasModel || !cfg.HasYolo {
		t.Errorf("form config = %+v", cfg)
	}
	v := tui.FlavorValues{Name: "twin", Model: "opus", Effort: "high", Yolo: tui.YoloOff,
		Env: "R=env:SRC\nliteral L=" + strings.Repeat("x", 40) + "\n"}
	if err := cfg.Validate(v); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if err := saveFlavorFromForm(a, p, def, v, ""); err != nil {
		t.Fatalf("save: %v", err)
	}
	p = loadProfile(t, "claude", "work")
	deep, _ := p.Flavor("deep")
	twin, ok := p.Flavor("twin")
	if !ok {
		t.Fatalf("twin not stored: %+v", p.Flavors)
	}
	same := *twin
	same.Name = "deep"
	if !reflect.DeepEqual(*deep, same) {
		t.Errorf("form flavor differs from flavor add:\nadd:  %+v\nform: %+v", *deep, *twin)
	}
	// The edit form is pre-filled with the stored flavor and saves it unchanged.
	ecfg := flavorFormConfig(p, def, deep)
	if ecfg.Editing != "deep" || ecfg.Values.Effort != "high" || ecfg.Values.Yolo != tui.YoloOff || !strings.Contains(ecfg.Values.Env, "literal L=") {
		t.Errorf("edit form pre-fill = %+v", ecfg.Values)
	}
	if err := saveFlavorFromForm(a, p, def, ecfg.Values, "deep"); err != nil {
		t.Fatalf("save unchanged: %v", err)
	}
	if again, _ := loadProfile(t, "claude", "work").Flavor("deep"); !reflect.DeepEqual(again, deep) {
		t.Errorf("saving the unchanged edit form changed the flavor: %+v", again)
	}

	for _, c := range []struct {
		v    tui.FlavorValues
		want string
	}{
		{tui.FlavorValues{Name: "bad", Effort: "turbo"}, "effort turbo is not accepted by claude; accepted: low, medium, high, xhigh, max"},
		{tui.FlavorValues{Name: "bad", Env: "ANTHROPIC_MODEL=x"}, "variable ANTHROPIC_MODEL is managed by aprofile for this profile (model variable); a flavor cannot set it"},
		{tui.FlavorValues{Name: "deep", Effort: "low"}, "profile claude/work already has flavor deep"},
		{tui.FlavorValues{Name: "empty"}, "flavor empty must set at least one of"},
		{tui.FlavorValues{Name: "bad", Env: "no-equals"}, "expected NAME=value (the input is not shown"},
	} {
		if err := cfg.Validate(c.v); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("validate %+v: %v, want %q", c.v, err, c.want)
		}
	}
}

// The flavor edit form follows flavor edit (FR-022): a stored setting the
// definition no longer takes is kept and never blocks an unrelated change, a stored
// effort it no longer lists stays a choice, and unchanged variables keep their
// stored values exactly.
func TestFlavorEditFormKeepsStoredSettings(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high",
		"--env-literal", "L=trailing space ")
	a := currentApp(t)
	p, def, err := loadForFlavor(a, "claude/work")
	if err != nil {
		t.Fatal(err)
	}
	deep, _ := p.Flavor("deep")
	// A harnesses.d override took away the flavor model option and the effort high.
	d := *def
	d.FlavorModelArg = nil
	d.EffortValues = []string{"low", "medium"}
	cfg := flavorFormConfig(p, &d, deep)
	if cfg.HasModel || !reflect.DeepEqual(cfg.EffortValues, []string{"low", "medium", "high"}) {
		t.Fatalf("form config = %+v", cfg)
	}
	v := cfg.Values
	v.Yolo = tui.YoloOn
	if err := cfg.Validate(v); err != nil {
		t.Fatalf("an unrelated change is refused: %v", err)
	}
	if err := saveFlavorFromForm(a, p, &d, v, "deep"); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, _ := loadProfile(t, "claude", "work").Flavor("deep")
	on := true
	want := profile.Flavor{Name: "deep", Model: "opus", Effort: "high", Yolo: &on, Env: deep.Env}
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("edited flavor = %+v, want %+v", *got, want)
	}
	// A changed setting is still checked against the definition.
	v.Effort = "max"
	if err := cfg.Validate(v); err == nil || !strings.Contains(err.Error(), "effort max is not accepted") {
		t.Errorf("a new effort the definition does not list: %v", err)
	}
}

// Variables the form's text field cannot show unchanged (a tab, a trailing space)
// are kept as stored when another variable is edited, and named in the form.
func TestFlavorEditFormKeepsUnshowableVariables(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--effort", "high",
		"--env-literal", "TAB=a\tb", "--env-literal", "EDGE=x ", "--env-literal", "PLAIN=1", "--env-literal", "BAD=a\xffb")
	a := currentApp(t)
	p, def, err := loadForFlavor(a, "claude/work")
	if err != nil {
		t.Fatal(err)
	}
	deep, _ := p.Flavor("deep")
	cfg := flavorFormConfig(p, def, deep)
	if !reflect.DeepEqual(cfg.KeptEnv, []string{"TAB", "EDGE", "BAD"}) || strings.Contains(cfg.Values.Env, "TAB=") || !strings.Contains(cfg.Values.Env, "literal PLAIN=1") ||
		!strings.Contains(cfg.KeptEnvRemove, "aprofile flavor edit claude/work deep --unset-env NAME") {
		t.Fatalf("form: kept %v, text %q", cfg.KeptEnv, cfg.Values.Env)
	}
	v := cfg.Values
	v.Env = "literal PLAIN=2\nNEW=3\n  literal TRAIL=y  \n"
	if err := saveFlavorFromForm(a, p, def, v, "deep"); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, _ := loadProfile(t, "claude", "work").Flavor("deep")
	want := []profile.ExtraEnvVar{{Name: "TAB", Value: "a\tb", Literal: true}, {Name: "EDGE", Value: "x ", Literal: true},
		{Name: "PLAIN", Value: "2", Literal: true}, {Name: "BAD", Value: "a\xffb", Literal: true},
		{Name: "NEW", Value: "3"}, {Name: "TRAIL", Value: "y  ", Literal: true}}
	if !reflect.DeepEqual(got.Env, want) {
		t.Errorf("env = %+v, want %+v", got.Env, want)
	}
}
