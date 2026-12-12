package harness

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Feature 007: how a harness takes a flavor's model, an effort value and yolo
// (spec 007 FR-013). Every value here is definition data (Principle I): core code
// asks these helpers and never branches on a harness name.

// Effort argument placeholders (spec 007 contracts/harness-definition.md).
const (
	EffortArgTOML = "{effort:toml}"
	EffortArgRaw  = "{effort}"
)

// YoloOption declares how the harness takes yolo, its full bypass mode (spec 007
// FR-001, FR-013).
type YoloOption struct {
	// Args are the options the wrapper adds before the caller's arguments.
	Args []string `yaml:"args" json:"args"`
	// PermissionOptions are the caller options that already set the permission mode:
	// the yolo option itself and its aliases, and every other option that chooses a
	// mode (an approval policy, a sandbox, a permission mode). When the caller passes
	// one, exactly or a long option as --opt=value, the wrapper adds no yolo option:
	// a harness may refuse its yolo option twice or together with another mode, and a
	// mode the caller chose wins over the profile's yolo. Empty means the first of
	// Args.
	PermissionOptions []string `yaml:"permission_options,omitempty" json:"permission_options,omitempty"`
	// Description says what yolo does for the harness, shown by show and copy.
	Description string `yaml:"description" json:"description"`
}

// expandArgs returns args with the raw and TOML placeholders replaced by value
// (TOML: a basic string with backslash and double quote escaped). It expands in one
// pass, so a value that contains a placeholder is never expanded twice. It returns
// nil when args is empty or value is empty.
func expandArgs(args []string, rawPh, tomlPh, value string) []string {
	if len(args) == 0 || value == "" {
		return nil
	}
	toml := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
	r := strings.NewReplacer(tomlPh, toml, rawPh, value)
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = r.Replace(a)
	}
	return out
}

// ExpandFlavorModelArg returns flavor_model_arg with the placeholder replaced by a
// flavor's model, or nil when the definition has none or the model is empty.
func (d *Definition) ExpandFlavorModelArg(model string) []string {
	return expandArgs(d.FlavorModelArg, ModelArgRaw, ModelArgTOML, model)
}

// ExpandEffortArg returns effort_arg with the placeholder replaced by an effort
// value, or nil when the definition has none or the effort is empty.
func (d *Definition) ExpandEffortArg(effort string) []string {
	return expandArgs(d.EffortArg, EffortArgRaw, EffortArgTOML, effort)
}

// CarriesFlavorModel reports whether a flavor can set a model for the harness.
func (d *Definition) CarriesFlavorModel() bool { return len(d.FlavorModelArg) > 0 }

// CarriesEffort reports whether a flavor can set an effort for the harness.
func (d *Definition) CarriesEffort() bool { return len(d.EffortArg) > 0 }

// CarriesYolo reports whether the profile and its flavors can set yolo.
func (d *Definition) CarriesYolo() bool { return d.Yolo != nil && len(d.Yolo.Args) > 0 }

// YoloPermissionOptions returns the caller options that already set the permission
// mode (spec 007 FR-013): the declared permission_options, or the first yolo
// argument when none are declared. It returns nil for a harness without yolo.
func (d *Definition) YoloPermissionOptions() []string {
	if !d.CarriesYolo() {
		return nil
	}
	if len(d.Yolo.PermissionOptions) > 0 {
		return d.Yolo.PermissionOptions
	}
	return []string{d.Yolo.Args[0]}
}

// AcceptsEffort reports whether v is one of the effort values the harness accepts.
func (d *Definition) AcceptsEffort(v string) bool {
	return v != "" && d.CarriesEffort() && slices.Contains(d.EffortValues, v)
}

// ManagedVarNames returns the variables the wrapper manages for every profile of the
// harness, each with a short note naming its source (spec 007 FR-003, research R6):
// the config-folder redirects, the model and endpoint variables, every auth kind's
// variables, auth_clears, launch_clear and HERDR_AGENT. A flavor cannot set them,
// because the wrapper or the profile folder decides their value. Names starting
// with APROFILE_ are refused separately, and the profile's own variables are added
// by the caller (they depend on the profile).
func (d *Definition) ManagedVarNames() map[string]string {
	m := map[string]string{}
	add := func(name, why string) {
		if name != "" && m[name] == "" {
			m[name] = why
		}
	}
	for _, e := range d.ConfigEnv {
		add(e.Var, "config folder variable")
	}
	add(d.ModelVar, "model variable")
	add(d.EndpointVar, "endpoint variable")
	for _, v := range d.AllAuthVars() {
		add(v, "auth variable")
	}
	for _, v := range d.AuthClears {
		add(v, "auth_clears")
	}
	for _, v := range d.LaunchClear {
		add(v, "launch_clear")
	}
	add("HERDR_AGENT", "HERDR_AGENT hint")
	return m
}

// argPlaceholders are the placeholders a launch argument template may hold.
var argPlaceholders = []string{ModelArgTOML, ModelArgRaw, EffortArgTOML, EffortArgRaw}

// countPlaceholders returns how often args hold the two placeholders of one kind
// and how often they hold any other placeholder.
func countPlaceholders(args []string, own ...string) (mine, other int) {
	for _, a := range args {
		for _, ph := range argPlaceholders {
			n := strings.Count(a, ph)
			if slices.Contains(own, ph) {
				mine += n
			} else {
				other += n
			}
		}
	}
	return mine, other
}

// singleLine reports whether s is non-empty and has no NUL, CR or LF.
func singleLine(s string) bool { return s != "" && !strings.ContainsAny(s, "\x00\n\r") }

// validateFlavorFields checks the feature 007 fields (contracts/harness-definition.md):
// flavor_model_arg and effort_arg are non-empty single-line entries holding their own
// placeholder exactly once and no other; effort_arg needs effort_values and
// effort_values needs effort_arg, with unique single-word values; yolo has at least
// one single-line argument without placeholders, permission_options that are
// single-line options starting with "-", and a single-line description. It returns the offending
// field and a message.
func validateFlavorFields(d *Definition) (field, msg string) {
	checkTemplate := func(args []string, raw, toml string) string {
		for _, a := range args {
			if !singleLine(a) {
				return fmt.Sprintf("argument %q must be non-empty and single-line", a)
			}
		}
		mine, other := countPlaceholders(args, raw, toml)
		if mine != 1 || other != 0 {
			return fmt.Sprintf("must contain %s or %s exactly once and no other placeholder", toml, raw)
		}
		return ""
	}
	if len(d.FlavorModelArg) > 0 {
		if m := checkTemplate(d.FlavorModelArg, ModelArgRaw, ModelArgTOML); m != "" {
			return "flavor_model_arg", m
		}
	}
	if len(d.EffortArg) > 0 {
		if m := checkTemplate(d.EffortArg, EffortArgRaw, EffortArgTOML); m != "" {
			return "effort_arg", m
		}
		if len(d.EffortValues) == 0 {
			return "effort_arg", "needs effort_values, the effort values the harness accepts"
		}
	}
	if len(d.EffortValues) > 0 {
		if len(d.EffortArg) == 0 {
			return "effort_values", "is only valid together with effort_arg"
		}
		seen := map[string]bool{}
		for _, v := range d.EffortValues {
			if v == "" || strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
				return "effort_values", fmt.Sprintf("value %q must be a non-empty single word", v)
			}
			if seen[v] {
				return "effort_values", fmt.Sprintf("value %q is listed twice", v)
			}
			seen[v] = true
		}
	}
	if y := d.Yolo; y != nil {
		if len(y.Args) == 0 {
			return "yolo", "args must list at least one option"
		}
		for _, a := range y.Args {
			if !singleLine(a) {
				return "yolo", fmt.Sprintf("args entry %q must be non-empty and single-line", a)
			}
		}
		if mine, other := countPlaceholders(y.Args); mine+other > 0 {
			return "yolo", "args must not contain placeholders"
		}
		// The fallback permission option is args[0]; for a multi-word option that
		// would match the option name whatever its value, so the definition must say.
		if len(y.Args) > 1 && len(y.PermissionOptions) == 0 {
			return "yolo", "permission_options is required when args has more than one entry"
		}
		for _, e := range y.PermissionOptions {
			if !singleLine(e) || !strings.HasPrefix(e, "-") {
				return "yolo", fmt.Sprintf("permission_options entry %q must be a single-line option starting with -", e)
			}
		}
		if strings.TrimSpace(y.Description) == "" || !singleLine(y.Description) {
			return "yolo", "description is required and must be a single line"
		}
	}
	return "", ""
}
