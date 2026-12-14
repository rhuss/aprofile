package sync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/export"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
)

// Feature 008 T015: a non-dry-run sync runs every configured target once, after
// the registry is written, with that target's document on stdin (FR-006).

type exportFixture struct {
	paths *config.Paths
	set   *harness.Set
	store *profile.Store
	out   string // the stub adapter's output directory
}

// stubTarget sets up a sync fixture whose settings configure one target, t,
// pointing at a sh adapter that counts its runs, copies its stdin to
// doc-<n>.json and records whether the registry file existed when it ran.
func stubTarget(t *testing.T, exportsYAML string) *exportFixture {
	t.Helper()
	paths, set, store := setup(t, exportDef())
	out := t.TempDir()
	stub := filepath.Join(out, "stub.sh")
	script := `#!/bin/sh
out="$1"; reg="$2"
n=$(cat "$out/count" 2>/dev/null || echo 0)
n=$((n+1))
echo $n > "$out/count"
cat > "$out/doc-$n.json"
if [ -f "$reg" ]; then echo before > "$out/order-$n"; else echo after > "$out/order-$n"; fi
`
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := strings.ReplaceAll(exportsYAML, "@stub@", stub)
	yaml = strings.ReplaceAll(yaml, "@out@", out)
	yaml = strings.ReplaceAll(yaml, "@registry@", paths.RegistryPath())
	if err := os.MkdirAll(paths.ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.ConfigDir, "settings.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return &exportFixture{paths: paths, set: set, store: store, out: out}
}

func exportDef() map[string]string {
	return map[string]string{"claude": "name: claude\nbinary: claude\nwrapper_prefix: claude\nconfig_env:\n  CLAUDE_CONFIG_DIR: \".\"\n"}
}

func (f *exportFixture) run(t *testing.T, opts Options) *Result {
	t.Helper()
	s, err := config.LoadSettings(f.paths.ConfigDir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(f.paths, f.set, f.store, s, opts)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (f *exportFixture) readFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.out, name))
	if err != nil {
		t.Fatalf("read %s: %v (the target did not run)", name, err)
	}
	return string(data)
}

func TestSyncRunsConfiguredTargetOnceAfterRegistry(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @stub@\n    - @out@\n    - @registry@\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "other"}); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, Options{})

	if n := len(res.ExportRuns); n != 1 || res.ExportRuns[0].Target != "t" || res.ExportRuns[0].Status != "ok" {
		t.Errorf("ExportRuns = %+v, want one ok run of t", res.ExportRuns)
	}
	if got := strings.TrimSpace(f.readFile(t, "count")); got != "1" {
		t.Errorf("target ran %s times, want exactly once per sync", got)
	}
	if got := strings.TrimSpace(f.readFile(t, "order-1")); got != "before" {
		t.Error("the target did not run after the registry write (the registry was missing when it started)")
	}
	// The document on stdin holds only the marked profile and is exactly the
	// document the builder produces (US1 AS5, byte-for-byte).
	doc, err := export.Build(f.store, f.set, f.paths, "t")
	if err != nil {
		t.Fatal(err)
	}
	want, err := export.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.readFile(t, "doc-1.json"); got != string(want) {
		t.Errorf("captured document differs from the built one:\n%s\n---\n%s", got, want)
	}
	if strings.Contains(f.readFile(t, "doc-1.json"), "other") {
		t.Error("an unmarked profile reached the document")
	}
	// A clean run adds no problems (FR-007: target warnings are never problems).
	if res.HasProblems() {
		t.Errorf("the target run polluted the problems: %v", res.Problems)
	}
}

func TestSyncRunsTargetWithNoMarkedProfiles(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @stub@\n    - @out@\n    - @registry@\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "plain"}); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, Options{})
	if len(res.ExportRuns) != 1 || res.ExportRuns[0].Status != "ok" {
		t.Fatalf("ExportRuns = %+v, want the configured target to run even with nothing marked", res.ExportRuns)
	}
	if doc := f.readFile(t, "doc-1.json"); !strings.Contains(doc, `"profiles": []`) {
		t.Errorf("the empty document is wrong:\n%s", doc)
	}
}

func TestSyncNoExportsRunsZeroTargets(t *testing.T) {
	f := stubTarget(t, "disable_shell_edit: true\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, Options{})
	if len(res.ExportRuns) != 0 {
		t.Errorf("ExportRuns = %+v, want none (nothing configured)", res.ExportRuns)
	}
	if _, err := os.Stat(filepath.Join(f.out, "count")); !os.IsNotExist(err) {
		t.Error("something ran although no target is configured (SC: zero subprocesses)")
	}
}

// Feature 008 T018 (US2): the trigger rules. Every registry rewrite (today:
// every non-dry-run sync) runs the targets, identical rewrites included; dry
// runs and failed writes never do (FR-006).

func TestSyncNoOpStillRunsTargetWithIdenticalDocument(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @stub@\n    - @out@\n    - @registry@\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, Options{})
	if !res.Changed() || len(res.ExportRuns) != 1 {
		t.Fatalf("first sync: changed=%v runs=%+v", res.Changed(), res.ExportRuns)
	}
	first := f.readFile(t, "doc-1.json")

	// A sync that changes nothing still runs the target...
	res = f.run(t, Options{})
	if res.Changed() {
		t.Fatalf("second sync changed something: %v", res.Changes)
	}
	if len(res.ExportRuns) != 1 || res.ExportRuns[0].Status != "ok" {
		t.Fatalf("no-op sync runs = %+v, want the target to run anyway (FR-006)", res.ExportRuns)
	}
	if got := strings.TrimSpace(f.readFile(t, "count")); got != "2" {
		t.Errorf("target ran %s times, want 2", got)
	}
	// ...with a byte-identical document (determinism, US2 AS2).
	if f.readFile(t, "doc-2.json") != first {
		t.Errorf("the no-op document differs:\n%s\n---\n%s", first, f.readFile(t, "doc-2.json"))
	}
}

func TestSyncDryRunRunsNoTarget(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @stub@\n    - @out@\n    - @registry@\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, Options{DryRun: true})
	if len(res.ExportRuns) != 0 {
		t.Errorf("ExportRuns = %+v, want none: a dry run writes nothing and runs nothing (US2 AS6)", res.ExportRuns)
	}
	if _, err := os.Stat(filepath.Join(f.out, "count")); !os.IsNotExist(err) {
		t.Error("the target ran during a dry run")
	}
}

func TestSyncFailedRegistryWriteRunsNoTarget(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @stub@\n    - @out@\n    - @registry@\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	// A directory where the registry file belongs makes the registry write fail
	// before the export section: no target may run (US2 AS5).
	if err := os.MkdirAll(f.paths.RegistryPath(), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := config.LoadSettings(f.paths.ConfigDir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Run(f.paths, f.set, f.store, s, Options{})
	if err == nil {
		t.Fatal("the registry write should have failed")
	}
	if _, err := os.Stat(filepath.Join(f.out, "count")); !os.IsNotExist(err) {
		t.Error("a target ran although the registry write failed")
	}
}

func TestSyncRemovalEmptiesDocument(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @stub@\n    - @out@\n    - @registry@\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	f.run(t, Options{})
	// Removing the marked profile (what `aprofile remove` + sync means here) and
	// clearing the last marker both leave the target holding nothing (US2 AS3,
	// AS4): it still runs, with an empty document.
	if err := f.store.Remove("claude", "work"); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, Options{})
	if len(res.ExportRuns) != 1 {
		t.Fatalf("runs = %+v, want the target to run after a removal", res.ExportRuns)
	}
	if doc := f.readFile(t, "doc-2.json"); !strings.Contains(doc, `"profiles": []`) {
		t.Errorf("removed profile still in the document:\n%s", doc)
	}
}

// Feature 008 T020 (US3): failure isolation. A target that fails, does not
// exist or hangs warns and never changes the aprofile command's outcome; the
// other targets still run (FR-007, SC-002).

func writeScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestSyncTargetFailureWarnsWithOutput(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @out@/fail.sh\n")
	writeScript(t, filepath.Join(f.out, "fail.sh"), "echo 'drift detected: vanilla changed' >&2\nexit 3\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, Options{})
	if len(res.ExportRuns) != 1 {
		t.Fatalf("runs = %+v", res.ExportRuns)
	}
	r := res.ExportRuns[0]
	if r.Status != export.StatusFailed || r.Err == nil {
		t.Errorf("run = %+v, want failed with the exit error", r)
	}
	if r.Output == "" || !strings.Contains(r.Output, "drift detected") {
		t.Errorf("captured output = %q, want the target's stderr shown in the warning", r.Output)
	}
	w := export.Warning(r)
	if !strings.Contains(w, `"t"`) || !strings.Contains(w, "exit status 3") || !strings.Contains(w, "drift detected") {
		t.Errorf("warning = %q, want target, status and output", w)
	}
	// The sync itself stays clean and successful (SC-002).
	if res.HasProblems() {
		t.Errorf("problems = %v; a failed target is a warning, never a problem", res.Problems)
	}
}

func TestSyncMissingTargetWarns(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - /nonexistent/dir/adapter\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, Options{})
	if len(res.ExportRuns) != 1 || res.ExportRuns[0].Status != export.StatusFailed {
		t.Fatalf("runs = %+v, want one failed run", res.ExportRuns)
	}
	if !strings.Contains(export.Warning(res.ExportRuns[0]), "not runnable") {
		t.Errorf("warning = %q, want the not-runnable wording (US3 AS2)", export.Warning(res.ExportRuns[0]))
	}
}

func TestSyncTimeoutKillsTarget(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @out@/hang.sh\n")
	writeScript(t, filepath.Join(f.out, "hang.sh"), "sleep 30\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	orig := export.RunTimeout
	export.RunTimeout = 200 * time.Millisecond
	t.Cleanup(func() { export.RunTimeout = orig })
	res := f.run(t, Options{}) // would block for 30s if the timeout did not kill
	if len(res.ExportRuns) != 1 || res.ExportRuns[0].Status != export.StatusTimeout {
		t.Fatalf("runs = %+v, want one timeout run (US3 AS3)", res.ExportRuns)
	}
}

func TestSyncSecondTargetRunsAfterFirstFails(t *testing.T) {
	f := stubTarget(t, "exports:\n  a:\n    - @out@/fail.sh\n  b:\n    - @stub@\n    - @out@\n    - @registry@\n")
	writeScript(t, filepath.Join(f.out, "fail.sh"), "exit 1\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"a", "b"}}); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, Options{})
	if len(res.ExportRuns) != 2 {
		t.Fatalf("runs = %+v, want both targets to run (US3 AS4)", res.ExportRuns)
	}
	// Sorted order: a (failed) then b (ok).
	if res.ExportRuns[0].Target != "a" || res.ExportRuns[0].Status != export.StatusFailed ||
		res.ExportRuns[1].Target != "b" || res.ExportRuns[1].Status != export.StatusOK {
		t.Errorf("runs = %+v, want a failed then b ok, in sorted order", res.ExportRuns)
	}
	if strings.TrimSpace(f.readFile(t, "count")) != "1" {
		t.Error("the second target did not run")
	}
}

// FR-010: a malformed exports entry is a warned, skipped target at run time,
// with its own outcome in the result; the valid targets still run.
func TestSyncMalformedEntryWarnsAtRunTime(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @stub@\n    - @out@\n    - @registry@\n  broken: /bin/adapter --flag\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	var warns strings.Builder
	res := f.run(t, Options{ExportWarn: func(line string) { warns.WriteString(line + "\n") }}) // fails the test if Run errs

	if strings.TrimSpace(f.readFile(t, "count")) != "1" {
		t.Error("the valid target did not run")
	}
	if w := warns.String(); !strings.Contains(w, "\"broken\"") || !strings.Contains(w, "malformed in settings") || !strings.Contains(w, "expected a list of arguments") {
		t.Errorf("warning = %q, want the malformed target with its reason", w)
	}
	var broken, ok bool
	for _, r := range res.ExportRuns {
		if r.Target == "broken" {
			broken = true
			if r.Status != export.StatusFailed {
				t.Errorf("broken run status = %q, want failed", r.Status)
			}
		}
		if r.Target == "t" && r.Status == export.StatusOK {
			ok = true
		}
	}
	if !broken {
		t.Errorf("runs = %+v, want a failed outcome for the malformed target", res.ExportRuns)
	}
	if !ok {
		t.Errorf("runs = %+v, want the valid target's ok outcome", res.ExportRuns)
	}
	if res.HasProblems() {
		t.Errorf("problems = %v; a malformed entry warns, it is never a problem", res.Problems)
	}
}

// A target that exits 0 while a grandchild holds the pipes until the grace
// expires (ErrWaitDelay) counts as ok: the target's own work succeeded.
func TestSyncGrandchildHoldingPipesCountsAsOK(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @out@/hold.sh\n")
	writeScript(t, filepath.Join(f.out, "hold.sh"), "sleep 5 &\nexit 0\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	// Runs about one killGrace (2s), bounded by cmd.WaitDelay, not the sleep.
	res := f.run(t, Options{})
	if len(res.ExportRuns) != 1 {
		t.Fatalf("runs = %+v", res.ExportRuns)
	}
	if r := res.ExportRuns[0]; r.Status != export.StatusOK || r.Err != nil {
		t.Errorf("run = %+v, want ok with no error (the command itself exited 0)", r)
	}
}

// A chatty target's captured output is capped, so a runaway loop cannot flood
// the warning or `sync --json`.
func TestSyncOutputCaptureCapped(t *testing.T) {
	f := stubTarget(t, "exports:\n  t:\n    - @out@/loud.sh\n")
	writeScript(t, filepath.Join(f.out, "loud.sh"),
		"i=0\nwhile [ $i -lt 20000 ]; do echo \"0123456789abcdef\"; i=$((i+1)); done\necho >&2 done\nexit 3\n")
	if err := f.store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	res := f.run(t, Options{})
	if len(res.ExportRuns) != 1 || res.ExportRuns[0].Status != export.StatusFailed {
		t.Fatalf("runs = %+v, want one failed run", res.ExportRuns)
	}
	r := res.ExportRuns[0]
	if !strings.Contains(r.Output, "(target output truncated at 64 KiB)") {
		t.Errorf("captured output lacks the truncation marker:\n%s", r.Output)
	}
	if n := len(r.Output); n > 70*1024 {
		t.Errorf("captured output = %d bytes, want at most 70 KiB (the cap is 64 KiB)", n)
	}
}

// FR-011 at the registry surface: the flavor's yolo is the effective value
// (Profile.FlavorYolo), not the profile's own setting: a profile with yolo on
// and a flavor that turns it off carries yolo true ... flavors[0].yolo false.
func TestRegistryCarriesEffectiveFlavorYolo(t *testing.T) {
	paths, set, store := setup(t, exportDef())
	off := false
	p := &profile.Profile{Harness: "claude", Name: "work", Yolo: true,
		Flavors: []profile.Flavor{{Name: "careful", Yolo: &off}}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	s, err := config.LoadSettings(paths.ConfigDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Run(paths, set, store, s, Options{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(paths.RegistryPath())
	if err != nil {
		t.Fatalf("read registry: %v (the sync did not write it)", err)
	}
	var reg struct {
		Profiles []struct {
			Name    string `json:"name"`
			Yolo    bool   `json:"yolo"`
			Flavors []struct {
				Name string `json:"name"`
				Yolo bool   `json:"yolo"`
			} `json:"flavors"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(data, &reg); err != nil {
		t.Fatalf("registry is not JSON: %v\n%s", err, data)
	}
	var found bool
	for _, e := range reg.Profiles {
		if e.Name != "work" {
			continue
		}
		found = true
		if !e.Yolo {
			t.Errorf("entry yolo = %v, want true (the profile's own setting)", e.Yolo)
		}
		if len(e.Flavors) != 1 || e.Flavors[0].Name != "careful" || e.Flavors[0].Yolo {
			t.Errorf("flavors = %+v, want one careful flavor with yolo false", e.Flavors)
		}
	}
	if !found {
		t.Fatalf("claude/work missing from the registry:\n%s", data)
	}
}
