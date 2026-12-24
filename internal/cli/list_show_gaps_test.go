package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 009 T012 / FR-007: show lists the profile's declines next to its hook
// sets, and show --json (the shared profile JSON) carries them as an additive
// field.

// twoEntryDefault adds a matcher-less Stop hook to the default setup, so a
// second entry can be declined.
func twoEntryDefault(t *testing.T) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Join(home, ".claude", "settings.json"),
		`{"permissions": {}, "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "~/.claude/hooks/rtk.sh"}]}], "Stop": [{"hooks": [{"type": "command", "command": "notify.sh"}]}]}}`)
}

func showDeclinedProfile(t *testing.T) {
	t.Helper()
	declineSetup(t)
	twoEntryDefault(t)
	mustCLI(t, "hook-sets", "decline", "claude/work", "--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	mustCLI(t, "hook-sets", "decline", "claude/work", "--event", "Stop", "--command", "notify.sh")
}

func TestShowListsDeclinedHooks(t *testing.T) {
	showDeclinedProfile(t)
	out := mustCLI(t, "show", "claude/work")
	hookSetsIdx := strings.Index(out, "hook sets:")
	declinedIdx := strings.Index(out, "declined hooks:")
	if declinedIdx < 0 {
		t.Fatalf("show must list the declines:\n%s", out)
	}
	if hookSetsIdx < 0 || declinedIdx < hookSetsIdx {
		t.Errorf("the declined hooks line belongs next to (after) the hook sets line:\n%s", out)
	}
	if !strings.Contains(out, `PreToolUse Bash "~/.claude/hooks/rtk.sh"`) || !strings.Contains(out, `Stop "notify.sh"`) {
		t.Errorf("show must name each declined entry:\n%s", out)
	}
}

func TestShowJSONCarriesDeclinedHooks(t *testing.T) {
	showDeclinedProfile(t)
	js := mustCLI(t, "show", "claude/work", "--json")
	var doc struct {
		DeclinedHooks []struct {
			Event   string `json:"event"`
			Matcher string `json:"matcher"`
			Command string `json:"command"`
		} `json:"declined_hooks"`
	}
	if err := json.Unmarshal([]byte(js), &doc); err != nil {
		t.Fatalf("show --json: %v\n%s", err, js)
	}
	if len(doc.DeclinedHooks) != 2 {
		t.Fatalf("declined_hooks = %+v, want two entries", doc.DeclinedHooks)
	}
	// Sorted, and the matcher key only on the entry that has one.
	if doc.DeclinedHooks[0].Event != "PreToolUse" || doc.DeclinedHooks[0].Matcher != "Bash" || doc.DeclinedHooks[0].Command != rtkCommand {
		t.Errorf("first decline = %+v", doc.DeclinedHooks[0])
	}
	if doc.DeclinedHooks[1].Event != "Stop" || doc.DeclinedHooks[1].Matcher != "" || doc.DeclinedHooks[1].Command != "notify.sh" {
		t.Errorf("second decline = %+v", doc.DeclinedHooks[1])
	}
	if strings.Count(js, `"matcher"`) != 1 {
		t.Errorf("matcher should be carried only for the entry that has one:\n%s", js)
	}

	// list --json shares the profile JSON, so it carries the field too.
	js = mustCLI(t, "list", "--json")
	if !strings.Contains(js, `"declined_hooks"`) {
		t.Errorf("list --json must carry declined_hooks:\n%s", js)
	}
	// A profile without declines omits the field entirely.
	mustCLI(t, "add", "claude/plain", "--auth-kind", "oauth-login", "--share", "content")
	js = mustCLI(t, "show", "claude/plain", "--json")
	if strings.Contains(js, "declined_hooks") {
		t.Errorf("a decline-free profile omits the field:\n%s", js)
	}
}
