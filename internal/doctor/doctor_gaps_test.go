package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/hooksets"
	"github.com/rhuss/aprofile/internal/profile"
	syncpkg "github.com/rhuss/aprofile/internal/sync"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 009: doctor's default-setup hook gap findings (FR-001 to FR-004, FR-010),
// their fix lines (FR-003), and the stale and moot decline findings (FR-009).
// The pure matching rules are table-driven in internal/hooksets/gaps_test.go;
// these tests run the whole doctor on temporary homes (research R9).

// rtkEntry is the hook the seeded Claude default setup holds: the spec's rtk
// scenario (User Story 1).
var rtkEntry = hookEntryOf("PreToolUse", "Bash", "~/.claude/hooks/rtk.sh")

func hookEntryOf(event, matcher, command string) hooksets.HookEntry {
	return hooksets.HookEntry{Event: event, Matcher: matcher, Command: command}
}

func gapsSetup(t *testing.T) (*config.Paths, *harness.Set, *profile.Store) {
	t.Helper()
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	testutil.SeedDefaults(t, h, "opencode")
	paths, _ := config.ResolvePaths()
	// A harness without a hook location (FR-004's boundary).
	testutil.WriteFile(t, filepath.Join(paths.HarnessesDir(), "nohooks.yaml"),
		"name: nohooks\nbinary: sh\nwrapper_prefix: nohooks\nconfig_env:\n  NOHOOKS_DIR: \".\"\n")
	set, _ := harness.Load(paths.HarnessesDir())
	if errs := set.Errors(); len(errs) > 0 {
		t.Fatalf("definition errors: %v", errs)
	}
	return paths, set, profile.NewStore(paths)
}

// gapFindingsOf returns the findings that carry the hook_gap field.
func gapFindingsOf(findings []Finding) []Finding {
	var out []Finding
	for _, f := range findings {
		if f.HookGap != nil {
			out = append(out, f)
		}
	}
	return out
}

// profileHooks writes the hooks key of a profile's settings.json.
func profileHooks(t *testing.T, dir, hooks string) {
	t.Helper()
	testutil.WriteFile(t, filepath.Join(dir, "settings.json"), `{"permissions": {}, "hooks":`+hooks+`}`)
}

// US1 scenario 1 / SC-001: every content profile of the harness missing the
// default setup's hook is reported once, as information, with the paste-ready
// decline fix line and the accept description (FR-003).
func TestDoctorReportsHookGaps(t *testing.T) {
	paths, set, store := gapsSetup(t)
	work := prepared(t, paths, set, store, "claude", "work", profile.ShareContent)
	_ = prepared(t, paths, set, store, "claude", "personal", profile.ShareContent)

	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	gaps := gapFindingsOf(findings)
	perProfile := map[string]int{}
	for _, f := range gaps {
		perProfile[f.Profile]++
	}
	// SC-001: both Claude content profiles appear, each exactly once.
	if len(perProfile) != 2 || perProfile["claude/work"] != 1 || perProfile["claude/personal"] != 1 {
		t.Fatalf("want one gap finding per content profile, got %v: %s", perProfile, dump(findings))
	}
	for _, f := range gaps {
		if f.Severity != SeverityInfo {
			t.Errorf("gap finding must be information, got %q: %+v", f.Severity, f)
		}
		if f.HookGap.Kind != "gap" || f.HookGap.Event != rtkEntry.Event || f.HookGap.Matcher != rtkEntry.Matcher || f.HookGap.Command != rtkEntry.Command {
			t.Errorf("hook_gap = %+v, want the rtk entry %+v", f.HookGap, rtkEntry)
		}
		if !strings.Contains(f.Message, "PreToolUse") || !strings.Contains(f.Message, "Bash") || !strings.Contains(f.Message, rtkEntry.Command) {
			t.Errorf("message must name event, matcher and command: %q", f.Message)
		}
		wantDecline := fmt.Sprintf("aprofile hook-sets decline %s --event 'PreToolUse' --matcher 'Bash' --command '~/.claude/hooks/rtk.sh'", f.Profile)
		if !strings.Contains(f.Fix, wantDecline) {
			t.Errorf("fix must carry the paste-ready decline command %q, got %q", wantDecline, f.Fix)
		}
		if !strings.Contains(f.Fix, "put the entry into a hook set that applies") || !strings.Contains(f.Fix, "aprofile sync") {
			t.Errorf("fix must describe the accept path, got %q", f.Fix)
		}
	}
	_ = work
}

// US1 scenario 2: an entry the profile's hook location already holds, whoever
// placed it, is covered and produces no finding.
func TestDoctorHookGapCoveredEntrySilent(t *testing.T) {
	paths, set, store := gapsSetup(t)
	work := prepared(t, paths, set, store, "claude", "work", profile.ShareContent)
	profileHooks(t, work, `{"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "~/.claude/hooks/rtk.sh"}]}]}`)

	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	if gaps := gapFindingsOf(findings); len(gaps) != 0 {
		t.Errorf("covered entry must be silent, got %s", dump(gaps))
	}
}

// US1 scenario 3: a changed command is a different entry; the default setup's
// entry is reported as missing.
func TestDoctorHookGapChangedCommandResurfaces(t *testing.T) {
	paths, set, store := gapsSetup(t)
	work := prepared(t, paths, set, store, "claude", "work", profile.ShareContent)
	profileHooks(t, work, `{"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "rtk-edited.sh"}]}]}`)

	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	gaps := gapFindingsOf(findings)
	if len(gaps) != 1 || gaps[0].HookGap.Command != rtkEntry.Command {
		t.Fatalf("want exactly the default setup's entry as a gap, got %s", dump(gaps))
	}
	if strings.Contains(gaps[0].Message, "rtk-edited.sh") {
		t.Errorf("the edited copy is not the missing entry: %q", gaps[0].Message)
	}
}

// US1 scenario 4 / SC-004: none and all profiles, harnesses without a hook
// location and files-form hook locations produce zero gap findings.
func TestDoctorHookGapBoundaries(t *testing.T) {
	paths, set, store := gapsSetup(t)
	_ = prepared(t, paths, set, store, "claude", "noneprof", profile.ShareNone)
	_ = prepared(t, paths, set, store, "claude", "allprof", profile.ShareAll)
	_ = prepared(t, paths, set, store, "opencode", "oc", profile.ShareContent) // files form
	_ = prepared(t, paths, set, store, "nohooks", "nn", profile.ShareContent)  // no hook location, content profile

	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	if gaps := gapFindingsOf(findings); len(gaps) != 0 {
		t.Errorf("none/all, files-form and hook-location-less profiles must produce no gap findings, got %s", dump(gaps))
	}
}

// US1 scenario 5: a profile whose hook location holds an edited copy of a managed
// entry (a command that differs from the default setup's) reports the default
// entry as missing, next to the divergence finding for the managed copy.
func TestDoctorHookGapDivergedManagedCopy(t *testing.T) {
	paths, set, store := gapsSetup(t)
	work := prepared(t, paths, set, store, "claude", "work", profile.ShareContent)
	p := &profile.Profile{Harness: "claude", Name: "work", Share: profile.ShareContent, HookSets: []string{"safety"}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	// A set whose entry differs from the default setup's rtk hook.
	testutil.WriteFile(t, filepath.Join(paths.HooksDir(), "safety.yaml"),
		"name: safety\nbodies:\n  claude:\n    PreToolUse:\n      - matcher: Bash\n        hooks: [{ type: command, command: safety-hook }]\n")
	lib, errs := hooksets.LoadLibrary(paths.HooksDir())
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	def, _ := set.Get("claude")
	if _, _, err := hooksets.SyncProfile(def, p, lib, paths.ManagedHooksPath("claude", "work"), work, false); err != nil {
		t.Fatal(err)
	}
	// The managed entry is edited in place: it diverges.
	profileHooks(t, work, `{"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "safety-hook-edited"}]}]}`)

	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	if findingWith(findings, "diverged") == nil {
		t.Errorf("the divergence finding for the managed copy is missing: %s", dump(findings))
	}
	gaps := gapFindingsOf(findings)
	if len(gaps) != 1 || gaps[0].HookGap.Command != rtkEntry.Command {
		t.Fatalf("want the default setup's entry reported as a gap next to the divergence, got %s", dump(gaps))
	}
}

// T007: a malformed default or profile hook location is one problem finding
// naming the file, and doctor completes.
func TestDoctorHookGapMalformedLocations(t *testing.T) {
	paths, set, store := gapsSetup(t)
	def, _ := set.Get("claude")

	// A malformed default setup hook location: two content profiles of the same
	// harness, one problem finding (the file is harness-level, not per-profile).
	_ = prepared(t, paths, set, store, "claude", "work", profile.ShareContent)
	_ = prepared(t, paths, set, store, "claude", "team", profile.ShareContent)
	defaultSettings := def.DefaultPath(def.Hooks.File())
	testutil.WriteFile(t, defaultSettings, `{"hooks": {`)
	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatalf("doctor must complete: %v", err)
	}
	var naming []Finding
	for _, f := range findings {
		if strings.Contains(f.Message, defaultSettings) {
			naming = append(naming, f)
		}
	}
	if len(naming) != 1 || naming[0].Severity != SeverityProblem {
		t.Errorf("want exactly one problem finding naming %s (once per harness, not per profile), got %s", defaultSettings, dump(naming))
	}

	// A malformed profile hook location: the hook-set check reports it once and
	// the gap evaluation does not duplicate it.
	testutil.WriteFile(t, defaultSettings, testutil.ClaudeSettingsJSON)
	work := prepared(t, paths, set, store, "claude", "mal", profile.ShareContent)
	profileHooks(t, work, `{"PreToolUse": `)
	findings, err = Run(paths, set, store)
	if err != nil {
		t.Fatalf("doctor must complete: %v", err)
	}
	naming = nil
	for _, f := range findings {
		if strings.Contains(f.Message, filepath.Join(work, "settings.json")) {
			naming = append(naming, f)
		}
	}
	if len(naming) != 1 || naming[0].Severity != SeverityProblem {
		t.Errorf("want exactly one problem finding naming the profile's settings.json, got %s", dump(naming))
	}
}

// US3 scenario 1: a decline whose entry left the default setup is stale, with
// the undecline command as its fix (FR-009).
func TestDoctorReportsStaleDecline(t *testing.T) {
	paths, set, store := gapsSetup(t)
	def, _ := set.Get("claude")
	_ = prepared(t, paths, set, store, "claude", "work", profile.ShareContent)
	p := &profile.Profile{Harness: "claude", Name: "work", Share: profile.ShareContent,
		DeclinedHooks: []profile.Decline{{Event: "PreToolUse", Matcher: "Bash", Command: "~/.claude/hooks/rtk.sh"}}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	// The default setup loses the hook.
	testutil.WriteFile(t, def.DefaultPath(def.Hooks.File()), `{"permissions": {}}`)

	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	gaps := gapFindingsOf(findings)
	if len(gaps) != 1 {
		t.Fatalf("want exactly the stale decline finding, got %s", dump(findings))
	}
	f := gaps[0]
	if f.Severity != SeverityInfo || f.Profile != "claude/work" {
		t.Errorf("stale finding = %+v, want info for claude/work", f)
	}
	if f.HookGap.Kind != "stale" || f.HookGap.Command != "~/.claude/hooks/rtk.sh" {
		t.Errorf("hook_gap = %+v, want stale rtk", f.HookGap)
	}
	if !strings.Contains(f.Fix, "aprofile hook-sets undecline claude/work --event 'PreToolUse' --matcher 'Bash' --command '~/.claude/hooks/rtk.sh'") {
		t.Errorf("fix must be the paste-ready undecline command: %q", f.Fix)
	}
	if !strings.Contains(f.Message, "stale") {
		t.Errorf("message must name the staleness: %q", f.Message)
	}
}

// US3 scenario 2: a decline whose entry is now covered is moot (a set carrying
// the entry later is legal; the decline is reported, not an error).
func TestDoctorReportsMootDeclineCovered(t *testing.T) {
	paths, set, store := gapsSetup(t)
	work := prepared(t, paths, set, store, "claude", "work", profile.ShareContent)
	// The entry is covered by the profile's own hook location.
	profileHooks(t, work, `{"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "~/.claude/hooks/rtk.sh"}]}]}`)
	p := &profile.Profile{Harness: "claude", Name: "work", Share: profile.ShareContent,
		DeclinedHooks: []profile.Decline{{Event: "PreToolUse", Matcher: "Bash", Command: "~/.claude/hooks/rtk.sh"}}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}

	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	gaps := gapFindingsOf(findings)
	if len(gaps) != 1 || gaps[0].HookGap.Kind != "moot" {
		t.Fatalf("want exactly the moot decline finding, got %s", dump(findings))
	}
	if !strings.Contains(gaps[0].Message, "moot") || !strings.Contains(gaps[0].Message, "covered") {
		t.Errorf("message must name the mootness: %q", gaps[0].Message)
	}
}

// US3 scenario 4: a decline stranded by a share level change away from content
// is moot, with the undecline command as its fix, even though no gap finding can
// exist for the profile anymore.
func TestDoctorReportsMootDeclineAfterLevelChange(t *testing.T) {
	paths, set, store := gapsSetup(t)
	for _, level := range []profile.Share{profile.ShareNone, profile.ShareAll} {
		_ = prepared(t, paths, set, store, "claude", "stranded", level)
		p := &profile.Profile{Harness: "claude", Name: "stranded", Share: level,
			DeclinedHooks: []profile.Decline{{Event: "PreToolUse", Matcher: "Bash", Command: "~/.claude/hooks/rtk.sh"}}}
		if err := store.Save(p); err != nil {
			t.Fatal(err)
		}
		findings, err := Run(paths, set, store)
		if err != nil {
			t.Fatal(err)
		}
		var moot []Finding
		for _, f := range gapFindingsOf(findings) {
			if f.Profile == "claude/stranded" {
				moot = append(moot, f)
			}
		}
		if len(moot) != 1 || moot[0].HookGap.Kind != "moot" {
			t.Errorf("level %s: want exactly one moot finding, got %s", level, dump(gapFindingsOf(findings)))
			continue
		}
		if !strings.Contains(moot[0].Fix, "aprofile hook-sets undecline claude/stranded") {
			t.Errorf("level %s: fix must be the undecline command: %q", level, moot[0].Fix)
		}
	}
}

// A harness without a hook location cannot have gap findings, but a decline
// recorded before the definition changed is still reported as moot.
func TestDoctorReportsMootDeclineWithoutHookLocation(t *testing.T) {
	paths, set, store := gapsSetup(t)
	p := &profile.Profile{Harness: "nohooks", Name: "nn", Share: profile.ShareContent,
		DeclinedHooks: []profile.Decline{{Event: "PreToolUse", Command: "gone.sh"}}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	gaps := gapFindingsOf(findings)
	if len(gaps) != 1 || gaps[0].HookGap.Kind != "moot" || gaps[0].Profile != "nohooks/nn" {
		t.Fatalf("want one moot finding for nohooks/nn, got %s", dump(findings))
	}
}

// A decline silences the gap finding for exactly its entry (FR-006): the
// declined entry is quiet while the default setup's other missing entry still
// reports.
func TestDoctorDeclineSilencesGap(t *testing.T) {
	paths, set, store := gapsSetup(t)
	def, _ := set.Get("claude")
	// A second default-setup entry, so one decline cannot cover everything.
	testutil.WriteFile(t, def.DefaultPath(def.Hooks.File()),
		`{"permissions": {}, "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "~/.claude/hooks/rtk.sh"}]}], "Stop": [{"hooks": [{"type": "command", "command": "notify.sh"}]}]}}`)
	_ = prepared(t, paths, set, store, "claude", "work", profile.ShareContent)
	p := &profile.Profile{Harness: "claude", Name: "work", Share: profile.ShareContent,
		DeclinedHooks: []profile.Decline{{Event: "PreToolUse", Matcher: "Bash", Command: "~/.claude/hooks/rtk.sh"}}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}

	findings, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	gaps := gapFindingsOf(findings)
	if len(gaps) != 1 || gaps[0].HookGap.Event != "Stop" || gaps[0].HookGap.Command != "notify.sh" {
		t.Fatalf("want only the not-declined Stop entry as a gap, got %s", dump(gaps))
	}
}

// Spec 009 with spec 010 FR-003: when a directory above the hook location leaks, the
// hook file behind the link is the default setup's, not the profile's. Reading it
// would hide every gap and call every decline moot, with an undecline command as the
// fix. The link is the one finding; the gaps and declines are judged again after the
// repair. Below a directory the profile links on purpose, the hooks behind the link
// are the ones it runs, so they cover (FR-002).
func TestDoctorHookGapsBelowLinkedParent(t *testing.T) {
	const definition = `name: nest
binary: sh
wrapper_prefix: nest
config_env: { NEST_HOME: "." }
default_config_location: "~/.nest"
default_auth_kind: login
auth_kinds: [{ name: login, vars: {} }]
classification:
  - { entry: "conf/auth.json", layer: credentials }
%shooks: { location: "conf/hooks.json#hooks", form: event-groups }
`
	for _, tc := range []struct {
		name, rule    string
		linked        string // the hook findings while conf is a link
		linkedProblem bool
	}{
		{"leaking", "", "", true},
		{"intended", "  - { entry: \"conf/\", layer: content }\n", "moot declined.sh, stale gone.sh", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := testutil.HermeticHome(t)
			paths, _ := config.ResolvePaths()
			testutil.WriteFile(t, filepath.Join(paths.HarnessesDir(), "nest.yaml"), fmt.Sprintf(definition, tc.rule))
			target := filepath.Join(h.Root, ".nest", "conf")
			testutil.WriteFile(t, filepath.Join(target, "hooks.json"),
				`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"declined.sh"},{"type":"command","command":"missing.sh"}]}]}}`)
			set, _ := harness.Load(paths.HarnessesDir())
			if errs := set.Errors(); len(errs) > 0 {
				t.Fatal(errs)
			}
			store := profile.NewStore(paths)
			p := &profile.Profile{Harness: "nest", Name: "work", Share: profile.ShareContent, AuthKind: "login",
				DeclinedHooks: []profile.Decline{{Event: "Stop", Command: "declined.sh"}, {Event: "Stop", Command: "gone.sh"}}}
			if err := store.Save(p); err != nil {
				t.Fatal(err)
			}
			conf := filepath.Join(paths.ProfileConfigDir("nest", "work"), "conf")
			state := func() (hooks string, linkProblem bool) {
				t.Helper()
				findings, err := Run(paths, set, store)
				if err != nil {
					t.Fatal(err)
				}
				var kinds []string
				for _, f := range gapFindingsOf(findings) {
					kinds = append(kinds, f.HookGap.Kind+" "+f.HookGap.Command)
				}
				return strings.Join(kinds, ", "), findingWith(findings, `directory "conf" is a symlink`) != nil
			}
			own := func() {
				t.Helper()
				if err := os.RemoveAll(conf); err != nil {
					t.Fatal(err)
				}
				testutil.WriteFile(t, filepath.Join(conf, "hooks.json"), "{}")
			}
			const healthy = "gap missing.sh, stale gone.sh"
			own()
			if got, problem := state(); got != healthy || problem {
				t.Fatalf("own directory: %q, link problem %v", got, problem)
			}
			if err := os.RemoveAll(conf); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, conf); err != nil {
				t.Fatal(err)
			}
			if got, problem := state(); got != tc.linked || problem != tc.linkedProblem {
				t.Errorf("linked directory: %q, link problem %v; want %q, %v", got, problem, tc.linked, tc.linkedProblem)
			}
			own()
			if got, problem := state(); got != healthy || problem {
				t.Errorf("after the repair: %q, link problem %v", got, problem)
			}
		})
	}
}

// A content profile's hook file that is a link by hand holds the default setup's hooks
// only until the next sync replaces the link with the profile's own file. A decline of
// such a hook is still needed, so it is not moot. A decline that a hook set covers, or
// whose entry left the default setup, is judged as ever. Where the definition links the
// hook file on purpose, sync keeps the link and the hooks behind it cover.
func TestDoctorDeclinesWithLinkedHookFile(t *testing.T) {
	const hooks = `{"Stop":[{"hooks":[{"type":"command","command":"declined.sh"},{"type":"command","command":"missing.sh"},{"type":"command","command":"set.sh"}]}]}`
	const custom = `name: nest
binary: sh
wrapper_prefix: nest
config_env: { NEST_HOME: "." }
default_config_location: "~/.nest"
default_auth_kind: login
auth_kinds: [{ name: login, vars: {} }]
classification:
  - { entry: "hooks.json", layer: content }
hooks: { location: "hooks.json#hooks", form: event-groups }
`
	for _, tc := range []struct {
		harness, auth, file string // file is relative to the default setup and the profile
		linked, synced      string // the hook findings with the link, and after a sync
	}{
		{"claude", "oauth-login", "settings.json", "moot set.sh, stale gone.sh", "gap missing.sh, moot set.sh, stale gone.sh"},
		{"codex", "chatgpt-login", "hooks.json", "moot set.sh, stale gone.sh", "gap missing.sh, moot set.sh, stale gone.sh"},
		{"nest", "login", "hooks.json", "moot declined.sh, moot set.sh, stale gone.sh", "moot declined.sh, moot set.sh, stale gone.sh"},
	} {
		t.Run(tc.harness, func(t *testing.T) {
			h := testutil.HermeticHome(t)
			paths, _ := config.ResolvePaths()
			testutil.WriteFile(t, filepath.Join(paths.HarnessesDir(), "nest.yaml"), custom)
			testutil.WriteFile(t, filepath.Join(paths.HooksDir(), "base.yaml"), "name: base\nbodies:\n  "+tc.harness+
				":\n    Stop: [{ hooks: [{ type: command, command: set.sh }] }]\n")
			target := filepath.Join(h.Root, "."+tc.harness, tc.file)
			testutil.WriteFile(t, target, `{"hooks":`+hooks+`}`)
			set, _ := harness.Load(paths.HarnessesDir())
			if errs := set.Errors(); len(errs) > 0 {
				t.Fatal(errs)
			}
			store := profile.NewStore(paths)
			p := &profile.Profile{Harness: tc.harness, Name: "work", Share: profile.ShareContent, AuthKind: tc.auth, HookSets: []string{"base"}}
			for _, c := range []string{"declined.sh", "gone.sh", "set.sh"} {
				p.DeclinedHooks = append(p.DeclinedHooks, profile.Decline{Event: "Stop", Command: c})
			}
			if err := store.Save(p); err != nil {
				t.Fatal(err)
			}
			syncAll := func() {
				t.Helper()
				if _, err := syncpkg.Run(paths, set, store, nil, syncpkg.Options{}); err != nil {
					t.Fatal(err)
				}
			}
			judged := func() string {
				t.Helper()
				findings, err := Run(paths, set, store)
				if err != nil {
					t.Fatal(err)
				}
				var out []string
				for _, f := range gapFindingsOf(findings) {
					out = append(out, f.HookGap.Kind+" "+f.HookGap.Command)
				}
				sort.Strings(out)
				return strings.Join(out, ", ")
			}
			syncAll()
			if got := judged(); got != tc.synced {
				t.Fatalf("own hook file: %q, want %q", got, tc.synced)
			}
			file := filepath.Join(paths.ProfileConfigDir(tc.harness, "work"), tc.file)
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, file); err != nil {
				t.Fatal(err)
			}
			if got := judged(); got != tc.linked {
				t.Errorf("linked hook file: %q, want %q", got, tc.linked)
			}
			syncAll()
			if got := judged(); got != tc.synced {
				t.Errorf("after the sync: %q, want %q", got, tc.synced)
			}
		})
	}
}
