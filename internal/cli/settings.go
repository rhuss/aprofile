package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/profile"
)

func newSettingsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "settings",
		Short: "Refresh a content profile's own settings from the default setup",
	}
	cmd.AddCommand(newSettingsPullCmd())
	return cmd
}

type settingsPullFlags struct {
	replace bool
	dryRun  bool
	yes     bool
	asJSON  bool
}

func newSettingsPullCmd() *cobra.Command {
	f := &settingsPullFlags{}
	cmd := &cobra.Command{
		Use:   "pull <harness>/<name> [key...]",
		Short: "Merge (or with --replace, copy) the default setup's settings into a content profile",
		Long: "Merges the current settings of the default setup into the profile's own copy: objects merge by key,\n" +
			"lists gain missing entries, scalars take the default's value, and keys only the profile has are kept.\n" +
			"--replace makes the pulled keys (or the whole file) an exact copy instead. Entries aprofile placed itself\n" +
			"are no difference and keep the profile's values. The hook location and owned keys are never touched.\n" +
			"Only content profiles have settings of their own to pull into (FR-018).",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSettingsPull(cmd, args[0], args[1:], f)
		},
	}
	fl := cmd.Flags()
	fl.BoolVar(&f.replace, "replace", false, "make the pulled keys (or the whole file) an exact copy of the default setup's")
	fl.BoolVar(&f.dryRun, "dry-run", false, "list the keys that would change without writing")
	fl.BoolVar(&f.yes, "yes", false, "confirm without asking (required off a terminal)")
	fl.BoolVar(&f.asJSON, "json", false, "emit the change plan as JSON")
	return cmd
}

type settingsChangeJSON struct {
	Entry    string   `json:"entry"`
	Kind     string   `json:"kind"`
	Changed  []string `json:"changed"`
	Removed  []string `json:"removed"`
	Warnings []string `json:"secret_warnings,omitempty"`
	Note     string   `json:"note,omitempty"`
	Backup   string   `json:"backup,omitempty"`
}

type settingsPullJSON struct {
	FormatVersion int                  `json:"format_version"`
	Profile       string               `json:"profile"`
	Mode          string               `json:"mode"` // merge | replace
	DryRun        bool                 `json:"dry_run"`
	Changes       []settingsChangeJSON `json:"changes"`
	// Launch lists the launch entries placed again after the pull (spec 004 FR-010).
	Launch []string `json:"launch,omitempty"`
	// Notes are what the user has to know about the endpoint (spec 010 FR-009): a
	// hand-written one the placement emptied, or a pulled key command whose endpoint
	// was not pulled. They name the variable, never a value.
	Notes []string `json:"notes,omitempty"`
}

func runSettingsPull(cmd *cobra.Command, ref string, keys []string, f *settingsPullFlags) error {
	a, err := newApp(cmd)
	if err != nil {
		return err
	}
	h, n, err := parseProfileRef(ref)
	if err != nil {
		return err
	}
	p, err := a.store.Load(h, n)
	if err != nil {
		return err
	}
	def, ok := a.set.Get(h)
	if !ok {
		return fmt.Errorf("unknown harness %q", h)
	}
	switch p.ShareLevel() {
	case profile.ShareAll:
		return exitErrorf(ExitInvalidForLevel, "profile %s uses share level all: its settings are the default setup's live file, so there is nothing to pull", p.ID())
	case profile.ShareNone:
		return exitErrorf(ExitInvalidForLevel, "profile %s uses share level none: it borrows nothing from the default setup; move it to --share content first if it should", p.ID())
	}
	configDir := a.paths.ProfileConfigDir(h, n)
	// Spec 010 FR-012: what differs is decided without the entries aprofile placed, so
	// the launch record, and what the launch planner would place now, come first. The
	// exec hook's env output the planner needs also serves the placement after the
	// pull. Any failure here changes nothing.
	recPath := a.paths.ManagedLaunchPath(h, n)
	rec, err := launch.Load(recPath)
	if err != nil {
		return fmt.Errorf("profile %s: %w (nothing changed)", p.ID(), err)
	}
	hookEnv, err := launch.HookEnv(p, def, configDir)
	if err != nil {
		return fmt.Errorf("profile %s: %w (nothing changed)", p.ID(), err)
	}
	doc := launch.ReadDocFor(def, configDir, rec)
	if usable, broken := doc.WithoutUnusableEnv(def); broken {
		// No launch entry can be placed into such a file, and sync fails on it.
		if !f.replace || len(keys) > 0 {
			return fmt.Errorf("profile %s: %s: the value is not an object (key %s); correct it by hand, or replace the whole file: aprofile settings pull %s --replace (nothing changed)",
				p.ID(), def.FolderLaunch.EnvFile(), def.FolderLaunch.EnvKey(), p.ID())
		}
		doc = usable
	}
	planned, err := launch.PlanWith(p, def, doc, rec, hookEnv)
	if err != nil {
		return fmt.Errorf("profile %s: %w (nothing changed)", p.ID(), err)
	}
	pull := settingsPull{def: def, p: p, configDir: configDir, keys: keys, replace: f.replace, rec: rec, wanted: planned}
	steps, report, err := pull.plan()
	if err != nil {
		return err
	}
	out := settingsPullJSON{FormatVersion: schemaVersion, Profile: p.ID(), Mode: "merge", DryRun: f.dryRun, Changes: report, Notes: pull.notes}
	if f.replace {
		out.Mode = "replace"
	}
	if out.Changes == nil {
		out.Changes = []settingsChangeJSON{}
	}
	if !f.asJSON {
		printSettingsPlan(a, out)
		// Spec 004 FR-010: entries aprofile placed in these files are in place after the
		// pull; a change listed for an active feature shows once it is disabled.
		if len(rec.Entries) > 0 && len(steps) > 0 {
			fmt.Fprintln(a.out, "  launch settings aprofile placed are placed again after the pull")
		}
		printPullNotes(a, p, pull.notes)
	}
	if f.dryRun || len(steps) == 0 {
		if f.asJSON {
			return writeJSON(a.out, out)
		}
		return nil
	}
	err = confirmOrYes(cmd, fmt.Sprintf("Update the settings of %s (a backup is made first)?", p.ID()), f.yes)
	if err == errDeclined {
		fmt.Fprintln(a.out, "aborted; nothing changed")
		return nil
	}
	if err != nil {
		return err
	}
	if err := a.ensurePrivate(p); err != nil {
		return err
	}
	if beforePull != nil {
		beforePull()
	}
	// The pull and the placement (spec 004 FR-010) run under the profile's launch
	// lock, so a concurrent sync never plans between them. A value the pull leaves at
	// a feature entry's location becomes what disabling the feature restores (spec 006
	// SC-002). A profile, record or entry that is no longer the planned one stops the
	// pull: the prompt can stay open for long.
	var applied []layer.Step
	var pullErr error
	pulled := false
	lr, lerr := launch.EditApply(p, def, configDir, recPath, hookEnv, func(rec *launch.Record) error {
		if cur, err := a.store.Load(h, n); err != nil {
			return err
		} else if !cur.SameStored(p) || !rec.Equal(pull.rec) || !pull.unchanged() {
			return fmt.Errorf("the profile, its settings or its launch record changed while the pull was prepared; run the command again")
		}
		var started []string
		applied, _, pullErr = layer.Apply(steps, layer.ApplyOptions{Root: configDir, Yes: true, Backup: func(paths []string) (string, error) {
			// The steps before this one took their time. An entry in a directory one of
			// them replaced, or a directory that holds an entry one of them wrote, was
			// changed by the pull itself.
			own := slices.ContainsFunc(started, func(other string) bool {
				return layer.Below(paths[0], filepath.ToSlash(other)) || layer.Below(other, filepath.ToSlash(paths[0]))
			})
			if !own && !pull.unchanged(paths...) {
				return "", fmt.Errorf("it changed while the pull ran; run the command again")
			}
			started = append(started, paths...)
			return backupPaths(a.paths, h, n, paths, time.Now())
		}})
		pulled = true
		if pullErr != nil && len(applied) == 0 {
			// The pull wrote nothing (its first backup failed, say): returning
			// the error skips the record save and the placement, so the failed
			// command changes nothing. A step whose change took effect counts as
			// applied even when its cleanup failed afterwards (layer.Apply), so
			// a replaced directory always gets its recovery values refreshed
			// and its launch entries placed again.
			return pullErr
		}
		var written []string
		for _, s := range applied {
			written = append(written, s.Entry)
		}
		return launch.SetOriginals(rec, def, configDir, pull.wanted, written)
	})
	if !pulled {
		// EditApply failed before the pull ran (the launch lock or record).
		return fmt.Errorf("profile %s: %w (nothing changed)", p.ID(), lerr)
	}
	if pullErr != nil {
		if len(applied) == 0 {
			return pullErr // nothing was placed either (lerr is pullErr)
		}
		if lerr != nil {
			return fmt.Errorf("%w (and the launch settings could not be placed again: %v; run: aprofile sync)", pullErr, lerr)
		}
		return pullErr
	}
	for i, s := range applied {
		for j := range out.Changes {
			if out.Changes[j].Entry == s.Entry {
				out.Changes[j].Backup = s.Backup
			}
		}
		if !f.asJSON && s.Backup != "" && (i == 0 || applied[i-1].Backup != s.Backup) {
			fmt.Fprintf(a.out, "backed up to %s\n", s.Backup)
		}
	}
	for _, st := range lr.Steps {
		out.Launch = append(out.Launch, st.File+": "+st.Text())
	}
	out.Notes = append(out.Notes, lr.Notes...)
	if f.asJSON {
		if err := writeJSON(a.out, out); err != nil {
			return err
		}
	} else {
		for _, l := range out.Launch {
			fmt.Fprintf(a.out, "launch settings: %s\n", l)
		}
		printPullNotes(a, p, lr.Notes)
		fmt.Fprintf(a.out, "updated the settings of %s\n", p.ID())
	}
	if lerr != nil {
		return fmt.Errorf("profile %s: the settings were pulled, but the launch settings could not be placed again: %w (run: aprofile sync)", p.ID(), lerr)
	}
	return nil
}

// beforePull is a test hook called between planning and the launch lock.
var beforePull func()

// settingsPull is what one pull is planned from.
type settingsPull struct {
	def       *harness.Definition
	p         *profile.Profile
	configDir string
	keys      []string
	replace   bool
	// rec is the launch record, wanted what the launch planner would place now
	// (launch.PullViews).
	rec    launch.Record
	wanted launch.Result
	// read holds the content of each JSON file the plan was made from, by path (nil:
	// the file does not exist), and trees the state of each entry a step replaces as a
	// whole.
	read  map[string][]byte
	trees map[string]string
	// notes are the plan's notes (settingsPullJSON.Notes).
	notes []string
}

// unchanged reports whether the profile's entries, or only those at the given paths,
// still are what plan read.
func (sp *settingsPull) unchanged(paths ...string) bool {
	for path, was := range sp.trees {
		if len(paths) > 0 && !slices.Contains(paths, path) {
			continue
		}
		if now, err := treeState(path); err != nil || now != was {
			return false
		}
	}
	for path, was := range sp.read {
		if len(paths) > 0 && !slices.Contains(paths, path) {
			continue
		}
		now, err := os.ReadFile(path)
		if (err != nil && !os.IsNotExist(err)) || (err == nil) != (was != nil) || !bytes.Equal(now, was) {
			return false
		}
	}
	return true
}

// treeState identifies the content of a file, link or directory tree; a missing one
// has a state of its own.
func treeState(root string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root && os.IsNotExist(err) {
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		var data []byte
		switch {
		case d.Type().IsRegular():
			data, err = os.ReadFile(path)
		case d.Type()&fs.ModeSymlink != 0:
			var target string
			target, err = os.Readlink(path)
			data = []byte(target)
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%q %v %d\n", rel, d.Type(), len(data))
		h.Write(data)
		return nil
	})
	return string(h.Sum(nil)), err
}

// plan builds one merge-settings or replace-settings step per settings
// entry that would change. JSON files are merged by key; other formats and
// directories are copied as whole entries under --replace and reported otherwise.
func (sp *settingsPull) plan() ([]layer.Step, []settingsChangeJSON, error) {
	def, configDir, replace := sp.def, sp.configDir, sp.replace
	sp.read, sp.trees = map[string][]byte{}, map[string]string{}
	var steps []layer.Step
	var report []settingsChangeJSON
	for _, rule := range def.Classification {
		if rule.Layer != harness.LayerSettings || rule.IsGlob() {
			continue
		}
		rel := rule.Path()
		path := filepath.Join(configDir, filepath.FromSlash(rel))
		src := def.DefaultPath(rel)
		pfi, perr := os.Lstat(path)
		sfi, serr := os.Stat(src)
		if serr != nil {
			continue // nothing in the default setup to pull
		}
		if link, target, below := layer.FirstLink(configDir, rel); below {
			note := "below the link " + link + "; run: aprofile sync --fix-links"
			if !layer.HistoryOf(sp.p).Leaks(def, link, target) {
				note = "below the link " + link + ", which the profile shares"
			}
			report = append(report, settingsChangeJSON{Entry: rel, Kind: "skip", Note: note})
			continue
		}
		if perr == nil && pfi.Mode()&os.ModeSymlink != 0 {
			report = append(report, settingsChangeJSON{Entry: rel, Kind: "skip", Note: "still a link; run: aprofile sync"})
			continue
		}
		kind := layer.StepMergeSettings
		if replace {
			kind = layer.StepReplaceSettings
		}
		if sfi.IsDir() || !layer.IsJSONExt(filepath.Ext(rel)) {
			if !replace {
				report = append(report, settingsChangeJSON{Entry: rel, Kind: "skip", Note: "not a JSON file: only --replace copies it as a whole"})
				continue
			}
			if sp.sameTree(src, path, rel) {
				continue // already identical: no backup, no prompt
			}
			state, err := treeState(path)
			if err != nil {
				return nil, nil, err
			}
			sp.trees[path] = state
			step := layer.Step{Kind: kind, Path: path, Entry: rel, Source: src, IsDir: sfi.IsDir(), Confirm: true, Mode: sfi.Mode().Perm(),
				Note: "copied as a whole from the default setup"}
			if !sfi.IsDir() {
				data, err := os.ReadFile(src)
				if err != nil {
					return nil, nil, err
				}
				step.Data = data // the exact content, read at plan time
			}
			steps = append(steps, step)
			report = append(report, settingsChangeJSON{Entry: rel, Kind: string(kind), Changed: []string{"(whole entry)"}, Removed: []string{}})
			continue
		}
		var profileDoc []byte
		if perr == nil {
			var err error
			if profileDoc, err = os.ReadFile(path); err != nil {
				return nil, nil, err
			}
		}
		sp.read[path] = profileDoc
		defaultDoc, err := os.ReadFile(src)
		if err != nil {
			return nil, nil, err
		}
		views, err := launch.PullViews(def, rel, profileDoc, defaultDoc, sp.rec, sp.wanted)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", rel, err)
		}
		exclude := []string{}
		if key := def.HookKeyIn(rel); key != "" {
			exclude = append(exclude, key)
		}
		var data []byte
		var removed, changed []string
		if replace {
			data, removed, changed, err = layer.ReplaceSettings(views.Profile, views.Default, sp.keys, exclude)
		} else {
			data, removed, changed, err = layer.MergeSettings(views.Profile, views.Default, sp.keys, exclude)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", rel, err)
		}
		if len(removed) == 0 && len(changed) == 0 {
			continue
		}
		if data, err = views.Restore(data); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", rel, err)
		}
		if kc := sp.keyCommandIn(rel); views.HiddenEndpoint != "" && kc != "" && slices.Contains(changed, kc) {
			sp.notes = append(sp.notes, fmt.Sprintf("%s: the default setup's %s comes with the pull, but its env %s does not, because the profile has no endpoint of its own; to use that endpoint, set it on the profile: aprofile edit %s --endpoint <url>; until then the key goes to the harness's default endpoint",
				rel, kc, views.HiddenEndpoint, sp.p.ID()))
		}
		if removed == nil {
			removed = []string{}
		}
		if changed == nil {
			changed = []string{}
		}
		report = append(report, settingsChangeJSON{Entry: rel, Kind: string(kind), Changed: changed, Removed: removed, Warnings: layer.SecretWarnings(views.Default)})
		steps = append(steps, layer.Step{Kind: kind, Path: path, Entry: rel, Source: src, Data: data, Confirm: true,
			Note: fmt.Sprintf("%d changed, %d removed; hooks untouched", len(changed), len(removed))})
	}
	return steps, report, nil
}

// sameTree reports whether the default setup's file or directory src and the
// profile's entry rel at path have identical content. A JSON file with entries
// aprofile placed is compared without them (launch.PullViews).
func (sp *settingsPull) sameTree(src, path, rel string) bool {
	fs, err1 := os.Lstat(src)
	fp, err2 := os.Lstat(path)
	if err1 != nil || err2 != nil || fs.IsDir() != fp.IsDir() {
		return false
	}
	if !fs.IsDir() {
		ds, e1 := os.ReadFile(src)
		dp, e2 := os.ReadFile(path)
		if e1 != nil || e2 != nil {
			return false
		}
		return bytes.Equal(ds, dp) || (layer.IsJSONExt(filepath.Ext(rel)) && sp.sameWithoutPlaced(ds, dp, rel))
	}
	es, e1 := os.ReadDir(src)
	ep, e2 := os.ReadDir(path)
	if e1 != nil || e2 != nil || len(es) != len(ep) {
		return false
	}
	for i := range es {
		name := es[i].Name()
		if name != ep[i].Name() || !sp.sameTree(filepath.Join(src, name), filepath.Join(path, name), rel+"/"+name) {
			return false
		}
	}
	return true
}

// sameWithoutPlaced reports whether two documents of a file with placed entries
// differ in nothing else.
func (sp *settingsPull) sameWithoutPlaced(defaultDoc, profileDoc []byte, rel string) bool {
	if !slices.ContainsFunc(sp.rec.Entries, func(e launch.Entry) bool { return e.File == rel }) {
		return false
	}
	views, err := launch.PullViews(sp.def, rel, profileDoc, defaultDoc, sp.rec, sp.wanted)
	if err != nil {
		return false
	}
	_, removed, changed, err := layer.ReplaceSettings(views.Profile, views.Default, nil, nil)
	return err == nil && len(removed)+len(changed) == 0
}

// keyCommandIn returns the key of the harness's shell key command when the settings
// file rel holds it, otherwise "".
func (sp *settingsPull) keyCommandIn(rel string) string {
	if fl := sp.def.FolderLaunch; fl != nil && fl.KeyCommand != nil && fl.KeyCommand.Form == harness.KeyFormShell && fl.KeyCommand.File() == rel {
		return fl.KeyCommand.Key()
	}
	return ""
}

func printPullNotes(a *app, p *profile.Profile, notes []string) {
	for _, n := range notes {
		fmt.Fprintf(a.errOut, "aprofile: note: %s: %s\n", p.ID(), n)
	}
}

func printSettingsPlan(a *app, out settingsPullJSON) {
	prefix := ""
	if out.DryRun {
		prefix = "(dry-run) "
	}
	fmt.Fprintf(a.out, "%ssettings pull (%s) for %s:\n", prefix, out.Mode, out.Profile)
	if len(out.Changes) == 0 {
		fmt.Fprintln(a.out, "  nothing to change: the profile's settings already match")
		return
	}
	for _, c := range out.Changes {
		if c.Kind == "skip" {
			fmt.Fprintf(a.out, "  %s: skipped (%s)\n", c.Entry, c.Note)
			continue
		}
		fmt.Fprintf(a.out, "  %s:\n", c.Entry)
		for _, k := range c.Changed {
			fmt.Fprintf(a.out, "    changed: %s\n", k)
		}
		for _, k := range c.Removed {
			fmt.Fprintf(a.out, "    removed: %s\n", k)
		}
		for _, w := range c.Warnings {
			fmt.Fprintf(a.errOut, "aprofile: warning: %s %s looks like a secret and is copied verbatim\n", c.Entry, w)
		}
	}
	fmt.Fprintln(a.out, "  the hook location and owned keys are never touched")
}
