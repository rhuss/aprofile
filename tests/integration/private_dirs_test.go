package integration

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 010 US4: the directories that hold all profiles, all group stores and all
// set-aside history give access to their owner only.

func (e *env) dataDir(name string) string {
	return filepath.Join(e.root, ".local", "share", "aprofile", name)
}

func permOf(t *testing.T, path string) fs.FileMode {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode().Perm()
}

// Scenario 1: whichever command writes first creates the directory private.
func TestPrivateDirsCreated(t *testing.T) {
	setup := func(t *testing.T) *env {
		e := newEnv(t)
		testutil.SeedDefaultsAt(t, e.root, "claude")
		testutil.SeedDefaultsAt(t, e.root, "pi")
		e.run(nil, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content")
		e.run(nil, "add", "claude/other", "--auth-kind", "oauth-login", "--share", "content")
		return e
	}
	// The profiles are stored but never synced, so the command under test is the first
	// to write below profiles/.
	for _, tc := range []struct {
		name, dir string
		run       func(e *env)
	}{
		{"sync", "profiles", func(e *env) { e.run(nil, "sync") }},
		{"login", "profiles", func(e *env) {
			e.run([]string{"PATH=" + loginPath(e.t, e, "claude")}, "login", "claude/work")
		}},
		{"copy", "profiles", func(e *env) { e.run(nil, "copy", "claude/work", "claude/new") }},
		{"settings pull", "profiles", func(e *env) { e.run(nil, "settings", "pull", "claude/work", "--yes") }},
		{"edit --share", "profiles", func(e *env) { e.run(nil, "edit", "claude/work", "--share", "none") }},
		{"hook-sets reapply", "profiles", func(e *env) {
			writeFile(e.t, filepath.Join(e.root, ".config", "aprofile", "hooks.d", "base.yaml"),
				"name: base\nbodies:\n  claude:\n    Stop: [{ matcher: m, hooks: [{ type: command, command: x }] }]\n")
			e.run(nil, "edit", "claude/work", "--hook-sets", "base")
			e.run(nil, "hook-sets", "reapply", "claude/work", "--yes")
		}},
		{"add --group", "groups", func(e *env) {
			e.run(nil, "group", "create", "claude/team")
			e.run(nil, "add", "claude/member", "--auth-kind", "oauth-login", "--group", "team")
			if m := permOf(e.t, e.dataDir("profiles")); m != 0o700 {
				e.t.Errorf("profiles/ after add --group: %v", m)
			}
		}},
		{"group create", "groups", func(e *env) { e.run(nil, "group", "create", "claude/team") }},
		{"import", "profiles", func(e *env) { e.run(nil, "import", "cc-deck", "--source", ccFixture(e.t, e.root), "--overwrite") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t)
			tc.run(e)
			if m := permOf(t, e.dataDir(tc.dir)); m != 0o700 {
				t.Errorf("%s/ was created with mode %v", tc.dir, m)
			}
		})
	}

	// mcp copy and rename need a config dir that exists already, so they never create
	// the directory; it stays private.
	t.Run("join, mcp copy and rename", func(t *testing.T) {
		e := setup(t)
		e.run(nil, "group", "create", "claude/team")
		e.run(nil, "sync")
		writeFile(t, filepath.Join(e.configDir("claude", "work"), "history.jsonl"), "{}\n")
		e.run(nil, "edit", "claude/work", "--group", "team", "--yes")
		if m := permOf(t, e.dataDir("set-aside")); m != 0o700 {
			t.Errorf("set-aside/ was created with mode %v", m)
		}
		writeFile(t, filepath.Join(e.configDir("claude", "other"), ".claude.json"), `{"mcpServers":{"s":{"command":"x"}}}`)
		e.run(nil, "mcp", "copy", "claude/other", "claude/work", "--overwrite")
		e.run(nil, "rename", "claude/work", "claude-two", "--force")
		for _, d := range []string{"profiles", "set-aside", "groups"} {
			if m := permOf(t, e.dataDir(d)); m != 0o700 {
				t.Errorf("%s/ after mcp copy and rename: %v", d, m)
			}
		}
	})
}

// Scenarios 2 to 4, SC-005: sync closes open directories once and leaves everything
// below them alone.
func TestPrivateDirsTightened(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "claude")
	e.run(nil, "group", "create", "claude/team")
	e.run(nil, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content")
	e.run(nil, "sync")
	writeFile(t, filepath.Join(e.configDir("claude", "work"), "history.jsonl"), "{}\n")
	e.run(nil, "edit", "claude/work", "--group", "team", "--yes")
	e.run(nil, "sync")
	dirs := []string{"profiles", "groups", "set-aside"}
	lines := map[string]string{}
	for _, d := range dirs {
		if err := os.Chmod(e.dataDir(d), 0o755); err != nil {
			t.Fatal(err)
		}
		lines[d] = "private-dir " + e.dataDir(d) + ": access for group and others removed (0755 -> 0700)"
	}
	below := func() map[string]string {
		out := map[string]string{}
		for _, d := range dirs {
			for rel, state := range treeState(t, e.dataDir(d)) {
				if rel != "." {
					out[d+"/"+rel] = state
				}
			}
		}
		return out
	}
	before := below()

	dry := e.run(nil, "sync", "--dry-run")
	if !strings.Contains(dry, "(dry-run) changes listed above") || permOf(t, e.dataDir("profiles")) != 0o755 {
		t.Errorf("dry run:\n%s", dry)
	}
	stdout, _, err := e.tryRunSplit(nil, "sync", "--json", "--dry-run")
	var r struct {
		Changed     bool `json:"changed"`
		PrivateDirs []struct {
			Path string `json:"path"`
			Old  string `json:"old_mode"`
			New  string `json:"new_mode"`
		} `json:"private_dirs"`
	}
	if err != nil || json.Unmarshal([]byte(stdout), &r) != nil || !r.Changed || len(r.PrivateDirs) != 3 ||
		r.PrivateDirs[0].Path != e.dataDir("profiles") || r.PrivateDirs[0].Old != "0755" || r.PrivateDirs[0].New != "0700" {
		t.Errorf("--json: %+v %v\n%s", r, err, stdout)
	}
	out := e.run(nil, "sync")
	for d, line := range lines {
		if strings.Count(dry, line) != 1 || strings.Count(out, line) != 1 {
			t.Errorf("want %q once in the dry run and the real run:\n%s\n%s", line, dry, out)
		}
		if m := permOf(t, e.dataDir(d)); m != 0o700 {
			t.Errorf("%s: mode %v", d, m)
		}
	}
	assertTreeUnchanged(t, "below the private directories", before, below())
	if out := e.run(nil, "sync"); !strings.Contains(out, "0 changes") || strings.Contains(out, "private-dir") {
		t.Errorf("a second sync:\n%s", out)
	}
	if stdout, _, _ := e.tryRunSplit(nil, "sync", "--json"); strings.Contains(stdout, "private_dirs") {
		t.Errorf("private_dirs is left out when empty:\n%s", stdout)
	}
}

// Edge case: one of the directories is itself a link.
func TestPrivateDirsLinked(t *testing.T) {
	e := newEnv(t)
	elsewhere := t.TempDir()
	if err := os.Chmod(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(e.dataDir(""), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, e.dataDir("profiles")); err != nil {
		t.Fatal(err)
	}
	e.run(nil, "add", "claude/work", "--auth-kind", "oauth-login")
	for range 2 {
		out := e.run(nil, "sync")
		if strings.Count(out, "aprofile: note: private-dir "+e.dataDir("profiles")+": is a link; the mode of its target was left alone") != 1 {
			t.Errorf("want the note:\n%s", out)
		}
	}
	if m := permOf(t, elsewhere); m != 0o755 {
		t.Errorf("the target's mode changed to %v", m)
	}
}

// FR-016 for the commands that rarely come first: joining a group before any sync,
// and a sync that recreates a deleted store.
func TestPrivateDirsCreatedByJoinAndStoreRecreation(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "claude")
	e.run(nil, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content")
	e.run(nil, "group", "create", "claude/team")
	e.run(nil, "edit", "claude/work", "--group", "team", "--yes")
	if m := permOf(t, e.dataDir("profiles")); m != 0o700 {
		t.Errorf("profiles/ created by edit --group: %v", m)
	}
	if err := os.RemoveAll(e.dataDir("groups")); err != nil {
		t.Fatal(err)
	}
	e.run(nil, "sync")
	if m := permOf(t, e.dataDir("groups")); m != 0o700 {
		t.Errorf("groups/ recreated by sync: %v", m)
	}
}
