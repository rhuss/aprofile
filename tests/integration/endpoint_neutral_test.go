package integration

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Spec 010 US2: a profile started from its folder alone ignores an exported
// endpoint. No real credential and no network is involved.

const exportedEndpoint = "http://exported-gateway.example"

// folderLaunch starts the stub harness with only the config-folder variable set and
// extra exported, and returns the environment a session sees: Claude Code applies the
// env block of the folder's settings.json over the launching environment (spec 004
// research R2, spec 010 research R1).
func (e *env) folderLaunch(name string, extra ...string) map[string]string {
	e.t.Helper()
	dir := e.configDir("claude", name)
	cmd := exec.Command(filepath.Join(e.stubDir, "claude"))
	cmd.Env = append([]string{"HOME=" + e.root, "CLAUDE_CONFIG_DIR=" + dir}, extra...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		e.t.Fatalf("stub: %v\n%s", err, out)
	}
	session := stubEnv(string(out))
	for k, v := range envBlock(e.t, readSettings(e.t, filepath.Join(dir, "settings.json"))) {
		if s, ok := v.(string); ok {
			session[k] = s
		}
	}
	return session
}

// Scenarios 1, 2, 3 and 6.
func TestEndpointFolderLaunch(t *testing.T) {
	e := newEnv(t)
	e.writeDefaultClaudeSettings(`{"theme":"dark"}`)
	e.run(nil, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content")
	e.run(nil, "add", "claude/bare", "--auth-kind", "oauth-login", "--share", "none")
	if out := e.run(nil, "sync", "--dry-run"); !strings.Contains(out, "claude/work: settings.json: set env ANTHROPIC_BASE_URL") {
		t.Errorf("the dry run lists the entry:\n%s", out)
	}
	e.run(nil, "sync")
	for _, n := range []string{"work", "bare"} {
		if got, ok := e.folderLaunch(n, "ANTHROPIC_BASE_URL="+exportedEndpoint)["ANTHROPIC_BASE_URL"]; !ok || got != "" {
			t.Errorf("%s: the session sees endpoint %q (present %v), want empty", n, got, ok)
		}
	}
	if out := e.run(nil, "sync"); !strings.Contains(out, "0 changes") {
		t.Errorf("a second sync changes nothing:\n%s", out)
	}
	// FR-008: the entry does not make the folder less self-contained.
	if f := e.folder("claude/work"); f.Status != "self-contained" || f.Sync != "synced" || len(f.WrapperOnly)+len(f.Unplaced) != 0 {
		t.Errorf("folder: %+v", f)
	}

	e.run(nil, "edit", "claude/work", "--endpoint", "http://own.example")
	out := e.run(nil, "sync")
	if got := e.folderLaunch("work", "ANTHROPIC_BASE_URL="+exportedEndpoint)["ANTHROPIC_BASE_URL"]; got != "http://own.example" {
		t.Errorf("the profile's endpoint: %q", got)
	}
	e.run(nil, "edit", "claude/work", "--endpoint", "")
	out += e.run(nil, "sync")
	if got := e.folderLaunch("work", "ANTHROPIC_BASE_URL="+exportedEndpoint)["ANTHROPIC_BASE_URL"]; got != "" {
		t.Errorf("the empty entry returns: %q", got)
	}
	if strings.Contains(out, "is replaced by an empty entry") {
		t.Errorf("no note for a value aprofile placed:\n%s", out)
	}
}

// FR-010: wrapper launches behave as before; the endpoint a profile sets reaches the
// session from whichever place carries it.
func TestEndpointWrapperLaunch(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude/literal", "--auth-kind", "oauth-login", "--share", "content", "--endpoint", "http://own.example")
	e.run(nil, "add", "claude/ref", "--auth-kind", "oauth-login", "--share", "content", "--env", "ANTHROPIC_BASE_URL=env:MY_GATEWAY")
	e.run(nil, "sync")
	session := func(name string) string {
		t.Helper()
		seen := stubEnv(e.mustWrapper("claude-"+name, []string{"ANTHROPIC_BASE_URL=" + exportedEndpoint, "MY_GATEWAY=http://ref.example"}))
		if v, ok := envBlock(t, readSettings(t, filepath.Join(e.configDir("claude", name), "settings.json")))["ANTHROPIC_BASE_URL"]; ok {
			return v.(string)
		}
		return seen["ANTHROPIC_BASE_URL"]
	}
	if got := session("literal"); got != "http://own.example" {
		t.Errorf("literal endpoint: %q", got)
	}
	if got := session("ref"); got != "http://ref.example" {
		t.Errorf("reference endpoint: %q", got)
	}
}

// Scenario 4 and the edge case "A copied gateway setup": the one-time settings copy
// brings the gateway endpoint in, sync empties it and says where the key goes now.
func TestEndpointCopiedGatewaySetup(t *testing.T) {
	e := newEnv(t)
	e.writeDefaultClaudeSettings(`{"apiKeyHelper":"echo gateway-key","env":{"ANTHROPIC_BASE_URL":"http://secret-gateway.example"}}`)
	e.run(nil, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content")
	want := "aprofile: note: claude/work: settings.json: the profile's own env ANTHROPIC_BASE_URL is replaced by an empty entry, so a launch from the folder no longer uses it; to keep it, set it on the profile: aprofile edit claude/work --endpoint <url>; until then the configured key goes to the harness's default endpoint"
	for _, args := range [][]string{{"sync", "--dry-run"}, {"sync"}} {
		out := e.run(nil, args...)
		if strings.Count(out, want) != 1 || strings.Contains(out, "secret-gateway") {
			t.Errorf("%v: want the note once and never the value:\n%s", args, out)
		}
		if !strings.Contains(out, "claude/work: settings.json: replaced user entry env ANTHROPIC_BASE_URL") {
			t.Errorf("%v: the step is listed:\n%s", args, out)
		}
	}
	if out := e.run(nil, "sync"); !strings.Contains(out, "0 changes") || strings.Contains(out, "is replaced by") {
		t.Errorf("the note is printed once:\n%s", out)
	}
}

// Scenario 5: nothing is written into the linked settings file at share level all.
func TestEndpointShareAll(t *testing.T) {
	e := newEnv(t)
	def := e.writeDefaultClaudeSettings(`{"theme":"dark"}`)
	e.run(nil, "add", "claude/lab", "--auth-kind", "oauth-login", "--share", "all")
	before := treeState(t, filepath.Dir(def))
	e.run(nil, "sync")
	assertTreeUnchanged(t, "sync at all", before, treeState(t, filepath.Dir(def)))
}

// An endpoint only the wrapper carries (a reference value) loses against one in the
// profile's own file: sync says where the credentials go and how to change that.
func TestEndpointInFileBeatsWrapperOnlyEndpoint(t *testing.T) {
	e := newEnv(t)
	e.writeDefaultClaudeSettings(`{"env":{"ANTHROPIC_BASE_URL":"https://old-gateway.test"}}`)
	e.run(nil, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content", "--env", "ANTHROPIC_BASE_URL=env:MY_ENDPOINT")
	for i := range 2 {
		_, errOut, err := e.tryRunSplit([]string{"MY_ENDPOINT=https://mine.test"}, "sync")
		if err != nil || strings.Count(errOut, "env ANTHROPIC_BASE_URL wins over the endpoint set on the profile") != 1 || strings.Contains(errOut, ".test") {
			t.Errorf("sync %d: %v\n%s", i, err, errOut)
		}
	}
	settings := filepath.Join(e.configDir("claude", "work"), "settings.json")
	m := readSettings(t, settings)
	delete(envBlock(t, m), "ANTHROPIC_BASE_URL")
	data, _ := json.Marshal(m)
	writeFile(t, settings, string(data))
	if _, errOut, err := e.tryRunSplit([]string{"MY_ENDPOINT=https://mine.test"}, "sync"); err != nil || strings.Contains(errOut, "wins over") {
		t.Errorf("after the fix: %v\n%s", err, errOut)
	}
}
