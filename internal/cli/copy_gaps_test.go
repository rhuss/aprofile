package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Spec 009 T012 / FR-007: copy carries declines within the same harness and
// drops them across harnesses, reporting both (the flavors precedent, spec 007
// FR-023: a decline references its own harness's default setup).

func copyDeclineSetup(t *testing.T) {
	t.Helper()
	declineSetup(t)
	twoEntryDefault(t)
	mustCLI(t, "hook-sets", "decline", "claude/work", "--event", "PreToolUse", "--matcher", "Bash", "--command", rtkCommand)
	mustCLI(t, "hook-sets", "decline", "claude/work", "--event", "Stop", "--command", "notify.sh")
}

func TestCopySameHarnessCarriesDeclines(t *testing.T) {
	copyDeclineSetup(t)
	out := mustCLI(t, "copy", "claude/work", "claude/twin")
	if !strings.Contains(out, "declined hooks carried:") || !strings.Contains(out, "PreToolUse|Bash|"+rtkCommand) {
		t.Errorf("the copy report should name the carried declines:\n%s", out)
	}
	src, dst := loadProfile(t, "claude", "work"), loadProfile(t, "claude", "twin")
	if !reflect.DeepEqual(dst.DeclinedHooks, src.DeclinedHooks) {
		t.Errorf("target declines = %+v, want the source's %+v", dst.DeclinedHooks, src.DeclinedHooks)
	}
}

func TestCopyCrossHarnessDropsDeclines(t *testing.T) {
	copyDeclineSetup(t)
	js := mustCLI(t, "copy", "claude/work", "codex/twin", "--json")
	var rep struct {
		DeclinedHooksCarried []string `json:"declined_hooks_carried"`
		DeclinedHooksLeftOut []string `json:"declined_hooks_left_out"`
	}
	if err := json.Unmarshal([]byte(js), &rep); err != nil {
		t.Fatalf("copy --json: %v\n%s", err, js)
	}
	if len(rep.DeclinedHooksCarried) != 0 {
		t.Errorf("a cross-harness copy carries no declines: %+v", rep.DeclinedHooksCarried)
	}
	want := []string{"PreToolUse|Bash|" + rtkCommand, "Stop||notify.sh"}
	if !reflect.DeepEqual(rep.DeclinedHooksLeftOut, want) {
		t.Errorf("declined_hooks_left_out = %v, want %v", rep.DeclinedHooksLeftOut, want)
	}
	if p := loadProfile(t, "codex", "twin"); len(p.DeclinedHooks) != 0 {
		t.Errorf("the cross-harness target must not hold declines: %+v", p.DeclinedHooks)
	}

	// The text report names what was left out.
	out := mustCLI(t, "copy", "claude/work", "codex/third")
	if !strings.Contains(out, "declined hooks left out:") {
		t.Errorf("the copy report should name the left-out declines:\n%s", out)
	}
}

// The report fields appear only when there is something to report.
func TestCopyDeclinesReportOnlyWhenPresent(t *testing.T) {
	declineSetup(t)
	js := mustCLI(t, "copy", "claude/work", "claude/twin", "--json")
	if strings.Contains(js, "declined_hooks_carried") || strings.Contains(js, "declined_hooks_left_out") {
		t.Errorf("a copy without declines reports no declined_hooks fields:\n%s", js)
	}
	if p := loadProfile(t, "claude", "twin"); len(p.DeclinedHooks) != 0 {
		t.Errorf("no declines should be carried: %+v", p.DeclinedHooks)
	}
}
