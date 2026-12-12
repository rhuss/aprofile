package cli

import (
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
	"github.com/rhuss/aprofile/internal/wrapper"
)

// Feature 007 T020: --yolo and --no-yolo on add and edit, and the fit issue of a
// stored yolo the harness cannot take.

func TestProfileYoloFlags(t *testing.T) {
	flavorSetup(t)
	before := wrapperBytes(t, "claude-work")
	out := mustCLI(t, "edit", "claude/work", "--yolo")
	if !strings.Contains(out, "(run: aprofile sync)") {
		t.Errorf("edit --yolo output = %q", out)
	}
	if !loadProfile(t, "claude", "work").Yolo {
		t.Error("edit --yolo did not set yolo")
	}
	if wrapperBytes(t, "claude-work") != before {
		t.Error("edit --yolo must not write the wrapper")
	}
	mustCLI(t, "edit", "claude/work", "--no-yolo")
	if loadProfile(t, "claude", "work").Yolo {
		t.Error("edit --no-yolo did not clear yolo")
	}
	mustCLI(t, "add", "codex/sandbox", "--yolo")
	if !loadProfile(t, "codex", "sandbox").Yolo {
		t.Error("add --yolo did not set yolo")
	}
	for _, args := range [][]string{
		{"edit", "claude/work", "--yolo", "--no-yolo"},
		{"add", "claude/both", "--auth-kind", "oauth-login", "--yolo", "--no-yolo"},
	} {
		if out, err := runCLI(t, args...); err == nil {
			t.Errorf("%v: --yolo with --no-yolo must be refused:\n%s", args, out)
		}
	}
	// A harness without a yolo option refuses --yolo; --no-yolo clears a stored one.
	out, err := runCLI(t, "edit", "opencode/main", "--yolo")
	if err == nil || !strings.Contains(out+err.Error(), "harness opencode has no yolo option; --yolo is not supported for it") {
		t.Errorf("edit opencode --yolo: %v\n%s", err, out)
	}
	if out, err := runCLI(t, "add", "opencode/y", "--yolo"); err == nil {
		t.Errorf("add opencode --yolo must be refused:\n%s", out)
	}
	handEdit(t, "opencode", "main", "", "yolo: true\n")
	mustCLI(t, "edit", "opencode/main", "--no-yolo")
	if loadProfile(t, "opencode", "main").Yolo {
		t.Error("edit --no-yolo must clear a stored yolo on a harness without yolo")
	}
}

// FlavorIssues reports a profile yolo stored on a harness without yolo; the fix
// clears it.
func TestYoloFitIssue(t *testing.T) {
	set, _ := harness.LoadBuiltins()
	oc, _ := set.Get("opencode")
	p := &profile.Profile{Harness: "opencode", Name: "main", Yolo: true}
	var found bool
	for _, fi := range wrapper.FlavorIssues(p, oc) {
		if fi.Field == "yolo" {
			found = true
			if fi.Fix != "aprofile edit opencode/main --no-yolo" || fi.Fatal {
				t.Errorf("yolo issue = %+v", fi)
			}
		}
	}
	if !found {
		t.Error("no yolo issue for a stored yolo on opencode")
	}
	// A flavor's stored yolo (on or explicitly off) on such a harness: the fix
	// unsets it, which flavor edit --unset yolo always allows.
	off := false
	fp := &profile.Profile{Harness: "opencode", Name: "main", Flavors: []profile.Flavor{
		{Name: "y", Yolo: &off, Env: []profile.ExtraEnvVar{{Name: "FOO", Value: "1"}}},
	}}
	found = false
	for _, fi := range wrapper.FlavorIssues(fp, oc) {
		if fi.Field == "flavor:y:yolo" {
			found = true
			if fi.Fix != "aprofile flavor edit opencode/main y --unset yolo" || !strings.Contains(fi.Message, "flavor y: yolo is ignored: ") {
				t.Errorf("flavor yolo issue = %+v", fi)
			}
		}
	}
	if !found {
		t.Error("no issue for a flavor's stored yolo on opencode")
	}
}

// Feature 007 T027: edit --env and --env-literal refuse a name a flavor sets, since
// the flavor's variable would be refused as taken from then on (FR-003).
func TestEditEnvRefusesFlavorName(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--env-literal", "MAX_THINKING_TOKENS=1")
	for _, flag := range []string{"--env", "--env-literal"} {
		out, err := runCLI(t, "edit", "claude/work", flag, "MAX_THINKING_TOKENS=2")
		if err == nil || !strings.Contains(out+err.Error(), "variable MAX_THINKING_TOKENS is set by flavor deep; remove it there first") {
			t.Errorf("edit %s: %v\n%s", flag, err, out)
		}
	}
	for _, e := range loadProfile(t, "claude", "work").ExtraEnv {
		if e.Name == "MAX_THINKING_TOKENS" {
			t.Error("the refused variable was stored")
		}
	}
	// Other names still work.
	mustCLI(t, "edit", "claude/work", "--env", "OTHER=1")
}

// Checkpoint 2 review: yolo is never a folder launch setting, so a share level
// change of a profile whose only launch setting is yolo prints no launch lines of
// its own (FR-024). Spec 005's neutralizing entries can still produce a launch
// line for any login profile, so the plan must match that of the same profile
// without yolo.
func TestShareChangeIgnoresYolo(t *testing.T) {
	testutil.HermeticHome(t)
	t.Setenv("PATH", "/usr/bin:/bin")
	mustCLI(t, "add", "claude/solo", "--auth-kind", "oauth-login", "--share", "content", "--yolo")
	mustCLI(t, "add", "claude/plain", "--auth-kind", "oauth-login", "--share", "content")
	mustCLI(t, "sync")
	for _, level := range []string{"all", "none"} {
		plan := func(name string) string {
			out, err := runCLI(t, "edit", "claude/"+name, "--share", level, "--dry-run")
			if err != nil {
				t.Fatalf("edit claude/%s --share %s --dry-run: %v\n%s", name, level, err, out)
			}
			return strings.ReplaceAll(out, "claude/"+name, "claude/<p>")
		}
		if yolo, plain := plan("solo"), plan("plain"); yolo != plain {
			t.Errorf("share %s: yolo changed the plan:\nwith yolo:\n%s\nwithout:\n%s", level, yolo, plain)
		}
	}
}
