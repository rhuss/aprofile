package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 009: the hook-sets decline and undecline commands (FR-005, FR-006,
// FR-008) and their wiring into doctor's silence, show and copy. The doctor
// findings themselves are tested in internal/doctor/doctor_gaps_test.go.

// rtkCommand is the hook the seeded Claude default setup holds.
const rtkCommand = "~/.claude/hooks/rtk.sh"

func declineSetup(t *testing.T) *config.Paths {
	t.Helper()
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	mustCLI(t, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content")
	mustCLI(t, "add", "claude/team", "--auth-kind", "oauth-login", "--share", "content")
	mustCLI(t, "add", "claude/ci", "--auth-kind", "oauth-login", "--share", "none")
	mustCLI(t, "add", "claude/everything", "--auth-kind", "oauth-login", "--share", "all")
	mustCLI(t, "add", "opencode/oc", "--share", "content")
	mustCLI(t, "sync")
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

// hookGapJSON is the additive finding detail of doctor --json (FR-010).
type hookGapJSON struct {
	Kind    string `json:"kind"`
	Event   string `json:"event"`
	Matcher string `json:"matcher"`
	Command string `json:"command"`
}

type doctorFindingJSON struct {
	Profile  string       `json:"profile"`
	Severity string       `json:"severity"`
	Message  string       `json:"message"`
	Fix      string       `json:"fix"`
	HookGap  *hookGapJSON `json:"hook_gap"`
}

// doctorFindings runs doctor --json and returns its findings. Doctor exits
// non-zero when it finds problems (the hermetic bin dir is never on PATH), so
// the error is not the test's concern; the JSON is printed regardless.
func doctorFindings(t *testing.T) []doctorFindingJSON {
	t.Helper()
	out, _ := runCLIInput(t, "", "doctor", "--json")
	var doc struct {
		Findings []doctorFindingJSON `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("doctor --json is not parseable: %v\n%s", err, out)
	}
	return doc.Findings
}

// gapsFor returns the gap-kind findings of one profile.
func gapsFor(findings []doctorFindingJSON, prof string) []doctorFindingJSON {
	var out []doctorFindingJSON
	for _, f := range findings {
		if f.Profile == prof && f.HookGap != nil && f.HookGap.Kind == "gap" {
			out = append(out, f)
		}
	}
	return out
}

// T011: decline records the decision and silences exactly that profile's gap
// finding; the other content profiles keep theirs.
func TestHookSetsDeclineRecordsAndSilences(t *testing.T) {
	declineSetup(t)
	out := mustCLI(t, "hook-sets", "decline", "claude/work",
		"--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	if !strings.Contains(out, "claude/work") || !strings.Contains(out, "PreToolUse") || !strings.Contains(out, rtkCommand) {
		t.Errorf("decline output should name the profile and the entry:\n%s", out)
	}
	p := loadProfile(t, "claude", "work")
	want := []profile.Decline{{Event: "PreToolUse", Matcher: "Bash", Command: rtkCommand}}
	if !reflect.DeepEqual(p.DeclinedHooks, want) {
		t.Fatalf("declined hooks = %+v, want %+v", p.DeclinedHooks, want)
	}

	findings := doctorFindings(t)
	if got := gapsFor(findings, "claude/work"); len(got) != 0 {
		t.Errorf("the decline must silence claude/work's gap finding, got %+v", got)
	}
	if got := gapsFor(findings, "claude/team"); len(got) != 1 || got[0].HookGap.Command != rtkCommand {
		t.Errorf("claude/team keeps its gap finding, got %+v", got)
	}
}

// T011: refusing decline when the default setup holds no such entry, naming what
// was searched and changing nothing.
func TestHookSetsDeclineRefusesUnknownEntry(t *testing.T) {
	declineSetup(t)
	out, err := runCLIInput(t, "", "hook-sets", "decline", "claude/work",
		"--event", "Stop", "--command", "not-there.sh")
	if err == nil || exitCode(err) == 0 {
		t.Fatalf("decline of an unknown entry must fail, got err=%v\n%s", err, out)
	}
	for _, want := range []string{"Stop", "not-there.sh", "nothing changed"} {
		if !strings.Contains(out+err.Error(), want) {
			t.Errorf("refusal should name %q:\n%s\n%v", want, out, err)
		}
	}
	if p := loadProfile(t, "claude", "work"); len(p.DeclinedHooks) != 0 {
		t.Errorf("the refusal must change nothing: %+v", p.DeclinedHooks)
	}
}

// T011: refusing decline for profiles that cannot receive gap findings: a none
// or all profile, a files-form hook location, a harness without a hook location.
func TestHookSetsDeclineRefusesProfilesWithoutGaps(t *testing.T) {
	paths := declineSetup(t)
	// A harness without a hook location.
	testutil.WriteFile(t, paths.HarnessesDir()+"/nohooks.yaml",
		"name: nohooks\nbinary: sh\nwrapper_prefix: nohooks\nconfig_env:\n  NOHOOKS_DIR: \".\"\n")
	mustCLI(t, "add", "nohooks/nn", "--share", "content")

	for _, tc := range []struct {
		ref  string
		want string
	}{
		{"claude/ci", "share level none"},
		{"claude/everything", "share level all"},
		{"opencode/oc", "files"},
		{"nohooks/nn", "hook location"},
	} {
		out, err := runCLIInput(t, "", "hook-sets", "decline", tc.ref,
			"--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
		if err == nil || exitCode(err) == 0 {
			t.Errorf("decline for %s must fail:\n%s", tc.ref, out)
			continue
		}
		if !strings.Contains(out+err.Error(), tc.want) {
			t.Errorf("refusal for %s should say %q:\n%s\n%v", tc.ref, tc.want, out, err)
		}
		h, n, _ := parseProfileRef(tc.ref)
		if p := loadProfile(t, h, n); len(p.DeclinedHooks) != 0 {
			t.Errorf("the refusal for %s must change nothing: %+v", tc.ref, p.DeclinedHooks)
		}
	}
}

// T011: re-declining is an idempotent no-op that reports the standing decline.
func TestHookSetsDeclineIdempotent(t *testing.T) {
	declineSetup(t)
	args := []string{"hook-sets", "decline", "claude/work", "--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand}
	mustCLI(t, args...)
	out := mustCLI(t, args...)
	if !strings.Contains(out, "already") {
		t.Errorf("re-decline should report the standing decline:\n%s", out)
	}
	p := loadProfile(t, "claude", "work")
	if len(p.DeclinedHooks) != 1 {
		t.Errorf("re-decline must not add a second record: %+v", p.DeclinedHooks)
	}
}

// T011 / US2 scenario 4: a declined entry an applying set holds is still placed
// by sync, and the decline stays recorded (FR-006).
func TestHookSetsDeclineDoesNotBlockSync(t *testing.T) {
	paths := declineSetup(t)
	testutil.WriteFile(t, paths.HooksDir()+"/rtk.yaml",
		"name: rtk\nevery_profile: true\nbodies:\n  claude:\n    PreToolUse:\n      - matcher: Bash\n        hooks: [{ type: command, command: ~/.claude/hooks/rtk.sh }]\n")
	mustCLI(t, "hook-sets", "decline", "claude/work", "--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	mustCLI(t, "sync")

	work := loadProfile(t, "claude", "work")
	if len(work.DeclinedHooks) != 1 {
		t.Errorf("sync must keep the decline recorded: %+v", work.DeclinedHooks)
	}
	hooks := profileHooksJSON(t, paths.ProfileConfigDir("claude", "work"))
	placed := false
	for _, g := range hooks["PreToolUse"] {
		if g.matcher == "Bash" && len(g.commands) > 0 && g.commands[0] == rtkCommand {
			placed = true
		}
	}
	if !placed {
		t.Errorf("sync must place the declined entry an applying set holds: %v", hooks)
	}
	// And doctor reports the covered decline as moot, not as a gap.
	var moot bool
	for _, f := range doctorFindings(t) {
		if f.Profile == "claude/work" && f.HookGap != nil && f.HookGap.Kind == "moot" {
			moot = true
		}
	}
	if !moot {
		t.Error("doctor should report the covered decline as moot")
	}
}

// profileHooksJSON reads a profile's hooks key as (matcher -> commands) per event.
func profileHooksJSON(t *testing.T, dir string) map[string][]struct {
	matcher  string
	commands []string
} {
	t.Helper()
	data, err := os.ReadFile(dir + "/settings.json")
	if err != nil {
		t.Fatalf("no settings.json in %s: %v", dir, err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse %s/settings.json: %v", dir, err)
	}
	out := map[string][]struct {
		matcher  string
		commands []string
	}{}
	for ev, groups := range doc.Hooks {
		for _, g := range groups {
			var commands []string
			for _, h := range g.Hooks {
				commands = append(commands, h.Command)
			}
			out[ev] = append(out[ev], struct {
				matcher  string
				commands []string
			}{g.Matcher, commands})
		}
	}
	return out
}

// T017: undecline removes the decline and lets the gap finding return.
func TestHookSetsUndeclineRemovesAndGapReturns(t *testing.T) {
	declineSetup(t)
	mustCLI(t, "hook-sets", "decline", "claude/work", "--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	out := mustCLI(t, "hook-sets", "undecline", "claude/work", "--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	if !strings.Contains(out, "claude/work") || !strings.Contains(out, "PreToolUse") {
		t.Errorf("undecline output should name the profile and the entry:\n%s", out)
	}
	if p := loadProfile(t, "claude", "work"); len(p.DeclinedHooks) != 0 {
		t.Errorf("the decline must be gone: %+v", p.DeclinedHooks)
	}
	if got := gapsFor(doctorFindings(t), "claude/work"); len(got) != 1 {
		t.Errorf("the gap finding must return after undecline, got %+v", got)
	}
}

// T017: undecline refuses when no matching decline exists, naming what was
// searched and the profile's remaining declines.
func TestHookSetsUndeclineRefusesUnknownDecline(t *testing.T) {
	declineSetup(t)
	mustCLI(t, "hook-sets", "decline", "claude/work", "--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	out, err := runCLIInput(t, "", "hook-sets", "undecline", "claude/work", "--event", "Stop", "--command", "not-declined.sh")
	if err == nil || exitCode(err) == 0 {
		t.Fatalf("undecline of an unrecorded decline must fail:\n%s", out)
	}
	for _, want := range []string{"Stop", "not-declined.sh", "nothing changed", "PreToolUse"} {
		if !strings.Contains(out+err.Error(), want) {
			t.Errorf("refusal should name %q (the search and the remaining declines):\n%s\n%v", want, out, err)
		}
	}
	if p := loadProfile(t, "claude", "work"); len(p.DeclinedHooks) != 1 {
		t.Errorf("the refusal must change nothing: %+v", p.DeclinedHooks)
	}
}

// T017 / US3 scenario 4's cleanup path: undecline still works for a decline a
// share level change stranded (never blocked by the level or hook form).
func TestHookSetsUndeclineStrandedDecline(t *testing.T) {
	declineSetup(t)
	mustCLI(t, "hook-sets", "decline", "claude/work", "--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	mustCLI(t, "edit", "claude/work", "--share", "none")
	// The decline is stranded: doctor reports it as moot.
	var moot bool
	for _, f := range doctorFindings(t) {
		if f.Profile == "claude/work" && f.HookGap != nil && f.HookGap.Kind == "moot" {
			moot = true
		}
	}
	if !moot {
		t.Error("doctor should report the stranded decline as moot")
	}
	mustCLI(t, "hook-sets", "undecline", "claude/work", "--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	if p := loadProfile(t, "claude", "work"); len(p.DeclinedHooks) != 0 {
		t.Errorf("undecline must work for the stranded decline: %+v", p.DeclinedHooks)
	}
}

// pasteInFreshShell runs a pasted fix line in a fresh shell with the built
// aprofile on PATH (SC-003).
func pasteInFreshShell(t *testing.T, cmd string) {
	t.Helper()
	bin := testutil.BuildBinary(t, "github.com/rhuss/aprofile/cmd/aprofile", "aprofile")
	sh := exec.Command("sh", "-c", cmd)
	sh.Env = append(os.Environ(), "PATH="+filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	if out, err := sh.CombinedOutput(); err != nil {
		t.Fatalf("the pasted fix line must run: %v\n%s", err, out)
	}
}

// SC-003: a decline command exactly as doctor's fix line prints runs as pasted
// in a fresh shell, quoting included.
func TestDoctorFixLineDeclinesAsPasted(t *testing.T) {
	declineSetup(t)
	// A default-setup hook whose command needs shell quoting.
	home, _ := os.UserHomeDir()
	testutil.WriteFile(t, filepath.Join(home, ".claude", "settings.json"),
		`{"permissions": {}, "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "rtk proxy \"$@\""}]}]}}`)

	findings := doctorFindings(t)
	var fix string
	for _, f := range gapsFor(findings, "claude/work") {
		if f.HookGap.Command == `rtk proxy "$@"` {
			fix = f.Fix
		}
	}
	if fix == "" {
		t.Fatal("no gap finding fix line for claude/work")
	}
	cmd := fix
	if i := strings.Index(cmd, ";"); i >= 0 {
		cmd = cmd[:i]
	}
	cmd = strings.TrimPrefix(cmd, "decline it for this profile: ")

	pasteInFreshShell(t, cmd)
	p := loadProfile(t, "claude", "work")
	want := []profile.Decline{{Event: "PreToolUse", Matcher: "Bash", Command: `rtk proxy "$@"`}}
	if !reflect.DeepEqual(p.DeclinedHooks, want) {
		t.Errorf("the pasted command recorded %+v, want %+v", p.DeclinedHooks, want)
	}
	if got := gapsFor(doctorFindings(t), "claude/work"); len(got) != 0 {
		t.Errorf("after running the pasted fix line the gap must be silenced, got %+v", got)
	}
}

// SC-003: the undecline command exactly as doctor's stale-decline fix line
// prints runs as pasted in a fresh shell, single-quote escaping included.
func TestDoctorFixLineUndeclinesAsPasted(t *testing.T) {
	declineSetup(t)
	home, _ := os.UserHomeDir()
	settings := filepath.Join(home, ".claude", "settings.json")
	// A default-setup hook whose command embeds a single quote, so the fix line
	// must spell the '\'' escape.
	testutil.WriteFile(t, settings,
		`{"permissions": {}, "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "echo 'hi'"}]}]}}`)

	// Decline through the gap finding's pasted fix line.
	gaps := gapsFor(doctorFindings(t), "claude/work")
	if len(gaps) != 1 || gaps[0].HookGap.Command != "echo 'hi'" {
		t.Fatalf("want the single-quote gap finding for claude/work, got %+v", gaps)
	}
	cmd := gaps[0].Fix
	if i := strings.Index(cmd, ";"); i >= 0 {
		cmd = cmd[:i]
	}
	cmd = strings.TrimPrefix(cmd, "decline it for this profile: ")
	pasteInFreshShell(t, cmd)
	want := []profile.Decline{{Event: "PreToolUse", Matcher: "Bash", Command: "echo 'hi'"}}
	if got := loadProfile(t, "claude", "work").DeclinedHooks; !reflect.DeepEqual(got, want) {
		t.Fatalf("the pasted decline recorded %+v, want %+v", got, want)
	}

	// The default setup loses the entry: the decline goes stale, and its fix
	// line, pasted as printed, takes it back.
	testutil.WriteFile(t, settings, `{"permissions": {}}`)
	var stale *doctorFindingJSON
	for _, f := range doctorFindings(t) {
		if f.Profile == "claude/work" && f.HookGap != nil && f.HookGap.Kind == "stale" && f.HookGap.Command == "echo 'hi'" {
			stale = &f
		}
	}
	if stale == nil {
		t.Fatal("no stale decline finding for claude/work")
	}
	pasteInFreshShell(t, stale.Fix)
	if got := loadProfile(t, "claude", "work").DeclinedHooks; len(got) != 0 {
		t.Errorf("the pasted undecline must remove the decline, got %+v", got)
	}
}

// T017: undecline removes exactly the named decline when the profile holds
// several, leaving the others in place.
func TestHookSetsUndeclineRemovesTheNamedDecline(t *testing.T) {
	declineSetup(t)
	home, _ := os.UserHomeDir()
	// A second default-setup entry, so the profile can hold two declines.
	testutil.WriteFile(t, filepath.Join(home, ".claude", "settings.json"),
		`{"permissions": {}, "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "`+rtkCommand+`"}]}], "Stop": [{"hooks": [{"type": "command", "command": "notify.sh"}]}]}}`)
	mustCLI(t, "hook-sets", "decline", "claude/work", "--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	mustCLI(t, "hook-sets", "decline", "claude/work", "--event", "Stop", "--command", "notify.sh")

	out := mustCLI(t, "hook-sets", "undecline", "claude/work", "--event", "Stop", "--command", "notify.sh")
	if !strings.Contains(out, "claude/work") || !strings.Contains(out, "Stop") {
		t.Errorf("undecline output should name the profile and the entry:\n%s", out)
	}
	want := []profile.Decline{{Event: "PreToolUse", Matcher: "Bash", Command: rtkCommand}}
	if got := loadProfile(t, "claude", "work").DeclinedHooks; !reflect.DeepEqual(got, want) {
		t.Errorf("only the named decline must be gone, got %+v, want %+v", got, want)
	}
}

// T011: decline against a default hook location that cannot be parsed refuses,
// changes nothing, and names the file.
func TestHookSetsDeclineMalformedDefaultLocation(t *testing.T) {
	declineSetup(t)
	home, _ := os.UserHomeDir()
	testutil.WriteFile(t, filepath.Join(home, ".claude", "settings.json"), `{"hooks": {`)
	out, err := runCLIInput(t, "", "hook-sets", "decline", "claude/work",
		"--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	if err == nil || exitCode(err) == 0 {
		t.Fatalf("decline against a malformed default hook location must fail:\n%s", out)
	}
	if !strings.Contains(out+err.Error(), "settings.json") {
		t.Errorf("refusal should name the file:\n%s\n%v", out, err)
	}
	if p := loadProfile(t, "claude", "work"); len(p.DeclinedHooks) != 0 {
		t.Errorf("the refusal must change nothing: %+v", p.DeclinedHooks)
	}
}

// FR-010 / contracts/cli.md: doctor --json omits hook_gap.matcher when the
// entry has none.
func TestDoctorJSONOmitsMatcherWhenAbsent(t *testing.T) {
	declineSetup(t)
	home, _ := os.UserHomeDir()
	// A default-setup entry without a matcher.
	testutil.WriteFile(t, filepath.Join(home, ".claude", "settings.json"),
		`{"permissions": {}, "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "notify.sh"}]}]}}`)
	out, _ := runCLIInput(t, "", "doctor", "--json")
	var doc struct {
		Findings []struct {
			HookGap json.RawMessage `json:"hook_gap"`
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("doctor --json is not parseable: %v\n%s", err, out)
	}
	found := false
	for _, f := range doc.Findings {
		if len(f.HookGap) == 0 {
			continue
		}
		var hg map[string]json.RawMessage
		if err := json.Unmarshal(f.HookGap, &hg); err != nil {
			t.Fatalf("hook_gap is not an object: %v (%s)", err, f.HookGap)
		}
		if string(hg["command"]) != `"notify.sh"` {
			continue
		}
		found = true
		if _, has := hg["matcher"]; has {
			t.Errorf("hook_gap must omit matcher when the entry has none: %s", f.HookGap)
		}
	}
	if !found {
		t.Fatalf("the matcher-less Stop gap finding is missing:\n%s", out)
	}
}

// Spec 009 with spec 010: a profile whose hook location lies behind a leaking link.
// Declines live in the profile file, so recording and taking one back works and
// touches nothing behind the link; a refused copy leaves the target's declines
// alone; and the repair places the hook sets that apply, a declined entry included
// (009 FR-006, 010 FR-004).
func TestDeclinesWithLinkedParent(t *testing.T) {
	h := testutil.HermeticHome(t)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Join(paths.HarnessesDir(), "nest.yaml"), `name: nest
binary: sh
wrapper_prefix: nest
config_env: { NEST_HOME: "." }
default_config_location: "~/.nest"
default_auth_kind: login
auth_kinds: [{ name: login, vars: {} }]
classification:
  - { entry: "conf/auth.json", layer: credentials }
hooks: { location: "conf/hooks.json#hooks", form: event-groups }
`)
	const defaults = `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"one.sh"},{"type":"command","command":"two.sh"}]}]}}`
	target := filepath.Join(h.Root, ".nest", "conf")
	testutil.WriteFile(t, filepath.Join(target, "hooks.json"), defaults)
	testutil.WriteFile(t, filepath.Join(paths.HooksDir(), "base.yaml"),
		"name: base\nbodies:\n  nest:\n    Stop: [{ hooks: [{ type: command, command: one.sh }] }]\n")
	mustCLI(t, "add", "nest/work", "--share", "content", "--hook-sets", "base")
	mustCLI(t, "add", "nest/src", "--share", "content")
	mustCLI(t, "sync")
	mustCLI(t, "hook-sets", "decline", "nest/src", "--event", "Stop", "--command", "two.sh")
	conf := filepath.Join(paths.ProfileConfigDir("nest", "work"), "conf")
	if err := os.RemoveAll(conf); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, conf); err != nil {
		t.Fatal(err)
	}
	unchanged := func(step string) {
		t.Helper()
		entries, err := os.ReadDir(target)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(target, "hooks.json"))
		if err != nil || len(entries) != 1 || string(data) != defaults {
			t.Fatalf("%s changed the default setup: %v, %v\n%s", step, entries, err, data)
		}
	}
	declines := func() string {
		var out []string
		for _, d := range loadProfile(t, "nest", "work").DeclinedHooks {
			out = append(out, d.Command)
		}
		return strings.Join(out, ",")
	}

	mustCLI(t, "hook-sets", "decline", "nest/work", "--event", "Stop", "--command", "two.sh")
	mustCLI(t, "hook-sets", "decline", "nest/work", "--event", "Stop", "--command", "one.sh")
	mustCLI(t, "hook-sets", "undecline", "nest/work", "--event", "Stop", "--command", "two.sh")
	if got := declines(); got != "one.sh" {
		t.Errorf("declines = %q, want one.sh", got)
	}
	unchanged("decline and undecline")

	out, err := runCLI(t, "copy", "nest/src", "nest/work", "--overwrite", "--yes")
	if err == nil || !strings.Contains(out+err.Error(), "aprofile sync --fix-links") {
		t.Errorf("copy through the link: %v\n%s", err, out)
	}
	if got := declines(); got != "one.sh" {
		t.Errorf("a refused copy changed the declines to %q", got)
	}
	unchanged("copy")

	mustCLI(t, "sync", "--fix-links")
	data, err := os.ReadFile(filepath.Join(conf, "hooks.json"))
	if err != nil || !strings.Contains(string(data), "one.sh") || strings.Contains(string(data), "two.sh") {
		t.Errorf("the repair places the applying set, a declined entry included: %v\n%s", err, data)
	}
	unchanged("sync --fix-links")
	if out := mustCLI(t, "sync"); !strings.Contains(out, "0 changes") {
		t.Errorf("second sync:\n%s", out)
	}
}
