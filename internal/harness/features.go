// The capability mapping (spec 006, FR-005): per harness, which catalog features
// exist, which parameters they take (including per-harness defaults and enums),
// and the placement rules each enabled feature materializes into the harness's
// own settings files. Lives in the definition records (the features: key),
// overridable through harnesses.d like every other definition section
// (Principle I); the cross-harness catalog it references is Go code
// (internal/feature).

package harness

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rhuss/aprofile/internal/feature"
	"github.com/rhuss/aprofile/internal/secret"
)

// FeatureMapping is one feature's capability statement on a harness.
type FeatureMapping struct {
	// Params maps each supported catalog param to its per-harness declaration:
	// a default value and, for enum params, the harness's value list.
	Params map[string]FeatureParam `yaml:"params,omitempty" json:"params,omitempty"`
	// Place lists, in order, the entries an enabled feature places. Two rules
	// for the same location must be mutually exclusive: a when/when-not pair on
	// the same bool param, so at most one of them applies (validated at load).
	Place []FeaturePlace `yaml:"place" json:"place"`
}

// FeatureParam declares a param's per-harness default and enum values.
type FeatureParam struct {
	Default string   `yaml:"default,omitempty" json:"default,omitempty"`
	Values  []string `yaml:"values,omitempty" json:"values,omitempty"`
}

// FeaturePlace is one placement rule: an entry in a classified settings file at
// a launch-record location, with a value (FR-012's nested TOML subtrees included).
type FeaturePlace struct {
	// File is a profile-relative settings path the classification covers.
	File string `yaml:"file" json:"file"`
	// Location is the launch-record location: env.<NAME> for JSON env entries,
	// a dotted TOML path (otel.exporter) for nested TOML keys.
	Location string       `yaml:"location" json:"location"`
	Value    FeatureValue `yaml:"value" json:"value"`
	// When names a bool param; the rule applies only when it is on. WhenNot is
	// the complement. A signal that is off places its exporter entry as none,
	// so a mapping covers both branches of each signal (FR-011).
	When    string `yaml:"when,omitempty" json:"when,omitempty"`
	WhenNot string `yaml:"when-not,omitempty" json:"when_not,omitempty"`
}

// FeatureValue is a placement value: a literal string, a {param:<name>}
// reference (no spaces; see ParamRef), a switch on a param selecting per-value
// structures (Codex's externally-tagged exporter tables), or a nested structure
// whose string leaves may be {param:<name>} references. Exactly one of Str,
// Switch or Struct is set.
type FeatureValue struct {
	Str    string                  `yaml:"-" json:"-"`
	Switch string                  `yaml:"-" json:"-"`
	Cases  map[string]FeatureValue `yaml:"-" json:"-"`
	Struct map[string]any          `yaml:"-" json:"-"`
	// IsStruct marks the Struct form (an empty mapping is a valid structure).
	IsStruct bool `yaml:"-" json:"-"`
}

// UnmarshalYAML decodes a scalar (literal or reference), a switch mapping
// (exactly the keys switch and cases), or an arbitrary nested structure.
func (v *FeatureValue) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		v.Str = value.Value
		return nil
	case yaml.MappingNode:
		keys := map[string]bool{}
		for i := 0; i+1 < len(value.Content); i += 2 {
			keys[value.Content[i].Value] = true
		}
		if len(keys) == 2 && keys["switch"] && keys["cases"] {
			sw := findMapValue(value, "switch")
			if sw == nil || sw.Kind != yaml.ScalarNode {
				return newFieldError("features", "switch must name a param")
			}
			v.Switch = sw.Value
			cases := findMapValue(value, "cases")
			if cases == nil || cases.Kind != yaml.MappingNode {
				return newFieldError("features", "cases must be a mapping of param value to value")
			}
			v.Cases = map[string]FeatureValue{}
			for i := 0; i+1 < len(cases.Content); i += 2 {
				var cv FeatureValue
				if err := cases.Content[i+1].Decode(&cv); err != nil {
					return err
				}
				v.Cases[cases.Content[i].Value] = cv
			}
			return nil
		}
		var m map[string]any
		if err := value.Decode(&m); err != nil {
			return newFieldError("features", "value must be a string, a switch or a mapping")
		}
		v.Struct = m
		v.IsStruct = true
		return nil
	}
	return newFieldError("features", "value must be a string, a switch or a mapping")
}

// MarshalYAML re-encodes a placement value (used when a harnesses.d override is
// merged back onto a built-in node).
func (v FeatureValue) MarshalYAML() (any, error) {
	switch {
	case v.Switch != "" || v.Cases != nil:
		n := &yaml.Node{Kind: yaml.MappingNode}
		n.Content = append(n.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "switch"},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v.Switch},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "cases"},
		)
		cases := &yaml.Node{Kind: yaml.MappingNode}
		keys := make([]string, 0, len(v.Cases))
		for k := range v.Cases {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			cv, err := v.Cases[k].MarshalYAML()
			if err != nil {
				return nil, err
			}
			cases.Content = append(cases.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k})
			cn := &yaml.Node{}
			if err := cn.Encode(cv); err != nil {
				return nil, err
			}
			cases.Content = append(cases.Content, cn)
		}
		n.Content = append(n.Content, cases)
		return n, nil
	case v.IsStruct:
		return v.Struct, nil
	default:
		return v.Str, nil
	}
}

// MarshalJSON encodes the active value form, so harness show --json shows what
// a rule places: a literal or reference as a string, a switch as an object with
// the keys switch and cases, a nested structure as an object.
func (v FeatureValue) MarshalJSON() ([]byte, error) {
	switch {
	case v.Switch != "" || v.Cases != nil:
		return json.Marshal(struct {
			Switch string                  `json:"switch"`
			Cases  map[string]FeatureValue `json:"cases"`
		}{v.Switch, v.Cases})
	case v.IsStruct:
		if v.Struct == nil {
			return []byte("{}"), nil
		}
		return json.Marshal(v.Struct)
	default:
		return json.Marshal(v.Str)
	}
}

// paramRefRE matches a whole-string {param:<name>} reference; looseParamRefRE
// matches any string that looks like an attempt at one ({param: name} with a
// space, a missing brace), which the loader rejects instead of placing it as a
// literal.
var (
	paramRefRE      = regexp.MustCompile(`^\{param:([A-Za-z0-9_-]+)\}$`)
	looseParamRefRE = regexp.MustCompile(`^\{\s*param\b`)
)

// ParamRef parses a whole-string {param:<name>} placement reference (no spaces)
// and returns the param name, or ok=false when s is not a reference. It is the
// one parser load validation and placement-time resolution share.
func ParamRef(s string) (name string, ok bool) {
	m := paramRefRE.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// validateFeatures checks the features: block of a definition (T004): feature
// ids must exist in the catalog, param names must match the catalog, defaults
// must be in the param's domain (enum defaults inside the values), placement
// files must be JSON or TOML settings files the profile owns, gates and
// references must name declared params, a switch must cover every value of its
// param, and two rules may place the same location only as a when/when-not pair
// of one feature. It returns the offending field and a message, or two empty
// strings when valid.
func validateFeatures(d *Definition) (field, msg string) {
	const f = "features"
	ids := make([]string, 0, len(d.Features))
	for id := range d.Features {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	// placed collects the rules seen so far per file#location, across features.
	type placedRule struct {
		feature string
		index   int
		rule    FeaturePlace
	}
	placed := map[string][]placedRule{}
	for _, id := range ids {
		fm := d.Features[id]
		cat, ok := feature.ByID(id)
		if !ok {
			return f, fmt.Sprintf("feature %q is not in the catalog", id)
		}
		if len(fm.Place) == 0 {
			return f, fmt.Sprintf("feature %q declares no placement rules", id)
		}
		names := make([]string, 0, len(fm.Params))
		for name := range fm.Params {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fp := fm.Params[name]
			cp, ok := cat.Param(name)
			if !ok {
				return f, fmt.Sprintf("feature %q has no param %q", id, name)
			}
			if cp.Type != feature.TypeEnum && len(fp.Values) > 0 {
				return f, fmt.Sprintf("feature %q param %q: only enum params declare values", id, name)
			}
			if cp.Type == feature.TypeEnum && len(fp.Values) == 0 {
				return f, fmt.Sprintf("feature %q param %q: an enum param must declare its values", id, name)
			}
			if fp.Default == "" {
				continue
			}
			if err := harnessParam(cp, fp).Check(fp.Default); err != nil {
				return f, fmt.Sprintf("feature %q default: %v", id, err)
			}
		}
		for i, r := range fm.Place {
			rule := fmt.Sprintf("feature %q place rule %d", id, i+1)
			if r.File == "" || !entryPathSafe(r.File) {
				return f, fmt.Sprintf("%s: file %q must be a relative path within the profile dir", rule, r.File)
			}
			er, ok := d.RuleForFile(r.File)
			if !ok {
				return f, fmt.Sprintf("%s: file %s is not a classified settings path", rule, r.File)
			}
			if m := validateFeatureLocation(r.File, r.Location); m != "" {
				return f, fmt.Sprintf("%s: %s", rule, m)
			}
			// A JSON location is an env entry, which holds a string: a
			// structure (or a switch selecting one) is refused here instead
			// of by every sync of every profile that enables the feature.
			if FormatOf(r.File) == FormatJSON && !r.Value.stringValued() {
				return f, fmt.Sprintf("%s: the value at %s in %s must be a string (a literal, a {param:<name>} reference, or a switch whose cases are strings); an env entry cannot hold a structure", rule, r.Location, r.File)
			}
			if m := validateFeatureTarget(d, er, r.Location); m != "" {
				return f, fmt.Sprintf("%s: %s", rule, m)
			}
			if r.When != "" && r.WhenNot != "" {
				return f, fmt.Sprintf("%s: when and when-not cannot both be set", rule)
			}
			for _, g := range []struct{ what, param string }{{"when", r.When}, {"when-not", r.WhenNot}} {
				if g.param == "" {
					continue
				}
				cp, ok := cat.Param(g.param)
				if !ok {
					return f, fmt.Sprintf("%s: %s names unknown param %q", rule, g.what, g.param)
				}
				if cp.Type != feature.TypeBool {
					return f, fmt.Sprintf("%s: %s must name a bool param, not %q (%s)", rule, g.what, g.param, cp.Type)
				}
				if _, declared := fm.Params[g.param]; !declared {
					return f, fmt.Sprintf("%s: %s names param %q the mapping does not declare", rule, g.what, g.param)
				}
			}
			if m := r.Value.validate(cat, fm, rule); m != "" {
				return f, m
			}
			// FR-005: rules for one location must be mutually exclusive. Two
			// rules that could both apply would place the location twice and
			// flip it on every sync, so the profile would never stop being
			// stale.
			key := r.File + "#" + r.Location
			for _, prev := range placed[key] {
				if prev.feature != id {
					return f, fmt.Sprintf("%s: feature %q place rule %d already places %s at %s; only one feature may place a location", rule, prev.feature, prev.index, r.File, r.Location)
				}
				if !complementaryGates(prev.rule, r) {
					return f, fmt.Sprintf("%s: place rule %d already places %s at %s; two rules for one location must be a when/when-not pair on the same param", rule, prev.index, r.File, r.Location)
				}
			}
			placed[key] = append(placed[key], placedRule{feature: id, index: i + 1, rule: r})
		}
	}
	return "", ""
}

// complementaryGates reports whether two placement rules are a when/when-not
// pair on the same bool param, so exactly one of them applies.
func complementaryGates(a, b FeaturePlace) bool {
	return (a.When != "" && a.When == b.WhenNot) || (a.WhenNot != "" && a.WhenNot == b.When)
}

// harnessParam narrows a catalog param to the harness's declaration: an enum
// takes the mapping's own value list instead of the catalog's cross-harness
// union, so feature.Param.Check validates against what this harness accepts.
func harnessParam(cp feature.Param, fp FeatureParam) feature.Param {
	if cp.Type == feature.TypeEnum {
		cp.Values = fp.Values
	}
	return cp
}

// validate checks one placement value against the feature's catalog params and
// the params the mapping declares.
func (v FeatureValue) validate(cat feature.Feature, fm FeatureMapping, rule string) string {
	switch {
	case v.Switch != "" || v.Cases != nil:
		cp, ok := cat.Param(v.Switch)
		if !ok {
			return fmt.Sprintf("%s: switch names unknown param %q", rule, v.Switch)
		}
		if cp.Type != feature.TypeEnum {
			return fmt.Sprintf("%s: switch must name an enum param, not %q (%s)", rule, v.Switch, cp.Type)
		}
		fp, declared := fm.Params[v.Switch]
		if !declared {
			return fmt.Sprintf("%s: switch names param %q the mapping does not declare", rule, v.Switch)
		}
		keys := make([]string, 0, len(v.Cases))
		for k := range v.Cases {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !slices.Contains(cp.Values, k) {
				return fmt.Sprintf("%s: switch case %q is not one of the values of %s", rule, k, v.Switch)
			}
			if m := v.Cases[k].validate(cat, fm, rule); m != "" {
				return m
			}
		}
		// Every value the mapping accepts must select a case: a value without
		// one would resolve to nothing and the feature would place nothing.
		for _, val := range fp.Values {
			if _, ok := v.Cases[val]; !ok {
				return fmt.Sprintf("%s: switch on %s has no case for its value %q", rule, v.Switch, val)
			}
		}
		return ""
	case v.IsStruct:
		return validateStructValue(v.Struct, cat, fm, rule)
	default:
		return checkParamRef(v.Str, cat, fm, rule)
	}
}

// stringValued reports whether a placement value resolves to a string under
// every param value: a literal or a reference, or a switch all of whose cases
// are string-valued. A structure never is.
func (v FeatureValue) stringValued() bool {
	switch {
	case v.Switch != "" || v.Cases != nil:
		for _, c := range v.Cases {
			if !c.stringValued() {
				return false
			}
		}
		return true
	case v.IsStruct:
		return false
	}
	return true
}

// validateStructValue walks a nested structure checking every string leaf's
// param references.
func validateStructValue(m map[string]any, cat feature.Feature, fm FeatureMapping, rule string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		switch t := m[k].(type) {
		case string:
			if m := checkParamRef(t, cat, fm, rule); m != "" {
				return m
			}
		case map[string]any:
			if m := validateStructValue(t, cat, fm, rule); m != "" {
				return m
			}
		case nil:
			return fmt.Sprintf("%s: key %q is null; a placement value only sets keys", rule, k)
		}
	}
	return ""
}

// checkParamRef checks one string of a placement value: a {param:<name>}
// reference must name a catalog param the mapping declares, and a string that
// looks like a reference but does not parse is an error rather than a literal.
func checkParamRef(s string, cat feature.Feature, fm FeatureMapping, rule string) string {
	name, ok := ParamRef(s)
	if !ok {
		if looseParamRefRE.MatchString(s) {
			return fmt.Sprintf("%s: value %q is not a valid reference; write {param:<name>} without spaces", rule, s)
		}
		return ""
	}
	if _, ok := cat.Param(name); !ok {
		return fmt.Sprintf("%s: value references unknown param %q", rule, name)
	}
	if _, declared := fm.Params[name]; !declared {
		return fmt.Sprintf("%s: value references param %q the mapping does not declare", rule, name)
	}
	return ""
}

// tomlKeyRE matches a TOML bare key segment.
var tomlKeyRE = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// validateFeatureLocation checks a placement location for its file's format
// (FormatOf, the predicate the launch planner parses the file by): env.<NAME>
// with a valid variable name for JSON files, a dotted path of TOML bare keys for
// TOML files. A file of any other format cannot take feature entries.
func validateFeatureLocation(file, loc string) string {
	format := FormatOf(file)
	if format != FormatJSON && format != FormatTOML {
		return fmt.Sprintf("file %s must be a .json or .toml settings file", file)
	}
	if loc == "" || strings.Contains(loc, "#") {
		return fmt.Sprintf("location %q must be a non-empty path without #", loc)
	}
	segs := strings.Split(loc, ".")
	if format == FormatJSON {
		if len(segs) != 2 || segs[0] != "env" || !secret.ValidEnvVarName(segs[1]) {
			return fmt.Sprintf("location %q must be env.<NAME> with a valid variable name", loc)
		}
		return ""
	}
	for _, s := range segs {
		if !tomlKeyRE.MatchString(s) {
			return fmt.Sprintf("location %q must be a dotted path of TOML keys", loc)
		}
	}
	return ""
}

// validateFeatureTarget checks that a placement file is a profile-owned settings
// file (data-model: a classified settings path the profile owns at content and
// none): a settings or owned file that share levels content and none do not
// link, or a mixed file (never linked) at a top-level key declared settings or
// owned. Credentials, state, content and plugin-store files are never targets:
// sync would rewrite keys in them without an import or a backup.
func validateFeatureTarget(d *Definition, er *EntryRule, loc string) string {
	if er.Layer == LayerMixed {
		key, _, _ := strings.Cut(loc, ".")
		switch kl, declared := er.Keys[key]; {
		case !declared:
			return fmt.Sprintf("file %s is mixed and does not declare key %q; features place only into keys declared settings or owned", er.Path(), key)
		case kl != LayerSettings && kl != LayerOwned:
			return fmt.Sprintf("file %s key %q is %s; features place only into settings or owned keys", er.Path(), key, kl)
		}
		return ""
	}
	if er.Layer != LayerSettings && er.Layer != LayerOwned {
		return fmt.Sprintf("file %s is classified %s; features place only into settings or owned files", er.Path(), er.Layer)
	}
	for _, level := range []string{LevelContent, LevelNone} {
		if d.LinkedAt(er.Path(), level) {
			return fmt.Sprintf("file %s is linked to the default setup at share level %s; features place only into files the profile owns at content and none", er.Path(), level)
		}
	}
	return ""
}

// FeatureMapping returns the capability mapping of a feature, or ok=false when
// the harness does not support it.
func (d *Definition) FeatureMapping(id string) (FeatureMapping, bool) {
	fm, ok := d.Features[id]
	return fm, ok
}

// SupportedFeatures lists the catalog features the harness declares, sorted by
// id.
func (d *Definition) SupportedFeatures() []string {
	var out []string
	for id := range d.Features {
		if _, ok := feature.ByID(id); ok {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// SupportsFeature reports whether the harness declares the catalog feature.
func (d *Definition) SupportsFeature(id string) bool {
	_, ok := d.Features[id]
	return ok
}

// ResolveFeatureParams resolves a feature's stored params against the
// capability mapping: only the params the mapping declares are resolved (the
// harness supports a subset of the catalog's), values given (non-empty) are
// validated and kept, missing ones take the mapping's default, bool params
// default to off, and an enum param with neither value nor default is an error
// (FR-004). A supplied param the mapping does not declare is an error, and so
// is an unsupported feature or an invalid value; the errors name the harness,
// feature and param, and callers treat them as "place nothing".
func (d *Definition) ResolveFeatureParams(id string, params map[string]string) (map[string]string, error) {
	fm, ok := d.Features[id]
	if !ok {
		return nil, fmt.Errorf("harness %s does not support feature %q", d.Name, id)
	}
	cat, ok := feature.ByID(id)
	if !ok {
		return nil, fmt.Errorf("unknown feature %q", id)
	}
	out := make(map[string]string, len(fm.Params))
	for _, cp := range cat.Params {
		fp, supported := fm.Params[cp.Name]
		if !supported {
			continue // the mapping declares only the params this harness takes
		}
		v := params[cp.Name]
		if v == "" {
			v = fp.Default
		}
		switch {
		case v == "" && cp.Type == feature.TypeBool:
			v = feature.Off
		case v == "" && cp.Type == feature.TypeEnum:
			return nil, fmt.Errorf("harness %s: feature %q param %q has no value and no default", d.Name, id, cp.Name)
		}
		if err := harnessParam(cp, fp).Check(v); err != nil {
			return nil, fmt.Errorf("harness %s: feature %q %w", d.Name, id, err)
		}
		out[cp.Name] = v
	}
	for name := range params {
		if _, ok := cat.Param(name); !ok {
			return nil, fmt.Errorf("feature %q has no param %q", id, name)
		}
		if _, supported := fm.Params[name]; !supported {
			return nil, fmt.Errorf("harness %s: feature %q does not support param %q", d.Name, id, name)
		}
	}
	return out, nil
}

// FeatureEnvNames lists, sorted, every environment variable a feature places on
// this harness (the place rules with env. locations), record-independent, so
// mutation-time collision checks (FR-015) and drift reporting share one source.
func (d *Definition) FeatureEnvNames(id string) []string {
	var out []string
	fm, ok := d.Features[id]
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for _, r := range fm.Place {
		if name, ok := strings.CutPrefix(r.Location, "env."); ok && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// FeatureLocations lists, sorted by file then location, every location any
// feature of this harness may place (record-independent), for drift reporting.
func (d *Definition) FeatureLocations() []EntryLocation {
	var out []EntryLocation
	ids := d.SupportedFeatures()
	for _, id := range ids {
		for _, r := range d.Features[id].Place {
			out = append(out, EntryLocation{Feature: id, File: r.File, Location: r.Location})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Location < out[j].Location
	})
	return out
}

// EntryLocation names one placeable location of a feature.
type EntryLocation struct {
	Feature  string
	File     string
	Location string
}
