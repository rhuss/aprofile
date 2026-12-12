// Feature-derived desired entries (spec 006, T007): resolving a profile's
// feature states against its harness's capability mapping into the concrete
// entries sync places, honoring when/when-not gates, per-harness defaults and
// param references. Placement itself goes through the same planJSON/planTOML
// record maintenance every launch entry uses (FR-010, FR-018).

package launch

import (
	"fmt"
	"sort"
	"strings"

	"github.com/rhuss/aprofile/internal/feature"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
)

// DesiredEntry is one feature-derived desired entry with its resolved value:
// a string for JSON env entries, any TOML value (string, nested table) for
// nested TOML keys (FR-012).
type DesiredEntry struct {
	File     string
	Location string
	Value    any
	Feature  string
}

// ValidateFeatures rejects stored feature state that cannot be placed as stored:
// feature state on a profile at share level all (data-model invariant: such a
// profile carries no feature entries), a feature the harness does not support,
// params the capability mapping rejects or that break the catalog's enable-time
// constraints, and an applicable placement rule whose value does not resolve (an
// empty {param:...} reference, a switch value without a case). Callers must
// validate before planning removals, so an invalid stored value never looks like
// an intentional disable. The error names the profile, the feature, the param
// and the fix command.
func ValidateFeatures(def *harness.Definition, p *profile.Profile) error {
	if len(p.Features) > 0 && p.ShareLevel() == profile.ShareAll {
		names := make([]string, 0, len(p.Features))
		for _, fs := range p.Features {
			names = append(names, fs.Feature)
		}
		return fmt.Errorf("profile %s uses share level all but stores feature state (%s), and a profile at share level all carries no feature entries; clear the state with: aprofile edit %s --share all, or keep the features with: aprofile edit %s --share content", p.ID(), strings.Join(names, ", "), p.ID(), p.ID())
	}
	for _, fs := range p.Features {
		if !def.SupportsFeature(fs.Feature) {
			return fmt.Errorf("profile %s: harness %s does not support feature %q; restore its harness feature mapping or remove this feature from the stored profile record", p.ID(), def.Name, fs.Feature)
		}
		if _, err := resolveFeature(def, fs); err != nil {
			return fmt.Errorf("profile %s: %w; correct the stored parameters with aprofile features %s --enable %s <parameter flags>, or disable it with: aprofile features %s --disable %s", p.ID(), err, p.ID(), fs.Feature, p.ID(), fs.Feature)
		}
	}
	return nil
}

// FeatureEnvCollision is spec 006 FR-015's collision rule, kept in one place: it
// reports the setting of the first variable the feature places on def's harness
// (every env. location of its capability mapping, whatever its params, so the
// answer does not depend on the record) that settings also supply as a variable
// of the profile (IsVariable: a model, endpoint, extra or exec hook variable).
// PlanWith judges a profile with it, and the mutating commands judge their
// change with it, so a change they accept is not rejected by the next sync for
// a variable they could see. CollisionSource names the remedy for the setting.
func FeatureEnvCollision(def *harness.Definition, settings []Setting, feature string) (Setting, bool) {
	supplied := map[string]Setting{}
	for _, s := range settings {
		if s.IsVariable() {
			supplied[s.Variable] = s
		}
	}
	for _, n := range def.FeatureEnvNames(feature) {
		if s, ok := supplied[n]; ok {
			return s, true
		}
	}
	return Setting{}, false
}

// CollisionSource names what sets the variable of s, a setting
// FeatureEnvCollision reported, and how the profile id stops setting it: its
// extra_env, its model or endpoint (a harness whose model or endpoint variable
// is a feature's env name), or the exec hook's env output. whose is how a
// message refers to the profile, such as "the profile's" or "the target's".
// Every FR-015 message builds its remedy from it, so the remedy matches the
// setting.
func CollisionSource(s Setting, def *harness.Definition, id, whose string) (source, fix string) {
	switch {
	case s.Kind == KindModel:
		return whose + " model", fmt.Sprintf("clear the model (aprofile edit %s --model \"\")", id)
	case s.Kind == KindEndpoint:
		return whose + " endpoint", fmt.Sprintf("clear the endpoint (aprofile edit %s --endpoint \"\")", id)
	case strings.HasPrefix(s.Kind, hookPrefix):
		return "the exec hook's env output", fmt.Sprintf("change the exec hook %s so its env output does not set it", harness.HookExecutable(def.Name))
	default:
		return whose + " extra_env", "remove the variable from " + whose + " extra_env"
	}
}

// IsExtra reports whether the setting is one of the profile's extra env
// variables.
func (s Setting) IsExtra() bool { return strings.HasPrefix(s.Kind, extraPrefix) }

// ExtraVariable is the setting an extra env variable named name adds to a
// profile's settings (its carrier aside), for a mutation that judges only the
// variable it adds with FeatureEnvCollision.
func ExtraVariable(name string) Setting {
	return Setting{Kind: extraPrefix + name, Variable: name}
}

// FeatureDesired resolves a profile's Features against the harness capability
// mapping into concrete desired entries (file, location, value). A feature that
// ValidateFeatures rejects places nothing here; call ValidateFeatures before
// using the entries to plan changes, so the rejection is reported instead of
// planned as a removal. The loader admits two rules for one location only as a
// when/when-not pair (both branches of a gated signal), so at most one entry per
// location is desired.
func FeatureDesired(def *harness.Definition, p *profile.Profile) []DesiredEntry {
	if len(p.Features) == 0 || len(def.Features) == 0 {
		return nil
	}
	var out []DesiredEntry
	perFeature := map[string][]DesiredEntry{}
	for _, fs := range p.Features {
		entries, err := resolveFeature(def, fs)
		if err != nil {
			continue // invalid stored state: ValidateFeatures reports it
		}
		if len(entries) > 0 {
			perFeature[fs.Feature] = entries
		}
	}
	ids := make([]string, 0, len(perFeature))
	for id := range perFeature {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		out = append(out, perFeature[id]...)
	}
	return out
}

// resolveFeature resolves one stored feature state into its desired entries: the
// params through the capability mapping (ResolveFeatureParams), the catalog's
// enable-time constraints (the ones the features command checks), and the value
// of every placement rule that applies under the params. ValidateFeatures and
// FeatureDesired share it, so a state is either placed whole or reported.
func resolveFeature(def *harness.Definition, fs profile.FeatureState) ([]DesiredEntry, error) {
	fm, ok := def.FeatureMapping(fs.Feature)
	if !ok {
		return nil, fmt.Errorf("harness %s does not support feature %q", def.Name, fs.Feature)
	}
	params, err := def.ResolveFeatureParams(fs.Feature, fs.Params)
	if err != nil {
		return nil, err
	}
	if cat, ok := feature.ByID(fs.Feature); ok {
		if err := cat.CheckConstraints(params); err != nil {
			return nil, fmt.Errorf("feature %q: %w", fs.Feature, err)
		}
	}
	var out []DesiredEntry
	for _, r := range fm.Place {
		if !ruleGated(r, params) {
			continue
		}
		v, err := resolveFeatureValue(r.Value, params)
		if err != nil {
			return nil, fmt.Errorf("harness %s: feature %q cannot place %s at %s: %w", def.Name, fs.Feature, r.Location, r.File, err)
		}
		out = append(out, DesiredEntry{File: r.File, Location: r.Location, Value: v, Feature: fs.Feature})
	}
	return out, nil
}

// ruleGated reports whether a placement rule applies under the resolved params:
// when requires the bool param on, when-not requires it off.
func ruleGated(r harness.FeaturePlace, params map[string]string) bool {
	if r.When != "" && params[r.When] != feature.On {
		return false
	}
	if r.WhenNot != "" && params[r.WhenNot] != feature.Off {
		return false
	}
	return true
}

// resolveFeatureValue resolves a placement value against the params: a literal
// string, a {param:...} reference, a switch selecting per-value structures, or a
// nested structure whose string leaves may be references. The error names the
// param: a reference to a param without a value, or a switch whose param value
// selects no case.
func resolveFeatureValue(v harness.FeatureValue, params map[string]string) (any, error) {
	switch {
	case v.Switch != "" || v.Cases != nil:
		cv, ok := v.Cases[params[v.Switch]]
		if !ok {
			return nil, fmt.Errorf("param %q value %q selects no case", v.Switch, params[v.Switch])
		}
		return resolveFeatureValue(cv, params)
	case v.IsStruct:
		return resolveStructValue(v.Struct, params)
	default:
		if name, isRef := harness.ParamRef(v.Str); isRef {
			val, ok := params[name]
			if !ok || val == "" {
				return nil, fmt.Errorf("param %q has no value", name)
			}
			return val, nil
		}
		return v.Str, nil
	}
}

// resolveStructValue walks a nested structure replacing whole-string param
// references at the leaves.
func resolveStructValue(in map[string]any, params map[string]string) (map[string]any, error) {
	out := make(map[string]any, len(in))
	for k, val := range in {
		switch t := val.(type) {
		case string:
			if name, isRef := harness.ParamRef(t); isRef {
				pv, ok := params[name]
				if !ok || pv == "" {
					return nil, fmt.Errorf("param %q has no value", name)
				}
				out[k] = pv
				continue
			}
			out[k] = t
		case map[string]any:
			m, err := resolveStructValue(t, params)
			if err != nil {
				return nil, err
			}
			out[k] = m
		default:
			out[k] = val
		}
	}
	return out, nil
}

// featureFiles lists the profile-relative files any feature placement rule
// names, de-duplicated, sorted.
func featureFiles(def *harness.Definition) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range def.FeatureLocations() {
		if !seen[l.File] {
			seen[l.File] = true
			out = append(out, l.File)
		}
	}
	return out
}

// envFeatureEntries splits the feature entries whose location is an entry of
// the folder env block (env.<NAME> in the env file) from the rest: the former
// ride the existing env placement path, the latter the generic nested paths. An
// env entry whose value is not a string goes to the rest as well, where the JSON
// planner reports it (a JSON feature value must be a string) instead of placing
// nothing without a word.
func envFeatureEntries(fl *harness.FolderLaunch, entries []DesiredEntry) (env []envEntry, rest []DesiredEntry) {
	ek := ""
	if fl != nil && fl.Env != "" {
		ek = fl.EnvKey()
	}
	for _, e := range entries {
		if ek != "" && e.File == fl.EnvFile() {
			name, ok := strings.CutPrefix(e.Location, ek+".")
			if s, isStr := e.Value.(string); ok && isStr {
				env = append(env, envEntry{name, s})
				continue
			}
		}
		rest = append(rest, e)
	}
	return env, rest
}

// SetVars returns the APROFILE_SET_VARS list of a profile's sessions and its
// carrier: every launch variable the profile supplies (either carrier, in setting
// order), then the env entries its features place in the folder env block, so a
// profile launched from inside the session clears all of them (spec 004 FR-014,
// spec 006, Constitution V). folder is true when the folder carries the list,
// which it does whenever it carries any of those entries; otherwise the wrapper
// exports it. The planner and the wrapper both take the list from here, so it is
// carried exactly once.
func SetVars(p *profile.Profile, def *harness.Definition, doc Doc, settings []Setting) (names []string, folder bool) {
	var featEnv []envEntry
	if def.FolderLaunch != nil {
		featEnv, _ = envFeatureEntries(def.FolderLaunch, FeatureDesired(def, p))
	}
	return setVars(settings, featEnv, canCarryEnv(p, def, doc))
}

// setVars is SetVars on the planner's inputs: the settings, the feature env
// entries and whether the folder can carry env entries at all.
func setVars(settings []Setting, featEnv []envEntry, envOK bool) (names []string, folder bool) {
	for _, s := range settings {
		if s.IsVariable() {
			names = append(names, s.Variable)
			if s.Carrier == CarrierFolder {
				folder = true
			}
		}
	}
	if envOK && len(featEnv) > 0 {
		for _, e := range featEnv {
			names = append(names, e.name)
		}
		folder = true
	}
	return names, folder
}

// featureLocationSet returns the set of "file#location" keys a harness's
// features may place (record-independent), for classifying record entries.
func featureLocationSet(def *harness.Definition) map[string]bool {
	out := map[string]bool{}
	for _, l := range def.FeatureLocations() {
		out[l.File+"#"+l.Location] = true
	}
	return out
}

// featureEntriesIn filters the desired entries of one file.
func featureEntriesIn(entries []DesiredEntry, file string) []DesiredEntry {
	var out []DesiredEntry
	for _, e := range entries {
		if e.File == file {
			out = append(out, e)
		}
	}
	return out
}
