// Package profile defines the user-facing profile model and its on-disk store:
// one human-editable YAML file per profile (FR-006). It applies the FR-028 secret
// checks on every load so a hand-edited plaintext secret is rejected with an error
// that names the profile and field.
package profile

import (
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/rhuss/aprofile/internal/feature"
	"github.com/rhuss/aprofile/internal/secret"
)

// namePattern matches a valid profile name (FR-002).
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}[a-z0-9]$`)

// NameValid reports whether name is a valid profile name.
func NameValid(name string) bool { return namePattern.MatchString(name) }

// Profile is one account/configuration of one harness (FR-001). Identity is the
// pair (Harness, Name) (FR-002).
type Profile struct {
	Harness    string                      `yaml:"harness"`
	Name       string                      `yaml:"name"`
	Label      string                      `yaml:"label,omitempty"`
	Color      string                      `yaml:"color,omitempty"`
	Icon       string                      `yaml:"icon,omitempty"`
	Primary    bool                        `yaml:"primary,omitempty"`
	AuthKind   string                      `yaml:"auth_kind,omitempty"`
	AuthRefs   map[string]secret.Reference `yaml:"auth_refs,omitempty"`
	Model      string                      `yaml:"model,omitempty"`
	Endpoint   string                      `yaml:"endpoint,omitempty"`
	ExtraEnv   []ExtraEnvVar               `yaml:"extra_env,omitempty"`
	HerdrAgent string                      `yaml:"herdr_agent,omitempty"`
	// Share is how much of the default setup the profile uses (feature 002). A file
	// written before this feature has none; it loads as all (FR-033).
	Share Share `yaml:"share,omitempty"`
	// HookSets names the hook sets attached to the profile; ExcludeHookSets names
	// every-profile sets it opts out of (FR-025, FR-026). Both are stored sorted.
	HookSets        []string `yaml:"hook_sets,omitempty"`
	ExcludeHookSets []string `yaml:"exclude_hook_sets,omitempty"`
	// DeclinedHooks lists the default-setup hook entries this profile
	// intentionally does not carry (spec 009, FR-007), each identified by its
	// whole entry triple. A decline silences that profile's gap finding only: it
	// never blocks sync or set placement (FR-006). Stored sorted by event,
	// matcher and command, one decline per triple.
	DeclinedHooks []Decline `yaml:"declined_hooks,omitempty"`
	// HistoryGroup names the history group of the profile's harness the profile
	// belongs to (spec 003); empty means isolated. "home" is the built-in group whose
	// store is the default setup.
	HistoryGroup string `yaml:"history_group,omitempty"`
	// Yolo makes every start through the wrapper run in the harness's full bypass
	// mode, unless the chosen flavor turns it off (spec 007 FR-001).
	Yolo bool `yaml:"yolo,omitempty"`
	// Flavors are the profile's named launch variants, chosen per start with
	// APROFILE_FLAVOR (spec 007 FR-003). Stored sorted by name.
	Flavors []Flavor `yaml:"flavors,omitempty"`
	// ExportTo names the export targets the profile is marked for (spec 008,
	// FR-001), empty when it is exported nowhere. aprofile attaches no semantics
	// to a target name; it is only looked up in settings. Stored sorted, duplicates
	// collapsed, each name non-empty without whitespace or control characters.
	ExportTo []string `yaml:"export_to,omitempty"`
	// Features lists the profile's enabled features with their parameter values
	// (spec 006, FR-009), stored sorted by feature id beside ExtraEnv. Values are
	// validated at mutation time; an invalid stored value loads with a warning and
	// places nothing.
	Features []FeatureState `yaml:"features,omitempty"`

	// ShareImplicit is true when the file did not store a share level and the
	// profile was loaded as all (FR-033); show uses it for the upgrade hint.
	ShareImplicit bool `yaml:"-"`
	// LoadWarnings lists problems Load repaired instead of failing (an invalid color
	// or icon is ignored); the next save writes the repaired profile.
	LoadWarnings []string `yaml:"-"`
}

// Share is a profile's share level.
type Share string

// The three share levels (FR-006).
const (
	ShareAll     Share = "all"
	ShareContent Share = "content"
	ShareNone    Share = "none"
)

// Shares lists the levels in display order.
var Shares = []Share{ShareAll, ShareContent, ShareNone}

// Valid reports whether s is one of the three levels.
func (s Share) Valid() bool {
	return s == ShareAll || s == ShareContent || s == ShareNone
}

// ParseShare validates a level given on the command line.
func ParseShare(s string) (Share, error) {
	if !Share(s).Valid() {
		return "", fmt.Errorf("share level %q must be all, content or none", s)
	}
	return Share(s), nil
}

// ShareLevel returns the effective level: the stored one, or all for a profile
// file written before share levels existed (FR-033).
func (p *Profile) ShareLevel() Share {
	if p.Share == "" {
		return ShareAll
	}
	return p.Share
}

// normalizeLists sorts and de-duplicates the hook-set lists so the stored file is
// deterministic.
func (p *Profile) normalizeLists() {
	p.HookSets = sortedUnique(p.HookSets)
	p.ExcludeHookSets = sortedUnique(p.ExcludeHookSets)
	// The export target marker is stored the same way (spec 008, FR-001).
	p.ExportTo = sortedUnique(p.ExportTo)
	// Flavors are stored sorted by name (spec 007 data-model.md).
	sort.SliceStable(p.Flavors, func(i, j int) bool { return p.Flavors[i].Name < p.Flavors[j].Name })
	p.NormalizeFeatures()
	p.normalizeDeclines()
}

// Decline is a recorded decision that one default-setup hook entry is
// intentionally absent from one profile (spec 009, FR-007): the whole entry
// triple, stored under declined_hooks next to hook_sets and exclude_hook_sets.
// An empty matcher means the entry has none; it is serialized only when
// non-empty. One decline per triple, sorted by event, matcher, command.
type Decline struct {
	Event   string `yaml:"event"`
	Matcher string `yaml:"matcher,omitempty"`
	Command string `yaml:"command"`
}

// normalizeDeclines sorts the declines by event, matcher and command and drops
// duplicate triples, so the stored file is deterministic (spec 009, FR-007).
func (p *Profile) normalizeDeclines() {
	if len(p.DeclinedHooks) == 0 {
		p.DeclinedHooks = nil
		return
	}
	sort.SliceStable(p.DeclinedHooks, func(i, j int) bool {
		a, b := p.DeclinedHooks[i], p.DeclinedHooks[j]
		if a.Event != b.Event {
			return a.Event < b.Event
		}
		if a.Matcher != b.Matcher {
			return a.Matcher < b.Matcher
		}
		return a.Command < b.Command
	})
	out := p.DeclinedHooks[:0]
	seen := map[Decline]bool{}
	for _, d := range p.DeclinedHooks {
		if seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	p.DeclinedHooks = out
}

// NormalizeFeatures sorts the feature states by feature id and drops a
// duplicate id (keeping the first), so the stored file is deterministic (spec
// 006, data-model "Feature state"). Exported for the features command's
// mutation path.
func (p *Profile) NormalizeFeatures() {
	if len(p.Features) == 0 {
		return
	}
	sort.SliceStable(p.Features, func(i, j int) bool { return p.Features[i].Feature < p.Features[j].Feature })
	out := p.Features[:0]
	seen := map[string]bool{}
	for _, fs := range p.Features {
		if seen[fs.Feature] {
			continue
		}
		seen[fs.Feature] = true
		out = append(out, fs)
	}
	p.Features = out
}

// repairFeatures validates the stored feature states against the catalog
// (repairAppearance's pattern, spec 006): an unknown feature id, a param the
// feature does not declare, or a param value that fails its catalog type or enum
// drops the whole feature state with a LoadWarning, so the state is repaired
// instead of failing the load. Dropping the feature (not just the param)
// matters: a dropped param would let the harness's default re-supply it at
// placement time and a malformed state would still place entries. The harness's
// own capability mapping (supported features, per-harness enums) is checked
// where features are resolved (mutation and placement), not here: the profile
// store is harness-independent.
func (p *Profile) repairFeatures() {
	var out []FeatureState
	for _, fs := range p.Features {
		f, ok := feature.ByID(fs.Feature)
		if !ok {
			p.LoadWarnings = append(p.LoadWarnings, fmt.Sprintf("profile %s: unknown feature %q; it was dropped and places nothing (re-enable a feature with: aprofile features %s --enable <feature>)", p.ID(), fs.Feature, p.ID()))
			continue
		}
		drop := func(reason string) {
			p.LoadWarnings = append(p.LoadWarnings, fmt.Sprintf("profile %s: feature %q %s; it was dropped and places nothing (re-enable it with: aprofile features %s --enable %s)", p.ID(), fs.Feature, reason, p.ID(), fs.Feature))
		}
		bad := false
		// Sorted, so a file with several bad params warns in the same order on
		// every load.
		for _, name := range slices.Sorted(maps.Keys(fs.Params)) {
			v := fs.Params[name]
			fp, has := f.Param(name)
			if !has {
				drop(fmt.Sprintf("has no param %q", name))
				bad = true
				continue
			}
			if err := fp.Check(v); err != nil {
				drop(err.Error())
				bad = true
			}
		}
		if bad {
			continue
		}
		if len(fs.Params) == 0 {
			fs.Params = nil
		}
		out = append(out, fs)
	}
	if len(out) == 0 {
		out = nil
	}
	p.Features = out
	p.NormalizeFeatures()
}

func sortedUnique(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// ExtraEnvVar is one extra environment variable the wrapper sets. Value is either
// a reference (env:/file:) or a literal (FR-027, FR-028).
type ExtraEnvVar struct {
	Name    string `yaml:"name"`
	Value   string `yaml:"value"`
	Literal bool   `yaml:"literal,omitempty"`
}

// FlavorYolo returns the effective yolo of a start that chose flavor f: the
// flavor's explicit value when it sets one, else the profile's yolo (spec 008,
// research R8; the wrapper renders the same rule, spec 007 FR-007).
func (p *Profile) FlavorYolo(f Flavor) bool {
	if f.Yolo != nil {
		return *f.Yolo
	}
	return p.Yolo
}

// FlavorLabel returns the display label a launcher shows for a flavor: the
// flavor name, then the profile's display label ("deep · Work", the shape
// contracts/export-targets.md documents). The flavor comes first because a
// launcher truncates long labels, and the flavor name is the part that tells
// a profile's flavor rows apart. One definition so the export document and
// the registry entry can never drift (spec 008).
func (p *Profile) FlavorLabel(f Flavor) string {
	return f.Name + " · " + p.DisplayLabel()
}

// Flavor is a named set of overrides on top of the profile (spec 007). Every field
// that is not set falls back to the profile: the profile's model, the harness's own
// effort, the profile's yolo setting and the profile's environment (FR-004). Yolo
// has three states: nil (not set), true and an explicit false.
type Flavor struct {
	Name   string        `yaml:"name"`
	Model  string        `yaml:"model,omitempty"`
	Effort string        `yaml:"effort,omitempty"`
	Yolo   *bool         `yaml:"yolo,omitempty"`
	Env    []ExtraEnvVar `yaml:"env,omitempty"`
}

// FlavorContractVars are the environment names of the flavor contract: the
// selection variable the wrapper consumes, the applied flavor's name and its
// variables (spec 007 FR-009, FR-012). Only the wrapper sets them.
var FlavorContractVars = []string{"APROFILE_FLAVOR", "APROFILE_ACTIVE_FLAVOR", "APROFILE_FLAVOR_VARS"}

// WrapperTempPrefix marks the wrapper's own shell temporaries (the flavor selection,
// the effective yolo, the env: capture). A profile or flavor variable with this
// prefix would be set by the wrapper's launch section and change what the wrapper
// does, for example override the flavor selection (spec 007, review R-20).
const WrapperTempPrefix = "_aprofile_"

// ReservedVarReason returns why a profile variable may not use name, or "" when it
// may: a flavor contract name (FR-009, FR-012) or a wrapper temporary. The message
// completes "extra env NAME ...".
func ReservedVarReason(name string) string {
	switch {
	case slices.Contains(FlavorContractVars, name):
		return "is reserved for the flavor contract"
	case strings.HasPrefix(name, WrapperTempPrefix):
		return "is reserved: " + WrapperTempPrefix + " names are the wrapper's own temporaries"
	}
	return ""
}

// ReservedFlavor is the flavor name that selects no flavor: an account's own
// launch (spec 007 FR-005, FR-007).
const ReservedFlavor = "default"

// FlavorNameValid reports whether name may name a flavor: the profile name rule,
// and not the reserved name default (FR-005).
func FlavorNameValid(name string) bool { return NameValid(name) && name != ReservedFlavor }

// SetCount returns how many settings the flavor sets: model, effort and yolo count
// one each, every variable counts one.
func (f *Flavor) SetCount() int {
	n := len(f.Env)
	if f.Model != "" {
		n++
	}
	if f.Effort != "" {
		n++
	}
	if f.Yolo != nil {
		n++
	}
	return n
}

// Flavor returns the profile's flavor with the given name.
func (p *Profile) Flavor(name string) (*Flavor, bool) {
	for i := range p.Flavors {
		if p.Flavors[i].Name == name {
			return &p.Flavors[i], true
		}
	}
	return nil, false
}

// FlavorNames returns the names of the profile's flavors, sorted.
func (p *Profile) FlavorNames() []string {
	names := make([]string, len(p.Flavors))
	for i, f := range p.Flavors {
		names[i] = f.Name
	}
	sort.Strings(names)
	return names
}

// validateFlavors applies the definition-independent flavor rules (spec 007
// FR-003, FR-005): the name rule, default reserved, unique names, at least one
// setting, a model and an effort without control characters, and the extra_env
// rules for every variable. Rules that need the harness definition are
// fit checks in the wrapper package.
func (p *Profile) validateFlavors() error {
	seen := map[string]bool{}
	for _, f := range p.Flavors {
		if !FlavorNameValid(f.Name) {
			return fmt.Errorf("profile %s: flavor name %q must match ^[a-z][a-z0-9-]{0,62}[a-z0-9]$ and not be default", p.ID(), f.Name)
		}
		if seen[f.Name] {
			return fmt.Errorf("profile %s: flavor %q is defined twice", p.ID(), f.Name)
		}
		seen[f.Name] = true
		if f.SetCount() == 0 {
			return fmt.Errorf("profile %s: flavor %q must set at least one of model, effort, yolo, env", p.ID(), f.Name)
		}
		if hasControl(f.Model) {
			return fmt.Errorf("profile %s: flavor %q: model must not contain control characters", p.ID(), f.Name)
		}
		// An effort is passed as a launch argument, some harnesses take it as a TOML
		// string; whether the harness accepts the value is a fit check (FR-014).
		if hasControl(f.Effort) {
			return fmt.Errorf("profile %s: flavor %q: effort must not contain control characters", p.ID(), f.Name)
		}
		names := map[string]bool{}
		for _, e := range f.Env {
			if err := validateExtraEnv(e); err != nil {
				return fmt.Errorf("profile %s: flavor %q: %w", p.ID(), f.Name, err)
			}
			if names[e.Name] {
				return fmt.Errorf("profile %s: flavor %q: env %q is listed twice", p.ID(), f.Name, e.Name)
			}
			names[e.Name] = true
		}
	}
	return nil
}

// hasControl reports whether s holds a control character. A model is passed to
// some harnesses as a TOML string argument (spec 004 FR-016); a control character
// cannot be one, and no model name has one.
func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// validateExtraEnv applies the FR-028 rules to one variable: a safe shell name;
// references pass through after parsing; literals get the prefix check always and
// the length check unless marked literal.
func validateExtraEnv(e ExtraEnvVar) error {
	// The name becomes an assignment target / export / unset in the generated
	// wrapper; a name with shell metacharacters would inject code, so validate it
	// on every load, not just on the CLI path (FR-028b).
	if !secret.ValidEnvVarName(e.Name) {
		return fmt.Errorf("env name %q must match [A-Za-z_][A-Za-z0-9_]*", e.Name)
	}
	if !secret.IsReference(e.Value) {
		if err := secret.ValidateValue(e.Value, e.Literal); err != nil {
			return fmt.Errorf("env %q: %w", e.Name, err)
		}
		return nil
	}
	if _, err := secret.ParseReference(e.Value); err != nil {
		return fmt.Errorf("env %q: %w", e.Name, err)
	}
	return nil
}

// FeatureState is one enabled feature of a profile (spec 006, data-model
// "Feature state"): a catalog id and its parameter values as strings, validated
// at mutation time against the catalog and the harness's capability mapping.
type FeatureState struct {
	Feature string            `yaml:"feature"`
	Params  map[string]string `yaml:"params,omitempty"`
}

// SameStored reports whether p and other are the same stored profile: every
// field but LoadWarnings, which lists what a load repaired and is never saved. A
// command that reads a profile again to check that no other command saved it
// meanwhile compares with it, so a difference in the warnings alone is not
// taken for a change.
func (p *Profile) SameStored(other *Profile) bool {
	if p == nil || other == nil {
		return p == other
	}
	a, b := *p, *other
	a.LoadWarnings, b.LoadWarnings = nil, nil
	return reflect.DeepEqual(a, b)
}

// ID returns the canonical "<harness>/<name>" identifier used in messages.
func (p *Profile) ID() string { return p.Harness + "/" + p.Name }

// DisplayLabel returns Label, falling back to Name.
func (p *Profile) DisplayLabel() string {
	if p.Label != "" {
		return p.Label
	}
	return p.Name
}

// Validate checks the profile's static invariants and applies the FR-028 secret
// checks. It is called on every load and before every save, so a plaintext secret
// never reaches a generated artifact. Errors name the profile and field.
func (p *Profile) Validate() error {
	if !NameValid(p.Name) {
		return fmt.Errorf("profile %s: name must match ^[a-z][a-z0-9-]{0,62}[a-z0-9]$", p.ID())
	}
	if p.Harness == "" {
		return fmt.Errorf("profile %s: harness is required", p.ID())
	}
	// FR-001 appearance checks run here so load, save and import all apply them.
	if err := ValidateColor(p.Color); err != nil {
		return fmt.Errorf("profile %s: %w", p.ID(), err)
	}
	if err := ValidateIcon(p.Icon); err != nil {
		return fmt.Errorf("profile %s: %w", p.ID(), err)
	}
	if hasControl(p.Model) {
		return fmt.Errorf("profile %s: model must not contain control characters", p.ID())
	}
	if p.Share != "" && !p.Share.Valid() {
		return fmt.Errorf("profile %s: share level %q must be all, content or none", p.ID(), p.Share)
	}
	if p.HistoryGroup != "" && !NameValid(p.HistoryGroup) {
		return fmt.Errorf("profile %s: history group name %q must match ^[a-z][a-z0-9-]{0,62}[a-z0-9]$", p.ID(), p.HistoryGroup)
	}
	for _, list := range [][]string{p.HookSets, p.ExcludeHookSets} {
		for _, n := range list {
			if !NameValid(n) {
				return fmt.Errorf("profile %s: hook set name %q must match ^[a-z][a-z0-9-]{0,62}[a-z0-9]$", p.ID(), n)
			}
		}
	}
	// Spec 009 FR-007: a decline identifies a whole entry triple, so its event
	// and command are required; the matcher may be empty (no matcher).
	for _, d := range p.DeclinedHooks {
		if d.Event == "" {
			return fmt.Errorf("profile %s: declined hook %q needs an event", p.ID(), d.Command)
		}
		if d.Command == "" {
			return fmt.Errorf("profile %s: declined hook %q needs a command", p.ID(), d.Event)
		}
	}
	// Spec 008 FR-001: a target name is any non-empty string without whitespace
	// or control characters, ASCII or Unicode (names reach aprofile's own
	// terminal output, so a name must not carry escape sequences, and the rule
	// is not spelled in ASCII alone). aprofile interprets nothing beyond that.
	for _, n := range p.ExportTo {
		if n == "" || strings.ContainsFunc(n, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
			return fmt.Errorf("profile %s: export target name %q must be non-empty without whitespace or control characters", p.ID(), n)
		}
	}
	// Auth references accept only env:/file: (already enforced by Reference's
	// UnmarshalYAML on load; re-check here for programmatically built profiles).
	for v, ref := range p.AuthRefs {
		// The variable name is interpolated into the wrapper as an unset/assignment
		// target, so it must be a safe shell identifier (FR-028b).
		if !secret.ValidEnvVarName(v) {
			return fmt.Errorf("profile %s: auth variable name %q must match [A-Za-z_][A-Za-z0-9_]*", p.ID(), v)
		}
		if ref.Raw == "" {
			return fmt.Errorf("profile %s: auth variable %q has an empty reference", p.ID(), v)
		}
		if _, err := secret.ParseReference(ref.Raw); err != nil {
			return fmt.Errorf("profile %s: auth variable %q: %w", p.ID(), v, err)
		}
	}
	// Extra env: references pass through; literals get the FR-028 checks (prefix
	// always; length unless marked literal).
	for _, e := range p.ExtraEnv {
		if err := validateExtraEnv(e); err != nil {
			return fmt.Errorf("profile %s: extra %w", p.ID(), err)
		}
		// Spec 007 FR-009, FR-012: the flavor contract names and the wrapper's
		// temporaries belong to the wrapper; a profile variable of such a name would
		// pass APROFILE_FLAVOR on, publish a flavor that does not apply, or override
		// the flavor selection.
		if why := ReservedVarReason(e.Name); why != "" {
			return fmt.Errorf("profile %s: extra env %q %s", p.ID(), e.Name, why)
		}
	}
	return p.validateFlavors()
}
