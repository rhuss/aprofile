package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
)

func mustWrite(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

// A cc-deck config dir links shared entries to the default setup, so an entry (or
// something inside it) may be a symlink to a directory. The copy follows it and
// writes real files.
func TestCopyFollowsSymlinkedDirectories(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	mustWrite(t, filepath.Join(real, "a.txt"), "A\n", 0o644)
	other := filepath.Join(root, "other")
	mustWrite(t, filepath.Join(other, "b.txt"), "B\n", 0o644)
	if err := os.Symlink(other, filepath.Join(real, "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(real, "dangling")); err != nil {
		t.Fatal(err)
	}
	// A cycle back to the tree root must not recurse forever.
	if err := os.Symlink(real, filepath.Join(real, "loop")); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "entry")
	if err := os.Symlink(real, src); err != nil {
		t.Fatal(err)
	}

	var warnings []string
	c := copier{warn: func(s string) { warnings = append(warnings, s) }}
	dst := filepath.Join(root, "dst", "entry")
	if err := c.copy(src, dst); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if fi, err := os.Lstat(dst); err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		t.Fatalf("dst should be a real directory: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(b) != "A\n" {
		t.Errorf("a.txt = %q", b)
	}
	if fi, err := os.Lstat(filepath.Join(dst, "linked")); err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		t.Errorf("linked dir should be copied as a real dir: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "linked", "b.txt")); string(b) != "B\n" {
		t.Errorf("linked/b.txt = %q", b)
	}
	if _, err := os.Lstat(filepath.Join(dst, "dangling")); !os.IsNotExist(err) {
		t.Errorf("dangling link should be skipped")
	}
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "dangling") || !strings.Contains(joined, "loop") {
		t.Errorf("dangling link and cycle should be reported: %v", warnings)
	}
}

func TestCopyPrivateWritesAtomically0600(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src", "creds")
	mustWrite(t, filepath.Join(src, "token.json"), "T\n", 0o644)
	dst := filepath.Join(root, "dst", "creds")
	// An existing dst file that is a symlink must be replaced, never written through.
	target := filepath.Join(root, "outside.json")
	mustWrite(t, target, "OUTSIDE\n", 0o644)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dst, "token.json")); err != nil {
		t.Fatal(err)
	}

	c := copier{private: true, warn: func(string) {}}
	if err := c.copy(src, dst); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(filepath.Join(dst, "token.json"))
	if err != nil || fi.Mode()&os.ModeSymlink != 0 || fi.Mode().Perm() != 0o600 {
		t.Fatalf("token.json should be a real 0600 file: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(target); string(b) != "OUTSIDE\n" {
		t.Errorf("copy wrote through a symlink")
	}
	if di, _ := os.Stat(dst); di.Mode().Perm() != 0o700 {
		t.Errorf("private dir mode = %v, want 0700", di.Mode().Perm())
	}
	// Single-file copy onto a symlinked dst replaces the link, not its target.
	single := filepath.Join(root, "single.json")
	if err := os.Symlink(target, single); err != nil {
		t.Fatal(err)
	}
	if err := c.copy(filepath.Join(src, "token.json"), single); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(single); err != nil || fi.Mode()&os.ModeSymlink != 0 || fi.Mode().Perm() != 0o600 {
		t.Errorf("single dst should be a real 0600 file: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(target); string(b) != "OUTSIDE\n" {
		t.Errorf("single-file copy wrote through a symlink")
	}
	entries, _ := os.ReadDir(dst)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".aprofile-tmp-") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

// Spec 010 FR-002: a parent of the target became a link after the profile was
// checked. The copier (file and directory) and the mixed file write refuse, and the
// link target keeps its content.
func TestImportWritersRefuseLinkedParent(t *testing.T) {
	src, root, target := t.TempDir(), t.TempDir(), t.TempDir()
	mustWrite(t, filepath.Join(src, "file"), "new", 0o644)
	mustWrite(t, filepath.Join(src, "dir", "file"), "new", 0o644)
	mustWrite(t, filepath.Join(target, "dir", "keep"), "keep", 0o644)
	mustWrite(t, filepath.Join(target, "file"), "keep", 0o644)
	if err := os.Symlink(target, filepath.Join(root, "p")); err != nil {
		t.Fatal(err)
	}
	act := &Action{}
	for name, err := range map[string]error{
		"file":         plainCopier(root, act).copy(filepath.Join(src, "file"), filepath.Join(root, "p", "file")),
		"directory":    plainCopier(root, act).copy(filepath.Join(src, "dir"), filepath.Join(root, "p", "dir")),
		"private file": privateCopier(root, act).copy(filepath.Join(src, "file"), filepath.Join(root, "p", "file")),
		"mixed file":   (&mixedWrite{root: root, dst: filepath.Join(root, "p", "file"), data: []byte("new")}).write(nil, act),
	} {
		if err == nil || !strings.Contains(err.Error(), "p became a link; nothing is written through it") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	for _, f := range []string{filepath.Join("dir", "keep"), "file"} {
		if b, err := os.ReadFile(filepath.Join(target, f)); err != nil || string(b) != "keep" {
			t.Errorf("%s = %q, %v", f, b, err)
		}
	}
	if entries, _ := os.ReadDir(target); len(entries) != 2 {
		t.Errorf("target entries: %v", entries)
	}
}

// The writers of one import get the config dir as their root: a directory that became
// a link after the profile was checked is refused by each of them (spec 010 FR-002).
func TestApplyConfigRefusesLinkedParent(t *testing.T) {
	for name, tc := range map[string]struct {
		rule   string
		exists bool
		opts   Options
	}{
		"owned":                 {"layer: owned", false, Options{}},
		"credentials, new":      {"layer: credentials", false, Options{}},
		"credentials, replaced": {"layer: credentials", true, Options{OverwriteCredentials: true}},
		"mixed":                 {"layer: mixed, keys: { a: owned }", false, Options{}},
	} {
		t.Run(name, func(t *testing.T) {
			set := harness.LoadFromBytes(map[string][]byte{"nest.yaml": []byte(`name: nest
binary: nest
wrapper_prefix: nest
config_env: { NEST_HOME: "." }
default_config_location: "~/.nest"
classification:
  - { entry: "conf/f.json", ` + tc.rule + ` }
`)})
			def, ok := set.Get("nest")
			if !ok {
				t.Fatal(set.Errors())
			}
			src, dest, target := t.TempDir(), t.TempDir(), t.TempDir()
			mustWrite(t, filepath.Join(src, "conf", "f.json"), `{"a":1}`, 0o600)
			if err := os.Symlink(target, filepath.Join(dest, "conf")); err != nil {
				t.Fatal(err)
			}
			err := applyConfig(def, src, dest, tc.exists, profile.ShareContent, tc.opts, &backup{}, &Action{})
			if err == nil || !strings.Contains(err.Error(), "conf became a link; nothing is written through it") {
				t.Errorf("got %v", err)
			}
			if entries, _ := os.ReadDir(target); len(entries) != 0 {
				t.Errorf("written through the link: %v", entries)
			}
		})
	}
}
