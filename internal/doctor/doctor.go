// Package doctor inspects profiles and their config dirs for problems and returns
// structured findings. It implements the full FR-044 check set: bin dir on PATH,
// wrapper shadowing, stale/missing wrappers, missing harness binaries, unclassified
// entries, state/credentials/owned entries that are links, invalid definitions,
// references that cannot be resolved (FR-028a), declared exec hooks that are not
// installed or fail, the hook auth-status result, seeded mixed-file keys that
// drifted from the default setup (FR-013), and history group members whose
// settings lack the rule that lets the harness write through the history link
// without asking (history_link_permissions). It contains no
// harness-name branching: every decision comes from the definition data (Principle I).
package doctor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/history"
	"github.com/rhuss/aprofile/internal/hooksets"
	"github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/secret"
	"github.com/rhuss/aprofile/internal/wrapper"
)

// Severities (feature 002, FR-020): only problems make doctor exit non-zero.
const (
	SeverityProblem = "problem"
	SeverityInfo    = "info"
)

// Finding is one reported condition. Profile is the "<harness>/<name>" it concerns
// (empty for installation-wide findings); Fix names a remedy; Severity is problem
// or info.
type Finding struct {
	Profile  string `json:"profile,omitempty"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Fix      string `json:"fix,omitempty"`
	// HookGap carries the entry of a gap, stale or moot finding (spec 009,
	// FR-010); nil on every other finding. Matcher is empty when the entry has
	// none, and Kind is gap, stale or moot.
	HookGap *HookGap `json:"hook_gap,omitempty"`
}

// HookGap is the additive finding detail of the spec 009 information findings:
// which default-setup hook entry (event, matcher when present, command) the
// finding is about, and which of the three kinds it is.
type HookGap struct {
	Kind    string `json:"kind"` // gap | stale | moot
	Event   string `json:"event"`
	Matcher string `json:"matcher,omitempty"`
	Command string `json:"command"`
}

// HasProblems reports whether any finding has problem severity (FR-020).
func HasProblems(findings []Finding) bool {
	for _, f := range findings {
		if f.Severity != SeverityInfo {
			return true
		}
	}
	return false
}

// Problems counts the problem findings.
func Problems(findings []Finding) int {
	n := 0
	for _, f := range findings {
		if f.Severity != SeverityInfo {
			n++
		}
	}
	return n
}

// Run collects findings for every profile in the store plus installation-wide findings
// (invalid definitions, the bin dir not on PATH). A profile that fails to load or has
// no definition is itself a finding; the others are still checked.
func Run(paths *config.Paths, set *harness.Set, store *profile.Store) ([]Finding, error) {
	var findings []Finding

	for _, e := range set.Errors() {
		findings = append(findings, Finding{Message: "invalid harness definition: " + e.Error(), Fix: "correct the definition file"})
	}

	// Installation-wide: the bin dir must be on PATH for wrappers to be found (FR-044).
	findings = append(findings, pathFindings(paths.BinDir)...)

	// Spec 008 FR-010: export configuration is doctor's business too. The
	// settings are loaded leniently (a malformed exports entry never fails the
	// load), so an unreadable settings.yaml is the only hard error here.
	settings, settingsErr := config.LoadSettings(paths.ConfigDir)
	if settingsErr != nil {
		findings = append(findings, Finding{Message: "settings: " + settingsErr.Error(), Fix: "correct settings.yaml"})
	} else {
		for _, p := range settings.ExportProblems {
			findings = append(findings, Finding{
				Message: p + " (the target is skipped at run time)",
				Fix:     "write the command as a list of arguments, one argv entry per line",
			})
		}
	}

	profiles, failures, err := store.List()
	if err != nil {
		return nil, err
	}
	for _, f := range failures {
		findings = append(findings, Finding{Profile: f.ID(), Message: "profile failed to load: " + f.Err.Error(), Fix: "fix the profile file or remove it"})
	}

	findings = append(findings, leftoverFindings(paths.BinDir, set, profiles, failures)...)
	findings = append(findings, definitionFindings(set, profiles)...)
	findings = append(findings, missingHookFindings(set, profiles)...)
	lib, libErrs := hooksets.LoadLibrary(paths.HooksDir())
	for _, e := range libErrs {
		findings = append(findings, Finding{Message: "invalid hook set: " + e.Error(), Fix: "correct the hook set file"})
	}
	defaults := newDefaultEntriesCache()

	groups := history.NewManager(paths, set, store)
	for _, p := range profiles {
		// Spec 008 FR-010a: a marker whose target settings do not configure is a
		// silent no-op (nothing runs for it), so it is a problem finding naming
		// the settings entry to add. Reported for every profile, including one
		// whose harness has no definition.
		if settingsErr == nil {
			for _, name := range p.ExportTo {
				if _, ok := settings.ExportCommand(name); !ok {
					findings = append(findings, Finding{
						Profile:  p.ID(),
						Severity: SeverityProblem,
						Message:  fmt.Sprintf("marked for export target %q but settings.yaml has no exports.%s; the target never runs", name, name),
						Fix:      fmt.Sprintf("add an exports.%s entry to settings.yaml, or clear the marker: aprofile edit %s --unset-export-to", name, p.ID()),
					})
				}
			}
		}
		def, ok := set.Get(p.Harness)
		if !ok {
			findings = append(findings, Finding{Profile: p.ID(), Message: fmt.Sprintf("no definition for harness %q", p.Harness), Fix: "install the harness definition"})
			continue
		}
		configDir := paths.ProfileConfigDir(p.Harness, p.Name)
		// The profile's history store (spec 003): nil for an isolated profile or one
		// whose group does not exist (reported by the group checks).
		var hs layer.HistoryStore
		st, gerr := groups.StoreFor(def, p)
		switch {
		case gerr != nil:
			findings = append(findings, Finding{Profile: p.ID(), Message: gerr.Error() + "; sync leaves its history entries unchanged",
				Fix: "aprofile edit " + p.ID() + " --group <group> (an existing group), or aprofile edit " + p.ID() + " --no-group"})
		case st != nil:
			hs = st
		}
		// The exec hook's env operation runs once per profile: the folder and the
		// wrapper checks take their carrier decision from the same output (FR-011).
		hookEnv, hookErr := harness.RunEnvHook(def, launch.HookContextFor(p, configDir))
		findings = append(findings, fitFindings(def, p)...)
		hist := layer.HistoryOf(p)
		hist.Store = hs
		findings = append(findings, linkedParentFindings(def, configDir, p.ID(), hist)...)
		findings = append(findings, isolationFindings(def, configDir, p.ID(), p.ShareLevel() != profile.ShareNone, hs)...)
		findings = append(findings, shareFindings(paths, def, p, lib, configDir, hs, defaults)...)
		findings = append(findings, historyPermissionFindings(def, p.ID(), configDir, hs)...)
		findings = append(findings, launchFindings(paths, def, p, configDir, hookEnv, hookErr)...)
		findings = append(findings, flavorFolderFindings(def, p, configDir)...)
		findings = append(findings, setAsideFindings(paths, p)...)
		findings = append(findings, binaryFindings(def, p.ID())...)
		findings = append(findings, wrapperFindings(paths, def, p, hookEnv, hookErr)...)
		findings = append(findings, referenceFindings(p)...)
		findings = append(findings, authStatusFindings(def, configDir, p)...)
	}
	findings = append(findings, groupFindings(groups, set)...)
	for i := range findings {
		if findings[i].Severity == "" {
			findings[i].Severity = SeverityProblem
		}
	}
	return findings, nil
}

// definitionFindings reports definition-level conditions once per harness: user
// rules with the deprecated shared alias or a borrowable catch-all (problems), and
// default-setup entries no rule covers (information, FR-001a), for harnesses that
// have a profile borrowing from the default setup.
func definitionFindings(set *harness.Set, profiles []*profile.Profile) []Finding {
	var out []Finding
	borrowing := map[string]bool{}
	for _, p := range profiles {
		if p.ShareLevel() != profile.ShareNone {
			borrowing[p.Harness] = true
		}
	}
	for _, d := range set.All() {
		for _, r := range d.Classification {
			if r.CompanionOf != "" {
				continue
			}
			if r.Deprecated {
				out = append(out, Finding{Message: fmt.Sprintf("%s: rule %q in %s uses the deprecated layer shared (read as content)", d.Name, r.Entry, r.Origin),
					Fix: "change it to content, settings or plugin-store"})
			}
			if r.IsGlob() && r.Layer.Borrowable() {
				out = append(out, Finding{Message: fmt.Sprintf("%s: rule %q in %s is a catch-all: every unknown entry is linked to the default setup", d.Name, r.Entry, r.Origin),
					Fix: "classify entries one by one (aprofile harness classify) and remove the catch-all"})
			}
		}
		if !borrowing[d.Name] {
			continue
		}
		if unb, err := layer.UnborrowedDefaultEntries(d); err == nil && len(unb) > 0 {
			out = append(out, Finding{Severity: SeverityInfo,
				Message: fmt.Sprintf("%s: default setup entries not borrowed by any profile because they are unclassified: %s", d.Name, strings.Join(unb, ", ")),
				Fix:     fmt.Sprintf("aprofile harness classify %s <entry> --as content (or settings, state, ...)", d.Name)})
		}
		out = append(out, undeclaredKeyFindings(d)...)
	}
	return out
}

// undeclaredKeyFindings reports, once per harness and as information, the top-level
// keys of a mixed file in the default setup that the definition does not declare
// (FR-013). They are seeded into new profiles at all and content, except keys whose
// name looks like a credential. Only key names are printed, never values.
func undeclaredKeyFindings(d *harness.Definition) []Finding {
	und, err := layer.UndeclaredDefaultKeys(d)
	if err != nil {
		return nil
	}
	var out []Finding
	for _, u := range und {
		var parts []string
		if len(u.Seeded) > 0 {
			parts = append(parts, "seeded into new profiles: "+strings.Join(u.Seeded, ", "))
		}
		if len(u.NotSeeded) > 0 {
			parts = append(parts, "not seeded because the name looks like a credential: "+strings.Join(u.NotSeeded, ", "))
		}
		out = append(out, Finding{Severity: SeverityInfo,
			Message: fmt.Sprintf("%s: keys of %s in the default setup are not declared in the definition (%s)", d.Name, u.Entry, strings.Join(parts, "; ")),
			Fix:     fmt.Sprintf("declare each key under keys: of the %s rule in a harnesses.d override for %s (credentials or state keeps it private, settings seeds it)", u.Entry, d.Name)})
	}
	return out
}

// shareFindings reports the share-level checks of FR-020 for one profile: linked
// entries replaced by real files, diverged managed hooks, missing hook sets and
// scripts (problems); settings that differ from the default setup and $HOME
// escapes (information). defaults memoizes the default setup's hook entries per
// harness across the whole doctor run (plan.md Performance Goals).
func shareFindings(paths *config.Paths, def *harness.Definition, p *profile.Profile, lib map[string]*hooksets.Set, configDir string, hs layer.HistoryStore, defaults *defaultEntriesCache) []Finding {
	var out []Finding
	id := p.ID()
	if entries, err := layer.TreatmentsWithPlaced(def, p, "", configDir, hs, launch.LoadPlaced(paths.ManagedLaunchPath(p.Harness, p.Name))); err == nil {
		for _, e := range entries {
			if hs != nil && e.Treatment == layer.TreatmentLinked && strings.HasPrefix(e.Reason, "history group ") {
				// A member's history entry (spec 003, FR-021).
				switch e.Status {
				case layer.StatusLinkReplacedByFile:
					out = append(out, Finding{Profile: id, Message: fmt.Sprintf("history entry %s is a real entry instead of a link to the history group %s store: the profile started its own history again", e.Entry, hs.Name()),
						Fix: fmt.Sprintf("aprofile sync --relink (backs it up and asks first), or merge it with: aprofile edit %s --group %s", id, hs.Name())})
				case layer.StatusWrongHistoryLink:
					out = append(out, Finding{Profile: id, Message: fmt.Sprintf("history entry %s links somewhere other than the history group %s store (%s)", e.Entry, hs.Name(), hs.EntryPath(e.Entry)),
						Fix: "aprofile sync (relinks it)"})
				}
				continue
			}
			switch e.Status {
			case layer.StatusLinkReplacedByFile:
				out = append(out, Finding{Profile: id, Message: fmt.Sprintf("the profile stopped sharing %s: the link was replaced by a real file", e.Entry),
					Fix: "aprofile sync --relink (backs the file up and asks first)"})
			case layer.StatusKeptFromUpgrade:
				out = append(out, Finding{Profile: id, Severity: SeverityInfo,
					Message: fmt.Sprintf("%s is the profile's own from before share levels and is kept, not shared", e.Entry),
					Fix:     "keep it, or share the default setup's with: aprofile sync --relink (backs it up and asks first)"})
			case layer.StatusLeakingLink:
				if e.Category != layer.CategoryDirectory && isGlobMatch(def, e.Entry) {
					out = append(out, Finding{Profile: id, Message: fmt.Sprintf("%s entry %q is a link (leaks across profiles)", e.Category, e.Entry), Fix: "run: aprofile sync --fix-links"})
				}
			}
		}
		if diff := layer.SettingsDiffer(entries); len(diff) > 0 && p.ShareLevel() == profile.ShareContent {
			out = append(out, Finding{Profile: id, Severity: SeverityInfo,
				Message: fmt.Sprintf("settings differ from the default setup: %s", strings.Join(diff, ", ")),
				Fix:     "aprofile settings pull " + id + " --dry-run (to refresh)"})
		}
	}
	for _, he := range def.HomeEscapes {
		out = append(out, Finding{Profile: id, Severity: SeverityInfo,
			Message: fmt.Sprintf("%s (%s) is read from $HOME: shared with every profile; no share level can separate this", he.Path, he.What)})
	}
	if p.ShareLevel() == profile.ShareAll && len(p.HookSets) > 0 {
		// Only a hand-edited file gets here: attaching a set to an all profile fails
		// (FR-027). The sets have no effect, so say so instead of staying silent.
		out = append(out, Finding{Profile: id, Severity: SeverityInfo,
			Message: fmt.Sprintf("hook sets %s are attached but ignored: share level all uses the hooks of the default setup", strings.Join(p.HookSets, ", ")),
			Fix:     "aprofile edit " + id + " --share content (to use them), or remove hook_sets from the profile file"})
	}
	if def.Hooks == nil || p.ShareLevel() == profile.ShareAll {
		// Spec 009 FR-009: a decline stranded here (a level change to all, a hook
		// location removed from the definition) can never silence a gap finding;
		// it is moot, whatever the hook locations hold (US3 scenario 4).
		return append(out, strandedDeclineFindings(p)...)
	}
	rec, err := hooksets.LoadRecord(paths.ManagedHooksPath(p.Harness, p.Name))
	if err != nil {
		return append(out, Finding{Profile: id, Message: err.Error(), Fix: "remove the record file; the next sync rewrites it"})
	}
	hp, err := hooksets.PlanHooks(def, p, lib, rec, configDir, hooksets.PlanOptions{})
	if err != nil {
		return append(out, Finding{Profile: id, Message: "hook sets: " + err.Error(), Fix: "correct the file"})
	}
	for _, m := range hp.MissingSets {
		out = append(out, Finding{Profile: id, Message: fmt.Sprintf("hook set %q is referenced but missing from %s", m, paths.HooksDir()),
			Fix: "restore the set, or remove it with: aprofile edit " + id + " --hook-sets <others>"})
	}
	for _, m := range hp.InvalidSets {
		out = append(out, Finding{Profile: id, Message: m, Fix: "correct the hook set's body for this harness"})
	}
	for _, m := range hp.MissingScripts {
		out = append(out, Finding{Profile: id, Message: m, Fix: "create the script or correct the hook set"})
	}
	for _, d := range hp.Divergences {
		out = append(out, Finding{Profile: id, Message: d.String(), Fix: "aprofile hook-sets reapply " + id + " --dry-run"})
	}
	// Spec 009: default-setup hook gaps (FR-001) and ineffective declines
	// (FR-009). The gap evaluation reads the profile's hook location only after
	// PlanHooks accepted it, so a malformed file is reported once, by the check
	// above.
	return append(out, hookGapFindings(def, p, lib, configDir, defaults)...)
}

// canReceiveGaps reports whether doctor can produce gap findings for the
// profile (FR-001, FR-004): a content profile of a harness with an event-groups
// hook location.
func canReceiveGaps(def *harness.Definition, p *profile.Profile) bool {
	return def.Hooks != nil && def.Hooks.Form == harness.HookFormEventGroups && p.ShareLevel() == profile.ShareContent
}

// hookEntries is one harness's default-setup hook entries, or the read error.
type hookEntries struct {
	entries []hooksets.HookEntry
	err     error
}

// defaultEntriesCache reads a harness's default-setup hook entries once per
// doctor run (plan.md Performance Goals), error included, so a harness with
// several content profiles reads the default location once and every profile of
// the run judges the same snapshot. A memoized read error is also reported once
// per harness: the malformed file is a harness-level condition, not a
// per-profile one (missingHookFindings' pattern).
type defaultEntriesCache struct {
	m        map[string]hookEntries
	reported map[string]bool
}

func newDefaultEntriesCache() *defaultEntriesCache {
	return &defaultEntriesCache{m: map[string]hookEntries{}, reported: map[string]bool{}}
}

func (c *defaultEntriesCache) get(def *harness.Definition) ([]hooksets.HookEntry, error) {
	if v, ok := c.m[def.Name]; ok {
		return v.entries, v.err
	}
	entries, err := hooksets.ReadDefaultEntries(def)
	c.m[def.Name] = hookEntries{entries: entries, err: err}
	return entries, err
}

// reportOnce reports whether the harness's memoized read error should become a
// finding now: once per doctor run, since one shared default file backs every
// profile of the harness.
func (c *defaultEntriesCache) reportOnce(def *harness.Definition) bool {
	if c.reported[def.Name] {
		return false
	}
	c.reported[def.Name] = true
	return true
}

// strandedDeclineFindings reports every decline of a profile that cannot receive
// gap findings as moot (FR-009, US3 scenario 4): no finding it could silence
// exists anymore.
func strandedDeclineFindings(p *profile.Profile) []Finding {
	var out []Finding
	for _, ine := range hooksets.IneffectiveDeclines(nil, nil, nil, nil, p.DeclinedHooks, false) {
		out = append(out, declineFinding(p.ID(), ine,
			"this profile can no longer receive hook gap findings (its share level or hook form changed)"))
	}
	return out
}

// hookGapFindings reports the spec 009 information findings of one profile: each
// default-setup entry neither in the profile nor in an applying set (FR-001), and
// each decline that went stale or moot (FR-009). A malformed default hook
// location is one problem finding per harness naming the file; doctor completes.
func hookGapFindings(def *harness.Definition, p *profile.Profile, lib map[string]*hooksets.Set, configDir string, defaults *defaultEntriesCache) []Finding {
	var out []Finding
	id := p.ID()
	if !canReceiveGaps(def, p) {
		// A none profile, or a files-form hook location: no gap finding can exist
		// (FR-004), so every recorded decline is moot (FR-009).
		return append(out, strandedDeclineFindings(p)...)
	}
	hookFile := def.Hooks.File()
	if _, _, linked := layer.FirstLink(configDir, hookFile); linked && !layer.BelowIntendedLink(def, configDir, hookFile) {
		// The hook file belongs to the place a leaking link leads to, often the default
		// setup itself: it says nothing about this profile. linkedParentFindings reports the
		// link, and nothing below it is reported on its own (spec 010 FR-003).
		return out
	}
	defaultEntries, err := defaults.get(def)
	if err != nil {
		// The malformed default file is harness-level (one shared file): report it
		// once per run, without a profile tag (missingHookFindings' pattern).
		if defaults.reportOnce(def) {
			return []Finding{{Message: err.Error(), Fix: "correct the file"}}
		}
		return nil
	}
	profileEntries, err := hooksets.ReadProfileEntries(def, configDir)
	if err != nil {
		return []Finding{{Profile: id, Message: err.Error(), Fix: "correct the file"}}
	}
	applying, _ := hooksets.ApplyingSets(def, lib, p)
	for _, g := range hooksets.Gaps(def, defaultEntries, profileEntries, applying, p.DeclinedHooks) {
		out = append(out, Finding{
			Profile:  id,
			Severity: SeverityInfo,
			Message:  fmt.Sprintf("the default setup's hook %s is neither in this profile nor placed by an applying hook set", hooksets.EntryText(g)),
			Fix: fmt.Sprintf("decline it for this profile: %s; or accept it: put the entry into a hook set that applies to the profile, then run: aprofile sync",
				hooksets.DeclineCommand(id, g)),
			HookGap: &HookGap{Kind: "gap", Event: g.Event, Matcher: g.Matcher, Command: g.Command},
		})
	}
	if fi, err := os.Lstat(filepath.Join(configDir, filepath.FromSlash(hookFile))); err == nil && fi.Mode()&os.ModeSymlink != 0 && !def.LinksHookFile(string(p.ShareLevel())) {
		// The next sync replaces this link with the profile's own file, and the hooks
		// behind it are gone from the profile: they make no decline moot.
		profileEntries = nil
	}
	for _, ine := range hooksets.IneffectiveDeclines(def, defaultEntries, profileEntries, applying, p.DeclinedHooks, true) {
		reason := "the entry is covered by the profile's hook location or an applying hook set"
		if ine.Kind == "stale" {
			reason = "the default setup no longer holds it"
		}
		out = append(out, declineFinding(id, ine, reason))
	}
	return out
}

// declineFinding renders one stale or moot decline finding with the paste-ready
// undecline command as its fix (FR-009).
func declineFinding(id string, ine hooksets.Ineffective, reason string) Finding {
	d := ine.Decline
	return Finding{
		Profile:  id,
		Severity: SeverityInfo,
		Message: fmt.Sprintf("the declined default-setup hook %s is %s: %s",
			hooksets.EntryText(hooksets.HookEntry{Event: d.Event, Matcher: d.Matcher, Command: d.Command}), ine.Kind, reason),
		Fix:     hooksets.UndeclineCommand(id, d),
		HookGap: &HookGap{Kind: ine.Kind, Event: d.Event, Matcher: d.Matcher, Command: d.Command},
	}
}

// isGlobMatch reports whether an entry is classified by a glob rule (named rules
// are covered by isolationFindings).
func isGlobMatch(def *harness.Definition, entry string) bool {
	r := layer.Classify(def, entry)
	return r.Rule != nil && r.Rule.IsGlob()
}

// pathFindings reports when aprofile's bin dir is not on the current PATH, so wrappers
// would not be found in new shells (FR-044).
func pathFindings(binDir string) []Finding {
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if d != "" && wrapper.SameDir(d, binDir) {
			return nil
		}
	}
	return []Finding{{
		Message: fmt.Sprintf("bin dir %s is not on PATH; wrappers will not be found", binDir),
		Fix:     "run: aprofile sync (it adds a PATH block), or add the dir to PATH by hand",
	}}
}

// binaryFindings reports a missing harness binary (FR-044): the wrapper would print a
// clear error when started, but doctor surfaces it ahead of time.
func binaryFindings(def *harness.Definition, id string) []Finding {
	if _, err := exec.LookPath(def.Binary); err != nil {
		return []Finding{{
			Profile: id,
			Message: fmt.Sprintf("harness binary %q is not installed", def.Binary),
			Fix:     "install the harness, or the wrapper will fail when started",
		}}
	}
	return nil
}

// wrapperFindings reports a missing or stale wrapper and wrapper shadowing (FR-044,
// FR-006b). It renders what sync would write (weaving in hookEnv, the exec-hook env
// output, as sync does) and compares it to the on-disk wrapper, so "stale" here
// matches what sync would regenerate. A failing env operation (hookErr) is reported
// with the hook's error; a hook that is not installed is reported once per harness by
// missingHookFindings.
func wrapperFindings(paths *config.Paths, def *harness.Definition, p *profile.Profile, hookEnv []harness.EnvVar, hookErr error) []Finding {
	var out []Finding
	wrapperName := def.WrapperName(p.Name)
	path := filepath.Join(paths.BinDir, wrapperName)

	existing, readErr := os.ReadFile(path)
	if readErr != nil {
		out = append(out, Finding{Profile: p.ID(), Message: fmt.Sprintf("wrapper %q is missing", wrapperName), Fix: "run: aprofile sync"})
	}

	// Shadowing: a same-named executable earlier on PATH than the bin dir wins (FR-044).
	if shadow, ok := wrapper.ShadowedBy(paths.BinDir, wrapperName); ok {
		out = append(out, Finding{
			Profile: p.ID(),
			Message: wrapper.ShadowMessage(wrapperName, shadow),
			Fix:     wrapper.ShadowFix,
		})
	}

	if readErr != nil {
		return out
	}

	// A profile that does not fit its definition is not rendered by sync, so its
	// wrapper is not stale in a way sync fixes; fitFindings names the fix.
	if wrapper.AuthKindIssue(p, def) != nil {
		return out
	}

	// Stale: render what sync would write and compare.
	if errors.Is(hookErr, harness.ErrHookNotFound) {
		return out // reported once per harness by missingHookFindings
	}
	if hookErr != nil {
		return append(out, Finding{Profile: p.ID(),
			Message: fmt.Sprintf("cannot tell whether wrapper %q is stale: %v", wrapperName, hookErr),
			Fix:     hookFix(def, "env")})
	}
	want, err := wrapper.ExpectedWith(p, def, paths.ProfileConfigDir(p.Harness, p.Name), hookEnv)
	switch {
	case err != nil:
		out = append(out, Finding{Profile: p.ID(),
			Message: fmt.Sprintf("cannot tell whether wrapper %q is stale: %v", wrapperName, err),
			Fix:     "run: aprofile sync"})
	case string(existing) != want:
		out = append(out, Finding{Profile: p.ID(), Message: fmt.Sprintf("wrapper %q is stale", wrapperName), Fix: "run: aprofile sync"})
	}
	return out
}

// fitFindings reports, as problems, where a hand-edited profile does not fit its
// definition (FR-006): an auth kind the definition does not declare (sync refuses
// the profile), a model or endpoint the harness has no variable for, and a yolo or
// flavor setting the harness does not take (spec 007 FR-014); the wrapper drops
// each of the latter.
func fitFindings(def *harness.Definition, p *profile.Profile) []Finding {
	var out []Finding
	for _, fi := range wrapper.FitIssues(p, def) {
		out = append(out, Finding{Profile: p.ID(), Message: fi.Message, Fix: fi.Fix})
	}
	return out
}

// leftoverFindings reports every aprofile-marked wrapper in the bin dir that belongs
// to no existing profile (FR-006b): remove and rename leave the old wrapper until
// the next sync removes it. Files without the marker are never reported.
func leftoverFindings(binDir string, set *harness.Set, profiles []*profile.Profile, failures []profile.LoadFailure) []Finding {
	keys := make([]harness.ProfileKey, 0, len(profiles)+len(failures))
	for _, p := range profiles {
		keys = append(keys, harness.ProfileKey{Harness: p.Harness, Name: p.Name})
	}
	for _, f := range failures {
		keys = append(keys, harness.ProfileKey{Harness: f.Harness, Name: f.Name})
	}
	names, err := wrapper.LeftoversFor(binDir, set, keys)
	if err != nil {
		return []Finding{{Message: fmt.Sprintf("cannot read bin dir %s: %v", binDir, err), Fix: "check the directory's permissions"}}
	}
	var out []Finding
	for _, n := range names {
		out = append(out, Finding{
			Message: fmt.Sprintf("leftover wrapper %s in %s belongs to no profile (left by remove or rename)", n, binDir),
			Fix:     "aprofile sync",
		})
	}
	return out
}

// hookFix names how to look into a failing exec-hook operation.
func hookFix(def *harness.Definition, op string) string {
	bin := harness.HookExecutable(def.Name)
	return fmt.Sprintf("check %s: run it by hand (printf 'harness=%s\\n' | %s %s), fix it, or remove %s from exec_hook.operations in a harnesses.d override",
		bin, def.Name, bin, op, op)
}

// missingHookFindings reports, once per harness that has profiles, a declared exec
// hook whose executable is not on PATH (FR-011, FR-044): sync cannot render the
// wrapper (env), the wrapper refuses to start (pre-launch), the config is not
// written (write-config), and show and doctor cannot tell the login state
// (auth-status). A login falls back to login_command.
func missingHookFindings(set *harness.Set, profiles []*profile.Profile) []Finding {
	var out []Finding
	seen := map[string]bool{}
	for _, p := range profiles {
		def, ok := set.Get(p.Harness)
		if !ok || seen[def.Name] || def.ExecHook == nil || len(def.ExecHook.Operations) == 0 {
			continue
		}
		seen[def.Name] = true
		bin := harness.HookExecutable(def.Name)
		if _, err := exec.LookPath(bin); err == nil {
			continue
		}
		ops := def.ExecHook.Operations
		out = append(out, Finding{
			Message: fmt.Sprintf("%s: exec hook %s is not on PATH; the definition declares its operations %s",
				def.Name, bin, strings.Join(ops, ", ")),
			Fix: fmt.Sprintf("install %s on PATH, or remove the operations from exec_hook.operations in a harnesses.d override for %s", bin, def.Name),
		})
	}
	return out
}

// referenceFindings reports secret references that cannot be resolved now (FR-028a,
// FR-044): an env variable that is unset/empty or a file that is missing, unreadable or
// empty. It reports only the reference text and the reason, never a resolved value
// (FR-028, SC-006).
func referenceFindings(p *profile.Profile) []Finding {
	var out []Finding
	for v, ref := range p.AuthRefs {
		if _, err := secret.Resolve(ref); err != nil {
			out = append(out, Finding{
				Profile: p.ID(),
				Message: fmt.Sprintf("auth variable %s: %v", v, err),
				Fix:     "set the environment variable or file, or correct the reference",
			})
		}
	}
	for _, e := range p.ExtraEnv {
		if e.Literal || !secret.IsReference(e.Value) {
			continue
		}
		ref, err := secret.ParseReference(e.Value)
		if err != nil {
			continue // already reported by profile validation on load
		}
		if _, err := secret.Resolve(ref); err != nil {
			out = append(out, Finding{
				Profile: p.ID(),
				Message: fmt.Sprintf("extra env %s: %v", e.Name, err),
				Fix:     "set the environment variable or file, or correct the reference",
			})
		}
	}
	return out
}

// authStatusFindings reports the exec-hook auth-status result where the hook implements
// it (FR-011, FR-044). status=ok yields no finding; missing/unknown and any hook failure
// are reported. A hook that is not installed is reported once per harness by
// missingHookFindings.
func authStatusFindings(def *harness.Definition, configDir string, p *profile.Profile) []Finding {
	st, err := harness.RunAuthStatusHook(def, launch.HookContextFor(p, configDir))
	if err != nil {
		return []Finding{{Profile: p.ID(), Message: "auth-status hook failed: " + err.Error(), Fix: hookFix(def, "auth-status")}}
	}
	switch st.Status {
	case "missing":
		return []Finding{{Profile: p.ID(), Message: "auth-status: credentials missing" + detailSuffix(st.Detail), Fix: "run: aprofile login " + p.ID()}}
	case "unknown":
		return []Finding{{Profile: p.ID(), Message: "auth-status: unknown" + detailSuffix(st.Detail), Fix: "verify the profile's login"}}
	default:
		return nil
	}
}

func detailSuffix(detail string) string {
	if detail == "" {
		return ""
	}
	return " (" + detail + ")"
}

// linkedParentFindings reports each leaking link above entries of the profile once
// (spec 010 FR-003). The other checks leave the entries below it out.
func linkedParentFindings(def *harness.Definition, configDir, id string, hist layer.HistoryMode) []Finding {
	var out []Finding
	for _, lp := range layer.LeakingParents(def, configDir, hist) {
		out = append(out, Finding{Profile: id,
			Message: fmt.Sprintf("directory %q is a symlink -> %s (everything below it leaks across profiles)", lp.Rel, lp.Target),
			Fix:     "run: aprofile sync --fix-links"})
	}
	return out
}

// isolationFindings reports the US2 isolation problems for one profile config dir:
// unclassified entries, state/credentials entries that are links (leaks), and, for a
// profile whose mixed files were seeded (share level all or content), seeded
// mixed-file keys that drifted from the default setup.
//
// hs is the profile's history group store (nil when isolated): a member's history
// entry that links to its store path is correct, not a leak (spec 003, research R7).
// A linked parent and the entries below it are left out (linkedParentFindings).
func isolationFindings(def *harness.Definition, configDir, id string, seeded bool, hs layer.HistoryStore) []Finding {
	var out []Finding
	defaultSetup := harness.ExpandHome(def.DefaultConfigLocation)
	linkedDirs := map[string]bool{}
	for _, lp := range layer.LeakingParents(def, configDir, layer.HistoryMode{Member: hs != nil, Store: hs}) {
		linkedDirs[lp.Rel] = true
	}

	// Unclassified entries (FR-018).
	if unc, err := layer.Unclassified(def, configDir); err == nil {
		for _, name := range unc {
			out = append(out, Finding{
				Profile: id,
				Message: fmt.Sprintf("unclassified config-dir entry %q", name),
				Fix:     "classify it in the harness definition, or remove it from the config dir",
			})
		}
	}

	for i := range def.Classification {
		rule := &def.Classification[i]
		if strings.ContainsAny(rule.Entry, "*?[") {
			continue
		}
		rel := strings.TrimSuffix(rule.Entry, "/")
		entryPath := filepath.Join(configDir, filepath.FromSlash(rel))
		if _, _, below := layer.FirstLink(configDir, rel); below || linkedDirs[rel] {
			continue
		}

		switch rule.Layer {
		case harness.LayerState, harness.LayerCredentials, harness.LayerOwned, harness.LayerMixed:
			if rule.Layer == harness.LayerMixed {
				if fi, err := os.Lstat(entryPath); err == nil && fi.Mode()&os.ModeSymlink != 0 {
					target, _ := os.Readlink(entryPath)
					out = append(out, Finding{Profile: id, Message: fmt.Sprintf("mixed entry %q is a symlink -> %s (leaks across profiles)", rule.Entry, target), Fix: "run: aprofile sync --fix-links"})
					continue
				}
				if seeded {
					out = append(out, mixedDrift(def, rule, rel, entryPath, id)...)
				}
				continue
			}
			// A state/owned/credentials entry must be a real per-profile entry; a
			// symlink leaks data across profiles (FR-014/015/016).
			fi, err := os.Lstat(entryPath)
			if err != nil || fi.Mode()&os.ModeSymlink == 0 {
				continue
			}
			target, _ := os.Readlink(entryPath)
			if hs != nil && rule.History {
				// A member's history link: shareFindings reports a link to the wrong
				// place with the history-specific fix (plain sync relinks it).
				continue
			}
			msg := fmt.Sprintf("%s entry %q is a symlink -> %s (leaks across profiles)", rule.Layer, rule.Entry, target)
			if leaksToDefault(target, defaultSetup) || leaksToDefault(target, def.DefaultPath(rel)) {
				msg = fmt.Sprintf("%s entry %q leaks to the shared default setup (%s)", rule.Layer, rule.Entry, target)
			}
			out = append(out, Finding{Profile: id, Message: msg, Fix: "run: aprofile sync --fix-links"})

		}
	}
	return out
}

// mixedDrift reports, as information, every seeded key of a mixed file (not owned,
// credentials or state) whose value differs from the default setup (FR-013, FR-044).
func mixedDrift(def *harness.Definition, rule *harness.EntryRule, rel, entryPath, id string) []Finding {
	profileFile, err1 := os.ReadFile(entryPath)
	defaultFile, err2 := os.ReadFile(def.DefaultPath(rel))
	if err1 != nil || err2 != nil {
		return nil
	}
	drift, err := layer.MixedSeededDrift(rule, profileFile, defaultFile, strings.ToLower(filepath.Ext(rel)))
	if err != nil {
		return nil
	}
	var out []Finding
	for _, key := range drift {
		out = append(out, Finding{
			Severity: SeverityInfo,
			Profile:  id,
			Message:  fmt.Sprintf("mixed file %q seeded key %q differs from the default setup", rule.Entry, key),
			Fix:      "reconcile the key with the default setup or accept the profile's value",
		})
	}
	return out
}

// leaksToDefault reports whether a symlink target points into the default setup.
func leaksToDefault(target, defaultSetup string) bool {
	if target == "" || defaultSetup == "" {
		return false
	}
	t := filepath.Clean(target)
	d := filepath.Clean(defaultSetup)
	return t == d || strings.HasPrefix(t, d+string(filepath.Separator))
}

// groupFindings reports the installation-wide history group conditions (spec 003,
// FR-021): a missing store of a non-home group (problem) and kept stores of
// deleted groups (information).
func groupFindings(groups *history.Manager, set *harness.Set) []Finding {
	var out []Finding
	for _, def := range set.All() {
		if !def.SupportsGroups() {
			continue
		}
		list, err := groups.List(def.Name)
		if err != nil {
			continue
		}
		for _, g := range list {
			if g.Builtin {
				continue
			}
			if _, err := os.Stat(g.Store); os.IsNotExist(err) {
				out = append(out, Finding{Message: fmt.Sprintf("history group %s: its store %s is missing; the history it held is gone", g.ID(), g.Store),
					Fix: "aprofile sync (recreates the store's entries empty)"})
			}
		}
		for _, kept := range groups.KeptStores(def.Name) {
			out = append(out, Finding{Severity: SeverityInfo, Message: fmt.Sprintf("kept store of a deleted history group of %s: %s", def.Name, kept),
				Fix: "move or remove it by hand when you no longer need its history"})
		}
	}
	return out
}

// historyPermissionFindings reports, as information, a history group member whose
// settings hold none of the rules the definition declares for a linked history
// entry (history_link_permissions): the harness then asks before each write
// through the link. Only the rendered rules count, not broader ones that would
// also cover the store.
func historyPermissionFindings(def *harness.Definition, id, configDir string, hs layer.HistoryStore) []Finding {
	if hs == nil || len(def.HistoryLinkPermissions) == 0 {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var out []Finding
	for _, hp := range def.HistoryLinkPermissions {
		if r := layer.Classify(def, hp.Entry); r.Rule == nil || !r.Rule.History {
			continue // reclassified by an override: the entry is not linked
		}
		rules := hp.RenderRules(hs.EntryPath(hp.Entry), home)
		if len(rules) == 0 {
			continue
		}
		if _, _, below := layer.FirstLink(configDir, hp.File()); below {
			continue // another place's settings
		}
		path := filepath.Join(configDir, filepath.FromSlash(hp.File()))
		present, err := jsonStringList(path, hp.Key())
		if err != nil {
			continue // an unreadable or invalid file is not this check's to report
		}
		if containsAny(present, rules) {
			continue
		}
		if real, err := filepath.EvalSymlinks(path); err == nil {
			path = real
		}
		out = append(out, Finding{Profile: id, Severity: SeverityInfo,
			Message: fmt.Sprintf("history entry %s links to the history group %s store, and %s has no rule for it: %s", hp.Entry, hs.Name(), hp.Location, hp.Why),
			Fix:     fmt.Sprintf("add %q to %s in %s", rules[0], hp.Key(), path)})
	}
	return out
}

// jsonStringList returns the strings of the list at a dotted key path of a JSON
// file. A missing file, key or list yields none.
func jsonStringList(path, key string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	for k := range strings.SplitSeq(key, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, nil
		}
		v = m[k]
	}
	list, _ := v.([]any)
	var out []string
	for _, e := range list {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out, nil
}

func containsAny(have, want []string) bool {
	for _, w := range want {
		if slices.Contains(have, w) {
			return true
		}
	}
	return false
}

// setAsideFindings lists a profile's set-aside history as information (FR-021).
func setAsideFindings(paths *config.Paths, p *profile.Profile) []Finding {
	runs, err := history.ListSetAside(paths, p.Harness, p.Name)
	if err != nil {
		return nil
	}
	var out []Finding
	for _, r := range runs {
		out = append(out, Finding{Profile: p.ID(), Severity: SeverityInfo,
			Message: fmt.Sprintf("set-aside history from a history group join: %s (%d items); the harness never reads it", r.Dir, len(r.Items)),
			Fix:     "move items back by hand if you need them; aprofile remove --purge deletes it with the profile"})
	}
	return out
}

// flavorFolderFindings reports, as information, each flavor variable that the env
// block of the folder's settings file also sets (spec 007 FR-021): the harness
// applies the file's value over the one the wrapper sets for the flavor. Names
// only, never values. Flavor settings the harness does not take are problems,
// reported through fitFindings.
func flavorFolderFindings(def *harness.Definition, p *profile.Profile, configDir string) []Finding {
	var out []Finding
	leftOut := func(name string) bool { return wrapper.FlavorVarReason(p, def, name) != "" }
	for _, o := range launch.FlavorFolderOverrides(p, def, launch.ReadDoc(def, configDir), leftOut) {
		out = append(out, Finding{Profile: p.ID(), Severity: SeverityInfo, Message: o.Text(), Fix: o.Fix(p.ID())})
	}
	return out
}

// launchFindings reports the profile folder's launch settings (spec 004 FR-020 to
// FR-020b): as information whether it is self-contained and each wrapper-only
// setting with its reason; as problems a stale folder and launch entries aprofile
// did not place. Names only, never values. hookEnv and hookErr are the exec hook's
// env output the wrapper check uses too.
func launchFindings(paths *config.Paths, def *harness.Definition, p *profile.Profile, configDir string, hookEnv []harness.EnvVar, hookErr error) []Finding {
	id := p.ID()
	st, err := launch.StatusWith(p, def, configDir, paths.ManagedLaunchPath(p.Harness, p.Name), hookEnv, hookErr)
	if err != nil {
		return []Finding{{Profile: id, Message: fmt.Sprintf("cannot tell whether the profile folder is current: %v", err),
			Fix: "fix the file, then run: aprofile sync"}}
	}
	f := st.Folder()
	out := []Finding{{Profile: id, Severity: SeverityInfo, Message: "profile folder: " + f.StatusText(),
		Fix: "details: aprofile show " + id}}
	for _, w := range f.WrapperOnly {
		if w.BelowLeakingLink() {
			continue // linkedParentFindings reports the link
		}
		fix := "start the profile through its wrapper " + def.WrapperName(p.Name) + " to apply it"
		if w.Setting == launch.KindAuthClearing && w.Reason == launch.ReasonShareAll {
			// Spec 005 FR-005: the folder of a login profile at share level all cannot
			// neutralize exported provider switches and keys.
			fix = "start the profile through its wrapper " + def.WrapperName(p.Name) +
				", or give it its own settings: aprofile edit " + id + " --share content"
		}
		out = append(out, Finding{Profile: id, Severity: SeverityInfo,
			Message: fmt.Sprintf("%s is wrapper-only: %s", w.SettingName(), launch.ReasonText(w.Reason, p, def)),
			Fix:     fix})
	}
	if st.Sync == launch.SyncStale {
		out = append(out, Finding{Profile: id, Message: "profile folder is stale", Fix: "run: aprofile sync"})
	}
	for _, e := range st.Unplaced {
		msg, fix, _ := st.UnplacedText(e)
		out = append(out, Finding{Profile: id, Message: msg, Fix: fix})
	}
	return out
}
