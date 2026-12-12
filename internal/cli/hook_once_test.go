package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/testutil"
)

// FR-011: the exec hook's env operation runs once per profile and command. The
// folder status and the wrapper status (list, show, doctor) and the folder
// placement and the wrapper render (sync) take their carrier decision from the
// same output instead of running a possibly slow hook two or three times.
func TestEnvHookRunsOncePerProfileAndCommand(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "claude.yaml"),
		"name: claude\nexec_hook:\n  operations: [env]\n")
	calls := filepath.Join(h.Root, "env-hook-calls")
	installCLIHook(t, "claude", "#!/bin/sh\ncat >/dev/null\necho \"$1\" >>"+calls+"\necho HOOK_REGION=eu-west\n")
	for _, n := range []string{"one", "two"} {
		if out, err := runCLI(t, "add", "claude/"+n, "--auth-kind", "oauth-login", "--share", "content"); err != nil {
			t.Fatalf("add %s: %v\n%s", n, err, out)
		}
	}
	count := func() int {
		data, err := os.ReadFile(calls)
		if os.IsNotExist(err) {
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(data), "env\n")
	}
	for _, c := range []struct {
		args  []string
		calls int
	}{
		{[]string{"sync"}, 2},
		{[]string{"sync", "--dry-run"}, 2},
		{[]string{"list"}, 2},
		{[]string{"list", "--json"}, 2},
		{[]string{"show", "claude/one"}, 1},
		{[]string{"show", "claude/one", "--json"}, 1},
		{[]string{"doctor"}, 2},
	} {
		before := count()
		out, _ := runCLI(t, c.args...)
		if got := count() - before; got != c.calls {
			t.Errorf("%v ran the env hook %d times, want %d (once per profile):\n%s", c.args, got, c.calls, out)
		}
	}
	// The single run feeds both views: the wrapper sync wrote is current.
	out, err := runCLI(t, "show", "claude/one")
	if err != nil {
		t.Fatalf("show: %v\n%s", err, out)
	}
	if !strings.Contains(out, "[synced]") || !strings.Contains(out, "folder sync:    synced") {
		t.Errorf("show should report the wrapper and the folder synced:\n%s", out)
	}
}
