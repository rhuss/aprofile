package layer_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/testutil"
)

// spec 003 T011: the history step kinds.

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func gone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s still exists", path)
	}
}

func TestApplyMoveToStore(t *testing.T) {
	h := testutil.HermeticHome(t)
	src := filepath.Join(h.DataHome, "p", "sessions", "a", "s.jsonl")
	dst := filepath.Join(h.DataHome, "store", "sessions", "a", "s.jsonl")
	aside := filepath.Join(h.DataHome, "aside", "sessions", "a", "s.jsonl")
	testutil.WriteFile(t, src, "session\n")
	if err := os.Chmod(src, 0o600); err != nil {
		t.Fatal(err)
	}
	mtime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(src, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	var items []layer.SetAsideItem
	opts := layer.ApplyOptions{Root: filepath.Join(h.DataHome, "p"), SetAsideManifest: func(it layer.SetAsideItem) error { items = append(items, it); return nil }}
	steps := []layer.Step{{Kind: layer.StepMoveToStore, Path: src, Entry: "sessions/a/s.jsonl", Dest: dst, Fallback: aside}}
	if _, _, err := layer.Apply(steps, opts); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if readFile(t, dst) != "session\n" {
		t.Error("store file content differs")
	}
	fi, _ := os.Stat(dst)
	if fi.Mode().Perm() != 0o600 || !fi.ModTime().Equal(mtime) {
		t.Errorf("mode %v mtime %v not kept", fi.Mode().Perm(), fi.ModTime())
	}
	gone(t, src)
	if len(items) != 0 {
		t.Errorf("no item set aside expected, got %v", items)
	}
	// Second apply of the same step: nothing left to move, no change.
	if _, _, err := layer.Apply(steps, opts); err != nil {
		t.Fatalf("second Apply: %v", err)
	}
	if readFile(t, dst) != "session\n" {
		t.Error("second apply changed the store")
	}
}

// A store file that appears between planning and apply is never overwritten: the
// profile's file is set aside instead.
func TestApplyMoveToStoreNeverOverwrites(t *testing.T) {
	h := testutil.HermeticHome(t)
	src := filepath.Join(h.DataHome, "p", "projects", "x", "MEMORY.md")
	dst := filepath.Join(h.DataHome, "store", "projects", "x", "MEMORY.md")
	aside := filepath.Join(h.DataHome, "aside", "projects", "x", "MEMORY.md")
	testutil.WriteFile(t, src, "profile memory\n")
	steps := []layer.Step{{Kind: layer.StepMoveToStore, Path: src, Entry: "projects/x/MEMORY.md", Dest: dst, Fallback: aside}}
	testutil.WriteFile(t, dst, "store memory\n") // created by a running member after planning
	var items []layer.SetAsideItem
	applied, _, err := layer.Apply(steps, layer.ApplyOptions{Root: filepath.Join(h.DataHome, "p"), SetAsideManifest: func(it layer.SetAsideItem) error {
		if _, err := os.Stat(src); err != nil {
			t.Errorf("manifest must be written before the move: %v", err)
		}
		items = append(items, it)
		return nil
	}})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if readFile(t, dst) != "store memory\n" {
		t.Fatal("store file was overwritten")
	}
	if readFile(t, aside) != "profile memory\n" {
		t.Error("profile file not set aside")
	}
	gone(t, src)
	if len(items) != 1 || items[0].Path != "projects/x/MEMORY.md" || items[0].Reason != layer.ReasonExistsInStore {
		t.Errorf("manifest items = %v", items)
	}
	// The applied list reports what happened: a set-aside, not a move.
	if len(applied) != 1 || applied[0].Kind != layer.StepSetAside || applied[0].Dest != aside || applied[0].Reason != layer.ReasonExistsInStore {
		t.Errorf("applied = %+v", applied)
	}
}

func TestApplySetAside(t *testing.T) {
	h := testutil.HermeticHome(t)
	p := filepath.Join(h.DataHome, "p")
	aside := filepath.Join(h.DataHome, "aside")
	testutil.WriteFile(t, filepath.Join(p, "history.jsonl"), "h\n")
	testutil.WriteFile(t, filepath.Join(p, "db", "x.sqlite"), "db")
	var items []layer.SetAsideItem
	steps := []layer.Step{
		{Kind: layer.StepSetAside, Path: filepath.Join(p, "history.jsonl"), Entry: "history.jsonl", Dest: filepath.Join(aside, "history.jsonl"), Reason: layer.ReasonNotMergeable},
		{Kind: layer.StepSetAside, Path: filepath.Join(p, "db"), Entry: "db", Dest: filepath.Join(aside, "db"), IsDir: true, Reason: layer.ReasonNotMergeable},
	}
	opts := layer.ApplyOptions{Root: filepath.Join(h.DataHome, "p"), SetAsideManifest: func(it layer.SetAsideItem) error { items = append(items, it); return nil }}
	if _, _, err := layer.Apply(steps, opts); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if readFile(t, filepath.Join(aside, "history.jsonl")) != "h\n" || readFile(t, filepath.Join(aside, "db", "x.sqlite")) != "db" {
		t.Error("set-aside content differs")
	}
	gone(t, filepath.Join(p, "history.jsonl"))
	gone(t, filepath.Join(p, "db"))
	if len(items) != 2 || items[0].Reason != layer.ReasonNotMergeable || items[1].Path != "db" {
		t.Errorf("manifest items = %v", items)
	}
	// A failing manifest stops before anything moves.
	testutil.WriteFile(t, filepath.Join(p, "history.jsonl"), "again\n")
	bad := layer.ApplyOptions{Root: filepath.Join(h.DataHome, "p"), SetAsideManifest: func(layer.SetAsideItem) error { return errors.New("disk full") }}
	_, _, err := layer.Apply([]layer.Step{{Kind: layer.StepSetAside, Path: filepath.Join(p, "history.jsonl"), Entry: "history.jsonl",
		Dest: filepath.Join(aside, "2", "history.jsonl"), Reason: layer.ReasonNotMergeable}}, bad)
	if err == nil {
		t.Fatal("a manifest error must stop the apply")
	}
	if readFile(t, filepath.Join(p, "history.jsonl")) != "again\n" {
		t.Error("the item moved although the manifest failed")
	}
}

func TestApplyRemoveEmptyDirAndLinks(t *testing.T) {
	h := testutil.HermeticHome(t)
	p := filepath.Join(h.DataHome, "p")
	store := filepath.Join(h.DataHome, "store")
	other := filepath.Join(h.DataHome, "other")
	if err := os.MkdirAll(filepath.Join(p, "projects", "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Join(other, "todos", "t.json"), "{}")
	if err := os.Symlink(filepath.Join(other, "todos"), filepath.Join(p, "todos")); err != nil {
		t.Fatal(err)
	}
	steps := []layer.Step{
		{Kind: layer.StepRemoveEmptyDir, Path: filepath.Join(p, "projects"), Entry: "projects", IsDir: true},
		{Kind: layer.StepLinkHistory, Path: filepath.Join(p, "projects"), Entry: "projects", Source: filepath.Join(store, "projects")},
		{Kind: layer.StepLinkHistory, Path: filepath.Join(p, "history.jsonl"), Entry: "history.jsonl", Source: filepath.Join(store, "history.jsonl")},
		{Kind: layer.StepRelinkHistory, Path: filepath.Join(p, "todos"), Entry: "todos", Source: filepath.Join(store, "todos")},
	}
	if _, _, err := layer.Apply(steps, layer.ApplyOptions{Root: p}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	for e, want := range map[string]string{"projects": "projects", "history.jsonl": "history.jsonl", "todos": "todos"} {
		if got, _ := os.Readlink(filepath.Join(p, e)); got != filepath.Join(store, want) {
			t.Errorf("%s -> %q", e, got)
		}
	}
	// link-history only creates the link: the store side is not created.
	gone(t, filepath.Join(store, "projects"))
	gone(t, filepath.Join(store, "history.jsonl"))
	// relink never touches the old target.
	if readFile(t, filepath.Join(other, "todos", "t.json")) != "{}" {
		t.Error("old link target changed")
	}
	// Second apply: no-op.
	if _, _, err := layer.Apply(steps, layer.ApplyOptions{Root: p}); err != nil {
		t.Fatalf("second Apply: %v", err)
	}
}

func TestApplyRemoveEmptyDirRefusesFiles(t *testing.T) {
	h := testutil.HermeticHome(t)
	p := filepath.Join(h.DataHome, "p")
	testutil.WriteFile(t, filepath.Join(p, "projects", "a", "left.jsonl"), "x")
	steps := []layer.Step{
		{Kind: layer.StepMkdir, Path: filepath.Join(h.DataHome, "first"), IsDir: true},
		{Kind: layer.StepRemoveEmptyDir, Path: filepath.Join(p, "projects"), Entry: "projects", IsDir: true},
		{Kind: layer.StepMkdir, Path: filepath.Join(h.DataHome, "never"), IsDir: true},
	}
	applied, _, err := layer.Apply(steps, layer.ApplyOptions{Root: p})
	if err == nil {
		t.Fatal("remove-empty-dir must fail when a file remains")
	}
	if len(applied) != 1 || applied[0].Kind != layer.StepMkdir {
		t.Errorf("applied = %v, want only the first step", applied)
	}
	if readFile(t, filepath.Join(p, "projects", "a", "left.jsonl")) != "x" {
		t.Error("a file was removed")
	}
	gone(t, filepath.Join(h.DataHome, "never"))
}

// R3-2: a directory replace that swapped the new copy in, but could not remove
// the old copy afterwards, changed the entry. Apply counts the step as applied,
// runs the rest of the plan and still returns the error, naming the old copy, so
// a caller accounts for the change (settings pull refreshes the recovery values
// and places the launch entries again).
func TestApplyCountsReplacedDirWhoseCleanupFailed(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	root := t.TempDir()
	t.Cleanup(func() { makeTreeWritable(root) })
	src := filepath.Join(root, "default", "cfg")
	dst := filepath.Join(root, "profile", "cfg")
	testutil.WriteFile(t, filepath.Join(src, "a.json"), `{"v":"new"}`)
	testutil.WriteFile(t, filepath.Join(dst, "a.json"), `{"v":"old"}`)
	locked := filepath.Join(dst, "locked")
	testutil.WriteFile(t, filepath.Join(locked, "f"), "x")
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(root, "profile", "next.json")
	steps := []layer.Step{
		{Kind: layer.StepReplaceSettings, Path: dst, Entry: "cfg", Source: src, IsDir: true, Confirm: true},
		{Kind: layer.StepReplaceSettings, Path: next, Entry: "next.json", Data: []byte(`{}`), Confirm: true},
	}
	applied, _, err := layer.Apply(steps, layer.ApplyOptions{Root: filepath.Join(root, "profile"), Yes: true, Backup: func([]string) (string, error) { return "backup-dir", nil }})
	if err == nil || !strings.Contains(err.Error(), "could not be removed") || !strings.Contains(err.Error(), "aprofile-new-") {
		t.Fatalf("want an error naming the old copy left behind, got %v", err)
	}
	if strings.Contains(err.Error(), "re-run the command") {
		t.Errorf("the plan ran to its end; the error must not ask for a re-run: %v", err)
	}
	if len(applied) != 2 || applied[0].Entry != "cfg" {
		t.Fatalf("applied = %+v, want both steps (the directory was replaced)", applied)
	}
	if got := readFile(t, filepath.Join(dst, "a.json")); got != `{"v":"new"}` {
		t.Errorf("cfg/a.json = %s, want the new copy", got)
	}
	gone(t, locked)
	if got := readFile(t, next); got != `{}` {
		t.Errorf("the step after the replaced directory did not run: %q", got)
	}
}

// makeTreeWritable gives every directory below root its write bit back, so the
// test's temporary directory can be removed.
func makeTreeWritable(root string) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(path, 0o755)
		}
		return nil
	})
}

// Spec 010 FR-002: a parent that became a link after planning. Every mutating step
// kind is refused before the backup and before any write.
func TestApplyRefusesLinkedParent(t *testing.T) {
	for _, step := range []layer.Step{
		{Kind: layer.StepLink, Source: "/src"},
		{Kind: layer.StepUnlink},
		{Kind: layer.StepMkdir, IsDir: true},
		{Kind: layer.StepCopyOnce, Data: []byte("x")},
		{Kind: layer.StepCreate, Data: []byte("x")},
		{Kind: layer.StepSeedMixed, Data: []byte("x")},
		{Kind: layer.StepReplaceWithLink, Source: "/src", Confirm: true},
		{Kind: layer.StepFixLink},
		{Kind: layer.StepMergeSettings, Data: []byte("x"), Confirm: true},
		{Kind: layer.StepReplaceSettings, Data: []byte("x"), Confirm: true},
		{Kind: layer.StepPlaceHook, Source: "/src"},
		{Kind: layer.StepRemoveHook},
		{Kind: layer.StepMoveToStore, Dest: "store/f"},
		{Kind: layer.StepSetAside, Dest: "aside/f"},
		{Kind: layer.StepRemoveEmptyDir, IsDir: true},
		{Kind: layer.StepLinkHistory, Source: "/src"},
		{Kind: layer.StepRelinkHistory, Source: "/src"},
	} {
		base := t.TempDir()
		root, target := filepath.Join(base, "profile"), filepath.Join(base, "target")
		testutil.WriteFile(t, filepath.Join(target, "f"), "keep")
		symlinkAt(t, target, filepath.Join(root, "p"))
		before := entryStates(t, base)
		step.Entry, step.Path = "p/f", filepath.Join(root, "p", "f")
		if step.Dest != "" {
			step.Dest = filepath.Join(base, step.Dest)
		}
		backups, recorded := 0, 0
		_, _, err := layer.Apply([]layer.Step{step}, layer.ApplyOptions{Root: root, Yes: true,
			Backup:           func([]string) (string, error) { backups++; return "b", nil },
			SetAsideManifest: func(layer.SetAsideItem) error { recorded++; return nil }})
		if err == nil || !strings.Contains(err.Error(), step.Path+": p became a link; nothing is written through it") {
			t.Errorf("%s: got %v", step.Kind, err)
		}
		if backups+recorded != 0 {
			t.Errorf("%s: backed up or recorded before the check", step.Kind)
		}
		assertSameStates(t, before, entryStates(t, base))
	}
}

// The check runs before each step, not once per plan, and a destination below the
// config dir is checked like the step's own path.
func TestApplyChecksEachStep(t *testing.T) {
	base := t.TempDir()
	root, target := filepath.Join(base, "profile"), filepath.Join(base, "target")
	testutil.WriteFile(t, filepath.Join(target, "f"), "keep")
	testutil.WriteFile(t, filepath.Join(root, "x"), "x")
	applied, _, err := layer.Apply([]layer.Step{
		{Kind: layer.StepLink, Path: filepath.Join(root, "p"), Entry: "p", Source: target},
		{Kind: layer.StepCreate, Path: filepath.Join(root, "p", "new"), Entry: "p/new", Data: []byte("x")},
	}, layer.ApplyOptions{Root: root})
	if err == nil || len(applied) != 1 {
		t.Errorf("applied %v, err %v", applied, err)
	}
	gone(t, filepath.Join(target, "new"))
	if _, _, err := layer.Apply([]layer.Step{{Kind: layer.StepSetAside, Path: filepath.Join(root, "x"), Entry: "x", Dest: filepath.Join(root, "p", "x")}},
		layer.ApplyOptions{Root: root}); err == nil {
		t.Error("a destination below a link is refused")
	}
	gone(t, filepath.Join(target, "x"))
}

func TestApplyNeedsRoot(t *testing.T) {
	dir := t.TempDir()
	step := layer.Step{Kind: layer.StepMkdir, Path: filepath.Join(dir, "x"), IsDir: true}
	if _, _, err := layer.Apply([]layer.Step{step}, layer.ApplyOptions{}); err == nil {
		t.Error("a mutating plan without a root must fail")
	}
	gone(t, step.Path)
	for _, steps := range [][]layer.Step{nil, {{Kind: layer.StepReport, Path: dir}}} {
		if _, _, err := layer.Apply(steps, layer.ApplyOptions{}); err != nil {
			t.Errorf("a plan that changes nothing needs no root: %v", err)
		}
	}
	if _, _, err := layer.Apply([]layer.Step{step}, layer.ApplyOptions{DryRun: true}); err != nil {
		t.Errorf("a dry run needs no root: %v", err)
	}
}

// Checkpoint 1: a backup takes time. A parent that becomes a link while it runs is
// caught before the step deletes anything.
func TestApplyChecksAgainAfterBackup(t *testing.T) {
	base := t.TempDir()
	root, target := filepath.Join(base, "profile"), filepath.Join(base, "target")
	testutil.WriteFile(t, filepath.Join(target, "skills", "f"), "theirs")
	testutil.WriteFile(t, filepath.Join(root, "p", "skills", "f"), "mine")
	before := entryStates(t, target)
	_, _, err := layer.Apply([]layer.Step{{Kind: layer.StepReplaceWithLink, Path: filepath.Join(root, "p", "skills"), Entry: "p/skills", IsDir: true,
		Source: filepath.Join(target, "skills"), Confirm: true}}, layer.ApplyOptions{Root: root, Yes: true, Backup: func([]string) (string, error) {
		if err := os.Rename(filepath.Join(root, "p"), filepath.Join(base, "moved")); err != nil {
			t.Fatal(err)
		}
		symlinkAt(t, target, filepath.Join(root, "p"))
		return "b", nil
	}})
	if err == nil || !strings.Contains(err.Error(), "p became a link") {
		t.Errorf("got %v", err)
	}
	assertSameStates(t, before, entryStates(t, target))
}

// A harness that writes while the backup runs must not lose what it wrote: the entry
// is only deleted in the state the backup copied. Otherwise the step fails and the
// entry stays, complete.
func TestApplyKeepsWhatWasWrittenDuringBackup(t *testing.T) {
	for _, kind := range []layer.StepKind{layer.StepReplaceWithLink, layer.StepReplaceSettings} {
		base := t.TempDir()
		root, source := filepath.Join(base, "profile"), filepath.Join(base, "source")
		entry := filepath.Join(root, "sessions")
		testutil.WriteFile(t, filepath.Join(source, "s"), "theirs")
		testutil.WriteFile(t, filepath.Join(entry, "d", "old"), "mine")
		write := true
		apply := func() error {
			_, _, err := layer.Apply([]layer.Step{{Kind: kind, Path: entry, Entry: "sessions", IsDir: true, Source: source, Confirm: true}},
				layer.ApplyOptions{Root: root, Yes: true, Backup: func([]string) (string, error) {
					if write {
						testutil.WriteFile(t, filepath.Join(entry, "d", "new"), "written during the backup")
					}
					return "b", nil
				}})
			return err
		}
		if err := apply(); err == nil || !strings.Contains(err.Error(), "changed while it was backed up") {
			t.Errorf("%s: got %v", kind, err)
		}
		if got := readFile(t, filepath.Join(entry, "d", "new")); got != "written during the backup" || readFile(t, filepath.Join(entry, "d", "old")) != "mine" {
			t.Errorf("%s: the entry is not complete: %q", kind, got)
		}
		write = false
		if err := apply(); err != nil {
			t.Errorf("%s: an entry nobody writes to is replaced: %v", kind, err)
		}
		if got := readFile(t, filepath.Join(entry, "s")); got != "theirs" {
			t.Errorf("%s: not replaced: %q", kind, got)
		}
		if entries, _ := os.ReadDir(root); len(entries) != 1 {
			t.Errorf("%s: leftovers: %v", kind, entries)
		}
	}
}

// The same for a file whose new content the plan holds: what was written during the
// backup is in neither the backup nor the new content.
func TestApplyKeepsFileWrittenDuringBackup(t *testing.T) {
	for _, kind := range []layer.StepKind{layer.StepMergeSettings, layer.StepReplaceSettings, layer.StepPlaceHook} {
		root := t.TempDir()
		path := filepath.Join(root, "settings.json")
		testutil.WriteFile(t, path, `{"a":1}`)
		const written = `{"a":1,"harness":"wrote this"}`
		_, _, err := layer.Apply([]layer.Step{{Kind: kind, Path: path, Entry: "settings.json", Data: []byte(`{"a":2}`), Confirm: true}},
			layer.ApplyOptions{Root: root, Yes: true, Backup: func([]string) (string, error) {
				testutil.WriteFile(t, path, written)
				return "b", nil
			}})
		if err == nil || !strings.Contains(err.Error(), "changed while it was backed up") {
			t.Errorf("%s: got %v", kind, err)
		}
		if got := readFile(t, path); got != written {
			t.Errorf("%s: the write is lost: %s", kind, got)
		}
	}
}

// An old copy that cannot be removed after a completed plan is a CleanupError: the
// caller finishes its work. A plan that stops is not, even with such a leftover.
func TestApplyCleanupError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	for _, stops := range []bool{false, true} {
		base := t.TempDir()
		root, source := filepath.Join(base, "profile"), filepath.Join(base, "source")
		testutil.WriteFile(t, filepath.Join(source, "s"), "theirs")
		locked := filepath.Join(root, "rules", "ro")
		testutil.WriteFile(t, filepath.Join(locked, "f"), "mine")
		if err := os.Chmod(locked, 0o555); err != nil {
			t.Fatal(err)
		}
		steps := []layer.Step{{Kind: layer.StepReplaceWithLink, Path: filepath.Join(root, "rules"), Entry: "rules", IsDir: true, Source: source, Confirm: true}}
		if stops {
			testutil.WriteFile(t, filepath.Join(root, "taken"), "x")
			steps = append(steps, layer.Step{Kind: layer.StepLink, Path: filepath.Join(root, "taken"), Entry: "taken", Source: source})
		}
		applied, _, err := layer.Apply(steps, layer.ApplyOptions{Root: root, Yes: true, Backup: func([]string) (string, error) { return "b", nil }})
		var ce *layer.CleanupError
		if err == nil || errors.As(err, &ce) == stops || len(applied) != 1 || !strings.Contains(err.Error(), "could not be removed") {
			t.Errorf("stops %v: applied %v, err %v", stops, applied, err)
		}
		if olds, _ := filepath.Glob(filepath.Join(root, ".rules.*", "ro")); len(olds) == 1 {
			_ = os.Chmod(olds[0], 0o755) // for the cleanup of the temp dir
		}
	}
}
