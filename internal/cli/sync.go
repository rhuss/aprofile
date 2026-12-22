package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/rhuss/aprofile/internal/config"
	exportpkg "github.com/rhuss/aprofile/internal/export"
	"github.com/rhuss/aprofile/internal/layer"
	syncpkg "github.com/rhuss/aprofile/internal/sync"
)

// syncJSON is the `sync --json` schema (FR-041), documented in
// specs/001-aprofile-standalone-profile-cli/contracts/cli.md. With --dry-run it is
// the plan; without it, what the sync did.
type syncJSON struct {
	FormatVersion   int                   `json:"format_version"`
	DryRun          bool                  `json:"dry_run"`
	Changed         bool                  `json:"changed"`
	Profiles        []syncpkg.ProfilePlan `json:"profiles"`
	WrappersRemoved []string              `json:"wrappers_removed"`
	Registry        syncRegistryJSON      `json:"registry"`
	Path            syncPathJSON          `json:"path"`
	ExportTargets   []syncExportRunJSON   `json:"export_targets"`
	Problems        []string              `json:"problems"`
	Notes           []string              `json:"notes"`
	// PrivateDirs lists the private data directories sync closed for group and others
	// (spec 010), left out when there is none.
	PrivateDirs []syncPrivateDirJSON `json:"private_dirs,omitempty"`
}

type syncPrivateDirJSON struct {
	Path    string `json:"path"`
	OldMode string `json:"old_mode"`
	NewMode string `json:"new_mode"`
}

// syncExportRunJSON is one export target's outcome in `sync --json` (spec 008,
// FR-007; added additively to the documented schema). ExitCode is the command's
// own exit status whenever a process ran (-1 on a signal kill): the contract's
// exit_code, so consumers never parse Go error text.
type syncExportRunJSON struct {
	Target   string `json:"target"`
	Status   string `json:"status"` // ok, failed or timeout
	ExitCode int    `json:"exit_code"`
	Error    string `json:"error,omitempty"`
	Output   string `json:"output,omitempty"`
}

type syncRegistryJSON struct {
	Path    string   `json:"path"`
	Changed bool     `json:"changed"`
	Removed []string `json:"removed"`
}

type syncPathJSON struct {
	Action      string `json:"action"`
	RCFile      string `json:"rc_file,omitempty"`
	Changed     bool   `json:"changed"`
	NeedsManual bool   `json:"needs_manual"`
	Reason      string `json:"reason,omitempty"`
	Manual      string `json:"manual,omitempty"`
}

func syncReport(res *syncpkg.Result, dryRun bool) syncJSON {
	nonNil := func(s []string) []string {
		if s == nil {
			return []string{}
		}
		return s
	}
	out := syncJSON{
		FormatVersion:   schemaVersion,
		DryRun:          dryRun,
		Changed:         res.Changed(),
		Profiles:        res.Profiles,
		WrappersRemoved: nonNil(res.WrappersRemoved),
		Registry:        syncRegistryJSON{Path: res.RegistryPath, Changed: res.RegistryChanged, Removed: nonNil(res.RegistryRemoved)},
		Path: syncPathJSON{Action: res.Path.Action, RCFile: res.Path.RCFile, Changed: res.Path.Changed,
			NeedsManual: res.Path.NeedsManual(), Reason: res.Path.Reason, Manual: res.Path.Manual},
		ExportTargets: exportRunsJSON(res.ExportRuns),
		Problems:      nonNil(res.Problems),
		Notes:         nonNil(res.Notes),
	}
	for _, d := range res.PrivateDirs {
		out.PrivateDirs = append(out.PrivateDirs, syncPrivateDirJSON{Path: d.Path, OldMode: config.Octal(d.OldMode), NewMode: config.Octal(d.NewMode)})
	}
	if out.Profiles == nil {
		out.Profiles = []syncpkg.ProfilePlan{}
	}
	return out
}

// exportRunsJSON renders the target outcomes for `sync --json`; an empty array
// when nothing ran (the field is additive and always present).
func exportRunsJSON(runs []exportpkg.ExportRun) []syncExportRunJSON {
	out := make([]syncExportRunJSON, 0, len(runs))
	for _, r := range runs {
		e := syncExportRunJSON{Target: r.Target, Status: r.Status, ExitCode: r.ExitCode}
		if r.Err != nil {
			e.Error = r.Err.Error()
		}
		if r.Status != exportpkg.StatusOK && r.Output != "" {
			e.Output = r.Output
		}
		out = append(out, e)
	}
	return out
}

func newSyncCmd() *cobra.Command {
	var opts syncpkg.Options
	var yes, asJSON bool
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Write wrappers, prepare config dirs, write the registry, and manage PATH",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runSync(cmd, opts, yes, asJSON)
		},
	}
	fl := cmd.Flags()
	fl.BoolVar(&opts.DryRun, "dry-run", false, "list the changes without making them")
	fl.BoolVar(&opts.RequirePath, "require-path", false, "exit non-zero if the bin dir could not be put on PATH")
	fl.BoolVar(&opts.RemovePath, "remove-path", false, "remove aprofile's PATH block from the shell startup file")
	fl.BoolVar(&opts.FixLinks, "fix-links", false, "replace a leaking link (a state or credentials entry, or a directory above entries) with an empty private entry; earlier data stays in the link target")
	fl.BoolVar(&opts.Relink, "relink", false, "relink entries a harness replaced with a real file (backs the file up and asks first)")
	fl.BoolVar(&yes, "yes", false, "with --relink: confirm without asking (required off a terminal)")
	fl.BoolVar(&asJSON, "json", false, "emit the changes (with --dry-run: the planned changes) as machine-readable JSON")
	fl.StringVar(&opts.ExportTarget, "export", "", "run only this export target after the sync (every configured target when omitted); never limits what the sync rebuilds")
	return cmd
}

func runSync(cmd *cobra.Command, opts syncpkg.Options, yes, asJSON bool) error {
	a, err := newApp(cmd)
	if err != nil {
		return err
	}
	// Spec 008 FR-009: --export of a target no command is configured for fails
	// fast, before any rebuild, naming the configured targets. A typo should not
	// trigger a full sync. A malformed entry fails fast too, with its reason
	// (FR-010: it is a warned, skipped target at run time; here it never runs).
	if opts.ExportTarget != "" {
		if reason, invalid := a.settings.ExportInvalidProblem(opts.ExportTarget); invalid {
			return fmt.Errorf("export target %q is malformed in settings: %s (run aprofile doctor for the details)", opts.ExportTarget, reason)
		}
		if _, ok := a.settings.ExportCommand(opts.ExportTarget); !ok {
			if names := a.settings.ExportNames(); len(names) > 0 {
				return fmt.Errorf("no export target %q in settings; configured targets: %s", opts.ExportTarget, strings.Join(names, ", "))
			}
			return fmt.Errorf("no export target %q in settings; no exports are configured in settings.yaml", opts.ExportTarget)
		}
	} else if cmd.Flags().Changed("export") {
		// --export with an empty value (an unset shell variable, say) must
		// never silently mean "run every target" (review round 3).
		if names := a.settings.ExportNames(); len(names) > 0 {
			return fmt.Errorf("--export requires a target name (configured targets: %s)", strings.Join(names, ", "))
		}
		return fmt.Errorf("--export requires a target name (no exports are configured in settings.yaml)")
	}
	jsonOut := a.out
	if asJSON {
		// Keep stdout clean JSON: relink prompts and plans go to stderr.
		ac := *a
		ac.out = a.errOut
		a = &ac
	}
	var needConfirm []string
	if opts.Relink {
		// FR-021: show what will change, back up, and ask once per profile.
		opts.Confirm = func(id string, steps []layer.Step) bool {
			fmt.Fprintf(a.out, "relink in %s:\n", id)
			printPlan(a, steps)
			err := confirmOrYes(cmd, fmt.Sprintf("Back up and relink these entries of %s?", id), yes)
			if err != nil && err != errDeclined {
				needConfirm = append(needConfirm, id)
			}
			return err == nil
		}
		opts.Backup = func(h, n string, paths []string) (string, error) {
			dir, err := backupPaths(a.paths, h, n, paths, time.Now())
			if err == nil && dir != "" {
				fmt.Fprintf(a.out, "  backed up to %s\n", dir)
			}
			return dir, err
		}
	}
	// Spec 008 FR-007: failed target runs warn on stderr as they happen, in both
	// output modes; a succeeding target prints nothing. (Sync packages the
	// outcomes into Result.ExportRuns for `sync --json` regardless.)
	opts.ExportWarn = func(line string) {
		fmt.Fprintf(a.errOut, "aprofile: %s\n", line)
	}
	res, err := syncpkg.Run(a.paths, a.set, a.store, a.settings, opts)
	if err != nil {
		return err
	}

	if asJSON {
		if err := writeJSON(jsonOut, syncReport(res, opts.DryRun)); err != nil {
			return err
		}
		for _, p := range res.Problems {
			fmt.Fprintf(a.errOut, "aprofile: %s\n", p)
		}
		return syncExit(res, opts, needConfirm)
	}

	for _, c := range res.Changes {
		fmt.Fprintln(a.out, c)
	}
	switch res.Path.Action {
	case "added":
		fmt.Fprintf(a.out, "PATH: added aprofile's bin dir to %s (open a new shell to apply)\n", res.Path.RCFile)
	case "removed":
		fmt.Fprintf(a.out, "PATH: removed aprofile's block from %s\n", res.Path.RCFile)
	case "manual", "disabled":
		if res.Path.Reason != "" {
			fmt.Fprintf(a.errOut, "PATH: %s\n", res.Path.Reason)
		}
		fmt.Fprintf(a.errOut, "PATH: %s\n", res.Path.Manual)
	}
	for _, n := range res.Notes {
		fmt.Fprintf(a.errOut, "aprofile: note: %s\n", n)
	}
	for _, p := range res.Problems {
		fmt.Fprintf(a.errOut, "aprofile: %s\n", p)
	}

	// FR-022 (T097): a run with problems is never "up to date"; the summary counts
	// them (the problems themselves are listed above; --json carries the details).
	problems := ""
	if n := len(res.Problems); n > 0 {
		problems = fmt.Sprintf(", %d %s (see above)", n, plural(n, "problem", "problems"))
	}
	if opts.DryRun {
		if res.Changed() {
			fmt.Fprintln(a.out, "(dry-run) changes listed above"+problems)
		} else {
			fmt.Fprintln(a.out, "(dry-run) no changes"+problems)
		}
	} else if !res.Changed() {
		if problems != "" {
			fmt.Fprintln(a.out, "0 changes"+problems)
		} else {
			fmt.Fprintln(a.out, "already up to date (0 changes)")
		}
	}

	return syncExit(res, opts, needConfirm)
}

// syncExit maps a sync result to the exit status: non-zero on load problems
// (FR-022), on a relink that needs confirmation, and, only with --require-path, on
// every outcome that leaves the PATH setup to the user (FR-024).
func syncExit(res *syncpkg.Result, opts syncpkg.Options, needConfirm []string) error {
	if res.HasProblems() {
		return fmt.Errorf("sync completed with problems (see above)")
	}
	if len(needConfirm) > 0 {
		return exitErrorf(ExitNeedsConfirmation, "relink of %s needs confirmation; re-run with --relink --yes (the other sync changes were applied)", strings.Join(needConfirm, ", "))
	}
	if opts.RequirePath && res.Path.NeedsManual() {
		why := res.Path.Reason
		if why == "" && res.Path.Err != nil {
			why = res.Path.Err.Error()
		}
		return fmt.Errorf("could not put the bin dir on PATH: %s", why)
	}
	return nil
}

// plural picks the singular or plural noun for n.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
