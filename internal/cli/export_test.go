package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
)

// Feature 008 T013: aprofile export <target> prints the document the automatic
// run would send, for any target name (FR-008).

func exportSetup(t *testing.T) {
	t.Helper()
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi")
	mustCLI(t, "flavor", "add", "claude/work", "deep", "--model", "opus")
	mustCLI(t, "edit", "claude/work", "--yolo")
	mustCLI(t, "flavor", "add", "claude/work", "careful", "--no-yolo")
	if p := loadProfile(t, "claude", "work"); len(p.Flavors) != 2 {
		t.Fatalf("fixture flavors = %+v", p.Flavors)
	}
}

func parseDoc(t *testing.T, out string) map[string]any {
	t.Helper()
	// The whole output must be exactly the document (FR-008: "and nothing else").
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not exactly one JSON document: %v\n%s", err, out)
	}
	return doc
}

func TestExportCommandPrintsDocument(t *testing.T) {
	exportSetup(t)
	doc := parseDoc(t, mustCLI(t, "export", "corgi"))
	if doc["version"] != float64(1) || doc["target"] != "corgi" {
		t.Errorf("version/target = %v/%v, want 1/corgi\n%v", doc["version"], doc["target"], doc)
	}
	profiles, ok := doc["profiles"].([]any)
	if !ok || len(profiles) != 1 {
		t.Fatalf("profiles = %#v, want the one marked profile", doc["profiles"])
	}
	p := profiles[0].(map[string]any)
	if p["name"] != "work" || p["yolo"] != true {
		t.Errorf("profile = %v", p)
	}
	flavors := p["flavors"].([]any)
	if len(flavors) != 2 || flavors[0].(map[string]any)["name"] != "careful" {
		t.Errorf("flavors = %#v", flavors)
	}
	deep := flavors[1].(map[string]any)
	if deep["name"] != "deep" || deep["yolo"] != true {
		t.Errorf("deep = %v (inherits the profile's yolo)", deep)
	}
}

func TestExportCommandAnyName(t *testing.T) {
	exportSetup(t)
	doc := parseDoc(t, mustCLI(t, "export", "proof"))
	if arr, ok := doc["profiles"].([]any); !ok || len(arr) != 0 {
		t.Errorf("unmarked target's profiles = %#v, want an empty array (exit 0, valid document)", doc["profiles"])
	}
	if doc["target"] != "proof" {
		t.Errorf("target = %v, want proof (any name, configured or not)", doc["target"])
	}
}

func TestExportCommandDeterministicAndCurrent(t *testing.T) {
	exportSetup(t)
	first := mustCLI(t, "export", "corgi")
	second := mustCLI(t, "export", "corgi")
	if first != second {
		t.Errorf("two runs differ:\n%s\n---\n%s", first, second)
	}
	// The unsynced store shows immediately: the document is built from the
	// store, never the registry (spec clarification of 2026-12-13). Marking a
	// second profile for corgi without a sync changes the document right away.
	mustCLI(t, "add", "claude/twin", "--auth-kind", "oauth-login")
	markForExport(t, "claude", "twin", "corgi")
	third := mustCLI(t, "export", "corgi")
	if third == first || strings.Contains(first, "claude-twin") || !strings.Contains(third, `"name": "twin"`) {
		t.Errorf("a store-only change did not show in the document:\n%s\n---\n%s", first, third)
	}
}

// The document never carries the profile's model: the wrapper applies it. This
// pins FR-005 at the CLI surface too.
func TestExportCommandOmitsModel(t *testing.T) {
	exportSetup(t)
	out := mustCLI(t, "export", "corgi")
	if p := loadProfile(t, "claude", "work"); p.Model != "sonnet" {
		t.Fatalf("fixture model = %q", p.Model)
	}
	if strings.Contains(out, "sonnet") {
		t.Errorf("document carries the profile's model:\n%s", out)
	}
}

// Feature 008 T020 (US3) at the CLI surface: a failing target warns to stderr
// and never changes the exit status; a succeeding target prints nothing.

// exportSettings writes an exports section for testing.
func exportSettings(t *testing.T, yaml string) string {
	t.Helper()
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.ConfigDir, "settings.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return paths.ConfigDir
}

func cliScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSyncFailingTargetWarnsButSucceeds(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi")
	dir := t.TempDir()
	fail := cliScript(t, dir, "fail.sh", "echo 'vanilla drifted' >&2\nexit 3\n")
	exportSettings(t, "exports:\n  corgi:\n    - "+fail+"\n")

	out, err := runCLIInput(t, "", "sync")
	if err != nil {
		t.Fatalf("sync failed because of a target (SC-002): %v\n%s", err, out)
	}
	for _, want := range []string{"corgi", "exit status 3", "vanilla drifted"} {
		if !strings.Contains(out, want) {
			t.Errorf("warning lacks %q:\n%s", want, out)
		}
	}
}

func TestSyncSucceedingTargetPrintsNothing(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi")
	dir := t.TempDir()
	ok := cliScript(t, dir, "ok.sh", "exit 0\n")
	exportSettings(t, "exports:\n  corgi:\n    - "+ok+"\n")

	out, err := runCLIInput(t, "", "sync")
	if err != nil {
		t.Fatalf("sync: %v\n%s", err, out)
	}
	// "export target" is the warning wording; the PATH hint's own `export
	// PATH=...` line is unrelated and must not trip the check.
	if strings.Contains(out, "export target") || strings.Contains(out, "warning:") {
		t.Errorf("a succeeding target changed aprofile's output (US3 AS5):\n%s", out)
	}
	// The additive --json section carries the ok run and stays clean JSON.
	js, err := runCLIInput(t, "", "sync", "--json")
	if err != nil {
		t.Fatalf("sync --json: %v\n%s", err, js)
	}
	var rep struct {
		ExportTargets []struct {
			Target string `json:"target"`
			Status string `json:"status"`
		} `json:"export_targets"`
	}
	if err := json.Unmarshal([]byte(js), &rep); err != nil {
		t.Fatalf("sync --json is not clean JSON with the export section: %v\n%s", err, js)
	}
	if len(rep.ExportTargets) != 1 || rep.ExportTargets[0].Target != "corgi" || rep.ExportTargets[0].Status != "ok" {
		t.Errorf("export_targets = %+v", rep.ExportTargets)
	}
}

// Feature 008 T022 (US4): sync --export <target> rebuilds as usual and runs
// only the named target; an unconfigured name fails fast (FR-009).

func TestSyncExportFlagRunsOnlyNamedTarget(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi", "herdr")
	dir := t.TempDir()
	stubA := cliScript(t, dir, "a.sh", "echo run > \""+dir+"/a-ran\"\nexit 0\n")
	stubB := cliScript(t, dir, "b.sh", "echo run > \""+dir+"/b-ran\"\ncat > /dev/null\nexit 0\n")
	exportSettings(t, "exports:\n  corgi:\n    - "+stubA+"\n  herdr:\n    - "+stubB+"\n")

	out, err := runCLIInput(t, "", "sync", "--export", "corgi")
	if err != nil {
		t.Fatalf("sync --export corgi: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "a-ran")); err != nil {
		t.Error("the named target did not run")
	}
	if _, err := os.Stat(filepath.Join(dir, "b-ran")); !os.IsNotExist(err) {
		t.Error("the other configured target ran although --export limited the run")
	}
	// --export limits which targets run, never what sync rebuilds: the registry
	// and wrapper are written as usual (FR-009).
	paths, _ := config.ResolvePaths()
	if _, err := os.Stat(paths.RegistryPath()); err != nil {
		t.Errorf("the registry was not rebuilt as usual: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.BinDir, "claude-work")); err != nil {
		t.Errorf("the wrapper was not rebuilt as usual: %v", err)
	}
}

func TestSyncExportUnconfiguredFailsFast(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi")
	dir := t.TempDir()
	okStub := cliScript(t, dir, "ok.sh", "exit 0\n")
	exportSettings(t, "exports:\n  corgi:\n    - "+okStub+"\n")
	if _, err := os.Stat(filepath.Join(dir, "ok.sh")); err != nil {
		t.Fatal(err)
	}
	// The baseline is captured before the first failing attempt: fail-fast must
	// exit before rebuilding, so the registry has to keep these exact bytes.
	// They still lack the corgi marker: the marking above never synced (only the
	// always-present empty "export_to": [] fields are there).
	paths, _ := config.ResolvePaths()
	before, err := os.ReadFile(paths.RegistryPath())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(before), `"corgi"`) {
		t.Fatalf("fixture registry already carries a marker:\n%s", before)
	}

	out, err := runCLIInput(t, "", "sync", "--export", "migration")
	if err == nil {
		t.Fatalf("an unconfigured target must fail; output:\n%s", out)
	}
	if msg := out + err.Error(); !strings.Contains(msg, "migration") || !strings.Contains(msg, "corgi") {
		t.Errorf("the error must name the missing and the configured targets:\n%s", msg)
	}
	after, err := os.ReadFile(paths.RegistryPath())
	if err != nil || string(before) != string(after) {
		t.Error("sync --export <unconfigured> rebuilt before failing")
	}
	if strings.Contains(string(after), `"corgi"`) {
		t.Errorf("the fail-fast attempt rebuilt the registry with the marker:\n%s", after)
	}
}

// --export with an explicitly empty value (an unset shell variable, say) must
// never silently mean "run every target" (review round 3): it fails fast and
// runs no target at all.
func TestSyncExportEmptyNameFailsFast(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi")
	dir := t.TempDir()
	okStub := cliScript(t, dir, "ok.sh", "echo run > \""+dir+"/ok-ran\"\nexit 0\n")
	exportSettings(t, "exports:\n  corgi:\n    - "+okStub+"\n")

	out, err := runCLIInput(t, "", "sync", "--export", "")
	if err == nil {
		t.Fatalf("an empty --export must fail; output:\n%s", out)
	}
	if msg := out + err.Error(); !strings.Contains(msg, "requires a target name") || !strings.Contains(msg, "corgi") {
		t.Errorf("the error must say the name is required and name the configured targets:\n%s", msg)
	}
	if _, err := os.Stat(filepath.Join(dir, "ok-ran")); !os.IsNotExist(err) {
		t.Error("the empty --export still ran a configured target")
	}
}

// In --json mode a failing target never pollutes stdout (FR-007): the outcome
// rides in export_targets, the live warning goes to stderr, and the command
// still exits 0.
func TestSyncJSONFailingTargetKeepsStdoutClean(t *testing.T) {
	flavorSetup(t)
	markForExport(t, "claude", "work", "corgi")
	dir := t.TempDir()
	fail := cliScript(t, dir, "fail.sh", "echo 'boom from target' >&2\nexit 3\n")
	exportSettings(t, "exports:\n  corgi:\n    - "+fail+"\n")

	stdout, stderr, err := runCLISplit(t, "sync", "--json")
	if err != nil {
		t.Fatalf("a failing target must not fail sync --json: %v\n%s", err, stderr)
	}
	var rep struct {
		ExportTargets []struct {
			Target   string `json:"target"`
			Status   string `json:"status"`
			Error    string `json:"error"`
			Output   string `json:"output"`
			ExitCode int    `json:"exit_code"`
		} `json:"export_targets"`
	}
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("stdout is not clean JSON: %v\n%s", err, stdout)
	}
	if len(rep.ExportTargets) != 1 {
		t.Fatalf("export_targets = %+v\n%s", rep.ExportTargets, stdout)
	}
	r := rep.ExportTargets[0]
	if r.ExitCode != 3 {
		t.Errorf("exit_code = %d, want the stub's exit status 3", r.ExitCode)
	}
	if r.Target != "corgi" || r.Status != "failed" {
		t.Errorf("export_target = %+v, want corgi failed", r)
	}
	if !strings.Contains(r.Error, "exit status 3") || !strings.Contains(r.Output, "boom from target") {
		t.Errorf("export_target error/output = %q / %q, want the exit status and the target's stderr", r.Error, r.Output)
	}
	if !strings.Contains(stderr, "aprofile: warning: export target") || !strings.Contains(stderr, `"corgi"`) {
		t.Errorf("stderr lacks the live warning:\n%s", stderr)
	}
}
