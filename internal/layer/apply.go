package layer

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/rhuss/aprofile/internal/config"
)

// ApplyOptions controls how a change plan is executed.
type ApplyOptions struct {
	// Root is the profile config dir the plan is for. Right before each step (and its
	// backup) the step's paths below Root are checked again: a directory above them
	// that has become a link fails the step (spec 010 FR-002). A plan that changes
	// anything needs it.
	Root string
	// DryRun lists what would happen and writes nothing.
	DryRun bool
	// Safe skips every step that replaces profile data (Confirm steps); sync runs
	// in safe mode (FR-017a, research R9).
	Safe bool
	// Yes confirms the Confirm steps; without it they are skipped. Callers ask the
	// user (or require --yes) before setting it.
	Yes bool
	// Backup copies the given paths to a backup location and returns it. It is
	// required for every Confirm step that is applied: profile data is never
	// replaced without a backup (SC-007).
	Backup func(paths []string) (string, error)
	// SetAsideManifest records one set-aside item (spec 003). Apply calls it before
	// the item is moved, so the manifest never misses an item that was moved.
	SetAsideManifest func(item SetAsideItem) error

	// backedUp is the state (entryState) of the entry a Confirm step replaces, taken
	// before its backup: the entry is deleted only while it still has it.
	backedUp string
}

// Apply executes a plan in order. It returns the steps it applied (report steps
// included, as no-ops) and the Confirm steps it skipped. It never deletes a link
// target: links are removed with os.Remove on the link itself, and a real entry is
// only removed by a confirmed replace-with-link after its backup. Applying the same
// plan's result again yields no further changes (idempotent).
//
// A step that fails stops the plan, and the returned steps are the ones that
// changed something. A step whose change took effect and whose cleanup failed
// afterwards (a directory replace that swapped the new copy in but could not
// remove the old one) counts as applied: its error is returned once the rest of
// the plan has run, as a CleanupError, so a caller still accounts for the change.
func Apply(steps []Step, opts ApplyOptions) (applied, skipped []Step, err error) {
	if opts.Root == "" && !opts.DryRun {
		for _, s := range steps {
			if s.Mutating() {
				return nil, nil, fmt.Errorf("%s %s: no config dir given to check the path against (a bug in aprofile)", s.Kind, s.Path)
			}
		}
	}
	var leftovers []error
	for _, s := range steps {
		if s.Confirm && (opts.Safe || !opts.Yes) {
			skipped = append(skipped, s)
			continue
		}
		if opts.DryRun || s.Kind == StepReport {
			applied = append(applied, s)
			continue
		}
		if err := s.checkPaths(opts.Root); err != nil {
			return applied, skipped, errors.Join(append(leftovers, err)...)
		}
		if s.Confirm {
			if opts.Backup == nil {
				return applied, skipped, fmt.Errorf("%s %s: refusing to replace profile data without a backup", s.Kind, s.Path)
			}
			opts.backedUp = entryState(s.Path)
			dir, err := opts.Backup([]string{s.Path})
			if err != nil {
				return applied, skipped, fmt.Errorf("back up %s: %w", s.Path, err)
			}
			s.Backup = dir
			// The backup can take a while: check again right before the write.
			if err := s.checkPaths(opts.Root); err != nil {
				return applied, skipped, errors.Join(append(leftovers, err)...)
			}
		}
		if err := applyStep(&s, opts); err != nil {
			if s.Backup != "" {
				err = fmt.Errorf("%w (the data was backed up to %s)", err, s.Backup)
			}
			var ce *swapCleanupError
			if errors.As(err, &ce) {
				applied = append(applied, s)
				leftovers = append(leftovers, fmt.Errorf("%s %s: %w", s.Kind, s.Path, err))
				continue
			}
			err = fmt.Errorf("%w; the steps before it were applied; re-run the command to finish (the plan is computed from the current state)", err)
			return applied, skipped, errors.Join(append(leftovers, err)...)
		}
		applied = append(applied, s)
	}
	if len(leftovers) > 0 {
		return applied, skipped, &CleanupError{err: errors.Join(leftovers...)}
	}
	return applied, skipped, nil
}

// CleanupError is Apply's error for a plan that was applied completely while an old
// copy, renamed aside, could not be removed.
type CleanupError struct{ err error }

func (e *CleanupError) Error() string { return e.err.Error() }
func (e *CleanupError) Unwrap() error { return e.err }

// checkPaths is CheckPath for every path of the step.
func (s Step) checkPaths(root string) error {
	if !s.Mutating() {
		return nil
	}
	for _, path := range []string{s.Path, s.Dest, s.Fallback} {
		if err := CheckPath(root, path); err != nil {
			return err
		}
	}
	return nil
}

// swapCleanupError is replaceBackedUp's error after the swap: the new copy or link is
// in place, and only the old copy, renamed aside, could not be removed.
type swapCleanupError struct {
	old string
	err error
}

func (e *swapCleanupError) Error() string {
	return fmt.Sprintf("the new entry is in place, but the old copy %s could not be removed (%v); delete it by hand", e.old, e.err)
}

func (e *swapCleanupError) Unwrap() error { return e.err }

func applyStep(s *Step, opts ApplyOptions) error {
	if s.Confirm && s.Data != nil && entryState(s.Path) != opts.backedUp {
		return changedError(s.Path) // a write during the backup, in neither copy
	}
	switch s.Kind {
	case StepMkdir:
		if err := os.MkdirAll(s.Path, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", s.Path, err)
		}
	case StepLink:
		if cur := inspect(s.Path); cur.exists {
			if !cur.link {
				return fmt.Errorf("link %s: a real entry exists; it is never replaced without confirmation", s.Path)
			}
			if err := os.Remove(s.Path); err != nil { // the stale link only
				return fmt.Errorf("remove stale link %s: %w", s.Path, err)
			}
		}
		return symlink(s.Source, s.Path)
	case StepUnlink, StepRemoveHook:
		if s.Kind == StepRemoveHook && s.Data != nil {
			return writeData(s.Path, s.Data, s.Mode)
		}
		cur := inspect(s.Path)
		if !cur.exists {
			return nil
		}
		if !cur.link {
			return fmt.Errorf("unlink %s: not a link; real entries are never removed here", s.Path)
		}
		if err := os.Remove(s.Path); err != nil {
			return fmt.Errorf("remove link %s: %w", s.Path, err)
		}
	case StepCopyOnce, StepCreate, StepSeedMixed:
		if PathExists(s.Path) {
			return fmt.Errorf("%s %s: the entry already exists", s.Kind, s.Path)
		}
		if s.copiesDir() {
			return copyDirAtomic(s.Source, s.Path)
		}
		return writeData(s.Path, s.Data, s.Mode)
	case StepReplaceWithLink:
		if cur := inspect(s.Path); cur.exists {
			var err error
			switch {
			case cur.link:
				err = os.Remove(s.Path)
			case !s.Confirm:
				err = os.Remove(s.Path) // an empty directory only; fails otherwise
			default:
				return replaceBackedUp(s.Path, opts.backedUp, func() error { return symlink(s.Source, s.Path) })
			}
			if err != nil {
				return fmt.Errorf("replace %s: %w", s.Path, err)
			}
		}
		return symlink(s.Source, s.Path)
	case StepFixLink:
		cur := inspect(s.Path)
		if !cur.link {
			return nil
		}
		if err := os.Remove(s.Path); err != nil { // removes the link, never its target
			return fmt.Errorf("remove leaking link %s: %w", s.Path, err)
		}
		if s.IsDir {
			return os.MkdirAll(s.Path, 0o755)
		}
		return os.WriteFile(s.Path, []byte{}, 0o600)
	case StepMergeSettings, StepReplaceSettings:
		if s.Data == nil && s.IsDir && s.Source != "" {
			return replaceDirAtomic(s.Source, s.Path, opts.backedUp)
		}
		return writeData(s.Path, s.Data, s.Mode)
	case StepPlaceHook:
		if s.Data != nil {
			return writeData(s.Path, s.Data, s.Mode)
		}
		if cur := inspect(s.Path); cur.exists {
			if !cur.link {
				return fmt.Errorf("place hook %s: a real file exists; it is never replaced", s.Path)
			}
			if err := os.Remove(s.Path); err != nil {
				return err
			}
		}
		return symlink(s.Source, s.Path)
	case StepMoveToStore:
		sfi, err := os.Lstat(s.Path)
		if os.IsNotExist(err) {
			return nil // already moved
		}
		if dfi, derr := os.Lstat(s.Dest); err == nil && derr == nil && os.SameFile(sfi, dfi) && DistinctDirs(s.Path, s.Dest) {
			// An interrupted earlier move left a hard link in the store: removing the
			// profile's name completes it.
			return os.Remove(s.Path)
		}
		err = moveNoOverwrite(s.Path, s.Dest)
		if err == nil {
			return nil
		}
		if !os.IsExist(err) || s.Fallback == "" {
			return fmt.Errorf("move %s into the store: %w", s.Path, err)
		}
		// The store file appeared after planning (a running member wrote it): it is
		// never overwritten; the profile's file is set aside instead (FR-014).
		if err := recordSetAside(opts, s.Entry, ReasonExistsInStore); err != nil {
			return err
		}
		if err := moveNoOverwrite(s.Path, s.Fallback); err != nil {
			return fmt.Errorf("set aside %s: %w", s.Path, err)
		}
		// Report what happened: the applied step is the set-aside.
		s.Kind, s.Dest, s.Reason = StepSetAside, s.Fallback, ReasonExistsInStore
		s.Note = "exists in store: the store file appeared after planning and is never overwritten"
	case StepSetAside:
		if _, err := os.Lstat(s.Path); os.IsNotExist(err) {
			return nil // already set aside
		}
		if err := recordSetAside(opts, s.Entry, s.Reason); err != nil {
			return err
		}
		if err := moveTree(s.Path, s.Dest); err != nil {
			return fmt.Errorf("set aside %s: %w", s.Path, err)
		}
	case StepRemoveEmptyDir:
		return removeEmptyTree(s.Path)
	case StepLinkHistory:
		// Only creates the link; store directories come from separate mkdir steps.
		if cur := inspect(s.Path); cur.exists {
			if cur.link && samePath(cur.target, s.Source) {
				return nil
			}
			return fmt.Errorf("link history %s: an entry exists; it is never replaced here", s.Path)
		}
		return symlink(s.Source, s.Path)
	case StepRelinkHistory:
		cur := inspect(s.Path)
		if cur.exists && !cur.link {
			return fmt.Errorf("relink history %s: not a link; real entries are never removed here", s.Path)
		}
		if cur.link {
			if samePath(cur.target, s.Source) {
				return nil
			}
			if err := os.Remove(s.Path); err != nil { // the link only, never its target
				return fmt.Errorf("remove link %s: %w", s.Path, err)
			}
		}
		return symlink(s.Source, s.Path)
	default:
		return fmt.Errorf("unknown step kind %q", s.Kind)
	}
	return nil
}

func symlink(target, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.Symlink(target, path); err != nil {
		return fmt.Errorf("symlink %s -> %s: %w", path, target, err)
	}
	return nil
}

// creates reports whether the step creates its entry (copy-once, create,
// seed-mixed); applyStep materializes it by copiesDir or by writing Data.
func (s Step) creates() bool {
	return s.Kind == StepCopyOnce || s.Kind == StepCreate || s.Kind == StepSeedMixed
}

// copiesDir reports whether applyStep materializes a creating step by copying the
// Source directory tree (copyDirAtomic) instead of writing Data to the entry.
func (s Step) copiesDir() bool { return s.Data == nil && s.IsDir && s.Source != "" }

// ProjectedContent returns the content the profile-relative file rel has once
// the creating steps among changes are applied, by the rule applyStep
// materializes them with, and ok=false when no applied change creates rel. A
// step that copies a directory (copiesDir) gives a file below its entry the
// content of the same file in the source tree, as copyDir copies it; copyDir
// recreates a link as a link, so a file reached through a link in that tree is
// not projected. Any other creating step gives its own entry its Data, an empty
// file when Data is nil (writeData). sync --dry-run passes it to the launch
// planner and the wrapper renderer, so the preview plans against what the real
// preparation writes (spec 004 FR-021).
func ProjectedContent(changes []Change, rel string) ([]byte, bool) {
	rel = filepath.ToSlash(rel)
	for _, c := range changes {
		s := c.Step
		if !c.Mutating() || !s.creates() {
			continue
		}
		entry := filepath.ToSlash(s.Entry)
		if s.copiesDir() {
			if sub, below := strings.CutPrefix(rel, entry+"/"); below {
				return treeFileContent(s.Source, sub)
			}
			continue
		}
		if entry == rel {
			if s.Data == nil {
				return []byte{}, true
			}
			return s.Data, true
		}
	}
	return nil, false
}

// treeFileContent returns the content copyDir gives the file at the slash-separated
// path rel below src: the file's own content, or ok=false when it is missing, is
// not a regular file, or src or a path segment below it is a link (copyDir
// recreates it as a link).
func treeFileContent(src, rel string) ([]byte, bool) {
	cur := src
	for _, seg := range append([]string{""}, strings.Split(rel, "/")...) {
		if seg != "" {
			cur = filepath.Join(cur, seg)
		}
		fi, err := os.Lstat(cur)
		if err != nil || fi.Mode()&os.ModeSymlink != 0 {
			return nil, false
		}
	}
	if fi, err := os.Stat(cur); err != nil || !fi.Mode().IsRegular() {
		return nil, false
	}
	data, err := os.ReadFile(cur)
	if err != nil {
		return nil, false
	}
	return data, true
}

// writeData writes a step's content atomically. An existing file keeps its mode;
// a new file gets the step's mode, or 0o644.
func writeData(path string, data []byte, want os.FileMode) error {
	mode := os.FileMode(0o644)
	if want != 0 {
		mode = want
	}
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if data == nil {
		data = []byte{}
	}
	return config.WriteFileAtomic(path, data, mode)
}

// copyDirAtomic copies a directory tree into a temporary sibling and renames it
// into place, so an interrupted copy never leaves a partial directory that a later
// plan would take for the profile's own complete copy.
func copyDirAtomic(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".aprofile-tmp-")
	if err != nil {
		return err
	}
	if err := os.Remove(tmp); err != nil { // copyDir creates it with the source mode
		return err
	}
	if err := copyDir(src, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	return nil
}

// entryState describes a file or directory tree by the kind, size and modification
// time of everything in it: cheap to take, and different once anything was written.
func entryState(path string) string {
	var b strings.Builder
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(path, p)
		if err != nil {
			fmt.Fprintf(&b, "%q unreadable\n", rel)
			return nil
		}
		if fi, err := d.Info(); err == nil {
			fmt.Fprintf(&b, "%q %v %d %d\n", rel, fi.Mode(), fi.Size(), fi.ModTime().UnixNano())
		}
		return nil
	})
	return b.String()
}

// replaceBackedUp puts something else in place of the entry at path, which was backed
// up in the given state. A harness that still runs can write while the backup is
// made, so the entry is renamed aside, compared, and deleted only when the backup has
// all of it; otherwise it is put back and nothing is lost. An interruption leaves it
// under the swap's "-old" temp name, which the next sync restores where it looks for
// temp entries (RemoveStaleTemps; not inside a hook directory, whose files are links).
func replaceBackedUp(path, state string, place func() error) error {
	tmp, err := os.MkdirTemp(filepath.Dir(path), "."+filepath.Base(path)+".aprofile-new-")
	if err != nil {
		return err
	}
	old := tmp + swapOldSuffix
	if err := os.Remove(tmp); err != nil {
		return err
	}
	if err := os.Rename(path, old); err != nil {
		return err
	}
	if entryState(old) != state {
		err = changedError(path)
	} else {
		err = place()
	}
	if err != nil {
		return putBack(old, path, err)
	}
	if err := os.RemoveAll(old); err != nil {
		return &swapCleanupError{old: old, err: err}
	}
	return nil
}

func changedError(path string) error {
	return fmt.Errorf("%s changed while it was backed up; stop the harness and run the command again", path)
}

// putBack renames an entry that was moved aside back to path after cause. When
// something new exists at path by now, the entry gets a name that no cleanup of temp
// entries removes, and the error names it. A concurrent sync can have put it back
// already (RemoveStaleTemps).
func putBack(old, path string, cause error) error {
	if _, err := os.Lstat(old); os.IsNotExist(err) {
		return fmt.Errorf("%w (another aprofile command restored the earlier content)", cause)
	}
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		if err := os.Rename(old, path); err == nil {
			return cause
		}
	}
	kept := path + ".kept-" + strings.TrimSuffix(old[strings.LastIndex(old, "-new-")+len("-new-"):], swapOldSuffix)
	if err := os.Rename(old, kept); err != nil {
		kept = old
	}
	return fmt.Errorf("%w (the earlier content is kept in %s; move it back by hand)", cause, kept)
}

// replaceDirAtomic replaces dst, which was backed up in the given state, with a copy
// of src: the copy is made next to dst first and swapped in with renames, so an
// interrupted run leaves either the old or the new directory, never a partial one.
func replaceDirAtomic(src, dst, state string) error {
	if _, err := os.Lstat(dst); os.IsNotExist(err) {
		return copyDirAtomic(src, dst)
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".aprofile-new-")
	if err != nil {
		return err
	}
	if err := os.Remove(tmp); err != nil {
		return err
	}
	if err := copyDir(src, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	err = replaceBackedUp(dst, state, func() error { return os.Rename(tmp, dst) })
	var cleanup *swapCleanupError
	if err != nil && !errors.As(err, &cleanup) {
		_ = os.RemoveAll(tmp)
	}
	return err
}

// CopyTree copies a file, link or directory tree to dst, recreating links as links
// and keeping file modes. It is not atomic; callers use it for scratch copies.
func CopyTree(src, dst string) error { return copyDir(src, dst) }

// copyDir copies a directory tree. Symlinks inside are recreated as links; files
// and directories keep their mode.
func copyDir(src, dst string) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case fi.IsDir():
		// Created writable for the copy, then given the source mode.
		if err := os.MkdirAll(dst, 0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyDir(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		return os.Chmod(dst, fi.Mode().Perm())
	default:
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, fi.Mode().Perm())
	}
}

// DistinctDirs reports whether a and b lie in two different directories, compared
// by file identity (never by path strings, which miss links, letter case and
// firmlinks): two names of one file there are two hard links, while one directory
// reached by two paths holds a single name (never removed as a "completed move").
func DistinctDirs(a, b string) bool {
	da, err1 := os.Stat(filepath.Dir(a))
	db, err2 := os.Stat(filepath.Dir(b))
	return err1 == nil && err2 == nil && !os.SameFile(da, db)
}

// recordSetAside calls the manifest writer for one item, when one is set.
func recordSetAside(opts ApplyOptions, entry, reason string) error {
	if opts.SetAsideManifest == nil {
		return nil
	}
	if err := opts.SetAsideManifest(SetAsideItem{Path: entry, Reason: reason}); err != nil {
		return fmt.Errorf("record set-aside item %s: %w", entry, err)
	}
	return nil
}

// linkFile is os.Link; tests replace it to simulate a cross-device move.
var linkFile = os.Link

// moveNoOverwrite moves one file (or symbolic link) to dst and never replaces an
// existing dst (research R6): a hard link fails with EEXIST when dst exists, and
// only then is the source removed. On EXDEV the file is copied to an O_EXCL target
// with its mode and modification time, synced, and the source removed. os.Rename is
// not used because it silently replaces an existing file. An existing dst yields an
// error for which os.IsExist is true.
func moveNoOverwrite(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.Symlink(target, dst); err != nil {
			return err
		}
		return os.Remove(src)
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}
	err = linkFile(src, dst)
	switch {
	case err == nil:
	case isCrossDevice(err):
		if err := copyExcl(src, dst, fi); err != nil {
			return err
		}
	default:
		return err
	}
	return os.Remove(src)
}

// copyExcl copies src to a new file dst (O_EXCL), keeping mode and mtime.
func copyExcl(src, dst string, fi os.FileInfo) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	_ = os.Chmod(dst, fi.Mode().Perm())
	return os.Chtimes(dst, fi.ModTime(), fi.ModTime())
}

func isCrossDevice(err error) bool { return errors.Is(err, syscall.EXDEV) }

// moveTree moves a file or directory tree to dst, which must not exist. Within one
// file system it is a rename; across file systems the tree is copied and the source
// removed afterwards.
func moveTree(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return &os.PathError{Op: "set aside", Path: dst, Err: os.ErrExist}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	err := os.Rename(src, dst)
	if err == nil || !isCrossDevice(err) {
		return err
	}
	if err := copyDir(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

// removeEmptyTree removes a directory tree that holds only directories. It fails,
// removing nothing more, when a file or link is left in it.
func removeEmptyTree(path string) error {
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil // already replaced by a link: nothing to remove, the link stays
	}
	if !fi.IsDir() {
		return fmt.Errorf("remove %s: not a directory", path)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("remove %s: %s is still there; nothing is deleted", path, filepath.Join(path, e.Name()))
		}
		if err := removeEmptyTree(filepath.Join(path, e.Name())); err != nil {
			return err
		}
	}
	return os.Remove(path)
}
