package integration

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 010 US1: no aprofile command writes below a linked parent, a link between a
// profile's config dir and an entry below it.

// treeState describes every entry under root without following links: its type and
// mode, and a link's target or a file's content hash. Two equal states mean that
// nothing was created, changed or removed (SC-001).
func treeState(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		state := fi.Mode().String()
		switch {
		case fi.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			state += " -> " + target
		case fi.Mode().IsRegular():
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			state += fmt.Sprintf(" %x", sha256.Sum256(data))
		}
		out[filepath.ToSlash(rel)] = state
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return out
}

// TestTreeStateSeesEveryChange checks the helper every SC-001 assertion relies on.
func TestTreeStateSeesEveryChange(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "d", "f")
	link := filepath.Join(root, "l")
	testutil.WriteFile(t, file, "one")
	if err := os.Symlink("d", link); err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name   string
		change func()
		undo   func()
	}{
		{"content", func() { must(os.WriteFile(file, []byte("two"), 0o644)) }, func() { must(os.WriteFile(file, []byte("one"), 0o644)) }},
		{"mode", func() { must(os.Chmod(file, 0o600)) }, func() { must(os.Chmod(file, 0o644)) }},
		{"empty dir", func() { must(os.Mkdir(filepath.Join(root, "e"), 0o755)) }, func() { must(os.Remove(filepath.Join(root, "e"))) }},
		{"link target", func() { must(os.Remove(link)); must(os.Symlink("x", link)) }, func() { must(os.Remove(link)); must(os.Symlink("d", link)) }},
	} {
		before := treeState(t, root)
		tc.change()
		if len(diffSnapshots(before, treeState(t, root))) == 0 {
			t.Errorf("%s: change not seen", tc.name)
		}
		tc.undo()
		assertTreeUnchanged(t, tc.name+" undone", before, treeState(t, root))
	}
}

// defaultSetups are the places below $HOME where the built-in harnesses keep their
// default setups.
var defaultSetups = []string{".claude", ".claude.json", ".codex", ".pi", ".config/opencode", ".local/share/opencode", ".local/state/opencode", ".cache/opencode"}

// defaultState is the treeState of every default setup of the environment.
func defaultState(t *testing.T, e *env) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, d := range defaultSetups {
		root := filepath.Join(e.root, filepath.FromSlash(d))
		if _, err := os.Lstat(root); err != nil {
			continue
		}
		for rel, state := range treeState(t, root) {
			out[d+"/"+rel] = state
		}
	}
	return out
}

// linkParent replaces the directory rel of a profile with a link to its place in
// the default setup and returns the link target.
func linkParent(t *testing.T, e *env, harnessName, name, rel string) string {
	t.Helper()
	target := builtin(t, harnessName).DefaultPathUnder(e.root, rel)
	link := filepath.Join(e.configDir(harnessName, name), filepath.FromSlash(rel))
	if err := os.RemoveAll(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return target
}

// linkedCases are the linked parents reproduced in the spec, with one entry below
// each that sync prepares again after the repair.
var linkedCases = []struct{ harness, rel, child string }{
	{"opencode", "config/opencode", "config/opencode/skills"},
	{"opencode", "data/opencode", ""},
	{"pi", "agent", "agent/skills"},
}

type stepsReport struct {
	Changed  bool     `json:"changed"`
	Problems []string `json:"problems"`
	Notes    []string `json:"notes"`
	Profiles []struct {
		Profile   string `json:"profile"`
		Status    string `json:"status"`
		ConfigDir struct {
			Steps []syncLaunchStep `json:"steps"`
		} `json:"config_dir"`
		Hooks []syncLaunchStep `json:"hooks"`
	} `json:"profiles"`
}

func syncStepsReport(t *testing.T, e *env, args ...string) stepsReport {
	t.Helper()
	out, errOut, err := e.tryRunSplit(nil, append([]string{"sync", "--json"}, args...)...)
	if err != nil {
		t.Fatalf("sync --json %v: %v\n%s\n%s", args, err, out, errOut)
	}
	var r stepsReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("sync --json: %v\n%s", err, out)
	}
	return r
}

// Scenarios 1 to 4 and 7: sync leaves the default setup alone, reports the link once
// and repairs it with --fix-links; other profiles are synced as usual.
func TestLinkedParentSync(t *testing.T) {
	for _, tc := range linkedCases {
		t.Run(tc.harness+" "+tc.rel, func(t *testing.T) {
			e := newEnv(t)
			testutil.SeedDefaultsAt(t, e.root, tc.harness)
			e.run(nil, "add", tc.harness+"/work", "--share", "content")
			e.run(nil, "sync")
			target := linkParent(t, e, tc.harness, "work", tc.rel)
			e.run(nil, "add", tc.harness+"/other", "--share", "content")
			before := defaultState(t, e)
			link := filepath.Join(e.configDir(tc.harness, "work"), filepath.FromSlash(tc.rel))
			report := "aprofile: note: config-dir " + tc.harness + "/work: report " + link + " (leaking-link: " + tc.rel + " is a link -> " + target +
				", so everything below it belongs to another place; nothing below it was changed; run: aprofile sync --fix-links)"
			reportedOnce := func(what, out string) {
				t.Helper()
				if n := strings.Count(out, report); n != 1 {
					t.Errorf("%s: want one report, got %d:\n%s", what, n, out)
				}
				if strings.Contains(out, "harness classify") {
					t.Errorf("%s suggests classifying:\n%s", what, out)
				}
				for _, l := range strings.Split(out, "\n") {
					if strings.Contains(l, tc.harness+"/work") && strings.Contains(l, link+string(filepath.Separator)) {
						t.Errorf("%s names an entry below the link: %s", what, l)
					}
				}
			}

			reportedOnce("sync --dry-run", e.run(nil, "sync", "--dry-run"))
			reportedOnce("sync", e.run(nil, "sync"))
			assertTreeUnchanged(t, "sync", before, defaultState(t, e))
			if tc.child != "" {
				if _, err := os.Lstat(filepath.Join(e.configDir(tc.harness, "other"), filepath.FromSlash(tc.child))); err != nil {
					t.Errorf("the other profile is synced as usual: %v", err)
				}
			}
			reportedOnce("sync --relink", e.run(nil, "sync", "--relink", "--yes"))
			assertTreeUnchanged(t, "sync --relink", before, defaultState(t, e))

			// Machine-readable output: one more non-mutating step, status ok.
			r := syncStepsReport(t, e)
			if r.Changed || len(r.Problems) != 0 {
				t.Errorf("a linked parent is a note, not a change or problem: %+v", r)
			}
			for _, p := range r.Profiles {
				if p.Profile != tc.harness+"/work" {
					continue
				}
				if p.Status != "ok" || len(p.ConfigDir.Steps) != 1 || p.ConfigDir.Steps[0].Action != "report" || p.ConfigDir.Steps[0].Path != tc.rel {
					t.Errorf("steps: %+v", p)
				}
			}

			// The repair: the dry run lists the steps of the real run.
			plan := syncStepsReport(t, e, "--fix-links", "--dry-run")
			assertTreeUnchanged(t, "sync --fix-links --dry-run", before, defaultState(t, e))
			if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
				t.Fatalf("the dry run changed the link: %v %v", fi, err)
			}
			done := syncStepsReport(t, e, "--fix-links")
			if !reflect.DeepEqual(plan.Profiles, done.Profiles) {
				t.Errorf("dry run and real run differ:\nplan %+v\ndone %+v", plan.Profiles, done.Profiles)
			}
			assertTreeUnchanged(t, "sync --fix-links", before, defaultState(t, e))
			assertRealEntry(t, link)
			fixed := false
			for _, p := range done.Profiles {
				for _, s := range p.ConfigDir.Steps {
					if s.Action == "fix-link" && s.Path == tc.rel {
						fixed = strings.Contains(s.Note, "logins included") && strings.Contains(s.Note, "the link target is unchanged")
					}
				}
			}
			if !fixed {
				t.Errorf("the repair says that earlier data stays in the link target: %+v", done.Profiles)
			}
			if tc.child != "" {
				child := filepath.Join(e.configDir(tc.harness, "work"), filepath.FromSlash(tc.child))
				assertLinkTo(t, child, builtin(t, tc.harness).DefaultPathUnder(e.root, tc.child))
			}
			if out := e.run(nil, "sync"); !strings.Contains(out, "0 changes") || strings.Contains(out, "leaking-link") {
				t.Errorf("a sync after the repair changes nothing:\n%s", out)
			}
		})
	}
}

// Spec Context: an empty skills/ in the default setup was replaced with a link to
// itself by plain sync.
func TestLinkedParentEmptyDefaultSkills(t *testing.T) {
	e := newEnv(t)
	skills := filepath.Join(e.root, ".config", "opencode", "skills")
	if err := os.MkdirAll(skills, 0o755); err != nil {
		t.Fatal(err)
	}
	e.run(nil, "add", "opencode/work", "--share", "content")
	e.run(nil, "sync")
	linkParent(t, e, "opencode", "work", "config/opencode")
	before := defaultState(t, e)
	for _, share := range []string{"all", "content", "none"} {
		e.run(nil, "edit", "opencode/work", "--share", share)
		e.run(nil, "sync")
		assertTreeUnchanged(t, "sync at "+share, before, defaultState(t, e))
	}
}

// refusal is the error of every command that writes into one profile.
func refusal(id, rel, target, command, fix string) string {
	return "profile " + id + ": " + rel + " is a link -> " + target + ", so " + command + " would write outside the profile; nothing changed; " + fix
}

const fixLinks = "run: aprofile sync --fix-links"

// Scenario 6, FR-006: commands that write into one profile refuse before any write
// and any prompt, also under --dry-run, and name the link and the fix.
func TestLinkedParentCommandsRefuse(t *testing.T) {
	e := newEnv(t)
	for _, h := range []string{"opencode", "pi"} {
		testutil.SeedDefaultsAt(t, e.root, h)
	}
	e.run(nil, "group", "create", "pi/team")
	for _, id := range []string{"opencode/work", "opencode/src", "pi/work", "pi/src"} {
		e.run(nil, "add", id, "--share", "content")
	}
	e.run(nil, "add", "pi/member", "--share", "content", "--group", "team")
	e.run(nil, "sync")
	targets := map[string]string{
		"opencode/work": linkParent(t, e, "opencode", "work", "config/opencode"),
		"pi/work":       linkParent(t, e, "pi", "work", "agent"),
		"pi/member":     linkParent(t, e, "pi", "member", "agent"),
	}
	rels := map[string]string{"opencode/work": "config/opencode", "pi/work": "agent", "pi/member": "agent"}
	before, own := defaultState(t, e), treeState(t, filepath.Join(e.root, ".local", "share", "aprofile"))
	store := treeState(t, filepath.Join(e.root, ".config", "aprofile"))
	for _, tc := range []struct {
		id, command string
		args        []string
	}{
		{"opencode/work", "copy", []string{"copy", "opencode/src", "opencode/work", "--overwrite"}},
		{"opencode/work", "copy", []string{"copy", "pi/src", "opencode/work", "--overwrite", "--yes"}},
		{"opencode/work", "mcp copy", []string{"mcp", "copy", "opencode/src", "opencode/work", "--overwrite"}},
		{"pi/work", "edit --group", []string{"edit", "pi/work", "--group", "team"}},
		{"pi/work", "edit --group", []string{"edit", "pi/work", "--group", "team", "--dry-run"}},
		{"pi/work", "edit --group", []string{"edit", "pi/work", "--group", "team", "--share", "none", "--yes"}},
		{"pi/member", "edit --no-group", []string{"edit", "pi/member", "--no-group"}},
		{"pi/member", "edit --no-group", []string{"edit", "pi/member", "--no-group", "--share", "none", "--yes"}},
		{"pi/work", "hook-sets reapply", []string{"hook-sets", "reapply", "pi/work"}},
		{"pi/work", "hook-sets reapply", []string{"hook-sets", "reapply", "pi/work", "--dry-run"}},
		{"opencode/work", "login", []string{"login", "opencode/work"}},
	} {
		out, err := e.tryRun([]string{"PATH=" + loginPath(t, e, "opencode")}, tc.args...)
		if exitCodeOf(err) != 1 || !strings.Contains(out, refusal(tc.id, rels[tc.id], targets[tc.id], tc.command, fixLinks)) {
			t.Errorf("%v: exit %d\n%s", tc.args, exitCodeOf(err), out)
		}
		what := strings.Join(tc.args, " ")
		assertTreeUnchanged(t, what, before, defaultState(t, e))
		assertTreeUnchanged(t, what, own, treeState(t, filepath.Join(e.root, ".local", "share", "aprofile")))
		assertTreeUnchanged(t, what, store, treeState(t, filepath.Join(e.root, ".config", "aprofile")))
	}
	// Other fields of the profile can still be edited.
	e.run(nil, "edit", "pi/work", "--label", "Work")
}

// A leftover config dir with a linked parent has no profile sync could repair.
func TestLinkedParentAdopt(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "opencode")
	e.run(nil, "add", "opencode/src", "--share", "content")
	e.run(nil, "add", "opencode/left", "--share", "content")
	e.run(nil, "sync")
	e.run(nil, "remove", "opencode/left")
	target := linkParent(t, e, "opencode", "left", "config/opencode")
	link := filepath.Join(e.configDir("opencode", "left"), "config", "opencode")
	before := defaultState(t, e)
	byHand := "remove the link " + link + " by hand (its target is not touched)"
	for _, tc := range []struct {
		command string
		args    []string
	}{
		{"add", []string{"add", "opencode/left", "--adopt", "--share", "content"}},
		{"copy", []string{"copy", "opencode/src", "opencode/left", "--adopt"}},
	} {
		out, err := e.tryRun(nil, tc.args...)
		if exitCodeOf(err) != 1 || !strings.Contains(out, refusal("opencode/left", "config/opencode", target, tc.command, byHand)) {
			t.Errorf("%v: exit %d\n%s", tc.args, exitCodeOf(err), out)
		}
		if _, err := os.Stat(e.profileStorePath("opencode", "left")); err == nil {
			t.Errorf("%v created the profile", tc.args)
		}
		assertTreeUnchanged(t, strings.Join(tc.args, " "), before, defaultState(t, e))
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	e.run(nil, "add", "opencode/left", "--adopt", "--share", "content")
	e.run(nil, "sync")
	assertTreeUnchanged(t, "adopted", before, defaultState(t, e))
}

// loginPath is a PATH with a harmless executable named like the harness binary.
func loginPath(t *testing.T, e *env, binary string) string {
	t.Helper()
	dir := t.TempDir()
	writeExecFile(t, filepath.Join(dir, binary), "#!/bin/sh\necho login ran >&2\n")
	return dir + ":/usr/bin:/bin"
}

// Edge case "Share level change with a linked parent": the entries below the link are
// skipped and reported, the rest applies, the dry run lists the same, and
// sync --fix-links completes the change.
func TestLinkedParentShareChange(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "opencode")
	writeFile(t, filepath.Join(e.root, ".config", "aprofile", "harnesses.d", "opencode.yaml"),
		"name: opencode\nclassification:\n  - { entry: \"top.md\", layer: content }\ndefault_locations:\n  \"top.md\": \"~/.config/top.md\"\n")
	writeFile(t, filepath.Join(e.root, ".config", "top.md"), "# top\n")
	e.run(nil, "add", "opencode/work", "--share", "none")
	e.run(nil, "sync")
	target := linkParent(t, e, "opencode", "work", "config/opencode")
	before := defaultState(t, e)
	report := "leaking-link: config/opencode is a link -> " + target

	dry := e.run(nil, "edit", "opencode/work", "--share", "content", "--dry-run")
	out := e.run(nil, "edit", "opencode/work", "--share", "content")
	assertTreeUnchanged(t, "edit --share", before, defaultState(t, e))
	for what, text := range map[string]string{"dry run": dry, "real run": out} {
		if strings.Count(text, report) != 1 || strings.Contains(text, "config/opencode/") {
			t.Errorf("%s: want the link reported once and nothing below it:\n%s", what, text)
		}
	}
	if got, want := planLines(dry), planLines(out); !reflect.DeepEqual(got, want) {
		t.Errorf("dry run lists %v, the real run %v", got, want)
	}
	assertLinkTo(t, filepath.Join(e.configDir("opencode", "work"), "top.md"), filepath.Join(e.root, ".config", "top.md"))

	e.run(nil, "sync", "--fix-links")
	assertTreeUnchanged(t, "sync --fix-links", before, defaultState(t, e))
	assertLinkTo(t, filepath.Join(e.configDir("opencode", "work"), "config", "opencode", "skills"), filepath.Join(target, "skills"))
	if out := e.run(nil, "sync"); !strings.Contains(out, "0 changes") {
		t.Errorf("a sync after the repair changes nothing:\n%s", out)
	}
}

// Scenario 9: a placed hook-set file whose directory was then linked away is placed
// again by the repair, and doctor has no problem with it.
func TestLinkedParentHookSetPlacedAgain(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "pi")
	hooks := filepath.Join(e.root, ".config", "aprofile", "hooks.d")
	writeFile(t, filepath.Join(hooks, "ext.yaml"), "name: ext\nbodies:\n  pi:\n    files: [mine.ts]\n")
	writeFile(t, filepath.Join(hooks, "files", "ext", "mine.ts"), "export default {}\n")
	e.run(nil, "add", "pi/work", "--share", "content", "--hook-sets", "ext")
	e.run(nil, "sync")
	linkParent(t, e, "pi", "work", "agent")
	before := defaultState(t, e)
	e.run(nil, "sync")
	plan := e.run(nil, "sync", "--fix-links", "--dry-run")
	out := e.run(nil, "sync", "--fix-links")
	for what, text := range map[string]string{"dry run": plan, "real run": out} {
		if !strings.Contains(text, "hooks pi/work: place-hook agent/extensions/mine.ts") || strings.Contains(text, "diverged") {
			t.Errorf("%s: the hook file is placed again:\n%s", what, text)
		}
	}
	assertLinkTo(t, filepath.Join(e.configDir("pi", "work"), "agent", "extensions", "mine.ts"), filepath.Join(hooks, "files", "ext", "mine.ts"))
	assertTreeUnchanged(t, "sync --fix-links", before, defaultState(t, e))
	if rep, _ := doctorJSON(t, e); findingWith(rep, "pi/work", "problem", "mine.ts") || findingWith(rep, "pi/work", "problem", "agent") {
		t.Errorf("doctor still reports the hook or the link: %+v", rep.Findings)
	}
}

// Scenario 5, contracts/cli.md: doctor reports the link as one problem, show marks
// it, and neither names the entries below it or suggests classifying.
func TestLinkedParentDoctorAndShow(t *testing.T) {
	for _, tc := range linkedCases {
		e := newEnv(t)
		testutil.SeedDefaultsAt(t, e.root, tc.harness)
		e.run(nil, "add", tc.harness+"/work", "--share", "content")
		e.run(nil, "sync")
		target := linkParent(t, e, tc.harness, "work", tc.rel)
		e.run(nil, "sync")
		rep, _ := doctorJSON(t, e)
		var about []string
		for _, f := range rep.Findings {
			if f.Profile == tc.harness+"/work" && strings.Contains(f.Message, tc.rel) {
				about = append(about, f.Severity+": "+f.Message+" | "+f.Fix)
			}
		}
		want := "problem: directory \"" + tc.rel + "\" is a symlink -> " + target + " (everything below it leaks across profiles) | run: aprofile sync --fix-links"
		if len(about) != 1 || about[0] != want {
			t.Errorf("doctor: %q\nwant %q", about, want)
		}
		out := e.run(nil, "show", tc.harness+"/work", "--json")
		var sj struct {
			Entries []layer.EntryTreatment `json:"entries"`
		}
		if err := json.Unmarshal([]byte(out), &sj); err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, en := range sj.Entries {
			switch {
			case strings.HasPrefix(en.Entry, tc.rel+"/"):
				t.Errorf("show lists %s below the link", en.Entry)
			case en.Entry == tc.rel:
				found++
				if en.Category != "directory" || en.Status != "leaking-link" {
					t.Errorf("show: %+v", en)
				}
			}
		}
		if found != 1 {
			t.Errorf("show lists %s %d times", tc.rel, found)
		}
		text := e.run(nil, "show", tc.harness+"/work")
		if !strings.Contains(text, "[leaking-link]") || strings.Contains(text, "harness classify "+tc.harness+" "+tc.rel) {
			t.Errorf("show:\n%s", text)
		}
	}
}

// SC-001: every command of FR-001 and FR-006, run one after the other against one
// profile with a linked parent, leaves the default setup byte-identical, whether the
// command refuses, skips or reports.
func TestLinkedParentEveryCommand(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "pi")
	hooks := filepath.Join(e.root, ".config", "aprofile", "hooks.d")
	writeFile(t, filepath.Join(hooks, "ext.yaml"), "name: ext\nbodies:\n  pi:\n    files: [mine.ts]\n")
	writeFile(t, filepath.Join(hooks, "files", "ext", "mine.ts"), "export default {}\n")
	source := filepath.Join(e.root, ".config", "cc-deck")
	writeFile(t, filepath.Join(source, "config.yaml"), "profiles:\n  pi:\n    work: { auth: { login: true } }\n")
	live := filepath.Join(ccDataDir(e.root), "profiles", "work", "pi", "agent")
	writeFile(t, filepath.Join(live, "auth.json"), `{"from":"cc-deck"}`)
	writeFile(t, filepath.Join(live, "mcp.json"), `{"mcpServers":{"cc":{"command":"cc"}}}`)
	e.run(nil, "group", "create", "pi/team")
	e.run(nil, "add", "pi/src", "--share", "content")
	e.run(nil, "add", "pi/work", "--share", "content", "--hook-sets", "ext")
	e.run(nil, "sync")
	writeFile(t, filepath.Join(e.configDir("pi", "src"), "agent", "mcp.json"), `{"mcpServers":{"s":{"command":"x"}}}`)
	target := linkParent(t, e, "pi", "work", "agent")
	// A stale temp entry of an interrupted write, reached only through the link.
	temp := filepath.Join(target, ".aprofile-tmp-1")
	writeFile(t, temp, "x")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(temp, old, old); err != nil {
		t.Fatal(err)
	}
	before := defaultState(t, e)
	path := []string{"PATH=" + loginPath(t, e, "pi")}
	for _, tc := range []struct {
		exit int
		want string // in the output
		args []string
	}{
		{0, "leaking-link: agent", []string{"sync"}},
		{0, "leaking-link: agent", []string{"sync", "--relink", "--yes"}},
		{0, "fix-link", []string{"sync", "--dry-run", "--fix-links", "--relink"}},
		{1, "nothing changed; run: aprofile sync --fix-links", []string{"copy", "pi/src", "pi/work", "--overwrite", "--yes"}},
		{1, "nothing changed; run: aprofile sync --fix-links", []string{"mcp", "copy", "pi/src", "pi/work", "--overwrite"}},
		{1, "nothing changed; run: aprofile sync --fix-links", []string{"edit", "pi/work", "--group", "team", "--yes"}},
		{1, "nothing changed; run: aprofile sync --fix-links", []string{"edit", "pi/work", "--group", "home", "--yes"}},
		{1, "nothing changed; run: aprofile sync --fix-links", []string{"edit", "pi/work", "--no-group", "--yes"}},
		{1, "nothing changed; run: aprofile sync --fix-links", []string{"hook-sets", "reapply", "pi/work", "--yes"}},
		{1, "nothing changed; run: aprofile sync --fix-links", []string{"login", "pi/work"}},
		{0, "skipped (below the link agent", []string{"settings", "pull", "pi/work", "--yes"}},
		{0, "skipped (below the link agent", []string{"settings", "pull", "pi/work", "--replace", "--yes"}},
		{1, "nothing changed; run: aprofile sync --fix-links", []string{"import", "cc-deck", "--source", source, "--overwrite"}},
		{1, "nothing changed; run: aprofile sync --fix-links", []string{"import", "cc-deck", "--source", source, "--overwrite-credentials"}},
		{0, "updated profile", []string{"edit", "pi/work", "--hook-sets", ""}},
		{0, "leaking-link: agent", []string{"sync"}},
		{0, "leaking-link: agent", []string{"edit", "pi/work", "--share", "none", "--yes"}},
		{0, "leaking-link: agent", []string{"edit", "pi/work", "--share", "all", "--yes"}},
		{0, "leaking-link: agent", []string{"sync"}},
		{0, "leaking-link: agent", []string{"edit", "pi/work", "--share", "content", "--yes"}},
		{1, "directory \"agent\" is a symlink", []string{"doctor"}},
		{0, "[leaking-link]", []string{"show", "pi/work"}},
		{0, "fix-link", []string{"sync", "--fix-links"}},
		{0, "0 changes", []string{"sync"}},
		{0, "purged its config dir", []string{"remove", "pi/work", "--purge", "--yes"}},
	} {
		out, err := e.tryRun(path, tc.args...)
		if exitCodeOf(err) != tc.exit || !strings.Contains(out, tc.want) {
			t.Errorf("%v: exit %d, want %d and %q:\n%s", tc.args, exitCodeOf(err), tc.exit, tc.want, out)
		}
		assertTreeUnchanged(t, strings.Join(tc.args, " "), before, defaultState(t, e))
	}
}
