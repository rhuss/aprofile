package layer_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 010: linked parents (data-model.md "Linked parent").

// nestedDef has every kind of parent directory: an unclassified container (conf),
// a private entry that holds another one (data), a history entry (hist), a content
// directory with a more specific rule below it (skills) and one directory each that
// only a glob rule, a config patch or the MCP location names.
const nestedDef = `name: nest
binary: nest
wrapper_prefix: nest
config_env: { NEST_HOME: "." }
default_config_location: "~/.nest"
classification:
  - { entry: "data/auth.json", layer: credentials }
  - { entry: "data/", layer: state }
  - { entry: "hist/", layer: state, history: true, merge: per-file }
  - { entry: "conf/app/skills/", layer: content }
  - { entry: "conf/app/notes.json", layer: owned }
  - { entry: "skills/", layer: content }
  - { entry: "skills/own.json", layer: owned }
  - { entry: "db/*.sqlite", layer: state }
config_patches:
  - file: "patched/app.json"
    merge: { a: 1 }
mcp: { location: "servers/mcp.json#mcpServers", flavor: claude-json }
`

func symlinkAt(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func TestFirstLink(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	symlinkAt(t, other, filepath.Join(root, "a", "b"))
	symlinkAt(t, other, filepath.Join(other, "c"))
	symlinkAt(t, filepath.Join(other, "gone"), filepath.Join(root, "dangling"))
	for _, tc := range []struct {
		rel, link, target string
		ok                bool
	}{
		{"a/b/c/d", "a/b", other, true}, // nested links: the first one wins
		{"a/b/x", "a/b", other, true},
		{"a/b", "", "", false}, // the entry itself does not count
		{"a", "", "", false},
		{"missing/x/y", "", "", false},
		{"dangling/x", "dangling", filepath.Join(other, "gone"), true},
	} {
		link, target, ok := layer.FirstLink(root, tc.rel)
		if link != tc.link || target != tc.target || ok != tc.ok {
			t.Errorf("FirstLink(%q) = %q, %q, %v; want %q, %q, %v", tc.rel, link, target, ok, tc.link, tc.target, tc.ok)
		}
	}
	// A config dir that is itself a link is out of scope.
	linkedRoot := filepath.Join(t.TempDir(), "root")
	symlinkAt(t, other, linkedRoot)
	if err := os.MkdirAll(filepath.Join(other, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if link, _, ok := layer.FirstLink(linkedRoot, "real/x"); ok {
		t.Errorf("a linked config dir is not a linked parent, got %q", link)
	}
}

func TestLeakingParents(t *testing.T) {
	def := loadToy(t, nestedDef)
	target := t.TempDir()
	member := layer.HistoryMode{Member: true}
	for _, tc := range []struct {
		name  string
		links []string
		hist  layer.HistoryMode
		want  []string
	}{
		{"nothing linked", nil, layer.HistoryMode{}, nil},
		{"unclassified container", []string{"conf"}, layer.HistoryMode{}, []string{"conf"}},
		{"container one level down", []string{"conf/app"}, layer.HistoryMode{}, []string{"conf/app"}},
		{"private entry that is a parent", []string{"data"}, layer.HistoryMode{}, []string{"data"}},
		{"several", []string{"data", "conf"}, layer.HistoryMode{}, []string{"conf", "data"}},
		{"history entry without a nested entry", []string{"hist"}, layer.HistoryMode{}, nil},
		{"content directory with a nested rule", []string{"skills"}, layer.HistoryMode{}, nil},
		{"entries themselves", []string{"conf/app/skills", "data/auth.json"}, layer.HistoryMode{}, nil},
		{"glob rule", []string{"db"}, member, []string{"db"}},
		{"config patch", []string{"patched"}, layer.HistoryMode{}, []string{"patched"}},
		{"MCP location", []string{"servers"}, layer.HistoryMode{}, []string{"servers"}},
	} {
		dir := t.TempDir()
		for _, l := range tc.links {
			symlinkAt(t, target, filepath.Join(dir, filepath.FromSlash(l)))
		}
		var got []string
		for _, lp := range layer.LeakingParents(def, dir, tc.hist) {
			got = append(got, lp.Rel)
			if lp.Target != target {
				t.Errorf("%s: target %q, want %q", tc.name, lp.Target, target)
			}
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A history entry can only be a parent through a location that is no rule (the
// loader rejects a rule below it): intended for a group member and while history is
// skipped, leaking for an isolated profile.
func TestLeakingParentsHistory(t *testing.T) {
	def := loadToy(t, strings.Replace(nestedDef, "patched/app.json", "hist/app.json", 1))
	dir := t.TempDir()
	symlinkAt(t, t.TempDir(), filepath.Join(dir, "hist"))
	if got := layer.LeakingParents(def, dir, layer.HistoryMode{}); len(got) != 1 || got[0].Rel != "hist" {
		t.Errorf("isolated profile: %v", got)
	}
	if got := layer.LeakingParents(def, dir, layer.HistoryMode{Member: true}); len(got) != 0 {
		t.Errorf("member: %v", got)
	}
}

// A dangling link and a link nested behind another one: the first below the config
// dir is reported. Links in the default setup's own path are never looked at.
func TestLeakingParentsNestedAndDangling(t *testing.T) {
	def := loadToy(t, nestedDef)
	dir, target := t.TempDir(), t.TempDir()
	symlinkAt(t, t.TempDir(), filepath.Join(target, "app"))
	symlinkAt(t, target, filepath.Join(dir, "conf"))
	symlinkAt(t, filepath.Join(target, "gone"), filepath.Join(dir, "data"))
	got := layer.LeakingParents(def, dir, layer.HistoryMode{})
	if len(got) != 2 || got[0].Rel != "conf" || got[1].Rel != "data" {
		t.Errorf("got %v, want conf and data", got)
	}
}

// The built-in definitions, as reproduced in the spec: OpenCode's config/opencode
// and data/opencode and pi's agent.
func TestLeakingParentsBuiltins(t *testing.T) {
	set, err := harness.LoadBuiltins()
	if err != nil {
		t.Fatal(err)
	}
	for h, rel := range map[string]string{"opencode": "config/opencode", "pi": "agent"} {
		def, _ := set.Get(h)
		dir := t.TempDir()
		symlinkAt(t, t.TempDir(), filepath.Join(dir, filepath.FromSlash(rel)))
		if got := layer.LeakingParents(def, dir, layer.HistoryMode{}); len(got) != 1 || got[0].Rel != rel {
			t.Errorf("%s: got %v, want %s", h, got, rel)
		}
	}
}

func TestCheckParents(t *testing.T) {
	def := loadToy(t, nestedDef)
	root := t.TempDir()
	dir := filepath.Join(root, "nest", "work")
	target := t.TempDir()
	if err := layer.CheckParents(def, nil, dir, layer.HistoryMode{}, "copy"); err != nil {
		t.Errorf("a missing config dir has no linked parent: %v", err)
	}
	symlinkAt(t, target, filepath.Join(dir, "conf", "app"))
	p := &profile.Profile{Harness: "nest", Name: "work"}
	want := "profile nest/work: conf/app is a link -> " + target + ", so mcp copy would write outside the profile; nothing changed; run: aprofile sync --fix-links"
	if err := layer.CheckParents(def, p, dir, layer.HistoryMode{}, "mcp copy"); err == nil || err.Error() != want {
		t.Errorf("got  %v\nwant %s", err, want)
	}
	want = "profile nest/work: conf/app is a link -> " + target + ", so add would write outside the profile; nothing changed; remove the link " +
		filepath.Join(dir, "conf", "app") + " by hand (its target is not touched)"
	if err := layer.CheckParents(def, nil, dir, layer.HistoryMode{}, "add"); err == nil || err.Error() != want {
		t.Errorf("got  %v\nwant %s", err, want)
	}
}

func TestGuardedWrites(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	testutil.WriteFile(t, filepath.Join(target, "keep"), "keep")
	symlinkAt(t, target, filepath.Join(root, "a"))
	refused := func(what string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "a became a link; nothing is written through it") {
			t.Errorf("%s: got %v", what, err)
		}
	}
	refused("write", layer.WriteFileGuarded(root, filepath.Join(root, "a", "new"), []byte("x"), 0o600))
	refused("mkdir", layer.MkdirAllGuarded(root, filepath.Join(root, "a", "dir"), 0o755))
	refused("remove", layer.RemoveAllGuarded(root, filepath.Join(root, "a", "keep")))
	if entries, _ := os.ReadDir(target); len(entries) != 1 {
		t.Errorf("the link target changed: %v", entries)
	}

	file := filepath.Join(root, "b", "new")
	if err := layer.WriteFileGuarded(root, file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("write: %v %v", fi, err)
	}
	if err := layer.MkdirAllGuarded(root, filepath.Join(root, "c", "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := layer.RemoveAllGuarded(root, filepath.Join(root, "c")); err != nil {
		t.Fatal(err)
	}
	gone(t, filepath.Join(root, "c"))
	// The link itself is no component above itself: removing it leaves the target.
	if err := layer.RemoveAllGuarded(root, filepath.Join(root, "a")); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(target, "keep")) != "keep" {
		t.Error("removing the link changed its target")
	}
}

// An empty root is a mistake of the caller, never an unguarded write.
func TestGuardedWritesNeedRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := layer.WriteFileGuarded("", path, []byte("x"), 0o600); err == nil {
		t.Error("a write without a root must fail")
	}
	gone(t, path)
}

// The home store is the default setup: a private directory above other entries was
// never history, so its link leaks for a member of home too and is not replaced
// without --fix-links.
func TestLeakingParentsHomeMember(t *testing.T) {
	def := loadToy(t, nestedDef)
	dir, home := t.TempDir(), t.TempDir()
	symlinkAt(t, filepath.Join(home, "data"), filepath.Join(dir, "data"))
	hist := layer.HistoryMode{Member: true, Store: homeStore{home}}
	if got := layer.LeakingParents(def, dir, hist); len(got) != 1 || got[0].Rel != "data" {
		t.Errorf("got %v, want data", got)
	}
	steps, err := layer.PlanWith(def, profile.ShareContent, home, dir, layer.PlanOptions{HistoryStore: hist.Store})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range steps {
		if strings.HasPrefix(s.Entry, "data") && s.Mutating() {
			t.Errorf("planned without --fix-links: %s", s)
		}
	}
}

type homeStore struct{ dir string }

func (h homeStore) EntryPath(rel string) string { return filepath.Join(h.dir, filepath.FromSlash(rel)) }
func (h homeStore) IsHome() bool                { return true }
func (h homeStore) Name() string                { return "home" }

// A directory that only the hook location names, without a rule beside it, is a
// parent as well (for launch and feature locations the loader wants a rule).
func TestLeakingParentsHookLocation(t *testing.T) {
	def := loadToy(t, `name: nest
binary: nest
wrapper_prefix: nest
config_env: { NEST_HOME: "." }
default_config_location: "~/.nest"
classification:
  - { entry: "top.json", layer: settings }
hooks: { location: "hooks/h.json#hooks", form: event-groups }
`)
	dir := t.TempDir()
	symlinkAt(t, t.TempDir(), filepath.Join(dir, "hooks"))
	if got := layer.LeakingParents(def, dir, layer.HistoryMode{}); len(got) != 1 || got[0].Rel != "hooks" {
		t.Errorf("got %v, want hooks", got)
	}
}
