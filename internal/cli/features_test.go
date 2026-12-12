package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 006 T014: the features command's status, mutation and validation errors.

func addFeatureProfile(t *testing.T, args ...string) {
	t.Helper()
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	if _, err := runCLI(t, "add", "claude", "work", "--auth-kind", "oauth-login", "--share", "content"); err != nil {
		t.Fatal(err)
	}
}

// featureStateLine matches the bare status line of one feature with its state
// ("    telemetry:    off"), so an assertion cannot be satisfied by another
// feature's line, a group header or a parameter value.
func featureStateLine(id, state string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^    ` + regexp.QuoteMeta(id+":") + ` +` + state + `$`)
}

// featureEnabled reports a feature's enabled flag from features --json.
func featureEnabled(t *testing.T, ref, id string) bool {
	t.Helper()
	out, err := runCLI(t, "features", ref, "--json")
	if err != nil {
		t.Fatalf("features %s --json: %v\n%s", ref, err, out)
	}
	var st struct {
		Groups []struct {
			Features []struct {
				ID      string `json:"id"`
				Enabled bool   `json:"enabled"`
			} `json:"features"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("features --json: %v\n%s", err, out)
	}
	for _, g := range st.Groups {
		for _, f := range g.Features {
			if f.ID == id {
				return f.Enabled
			}
		}
	}
	t.Fatalf("features %s --json does not list %s:\n%s", ref, id, out)
	return false
}

// FR-001: bare status lists the harness's features, grouped, with state and
// effective defaults.
func TestFeaturesStatusGroupedWithDefaults(t *testing.T) {
	addFeatureProfile(t)
	out, err := runCLI(t, "features", "claude/work")
	if err != nil {
		t.Fatalf("features: %v\n%s", err, out)
	}
	for _, want := range []string{"telemetry:", "automode-log:", "logging:"} {
		if !strings.Contains(out, want) {
			t.Errorf("status lacks %q:\n%s", want, out)
		}
	}
	if !featureStateLine("telemetry", "off").MatchString(out) {
		t.Errorf("telemetry should be off before enabling:\n%s", out)
	}
	// Effective defaults show for enabled features with unset params (contract).
	if _, err := runCLI(t, "features", "claude/work", "--enable", "telemetry",
		"--traces", "on", "--logs", "on", "--endpoint", "https://otlp.example.com"); err != nil {
		t.Fatal(err)
	}
	out, err = runCLI(t, "features", "claude/work")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "http/protobuf") {
		t.Errorf("status should show the effective protocol default:\n%s", out)
	}

	// FR-017: the stable --json schema.
	out, err = runCLI(t, "features", "claude/work", "--json")
	if err != nil {
		t.Fatalf("features --json: %v\n%s", err, out)
	}
	var st struct {
		Profile string `json:"profile"`
		Harness string `json:"harness"`
		Groups  []struct {
			Name     string `json:"name"`
			Features []struct {
				ID      string            `json:"id"`
				Enabled bool              `json:"enabled"`
				Params  map[string]string `json:"params"`
			} `json:"features"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("features --json: %v\n%s", err, out)
	}
	if st.Profile != "claude/work" || st.Harness != "claude" {
		t.Errorf("json header = %s/%s", st.Harness, st.Profile)
	}
	var tel, am struct {
		ID      string
		Enabled bool
		Params  map[string]string
	}
	for _, g := range st.Groups {
		for _, f := range g.Features {
			switch f.ID {
			case "telemetry":
				tel.ID, tel.Enabled, tel.Params = f.ID, f.Enabled, f.Params
			case "automode-log":
				am.ID, am.Enabled, am.Params = f.ID, f.Enabled, f.Params
			}
		}
	}
	if !tel.Enabled || tel.Params["protocol"] != "http/protobuf" {
		t.Errorf("telemetry json = %+v", tel)
	}
	if am.Enabled || am.Params == nil {
		t.Errorf("automode-log json = %+v, want disabled with params {}", am)
	}
}

// FR-002: a mutation stores the state and prints the sync reminder.
func TestFeaturesMutationStoresAndReminds(t *testing.T) {
	addFeatureProfile(t)
	out, err := runCLI(t, "features", "claude/work", "--enable", "automode-log")
	if err != nil {
		t.Fatalf("features: %v\n%s", err, out)
	}
	if !strings.Contains(out, "automode-log: enabled") || !strings.Contains(out, "sync") {
		t.Errorf("mutation output = %q", out)
	}
	out, err = runCLI(t, "features", "claude/work")
	if err != nil {
		t.Fatal(err)
	}
	if !featureStateLine("automode-log", "on").MatchString(out) || !featureStateLine("telemetry", "off").MatchString(out) {
		t.Errorf("stored state not visible in status (automode-log on, telemetry off):\n%s", out)
	}
	// The mutation --json schema (contracts/features-cli.md).
	out, err = runCLI(t, "features", "claude/work", "--disable", "automode-log", "--json")
	if err != nil {
		t.Fatalf("features --disable --json: %v\n%s", err, out)
	}
	var mj struct {
		Changed []struct {
			ID      string            `json:"id"`
			Enabled bool              `json:"enabled"`
			Params  map[string]string `json:"params"`
		} `json:"changed"`
		Reminder string `json:"reminder"`
	}
	if err := json.Unmarshal([]byte(out), &mj); err != nil {
		t.Fatalf("mutation json: %v\n%s", err, out)
	}
	if len(mj.Changed) != 1 || mj.Changed[0].ID != "automode-log" || mj.Changed[0].Enabled {
		t.Errorf("changed = %+v", mj.Changed)
	}
	if mj.Reminder != "sync" {
		t.Errorf("reminder = %q", mj.Reminder)
	}
}

// FR-007 / FR-004 and the spec's edge cases: every validation error names what
// it should, and nothing is stored.
func TestFeaturesValidationErrors(t *testing.T) {
	addFeatureProfile(t)
	cases := []struct {
		name   string
		args   []string
		wantIn string
	}{
		{"unsupported feature", []string{"--enable", "time-travel"}, "unknown feature"},
		{"neither signal", []string{"--enable", "telemetry", "--endpoint", "https://e"}, "at least one of traces, logs"},
		{"missing endpoint", []string{"--enable", "telemetry", "--traces", "on"}, "--endpoint"},
		{"bad enum value", []string{"--enable", "telemetry", "--traces", "on", "--endpoint", "https://e", "--protocol", "carrier-pigeon"}, "carrier-pigeon"},
		{"bad bool value", []string{"--enable", "telemetry", "--traces", "maybe"}, "on or off"},
		{"unknown feature param flag on wrong feature", []string{"--enable", "automode-log", "--traces", "on"}, "combined with telemetry"},
	}
	for _, tc := range cases {
		out, err := runCLI(t, append([]string{"features", "claude/work"}, tc.args...)...)
		if err == nil {
			t.Errorf("%s: expected an error", tc.name)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantIn) {
			t.Errorf("%s: error %q should contain %q", tc.name, err.Error(), tc.wantIn)
		}
		_ = out
	}
	// Nothing was stored by the failed mutations.
	for _, id := range []string{"telemetry", "automode-log"} {
		if featureEnabled(t, "claude/work", id) {
			t.Errorf("a failed mutation stored state: %s is enabled", id)
		}
	}
}

// FR-013: mutations are refused at share level all with the way out; bare
// status still works.
func TestFeaturesShareAllRefusal(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	_ = h
	if _, err := runCLI(t, "add", "claude", "shared", "--auth-kind", "oauth-login", "--share", "all"); err != nil {
		t.Fatal(err)
	}
	_, err := runCLI(t, "features", "claude/shared", "--enable", "automode-log")
	if err == nil || !strings.Contains(err.Error(), "--share content") {
		t.Errorf("mutation at all should be refused with the hint: %v", err)
	}
	out, err := runCLI(t, "features", "claude/shared")
	if err != nil {
		t.Fatalf("bare status at all must still work: %v\n%s", err, out)
	}
	if !strings.Contains(out, "automode-log") {
		t.Errorf("status at all should still list features:\n%s", out)
	}
}

// FR-015 (this direction): enabling a feature whose env entries collide with a
// hand-set extra env var fails naming the variable.
func TestFeaturesEnvCollision(t *testing.T) {
	addFeatureProfile(t)
	if _, err := runCLI(t, "edit", "claude/work", "--env-literal", "AUTOMODE_DECISION_LOG=1"); err != nil {
		t.Fatal(err)
	}
	_, err := runCLI(t, "features", "claude/work", "--enable", "automode-log")
	if err == nil || !strings.Contains(err.Error(), "AUTOMODE_DECISION_LOG") {
		t.Errorf("collision should fail naming the variable: %v", err)
	}
}

// R3-6: when the colliding variable is the profile's model (a harness whose
// model variable is a feature's env name), the error names the model and how to
// clear it, not the extra_env that does not hold it.
func TestFeaturesEnvCollisionWithModelNamesModel(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.WriteFile(t, filepath.Join(h.ConfigHome, "aprofile", "harnesses.d", "claude.yaml"),
		"name: claude\nmodel_var: AUTOMODE_DECISION_LOG\n")
	mustCLI(t, "add", "claude", "work", "--auth-kind", "oauth-login", "--share", "content", "--model", "m1")
	_, err := runCLI(t, "features", "claude/work", "--enable", "automode-log")
	if err == nil {
		t.Fatal("enabling a feature whose env name is the model variable should fail")
	}
	for _, want := range []string{"AUTOMODE_DECISION_LOG", "the profile's model", `aprofile edit claude/work --model ""`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "extra_env") || strings.HasPrefix(err.Error(), "extra env") {
		t.Errorf("error points at the extra_env, which does not hold the variable: %v", err)
	}
}

// --dry-run reports the would-be change without storing it.
func TestFeaturesDryRun(t *testing.T) {
	addFeatureProfile(t)
	out, err := runCLI(t, "features", "claude/work", "--enable", "automode-log", "--dry-run")
	if err != nil {
		t.Fatalf("dry-run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "(dry-run)") || !strings.Contains(out, "automode-log: enabled") {
		t.Errorf("dry-run output = %q", out)
	}
	if featureEnabled(t, "claude/work", "automode-log") {
		t.Error("dry-run stored state: automode-log is enabled")
	}
}

// T020 (User Story 3): the status feature sets and defaults match the harness
// definitions, cross-harness.
func TestFeaturesStatusCrossHarness(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	testutil.SeedDefaults(t, h, "codex")
	if _, err := runCLI(t, "add", "claude", "c1", "--auth-kind", "oauth-login", "--share", "content"); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "add", "codex", "x1", "--auth-kind", "api-key", "--auth-key", "file:/k", "--share", "content"); err != nil {
		t.Fatal(err)
	}
	status := func(ref string) string {
		out, err := runCLI(t, "features", ref, "--json")
		if err != nil {
			t.Fatalf("features %s: %v\n%s", ref, err, out)
		}
		return out
	}
	var parse func(string) map[string]map[string]any
	parse = func(out string) map[string]map[string]any {
		var st struct {
			Groups []struct {
				Name     string `json:"name"`
				Features []struct {
					ID     string            `json:"id"`
					Params map[string]string `json:"params"`
				} `json:"features"`
			} `json:"groups"`
		}
		if err := json.Unmarshal([]byte(out), &st); err != nil {
			t.Fatalf("features --json: %v\n%s", err, out)
		}
		feats := map[string]map[string]any{}
		for _, g := range st.Groups {
			for _, f := range g.Features {
				m := map[string]any{"group": g.Name, "params": f.Params}
				feats[f.ID] = m
			}
		}
		return feats
	}
	claude := parse(status("claude/c1"))
	codex := parse(status("codex/x1"))
	// Both harnesses support telemetry; only claude supports automode-log.
	if _, ok := claude["telemetry"]; !ok {
		t.Error("claude status lacks telemetry")
	}
	if _, ok := codex["telemetry"]; !ok {
		t.Error("codex status lacks telemetry")
	}
	if _, ok := claude["automode-log"]; !ok {
		t.Error("claude status lacks automode-log")
	}
	if _, ok := codex["automode-log"]; ok {
		t.Error("codex status must not list automode-log")
	}
	// The protocol enum is per harness: claude accepts http/protobuf, codex
	// rejects it and accepts otlp-grpc (FR-004).
	if _, err := runCLI(t, "features", "claude/c1", "--enable", "telemetry", "--traces", "on",
		"--endpoint", "https://e", "--protocol", "http/protobuf"); err != nil {
		t.Errorf("claude should accept http/protobuf: %v", err)
	}
	if _, err := runCLI(t, "features", "codex/x1", "--enable", "telemetry", "--traces", "on",
		"--endpoint", "https://e", "--protocol", "http/protobuf"); err == nil {
		t.Error("codex should reject http/protobuf")
	}
	if _, err := runCLI(t, "features", "codex/x1", "--enable", "telemetry", "--traces", "on",
		"--endpoint", "https://e", "--protocol", "otlp-grpc"); err != nil {
		t.Errorf("codex should accept otlp-grpc: %v", err)
	}
}

// Review checkpoint finding 3: a copy to share level all carries no feature
// state (the data-model invariant); the report names what was left out.
func TestFeaturesCopyToShareAllCarriesNone(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	if _, err := runCLI(t, "add", "claude", "src", "--auth-kind", "oauth-login", "--share", "content"); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "features", "claude/src", "--enable", "automode-log"); err != nil {
		t.Fatal(err)
	}
	out, err := runCLI(t, "copy", "claude/src", "claude/dst", "--share", "all")
	if err != nil {
		t.Fatalf("copy: %v\n%s", err, out)
	}
	if !strings.Contains(out, "automode-log (the target uses share level all)") {
		t.Errorf("copy to all should name the left-out feature:\n%s", out)
	}
	show, err := runCLI(t, "show", "claude/dst", "--json")
	if err != nil {
		t.Fatalf("show: %v\n%s", err, show)
	}
	if strings.Contains(show, "\"enabled\": true") {
		t.Errorf("feature state carried to share level all:\n%s", show)
	}
}

// FR-007 with parameter flags only: a harness without the feature fails naming
// the flags the user gave, not an --enable flag they never passed.
func TestFeaturesParamFlagsOnUnsupportedHarnessNameGivenFlags(t *testing.T) {
	testutil.HermeticHome(t)
	if out, err := runCLI(t, "add", "pi", "work", "--auth-kind", "login", "--share", "content"); err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	_, err := runCLI(t, "features", "pi/work", "--traces", "on", "--endpoint", "https://e")
	if err == nil {
		t.Fatal("telemetry params on pi should fail")
	}
	want := `harness "pi" does not support the telemetry feature (--endpoint, --traces)`
	if !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "--enable") {
		t.Errorf("error = %q, want it to contain %q and no --enable", err, want)
	}
	_, err = runCLI(t, "features", "pi/work", "--enable", "telemetry", "--traces", "on")
	if err == nil || !strings.Contains(err.Error(), "(--enable telemetry, --traces)") {
		t.Errorf("error = %v, want it to name --enable telemetry and --traces", err)
	}
}

// Constitution IV: an endpoint URL with a user name or password is refused
// before anything is stored or printed, and the error never echoes it. The
// check fails closed: a value the URL parser rejects or reads without user info
// (an unescaped '%', space, '#' or '/' in the password, or no scheme) is
// refused as well.
func TestFeaturesEndpointWithCredentialsIsRefused(t *testing.T) {
	addFeatureProfile(t)
	for _, tc := range []struct {
		args  []string
		leaks []string
	}{
		{[]string{"--enable", "telemetry", "--traces", "on", "--endpoint", "https://collector:s3cr3t-pw@otlp.example.com"}, []string{"s3cr3t-pw", "otlp.example.com"}},
		{[]string{"--traces", "on", "--endpoint", "https://tokenuser@otlp.example.com", "--json"}, []string{"tokenuser", "otlp.example.com"}},
		{[]string{"--traces", "on", "--endpoint", "https://collector:s3cr3t-pw@otlp.example.com", "--dry-run"}, []string{"s3cr3t-pw", "otlp.example.com"}},
		// url.Parse fails: invalid escape, invalid userinfo, invalid port.
		{[]string{"--traces", "on", "--endpoint", "https://collector:50%off@otlp.example.com", "--json"}, []string{"50%off", "otlp.example.com"}},
		{[]string{"--traces", "on", "--endpoint", "https://u:p w@otlp.example.com", "--json"}, []string{"p w", "otlp.example.com"}},
		{[]string{"--traces", "on", "--endpoint", "https://u:pa#ss@otlp.example.com", "--json"}, []string{"pa#ss", "otlp.example.com"}},
		// url.Parse succeeds without user info: the '/' ends the authority.
		{[]string{"--traces", "on", "--endpoint", "https://u:123/ss@otlp.example.com", "--json"}, []string{"123/ss", "otlp.example.com"}},
		// No scheme: parsed as scheme "alice" with an opaque part.
		{[]string{"--traces", "on", "--endpoint", "alice:secret@collector:4317", "--json"}, []string{"alice", "secret@", "collector:4317"}},
	} {
		out, err := runCLI(t, append([]string{"features", "claude/work"}, tc.args...)...)
		if err == nil {
			t.Fatalf("%v: an endpoint with credentials should be refused:\n%s", tc.args, out)
		}
		if !strings.Contains(err.Error(), "--endpoint") || !strings.Contains(err.Error(), "user name or password") {
			t.Errorf("%v: error should name the flag and the reason: %v", tc.args, err)
		}
		for _, leak := range tc.leaks {
			if strings.Contains(err.Error(), leak) || strings.Contains(out, leak) {
				t.Errorf("%v: the refused URL was echoed (%s): err=%v\n%s", tc.args, leak, err, out)
			}
		}
	}
	data, err := os.ReadFile(mustProfilePath(t, "claude", "work"))
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"s3cr3t-pw", "tokenuser", "50%off", "p w", "pa#ss", "123/ss", "alice", "@"} {
		if strings.Contains(string(data), leak) {
			t.Errorf("the credentials were stored in the profile (%s):\n%s", leak, data)
		}
	}
	if featureEnabled(t, "claude/work", "telemetry") {
		t.Error("a refused mutation enabled telemetry")
	}
	// Endpoints without credentials are accepted.
	for _, endpoint := range []string{"https://otlp.example.com", "http://localhost:4317", "collector:4317", "https://otlp.example.com:4318/v1/traces"} {
		if out, err := runCLI(t, "features", "claude/work", "--traces", "on", "--endpoint", endpoint); err != nil {
			t.Fatalf("endpoint %s without credentials should be accepted: %v\n%s", endpoint, err, out)
		}
	}
}

// FR-014: edit --share all --dry-run says which features the move clears, also
// for a harness whose folder has no env location and a profile without launch
// settings (Codex with chatgpt-login), and changes nothing.
func TestEditShareAllDryRunNamesClearedFeatures(t *testing.T) {
	h := testutil.HermeticHome(t)
	testutil.SeedDefaults(t, h, "claude")
	testutil.SeedDefaults(t, h, "codex")
	if out, err := runCLI(t, "add", "claude", "work", "--auth-kind", "oauth-login", "--share", "content"); err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	if out, err := runCLI(t, "add", "codex", "work", "--auth-kind", "chatgpt-login", "--share", "content"); err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	for _, c := range []struct{ ref, feature string }{
		{"claude/work", "automode-log"},
		{"codex/work", "telemetry"},
	} {
		args := []string{"features", c.ref, "--enable", c.feature}
		if c.feature == "telemetry" {
			args = append(args, "--traces", "on", "--endpoint", "https://otlp.example.com")
		}
		if out, err := runCLI(t, args...); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		out, err := runCLI(t, "edit", c.ref, "--share", "all", "--dry-run")
		if err != nil {
			t.Fatalf("edit %s --share all --dry-run: %v\n%s", c.ref, err, out)
		}
		if !strings.Contains(out, "features disabled: "+c.feature) {
			t.Errorf("edit %s --share all --dry-run should name the cleared feature %s:\n%s", c.ref, c.feature, out)
		}
		if !featureEnabled(t, c.ref, c.feature) {
			t.Errorf("the dry run cleared %s on %s", c.feature, c.ref)
		}
	}
}

// mustProfilePath returns the stored profile file of harness/name.
func mustProfilePath(t *testing.T, h, n string) string {
	t.Helper()
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	return paths.ProfileStorePath(h, n)
}
