package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
)

// Feature 007 T028: show reports yolo and flavors.

func showLine(out, prefix string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), prefix) {
			return strings.TrimSpace(l)
		}
	}
	return ""
}

func TestShowYoloAndFlavors(t *testing.T) {
	flavorSetup(t)
	out := mustCLI(t, "show", "claude/work")
	if l := showLine(out, "yolo:"); !strings.HasSuffix(l, "off (the wrapper adds no bypass option; the harness's own settings may still skip prompts)") {
		t.Errorf("yolo-off line = %q:\n%s", l, out)
	}
	if strings.Contains(out, "flavors (") {
		t.Errorf("a profile without flavors prints no flavors block:\n%s", out)
	}

	mustCLI(t, "edit", "claude/work", "--yolo")
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high")
	mustCLI(t, "flavor", "add", "claude/work", "yo", "--yolo", "--env-literal", "A=1")
	mustCLI(t, "sync")
	out = mustCLI(t, "show", "claude/work")
	if l := showLine(out, "yolo:"); !strings.HasSuffix(l, "on (wrapper-only: claude skips every permission prompt)") {
		t.Errorf("yolo-on line = %q:\n%s", l, out)
	}
	for _, want := range []string{
		"wrapper-only: yolo (applied as a launch option)",
		"folder:         not self-contained",
		"  flavors (apply only through the wrapper, chosen with APROFILE_FLAVOR):\n    deep: model opus, effort high\n    yo: yolo on, env A\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}

	js := mustCLI(t, "show", "claude/work", "--json")
	var sj struct {
		Yolo    bool `json:"yolo"`
		Flavors []struct {
			Name string `json:"name"`
			Yolo *bool  `json:"yolo"`
		} `json:"flavors"`
		FlavorNotes []string `json:"flavor_notes"`
	}
	if err := json.Unmarshal([]byte(js), &sj); err != nil {
		t.Fatal(err)
	}
	if !sj.Yolo || len(sj.Flavors) != 2 || sj.Flavors[0].Name != "deep" || sj.Flavors[0].Yolo != nil || sj.Flavors[1].Yolo == nil || sj.FlavorNotes == nil {
		t.Errorf("show --json = %+v\n%s", sj, js)
	}
}

// The yolo line is left out for a harness without a yolo option unless a stored
// yolo exists, which the fit issue then reports.
func TestShowYoloWithoutOption(t *testing.T) {
	flavorSetup(t)
	out := mustCLI(t, "show", "opencode/main")
	if l := showLine(out, "yolo:"); l != "" {
		t.Errorf("opencode prints a yolo line: %q", l)
	}
	handEdit(t, "opencode", "main", "", "yolo: true\n")
	out = mustCLI(t, "show", "opencode/main")
	if l := showLine(out, "yolo:"); !strings.Contains(l, "ignored") || !strings.Contains(l, "aprofile edit opencode/main --no-yolo") {
		t.Errorf("stored yolo on opencode: %q\n%s", l, out)
	}
}

// Flavors never change the folder verdict; a flavor issue never annotates the
// profile's own model line; a flavor variable the folder's settings file also sets
// is reported as information.
func TestShowFlavorVerdictAndNotes(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "add", "claude/cc", "--auth-kind", "oauth-login", "--model", "sonnet", "--share", "content")
	mustCLI(t, "sync")
	if out := mustCLI(t, "show", "claude/cc"); !strings.Contains(out, "folder:         self-contained\n") {
		t.Fatalf("before flavors:\n%s", out)
	}
	mustCLI(t, "flavor", "add", "claude/cc", "deep", "--model", "opus", "--env-literal", "MAX_THINKING_TOKENS=1")
	mustCLI(t, "sync")
	out := mustCLI(t, "show", "claude/cc")
	if !strings.Contains(out, "folder:         self-contained\n") {
		t.Errorf("flavors changed the verdict:\n%s", out)
	}

	// A hand-edited effort the harness does not accept.
	// (the store writes list items with yaml.v3's four-space indent)
	handEdit(t, "claude", "cc", "      model: opus\n", "      model: opus\n      effort: turbo\n")
	out = mustCLI(t, "show", "claude/cc")
	if l := showLine(out, "model:"); l != "model:          sonnet" {
		t.Errorf("model line carries a flavor issue: %q", l)
	}
	js := mustCLI(t, "show", "claude/cc", "--json")
	if !strings.Contains(js, `flavor deep: effort \"turbo\" is ignored`) {
		t.Errorf("show --json problems lack the flavor issue:\n%s", js)
	}

	// The folder's settings.json env block also sets the flavor's variable.
	paths, _ := config.ResolvePaths()
	settings := filepath.Join(paths.ProfileConfigDir("claude", "cc"), "settings.json")
	data, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	env, _ := doc["env"].(map[string]any)
	if env == nil {
		env = map[string]any{}
	}
	env["MAX_THINKING_TOKENS"] = "9"
	doc["env"] = env
	data, _ = json.Marshal(doc)
	if err := os.WriteFile(settings, data, 0o644); err != nil {
		t.Fatal(err)
	}
	note := "flavor deep: settings.json also sets MAX_THINKING_TOKENS, whose value wins over the flavor's"
	if out := mustCLI(t, "show", "claude/cc"); !strings.Contains(out, "note: "+note) {
		t.Errorf("show lacks the note:\n%s", out)
	}
	if js := mustCLI(t, "show", "claude/cc", "--json"); !strings.Contains(js, `"flavor_notes": [`) || !strings.Contains(js, note) {
		t.Errorf("show --json lacks flavor_notes:\n%s", js)
	}
}

// Review R-12 (FR-014): a stored flavor setting the harness does not take is named
// by sync as a note with its fix and by show under its flavor, and the wrapper
// leaves it out. When it is the flavor's only setting, the fix removes the flavor.
func TestFlavorFitIssueSyncAndShow(t *testing.T) {
	flavorSetup(t)
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high", "--env-literal", "A=1")
	mustCLI(t, "flavor", "add", "claude/work", "solo", "--effort", "low")
	// (the store writes list items with yaml.v3's four-space indent)
	handEdit(t, "claude", "work", "      effort: high\n", "      effort: turbo\n")
	handEdit(t, "claude", "work", "      effort: low\n", "      effort: fast\n")
	accepted := "harness claude accepts only low, medium, high, xhigh, max (effort_values)"
	deepIssue := `effort "turbo" is ignored: ` + accepted + "; fix: aprofile flavor edit claude/work deep --unset effort"
	soloIssue := `effort "fast" is ignored: ` + accepted + "; fix: aprofile flavor remove claude/work solo"

	out := mustCLI(t, "sync")
	for _, want := range []string{
		"aprofile: note: profile claude/work: flavor deep: " + deepIssue + "\n",
		"aprofile: note: profile claude/work: flavor solo: " + soloIssue + "\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("sync lacks the note %q:\n%s", want, out)
		}
	}
	if w := wrapperBytes(t, "claude-work"); strings.Contains(w, "turbo") || strings.Contains(w, "fast") || !strings.Contains(w, "'--model' 'opus'") {
		t.Errorf("the wrapper must keep the flavor's model and leave the ignored efforts out:\n%s", w)
	}
	show := mustCLI(t, "show", "claude/work")
	want := "    deep: model opus, effort turbo, env A\n      " + deepIssue + "\n    solo: effort fast\n      " + soloIssue + "\n"
	if !strings.Contains(show, want) {
		t.Errorf("show lacks the flavor issue lines %q:\n%s", want, show)
	}
}
