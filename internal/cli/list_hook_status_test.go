package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/rhuss/aprofile/internal/testutil"
)

// M13: when the exec hook's env operation fails, list shows the wrapper status as
// unknown and says why once per harness on stderr, instead of once per profile or
// not at all.
func TestListExplainsUnknownWrapperStatusOncePerHarness(t *testing.T) {
	h := testutil.HermeticHome(t)
	t.Setenv("PATH", "/usr/bin:/bin")
	for _, n := range []string{"one", "two"} {
		if out, err := runCLI(t, "add", "claude/"+n, "--auth-kind", "oauth-login"); err != nil {
			t.Fatalf("add %s: %v\n%s", n, err, out)
		}
	}
	if out, err := runCLI(t, "sync"); err != nil {
		t.Fatalf("sync: %v\n%s", err, out)
	}

	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "claude.yaml"),
		"name: claude\nexec_hook:\n  operations: [env]\n")
	installCLIHook(t, "claude", "#!/bin/sh\ncat >/dev/null\necho 'hook broke' >&2\nexit 3\n")

	for _, args := range [][]string{{"list"}, {"list", "--json"}} {
		out, err := runCLI(t, args...)
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		if n := strings.Count(out, "wrapper status of claude profiles is unknown"); n != 1 {
			t.Errorf("%v: the reason should be printed once per harness, got %d times:\n%s", args, n, out)
		}
		if !strings.Contains(out, "hook broke") || !strings.Contains(out, "env") {
			t.Errorf("%v: the reason should name the hook's error:\n%s", args, out)
		}
	}
	out, _ := runCLI(t, "list")
	if n := strings.Count(out, "  unknown  "); n != 2 {
		t.Errorf("both profiles should show status unknown, got %d:\n%s", n, out)
	}
}

// The TUI's profile list needs the wrapper status alone: for a profile whose
// wrapper is not on disk it says missing without running the exec hook (the
// folder planner list and show run is not needed), and it still judges a
// written wrapper from the hook's output.
func TestWrapperStatusRunsNoHookForMissingWrapper(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "claude.yaml"),
		"name: claude\nexec_hook:\n  operations: [env]\n")
	marker := filepath.Join(h.Root, "hook-ran")
	installCLIHook(t, "claude", "#!/bin/sh\ncat >/dev/null\ntouch "+marker+"\n")
	if out, err := runCLI(t, "add", "claude", "work", "--auth-kind", "oauth-login", "--share", "content"); err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	cmd := &cobra.Command{}
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	a, err := newApp(cmd)
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.store.Load("claude", "work")
	if err != nil {
		t.Fatal(err)
	}
	def, _ := a.set.Get("claude")
	if def.FolderLaunch == nil {
		t.Fatal("the test needs a harness with folder launch settings")
	}
	if err := os.Remove(filepath.Join(a.paths.BinDir, def.WrapperName("work"))); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	_ = os.Remove(marker)

	if got := a.wrapperStatus(p, def); got != "missing" {
		t.Errorf("wrapperStatus = %q, want missing", got)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("wrapperStatus ran the exec hook for a profile without a wrapper")
	}

	if out, err := runCLI(t, "sync"); err != nil {
		t.Fatalf("sync: %v\n%s", err, out)
	}
	_ = os.Remove(marker)
	if got := a.wrapperStatus(p, def); got != "synced" {
		t.Errorf("wrapperStatus after sync = %q, want synced", got)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Error("wrapperStatus should run the exec hook to judge a wrapper on disk")
	}
}
