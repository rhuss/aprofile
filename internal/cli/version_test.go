package cli

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/buildinfo"
)

// TestVersionFlagContract pins what sandcast's recipe check relies on: the
// version line goes to stdout, the command succeeds, nothing comes before the
// line, and the first dotted number on it is the version. It runs without any
// aprofile config, as on a fresh machine or in a sandbox image.
func TestVersionFlagContract(t *testing.T) {
	oldV, oldC, oldD := buildinfo.Version, buildinfo.Commit, buildinfo.Date
	t.Cleanup(func() { buildinfo.Version, buildinfo.Commit, buildinfo.Date = oldV, oldC, oldD })
	buildinfo.Version, buildinfo.Commit, buildinfo.Date = "0.3.0", "61417a1", "2026-12-19T14:03:22Z"
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	root := NewRootCmd()
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs([]string{"--version"})
	if err := root.Execute(); err != nil {
		t.Fatalf("--version returned error: %v", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	const want = "aprofile 0.3.0 (commit 61417a1, built 2026-12-19T14:03:22Z)\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	first, _, _ := strings.Cut(stdout.String(), "\n")
	if got := regexp.MustCompile(`\d+\.\d+(\.\d+)?`).FindString(first); got != "0.3.0" {
		t.Errorf("first dotted number = %q, want 0.3.0", got)
	}
}
