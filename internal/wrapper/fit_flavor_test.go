package wrapper_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/secret"
	"github.com/rhuss/aprofile/internal/wrapper"
)

// Feature 007 T013: flavor settings the harness definition does not accept are fit
// issues: never fatal, keyed flavor:<name>:<setting>, with a fix; the renderer
// leaves such a setting out.

func issueFor(issues []wrapper.FitIssue, field string) *wrapper.FitIssue {
	for i := range issues {
		if issues[i].Field == field {
			return &issues[i]
		}
	}
	return nil
}

func TestFlavorIssues(t *testing.T) {
	claude := builtinDef(t, "claude")
	opencode := builtinDef(t, "opencode")
	cases := []struct {
		name    string
		p       *profile.Profile
		def     string
		field   string
		message []string
		fix     string
	}{
		{"model on a harness without flavor_model_arg",
			&profile.Profile{Harness: "opencode", Name: "main", Flavors: []profile.Flavor{{Name: "deep", Model: "m"}}},
			"opencode", "flavor:deep:model", []string{`flavor deep: model "m" is ignored: `, "flavor_model_arg"},
			"aprofile flavor remove opencode/main deep"},
		{"effort on a harness without effort_arg",
			&profile.Profile{Harness: "opencode", Name: "main", Flavors: []profile.Flavor{{Name: "deep", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "FOO", Value: "1"}}}}},
			"opencode", "flavor:deep:effort", []string{`flavor deep: effort "high" is ignored: `, "effort_arg"},
			"aprofile flavor edit opencode/main deep --unset effort"},
		{"effort not listed",
			claudeWork(profile.Flavor{Name: "deep", Model: "opus", Effort: "turbo"}),
			"claude", "flavor:deep:effort", []string{`flavor deep: effort "turbo" is ignored: `, "low, medium, high, xhigh, max"},
			"aprofile flavor edit claude/work deep --unset effort"},
		{"managed variable",
			claudeWork(profile.Flavor{Name: "deep", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "ANTHROPIC_MODEL", Value: "x"}}}),
			"claude", "flavor:deep:env:ANTHROPIC_MODEL", []string{"flavor deep: variable ANTHROPIC_MODEL is ignored: ", "model variable"},
			"aprofile flavor edit claude/work deep --unset-env ANTHROPIC_MODEL"},
		{"managed variable is the only setting",
			claudeWork(profile.Flavor{Name: "deep", Env: []profile.ExtraEnvVar{{Name: "HERDR_AGENT", Value: "x"}}}),
			"claude", "flavor:deep:env:HERDR_AGENT", []string{"flavor deep: variable HERDR_AGENT is ignored: "},
			"aprofile flavor remove claude/work deep"},
		{"the profile's own variable",
			&profile.Profile{Harness: "claude", Name: "work", ExtraEnv: []profile.ExtraEnvVar{{Name: "TEAM", Value: "a"}},
				Flavors: []profile.Flavor{{Name: "deep", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "TEAM", Value: "b"}}}}},
			"claude", "flavor:deep:env:TEAM", []string{"flavor deep: variable TEAM is ignored: ", "the profile"},
			"aprofile flavor edit claude/work deep --unset-env TEAM"},
		// Checkpoint 1 review: names the nested-start cleanup protects would leak an
		// outer flavor's value into a nested start (SC-006), and a key's source would
		// let a flavor switch the key.
		{"PATH",
			claudeWork(profile.Flavor{Name: "deep", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "PATH", Value: "/x"}}}),
			"claude", "flavor:deep:env:PATH", []string{"flavor deep: variable PATH is ignored: ", "nested"},
			"aprofile flavor edit claude/work deep --unset-env PATH"},
		{"HOME",
			claudeWork(profile.Flavor{Name: "deep", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "HOME", Value: "/x"}}}),
			"claude", "flavor:deep:env:HOME", []string{"flavor deep: variable HOME is ignored: "},
			"aprofile flavor edit claude/work deep --unset-env HOME"},
		{"the source of the profile's key",
			&profile.Profile{Harness: "claude", Name: "work", AuthKind: "api-key",
				AuthRefs: map[string]secret.Reference{"ANTHROPIC_API_KEY": mustRef(t, "env:WORK_KEY")},
				Flavors:  []profile.Flavor{{Name: "deep", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "WORK_KEY", Value: "x"}}}}},
			"claude", "flavor:deep:env:WORK_KEY", []string{"flavor deep: variable WORK_KEY is ignored: ", "key"},
			"aprofile flavor edit claude/work deep --unset-env WORK_KEY"},
		// Checkpoint 2 review: the wrapper's own temporaries (yolo, capture) would be
		// overwritten or unset, and the cleanup never clears them in a nested start.
		{"a wrapper temporary",
			claudeWork(profile.Flavor{Name: "deep", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "_aprofile_yolo", Value: "1"}}}),
			"claude", "flavor:deep:env:_aprofile_yolo", []string{"flavor deep: variable _aprofile_yolo is ignored: ", "_aprofile_"},
			"aprofile flavor edit claude/work deep --unset-env _aprofile_yolo"},
		{"an APROFILE_ name",
			claudeWork(profile.Flavor{Name: "deep", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "APROFILE_MINE", Value: "x"}}}),
			"claude", "flavor:deep:env:APROFILE_MINE", []string{"flavor deep: variable APROFILE_MINE is ignored: ", "APROFILE_"},
			"aprofile flavor edit claude/work deep --unset-env APROFILE_MINE"},
	}
	for _, c := range cases {
		def := claude
		if c.def == "opencode" {
			def = opencode
		}
		issues := wrapper.FlavorIssues(c.p, def)
		fi := issueFor(issues, c.field)
		if fi == nil {
			t.Errorf("%s: no issue %s in %+v", c.name, c.field, issues)
			continue
		}
		if fi.Fatal {
			t.Errorf("%s: a flavor issue is never fatal", c.name)
		}
		for _, m := range c.message {
			if !strings.Contains(fi.Message, m) {
				t.Errorf("%s: message %q lacks %q", c.name, fi.Message, m)
			}
		}
		if fi.Fix != c.fix {
			t.Errorf("%s: fix = %q, want %q", c.name, fi.Fix, c.fix)
		}
		if fi.Detail == "" {
			t.Errorf("%s: Detail is empty", c.name)
		}
		// FitIssues includes the flavor issues, never under the profile's own fields.
		all := wrapper.FitIssues(c.p, def)
		if issueFor(all, c.field) == nil {
			t.Errorf("%s: FitIssues lacks %s", c.name, c.field)
		}
		if issueFor(all, "model") != nil {
			t.Errorf("%s: a flavor issue must not annotate the profile's model line", c.name)
		}
	}

	// Two bad settings and nothing else: both point to flavor remove.
	p := &profile.Profile{Harness: "opencode", Name: "main", Flavors: []profile.Flavor{{Name: "deep", Model: "m", Effort: "high"}}}
	for _, fi := range wrapper.FlavorIssues(p, opencode) {
		if fi.Fix != "aprofile flavor remove opencode/main deep" {
			t.Errorf("%s: fix = %q, want flavor remove", fi.Field, fi.Fix)
		}
	}

	// A flavor that fits has no issue.
	good := claudeWork(profile.Flavor{Name: "deep", Model: "opus", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "MAX_THINKING_TOKENS", Value: "1"}}})
	if issues := wrapper.FlavorIssues(good, claude); len(issues) != 0 {
		t.Errorf("fitting flavor reported: %+v", issues)
	}
}

// The renderer leaves a setting with a fit issue out and keeps the rest of the flavor.
func TestFlavorIssuesLeftOut(t *testing.T) {
	def := builtinDef(t, "claude")
	p := claudeWork(profile.Flavor{Name: "deep", Model: "opus", Effort: "turbo", Env: []profile.ExtraEnvVar{
		{Name: "ANTHROPIC_MODEL", Value: "x"}, {Name: "OK", Value: "1"},
	}})
	l := mustLaunch(t, p, def, t.TempDir(), wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep"}, "x")
	if want := []string{"--model", "opus", "x"}; !reflect.DeepEqual(l.args, want) {
		t.Errorf("args = %q, want %q (unaccepted effort left out)", l.args, want)
	}
	if l.env["ANTHROPIC_MODEL"] != "sonnet" || l.env["OK"] != "1" || l.env["APROFILE_FLAVOR_VARS"] != "OK" {
		t.Errorf("ANTHROPIC_MODEL=%q OK=%q APROFILE_FLAVOR_VARS=%q", l.env["ANTHROPIC_MODEL"], l.env["OK"], l.env["APROFILE_FLAVOR_VARS"])
	}

	// On a harness without the options, the flavor still selects (and applies the rest).
	oc := builtinDef(t, "opencode")
	op := &profile.Profile{Harness: "opencode", Name: "main", Flavors: []profile.Flavor{{Name: "deep", Model: "m", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "FOO", Value: "1"}}}}}
	l = mustLaunch(t, op, oc, t.TempDir(), wrapper.RenderOptions{}, []string{"APROFILE_FLAVOR=deep"}, "x")
	if !reflect.DeepEqual(l.args, []string{"x"}) || l.env["FOO"] != "1" || l.env["APROFILE_ACTIVE_FLAVOR"] != "deep" {
		t.Errorf("opencode: args=%q FOO=%q active=%q", l.args, l.env["FOO"], l.env["APROFILE_ACTIVE_FLAVOR"])
	}
}
