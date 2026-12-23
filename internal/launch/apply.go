package launch

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/profile"
)

// beforeWrite is a test hook called between ApplyWith's first plan and the fresh
// read it writes from.
var beforeWrite func()

// Sync states of a profile folder (FR-020a).
const (
	SyncSynced  = "synced"
	SyncStale   = "stale"
	SyncUnknown = "unknown"
)

// StatusReport is what list, show and doctor report about a profile folder.
type StatusReport struct {
	Settings []Setting
	Sync     string // synced | stale | unknown
	Unplaced []Entry
	// Linked names the folder_launch files that are links (into the default setup).
	Linked map[string]bool
	// LeakingDirs maps the folder_launch files below a leaking link to the linked
	// directory (spec 010). Their entries are never reported one by one.
	LeakingDirs map[string]string
	// AuthClearing is the reason the folder cannot neutralize the auth-clearing list
	// for an interactive-login profile ("" when it can or need not): spec 005 FR-005.
	// It is a reporting fact, never a launch setting.
	AuthClearing Reason
	// Steps are the steps the next sync takes (none when Sync is not stale), so
	// show derives feature drift from the plan Sync was told from.
	Steps []Step

	// recorded is the record the report was planned with (Recorded).
	recorded Record
}

// authClearingGap returns the reason (ReasonShareAll or ReasonLinkedDir) when the
// folder of an interactive-login profile (an auth kind that sets no variables)
// cannot carry the neutralizing entries because its env file is linked to the
// default setup or lies below a leaking link (spec 005 FR-005, FR-006); otherwise "".
func authClearingGap(p *profile.Profile, def *harness.Definition, doc Doc) Reason {
	if def.FolderLaunch == nil || def.FolderLaunch.Env == "" || len(def.NeutralizedVars()) == 0 {
		return ""
	}
	kind, ok := def.AuthKind(p.AuthKind)
	if !ok || len(kind.VarNames()) != 0 {
		return ""
	}
	return envCarrier(p, def, doc)
}

// HookContextFor is the exec-hook input of a profile whose config dir is
// configDir (FR-011): every operation gets the same harness, profile, config dir,
// auth kind, model and endpoint. The folder planner (HookEnv) and the wrapper
// both build it here, so they feed the hook the same input.
func HookContextFor(p *profile.Profile, configDir string) harness.HookContext {
	return harness.HookContext{
		Harness:   p.Harness,
		Profile:   p.Name,
		ConfigDir: configDir,
		AuthKind:  p.AuthKind,
		Model:     p.Model,
		Endpoint:  p.Endpoint,
	}
}

// HookEnv returns the exec hook's env output for a profile when the definition
// declares folder launch locations (RunEnvHook returns nil when the env operation
// is not declared); otherwise nil. It is the same call the wrapper makes, so the
// folder and the wrapper take the same carrier decision: hook variables are
// listed in APROFILE_SET_VARS, and a key read from a hook variable stays with the
// wrapper (cleared source).
func HookEnv(p *profile.Profile, def *harness.Definition, configDir string) ([]harness.EnvVar, error) {
	if def.FolderLaunch == nil {
		return nil, nil
	}
	return harness.RunEnvHook(def, HookContextFor(p, configDir))
}

// checkRoot refuses a profile config dir that is itself a symbolic link: every
// file below it would be written through the link, possibly into the default
// setup (Constitution II). readFileDoc checks the path segments below it.
func checkRoot(configDir string) error {
	fi, err := os.Lstat(configDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("profile directory %s is a symbolic link; launch settings are never written through it (replace the link with a directory of its own, then run: aprofile sync)", configDir)
	}
	return nil
}

// ApplyOptions are ApplyWith's inputs beyond the profile and its paths.
type ApplyOptions struct {
	// DryRun only plans: nothing is written and no lock is taken.
	DryRun bool
	// HookEnv is the exec hook's env output. A caller that also renders the
	// wrapper runs the hook once (harness.RunEnvHook) and passes the same output
	// to both, so the folder and the wrapper take their carrier decision from one
	// run (FR-011).
	HookEnv []harness.EnvVar
	// Projected, under DryRun, gives the content of a file that does not exist yet
	// but that the caller's own dry-run steps create before the real run places
	// launch entries (sync's config-dir preparation copies settings.json from the
	// default setup; layer.ProjectedContent), so the preview plans against that
	// content (spec 004 FR-021, Doc.Project). It is never used for a file that
	// exists, a linked file or a real run. sync renders the dry run's wrapper
	// from the same projection (wrapper.RenderOptions.Projected).
	Projected func(file string) ([]byte, bool)
	// Repaired, under DryRun, are the directories whose leaking link the caller's own
	// dry-run steps replace: the files below them count as missing (Doc.Project) and
	// their record entries as forgotten (a real run calls ForgetRepaired).
	Repaired []string
	// Current, on a real run, re-reads the profile once the lock is held and
	// before anything is planned. A caller that loaded p before taking the lock
	// (sync lists every profile first) passes it, so a profile another command
	// saved under the same lock in between (copy writes the target's files and
	// saves its profile under it) is never planned from stale data: when the
	// profile read under the lock differs from p, ApplyWith changes nothing and
	// returns an error naming the profile, and the next sync places it.
	Current func() (*profile.Profile, error)
}

// ApplyWith places the profile's launch entries: it plans, then re-reads the
// files and re-plans immediately before writing (the harness writes the same
// files at runtime), writes each changed file atomically keeping its mode, and
// saves the record (FR-003 to FR-005, FR-009a). Under DryRun it only plans. A
// linked file is never written. The files the record lists are read as well, so
// entries at a location the definition no longer names are removed (FR-005).
//
// The record is written ahead (writeAhead): before any file changes, it is saved
// with the old entries (updated from the plan) plus the new entries that replace a
// setting, so a write that fails part way never loses a replaced setting and never
// claims a user's own entry; a new entry left unrecorded is found equal and
// recorded by the next sync; a new feature entry is recorded ahead too (see
// writeAhead). A planning error leaves every file and the record unchanged, and
// so does a profile config dir that is itself a symbolic link when the plan has
// anything to write (checkRoot; a dry run reports it too). ApplyWith holds a
// per-profile cross-process lock for the entire transaction, and with Current it
// checks under that lock that p is still the stored profile; dry runs only read
// and do not acquire or create a lock.
func ApplyWith(p *profile.Profile, def *harness.Definition, configDir, recPath string, opts ApplyOptions) (Result, error) {
	if opts.DryRun {
		rec, err := Load(recPath)
		if err != nil {
			return Result{}, err
		}
		rec = rec.withoutRepaired(opts.Repaired)
		doc := ReadDocFor(def, configDir, rec).Project(opts.Projected, opts.Repaired)
		res, err := PlanWith(p, def, doc, rec, opts.HookEnv)
		if err != nil {
			return res, err
		}
		if len(res.writes) > 0 {
			if err := checkRoot(configDir); err != nil {
				return res, err
			}
		}
		return res, nil
	}
	// Acquire before loading either half of the transaction. Refreshing only the
	// settings with a stale record can overwrite the original recovery values.
	lock, err := lockRecord(recPath)
	if err != nil {
		return Result{}, err
	}
	defer lock.Close()
	if opts.Current != nil {
		cur, err := opts.Current()
		if err != nil {
			return Result{}, fmt.Errorf("profile %s: read it again under the launch lock: %w", p.ID(), err)
		}
		if !cur.SameStored(p) {
			return Result{}, fmt.Errorf("profile %s was changed by another aprofile command while this one ran; its launch settings were left unchanged; run: aprofile sync", p.ID())
		}
	}
	rec, err := Load(recPath)
	if err != nil {
		return Result{}, err
	}
	return applyLocked(p, def, configDir, recPath, rec, opts.HookEnv)
}

// applyLocked is ApplyWith's real run for a caller that holds the profile's lock
// and loaded rec under it.
func applyLocked(p *profile.Profile, def *harness.Definition, configDir, recPath string, rec Record, hookEnv []harness.EnvVar) (Result, error) {
	res, err := PlanWith(p, def, ReadDocFor(def, configDir, rec), rec, hookEnv)
	if err != nil {
		return res, err
	}
	if len(res.writes) > 0 {
		if err := checkRoot(configDir); err != nil {
			return res, err
		}
	}
	if len(res.writes) == 0 && recordEqual(res.NewRecord, rec) {
		// An unchanged record can still expose sensitive recovery snapshots if
		// an earlier version wrote public permissions. Repair without rewriting.
		_, err := rec.Save(recPath)
		return res, err
	}
	if beforeWrite != nil {
		beforeWrite()
	}
	doc := ReadDocFor(def, configDir, rec)
	res, err = PlanWith(p, def, doc, rec, hookEnv)
	if err != nil {
		return res, err
	}
	files := make([]string, 0, len(res.writes))
	for f := range res.writes {
		if !relPathSafe(f) {
			return res, fmt.Errorf("unsafe launch settings path %q", f)
		}
		if doc.Files[f].Linked {
			return res, fmt.Errorf("%s: is a link; launch settings are never written through it", f)
		}
		files = append(files, f)
	}
	sort.Strings(files)
	if len(files) > 0 {
		if err := checkRoot(configDir); err != nil {
			return res, err
		}
		if _, err := writeAhead(res.NewRecord, rec, res.FeaturePlaced).Save(recPath); err != nil {
			return res, fmt.Errorf("save launch record: %w", err)
		}
	}
	for _, f := range files {
		mode := doc.Files[f].Mode
		if mode == 0 {
			mode = 0o644
		}
		path := filepath.Join(configDir, filepath.FromSlash(f))
		if err := layer.WriteFileGuarded(configDir, path, res.writes[f], mode); err != nil {
			return res, fmt.Errorf("%s: write: %w", f, err)
		}
	}
	if _, err := res.NewRecord.Save(recPath); err != nil {
		return res, fmt.Errorf("save launch record: %w", err)
	}
	return res, nil
}

// writeAhead returns the record ApplyWith saves before it writes any file: every
// entry of prev (updated from next, whose entries carry the replaced settings prev
// recorded for them), the new entries of next that replace a setting (a Codex auth
// block replacing env_key, a feature entry with an Original), so a failed write
// never loses the replaced value, and every new entry the plan places for a
// feature (featPlaced, "file#location", from Result.FeaturePlaced): a feature entry
// that replaces nothing was absent when planned, so recording it early claims no
// user entry, and it lets a disable or a retry after a write that failed part way
// remove it instead of a retry taking the generated value for a user's own (spec
// 006 FR-010). Only the entries the plan places for a feature count, never every
// location a feature could use: an extra variable named like a disabled
// feature's entry is an ordinary new entry. Other new entries are recorded only
// after the writes: recording them early would let a failed write claim a user's
// own entry as placed, and a later sync would remove it. A new entry whose file
// was written but whose record was not saved is found equal and unrecorded by
// the next sync and recorded then.
func writeAhead(next, prev Record, featPlaced map[string]bool) Record {
	out := Record{FormatVersion: RecordFormatVersion, Entries: append([]Entry(nil), prev.Entries...)}
	for _, e := range next.Entries {
		if i, ok := out.find(e.File, e.Location); ok {
			out.Entries[i] = e
			continue
		}
		if len(e.Replaced) > 0 || e.HasOriginal() || featPlaced[e.File+"#"+e.Location] {
			out.Entries = append(out.Entries, e)
		}
	}
	return out.sorted()
}

// Equal reports whether two records list the same entries.
func (r Record) Equal(other Record) bool { return recordEqual(r, other) }

// recordEqual compares two records by their entries.
func recordEqual(a, b Record) bool {
	ea, eb := a.sorted().Entries, b.sorted().Entries
	if len(ea) == 0 && len(eb) == 0 {
		return true
	}
	return reflect.DeepEqual(ea, eb)
}

// StatusWith reports the profile folder's settings, whether it needs sync, and
// the launch entries aprofile did not place (FR-020, FR-020a, FR-020b), from the
// exec hook's env output and error the caller already has: list, show and doctor
// run the hook once per profile (harness.RunEnvHook) and render the wrapper
// status from the same output (FR-011). Without folder launch locations the
// folder takes nothing from the hook, so hookEnv and hookErr are ignored. The
// returned error is the one channel for a failure: a record that cannot be
// loaded or a folder that cannot be planned returns it, with the settings still
// reported and Sync "unknown". An exec-hook failure is not returned: the callers
// report it with the wrapper status, and the report has Sync "unknown".
func StatusWith(p *profile.Profile, def *harness.Definition, configDir, recPath string, hookEnv []harness.EnvVar, hookErr error) (StatusReport, error) {
	if def.FolderLaunch == nil {
		hookEnv, hookErr = nil, nil
	}
	rep := StatusReport{Sync: SyncUnknown, Linked: map[string]bool{}, LeakingDirs: map[string]string{}}
	rec, err := Load(recPath)
	if err != nil {
		doc := ReadDoc(def, configDir)
		rep.Settings = Decide(p, def, doc)
		rep.AuthClearing = authClearingGap(p, def, doc)
		return rep, err
	}
	rep.recorded = rec
	doc := ReadDocFor(def, configDir, rec)
	rep.AuthClearing = authClearingGap(p, def, doc)
	for f, fd := range doc.Files {
		if fd.Linked {
			rep.Linked[f] = true
		}
		if dir := fd.leakingDir(p, def); dir != "" {
			rep.LeakingDirs[f] = dir
		}
	}
	if hookErr != nil {
		// The exec hook's failure is reported where the wrapper status is; the
		// folder's state cannot be told without its output.
		rep.Settings = Decide(p, def, doc)
		return rep, nil
	}
	rep.Settings = DecideWith(p, def, doc, hookEnv)
	res, err := PlanWith(p, def, doc, rec, hookEnv)
	if err != nil {
		return rep, err
	}
	rep.Unplaced = res.Unplaced
	rep.Steps = res.Steps
	rep.Sync = SyncSynced
	if res.Stale() {
		rep.Sync = SyncStale
	}
	return rep, nil
}

// Recorded reports whether the record the report was made from lists
// file#location (a placed entry, even one the next sync removes).
func (r StatusReport) Recorded(file, location string) bool {
	return r.recorded.Has(file, location)
}
