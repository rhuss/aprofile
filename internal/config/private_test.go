package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Spec 010 data-model.md "Private directory".

func privatePaths(t *testing.T) *Paths {
	t.Helper()
	return &Paths{DataDir: filepath.Join(t.TempDir(), "share", "aprofile")}
}

func modeOf(t *testing.T, path string) fs.FileMode {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode()
}

func mkdirMode(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// The three directories are the parents of what they hold.
func TestPrivateDirsHoldEverything(t *testing.T) {
	p := privatePaths(t)
	for path, parent := range map[string]string{
		p.ProfileConfigDir("h", "n"): p.ProfilesDir(),
		p.GroupStoreDir("h", "g"):    p.GroupsDir(),
		p.SetAsideDir("h", "n"):      p.SetAsidesDir(),
	} {
		if filepath.Dir(filepath.Dir(path)) != parent {
			t.Errorf("%s does not lie in %s", path, parent)
		}
	}
	if len(p.PrivateDirs()) != 3 {
		t.Errorf("got %v", p.PrivateDirs())
	}
}

func TestEnsurePrivateDir(t *testing.T) {
	p := privatePaths(t)
	for range 2 {
		if err := EnsurePrivateDir(p.ProfilesDir()); err != nil {
			t.Fatal(err)
		}
	}
	if m := modeOf(t, p.ProfilesDir()); m.Perm() != 0o700 {
		t.Errorf("mode %v", m)
	}
	// Missing directories above it get their usual mode.
	want := t.TempDir()
	if err := os.MkdirAll(filepath.Join(want, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if m := modeOf(t, p.DataDir); m != modeOf(t, filepath.Join(want, "x")) {
		t.Errorf("data dir mode %v", m)
	}
	// An existing directory, or a link, is never changed.
	mkdirMode(t, p.GroupsDir(), 0o755)
	target := t.TempDir()
	mkdirMode(t, target, 0o755)
	if err := os.Symlink(target, p.SetAsidesDir()); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{p.GroupsDir(), p.SetAsidesDir()} {
		if err := EnsurePrivateDir(d); err != nil {
			t.Error(err)
		}
	}
	if modeOf(t, p.GroupsDir()).Perm() != 0o755 || modeOf(t, target).Perm() != 0o755 {
		t.Error("an existing directory was changed")
	}
}

func TestTightenPrivateDirs(t *testing.T) {
	for _, tc := range []struct {
		name      string
		old, want fs.FileMode
		changed   bool
	}{
		{"open", 0o755, 0o700, true},
		{"group only", 0o750, 0o700, true},
		{"no permission is added", 0o505, 0o500, true},
		{"special bits are kept", 0o755 | fs.ModeSticky, 0o700 | fs.ModeSticky, true},
		{"closed", 0o700, 0o700, false},
		{"closed and narrower", 0o500, 0o500, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := privatePaths(t)
			dir := p.ProfilesDir()
			mkdirMode(t, dir, 0o755)
			mkdirMode(t, filepath.Join(dir, "claude"), 0o755)
			if err := os.Chmod(dir, tc.old); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
			for _, dry := range []bool{true, false, false} {
				got := p.TightenPrivateDirs(dry)
				open := modeOf(t, dir)&0o077 != 0
				switch {
				case tc.changed && len(got) == 1:
					r := got[0]
					if r.Path != dir || r.OldMode != tc.old || r.NewMode != tc.want || r.Err != nil || r.Linked || open != dry {
						t.Errorf("dry run %v: %+v, open %v", dry, r, open)
					}
				case len(got) != 0 || (tc.changed && open):
					t.Errorf("dry run %v: %+v, open %v", dry, got, open)
				}
				if !dry {
					tc.changed = false // the second run has nothing to do
				}
			}
			if m := modeOf(t, dir); m&^fs.ModeDir != tc.want {
				t.Errorf("mode %v, want %v", m, tc.want)
			}
			if m := modeOf(t, filepath.Join(dir, "claude")); tc.want&0o100 != 0 && m.Perm() != 0o755 {
				t.Errorf("a directory below was changed: %v", m)
			}
		})
	}
}

func TestTightenPrivateDirsMissingAndLinked(t *testing.T) {
	p := privatePaths(t)
	if got := p.TightenPrivateDirs(false); len(got) != 0 {
		t.Errorf("missing directories: %+v", got)
	}
	target := t.TempDir()
	mkdirMode(t, target, 0o755)
	mkdirMode(t, p.DataDir, 0o755)
	if err := os.Symlink(target, p.GroupsDir()); err != nil {
		t.Fatal(err)
	}
	got := p.TightenPrivateDirs(false)
	if len(got) != 1 || !got[0].Linked || got[0].Err != nil || modeOf(t, target).Perm() != 0o755 {
		t.Errorf("a linked directory is left alone: %+v", got)
	}
}

// A change that fails, or that the file system ignores, is a failure and never a
// change.
func TestTightenPrivateDirsFailures(t *testing.T) {
	t.Cleanup(func() { chmod = os.Chmod })
	p := privatePaths(t)
	mkdirMode(t, p.ProfilesDir(), 0o755)
	for name, fake := range map[string]func(string, fs.FileMode) error{
		"ignored": func(string, fs.FileMode) error { return nil },
		"refused": func(string, fs.FileMode) error { return fs.ErrPermission },
	} {
		chmod = fake
		got := p.TightenPrivateDirs(false)
		if len(got) != 1 || got[0].Err == nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestOctal(t *testing.T) {
	for m, want := range map[fs.FileMode]string{0o755: "0755", 0o700 | fs.ModeSticky: "1700", 0o750 | fs.ModeSetgid: "2750", 0: "0000"} {
		if got := Octal(m); got != want {
			t.Errorf("Octal(%v) = %s, want %s", m, got, want)
		}
	}
}
