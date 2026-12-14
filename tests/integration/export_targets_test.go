package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Spec 008 T029: the quickstart scenarios end to end with the built binary and a
// /bin/sh stub adapter.

// exportStub installs a stub adapter and configures the corgi target with it:
// the adapter copies its stdin to <outdir>/document.json and appends one line
// per run to <outdir>/runs.
func exportStub(t *testing.T, e *env) string {
	t.Helper()
	out := t.TempDir()
	stub := filepath.Join(out, "adapter.sh")
	script := "#!/bin/sh\ncat > \"$1\"\necho run >> \"$2\"\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	settingsDir := filepath.Join(e.root, ".config", "aprofile")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "exports:\n  corgi:\n    - " + stub + "\n    - " + filepath.Join(out, "document.json") +
		"\n    - " + filepath.Join(out, "runs") + "\n  herdr:\n    - " + stub + "\n    - " + filepath.Join(out, "herdr.json") +
		"\n    - " + filepath.Join(out, "herdr-runs") + "\n"
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return out
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// Quickstart 1 (US1): configure, mark, sync; the captured document equals
// `aprofile export`, and a repeat sync runs the target again with identical
// bytes (US2).
func TestExportQuickstartPush(t *testing.T) {
	e := newEnv(t)
	out := exportStub(t, e)
	e.run(nil, "add", "claude/work", "--share", "none", "--auth-kind", "oauth-login")
	e.run(nil, "flavor", "add", "claude/work", "deep", "--model", "opus", "--effort", "high")
	e.run(nil, "edit", "claude/work", "--export-to", "corgi")
	e.run(nil, "sync")

	doc := mustRead(t, filepath.Join(out, "document.json"))
	// Only the marked profile, with its flavor, and no unmarked profile (US1
	// AS2, AS3: a second profile exists and must not appear).
	e.run(nil, "add", "claude/scratch", "--share", "none", "--auth-kind", "oauth-login")
	e.run(nil, "sync")
	doc = mustRead(t, filepath.Join(out, "document.json"))
	if strings.Contains(doc, "scratch") {
		t.Errorf("an unmarked profile reached the document:\n%s", doc)
	}
	if !strings.Contains(doc, `"name": "deep"`) || strings.Contains(doc, "opus") {
		t.Errorf("the flavor must appear by name only (the wrapper applies its model):\n%s", doc)
	}

	// US1 AS5: the export command prints exactly the bytes the automatic run
	// sends, and nothing else.
	stdout, _, err := e.tryRunSplit(nil, "export", "corgi")
	if err != nil {
		t.Fatalf("export corgi: %v\n%s", err, stdout)
	}
	if stdout != doc {
		t.Errorf("export output differs from the pushed document:\npushed:\n%s\nexport:\n%s", doc, stdout)
	}
	// US2 AS2: a no-op sync runs the target again with a byte-identical
	// document.
	runsBefore := strings.Count(mustRead(t, filepath.Join(out, "runs")), "run")
	e.run(nil, "sync")
	runsAfter := strings.Count(mustRead(t, filepath.Join(out, "runs")), "run")
	if runsAfter != runsBefore+1 {
		t.Errorf("a no-op sync ran the target %d times, want 1", runsAfter-runsBefore)
	}
	if got := mustRead(t, filepath.Join(out, "document.json")); got != doc {
		t.Errorf("the no-op document changed:\n%s\n---\n%s", doc, got)
	}

	// US2 AS4: clearing the last marker sends an empty document.
	e.run(nil, "edit", "claude/work", "--unset-export-to")
	e.run(nil, "sync")
	if doc := mustRead(t, filepath.Join(out, "document.json")); !strings.Contains(doc, `"profiles": []`) {
		t.Errorf("the document after unmarking must be empty:\n%s", doc)
	}
}

// Quickstart 4 (US3): a failing target never breaks aprofile; quickstart 5 and 6
// (US4, US5): --export runs only one target and fails fast on an unconfigured
// name; doctor reports the unconfigured marker.
func TestExportQuickstartFailureAndRepair(t *testing.T) {
	e := newEnv(t)
	exportStub(t, e) // a working config first; overwritten by the broken one below
	settings := filepath.Join(e.root, ".config", "aprofile", "settings.yaml")

	e.run(nil, "add", "claude/work", "--share", "none", "--auth-kind", "oauth-login")
	e.run(nil, "add", "claude/twin", "--share", "none", "--auth-kind", "oauth-login")
	e.run(nil, "edit", "claude/work", "--export-to", "corgi", "--export-to", "herdr")

	// US3: a failing command warns; the sync succeeds.
	broken := "exports:\n  corgi:\n    - /nonexistent/adapter\n  herdr:\n    - /nonexistent/adapter\n"
	if err := os.WriteFile(settings, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	if outb, err := e.tryRun(nil, "sync"); err != nil {
		t.Fatalf("a broken target must not fail sync (SC-002): %v\n%s", err, outb)
	} else if !strings.Contains(outb, "not runnable") {
		t.Errorf("missing the not-runnable warning:\n%s", outb)
	}

	// Repair with the working stub and re-push by hand (US4): only the named
	// target runs. The repaired settings capture into their own directory.
	out2 := exportStub(t, e)
	if outb, err := e.tryRun(nil, "sync", "--export", "corgi"); err != nil {
		t.Fatalf("sync --export corgi: %v\n%s", err, outb)
	}
	if _, err := os.Stat(filepath.Join(out2, "document.json")); err != nil {
		t.Fatal("the named target did not run")
	}
	if _, err := os.Stat(filepath.Join(out2, "herdr.json")); !os.IsNotExist(err) {
		t.Error("sync --export corgi also ran the other target")
	}

	// US4 AS3: an unconfigured name fails fast and names the configured ones.
	if outb, err := e.tryRun(nil, "sync", "--export", "migration"); err == nil {
		t.Fatalf("an unconfigured target must fail:\n%s", outb)
	} else if !strings.Contains(outb, "corgi") || !strings.Contains(outb, "herdr") {
		t.Errorf("the error must name the configured targets:\n%s", outb)
	}

	// US5: a marker without a command is a doctor finding that names the entry;
	// doctor exits non-zero because the finding is a problem.
	e.run(nil, "edit", "claude/twin", "--export-to", "zeta")
	outb, err := e.tryRun(nil, "doctor")
	if err == nil {
		t.Fatalf("doctor must exit non-zero on the unconfigured-marker problem:\n%s", outb)
	}
	if !strings.Contains(outb, "exports.zeta") || !strings.Contains(outb, "claude/twin") {
		t.Errorf("doctor must name the unconfigured marker:\n%s", outb)
	}
}
