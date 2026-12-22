package integration

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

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
