package harness_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
)

// --- Feature 007 T003: flavor_model_arg, effort_arg, effort_values, yolo ---

func builtin(t *testing.T, name string) *harness.Definition {
	t.Helper()
	set, err := harness.LoadBuiltins()
	if err != nil {
		t.Fatal(err)
	}
	d, ok := set.Get(name)
	if !ok {
		t.Fatalf("%s not loaded: %v", name, set.Errors())
	}
	return d
}

func TestBuiltinClaudeFlavorFields(t *testing.T) {
	d := builtin(t, "claude")
	if !reflect.DeepEqual(d.FlavorModelArg, []string{"--model", "{model}"}) {
		t.Errorf("flavor_model_arg = %v", d.FlavorModelArg)
	}
	if !reflect.DeepEqual(d.EffortArg, []string{"--effort", "{effort}"}) {
		t.Errorf("effort_arg = %v", d.EffortArg)
	}
	if !reflect.DeepEqual(d.EffortValues, []string{"low", "medium", "high", "xhigh", "max"}) {
		t.Errorf("effort_values = %v", d.EffortValues)
	}
	if d.Yolo == nil {
		t.Fatal("claude yolo missing")
	}
	if !reflect.DeepEqual(d.Yolo.Args, []string{"--dangerously-skip-permissions"}) {
		t.Errorf("yolo.args = %v", d.Yolo.Args)
	}
	// A caller's own permission mode wins over the profile's yolo (spec 007 FR-013).
	if !reflect.DeepEqual(d.Yolo.PermissionOptions, []string{"--dangerously-skip-permissions", "--permission-mode"}) {
		t.Errorf("yolo.permission_options = %v", d.Yolo.PermissionOptions)
	}
	if strings.TrimSpace(d.Yolo.Description) == "" {
		t.Error("yolo.description is empty")
	}
	if !d.CarriesFlavorModel() || !d.CarriesEffort() || !d.CarriesYolo() {
		t.Error("claude carries flavor model, effort and yolo")
	}
	if !d.AcceptsEffort("xhigh") || d.AcceptsEffort("turbo") || d.AcceptsEffort("") {
		t.Error("AcceptsEffort: want xhigh accepted, turbo and empty refused")
	}
}

func TestBuiltinCodexFlavorFields(t *testing.T) {
	d := builtin(t, "codex")
	if !reflect.DeepEqual(d.FlavorModelArg, []string{"-m", "{model}"}) {
		t.Errorf("flavor_model_arg = %v", d.FlavorModelArg)
	}
	if !reflect.DeepEqual(d.EffortArg, []string{"-c", "model_reasoning_effort={effort:toml}"}) {
		t.Errorf("effort_arg = %v", d.EffortArg)
	}
	if !reflect.DeepEqual(d.EffortValues, []string{"none", "minimal", "low", "medium", "high", "xhigh"}) {
		t.Errorf("effort_values = %v", d.EffortValues)
	}
	if d.Yolo == nil {
		t.Fatal("codex yolo missing")
	}
	if !reflect.DeepEqual(d.Yolo.Args, []string{"--dangerously-bypass-approvals-and-sandbox"}) {
		t.Errorf("yolo.args = %v", d.Yolo.Args)
	}
	codexPermission := []string{"--dangerously-bypass-approvals-and-sandbox", "--yolo", "-a", "--ask-for-approval", "-s", "--sandbox", "--full-auto", "--approve-for-me"}
	if !reflect.DeepEqual(d.Yolo.PermissionOptions, codexPermission) {
		t.Errorf("yolo.permission_options = %v", d.Yolo.PermissionOptions)
	}
	if !strings.Contains(d.Yolo.Description, "sandbox") {
		t.Errorf("codex yolo.description should say it drops the sandbox: %q", d.Yolo.Description)
	}
	if !reflect.DeepEqual(d.YoloPermissionOptions(), codexPermission) {
		t.Errorf("YoloPermissionOptions = %v", d.YoloPermissionOptions())
	}
}

func TestBuiltinOthersHaveNoFlavorFields(t *testing.T) {
	for _, name := range []string{"opencode", "pi"} {
		d := builtin(t, name)
		if len(d.FlavorModelArg) != 0 || len(d.EffortArg) != 0 || len(d.EffortValues) != 0 || d.Yolo != nil {
			t.Errorf("%s: unexpected flavor fields %v %v %v %+v", name, d.FlavorModelArg, d.EffortArg, d.EffortValues, d.Yolo)
		}
		if d.CarriesFlavorModel() || d.CarriesEffort() || d.CarriesYolo() {
			t.Errorf("%s carries none of flavor model, effort, yolo", name)
		}
		if d.YoloPermissionOptions() != nil {
			t.Errorf("%s: YoloPermissionOptions = %v, want nil", name, d.YoloPermissionOptions())
		}
	}
}

func TestExpandFlavorArgs(t *testing.T) {
	d := &harness.Definition{
		FlavorModelArg: []string{"-c", "model={model:toml}"},
		EffortArg:      []string{"-c", "model_reasoning_effort={effort:toml}"},
		EffortValues:   []string{"high"},
	}
	if got := d.ExpandFlavorModelArg(`a"b\c`); !reflect.DeepEqual(got, []string{"-c", `model="a\"b\\c"`}) {
		t.Errorf("ExpandFlavorModelArg toml = %q", got)
	}
	if got := d.ExpandEffortArg("high"); !reflect.DeepEqual(got, []string{"-c", `model_reasoning_effort="high"`}) {
		t.Errorf("ExpandEffortArg toml = %q", got)
	}
	raw := &harness.Definition{FlavorModelArg: []string{"--model", "{model}"}, EffortArg: []string{"--effort={effort}"}}
	if got := raw.ExpandFlavorModelArg("opus"); !reflect.DeepEqual(got, []string{"--model", "opus"}) {
		t.Errorf("ExpandFlavorModelArg raw = %q", got)
	}
	if got := raw.ExpandEffortArg("x{effort}"); !reflect.DeepEqual(got, []string{"--effort=x{effort}"}) {
		t.Errorf("ExpandEffortArg must expand once, got %q", got)
	}
	if got := raw.ExpandFlavorModelArg(""); got != nil {
		t.Errorf("empty model should expand to nil, got %q", got)
	}
	if got := raw.ExpandEffortArg(""); got != nil {
		t.Errorf("empty effort should expand to nil, got %q", got)
	}
	none := &harness.Definition{}
	if none.ExpandFlavorModelArg("m") != nil || none.ExpandEffortArg("high") != nil {
		t.Error("a definition without the fields expands to nil")
	}
	// The model_arg expansion keeps working after the shared helper.
	ma := &harness.Definition{ModelArg: []string{"-c", "model={model:toml}"}}
	if got := ma.ExpandModelArg("1.5"); !reflect.DeepEqual(got, []string{"-c", `model="1.5"`}) {
		t.Errorf("ExpandModelArg = %q", got)
	}
}

func TestYoloPermissionOptionsDefault(t *testing.T) {
	d := &harness.Definition{Yolo: &harness.YoloOption{Args: []string{"--skip", "--really"}, Description: "x"}}
	if got := d.YoloPermissionOptions(); !reflect.DeepEqual(got, []string{"--skip"}) {
		t.Errorf("YoloPermissionOptions without permission_options = %v, want the first arg", got)
	}
}

func TestManagedVarNames(t *testing.T) {
	d := builtin(t, "claude")
	m := d.ManagedVarNames()
	for _, v := range []string{
		"CLAUDE_CONFIG_DIR",                     // config_env
		"ANTHROPIC_MODEL", "ANTHROPIC_BASE_URL", // model_var, endpoint_var
		"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", // auth kinds
		"CLAUDE_CODE_USE_VERTEX",       // auth_clears
		"ANTHROPIC_DEFAULT_OPUS_MODEL", // launch_clear
		"HERDR_AGENT",
	} {
		if m[v] == "" {
			t.Errorf("ManagedVarNames lacks %s (got %v)", v, m)
		}
	}
	if m["MAX_THINKING_TOKENS"] != "" {
		t.Error("a variable the definition does not manage is not listed")
	}
	c := builtin(t, "codex")
	cm := c.ManagedVarNames()
	for _, v := range []string{"CODEX_HOME", "OPENAI_BASE_URL", "OPENAI_API_KEY", "HERDR_AGENT"} {
		if cm[v] == "" {
			t.Errorf("codex ManagedVarNames lacks %s", v)
		}
	}
}

// --- Feature 007 T004: loader validation of the new fields ---

func TestFlavorFieldsValidation(t *testing.T) {
	base := "name: fv\nbinary: fv\nwrapper_prefix: fv\nconfig_env:\n  FV_DIR: \".\"\n"
	effort := "effort_arg: [\"--effort\", \"{effort}\"]\n"
	yolo := func(body string) string { return "yolo:\n" + body }
	cases := map[string]struct{ src, field string }{
		"flavor model no placeholder":    {base + "flavor_model_arg: [\"--model\", \"x\"]\n", "flavor_model_arg"},
		"flavor model two placeholders":  {base + "flavor_model_arg: [\"{model}\", \"{model:toml}\"]\n", "flavor_model_arg"},
		"flavor model multi-line":        {base + "flavor_model_arg: [\"--model\\n\", \"{model}\"]\n", "flavor_model_arg"},
		"effort no placeholder":          {base + "effort_arg: [\"--effort\", \"x\"]\neffort_values: [low]\n", "effort_arg"},
		"effort two placeholders":        {base + "effort_arg: [\"{effort}\", \"{effort:toml}\"]\neffort_values: [low]\n", "effort_arg"},
		"effort without values":          {base + effort, "effort_arg"},
		"values without effort":          {base + "effort_values: [low]\n", "effort_values"},
		"duplicate value":                {base + effort + "effort_values: [low, low]\n", "effort_values"},
		"whitespace value":               {base + effort + "effort_values: [\"lo w\"]\n", "effort_values"},
		"empty value":                    {base + effort + "effort_values: [\"\"]\n", "effort_values"},
		"yolo args empty":                {base + yolo("  args: []\n  description: skips prompts\n"), "yolo"},
		"yolo args placeholder":          {base + yolo("  args: [\"--x={model}\"]\n  description: skips prompts\n"), "yolo"},
		"yolo args multi-line":           {base + yolo("  args: [\"--x\\n\"]\n  description: skips prompts\n"), "yolo"},
		"yolo permission option no dash": {base + yolo("  args: [\"--x\"]\n  permission_options: [\"yolo\"]\n  description: skips prompts\n"), "yolo"},
		"yolo permission option 2 lines": {base + yolo("  args: [\"--x\"]\n  permission_options: [\"--y\\n\"]\n  description: skips prompts\n"), "yolo"},
		"yolo description empty":         {base + yolo("  args: [\"--x\"]\n  description: \"\"\n"), "yolo"},
		"yolo description missing":       {base + yolo("  args: [\"--x\"]\n"), "yolo"},
		"yolo description multi-line":    {base + yolo("  args: [\"--x\"]\n  description: \"a\\nb\"\n"), "yolo"},
		"yolo description only spaces":   {base + yolo("  args: [\"--x\"]\n  description: \"   \"\n"), "yolo"},
		"yolo permission option empty":   {base + yolo("  args: [\"--x\"]\n  permission_options: [\"\"]\n  description: skips prompts\n"), "yolo"},
		"yolo arg empty":                 {base + yolo("  args: [\"\"]\n  description: skips prompts\n"), "yolo"},
		"yolo two args no options":       {base + yolo("  args: [\"--mode\", \"unrestricted\"]\n  description: skips prompts\n"), "yolo"},
		"flavor model empty entry":       {base + "flavor_model_arg: [\"\", \"{model}\"]\n", "flavor_model_arg"},
		"effort arg multi-line":          {base + "effort_arg: [\"--e\\n\", \"{effort}\"]\neffort_values: [low]\n", "effort_arg"},
		"effort placeholder in model":    {base + "flavor_model_arg: [\"{effort}\"]\n", "flavor_model_arg"},
		"model placeholder in effort":    {base + "effort_arg: [\"{model}\"]\neffort_values: [low]\n", "effort_arg"},
		"yolo args with effort template": {base + yolo("  args: [\"--x={effort}\"]\n  description: skips prompts\n"), "yolo"},
	}
	for name, c := range cases {
		set := harness.LoadFromBytes(map[string][]byte{"fv.yaml": []byte(c.src)})
		if _, ok := set.Get("fv"); ok {
			t.Errorf("%s: definition should be rejected", name)
			continue
		}
		errs := set.Errors()
		if len(errs) != 1 || errs[0].Field != c.field || errs[0].File != "fv.yaml" {
			t.Errorf("%s: want one %s error naming fv.yaml, got %v", name, c.field, errs)
		}
	}
	ok := base + "flavor_model_arg: [\"-m\", \"{model}\"]\n" + effort + "effort_values: [low, high]\n" +
		yolo("  args: [\"--yolo-mode\"]\n  permission_options: [\"--yolo-mode\", \"-y\", \"--mode\"]\n  description: skips prompts\n")
	set := harness.LoadFromBytes(map[string][]byte{"fv.yaml": []byte(ok)})
	if _, found := set.Get("fv"); !found {
		t.Errorf("valid flavor fields rejected: %v", set.Errors())
	}
	// permission_options may be left out: it defaults to the first yolo argument.
	noOpts := base + yolo("  args: [\"--yolo-mode\"]\n  description: skips prompts\n")
	set = harness.LoadFromBytes(map[string][]byte{"fv.yaml": []byte(noOpts)})
	d, found := set.Get("fv")
	if !found {
		t.Fatalf("yolo without permission_options rejected: %v", set.Errors())
	}
	if !reflect.DeepEqual(d.YoloPermissionOptions(), []string{"--yolo-mode"}) {
		t.Errorf("YoloPermissionOptions = %v", d.YoloPermissionOptions())
	}
}

func TestFlavorFieldsInAllFieldNames(t *testing.T) {
	d := builtin(t, "claude")
	for _, f := range []string{"flavor_model_arg", "effort_arg", "effort_values", "yolo"} {
		if d.Source[f] != "builtin" {
			t.Errorf("source for %s = %q, want builtin", f, d.Source[f])
		}
	}
}

// harnesses.d overrides: lists replace, the yolo mapping merges by key, null removes.
func TestFlavorFieldsOverrideMerge(t *testing.T) {
	dir := t.TempDir()
	file := dir + "/codex.yaml"
	writeExec(t, file, "name: codex\neffort_values: [low, high]\nyolo:\n  description: custom text\n")
	set, _ := harness.Load(dir)
	if errs := set.Errors(); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	c, _ := set.Get("codex")
	if !reflect.DeepEqual(c.EffortValues, []string{"low", "high"}) {
		t.Errorf("effort_values should be replaced, got %v", c.EffortValues)
	}
	if c.Yolo == nil || c.Yolo.Description != "custom text" || !reflect.DeepEqual(c.Yolo.Args, []string{"--dangerously-bypass-approvals-and-sandbox"}) {
		t.Errorf("yolo should merge by key, got %+v", c.Yolo)
	}
	if c.Source["effort_values"] != file || c.Source["yolo"] != file || c.Source["effort_arg"] != "builtin" {
		t.Errorf("sources = %v", c.Source)
	}

	dir2 := t.TempDir()
	writeExec(t, dir2+"/claude.yaml", "name: claude\nyolo: null\n")
	set2, _ := harness.Load(dir2)
	d, ok := set2.Get("claude")
	if !ok {
		t.Fatalf("claude: %v", set2.Errors())
	}
	if d.Yolo != nil || d.CarriesYolo() {
		t.Errorf("yolo: null should remove it, got %+v", d.Yolo)
	}
}
