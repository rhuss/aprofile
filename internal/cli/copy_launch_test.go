package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"
	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Copying settings must carry the user's pre-feature values, rather than turn
// the source's managed values into originals in the target's recovery record.
func TestCopySyncedFeaturesRestoreUserSettings(t *testing.T) {
	for _, tc := range []struct{ name, harness, feature, file, original string }{
		{"claude automode absent", "claude", "automode-log", "settings.json", `{"env":{"KEEP":"user"}}`},
		{"claude automode original", "claude", "automode-log", "settings.json", `{"env":{"KEEP":"user","AUTOMODE_DECISION_LOG":"original"}}`},
		{"claude telemetry absent", "claude", "telemetry", "settings.json", `{"env":{"KEEP":"user"}}`},
		{"claude telemetry original", "claude", "telemetry", "settings.json", `{"env":{"KEEP":"user","CLAUDE_CODE_ENABLE_TELEMETRY":"original","OTEL_EXPORTER_OTLP_ENDPOINT":"https://original.example"}}`},
		{"codex telemetry absent", "codex", "telemetry", "config.toml", "model = \"user\"\n"},
		{"codex telemetry original", "codex", "telemetry", "config.toml", "model = \"user\"\n[otel]\nexporter = { otlp-http = { endpoint = \"https://original.example\", headers = { Authorization = \"fixture-original\" } } }\n"},
	} {
		for _, overwrite := range []bool{false, true} {
			name := tc.name
			if overwrite {
				name += " overwrite"
			}
			t.Run(name, func(t *testing.T) {
				testutil.HermeticHome(t)
				paths, err := config.ResolvePaths()
				if err != nil {
					t.Fatal(err)
				}
				add := func(name string) {
					args := []string{"add", tc.harness + "/" + name, "--share", "content"}
					if tc.harness == "claude" {
						args = append(args, "--auth-kind", "oauth-login")
					}
					mustCLI(t, args...)
				}
				enable := func(name string) {
					args := []string{"features", tc.harness + "/" + name, "--enable", tc.feature}
					if tc.feature == "telemetry" {
						args = append(args, "--traces", "on", "--logs", "on", "--endpoint", "https://managed.example")
					}
					mustCLI(t, args...)
				}
				add("src")
				srcFile := filepath.Join(paths.ProfileConfigDir(tc.harness, "src"), tc.file)
				putFile(t, srcFile, tc.original)
				enable("src")
				mustCLI(t, "sync")
				sourceBefore, err := os.ReadFile(srcFile)
				if err != nil {
					t.Fatal(err)
				}
				dstFile := filepath.Join(paths.ProfileConfigDir(tc.harness, "dst"), tc.file)
				args := []string{"copy", tc.harness + "/src", tc.harness + "/dst"}
				if overwrite {
					add("dst")
					if tc.harness == "claude" {
						putFile(t, dstFile, `{"env":{"AUTOMODE_DECISION_LOG":"unrelated-target","CLAUDE_CODE_ENABLE_TELEMETRY":"unrelated-target"}}`)
					} else {
						putFile(t, dstFile, "[otel]\nexporter = \"unrelated-target\"\n")
					}
					enable("dst")
					mustCLI(t, "sync")
					// An absent target settings file is copied too; its old recovery record
					// must not restore unrelated target values over the source's originals.
					if tc.harness == "claude" {
						if err := os.Remove(dstFile); err != nil {
							t.Fatal(err)
						}
					}
					args = append(args, "--overwrite", "--yes")
				}
				mustCLI(t, args...)
				mustCLI(t, "sync")
				mustCLI(t, "features", tc.harness+"/dst", "--disable", tc.feature)
				mustCLI(t, "sync")
				got, err := os.ReadFile(dstFile)
				if err != nil {
					t.Fatal(err)
				}
				decode := func(data []byte) map[string]any {
					var doc map[string]any
					var err error
					if tc.harness == "codex" {
						err = toml.Unmarshal(data, &doc)
					} else {
						err = json.Unmarshal(data, &doc)
					}
					if err != nil {
						t.Fatal(err)
					}
					return doc
				}
				actual, want := decode(got), decode([]byte(tc.original))
				if tc.harness == "claude" {
					// Normal sync also places auth neutralization entries independently of
					// these features; only compare the feature variables and user sentinel.
					a := actual["env"].(map[string]any)
					w := want["env"].(map[string]any)
					for _, key := range []string{"KEEP", "AUTOMODE_DECISION_LOG", "CLAUDE_CODE_ENABLE_TELEMETRY", "OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_TRACES_EXPORTER", "OTEL_LOGS_EXPORTER", "OTEL_EXPORTER_OTLP_PROTOCOL"} {
						if !reflect.DeepEqual(a[key], w[key]) {
							t.Errorf("%s = %#v, want %#v; settings: %s", key, a[key], w[key], got)
						}
					}
				} else {
					if !reflect.DeepEqual(actual["otel"], want["otel"]) {
						t.Errorf("otel = %#v, want %#v; settings: %s", actual["otel"], want["otel"], got)
					}
					if actual["model"] != "user" {
						t.Errorf("user model lost: %s", got)
					}
				}
				sourceAfter, err := os.ReadFile(srcFile)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(sourceBefore, sourceAfter) {
					t.Error("copy changed source settings")
				}
			})
		}
	}
}

// Missing source files and existing target settings are not replaced by copy;
// their target recovery values must survive even when feature state is carried.
func TestCopyKeepsRecoveryForUntouchedTargetFiles(t *testing.T) {
	for _, harness := range []string{"claude", "codex"} {
		t.Run(harness, func(t *testing.T) {
			testutil.HermeticHome(t)
			paths, err := config.ResolvePaths()
			if err != nil {
				t.Fatal(err)
			}
			file := "settings.json"
			if harness == "codex" {
				file = "config.toml"
			}
			for _, name := range []string{"src", "dst"} {
				args := []string{"add", harness + "/" + name, "--share", "content"}
				if harness == "claude" {
					args = append(args, "--auth-kind", "oauth-login")
				}
				mustCLI(t, args...)
				mustCLI(t, "features", harness+"/"+name, "--enable", "telemetry", "--traces", "on", "--endpoint", "https://managed.example")
			}
			dstFile := filepath.Join(paths.ProfileConfigDir(harness, "dst"), file)
			if harness == "claude" {
				putFile(t, dstFile, `{"env":{"CLAUDE_CODE_ENABLE_TELEMETRY":"target-original"}}`)
			} else {
				putFile(t, dstFile, "[otel]\ntrace_exporter = 'target-original'\n")
			}
			mustCLI(t, "sync")
			if harness == "codex" {
				if err := os.Remove(filepath.Join(paths.ProfileConfigDir(harness, "src"), file)); err != nil {
					t.Fatal(err)
				}
			}
			mustCLI(t, "copy", harness+"/src", harness+"/dst", "--overwrite", "--yes")
			mustCLI(t, "sync")
			mustCLI(t, "features", harness+"/dst", "--disable", "telemetry")
			mustCLI(t, "sync")
			data, err := os.ReadFile(dstFile)
			if err != nil {
				t.Fatal(err)
			}
			if harness == "claude" {
				var doc struct{ Env map[string]string }
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Fatal(err)
				}
				if doc.Env["CLAUDE_CODE_ENABLE_TELEMETRY"] != "target-original" {
					t.Errorf("untouched target original lost: %s", data)
				}
			} else {
				var doc struct {
					Otel struct {
						TraceExporter string `toml:"trace_exporter"`
					}
				}
				if err := toml.Unmarshal(data, &doc); err != nil {
					t.Fatal(err)
				}
				if doc.Otel.TraceExporter != "target-original" {
					t.Errorf("untouched target original lost: %s", data)
				}
			}
		})
	}
}

// Spec 006 FR-015 on copy: a cross-harness overwrite keeps the target's own extra
// env, so a carried feature placing the same variable would make the next sync
// fail. The copy leaves that feature out and names it and the variable, and the
// saved target syncs.
func TestCopyLeavesOutFeatureCollidingWithTargetEnv(t *testing.T) {
	testutil.HermeticHome(t)
	mustCLI(t, "add", "codex/src", "--auth-kind", "chatgpt-login", "--share", "content")
	mustCLI(t, "features", "codex/src", "--enable", "telemetry", "--traces", "on", "--endpoint", "https://otlp.example.com")
	mustCLI(t, "add", "claude/dst", "--auth-kind", "oauth-login", "--share", "content")
	mustCLI(t, "edit", "claude/dst", "--env-literal", "OTEL_TRACES_EXPORTER=console")

	out := mustCLI(t, "copy", "codex/src", "claude/dst", "--overwrite", "--yes")
	if !strings.Contains(out, "telemetry (the target sets env OTEL_TRACES_EXPORTER itself") {
		t.Errorf("copy should name the left-out feature and the variable:\n%s", out)
	}
	if strings.Contains(out, "features carried: telemetry") {
		t.Errorf("copy carried a feature the target cannot sync:\n%s", out)
	}
	if featureEnabled(t, "claude/dst", "telemetry") {
		t.Error("the colliding feature was stored on the target")
	}
	if out, err := runCLI(t, "sync"); err != nil || strings.Contains(out, "collid") || strings.Contains(out, "also set as the profile's own env") {
		t.Errorf("the copied target should sync without a collision: %v\n%s", err, out)
	}
}

// Spec 006 FR-010: copy writes the target's files, updates its launch record and
// saves the profile under the target's launch lock, the one sync's placement
// holds, so a sync never plans between the copied files and the record update.
func TestCopyWritesTargetUnderItsLaunchLock(t *testing.T) {
	testutil.HermeticHome(t)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"src", "dst"} {
		mustCLI(t, "add", "claude/"+n, "--auth-kind", "oauth-login", "--share", "content")
	}
	mustCLI(t, "sync")
	srcFile := filepath.Join(paths.ProfileConfigDir("claude", "src"), "settings.json")
	dstFile := filepath.Join(paths.ProfileConfigDir("claude", "dst"), "settings.json")
	putFile(t, srcFile, `{"theme":"copied-from-src"}`)
	// An absent target settings file is one copy carries from the source.
	if err := os.Remove(dstFile); err != nil {
		t.Fatal(err)
	}

	locked, release, held := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		held <- launch.UpdateRecord(paths.ManagedLaunchPath("claude", "dst"), func(*launch.Record) error {
			close(locked)
			<-release
			return nil
		})
	}()
	// UpdateRecord sends on held without running the callback only when it
	// fails before taking the lock: fail now instead of waiting for the timeout.
	select {
	case <-locked:
	case err := <-held:
		t.Fatalf("UpdateRecord returned before taking the target's launch lock: %v", err)
	}
	copied := make(chan error, 1)
	go func() {
		out, err := runCLI(t, "copy", "claude/src", "claude/dst", "--overwrite", "--yes")
		if err != nil {
			err = fmt.Errorf("%w\n%s", err, out)
		}
		copied <- err
	}()
	// While another process holds the target's launch lock, copy writes nothing.
	time.Sleep(300 * time.Millisecond)
	if now, err := os.ReadFile(dstFile); !os.IsNotExist(err) {
		t.Errorf("copy wrote the target's settings while its launch lock was held (err %v):\n%s", err, now)
	}
	close(release)
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	if err := <-copied; err != nil {
		t.Fatalf("copy: %v", err)
	}
	if now, _ := os.ReadFile(dstFile); !strings.Contains(string(now), "copied-from-src") {
		t.Errorf("copy did not write the target's settings after the lock was released:\n%s", now)
	}
}

// Spec 006 FR-010: copy saves the target's trimmed launch record before the
// target profile, so a record write that fails leaves the profile as it was.
func TestCopyRecordSaveFailureLeavesTargetProfileUnsaved(t *testing.T) {
	testutil.HermeticHome(t)
	mustCLI(t, "add", "claude/src", "--auth-kind", "oauth-login", "--share", "content", "--model", "opus")
	mustCLI(t, "add", "claude/dst", "--auth-kind", "oauth-login", "--share", "content", "--model", "sonnet")
	mustCLI(t, "sync")
	before, err := os.ReadFile(mustProfilePath(t, "claude", "dst"))
	if err != nil {
		t.Fatal(err)
	}
	called := false
	orig := saveCopyRecord
	saveCopyRecord = func(launch.Record, string) error {
		called = true
		return errors.New("no space left on device")
	}
	t.Cleanup(func() { saveCopyRecord = orig })

	out, err := runCLI(t, "copy", "claude/src", "claude/dst", "--overwrite", "--yes")
	if err == nil || !strings.Contains(err.Error(), "save launch record") {
		t.Fatalf("copy should fail on the record write: %v\n%s", err, out)
	}
	if !called {
		t.Fatal("copy never saved the target's launch record")
	}
	if now, err := os.ReadFile(mustProfilePath(t, "claude", "dst")); err != nil || !bytes.Equal(now, before) {
		t.Errorf("the target profile was saved although its launch record was not (err %v):\nbefore %s\nafter  %s", err, before, now)
	}
}
