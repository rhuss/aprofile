package doctor

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
)

// A history group member reaches the group store through a link. Claude Code asks
// before each auto-memory write that goes through that link unless its settings
// carry an allow rule for the store path; the definition declares that rule
// (history_link_permissions) and doctor reports, as information, a member whose
// settings lack it.

const missingRuleMarker = "has no rule for it"

// historyPermissionSetup creates claude/lab (home group) and claude/solo (no group),
// both at share level all: projects/ and settings.json link to the default setup.
// It returns the default setup's settings.json path.
func historyPermissionSetup(t *testing.T) (*config.Paths, *harness.Set, *profile.Store, string) {
	t.Helper()
	h := testutil.HermeticHome(t)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	set, _ := harness.LoadBuiltins()
	store := profile.NewStore(paths)
	testutil.SeedDefaults(t, h, "claude")
	home := filepath.Join(h.Root, ".claude")
	settings := filepath.Join(home, "settings.json")
	testutil.WriteFile(t, settings, `{}`)

	for _, p := range []*profile.Profile{
		{Harness: "claude", Name: "lab", Share: profile.ShareAll, HistoryGroup: "home"},
		{Harness: "claude", Name: "solo", Share: profile.ShareAll},
	} {
		if err := store.Save(p); err != nil {
			t.Fatal(err)
		}
		dir := paths.ProfileConfigDir(p.Harness, p.Name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(home, "projects"), filepath.Join(dir, "projects")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(settings, filepath.Join(dir, "settings.json")); err != nil {
			t.Fatal(err)
		}
	}
	return paths, set, store, settings
}

func missingRuleFindings(t *testing.T, paths *config.Paths, set *harness.Set, store *profile.Store) map[string]Finding {
	t.Helper()
	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Finding{}
	for _, f := range findings {
		if strings.Contains(f.Message, missingRuleMarker) {
			out[f.Profile] = f
		}
	}
	return out
}

func TestDoctorReportsMissingHistoryPermissionRule(t *testing.T) {
	paths, set, store, _ := historyPermissionSetup(t)
	got := missingRuleFindings(t, paths, set, store)

	f, ok := got["claude/lab"]
	if !ok {
		t.Fatal("a home group member without the allow rule must be reported")
	}
	if f.Severity != SeverityInfo {
		t.Errorf("severity = %q, want %q (the profile works; Claude Code only asks)", f.Severity, SeverityInfo)
	}
	if want := `"Edit(~/.claude/projects/*/memory/**)"`; !strings.Contains(f.Fix, want) {
		t.Errorf("fix %q does not name the rule %s", f.Fix, want)
	}
	if _, ok := got["claude/solo"]; ok {
		t.Error("a profile in no history group must not be reported")
	}
}

func TestDoctorAcceptsHistoryPermissionRule(t *testing.T) {
	for name, rule := range map[string]func(root string) string{
		"home form": func(string) string { return "Edit(~/.claude/projects/*/memory/**)" },
		"absolute form": func(root string) string {
			return "Edit(/" + filepath.Join(root, ".claude", "projects") + "/*/memory/**)"
		},
	} {
		t.Run(name, func(t *testing.T) {
			paths, set, store, settings := historyPermissionSetup(t)
			root := filepath.Dir(filepath.Dir(settings))
			testutil.WriteFile(t, settings, `{"permissions":{"allow":["Skill",`+strconv.Quote(rule(root))+`]}}`)
			if f, ok := missingRuleFindings(t, paths, set, store)["claude/lab"]; ok {
				t.Errorf("rule present, but reported: %s", f.Message)
			}
		})
	}
}
