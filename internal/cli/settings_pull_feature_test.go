package cli

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 006 SC-002 after settings pull: a value the pull writes at an active
// feature's location is what disabling the feature restores (not the value from
// before the pull), a value the pull removes leaves nothing to restore, and the
// snapshot of a location the pull leaves alone stays.
func TestSettingsPullRefreshesFeatureRecovery(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		endpoint any // OTEL_EXPORTER_OTLP_ENDPOINT after the disable; nil: absent
	}{
		{"merge", nil, "https://orig.example"},
		{"replace", []string{"--replace"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := testutil.HermeticHome(t)
			testutil.SeedDefaults(t, h, "claude")
			defaultSettings := testutil.DefaultDir(t, h.Root, "claude") + "/settings.json"
			testutil.WriteFile(t, defaultSettings, `{"env":{"OTEL_TRACES_EXPORTER":"console","OTEL_EXPORTER_OTLP_ENDPOINT":"https://orig.example"}}`)
			paths, err := config.ResolvePaths()
			if err != nil {
				t.Fatal(err)
			}
			settings := filepath.Join(paths.ProfileConfigDir("claude", "work"), "settings.json")
			envOf := func() map[string]any {
				t.Helper()
				data, err := os.ReadFile(settings)
				if err != nil {
					t.Fatal(err)
				}
				var doc struct {
					Env map[string]any `json:"env"`
				}
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Fatalf("%v\n%s", err, data)
				}
				return doc.Env
			}

			mustCLI(t, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content")
			mustCLI(t, "sync")
			mustCLI(t, "features", "claude/work", "--enable", "telemetry", "--traces", "on", "--endpoint", "https://managed.example")
			mustCLI(t, "sync")
			if env := envOf(); env["OTEL_TRACES_EXPORTER"] != "otlp" || env["OTEL_EXPORTER_OTLP_ENDPOINT"] != "https://managed.example" {
				t.Fatalf("telemetry not placed: %v", env)
			}

			// The default setup now exports nothing.
			testutil.WriteFile(t, defaultSettings, `{"env":{"OTEL_TRACES_EXPORTER":"none"}}`)
			mustCLI(t, append([]string{"settings", "pull", "claude/work", "--yes"}, tc.args...)...)
			if env := envOf(); env["OTEL_TRACES_EXPORTER"] != "otlp" || env["OTEL_EXPORTER_OTLP_ENDPOINT"] != "https://managed.example" {
				t.Fatalf("the active feature's entries are not placed again after the pull: %v", env)
			}

			mustCLI(t, "features", "claude/work", "--disable", "telemetry")
			mustCLI(t, "sync")
			env := envOf()
			if env["OTEL_TRACES_EXPORTER"] != "none" {
				t.Errorf("disable restored OTEL_TRACES_EXPORTER = %v, want the pulled none", env["OTEL_TRACES_EXPORTER"])
			}
			if got := env["OTEL_EXPORTER_OTLP_ENDPOINT"]; got != tc.endpoint {
				t.Errorf("disable left OTEL_EXPORTER_OTLP_ENDPOINT = %v, want %v", got, tc.endpoint)
			}
		})
	}
}

// pullFixture sets up claude/work at share level content with telemetry enabled
// and placed, then changes the default settings so a pull has a step. It returns
// the paths of the profile's settings.json and managed-launch record.
func pullFixture(t *testing.T, h testutil.Home) (settings, record string) {
	t.Helper()
	testutil.SeedDefaults(t, h, "claude")
	defaultSettings := testutil.DefaultDir(t, h.Root, "claude") + "/settings.json"
	testutil.WriteFile(t, defaultSettings, `{"env":{"OTEL_TRACES_EXPORTER":"console"}}`)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	mustCLI(t, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content")
	mustCLI(t, "sync")
	mustCLI(t, "features", "claude/work", "--enable", "telemetry", "--traces", "on", "--endpoint", "https://managed.example")
	mustCLI(t, "sync")
	testutil.WriteFile(t, defaultSettings, `{"env":{"OTEL_TRACES_EXPORTER":"none","PULLED":"yes"}}`)
	return filepath.Join(paths.ProfileConfigDir("claude", "work"), "settings.json"), paths.ManagedLaunchPath("claude", "work")
}

// readOrEmpty returns a file's content, or "" when it does not exist.
func readOrEmpty(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// FR-018 fix: a failing env hook stops settings pull before the pull, so the
// profile's settings and launch record stay as they were.
func TestSettingsPullFailingEnvHookChangesNothing(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "claude.yaml"),
		"name: claude\nexec_hook:\n  operations: [env]\n")
	installCLIHook(t, "claude", "#!/bin/sh\nexit 0\n")
	settings, record := pullFixture(t, h)
	before, recBefore := readOrEmpty(t, settings), readOrEmpty(t, record)

	installCLIHook(t, "claude", "#!/bin/sh\nexit 3\n")
	out, err := runCLI(t, "settings", "pull", "claude/work", "--yes")
	if err == nil {
		t.Fatalf("settings pull should fail when the env hook fails:\n%s", out)
	}
	if !strings.Contains(err.Error(), `exec hook "claude" env`) || !strings.Contains(err.Error(), "nothing changed") {
		t.Errorf("error should name the hook and say nothing changed: %v", err)
	}
	if strings.Contains(out, "updated the settings") {
		t.Errorf("a failed pull reported an update:\n%s", out)
	}
	if got := readOrEmpty(t, settings); got != before {
		t.Errorf("settings.json changed:\nbefore %s\nafter  %s", before, got)
	}
	if got := readOrEmpty(t, record); got != recBefore {
		t.Errorf("the launch record changed:\nbefore %s\nafter  %s", recBefore, got)
	}
}

// When the launch record cannot be loaded, EditApply fails before the pull runs:
// the command says nothing changed and never claims the settings were pulled, in
// text or in --json.
func TestSettingsPullUnreadableRecordSaysNothingChanged(t *testing.T) {
	for name, args := range map[string][]string{"text": nil, "json": {"--json"}} {
		t.Run(name, func(t *testing.T) {
			h := testutil.HermeticHome(t)
			settings, record := pullFixture(t, h)
			testutil.WriteFile(t, record, "{not json")
			before := readOrEmpty(t, settings)

			out, err := runCLI(t, append([]string{"settings", "pull", "claude/work", "--yes"}, args...)...)
			if err == nil {
				t.Fatalf("settings pull should fail on an unreadable launch record:\n%s", out)
			}
			if !strings.Contains(err.Error(), "nothing changed") || strings.Contains(err.Error(), "were pulled") {
				t.Errorf("error should say nothing changed, not that the settings were pulled: %v", err)
			}
			if strings.Contains(out, "updated the settings") || strings.Contains(out, `"dry_run": false`) {
				t.Errorf("a pull that never ran reported an update:\n%s", out)
			}
			if got := readOrEmpty(t, settings); got != before || strings.Contains(got, "PULLED") {
				t.Errorf("settings.json changed:\nbefore %s\nafter  %s", before, got)
			}
		})
	}
}

// A pull that fails before writing anything (its backup cannot be made) does
// not place pending launch settings either: the failed command changes nothing.
func TestSettingsPullBackupFailurePlacesNothing(t *testing.T) {
	h := testutil.HermeticHome(t)
	settings, record := pullFixture(t, h)
	// A pending change: the next placement would rewrite the endpoint.
	mustCLI(t, "features", "claude/work", "--endpoint", "https://pending.example")
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	// The backup directory cannot be created below a regular file.
	testutil.WriteFile(t, filepath.Join(paths.BackupsDir, "claude", "work"), "not a directory")
	before, recBefore := readOrEmpty(t, settings), readOrEmpty(t, record)

	out, err := runCLI(t, "settings", "pull", "claude/work", "--yes")
	if err == nil || !strings.Contains(err.Error(), "back up") {
		t.Fatalf("settings pull should fail on the backup: %v\n%s", err, out)
	}
	if strings.Contains(out, "launch settings:") || strings.Contains(out, "updated the settings") {
		t.Errorf("a failed pull reported changes:\n%s", out)
	}
	if got := readOrEmpty(t, settings); got != before {
		t.Errorf("settings.json changed (pending launch settings placed by a failed pull):\nbefore %s\nafter  %s", before, got)
	}
	if got := readOrEmpty(t, record); got != recBefore {
		t.Errorf("the launch record changed:\nbefore %s\nafter  %s", recBefore, got)
	}
}

// R3-2: settings pull --replace swaps a settings directory in and then fails to
// remove the old copy (a read-only directory inside it). The directory was
// replaced, so the pull still places the launch entries the swapped-in copy
// dropped, makes the value it pulled at a feature's location what disabling the
// feature restores (spec 006 SC-002), and reports the error.
func TestSettingsPullReplacedDirCleanupFailureStillPlaces(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	h := testutil.HermeticHome(t)
	t.Cleanup(func() {
		_ = filepath.WalkDir(h.Root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				_ = os.Chmod(path, 0o755)
			}
			return nil
		})
	})
	// A harness whose settings directory holds its folder_launch file.
	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "tx.yaml"),
		"name: tx\nbinary: tx\nwrapper_prefix: tx\nconfig_env:\n  TX_DIR: \".\"\ndefault_config_location: \"~/.tx\"\nmodel_var: TX_MODEL\n"+
			"classification:\n  - { entry: cfg/, layer: settings }\n  - { entry: cfg/launch.json, layer: settings }\n"+
			"folder_launch:\n  env: cfg/launch.json#env\n"+
			"features:\n  automode-log:\n    place:\n      - { file: cfg/launch.json, location: env.AUTOMODE_DECISION_LOG, value: \"1\" }\n")
	defaultLaunch := filepath.Join(h.Root, ".tx", "cfg", "launch.json")
	testutil.WriteFile(t, defaultLaunch, `{"env":{"AUTOMODE_DECISION_LOG":"0"}}`)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	mustCLI(t, "add", "tx/work", "--share", "content", "--model", "m1")
	// The profile's copy of the settings directory, as a first sync makes it.
	cfg := filepath.Join(paths.ProfileConfigDir("tx", "work"), "cfg")
	launchFile := filepath.Join(cfg, "launch.json")
	testutil.WriteFile(t, launchFile, `{"env":{"AUTOMODE_DECISION_LOG":"0"}}`)
	mustCLI(t, "sync")
	mustCLI(t, "features", "tx/work", "--enable", "automode-log")
	mustCLI(t, "sync")
	envOf := func() map[string]any {
		t.Helper()
		var doc struct {
			Env map[string]any `json:"env"`
		}
		data := readOrEmpty(t, launchFile)
		if err := json.Unmarshal([]byte(data), &doc); err != nil {
			t.Fatalf("%v\n%s", err, data)
		}
		return doc.Env
	}
	if env := envOf(); env["TX_MODEL"] != "m1" || env["AUTOMODE_DECISION_LOG"] != "1" {
		t.Fatalf("the launch entries are not placed: %v", env)
	}

	// The old copy holds a read-only directory, so it cannot be removed once the
	// new copy is in place.
	locked := filepath.Join(cfg, "locked")
	testutil.WriteFile(t, filepath.Join(locked, "f"), "x")
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, defaultLaunch, `{"env":{"AUTOMODE_DECISION_LOG":"2"}}`)
	out, err := runCLI(t, "settings", "pull", "tx/work", "--replace", "--yes")
	if err == nil || !strings.Contains(err.Error(), "could not be removed") {
		t.Fatalf("settings pull should report the old copy it could not remove: %v\n%s", err, out)
	}
	if _, serr := os.Stat(locked); !os.IsNotExist(serr) {
		t.Fatalf("the directory was not replaced: %v", serr)
	}
	if env := envOf(); env["TX_MODEL"] != "m1" || env["AUTOMODE_DECISION_LOG"] != "1" {
		t.Errorf("the launch entries the swapped-in copy dropped are not placed again: %v", env)
	}

	mustCLI(t, "features", "tx/work", "--disable", "automode-log")
	mustCLI(t, "sync")
	if env := envOf(); env["AUTOMODE_DECISION_LOG"] != "2" {
		t.Errorf("disable restored AUTOMODE_DECISION_LOG = %v, want the pulled 2", env["AUTOMODE_DECISION_LOG"])
	}
}

// Spec 010 DD 10: the launch record or the settings file changed between planning
// and the lock (another aprofile command, or the harness): the pull stops and writes
// nothing.
func TestSettingsPullStopsWhenChangedMeanwhile(t *testing.T) {
	for name, change := range map[string]func(settings, record string){
		"record": func(_, record string) {
			testutil.WriteFile(t, record, `{"format_version":1,"entries":[{"file":"settings.json","location":"env.ANTHROPIC_MODEL"}]}`)
		},
		"file": func(settings, _ string) { testutil.WriteFile(t, settings, `{"written":"by the harness"}`) },
	} {
		t.Run(name, func(t *testing.T) {
			h := testutil.HermeticHome(t)
			settings, record := pullFixture(t, h)
			beforePull = func() { change(settings, record) }
			t.Cleanup(func() { beforePull = nil })
			out, err := runCLI(t, "settings", "pull", "claude/work", "--yes")
			if err == nil || !strings.Contains(err.Error(), "changed while") || !strings.Contains(err.Error(), "nothing changed") {
				t.Fatalf("got %v\n%s", err, out)
			}
			got, rec := readOrEmpty(t, settings), readOrEmpty(t, record)
			change(settings, record)
			if readOrEmpty(t, settings) != got || readOrEmpty(t, record) != rec || strings.Contains(got, "PULLED") {
				t.Errorf("the pull wrote:\n%s\n%s", got, rec)
			}
			if _, err := os.Stat(filepath.Join(h.DataHome, "aprofile", "backups")); !os.IsNotExist(err) {
				t.Errorf("a pull that stops makes no backup: %v", err)
			}
		})
	}
}

// FR-012 for a settings directory: a JSON file in it that differs only by placed
// entries is no difference, so a second --replace has nothing to do.
func TestSettingsPullDirectoryIgnoresPlacedEntries(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "tx.yaml"),
		"name: tx\nbinary: tx\nwrapper_prefix: tx\nconfig_env:\n  TX_DIR: \".\"\ndefault_config_location: \"~/.tx\"\nmodel_var: TX_MODEL\n"+
			"classification:\n  - { entry: cfg/, layer: settings }\n  - { entry: cfg/launch.json, layer: settings }\nfolder_launch:\n  env: cfg/launch.json#env\n")
	defaults := filepath.Join(h.Root, ".tx", "cfg")
	testutil.WriteFile(t, filepath.Join(defaults, "launch.json"), `{"a":1}`)
	testutil.WriteFile(t, filepath.Join(defaults, "other.txt"), "x")
	mustCLI(t, "add", "tx/work", "--share", "content", "--model", "m1")
	mustCLI(t, "sync")
	if out := mustCLI(t, "settings", "pull", "tx/work", "--replace", "--yes"); !strings.Contains(out, "nothing to change") {
		t.Errorf("only placed entries differ:\n%s", out)
	}
	testutil.WriteFile(t, filepath.Join(defaults, "other.txt"), "y")
	if out := mustCLI(t, "settings", "pull", "tx/work", "--replace", "--yes"); !strings.Contains(out, "changed: (whole entry)") {
		t.Errorf("a real difference is listed:\n%s", out)
	}
	if out := mustCLI(t, "settings", "pull", "tx/work", "--replace", "--yes"); !strings.Contains(out, "nothing to change") {
		t.Errorf("a second pull has nothing to do:\n%s", out)
	}
}

// The prompt can stay open for long: a profile that was edited, or a settings
// directory that changed meanwhile, stops the pull like a changed file does.
func TestSettingsPullStopsWhenProfileOrDirectoryChanged(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "tx.yaml"),
		"name: tx\nbinary: tx\nwrapper_prefix: tx\nconfig_env:\n  TX_DIR: \".\"\ndefault_config_location: \"~/.tx\"\n"+
			"classification:\n  - { entry: rules/, layer: settings }\n")
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	theirs := filepath.Join(h.Root, ".tx", "rules", "a")
	mine := filepath.Join(paths.ProfileConfigDir("tx", "work"), "rules")
	testutil.WriteFile(t, theirs, "old")
	mustCLI(t, "add", "tx/work", "--share", "content")
	mustCLI(t, "sync")
	testutil.WriteFile(t, theirs, "new")
	for name, change := range map[string]func(){
		"directory": func() { testutil.WriteFile(t, filepath.Join(mine, "approved"), "by the user") },
		"profile":   func() { mustCLI(t, "edit", "tx/work", "--share", "none", "--yes") },
	} {
		beforePull = func() { beforePull = nil; change() }
		t.Cleanup(func() { beforePull = nil })
		out, err := runCLI(t, "settings", "pull", "tx/work", "--replace", "--yes")
		if err == nil || !strings.Contains(err.Error(), "changed while") || !strings.Contains(err.Error(), "nothing changed") {
			t.Fatalf("%s: got %v\n%s", name, err, out)
		}
		if got := readOrEmpty(t, filepath.Join(mine, "a")); got == "new" {
			t.Errorf("%s: the pull wrote", name)
		}
		mustCLI(t, "edit", "tx/work", "--share", "content", "--yes")
	}
	if got := readOrEmpty(t, filepath.Join(mine, "approved")); got != "by the user" {
		t.Errorf("the added rule is lost: %q", got)
	}
}

// hook-sets reapply writes the whole settings file: a permission the harness saved
// while the prompt was open is not reverted.
func TestHookSetsReapplyStopsWhenFileChanged(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Join(paths.HooksDir(), "base.yaml"),
		"name: base\nbodies:\n  claude:\n    Stop: [{ matcher: m, hooks: [{ type: command, command: base-hook }] }]\n")
	mustCLI(t, "add", "claude/work", "--auth-kind", "oauth-login", "--share", "content", "--hook-sets", "base")
	mustCLI(t, "sync")
	settings := filepath.Join(paths.ProfileConfigDir("claude", "work"), "settings.json")
	testutil.WriteFile(t, settings, `{"hooks":{}}`) // the hook was removed by hand
	t.Cleanup(func() { beforeReapply = nil })
	for _, stage := range []string{"confirmed", "backed up"} {
		saved := `{"hooks":{},"permissions":{"allow":["granted","` + stage + `"]}}`
		beforeReapply = func(at string) {
			if at == stage {
				testutil.WriteFile(t, settings, saved)
			}
		}
		if out, err := runCLI(t, "hook-sets", "reapply", "claude/work", "--yes"); err == nil || !strings.Contains(err.Error(), "changed while the command waited") {
			t.Errorf("%s: got %v\n%s", stage, err, out)
		}
		if got := readOrEmpty(t, settings); got != saved {
			t.Errorf("%s: the file changed: %s", stage, got)
		}
	}
	beforeReapply = nil
	mustCLI(t, "hook-sets", "reapply", "claude/work", "--yes")
	if got := readOrEmpty(t, settings); !strings.Contains(got, "granted") || !strings.Contains(got, "base-hook") {
		t.Errorf("after a second run: %s", got)
	}
}

// The files form replaces a diverged file by its link: the plan does not show the
// file's content, so an edit after the backup must stop the command as well.
func TestHookSetsReapplyKeepsFileEditedAfterBackup(t *testing.T) {
	h := testutil.HermeticHome(t)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Join(paths.HooksDir(), "ext.yaml"), "name: ext\nbodies:\n  pi:\n    files: [mine.ts]\n")
	testutil.WriteFile(t, filepath.Join(paths.HooksDir(), "files", "ext", "mine.ts"), "library")
	testutil.SeedDefaults(t, h, "pi")
	mustCLI(t, "add", "pi/work", "--share", "content", "--hook-sets", "ext")
	mustCLI(t, "sync")
	hook := filepath.Join(paths.ProfileConfigDir("pi", "work"), "agent", "extensions", "mine.ts")
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, hook, "edited by hand")
	beforeReapply = func(at string) {
		if at == "backed up" {
			testutil.WriteFile(t, hook, "edited after the backup")
		}
	}
	t.Cleanup(func() { beforeReapply = nil })
	if out, err := runCLI(t, "hook-sets", "reapply", "pi/work", "--yes"); err == nil || !strings.Contains(err.Error(), "changed while the command waited") {
		t.Errorf("got %v\n%s", err, out)
	}
	if got := readOrEmpty(t, hook); got != "edited after the backup" {
		t.Errorf("the edit is lost: %q", got)
	}
}

// A nested settings entry listed before its directory: the pull's own write to it is
// no foreign change of the directory.
func TestSettingsPullNestedEntryBeforeDirectory(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "tx.yaml"),
		"name: tx\nbinary: tx\nwrapper_prefix: tx\nconfig_env:\n  TX_DIR: \".\"\ndefault_config_location: \"~/.tx\"\n"+
			"classification:\n  - { entry: cfg/launch.json, layer: settings }\n  - { entry: cfg/, layer: settings }\n")
	theirs := filepath.Join(h.Root, ".tx", "cfg", "launch.json")
	testutil.WriteFile(t, theirs, `{"a":1}`)
	mustCLI(t, "add", "tx/work", "--share", "content")
	mustCLI(t, "sync")
	testutil.WriteFile(t, theirs, `{"a":2}`)
	mustCLI(t, "settings", "pull", "tx/work", "--replace", "--yes")
	if out := mustCLI(t, "settings", "pull", "tx/work", "--replace", "--yes"); !strings.Contains(out, "nothing to change") {
		t.Errorf("a second pull has nothing to do:\n%s", out)
	}
}

// A level change whose old copy cannot be removed is complete: the profile is saved
// at the new level, so the next sync does not undo it.
func TestShareChangeWithLeftoverIsSaved(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	h := testutil.HermeticHome(t)
	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "tx.yaml"),
		"name: tx\nbinary: tx\nwrapper_prefix: tx\nconfig_env:\n  TX_DIR: \".\"\ndefault_config_location: \"~/.tx\"\n"+
			"classification:\n  - { entry: rules/, layer: settings }\n")
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Join(h.Root, ".tx", "rules", "a"), "x")
	mustCLI(t, "add", "tx/work", "--share", "content")
	mustCLI(t, "sync")
	dir := paths.ProfileConfigDir("tx", "work")
	locked := filepath.Join(dir, "rules", "ro")
	testutil.WriteFile(t, filepath.Join(locked, "f"), "mine")
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		olds, _ := filepath.Glob(filepath.Join(dir, ".rules.*", "ro"))
		for _, o := range olds {
			_ = os.Chmod(o, 0o755)
		}
	})
	out := mustCLI(t, "edit", "tx/work", "--share", "all", "--yes")
	if got := mustCLI(t, "show", "tx/work", "--json"); !strings.Contains(got, `"share": "all"`) {
		t.Errorf("the new level was not saved:\n%s\n%s", out, got)
	}
	if fi, err := os.Lstat(filepath.Join(dir, "rules")); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("rules is not the link: %v %v", fi, err)
	}
}
