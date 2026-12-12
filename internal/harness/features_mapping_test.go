package harness_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
)

// Spec 006 T004/T005: the capability-mapping schema (features: key) of harness
// definitions.

// baseDef is a minimal valid definition with a classified settings file, used as
// the carrier for feature mappings in these tests.
const baseDef = `
name: testh
binary: testh
wrapper_prefix: testh
config_env:
  TESTH_HOME: "."
default_config_location: "~/.testh"
classification:
  - { entry: "settings.json", layer: settings }
  - { entry: "config.toml", layer: owned }
`

const telemetryMapping = `
features:
  telemetry:
    params:
      traces: {}
      logs: {}
      endpoint: {}
      protocol:
        default: http/protobuf
        values: [grpc, http/json, http/protobuf]
    place:
      - { file: settings.json, location: env.TESTH_TELEMETRY, value: "1" }
      - { file: settings.json, location: env.TESTH_TRACES, value: otlp, when: traces }
      - { file: settings.json, location: env.TESTH_TRACES, value: none, when-not: traces }
      - { file: settings.json, location: env.TESTH_LOGS, value: otlp, when: logs }
      - { file: settings.json, location: env.TESTH_LOGS, value: none, when-not: logs }
      - { file: settings.json, location: env.TESTH_ENDPOINT, value: "{param:endpoint}" }
      - { file: settings.json, location: env.TESTH_PROTOCOL, value: "{param:protocol}" }
`

func TestFeatureMappingValid(t *testing.T) {
	d, err := harness.ParseBuiltinForTest([]byte(baseDef + telemetryMapping))
	if err != nil {
		t.Fatalf("valid mapping failed to load: %v", err)
	}
	fm, ok := d.FeatureMapping("telemetry")
	if !ok {
		t.Fatal("telemetry mapping missing")
	}
	if got := fm.Params["protocol"].Default; got != "http/protobuf" {
		t.Errorf("protocol default = %q", got)
	}
	if len(fm.Place) != 7 {
		t.Errorf("place rules = %d, want 7", len(fm.Place))
	}
	if fm.Place[1].When != "traces" || fm.Place[2].WhenNot != "traces" {
		t.Errorf("when/when-not gates not parsed: %+v", fm.Place[1:3])
	}
	if fm.Place[5].Value.Str != "{param:endpoint}" {
		t.Errorf("param reference not parsed: %+v", fm.Place[5].Value)
	}
	// SupportedFeatures lists the catalog features the harness declares.
	if got := d.SupportedFeatures(); len(got) != 1 || got[0] != "telemetry" {
		t.Errorf("SupportedFeatures = %v", got)
	}
}

func TestFeatureMappingUnknownFeatureID(t *testing.T) {
	_, err := harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  time-travel:
    place:
      - { file: settings.json, location: env.X, value: "1" }
`))
	if err == nil || !strings.Contains(err.Error(), "time-travel") {
		t.Errorf("unknown feature id should fail naming it: %v", err)
	}
}

func TestFeatureMappingUnknownParamName(t *testing.T) {
	_, err := harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  telemetry:
    params:
      flavor: {}
    place:
      - { file: settings.json, location: env.X, value: "1" }
`))
	if err == nil || !strings.Contains(err.Error(), "flavor") {
		t.Errorf("unknown param name should fail naming it: %v", err)
	}
}

func TestFeatureMappingDefaultOutsideValues(t *testing.T) {
	_, err := harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  telemetry:
    params:
      protocol:
        default: smoke-signals
        values: [grpc, http/json]
    place:
      - { file: settings.json, location: env.X, value: "{param:protocol}" }
`))
	if err == nil || !strings.Contains(err.Error(), "smoke-signals") {
		t.Errorf("default outside values should fail naming it: %v", err)
	}
}

func TestFeatureMappingEnumWithoutValues(t *testing.T) {
	_, err := harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  telemetry:
    params:
      protocol: {}
    place:
      - { file: settings.json, location: env.X, value: "{param:protocol}" }
`))
	if err == nil || !strings.Contains(err.Error(), "protocol") {
		t.Errorf("enum param without values should fail naming it: %v", err)
	}
}

func TestFeatureMappingUnclassifiedFile(t *testing.T) {
	_, err := harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  telemetry:
    params:
      traces: {}
    place:
      - { file: unclassified.json, location: env.X, value: "1" }
`))
	if err == nil || !strings.Contains(err.Error(), "unclassified.json") {
		t.Errorf("unclassified placement file should fail naming it: %v", err)
	}
}

func TestFeatureMappingBadWhen(t *testing.T) {
	// when must name a bool param of the feature; endpoint is a string param.
	_, err := harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  telemetry:
    params:
      endpoint: {}
    place:
      - { file: settings.json, location: env.X, value: "1", when: endpoint }
`))
	if err == nil || !strings.Contains(err.Error(), "endpoint") {
		t.Errorf("when on a non-bool param should fail naming it: %v", err)
	}
	// when and when-not together are contradictory.
	_, err = harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  telemetry:
    params:
      traces: {}
      logs: {}
    place:
      - { file: settings.json, location: env.X, value: "1", when: traces, when-not: logs }
`))
	if err == nil || !strings.Contains(err.Error(), "when") {
		t.Errorf("when and when-not together should fail: %v", err)
	}
}

func TestFeatureMappingBadValueReference(t *testing.T) {
	// A {param:...} reference must name a declared param of the feature.
	_, err := harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  telemetry:
    params:
      traces: {}
    place:
      - { file: settings.json, location: env.X, value: "{param:nope}" }
`))
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("unknown param reference should fail naming it: %v", err)
	}
}

func TestFeatureMappingBadEnvLocation(t *testing.T) {
	_, err := harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  telemetry:
    params: {}
    place:
      - { file: settings.json, location: "env.BAD;NAME", value: "1" }
`))
	if err == nil || !strings.Contains(err.Error(), "BAD;NAME") {
		t.Errorf("invalid env name in location should fail naming it: %v", err)
	}
}

func TestFeatureMappingOverrideReplaces(t *testing.T) {
	dir := t.TempDir()
	// Override the built-in claude telemetry mapping: a harnesses.d file replaces
	// the feature's place list wholesale (same merge rule as other definition keys).
	override := `
name: claude
features:
  telemetry:
    params:
      traces: {}
      logs: {}
      endpoint: {}
      protocol:
        default: http/protobuf
        values: [grpc, http/json, http/protobuf]
    place:
      - { file: settings.json, location: env.CUSTOM_TELEMETRY, value: "1" }
`
	if err := os.WriteFile(filepath.Join(dir, "claude.yaml"), []byte(override), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := harness.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if errs := set.Errors(); len(errs) != 0 {
		t.Fatalf("unexpected load errors: %v", errs)
	}
	d, _ := set.Get("claude")
	fm, ok := d.FeatureMapping("telemetry")
	if !ok {
		t.Fatal("telemetry mapping missing after override")
	}
	if len(fm.Place) != 1 || fm.Place[0].Location != "env.CUSTOM_TELEMETRY" {
		t.Errorf("override should replace the place list: %+v", fm.Place)
	}
	// automode-log, untouched by the override, stays.
	if _, ok := d.FeatureMapping("automode-log"); !ok {
		t.Error("automode-log mapping lost after override")
	}
}

// ResolveFeatureParams applies defaults and validates values against the
// harness's enum (FR-004).
func TestResolveFeatureParams(t *testing.T) {
	d, err := harness.ParseBuiltinForTest([]byte(baseDef + telemetryMapping))
	if err != nil {
		t.Fatal(err)
	}
	// Defaults: omitted signals off, protocol default applied.
	got, err := d.ResolveFeatureParams("telemetry", map[string]string{
		"traces": "on", "endpoint": "https://otlp.example.com",
	})
	if err != nil {
		t.Fatalf("ResolveFeatureParams: %v", err)
	}
	if got["logs"] != "off" || got["protocol"] != "http/protobuf" {
		t.Errorf("defaults not applied: %+v", got)
	}
	// An out-of-enum value is rejected naming the value.
	if _, err := d.ResolveFeatureParams("telemetry", map[string]string{
		"traces": "on", "endpoint": "e", "protocol": "otlp-grpc",
	}); err == nil || !strings.Contains(err.Error(), "otlp-grpc") {
		t.Errorf("out-of-enum protocol should fail naming it: %v", err)
	}
	// A bad bool value is rejected.
	if _, err := d.ResolveFeatureParams("telemetry", map[string]string{"traces": "maybe"}); err == nil {
		t.Error("bad bool value should fail")
	}
	// An unknown param name is rejected.
	if _, err := d.ResolveFeatureParams("telemetry", map[string]string{"flavor": "vanilla"}); err == nil {
		t.Error("unknown param should fail")
	}
	// An unsupported feature is rejected naming the harness.
	if _, err := d.ResolveFeatureParams("automode-log", nil); err == nil || !strings.Contains(err.Error(), "testh") {
		t.Errorf("unsupported feature should fail naming the harness: %v", err)
	}
}

// FeatureEnvNames lists the env names a feature places on a harness
// (record-independent; used by the collision checks).
func TestFeatureEnvNames(t *testing.T) {
	d, err := harness.ParseBuiltinForTest([]byte(baseDef + telemetryMapping))
	if err != nil {
		t.Fatal(err)
	}
	names := d.FeatureEnvNames("telemetry")
	want := []string{"TESTH_ENDPOINT", "TESTH_LOGS", "TESTH_PROTOCOL", "TESTH_TELEMETRY", "TESTH_TRACES"}
	if len(names) != len(want) {
		t.Fatalf("FeatureEnvNames = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("FeatureEnvNames[%d] = %q, want %q", i, names[i], want[i])
		}
	}
	if got := d.FeatureEnvNames("automode-log"); len(got) != 0 {
		t.Errorf("FeatureEnvNames(automode-log) = %v, want none", got)
	}
}

// expectFeaturesError parses def and asserts a features-field load error whose
// message names every offender.
func expectFeaturesError(t *testing.T, name, def string, offenders ...string) {
	t.Helper()
	_, err := harness.ParseBuiltinForTest([]byte(def))
	if err == nil {
		t.Errorf("%s: loaded, want a features error naming %v", name, offenders)
		return
	}
	if !strings.Contains(err.Error(), `field "features"`) {
		t.Errorf("%s: error is not on the features field: %v", name, err)
	}
	for _, o := range offenders {
		if !strings.Contains(err.Error(), o) {
			t.Errorf("%s: error does not name %q: %v", name, o, err)
		}
	}
}

// FINDING-24: the negative mapping-validation cases of the switch, struct, TOML
// location, empty place list and param declaration checks.
func TestFeatureMappingNegativeCases(t *testing.T) {
	const params = `
features:
  telemetry:
    params:
      traces: {}
      logs: {}
      endpoint: {}
      protocol:
        default: otlp-grpc
        values: [otlp-grpc, otlp-http json]
    place:
`
	cases := []struct {
		name      string
		def       string
		offenders []string
	}{
		{"switch on unknown param", baseDef + params + `
      - file: config.toml
        location: otel.exporter
        value: { switch: flavor, cases: { otlp-grpc: { otlp-grpc: {} } } }
`, []string{"switch", `"flavor"`}},
		{"switch on string param", baseDef + params + `
      - file: config.toml
        location: otel.exporter
        value: { switch: endpoint, cases: { otlp-grpc: { otlp-grpc: {} } } }
`, []string{"enum", `"endpoint"`}},
		{"switch on undeclared param", baseDef + `
features:
  telemetry:
    params:
      endpoint: {}
    place:
      - file: config.toml
        location: otel.exporter
        value: { switch: protocol, cases: { otlp-grpc: { otlp-grpc: {} } } }
`, []string{"does not declare", `"protocol"`}},
		{"switch case outside the values", baseDef + params + `
      - file: config.toml
        location: otel.exporter
        value:
          switch: protocol
          cases:
            otlp-grpc: { otlp-grpc: {} }
            "otlp-http json": { otlp-http: {} }
            "otlp-http jsn": { otlp-http: {} }
`, []string{"switch case", `"otlp-http jsn"`}},
		{"struct with a null leaf", baseDef + params + `
      - file: config.toml
        location: otel.exporter
        value: { otlp-grpc: { endpoint: null } }
`, []string{"null", `"endpoint"`}},
		{"struct referencing an unknown param", baseDef + params + `
      - file: config.toml
        location: otel.exporter
        value: { otlp-grpc: { endpoint: "{param:nope}" } }
`, []string{"unknown param", `"nope"`}},
		{"TOML location with a space", baseDef + params + `
      - { file: config.toml, location: "otel.bad key", value: none }
`, []string{"TOML keys", "otel.bad key"}},
		{"empty place list", baseDef + `
features:
  telemetry:
    params:
      traces: {}
    place: []
`, []string{"no placement rules", `"telemetry"`}},
		{"bool default outside on/off", baseDef + `
features:
  telemetry:
    params:
      traces: { default: "yes" }
    place:
      - { file: settings.json, location: env.X, value: "1" }
`, []string{"on or off", `"yes"`, `"traces"`}},
		{"values on a non-enum param", baseDef + `
features:
  telemetry:
    params:
      traces: { values: ["on", "off"] }
    place:
      - { file: settings.json, location: env.X, value: "1" }
`, []string{"only enum params declare values", `"traces"`}},
		{"when names an undeclared param", baseDef + `
features:
  telemetry:
    params:
      logs: {}
    place:
      - { file: settings.json, location: env.X, value: "1", when: traces }
`, []string{"does not declare", `"traces"`}},
		{"reference to an undeclared param", baseDef + `
features:
  telemetry:
    params:
      traces: {}
    place:
      - { file: settings.json, location: env.X, value: "{param:endpoint}" }
`, []string{"does not declare", `"endpoint"`}},
	}
	for _, c := range cases {
		expectFeaturesError(t, c.name, c.def, c.offenders...)
	}
}

// A JSON location is an env entry, which holds a string: a structure, or a
// switch with a structure case, is refused when the definition loads, naming
// the file and the location; a switch whose cases are all strings is accepted.
func TestFeatureMappingJSONValueMustBeString(t *testing.T) {
	const head = `
features:
  telemetry:
    params:
      traces: {}
      protocol:
        default: grpc
        values: [grpc, http/json]
    place:
`
	expectFeaturesError(t, "struct at a JSON env location", baseDef+head+`
      - file: settings.json
        location: env.TESTH_EXPORTER
        value: { otlp: { endpoint: x } }
`, "must be a string", "env.TESTH_EXPORTER", "settings.json")
	expectFeaturesError(t, "switch with a struct case at a JSON env location", baseDef+head+`
      - file: settings.json
        location: env.TESTH_EXPORTER
        value:
          switch: protocol
          cases:
            grpc: otlp-grpc
            http/json: { otlp-http: {} }
`, "must be a string", "env.TESTH_EXPORTER")
	if _, err := harness.ParseBuiltinForTest([]byte(baseDef + head + `
      - file: settings.json
        location: env.TESTH_EXPORTER
        value:
          switch: protocol
          cases:
            grpc: otlp-grpc
            http/json: otlp-http
      - file: config.toml
        location: otel.exporter
        value: { otlp: { endpoint: x } }
`)); err != nil {
		t.Errorf("a string switch at a JSON location and a structure at a TOML location should load: %v", err)
	}
}

// FINDING-34 (harness part): a switch must have a case for every value the
// mapping's own switch param declares, or an accepted value would select
// nothing and the feature would silently place nothing.
func TestFeatureMappingSwitchCoversEveryValue(t *testing.T) {
	expectFeaturesError(t, "switch missing a declared value", baseDef+`
features:
  telemetry:
    params:
      endpoint: {}
      protocol:
        default: otlp-grpc
        values: [otlp-grpc, otlp-http binary]
    place:
      - file: config.toml
        location: otel.exporter
        value:
          switch: protocol
          cases:
            otlp-grpc: { otlp-grpc: { endpoint: "{param:endpoint}" } }
`, "no case", `"otlp-http binary"`)

	// Covering every declared value loads, even when the catalog's union has
	// more values the mapping does not take.
	if _, err := harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  telemetry:
    params:
      endpoint: {}
      protocol:
        default: otlp-grpc
        values: [otlp-grpc]
    place:
      - file: config.toml
        location: otel.exporter
        value:
          switch: protocol
          cases:
            otlp-grpc: { otlp-grpc: { endpoint: "{param:endpoint}" } }
`)); err != nil {
		t.Errorf("a switch covering every declared value failed to load: %v", err)
	}
}

// FINDING-19: two rules for one location must be a when/when-not pair on the
// same param of one feature; otherwise both could apply, the location would be
// placed twice and flip on every sync.
func TestFeatureMappingOverlappingRules(t *testing.T) {
	expectFeaturesError(t, "two ungated rules", baseDef+`
features:
  telemetry:
    params:
      traces: {}
    place:
      - { file: settings.json, location: env.X, value: "1" }
      - { file: settings.json, location: env.X, value: "2" }
`, "place rule 1", "env.X", "when/when-not pair")
	expectFeaturesError(t, "an ungated and a gated rule", baseDef+`
features:
  telemetry:
    params:
      traces: {}
    place:
      - { file: settings.json, location: env.X, value: "1" }
      - { file: settings.json, location: env.X, value: "2", when: traces }
`, "env.X", "when/when-not pair")
	expectFeaturesError(t, "two rules gated the same way", baseDef+`
features:
  telemetry:
    params:
      traces: {}
    place:
      - { file: settings.json, location: env.X, value: "1", when: traces }
      - { file: settings.json, location: env.X, value: "2", when: traces }
`, "env.X", "when/when-not pair")
	expectFeaturesError(t, "when and when-not on different params", baseDef+`
features:
  telemetry:
    params:
      traces: {}
      logs: {}
    place:
      - { file: settings.json, location: env.X, value: "1", when: traces }
      - { file: settings.json, location: env.X, value: "2", when-not: logs }
`, "env.X", "when/when-not pair")
	expectFeaturesError(t, "a third rule after a complementary pair", baseDef+`
features:
  telemetry:
    params:
      traces: {}
    place:
      - { file: settings.json, location: env.X, value: "1", when: traces }
      - { file: settings.json, location: env.X, value: "2", when-not: traces }
      - { file: settings.json, location: env.X, value: "3", when-not: traces }
`, "place rule 3", "env.X")
	expectFeaturesError(t, "two features placing one location", baseDef+`
features:
  automode-log:
    place:
      - { file: settings.json, location: env.X, value: "1" }
  telemetry:
    params:
      traces: {}
    place:
      - { file: settings.json, location: env.X, value: "2" }
`, `feature "automode-log"`, "env.X", "only one feature")
	// The same location in another file is a different location.
	if _, err := harness.ParseBuiltinForTest([]byte(baseDef + `
features:
  telemetry:
    params:
      traces: {}
    place:
      - { file: settings.json, location: env.X, value: "1" }
      - { file: config.toml, location: env.X, value: "1" }
`)); err != nil {
		t.Errorf("the same location in two files failed to load: %v", err)
	}
}

// targetsDef classifies a placement target of every kind the validation tells
// apart.
const targetsDef = `
name: testh
binary: testh
wrapper_prefix: testh
config_env:
  TESTH_HOME: "."
default_config_location: "~/.testh"
classification:
  - { entry: "settings.json", layer: settings }
  - { entry: "config.toml", layer: owned }
  - { entry: "auth.json", layer: credentials }
  - { entry: "state.json", layer: state }
  - { entry: "shared.json", layer: content }
  - { entry: "plugins.json", layer: plugin-store }
  - { entry: "settings.jsonc", layer: settings }
  - { entry: "settings.local", layer: settings }
  - entry: "mixed.json"
    layer: mixed
    keys:
      env: owned
      account: credentials
`

// FINDING-22: features place only into profile-owned settings: a settings or
// owned file the profile owns at content and none, or a mixed file's settings or
// owned key; never credentials, state, content or plugin-store files.
func TestFeatureMappingPlacementTargets(t *testing.T) {
	place := func(file, loc string) string {
		return targetsDef + `
features:
  automode-log:
    place:
      - { file: ` + file + `, location: "` + loc + `", value: "1" }
`
	}
	for _, ok := range []struct{ file, loc string }{
		{"settings.json", "env.X"},
		{"config.toml", "otel.x"},
		{"mixed.json", "env.X"},
	} {
		if _, err := harness.ParseBuiltinForTest([]byte(place(ok.file, ok.loc))); err != nil {
			t.Errorf("placement into %s at %s failed to load: %v", ok.file, ok.loc, err)
		}
	}
	expectFeaturesError(t, "credentials file", place("auth.json", "env.X"), "auth.json", "credentials")
	expectFeaturesError(t, "state file", place("state.json", "env.X"), "state.json", "state")
	expectFeaturesError(t, "content file", place("shared.json", "env.X"), "shared.json", "content")
	expectFeaturesError(t, "plugin-store file", place("plugins.json", "env.X"), "plugins.json", "plugin-store")
	// A mixed file is checked by the layer of the key the location writes (a
	// JSON location is always env.<NAME>, so its key is env).
	expectFeaturesError(t, "mixed state key", targetsDef+`
  - entry: "private.json"
    layer: mixed
    keys:
      env: state
features:
  automode-log:
    place:
      - { file: private.json, location: env.X, value: "1" }
`, "private.json", `"env"`, "state")
	expectFeaturesError(t, "mixed undeclared key", targetsDef+`
  - entry: "mixed.toml"
    layer: mixed
    keys:
      account: credentials
features:
  automode-log:
    place:
      - { file: mixed.toml, location: "otel.x", value: "1" }
`, "mixed.toml", `"otel"`)
	expectFeaturesError(t, "mixed TOML credentials key", targetsDef+`
  - entry: "mixed.toml"
    layer: mixed
    keys:
      account: credentials
features:
  automode-log:
    place:
      - { file: mixed.toml, location: "account.token", value: "1" }
`, "mixed.toml", `"account"`, "credentials")
	// A settings file a share_policy override links at content is not the
	// profile's own there.
	expectFeaturesError(t, "settings linked at content", targetsDef+`
share_policy:
  settings: { content: link }
`+`features:
  automode-log:
    place:
      - { file: settings.json, location: env.X, value: "1" }
`, "settings.json", "linked", "content")
}

// FINDING-30: a placement file must be JSON or TOML by the one format predicate
// the launch planner parses by; any other extension is rejected at load instead
// of being validated as TOML and parsed as JSON.
func TestFeatureMappingFileFormat(t *testing.T) {
	for _, file := range []string{"settings.jsonc", "settings.local"} {
		expectFeaturesError(t, file, targetsDef+`
features:
  automode-log:
    place:
      - { file: `+file+`, location: "a.b.c", value: "1" }
`, file, ".json or .toml")
	}
	for file, want := range map[string]harness.FileFormat{
		"settings.json":        harness.FormatJSON,
		"Settings.JSON":        harness.FormatJSON,
		"config.toml":          harness.FormatTOML,
		"dir.d/config.TOML":    harness.FormatTOML,
		"opencode.jsonc":       "",
		"dir.json/settings":    "",
		"settings.local":       "",
		"no-extension":         "",
		"/abs/path/agent.json": harness.FormatJSON,
	} {
		if got := harness.FormatOf(file); got != want {
			t.Errorf("FormatOf(%q) = %q, want %q", file, got, want)
		}
	}
}

// FINDING-21: one {param:<name>} parser for validation and resolution; a value
// that looks like a reference but does not parse is a load error, never a
// literal placed verbatim.
func TestParamRef(t *testing.T) {
	for s, want := range map[string]string{
		"{param:endpoint}": "endpoint",
		"{param:a_b-c9}":   "a_b-c9",
	} {
		if got, ok := harness.ParamRef(s); !ok || got != want {
			t.Errorf("ParamRef(%q) = %q, %v, want %q", s, got, ok, want)
		}
	}
	for _, s := range []string{"", "otlp", "{param: endpoint}", "{param:}", "x{param:endpoint}", "{param:endpoint}x", "{param:a b}"} {
		if got, ok := harness.ParamRef(s); ok {
			t.Errorf("ParamRef(%q) = %q, true, want not a reference", s, got)
		}
	}
	expectFeaturesError(t, "reference with a space", baseDef+`
features:
  telemetry:
    params:
      endpoint: {}
    place:
      - { file: settings.json, location: env.X, value: "{param: endpoint}" }
`, "{param: endpoint}", "{param:<name>}")
	expectFeaturesError(t, "reference with a space in a struct leaf", baseDef+`
features:
  telemetry:
    params:
      endpoint: {}
    place:
      - file: config.toml
        location: otel.exporter
        value: { otlp-grpc: { endpoint: "{ param:endpoint}" } }
`, "{ param:endpoint}", "{param:<name>}")
}

// FINDING-20: harness show --json serializes the active form of each placement
// value: literals and references as strings, a switch with its cases, a nested
// structure as an object.
func TestFeatureValueJSON(t *testing.T) {
	set, err := harness.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	claude, _ := set.Get("claude")
	data, err := json.Marshal(claude)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"location":"env.CLAUDE_CODE_ENABLE_TELEMETRY","value":"1"`,
		`"location":"env.OTEL_EXPORTER_OTLP_ENDPOINT","value":"{param:endpoint}"`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("claude JSON lacks %s:\n%s", want, data)
		}
	}
	codex, _ := set.Get("codex")
	fm, _ := codex.FeatureMapping("telemetry")
	var rules []map[string]any
	data, err = json.Marshal(fm.Place)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &rules); err != nil {
		t.Fatal(err)
	}
	if got := rules[0]["value"]; got != "none" {
		t.Errorf("codex rule 1 value = %#v, want the literal none", got)
	}
	sw, ok := rules[1]["value"].(map[string]any)
	if !ok || sw["switch"] != "protocol" {
		t.Fatalf("codex rule 2 value = %#v, want a switch on protocol", rules[1]["value"])
	}
	cases, _ := sw["cases"].(map[string]any)
	grpc, _ := cases["otlp-grpc"].(map[string]any)
	inner, _ := grpc["otlp-grpc"].(map[string]any)
	if inner["endpoint"] != "{param:endpoint}" {
		t.Errorf("codex switch case otlp-grpc = %#v, want the nested structure with its reference", cases["otlp-grpc"])
	}
}

// FINDING-25: RuleForFile and LinkedAt are the one classification lookup and
// link predicate for a profile-relative file.
func TestRuleForFileAndLinkedAt(t *testing.T) {
	d, err := harness.ParseBuiltinForTest([]byte(targetsDef + `
  - { entry: "skills/", layer: content }
  - { entry: "*.log", layer: state }
`))
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := d.RuleForFile("settings.json"); !ok || r.Layer != harness.LayerSettings {
		t.Errorf("RuleForFile(settings.json) = %+v, %v", r, ok)
	}
	if r, ok := d.RuleForFile("skills"); !ok || r.Layer != harness.LayerContent {
		t.Errorf("RuleForFile(skills) = %+v, %v, want the directory rule", r, ok)
	}
	if _, ok := d.RuleForFile("x.log"); ok {
		t.Error("RuleForFile matched a glob rule")
	}
	if _, ok := d.RuleForFile("unknown.json"); ok {
		t.Error("RuleForFile matched an unclassified file")
	}
	for _, c := range []struct {
		file, level string
		want        bool
	}{
		{"settings.json", harness.LevelAll, true},
		{"settings.json", harness.LevelContent, false},
		{"shared.json", harness.LevelContent, true},
		{"shared.json", harness.LevelNone, false},
		{"config.toml", harness.LevelAll, false},
		{"auth.json", harness.LevelAll, false},
		{"unknown.json", harness.LevelAll, false},
	} {
		if got := d.LinkedAt(c.file, c.level); got != c.want {
			t.Errorf("LinkedAt(%s, %s) = %v, want %v", c.file, c.level, got, c.want)
		}
	}
}
