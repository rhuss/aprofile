package layer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/testutil"
)

// R2-24: ProjectedContent gives a file exactly the content the real preparation
// writes, by applyStep's own rule: Data for a file step (an empty file when Data
// is nil, never the Source's content), the source tree's file for a directory
// copy, and nothing for a file copyDir recreates as a link.
func TestProjectedContentMatchesApply(t *testing.T) {
	h := testutil.HermeticHome(t)
	src := filepath.Join(h.Root, "default")
	testutil.WriteFile(t, filepath.Join(src, "seed.json"), `{"from":"source"}`)
	testutil.WriteFile(t, filepath.Join(src, "tree", "a.json"), `{"a":1}`)
	testutil.WriteFile(t, filepath.Join(src, "tree", "sub", "b.toml"), "b = 2\n")
	testutil.WriteFile(t, filepath.Join(src, "elsewhere.json"), `{"linked":true}`)
	if err := os.Symlink(filepath.Join(src, "elsewhere.json"), filepath.Join(src, "tree", "link.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(src, "tree", "sub"), filepath.Join(src, "tree", "linkdir")); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(h.Root, "profile")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	steps := []layer.Step{
		{Kind: layer.StepCopyOnce, Entry: "settings.json", Path: filepath.Join(dst, "settings.json"), Data: []byte(`{"model":"x"}`)},
		// Data nil with a Source: applyStep writes an empty file, it never reads Source.
		{Kind: layer.StepSeedMixed, Entry: "mixed.json", Path: filepath.Join(dst, "mixed.json"), Source: filepath.Join(src, "seed.json")},
		{Kind: layer.StepCreate, Entry: "created.toml", Path: filepath.Join(dst, "created.toml"), Data: []byte("k = 1\n")},
		{Kind: layer.StepCopyOnce, Entry: "tree", Path: filepath.Join(dst, "tree"), Source: filepath.Join(src, "tree"), IsDir: true},
		{Kind: layer.StepMkdir, Entry: "made", Path: filepath.Join(dst, "made")},
	}
	var changes []layer.Change
	for _, s := range steps {
		changes = append(changes, layer.Change{Action: string(s.Kind), Path: s.Path, Step: s})
	}
	if _, _, err := layer.Apply(steps, layer.ApplyOptions{Root: dst}); err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{"settings.json", "mixed.json", "created.toml", "tree/a.json", "tree/sub/b.toml",
		"tree/link.json", "tree/linkdir/b.toml", "tree/missing.json", "tree", "made", "absent.json"} {
		got, ok := layer.ProjectedContent(changes, rel)
		path := filepath.Join(dst, filepath.FromSlash(rel))
		real := regularThroughNoLink(dst, rel)
		switch {
		case real && !ok:
			t.Errorf("%s: the preparation writes it, but it is not projected", rel)
		case !real && ok:
			t.Errorf("%s: projected %q, but the preparation writes no regular file there", rel, got)
		case real && string(got) != readFile(t, path):
			t.Errorf("%s: projected %q, the preparation wrote %q", rel, got, readFile(t, path))
		}
	}
	if got, ok := layer.ProjectedContent(changes, "mixed.json"); !ok || len(got) != 0 {
		t.Errorf("mixed.json: projected %q (ok %v), want the empty file applyStep writes", got, ok)
	}
	// A dry run's skipped step creates nothing.
	skipped := []layer.Change{{Action: "needs-confirm", Path: steps[0].Path, Step: steps[0]}}
	if _, ok := layer.ProjectedContent(skipped, "settings.json"); ok {
		t.Error("a skipped step is projected")
	}
}

// regularThroughNoLink reports whether rel below root is a regular file reached
// through no link.
func regularThroughNoLink(root, rel string) bool {
	cur := root
	for _, seg := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, seg)
		fi, err := os.Lstat(cur)
		if err != nil || fi.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	fi, err := os.Lstat(cur)
	return err == nil && fi.Mode().IsRegular()
}
