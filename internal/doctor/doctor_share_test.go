package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/secret"
	syncpkg "github.com/rhuss/aprofile/internal/sync"
	"github.com/rhuss/aprofile/internal/testutil"
)

func findingWith(findings []Finding, substr string) *Finding {
	for i := range findings {
		if strings.Contains(findings[i].Message, substr) {
			return &findings[i]
		}
	}
	return nil
}

func prepared(t *testing.T, paths *config.Paths, set *harness.Set, store *profile.Store, h, n string, share profile.Share, sets ...string) string {
	t.Helper()
	p := &profile.Profile{Harness: h, Name: n, Share: share, AuthKind: map[string]string{"claude": "oauth-login", "opencode": "login"}[h], HookSets: sets}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	def, _ := set.Get(h)
	dir := paths.ProfileConfigDir(h, n)
	if _, err := layer.PrepareConfigDir(def, p, dir, false); err != nil {
		t.Fatal(err)
	}
	return dir
}

// T051/FR-020/FR-001a: each new check with its severity; the exit status counts
// only problems.
func TestDoctorShareChecks(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	testutil.SeedDefaults(t, h, "opencode")
	paths, _ := config.ResolvePaths()
	harnessesD := paths.HarnessesDir()
	// A user override with the deprecated alias and a catch-all.
	testutil.WriteFile(t, filepath.Join(harnessesD, "claude.yaml"),
		"name: claude\nclassification:\n  - { entry: \"RTK.md\", layer: shared }\n")
	testutil.WriteFile(t, filepath.Join(harnessesD, "toy.yaml"),
		"name: toy\nbinary: toy\nwrapper_prefix: toy\nconfig_env: { TOY_HOME: \".\" }\nclassification:\n  - { entry: \"*\", layer: content }\n")
	// A hook set whose script does not exist, used by a profile, plus a missing set.
	testutil.WriteFile(t, filepath.Join(paths.HooksDir(), "jira.yaml"),
		"name: jira\nbodies:\n  claude:\n    Stop: [{matcher: x, hooks: [{type: command, command: /nonexistent/jira.sh}]}]\n")
	set, _ := harness.Load(harnessesD)
	store := profile.NewStore(paths)

	work := prepared(t, paths, set, store, "claude", "work", profile.ShareContent)
	_ = prepared(t, paths, set, store, "claude", "ci", profile.ShareNone, "jira", "gone")
	_ = prepared(t, paths, set, store, "opencode", "oc", profile.ShareNone)
	// A hand-edited all profile that still names a hook set.
	_ = prepared(t, paths, set, store, "claude", "same", profile.ShareAll, "jira")

	// A linked content entry replaced by a real file (atomic rewrite by a harness).
	claudeMD := filepath.Join(work, "CLAUDE.md")
	_ = os.Remove(claudeMD)
	testutil.WriteFile(t, claudeMD, "real")
	// The content profile's settings differ from the default setup.
	testutil.WriteFile(t, filepath.Join(work, "settings.json"), `{"own":true}`)

	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		substr, severity, fix string
	}{
		{"stopped sharing CLAUDE.md", SeverityProblem, "sync --relink"},
		{`hook set "gone" is referenced but missing`, SeverityProblem, ""},
		{"/nonexistent/jira.sh", SeverityProblem, ""},
		{"deprecated layer shared", SeverityProblem, ""},
		{"every unknown entry is linked", SeverityProblem, ""},
		{"settings differ from the default setup", SeverityInfo, "settings pull"},
		{"~/.agents/skills", SeverityInfo, ""},
		{"not borrowed by any profile", SeverityInfo, "harness classify"},
		{"hook sets jira are attached but ignored", SeverityInfo, "--share content"},
	}
	for _, c := range cases {
		f := findingWith(findings, c.substr)
		if f == nil {
			t.Errorf("missing finding %q in:\n%s", c.substr, dump(findings))
			continue
		}
		if f.Severity != c.severity {
			t.Errorf("%q: severity %q, want %q", c.substr, f.Severity, c.severity)
		}
		if c.fix != "" && !strings.Contains(f.Fix, c.fix) {
			t.Errorf("%q: fix %q should mention %q", c.substr, f.Fix, c.fix)
		}
	}
	// The unborrowed info is reported once per harness, not per profile.
	n := 0
	for _, f := range findings {
		if strings.Contains(f.Message, "not borrowed by any profile") && strings.HasPrefix(f.Message, "claude") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("unborrowed default entries reported %d times for claude, want once", n)
	}
	if !HasProblems(findings) {
		t.Error("problems were found")
	}
	if HasProblems([]Finding{{Message: "x", Severity: SeverityInfo}}) {
		t.Error("information alone is not a problem")
	}
}

// Spec 005 FR-005, FR-006: an interactive-login Claude profile at share level all
// gets an information finding that auth clearing is wrapper-only, with a fix naming
// the wrapper and the share level change; an api-key profile at all does not.
func TestDoctorAuthClearingAtShareAll(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	paths, _ := config.ResolvePaths()
	set, _ := harness.Load(paths.HarnessesDir())
	store := profile.NewStore(paths)
	_ = prepared(t, paths, set, store, "claude", "private", profile.ShareAll)

	keyRef, err := secret.ParseReference("file:/keys/k")
	if err != nil {
		t.Fatal(err)
	}
	keyed := &profile.Profile{Harness: "claude", Name: "keyed", Share: profile.ShareAll, AuthKind: "api-key",
		AuthRefs: map[string]secret.Reference{"ANTHROPIC_API_KEY": keyRef}}
	if err := store.Save(keyed); err != nil {
		t.Fatal(err)
	}
	def, _ := set.Get("claude")
	if _, err := layer.PrepareConfigDir(def, keyed, paths.ProfileConfigDir("claude", "keyed"), false); err != nil {
		t.Fatal(err)
	}

	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	var got []Finding
	for _, f := range findings {
		if strings.Contains(f.Message, "auth-clearing") {
			got = append(got, f)
		}
	}
	if len(got) != 1 {
		t.Fatalf("auth-clearing findings = %+v, want one for claude/private", got)
	}
	f := got[0]
	if f.Profile != "claude/private" || f.Severity != SeverityInfo {
		t.Errorf("finding = %+v, want an info finding for claude/private", f)
	}
	if f.Message != "auth-clearing is wrapper-only: share level all: settings.json is linked" {
		t.Errorf("message = %q", f.Message)
	}
	wantFix := "start the profile through its wrapper " + def.WrapperName("private") +
		", or give it its own settings: aprofile edit claude/private --share content"
	if f.Fix != wantFix {
		t.Errorf("fix = %q, want %q", f.Fix, wantFix)
	}
}

// Spec 010 FR-003, FR-005: a leaking link above settings, hooks and a private entry
// is one problem; the entries below it, the recorded hooks and the placed launch
// entries included, are not reported. A rule nested below an intended link is left
// alone.
func TestDoctorLinkedParent(t *testing.T) {
	h := testutil.HermeticHome(t)
	paths, _ := config.ResolvePaths()
	testutil.WriteFile(t, filepath.Join(paths.HarnessesDir(), "nest.yaml"), `name: nest
binary: sh
wrapper_prefix: nest
config_env: { NEST_HOME: "." }
default_config_location: "~/.nest"
model_var: NEST_MODEL
default_auth_kind: login
auth_kinds: [{ name: login, vars: {} }]
auth_clears: [NEST_SWITCH]
folder_launch: { env: "conf/settings.json#env" }
classification:
  - { entry: "conf/settings.json", layer: settings }
  - { entry: "conf/auth.json", layer: credentials }
  - { entry: "conf/notes.md", layer: content }
  - { entry: "skills/", layer: content }
  - { entry: "skills/own.json", layer: owned }
  - { entry: "skills/nested.md", layer: content }
hooks: { location: "conf/hooks.json#hooks", form: event-groups }
`)
	testutil.WriteFile(t, filepath.Join(paths.HooksDir(), "base.yaml"),
		"name: base\nbodies:\n  nest:\n    Stop: [{ matcher: m, hooks: [{ type: command, command: base-hook }] }]\n")
	target := filepath.Join(h.Root, ".nest", "conf")
	testutil.WriteFile(t, filepath.Join(target, "settings.json"), `{"env":{"NEST_MODEL":"theirs"}}`)
	testutil.WriteFile(t, filepath.Join(target, "notes.md"), "notes")
	testutil.WriteFile(t, filepath.Join(h.Root, ".nest", "skills", "nested.md"), "nested")
	if err := os.Symlink("nested.md", filepath.Join(h.Root, ".nest", "skills", "own.json")); err != nil {
		t.Fatal(err)
	}
	set, _ := harness.Load(paths.HarnessesDir())
	store := profile.NewStore(paths)
	p := &profile.Profile{Harness: "nest", Name: "work", Share: profile.ShareContent, AuthKind: "login", Model: "m", HookSets: []string{"base"}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	if _, err := syncpkg.Run(paths, set, store, nil, syncpkg.Options{}); err != nil {
		t.Fatal(err)
	}
	problems := func() []string {
		t.Helper()
		findings, err := Run(paths, set, store)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, f := range findings {
			if f.Profile == "nest/work" && f.Severity == SeverityProblem {
				out = append(out, f.Message+" | "+f.Fix)
			}
		}
		return out
	}
	if got := problems(); len(got) != 0 {
		t.Fatalf("a healthy profile, with a rule nested below an intended link: %v", got)
	}
	link := filepath.Join(paths.ProfileConfigDir("nest", "work"), "conf")
	if err := os.RemoveAll(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := syncpkg.Run(paths, set, store, nil, syncpkg.Options{}); err != nil {
		t.Fatal(err)
	}
	want := `directory "conf" is a symlink -> ` + target + ` (everything below it leaks across profiles) | run: aprofile sync --fix-links`
	if got := problems(); len(got) != 1 || got[0] != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	if f := findingWith(findings, "wrapper-only"); f != nil {
		t.Errorf("a launch setting below the link is reported: %+v", f)
	}
	if _, err := syncpkg.Run(paths, set, store, nil, syncpkg.Options{FixLinks: true}); err != nil {
		t.Fatal(err)
	}
	if got := problems(); len(got) != 0 {
		t.Errorf("after the repair: %v", got)
	}
}
