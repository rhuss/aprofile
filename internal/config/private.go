package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Private directories (spec 010): the directories in aprofile's data dir that hold
// all profile config dirs, all history group stores and all set-aside history. Their
// owner-only mode keeps other local users out of everything below them, so the modes
// below stay as they are.

// otherAccess are the permission bits of group and others.
const otherAccess fs.FileMode = 0o077

// chmod is os.Chmod; tests replace it to simulate a file system without permissions.
var chmod = os.Chmod

// ProfilesDir holds every profile config dir (ProfileConfigDir).
func (p *Paths) ProfilesDir() string { return filepath.Join(p.DataDir, "profiles") }

// GroupsDir holds every history group store (GroupStoreDir).
func (p *Paths) GroupsDir() string { return filepath.Join(p.DataDir, "groups") }

// SetAsidesDir holds the set-aside history of every profile (SetAsideDir).
func (p *Paths) SetAsidesDir() string { return filepath.Join(p.DataDir, "set-aside") }

// PrivateDirs lists the private directories.
func (p *Paths) PrivateDirs() []string {
	return []string{p.ProfilesDir(), p.GroupsDir(), p.SetAsidesDir()}
}

// EnsurePrivateDir creates a private directory for its owner only, before the first
// write below it; missing directories above it get the usual mode. Whatever exists at
// path already is left as it is (sync tightens it, TightenPrivateDirs).
func EnsurePrivateDir(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create %s: %w", path, err)
	}
	return nil
}

// PrivateDirResult is what TightenPrivateDirs found or did for one directory.
type PrivateDirResult struct {
	Path string
	// OldMode and NewMode are the mode before and after, special bits included.
	OldMode, NewMode fs.FileMode
	// Linked is true for a directory that is itself a link: the mode of its target is
	// left alone.
	Linked bool
	// Err says why group or others still have access.
	Err error
}

// Octal renders a mode with its special bits as chmod takes it, for example 0755.
func Octal(m fs.FileMode) string {
	n := uint32(m.Perm())
	for bit, v := range map[fs.FileMode]uint32{fs.ModeSetuid: 0o4000, fs.ModeSetgid: 0o2000, fs.ModeSticky: 0o1000} {
		if m&bit != 0 {
			n |= v
		}
	}
	return fmt.Sprintf("%04o", n)
}

// TightenPrivateDirs removes the access of group and others from the existing
// private directories (FR-017). It never adds a permission, keeps every other bit and
// touches nothing below them. The mode is read again afterwards: one that is still
// open is an error, never a change. A dry run only says what would change. A
// directory that is missing or closed already gives no result.
func (p *Paths) TightenPrivateDirs(dryRun bool) []PrivateDirResult {
	const modeBits = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky
	var out []PrivateDirResult
	for _, path := range p.PrivateDirs() {
		fi, err := os.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			out = append(out, PrivateDirResult{Path: path, Err: err})
			continue
		case fi.Mode()&fs.ModeSymlink != 0:
			out = append(out, PrivateDirResult{Path: path, Linked: true})
			continue
		case !fi.IsDir() || fi.Mode()&otherAccess == 0:
			continue
		}
		r := PrivateDirResult{Path: path, OldMode: fi.Mode() & modeBits}
		r.NewMode = r.OldMode &^ otherAccess
		if !dryRun {
			if r.Err = chmod(path, r.NewMode); r.Err == nil {
				if fi, r.Err = os.Lstat(path); r.Err == nil && fi.Mode()&otherAccess != 0 {
					r.NewMode = fi.Mode() & modeBits
					r.Err = fmt.Errorf("group or others still have access (mode %s); the file system may not keep permissions", Octal(r.NewMode))
				}
			}
		}
		out = append(out, r)
	}
	return out
}
