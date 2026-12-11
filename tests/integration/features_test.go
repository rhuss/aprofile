package integration

// Spec 006: the features command and its placement, end to end against the
// built binary (quickstart scenarios 1-6, T009/T015/T018/T021/T026/T030).

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/testutil"
)

// featureSettingsPath returns the profile's settings.json path.
func (e *env) featureSettingsPath(harness, name string) string {
	e.t.Helper()
	return filepath.Join(e.configDir(harness, name), "settings.json")
}

// featureRecordPath returns the profile's managed-launch record path.
func (e *env) featureRecordPath(harness, name string) string {
	e.t.Helper()
	return filepath.Join(e.root, ".local", "share", "aprofile", "managed-launch", harness, name+".json")
}

// featureRecordEntries reads the managed-launch record's entries.
func featureRecordEntries(t *testing.T, path string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read managed-launch record %s: %v", path, err)
	}
	var rec struct {
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatalf("parse record %s: %v", path, err)
	}
	return rec.Entries
}

// Quickstart Scenario 1 (User Story 1): telemetry on Claude Code.
func TestFeaturesTelemetryClaudeEndToEnd(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude", "work", "--auth-kind", "oauth-login", "--share", "content")
	// A first sync before any feature is enabled: aprofile writes the profile's
	// settings.json (its neutralizing entries), and the bytes of that file are the
	// state a later disable must return to (SC-002).
	e.run(nil, "sync")
	pristine := readFileBytes(t, e.featureSettingsPath("claude", "work"))

	out := e.run(nil, "features", "claude/work", "--enable", "telemetry",
		"--traces", "on", "--logs", "on", "--endpoint", "https://otlp.example.com")
	if !strings.Contains(out, "sync") {
		t.Errorf("mutation output should remind to run sync:\n%s", out)
	}
	e.run(nil, "sync")

	m := readSettings(t, e.featureSettingsPath("claude", "work"))
	env := envBlock(t, m)
	want := map[string]any{
		"CLAUDE_CODE_ENABLE_TELEMETRY":        "1",
		"OTEL_TRACES_EXPORTER":                "otlp",
		"OTEL_LOGS_EXPORTER":                  "otlp",
		"OTEL_EXPORTER_OTLP_ENDPOINT":         "https://otlp.example.com",
		"OTEL_EXPORTER_OTLP_PROTOCOL":         "http/protobuf",
		"CLAUDE_CODE_ENHANCED_TELEMETRY_BETA": "1",
	}
	for k, v := range want {
		if got, ok := env[k]; !ok || got != v {
			t.Errorf("env.%s = %v (present %v), want %v", k, got, ok, v)
		}
	}
	// Each entry is recorded as a placed entry.
	entries := featureRecordEntries(t, e.featureRecordPath("claude", "work"))
	recorded := map[string]bool{}
	for _, en := range entries {
		recorded[en["location"].(string)] = true
	}
	for k := range want {
		if !recorded["env."+k] {
			t.Errorf("env.%s not recorded as a placed entry: %v", k, entries)
		}
	}

	// Bare status shows telemetry on with every parameter value (FR-001), each on
	// its own line, so another feature's state or a value cannot satisfy it.
	out = e.run(nil, "features", "claude/work")
	for _, re := range []*regexp.Regexp{
		statusLine("telemetry", "on"), statusLine("automode-log", "off"),
		paramLine("traces", "on"), paramLine("logs", "on"),
		paramLine("endpoint", "https://otlp.example.com"), paramLine("protocol", "http/protobuf"),
	} {
		if !re.MatchString(out) {
			t.Errorf("status output lacks a line matching %s:\n%s", re, out)
		}
	}
	// show lists the feature among the launch settings (FR-016).
	out = e.run(nil, "show", "claude/work")
	if !strings.Contains(out, "telemetry") {
		t.Errorf("show lacks the features section:\n%s", out)
	}

	// A second sync is a no-op (idempotent placement).
	out = e.run(nil, "sync")
	if strings.Contains(out, "set env") || strings.Contains(out, "removed env") {
		t.Errorf("second sync changed the placed entries:\n%s", out)
	}

	// Disabling and re-syncing removes exactly those entries: the file is byte for
	// byte what it was before the feature was enabled (SC-002).
	e.run(nil, "features", "claude/work", "--disable", "telemetry")
	e.run(nil, "sync")
	afterRaw := readFileBytes(t, e.featureSettingsPath("claude", "work"))
	after := readSettings(t, e.featureSettingsPath("claude", "work"))
	for k := range want {
		if _, ok := envBlock(t, after)[k]; ok {
			t.Errorf("env.%s still present after disable", k)
		}
	}
	if !bytes.Equal(pristine, afterRaw) {
		t.Errorf("settings.json after disable differs from its pre-enable state:\nbefore:\n%s\nafter:\n%s", pristine, afterRaw)
	}
}

// statusLine matches the features status line of one feature with its state
// ("    telemetry:    on"), never a group header, another feature or a value.
func statusLine(id, state string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^    ` + regexp.QuoteMeta(id+":") + ` +` + regexp.QuoteMeta(state) + `$`)
}

// paramLine matches the features status line of one parameter with its value
// ("      traces:     on").
func paramLine(name, value string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^      ` + regexp.QuoteMeta(name+":") + ` +` + regexp.QuoteMeta(value) + `$`)
}

// readFileBytes returns a file's exact content.
func readFileBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Quickstart Scenario 2 (User Story 2): the Auto-mode decision log.
func TestFeaturesAutomodeLogLifecycle(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude", "private", "--auth-kind", "oauth-login", "--share", "content")

	e.run(nil, "features", "claude/private", "--enable", "automode-log")
	e.run(nil, "sync")
	m := readSettings(t, e.featureSettingsPath("claude", "private"))
	if got, ok := envBlock(t, m)["AUTOMODE_DECISION_LOG"]; !ok || got != "1" {
		t.Fatalf("env.AUTOMODE_DECISION_LOG = %v (present %v), want 1", got, ok)
	}
	entries := featureRecordEntries(t, e.featureRecordPath("claude", "private"))
	found := false
	for _, en := range entries {
		if en["location"] == "env.AUTOMODE_DECISION_LOG" {
			found = true
		}
	}
	if !found {
		t.Errorf("automode-log entry not recorded as placed: %v", entries)
	}

	// Disabling removes it on the next sync.
	e.run(nil, "features", "claude/private", "--disable", "automode-log")
	e.run(nil, "sync")
	m = readSettings(t, e.featureSettingsPath("claude", "private"))
	if _, ok := envBlock(t, m)["AUTOMODE_DECISION_LOG"]; ok {
		t.Error("env.AUTOMODE_DECISION_LOG still present after disable")
	}
}

// Quickstart Scenario 3 (User Story 3): discovery and gating.
func TestFeaturesDiscoveryAndGating(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "codex", "work", "--auth-kind", "api-key", "--auth-key", "file:/keys/x", "--share", "content")

	out := e.run(nil, "features", "codex/work")
	if !strings.Contains(out, "telemetry") {
		t.Errorf("codex status should list telemetry:\n%s", out)
	}
	if strings.Contains(out, "automode-log") {
		t.Errorf("codex status must not list automode-log:\n%s", out)
	}
	// The per-harness default protocol shows (FR-004, AS3).
	if _, err := runFeaturesErr(e, "features", "codex/work", "--enable", "telemetry",
		"--traces", "on", "--logs", "on", "--endpoint", "https://otlp.example.com"); err != nil {
		t.Fatal(err)
	}
	out = e.run(nil, "features", "codex/work")
	if !strings.Contains(out, "otlp-http json") {
		t.Errorf("codex status should show the default protocol otlp-http json:\n%s", out)
	}
	// An unsupported flag fails naming the harness, changing nothing (FR-007).
	out, err := runFeaturesErr(e, "features", "codex/work", "--enable", "automode-log")
	if err == nil {
		t.Fatal("enabling automode-log on codex should fail")
	}
	if !strings.Contains(out, "codex") || !strings.Contains(out, "automode-log") {
		t.Errorf("error should name the harness and the flag:\n%s", out)
	}
	// Nothing changed by the failed mutation: the record still holds only the
	// telemetry feature enabled earlier in this test.
	data, _ := os.ReadFile(e.profileFile("codex", "work"))
	if strings.Contains(string(data), "automode-log") {
		t.Errorf("a failed mutation stored state:\n%s", data)
	}
}

// runFeaturesErr runs a command expecting failure and returns its output and error.
func runFeaturesErr(e *env, args ...string) (string, error) {
	e.t.Helper()
	return e.tryRun(nil, args...)
}

// Quickstart Scenario 4 (User Story 4): Codex telemetry in config.toml, with
// hand-written key preservation.
func TestFeaturesCodexTelemetryEndToEnd(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "codex", "work", "--auth-kind", "api-key", "--auth-key", "file:/keys/x", "--share", "content")

	e.run(nil, "features", "codex/work", "--enable", "telemetry",
		"--traces", "on", "--logs", "on", "--endpoint", "https://otlp.example.com")
	e.run(nil, "sync")
	cfgPath := filepath.Join(e.configDir("codex", "work"), "config.toml")
	m := readTOML(t, cfgPath)
	otel, ok := m["otel"].(map[string]any)
	if !ok {
		t.Fatalf("no [otel] section: %v", m)
	}
	exp, ok := otel["exporter"].(map[string]any)
	if !ok || exp["otlp-http"] == nil {
		t.Fatalf("exporter not in the inline-table encoding: %v", otel["exporter"])
	}
	inner := exp["otlp-http"].(map[string]any)
	if inner["endpoint"] != "https://otlp.example.com" || inner["protocol"] != "json" {
		t.Errorf("exporter fields = %v", inner)
	}
	if _, ok := otel["trace_exporter"]; !ok {
		t.Error("trace_exporter missing")
	}
	entries := featureRecordEntries(t, e.featureRecordPath("codex", "work"))
	locations := map[string]bool{}
	for _, en := range entries {
		locations[en["location"].(string)] = true
	}
	if !locations["otel.exporter"] || !locations["otel.trace_exporter"] {
		t.Errorf("nested TOML locations not recorded: %v", entries)
	}

	// Hand-write a sibling key, disable, re-sync: only aprofile's keys go.
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	// Add a hand-written key to the existing [otel] section (a second [otel]
	// header would be invalid TOML once subtables exist).
	patched := strings.Replace(string(data), "[otel]\n", "[otel]\nenvironment = \"prod\"\n", 1)
	if err := os.WriteFile(cfgPath, []byte(patched), 0o644); err != nil {
		t.Fatal(err)
	}
	e.run(nil, "features", "codex/work", "--disable", "telemetry")
	e.run(nil, "sync")
	m = readTOML(t, cfgPath)
	otel, ok = m["otel"].(map[string]any)
	if !ok || otel["environment"] != "prod" {
		t.Fatalf("hand-written [otel] key lost: %v", m["otel"])
	}
	if _, has := otel["exporter"]; has {
		t.Error("aprofile-placed exporter still present after disable")
	}
	if _, has := otel["trace_exporter"]; has {
		t.Error("aprofile-placed trace_exporter still present after disable")
	}

	// SC-002 from a file aprofile already wrote: config.toml now holds the
	// hand-written [otel] key in aprofile's encoding. Enabling, syncing, disabling
	// and syncing again must return it byte for byte.
	pristine := readFileBytes(t, cfgPath)
	e.run(nil, "features", "codex/work", "--enable", "telemetry",
		"--traces", "on", "--logs", "on", "--endpoint", "https://otlp.example.com")
	e.run(nil, "sync")
	if otel, _ := readTOML(t, cfgPath)["otel"].(map[string]any); otel["exporter"] == nil || otel["environment"] != "prod" {
		t.Fatalf("re-enabled telemetry not placed next to the hand-written key: %v", otel)
	}
	e.run(nil, "features", "codex/work", "--disable", "telemetry")
	e.run(nil, "sync")
	if after := readFileBytes(t, cfgPath); !bytes.Equal(pristine, after) {
		t.Errorf("config.toml after disable differs from its pre-enable state:\nbefore:\n%s\nafter:\n%s", pristine, after)
	}
}

// Quickstart Scenario 5 (User Story 5): features respect isolation and copy.
func TestFeaturesIsolationAndCopy(t *testing.T) {
	e := newEnv(t)
	testutil.SeedDefaultsAt(t, e.root, "claude")
	e.run(nil, "add", "claude", "work", "--auth-kind", "oauth-login", "--share", "content")
	e.run(nil, "features", "claude/work", "--enable", "telemetry",
		"--traces", "on", "--logs", "on", "--endpoint", "https://otlp.example.com")
	e.run(nil, "sync")

	// Mutation refused at share level all with the hint; bare status still works.
	e.run(nil, "add", "claude", "tmp", "--auth-kind", "oauth-login", "--share", "all")
	if out, err := e.tryRun(nil, "features", "claude/tmp", "--enable", "automode-log"); err == nil {
		t.Fatalf("mutation at all should be refused:\n%s", out)
	} else if !strings.Contains(out, "--share content") {
		t.Errorf("refusal should hint at --share content:\n%s", out)
	}
	if out, err := e.tryRun(nil, "features", "claude/tmp"); err != nil {
		t.Fatalf("bare status at all must work: %v\n%s", err, out)
	}

	// The copy carries the feature state.
	e.run(nil, "copy", "claude/work", "claude/work2")
	out := e.run(nil, "features", "claude/work2")
	if !statusLine("telemetry", "on").MatchString(out) {
		t.Errorf("copy did not carry the feature state:\n%s", out)
	}
	data, _ := os.ReadFile(e.profileFile("claude", "work2"))
	if !strings.Contains(string(data), "https://otlp.example.com") {
		t.Errorf("copy lost the endpoint param:\n%s", data)
	}
	// A sync places the copied feature into work2's own settings.json and records
	// it, so the share level change below has placed entries to orphan.
	e.run(nil, "sync")
	if got := envBlock(t, readSettings(t, e.featureSettingsPath("claude", "work2")))["OTEL_TRACES_EXPORTER"]; got != "otlp" {
		t.Fatalf("work2 feature not placed before the share level change: env.OTEL_TRACES_EXPORTER = %v", got)
	}
	placed := false
	for _, en := range featureRecordEntries(t, e.featureRecordPath("claude", "work2")) {
		if en["location"] == "env.OTEL_TRACES_EXPORTER" {
			placed = true
		}
	}
	if !placed {
		t.Fatal("work2 feature entry not recorded before the share level change")
	}

	// edit --share all warns, clears the feature state and reports it (FR-014).
	out = e.run(nil, "edit", "claude/work2", "--share", "all", "--yes")
	if !strings.Contains(out, "features disabled") || !strings.Contains(out, "telemetry") {
		t.Errorf("edit --share all should report the cleared features:\n%s", out)
	}
	data, _ = os.ReadFile(e.profileFile("claude", "work2"))
	if strings.Contains(string(data), "features:") {
		t.Errorf("feature state not cleared from the record:\n%s", data)
	}
	// The profile's own settings.json, with the placed feature entries, is backed
	// up before the link replaces it, and the backup keeps those settings.
	backup := regexp.MustCompile(`backed up settings\.json to (\S+)`).FindStringSubmatch(out)
	if backup == nil {
		t.Fatalf("edit --share all did not back up the profile's settings.json:\n%s", out)
	}
	if got := envBlock(t, readSettings(t, filepath.Join(backup[1], "settings.json")))["OTEL_TRACES_EXPORTER"]; got != "otlp" {
		t.Errorf("backup lost the profile's previous settings: env.OTEL_TRACES_EXPORTER = %v", got)
	}
	// After the next sync the orphaned placed entries are gone (FR-008a, FR-014):
	// the profile's managed-launch record is absent or holds no settings.json
	// entry, since settings.json is now a link that aprofile never writes.
	e.run(nil, "sync")
	recPath := e.featureRecordPath("claude", "work2")
	if _, err := os.Stat(recPath); err == nil {
		for _, en := range featureRecordEntries(t, recPath) {
			if en["file"] == "settings.json" {
				t.Errorf("orphaned entry still recorded after the clearing sync: %v", en)
			}
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	// Nothing was written through the link into the default setup.
	if raw := readFile(t, e.featureSettingsPath("claude", "work2")); strings.Contains(raw, "OTEL_TRACES_EXPORTER") {
		t.Error("feature entry written through the link into the default settings.json")
	}

	// Cross-harness copy: telemetry carries, automode-log is named as left out.
	e.run(nil, "features", "claude/work", "--enable", "automode-log")
	out = e.run(nil, "copy", "claude/work", "codex/ported")
	if !strings.Contains(out, "features carried: telemetry") {
		t.Errorf("cross-harness copy should carry telemetry:\n%s", out)
	}
	if !strings.Contains(out, "automode-log (harness codex does not support it)") {
		t.Errorf("cross-harness copy should name the dropped feature:\n%s", out)
	}
	if !strings.Contains(out, "protocol") {
		t.Errorf("cross-harness copy should report the dropped protocol param:\n%s", out)
	}
	data, _ = os.ReadFile(e.profileFile("codex", "ported"))
	if strings.Contains(string(data), "automode-log") {
		t.Errorf("unsupported feature carried to codex:\n%s", data)
	}
	if strings.Contains(string(data), "http/protobuf") {
		t.Errorf("invalid protocol value carried to codex:\n%s", data)
	}
}

// Quickstart Scenario 6 (User Story 6): conflicts with hand-set variables are
// caught, in both directions, and drift surfaces at sync and show time.
func TestFeaturesCollisions(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude", "old", "--auth-kind", "oauth-login", "--share", "content")
	e.run(nil, "add", "claude", "new", "--auth-kind", "oauth-login", "--share", "content")

	// Direction 1: enabling over a hand-set extra env var fails naming it.
	e.run(nil, "edit", "claude/old", "--env-literal", "AUTOMODE_DECISION_LOG=1")
	if out, err := e.tryRun(nil, "features", "claude/old", "--enable", "automode-log"); err == nil {
		t.Fatalf("enabling over a hand-set variable should fail:\n%s", out)
	} else if !strings.Contains(out, "AUTOMODE_DECISION_LOG") {
		t.Errorf("the error should name the variable:\n%s", out)
	}

	// Direction 2: setting the variable over an enabled feature fails too.
	e.run(nil, "features", "claude/new", "--enable", "automode-log")
	if out, err := e.tryRun(nil, "edit", "claude/new", "--env-literal", "AUTOMODE_DECISION_LOG=1"); err == nil {
		t.Fatalf("setting a feature's variable should fail:\n%s", out)
	} else if !strings.Contains(out, "AUTOMODE_DECISION_LOG") {
		t.Errorf("the error should name the variable:\n%s", out)
	}

	// A collision that appears anyway (a hand-edited record) is a sync problem
	// (FR-015) and a show warning.
	e.run(nil, "features", "claude/new", "--enable", "telemetry", "--traces", "on",
		"--logs", "on", "--endpoint", "https://otlp.example.com")
	e.run(nil, "sync")
	record := e.profileFile("claude", "new")
	data, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	// Hand-edit: add a colliding extra env to the stored record.
	hand := strings.Replace(string(data), "features:", "extra_env:\n  - name: OTEL_TRACES_EXPORTER\n    value: console\n    literal: true\nfeatures:", 1)
	if hand == string(data) {
		t.Fatalf("could not patch the profile record:\n%s", data)
	}
	if err := os.WriteFile(record, []byte(hand), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := e.tryRun(nil, "sync"); err == nil {
		t.Fatalf("a collision at sync time should be a problem:\n%s", out)
	} else if !strings.Contains(out, "OTEL_TRACES_EXPORTER") {
		t.Errorf("the sync problem should name the variable:\n%s", out)
	}
	out := e.run(nil, "show", "claude/new")
	if !strings.Contains(out, "features:       warning:") || !strings.Contains(out, "OTEL_TRACES_EXPORTER") {
		t.Errorf("show should warn about the collision in the features warning block:\n%s", out)
	}

	// An externally changed placed entry surfaces as a show warning (FR-016).
	if err := os.WriteFile(record, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	e.run(nil, "sync")
	// Review checkpoint finding 4: drift shows even with no feature enabled (a
	// disabled feature whose entries are still placed).
	e.run(nil, "features", "claude/new", "--disable", "automode-log")
	out = e.run(nil, "show", "claude/new")
	if !strings.Contains(out, "still placed") {
		t.Errorf("show should warn about orphaned feature entries after disable:\n%s", out)
	}
	settings := e.featureSettingsPath("claude", "new")
	raw, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), `"otlp"`, `"console"`, 1)
	if edited == string(raw) {
		t.Fatalf("could not patch the settings file:\n%s", raw)
	}
	if err := os.WriteFile(settings, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	out = e.run(nil, "show", "claude/new")
	if !strings.Contains(out, "features:       warning:") || !strings.Contains(out, "differ") {
		t.Errorf("show should report the feature drift in the features warning block:\n%s", out)
	}
	// The drift reaches the --json form too (deep review finding: it was
	// computed after the JSON return and never emitted).
	var sj struct {
		FeatureDrift []string `json:"feature_drift"`
	}
	if err := json.Unmarshal([]byte(e.run(nil, "show", "claude/new", "--json")), &sj); err != nil {
		t.Fatalf("show --json: %v", err)
	}
	if len(sj.FeatureDrift) == 0 {
		t.Error("show --json should carry feature_drift")
	}
}

// Deep review regression (CodeRabbit/Codex): the original value a feature
// replaced survives intermediate syncs, so disabling after a re-sync restores
// it instead of deleting the entry (SC-002).
func TestFeaturesReplacedValueSurvivesResync(t *testing.T) {
	e := newEnv(t)
	e.run(nil, "add", "claude", "work", "--auth-kind", "oauth-login", "--share", "content")
	e.run(nil, "sync")
	settings := e.featureSettingsPath("claude", "work")
	m := readSettings(t, settings)
	envBlock(t, m)["OTEL_LOGS_EXPORTER"] = "console"
	patched, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, patched, 0o644); err != nil {
		t.Fatal(err)
	}

	e.run(nil, "features", "claude/work", "--enable", "telemetry",
		"--traces", "on", "--logs", "on", "--endpoint", "https://otlp.example.com")
	e.run(nil, "sync")
	if got := envBlock(t, readSettings(t, settings))["OTEL_LOGS_EXPORTER"]; got != "otlp" {
		t.Fatalf("first sync should replace the hand-written value: %v", got)
	}
	// A second, change-less sync must keep the recorded original.
	e.run(nil, "sync")
	e.run(nil, "features", "claude/work", "--disable", "telemetry")
	e.run(nil, "sync")
	if got := envBlock(t, readSettings(t, settings))["OTEL_LOGS_EXPORTER"]; got != "console" {
		t.Errorf("disable after a re-sync should restore the hand-written value, got %v", got)
	}
}
