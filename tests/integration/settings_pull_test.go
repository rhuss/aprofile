package integration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/testutil"
)

// TestSettingsPull covers US3 scenarios 4 and 6 and FR-018.
func TestSettingsPull(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "claude")
	e.run(nil, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content")
	e.run(nil, "sync")
	settings := filepath.Join(e.configDir("claude", "work"), "settings.json")
	writeFile(t, settings, `{"permissions":{"allow":["Bash(ls:*)","Bash(work-only)"]},"hooks":{"Stop":[{"matcher":"mine","hooks":[]}]}}`)

	// The difference is visible in show (FR-015).
	if out := e.run(nil, "show", "claude/work"); !strings.Contains(out, "differ from the default setup") {
		t.Errorf("show should say the settings differ:\n%s", out)
	}

	dry := e.run(nil, "settings", "pull", "claude/work", "--dry-run")
	for _, want := range []string{"changed: statusLine", "changed: enabledPlugins", `changed: permissions.allow["Read(~/notes/**)"]`} {
		if !strings.Contains(dry, want) {
			t.Errorf("dry run should list %q:\n%s", want, dry)
		}
	}
	if strings.Contains(dry, "removed:") {
		t.Errorf("a merge removes nothing:\n%s", dry)
	}
	if out, err := e.tryRun(nil, "settings", "pull", "claude/work"); exitCodeOf(err) != 3 {
		t.Fatalf("without --yes off a TTY: exit %d, want 3\n%s", exitCodeOf(err), out)
	}
	out := e.run(nil, "settings", "pull", "claude/work", "--yes")
	if !strings.Contains(out, "backed up to") {
		t.Errorf("pull backs up first:\n%s", out)
	}
	got := readFile(t, settings)
	if !strings.Contains(got, "Bash(work-only)") || !strings.Contains(got, "statusLine") {
		t.Errorf("merge keeps the profile-only permission and adds the default's keys:\n%s", got)
	}
	if !strings.Contains(got, `"mine"`) || strings.Contains(got, "rtk.sh") {
		t.Errorf("the profile's hooks are untouched and the default's are not pulled:\n%s", got)
	}

	// --replace lists the profile-only permission as removed.
	rep := e.run(nil, "settings", "pull", "claude/work", "--replace", "--dry-run")
	if !strings.Contains(rep, `removed: permissions.allow["Bash(work-only)"]`) {
		t.Errorf("replace dry run should list the profile-only permission as removed:\n%s", rep)
	}

	// all and none profiles are refused with exit 2.
	e.run(nil, "add", "claude/lab", "--auth-kind", "oauth-login", "--share", "all")
	e.run(nil, "add", "claude/ci", "--auth-kind", "oauth-login", "--share", "none")
	for _, ref := range []string{"claude/lab", "claude/ci"} {
		if out, err := e.tryRun(nil, "settings", "pull", ref, "--dry-run"); exitCodeOf(err) != 2 {
			t.Errorf("%s: exit %d, want 2\n%s", ref, exitCodeOf(err), out)
		}
	}
}

// Feature 004 FR-010: after settings pull (merge or --replace) the profile's
// folder-carried launch entries are present again.
func TestSettingsPullKeepsLaunchEntries(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "claude")
	e.run(nil, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content", "--model", "gw-model")
	e.run(nil, "sync")
	settings := filepath.Join(e.configDir("claude", "work"), "settings.json")
	for _, args := range [][]string{
		{"settings", "pull", "claude/work", "--yes"},
		{"settings", "pull", "claude/work", "--replace", "--yes"},
	} {
		out := e.run(nil, args...)
		m := readSettings(t, settings)
		env, _ := m["env"].(map[string]any)
		if env["ANTHROPIC_MODEL"] != "gw-model" || env["APROFILE_SET_VARS"] != "ANTHROPIC_MODEL" {
			t.Errorf("%v: launch entries missing after the pull: %v\n%s", args, m["env"], out)
		}
		// Only placed entries differ, so there is nothing to pull (spec 010 FR-012).
		if !strings.Contains(out, "nothing to change") {
			t.Errorf("%v: want nothing to change:\n%s", args, out)
		}
	}
	// The folder is in sync afterwards: the next sync changes nothing.
	if out := e.run(nil, "sync"); !strings.Contains(out, "0 changes") && !strings.Contains(out, "already up to date") {
		t.Errorf("sync after pull reports changes:\n%s", out)
	}
}

// FR-010 with a key command: when the default setup holds its own apiKeyHelper and
// endpoint, the profile's key command, endpoint and FR-006a neutralizing entries
// win again after the pull, and a merge pull keeps the user's own entries (SC-004).
func TestSettingsPullRestoresKeyCommandOverDefault(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "claude")
	e.writeDefaultClaudeSettings(`{"apiKeyHelper":"echo sk-default","env":{"ANTHROPIC_BASE_URL":"http://default","USER_X":"1"}}`)
	key := e.keyFile("pull", "sk-pull-profile\n")
	e.run(nil, "add", "claude/work", "--auth-kind", "api-key", "--auth-key", "file:"+key, "--share", "content",
		"--endpoint", "http://profile", "--model", "gw-model")
	e.run(nil, "sync")
	settings := filepath.Join(e.configDir("claude", "work"), "settings.json")
	m := readSettings(t, settings)
	envBlock(t, m)["MY_TRACE"] = "1"
	data, _ := json.Marshal(m)
	if err := os.WriteFile(settings, data, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"settings", "pull", "claude/work", "--yes"},
		{"settings", "pull", "claude/work", "--replace", "--yes"},
	} {
		out := e.run(nil, args...)
		m := readSettings(t, settings)
		env := envBlock(t, m)
		helper, _ := m["apiKeyHelper"].(string)
		if got := runHelper(t, helper); got != "sk-pull-profile" {
			t.Errorf("%v: key command prints %q:\n%s", args, got, out)
		}
		if env["ANTHROPIC_BASE_URL"] != "http://profile" || env["ANTHROPIC_MODEL"] != "gw-model" {
			t.Errorf("%v: endpoint/model = %v / %v", args, env["ANTHROPIC_BASE_URL"], env["ANTHROPIC_MODEL"])
		}
		if v, has := env["ANTHROPIC_API_KEY"]; !has || v != "" {
			t.Errorf("%v: ANTHROPIC_API_KEY neutralizer missing: %v", args, env)
		}
		if len(args) == 4 && env["MY_TRACE"] != "1" {
			t.Errorf("merge pull dropped the user's MY_TRACE: %v", env)
		}
	}
	if out := e.run(nil, "sync"); !strings.Contains(out, "0 changes") && !strings.Contains(out, "already up to date") {
		t.Errorf("sync after pull reports changes:\n%s", out)
	}
}

// pullEnv is a content profile next to a default setup with the given settings, and
// a check that one pull has nothing to do: no change listed, no prompt (there is no
// terminal and no --yes), no backup, no write.
type pullEnv struct {
	*env
	settings, record string
}

func newPullEnv(t *testing.T, defaults string, add ...string) pullEnv {
	t.Helper()
	e := newEnv(t)
	e.writeDefaultClaudeSettings(defaults)
	e.run(nil, append([]string{"add", "claude/work", "--share", "content"}, add...)...)
	e.run(nil, "sync")
	return pullEnv{e, filepath.Join(e.configDir("claude", "work"), "settings.json"), e.featureRecordPath("claude", "work")}
}

// pullModes are the ways to run a pull that must agree that nothing is left to do.
var pullModes = [][]string{nil, {"--replace"}, {"--dry-run"}, {"--replace", "--dry-run"}, {"--replace", "--json"}, {"--json"}, {"env"}, {"env", "--replace"}, {"env", "theme"}}

func (e pullEnv) nothingToPull(what string, modes ...[]string) {
	e.t.Helper()
	if len(modes) == 0 {
		modes = pullModes
	}
	before, backups := readFile(e.t, e.settings), len(backupsOf(e.t, e.env, "claude", "work", "settings.json"))
	for _, args := range modes {
		out, errOut, err := e.tryRunSplit(nil, append([]string{"settings", "pull", "claude/work"}, args...)...)
		if err != nil {
			e.t.Errorf("%s: pull %v: %v\n%s%s", what, args, err, out, errOut)
			continue
		}
		if strings.Contains(strings.Join(args, " "), "--json") {
			var r struct {
				Changes []any `json:"changes"`
			}
			if err := json.Unmarshal([]byte(out), &r); err != nil || r.Changes == nil || len(r.Changes) != 0 {
				e.t.Errorf("%s: pull %v: changes must be an empty list (%v):\n%s", what, args, err, out)
			}
		} else if !strings.Contains(out, "nothing to change: the profile's settings already match") || strings.Contains(out, "placed again") {
			e.t.Errorf("%s: pull %v:\n%s", what, args, out)
		}
		if errOut != "" {
			e.t.Errorf("%s: pull %v warns: %s", what, args, errOut)
		}
	}
	if readFile(e.t, e.settings) != before || len(backupsOf(e.t, e.env, "claude", "work", "settings.json")) != backups {
		e.t.Errorf("%s: a pull with nothing to do wrote or backed up", what)
	}
}

// Spec 010 US3 scenarios 1 and 2, SC-004: only placed entries differ, whatever the
// default setup holds at their locations.
func TestSettingsPullNothingToDo(t *testing.T) {
	keyArgs := func(e *env) []string {
		return []string{"--auth-kind", "api-key", "--auth-key", "file:" + e.keyFile("pull", "k\n"), "--endpoint", "http://profile", "--model", "m"}
	}
	for _, defaults := range []string{
		`{"theme":"dark"}`,
		`{"theme":"dark","env":{}}`,
		`{"theme":"dark","apiKeyHelper":"echo sk-ant-REDACTED","env":{"ANTHROPIC_MODEL":"theirs","ANTHROPIC_BASE_URL":"http://theirs","CLAUDE_CODE_USE_VERTEX":"1"}}`,
	} {
		e := newPullEnv(t, defaults, "--auth-kind", "oauth-login")
		e.run(nil, "edit", "claude/work", "--endpoint", "http://profile", "--model", "m")
		e.run(nil, "sync")
		e.nothingToPull("login profile, " + defaults)
		k := newPullEnv(t, `{"theme":"dark"}`, keyArgs(newEnv(t))...)
		k.writeDefaultClaudeSettings(defaults)
		k.nothingToPull("key profile, " + defaults)
	}
}

// Scenario 3 and SC-004: a real difference next to placed entries is the only one
// listed; the placed entries stay, and the second pull has nothing to do.
func TestSettingsPullRealDifference(t *testing.T) {
	for _, mode := range [][]string{nil, {"--replace"}, {"env"}, {"env", "--replace"}} {
		e := newPullEnv(t, `{"theme":"dark"}`, "--auth-kind", "oauth-login", "--model", "m")
		e.writeDefaultClaudeSettings(`{"theme":"dark","env":{"USER_X":"1","ANTHROPIC_MODEL":"theirs"}}`)
		args := append([]string{"settings", "pull", "claude/work", "--yes"}, mode...)
		dry := e.run(nil, append(args, "--dry-run")...)
		out := e.run(nil, args...)
		for _, text := range []string{dry, out} {
			if n := strings.Count(text, "changed: ") + strings.Count(text, "removed: "); n != 1 || !strings.Contains(text, "changed: env") {
				t.Errorf("%v: want only the real difference:\n%s", mode, text)
			}
		}
		env := envBlock(t, readSettings(t, e.settings))
		if env["USER_X"] != "1" || env["ANTHROPIC_MODEL"] != "m" || env["ANTHROPIC_BASE_URL"] != "" || env["APROFILE_SET_VARS"] != "ANTHROPIC_MODEL" {
			t.Errorf("%v: env after the pull: %v", mode, env)
		}
		e.nothingToPull(strings.Join(mode, " "))
		if out := e.run(nil, "sync"); !strings.Contains(out, "0 changes") {
			t.Errorf("%v: sync after the pull:\n%s", mode, out)
		}
	}
}

// Scenario 4, FR-014: the value a pull brings to a feature entry is what disabling
// the feature leaves, whether the feature replaced a value or not and also when the
// default equals the feature's own value; the difference is listed once.
func TestSettingsPullFeatureOriginals(t *testing.T) {
	const at = "AUTOMODE_DECISION_LOG" // the feature sets it to "1"
	for _, tc := range []struct{ name, before, after string }{
		{"enabled before the default has a value", `{"theme":"dark"}`, `{"theme":"dark","env":{"` + at + `":"0"}}`},
		{"enabled over a value", `{"theme":"dark","env":{"` + at + `":"old"}}`, `{"theme":"dark","env":{"` + at + `":"0"}}`},
		{"default equal to the feature's value", `{"theme":"dark"}`, `{"theme":"dark","env":{"` + at + `":"1"}}`},
		{"default equal, over a value", `{"theme":"dark","env":{"` + at + `":"old"}}`, `{"theme":"dark","env":{"` + at + `":"1"}}`},
	} {
		for _, mode := range [][]string{nil, {"--replace"}} {
			what := tc.name + " " + strings.Join(mode, " ")
			e := newPullEnv(t, tc.before, "--auth-kind", "oauth-login")
			e.run(nil, "features", "claude/work", "--enable", "automode-log")
			e.run(nil, "sync")
			e.nothingToPull(what + ": before the change")
			e.writeDefaultClaudeSettings(tc.after)
			out := e.run(nil, append([]string{"settings", "pull", "claude/work", "--yes"}, mode...)...)
			if n := strings.Count(out, "changed: env"); n != 1 || strings.Contains(out, "removed:") {
				t.Errorf("%s: the difference is listed once:\n%s", what, out)
			}
			if got := envBlock(t, readSettings(t, e.settings))[at]; got != "1" {
				t.Errorf("%s: the feature stays active: %v", what, got)
			}
			e.nothingToPull(what)
			e.run(nil, "features", "claude/work", "--disable", "automode-log")
			e.run(nil, "sync")
			var want struct{ Env map[string]any }
			_ = json.Unmarshal([]byte(tc.after), &want)
			if got := envBlock(t, readSettings(t, e.settings))[at]; got != want.Env[at] {
				t.Errorf("%s: after the disable %v, want %v", what, got, want.Env[at])
			}
			e.nothingToPull(what + ": after the disable")
		}
	}
}

// A merge keeps a previous value the default setup does not have; a replace drops it
// and says so (FR-014).
func TestSettingsPullFeatureOriginalOnlyInProfile(t *testing.T) {
	e := newPullEnv(t, `{"env":{"AUTOMODE_DECISION_LOG":"old"}}`, "--auth-kind", "oauth-login")
	e.run(nil, "features", "claude/work", "--enable", "automode-log")
	e.run(nil, "sync")
	e.writeDefaultClaudeSettings(`{"env":{"USER_X":"1"}}`)
	out := e.run(nil, "settings", "pull", "claude/work", "--yes")
	if strings.Contains(out, "changed: env.AUTOMODE") || strings.Contains(out, "removed:") {
		t.Errorf("a merge has nothing to say about it:\n%s", out)
	}
	e.nothingToPull("merge", nil, []string{"--dry-run"})
	out = e.run(nil, "settings", "pull", "claude/work", "--replace", "--yes")
	if !strings.Contains(out, "removed: env.AUTOMODE_DECISION_LOG") {
		t.Errorf("a replace drops the previous value:\n%s", out)
	}
	e.nothingToPull("replace")
	e.run(nil, "features", "claude/work", "--disable", "automode-log")
	e.run(nil, "sync")
	if v, has := envBlock(t, readSettings(t, e.settings))["AUTOMODE_DECISION_LOG"]; has {
		t.Errorf("the disable restored a value the pull removed: %v", v)
	}
}

// A setting removed with edit but not synced: the default setup's own value is
// pulled and stays, and the old placed value is neither hidden nor put back.
func TestSettingsPullAfterUnsyncedEdit(t *testing.T) {
	e := newPullEnv(t, `{"theme":"dark"}`, "--auth-kind", "oauth-login", "--model", "old")
	e.run(nil, "edit", "claude/work", "--model", "")
	e.writeDefaultClaudeSettings(`{"theme":"dark","env":{"ANTHROPIC_MODEL":"theirs"}}`)
	out := e.run(nil, "settings", "pull", "claude/work", "--yes")
	if !strings.Contains(out, "changed: env") {
		t.Errorf("the default setup's model is pulled:\n%s", out)
	}
	if got := envBlock(t, readSettings(t, e.settings))["ANTHROPIC_MODEL"]; got != "theirs" {
		t.Errorf("model = %v", got)
	}
	e.nothingToPull("after the pull")
	// The edit still has to reach the wrapper and the registry, not the settings.
	if out := e.run(nil, "sync"); strings.Contains(out, "settings.json: set") || strings.Contains(out, "removed env") {
		t.Errorf("sync:\n%s", out)
	}
	if got := envBlock(t, readSettings(t, e.settings))["ANTHROPIC_MODEL"]; got != "theirs" {
		t.Errorf("model after the sync = %v", got)
	}
}

// No secret warning for a value the pull does not copy, because aprofile's own entry
// is at its place; one for a value it copies.
func TestSettingsPullSecretWarnings(t *testing.T) {
	e := newPullEnv(t, `{"theme":"dark"}`, "--auth-kind", "oauth-login")
	e.writeDefaultClaudeSettings(`{"theme":"dark","env":{"ANTHROPIC_API_KEY":"sk-ant-REDACTED","OTHER_TOKEN":"sk-ant-REDACTED"}}`)
	out := e.run(nil, "settings", "pull", "claude/work", "--yes")
	if strings.Contains(out, "ANTHROPIC_API_KEY looks like a secret") || !strings.Contains(out, "env.OTHER_TOKEN looks like a secret") || strings.Contains(out, "sk-ant") {
		t.Errorf("warnings:\n%s", out)
	}
}

// FR-015: after a whole-file replace neither show nor doctor sees a difference.
func TestSettingsPullReplaceShowDoctor(t *testing.T) {
	e := newPullEnv(t, `{"theme":"dark"}`, "--auth-kind", "oauth-login", "--model", "m")
	e.run(nil, "features", "claude/work", "--enable", "automode-log")
	e.run(nil, "sync")
	e.writeDefaultClaudeSettings(`{"theme":"light","statusLine":"x","env":{"ANTHROPIC_BASE_URL":"http://theirs","AUTOMODE_DECISION_LOG":"0"}}`)
	if out := e.run(nil, "show", "claude/work"); !strings.Contains(out, "differ from the default setup") {
		t.Errorf("setup: the settings differ:\n%s", out)
	}
	e.run(nil, "settings", "pull", "claude/work", "--replace", "--yes")
	if out := e.run(nil, "show", "claude/work"); !strings.Contains(out, "same as the default setup") {
		t.Errorf("show:\n%s", out)
	}
	if rep, _ := doctorJSON(t, e.env); findingWith(rep, "claude/work", "", "settings differ") {
		t.Errorf("doctor: %+v", rep.Findings)
	}
}

// Edge case: an unreadable launch record fails every mode and changes nothing,
// instead of taking placed entries for the user's.
func TestSettingsPullUnreadableRecord(t *testing.T) {
	e := newPullEnv(t, `{"theme":"dark"}`, "--auth-kind", "oauth-login")
	writeFile(t, e.record, "{not json")
	before := treeState(t, filepath.Join(e.root, ".local", "share", "aprofile"))
	for _, args := range pullModes {
		out, err := e.tryRun(nil, append([]string{"settings", "pull", "claude/work", "--yes"}, args...)...)
		if err == nil || !strings.Contains(out, "nothing changed") {
			t.Errorf("pull %v: %v\n%s", args, err, out)
		}
	}
	assertTreeUnchanged(t, "pull with an unreadable record", before, treeState(t, filepath.Join(e.root, ".local", "share", "aprofile")))
}

// FR-006: an entry below a linked parent is skipped with the fix.
func TestSettingsPullLinkedParent(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "opencode")
	e.run(nil, "add", "opencode/oc", "--share", "content")
	e.run(nil, "sync")
	linkParent(t, e, "opencode", "oc", "config/opencode")
	before := defaultState(t, e)
	for _, args := range [][]string{nil, {"--replace"}, {"--replace", "--dry-run"}} {
		out := e.run(nil, append([]string{"settings", "pull", "opencode/oc", "--yes"}, args...)...)
		if !strings.Contains(out, "config/opencode/tui.jsonc: skipped (below the link config/opencode; run: aprofile sync --fix-links)") {
			t.Errorf("pull %v:\n%s", args, out)
		}
	}
	assertTreeUnchanged(t, "settings pull", before, defaultState(t, e))
}

// An extra variable at a location that a feature could use is the profile's own while
// the feature is off: the pull hides it like any placed entry (FR-012, FR-013, SC-004).
func TestSettingsPullExtraVariableAtFeatureLocation(t *testing.T) {
	const at = "OTEL_EXPORTER_OTLP_ENDPOINT"
	e := newPullEnv(t, `{"theme":"dark"}`, "--auth-kind", "oauth-login", "--env", at+"=http://mine")
	e.writeDefaultClaudeSettings(`{"theme":"dark","env":{"` + at + `":"http://theirs"}}`)
	e.nothingToPull("extra variable")
	e.writeDefaultClaudeSettings(`{"theme":"light","env":{"` + at + `":"http://theirs"}}`)
	out := e.run(nil, "settings", "pull", "claude/work", "--yes")
	if strings.Contains(out, at) || !strings.Contains(out, "changed: theme") {
		t.Errorf("only the theme differs:\n%s", out)
	}
	if got := envBlock(t, readSettings(t, e.settings))[at]; got != "http://mine" {
		t.Errorf("%s = %v, want the profile's own", at, got)
	}
	e.nothingToPull("extra variable, after a pull")
}

// Lists that hold the same items in another order or number differ for show and
// doctor, so a replace lists and copies them (FR-015); a merge never reorders.
func TestSettingsPullReplaceListOrder(t *testing.T) {
	for _, after := range []string{`["b","a"]`, `["a","b","b"]`} {
		e := newPullEnv(t, `{"permissions":{"allow":["a","b"]}}`, "--auth-kind", "oauth-login")
		e.writeDefaultClaudeSettings(`{"permissions":{"allow":` + after + `}}`)
		e.nothingToPull("merge "+after, nil, []string{"--dry-run"})
		out := e.run(nil, "settings", "pull", "claude/work", "--replace", "--yes")
		if strings.Count(out, "changed: permissions.allow") != 1 || strings.Contains(out, "removed:") {
			t.Errorf("%s: want one change:\n%s", after, out)
		}
		if out := e.run(nil, "show", "claude/work"); strings.Contains(out, "differ from the default setup") {
			t.Errorf("%s: show still reports a difference after --replace:\n%s", after, out)
		}
		e.nothingToPull("after the replace " + after)
	}
}

// A merge keeps an empty list a list, and a null env in the default setup means no
// env (SC-004, FR-015).
func TestSettingsPullEmptyListAndNullEnv(t *testing.T) {
	e := newPullEnv(t, `{"permissions":{"allow":[]}}`, "--auth-kind", "oauth-login")
	e.writeDefaultClaudeSettings(`{"theme":"dark","permissions":{"allow":[]}}`)
	e.run(nil, "settings", "pull", "claude/work", "--yes")
	if perm, _ := readSettings(t, e.settings)["permissions"].(map[string]any); perm == nil || perm["allow"] == nil {
		t.Errorf("the merge turned an empty list into null: %v", perm)
	}
	e.nothingToPull("empty list")

	n := newPullEnv(t, `{"theme":"dark","env":null}`, "--auth-kind", "oauth-login")
	n.nothingToPull("null env")
	if out := n.run(nil, "show", "claude/work"); strings.Contains(out, "differ from the default setup") {
		t.Errorf("null env: show reports a difference:\n%s", out)
	}
}

// The placement after a pull can empty a hand-written endpoint before any sync saw
// it: the user gets the note sync would print (FR-009).
func TestSettingsPullEndpointNote(t *testing.T) {
	for _, asJSON := range []bool{false, true} {
		e := newPullEnv(t, `{"theme":"dark"}`, "--auth-kind", "oauth-login")
		m := readSettings(t, e.settings)
		envBlock(t, m)["ANTHROPIC_BASE_URL"] = "http://hand-written"
		m["apiKeyHelper"] = "echo k"
		data, _ := json.Marshal(m)
		writeFile(t, e.settings, string(data))
		e.writeDefaultClaudeSettings(`{"theme":"light"}`)
		args := []string{"settings", "pull", "claude/work", "--yes"}
		if asJSON {
			args = append(args, "--json")
		}
		out, errOut, err := e.tryRunSplit(nil, args...)
		if err != nil {
			t.Fatalf("%v\n%s%s", err, out, errOut)
		}
		if got := envBlock(t, readSettings(t, e.settings))["ANTHROPIC_BASE_URL"]; got != "" {
			t.Errorf("endpoint after the pull: %v", got)
		}
		text := errOut
		if asJSON {
			var r struct {
				Notes []string `json:"notes"`
			}
			if err := json.Unmarshal([]byte(out), &r); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			text = strings.Join(r.Notes, "\n")
		}
		for _, want := range []string{"ANTHROPIC_BASE_URL is replaced by an empty entry", "edit claude/work --endpoint <url>", "default endpoint"} {
			if !strings.Contains(text, want) {
				t.Errorf("json=%v: note lacks %q:\n%s", asJSON, want, text)
			}
		}
		if strings.Contains(out+errOut, "hand-written") {
			t.Errorf("json=%v: the value is printed:\n%s%s", asJSON, out, errOut)
		}
	}
}

// An env that is not an object blocks the placement of launch entries; replacing the
// whole file repairs it, and every other pull names that way out and changes nothing.
func TestSettingsPullReplaceRepairsBrokenEnv(t *testing.T) {
	e := newPullEnv(t, `{"theme":"dark"}`, "--auth-kind", "oauth-login", "--model", "m")
	const broken = `{"theme":"dark","env":"oops"}`
	writeFile(t, e.settings, broken)
	for _, mode := range [][]string{nil, {"env", "--replace"}} {
		out, err := e.tryRun(nil, append([]string{"settings", "pull", "claude/work", "--yes"}, mode...)...)
		if err == nil || !strings.Contains(out, "aprofile settings pull claude/work --replace") {
			t.Errorf("%v: want an error with the fix (%v):\n%s", mode, err, out)
		}
		if readFile(t, e.settings) != broken {
			t.Errorf("%v: the refused pull changed the file", mode)
		}
	}
	dry := e.run(nil, "settings", "pull", "claude/work", "--replace", "--dry-run")
	out := e.run(nil, "settings", "pull", "claude/work", "--replace", "--yes")
	for _, text := range []string{dry, out} {
		if !strings.Contains(text, "removed: env") {
			t.Errorf("the unusable env is a difference:\n%s", text)
		}
	}
	env := envBlock(t, readSettings(t, e.settings))
	if v, has := env["ANTHROPIC_BASE_URL"]; env["ANTHROPIC_MODEL"] != "m" || !has || v != "" {
		t.Errorf("env after the repair: %v", env)
	}
	e.nothingToPull("after the repair")
}

// A gateway setup that arrives in the default setup after the first sync: the pull
// brings its key command, not its endpoint, which the placed empty entry hides. The
// user is told before confirming (FR-009), and never sees a value.
func TestSettingsPullGatewayKeyWithoutEndpoint(t *testing.T) {
	const gateway = `{"theme":"dark","env":{"ANTHROPIC_BASE_URL":"https://gateway.test"},"apiKeyHelper":"cat /corp/gateway-key"}`
	for _, mode := range [][]string{{"--dry-run"}, {"--yes"}, {"--replace", "--yes"}} {
		e := newPullEnv(t, `{"theme":"dark"}`, "--auth-kind", "oauth-login")
		e.writeDefaultClaudeSettings(gateway)
		out, errOut, err := e.tryRunSplit(nil, append([]string{"settings", "pull", "claude/work"}, mode...)...)
		if err != nil {
			t.Fatalf("%v: %v\n%s%s", mode, err, out, errOut)
		}
		for _, want := range []string{"apiKeyHelper comes with the pull", "ANTHROPIC_BASE_URL does not", "edit claude/work --endpoint <url>", "default endpoint"} {
			if strings.Count(errOut, want) != 1 {
				t.Errorf("%v: want one note with %q:\n%s", mode, want, errOut)
			}
		}
		if strings.Contains(out+errOut, "gateway.test") {
			t.Errorf("%v: the endpoint's value is printed:\n%s%s", mode, out, errOut)
		}
	}
	// With an endpoint of its own the profile keeps it, and there is nothing to say.
	e := newPullEnv(t, `{"theme":"dark"}`, "--auth-kind", "oauth-login", "--endpoint", "http://mine")
	e.writeDefaultClaudeSettings(gateway)
	if _, errOut, err := e.tryRunSplit(nil, "settings", "pull", "claude/work", "--yes"); err != nil || strings.Contains(errOut, "aprofile: note:") {
		t.Errorf("own endpoint: %v\n%s", err, errOut)
	}
}
