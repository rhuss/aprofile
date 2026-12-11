package launch_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/secret"
)

// unplacedReport plans a profile against settings.json content and returns the
// status report show and doctor describe the unplaced entries from.
func unplacedReport(t *testing.T, p *profile.Profile, content string) launch.StatusReport {
	t.Helper()
	d := builtin(t, "claude")
	doc := settingsDoc(t, content)
	res := plan(t, p, d, doc, launch.Record{})
	return launch.StatusReport{Settings: launch.Decide(p, d, doc), Unplaced: res.Unplaced, Linked: map[string]bool{}}
}

// FINDING-47: the middle branch of UnplacedText (an unplaced entry in the
// profile's own file for a variable or key the wrapper supplies) and show's
// short note.
func TestUnplacedTextOverridesWrapperValue(t *testing.T) {
	cases := []struct {
		name, content, location, msg, short string
		profile                             *profile.Profile
	}{
		{
			name: "reference-valued extra variable",
			profile: &profile.Profile{Harness: "claude", Name: "work", AuthKind: "oauth-login", Share: profile.ShareContent,
				ExtraEnv: []profile.ExtraEnvVar{{Name: "MY_EXTRA", Value: "file:/keys/extra"}}},
			content:  `{"env":{"MY_EXTRA":"hand-set"}}`,
			location: "env.MY_EXTRA",
			msg:      "settings.json sets env MY_EXTRA, which overrides the value the wrapper sets",
			short:    "overrides the value the wrapper sets",
		},
		{
			name: "oauth-token key",
			profile: &profile.Profile{Harness: "claude", Name: "tok", AuthKind: "oauth-token", Share: profile.ShareContent,
				AuthRefs: map[string]secret.Reference{"CLAUDE_CODE_OAUTH_TOKEN": ref(t, "file:/keys/token")}},
			content:  `{"apiKeyHelper":"cat /keys/other"}`,
			location: "apiKeyHelper",
			msg:      "settings.json sets apiKeyHelper, which overrides the value the wrapper sets",
			short:    "overrides the value the wrapper sets",
		},
		{
			name:     "a variable this profile does not set",
			profile:  loginProfile(profile.ShareContent),
			content:  `{"env":{"ANTHROPIC_MODEL":"hand-set"}}`,
			location: "env.ANTHROPIC_MODEL",
			msg:      "settings.json sets env ANTHROPIC_MODEL, which this profile does not set",
			short:    "not set by this profile; overrides it",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := unplacedReport(t, c.profile, c.content)
			if len(r.Unplaced) != 1 || r.Unplaced[0].Location != c.location {
				t.Fatalf("unplaced = %+v, want only %s", r.Unplaced, c.location)
			}
			msg, fix, short := r.UnplacedText(r.Unplaced[0])
			if msg != c.msg || short != c.short || fix != "remove the entry or set it on the profile" {
				t.Errorf("UnplacedText = %q, %q, %q", msg, fix, short)
			}
		})
	}
}

// FINDING-52: step texts and location names are rendered in one place.
func TestStepTextAndDisplayLocation(t *testing.T) {
	for _, c := range []struct {
		step launch.Step
		want string
	}{
		{launch.Step{Kind: launch.StepSet, Location: "env.ANTHROPIC_MODEL"}, "set env ANTHROPIC_MODEL"},
		{launch.Step{Kind: launch.StepRestore, Location: "apiKeyHelper"}, "set apiKeyHelper"},
		{launch.Step{Kind: launch.StepReplaceUser, Location: "env.OTEL_LOGS_EXPORTER"}, "replaced user entry env OTEL_LOGS_EXPORTER"},
		{launch.Step{Kind: launch.StepRemove, Location: "otel.exporter", Note: "restored the previous value"}, "removed otel.exporter (restored the previous value)"},
		{launch.Step{Kind: launch.StepSet, Location: "model_providers.p.auth", Note: "replaces env_key"}, "set model_providers.p.auth (replaces env_key)"},
	} {
		if got := c.step.Text(); got != c.want {
			t.Errorf("%+v: Text() = %q, want %q", c.step, got, c.want)
		}
	}
	if got := launch.DisplayLocation("env.X"); got != "env X" {
		t.Errorf("DisplayLocation(env.X) = %q", got)
	}
	if got := launch.DisplayLocation("otel.exporter"); got != "otel.exporter" {
		t.Errorf("DisplayLocation(otel.exporter) = %q", got)
	}
}

// Feature 007 T028: yolo is a wrapper-only launch setting; flavors never change the
// folder verdict; a flavor variable the folder's settings file also sets is found.

func contentProfile() *profile.Profile {
	return &profile.Profile{Harness: "claude", Name: "work", AuthKind: "oauth-login", Share: profile.ShareContent, Model: "sonnet"}
}

func TestYoloIsWrapperOnly(t *testing.T) {
	d := builtin(t, "claude")
	p := contentProfile()
	p.Yolo = true
	ss := launch.Decide(p, d, settingsDoc(t, `{}`))
	s := expect(t, ss, launch.KindYolo, launch.CarrierWrapper, launch.ReasonLaunchOption)
	if s.Variable != "" || s.Ref != nil {
		t.Errorf("yolo setting = %+v", s)
	}
	f := launch.StatusReport{Settings: ss}.Folder()
	if f.Status != launch.FolderNotSelfContained {
		t.Errorf("folder status = %s, want not self-contained", f.Status)
	}
	var found bool
	for _, w := range f.WrapperOnly {
		if w.Setting == launch.KindYolo {
			found = true
			if w.SettingName() != "yolo" || launch.ReasonText(w.Reason, p, d) != "applied as a launch option" {
				t.Errorf("wrapper-only yolo: %q (%q)", w.SettingName(), launch.ReasonText(w.Reason, p, d))
			}
		}
	}
	if !found {
		t.Errorf("no wrapper-only yolo in %+v", f.WrapperOnly)
	}

	// Yolo off, or a harness without a yolo option: no yolo setting.
	p.Yolo = false
	if _, ok := byKind(launch.Decide(p, d, settingsDoc(t, `{}`)))[launch.KindYolo]; ok {
		t.Error("yolo off must add no setting")
	}
	oc := &profile.Profile{Harness: "opencode", Name: "main", Yolo: true}
	if _, ok := byKind(launch.Decide(oc, builtin(t, "opencode"), launch.Doc{}))[launch.KindYolo]; ok {
		t.Error("a harness without yolo must add no yolo setting")
	}
}

func TestFlavorsKeepFolderVerdict(t *testing.T) {
	d := builtin(t, "claude")
	p := contentProfile()
	before := launch.StatusReport{Settings: launch.Decide(p, d, settingsDoc(t, `{}`))}.Folder()
	on := true
	p.Flavors = []profile.Flavor{
		{Name: "deep", Model: "opus", Effort: "high", Yolo: &on, Env: []profile.ExtraEnvVar{{Name: "MAX_THINKING_TOKENS", Value: "env:SRC"}}},
	}
	after := launch.StatusReport{Settings: launch.Decide(p, d, settingsDoc(t, `{}`))}.Folder()
	if before.Status != launch.FolderSelfContained || !reflect.DeepEqual(before, after) {
		t.Errorf("flavors changed the folder report:\nbefore %+v\nafter  %+v", before, after)
	}
}

func TestFlavorFolderOverrides(t *testing.T) {
	d := builtin(t, "claude")
	p := contentProfile()
	p.Flavors = []profile.Flavor{
		{Name: "deep", Env: []profile.ExtraEnvVar{{Name: "MAX_THINKING_TOKENS", Value: "1"}, {Name: "OTHER", Value: "2"}}},
		{Name: "quick", Effort: "low"},
	}
	doc := settingsDoc(t, `{"env": {"MAX_THINKING_TOKENS": "9", "UNRELATED": "x"}}`)
	got := launch.FlavorFolderOverrides(p, d, doc, nil)
	want := []launch.FlavorOverride{{Flavor: "deep", Variable: "MAX_THINKING_TOKENS", File: "settings.json"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("overrides = %+v, want %+v", got, want)
	}
	if txt := got[0].Text(); txt != "flavor deep: settings.json also sets MAX_THINKING_TOKENS, whose value wins over the flavor's" {
		t.Errorf("text = %q", txt)
	}
	// A harness whose folder carries no environment has none.
	if o := launch.FlavorFolderOverrides(&profile.Profile{Harness: "codex", Name: "x", Flavors: p.Flavors}, builtin(t, "codex"), launch.Doc{}, nil); len(o) != 0 {
		t.Errorf("codex overrides = %+v", o)
	}
}

// The override fix never suggests an edit flavor edit refuses: a variable that is
// the flavor's only setting removes the flavor, and a linked file is named as the
// default setup's.
func TestFlavorOverrideFix(t *testing.T) {
	o := launch.FlavorOverride{Flavor: "fl", Variable: "FOO", File: "settings.json"}
	if got := o.Fix("claude/work"); got != "remove FOO from settings.json, or from the flavor: aprofile flavor edit claude/work fl --unset-env FOO" {
		t.Errorf("fix = %q", got)
	}
	o.Sole, o.Linked = true, true
	if got := o.Fix("claude/work"); !strings.Contains(got, "aprofile flavor remove claude/work fl") || !strings.Contains(got, "the default setup's settings.json") {
		t.Errorf("sole, linked fix = %q", got)
	}
	if !strings.Contains(o.Text(), "settings.json (linked to the default setup) also sets FOO") {
		t.Errorf("text = %q", o.Text())
	}
}

// FlavorFolderOverrides computes Sole and Linked from the profile and the file, and
// skips the variables the wrapper leaves out.
func TestFlavorFolderOverridesComputed(t *testing.T) {
	d := builtin(t, "claude")
	p := &profile.Profile{Harness: "claude", Name: "work", Flavors: []profile.Flavor{
		{Name: "solo", Env: []profile.ExtraEnvVar{{Name: "A", Value: "1"}}},
		{Name: "two", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "A", Value: "1"}, {Name: "TAKEN", Value: "1"}}},
	}}
	file := d.FolderLaunch.EnvFile()
	doc := launch.Doc{Files: map[string]launch.FileDoc{file: {Exists: true, Linked: true,
		JSON: map[string]json.RawMessage{d.FolderLaunch.EnvKey(): json.RawMessage(`{"A":"x","TAKEN":"y"}`)}}}}
	got := launch.FlavorFolderOverrides(p, d, doc, func(n string) bool { return n == "TAKEN" })
	want := []launch.FlavorOverride{
		{Flavor: "solo", Variable: "A", File: file, Linked: true, Sole: true},
		{Flavor: "two", Variable: "A", File: file, Linked: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("overrides = %+v, want %+v", got, want)
	}
}
