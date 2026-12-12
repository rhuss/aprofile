package wrapper_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	launchpkg "github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/wrapper"
)

// featureVar reports whether name is a variable a telemetry or automode-log
// feature places on Claude Code.
func featureVar(name string) bool {
	return strings.HasPrefix(name, "OTEL_") || name == "CLAUDE_CODE_ENABLE_TELEMETRY" ||
		name == "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA" || name == "AUTOMODE_DECISION_LOG"
}

// FINDING-41/42/43: Claude Code exports its settings.json env block into the
// processes it starts. A profile without the feature, launched (wrapper and
// login's Environ alike) from inside a session of a telemetry-enabled profile,
// must not keep the session's telemetry switches, exporters and endpoint, even
// when the enabled profile has no launch variable of its own.
func TestFeatureEnvDoesNotLeakIntoNestedLaunch(t *testing.T) {
	def := builtinDef(t, "claude")
	// The session's profile: interactive login, telemetry and automode-log on.
	tele := &profile.Profile{Harness: "claude", Name: "tele", AuthKind: "oauth-login", Share: profile.ShareContent,
		Features: []profile.FeatureState{
			{Feature: "automode-log"},
			{Feature: "telemetry", Params: map[string]string{"traces": "on", "logs": "on", "endpoint": "https://collector-a"}},
		}}
	cfgA := folderCfg(t)
	if _, err := launchpkg.ApplyWith(tele, def, cfgA, filepath.Join(t.TempDir(), "tele.json"), launchpkg.ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(cfgA, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	var session []string
	placed := 0
	for k, v := range settings.Env {
		session = append(session, k+"="+v)
		if featureVar(k) {
			placed++
		}
	}
	sort.Strings(session)
	// The folder profile below reads its region through env:CLOUD_ML_REGION.
	session = append(session, "CLOUD_ML_REGION=us-east5")
	if placed == 0 || settings.Env["OTEL_EXPORTER_OTLP_ENDPOINT"] != "https://collector-a" {
		t.Fatalf("the session profile placed no telemetry: %v", settings.Env)
	}
	// The wrapper of the session profile leaves APROFILE_SET_VARS to its folder.
	if s, _ := wrapper.RenderWith(tele, def, cfgA, wrapper.RenderOptions{}); strings.Contains(s, "export APROFILE_SET_VARS") {
		t.Errorf("the wrapper exports APROFILE_SET_VARS although the folder carries it:\n%s", s)
	}

	key := keyFile(t, "sk-test\n")
	nested := map[string]*profile.Profile{
		"login":  {Harness: "claude", Name: "private", AuthKind: "oauth-login", Share: profile.ShareContent},
		"folder": folderProfile(t, key),
	}
	for name, p := range nested {
		cfgB := folderCfg(t)
		got := mustLaunch(t, p, def, cfgB, wrapper.RenderOptions{}, session).env
		full := append([]string{"PATH=" + stubBin(t, "claude") + ":/usr/bin:/bin"}, session...)
		env, err := wrapper.Environ(p, def, cfgB, wrapper.RenderOptions{}, full)
		if err != nil {
			t.Fatalf("%s: Environ: %v", name, err)
		}
		want := toMap(env)
		for k, v := range got {
			if featureVar(k) {
				t.Errorf("%s: wrapper kept %s=%s from the telemetry session", name, k, v)
			}
		}
		for k, v := range want {
			if featureVar(k) {
				t.Errorf("%s: Environ kept %s=%s from the telemetry session", name, k, v)
			}
		}
		for _, k := range []string{"APROFILE_SET_VARS", "ANTHROPIC_MODEL"} {
			if got[k] != want[k] {
				t.Errorf("%s: %s: wrapper %q, Environ %q", name, k, got[k], want[k])
			}
		}
	}
}
