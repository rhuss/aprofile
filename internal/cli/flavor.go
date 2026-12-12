package cli

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/secret"
	"github.com/rhuss/aprofile/internal/tui"
	"github.com/rhuss/aprofile/internal/wrapper"
)

// Spec 007: aprofile flavor manages a profile's flavors, named launch variants chosen
// per start with APROFILE_FLAVOR. The commands change only the profile; only sync
// writes wrappers (spec 001 FR-006b), so each says to run it.

const flavorHelp = `A flavor is a named set of overrides on top of a profile: a model, an effort,
yolo (on or explicitly off) and environment variables. Every field a flavor does not
set falls back to the profile. Choose a flavor when starting the profile's wrapper:

  APROFILE_FLAVOR=deep claude-work

An unset or empty APROFILE_FLAVOR, or the name default, starts the profile without
flavor overrides. An unknown name stops the start with exit status 2. The wrapper
applies flavors, so run aprofile sync after every flavor change.`

func newFlavorCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "flavor",
		Short: "Manage a profile's flavors (named launch variants chosen with APROFILE_FLAVOR)",
		Long:  flavorHelp,
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newFlavorAddCmd(), newFlavorEditCmd(), newFlavorRemoveCmd(), newFlavorListCmd())
	return cmd
}

// flavorFlags are the value flags of flavor add and edit.
type flavorFlags struct {
	model      string
	effort     string
	yolo       bool
	noYolo     bool
	env        []string
	envLiteral []string
}

func (f *flavorFlags) bind(cmd *cobra.Command) {
	fl := cmd.Flags()
	fl.StringVar(&f.model, "model", "", "model the flavor starts with (passed as the harness's model option)")
	fl.StringVar(&f.effort, "effort", "", "effort the flavor starts with (one of the harness's effort values)")
	fl.StringArrayVar(&f.env, "env", nil, "flavor variable NAME=ref|value (repeatable)")
	fl.StringArrayVar(&f.envLiteral, "env-literal", nil, "flavor variable NAME=VALUE stored as a literal (repeatable)")
	fl.BoolVar(&f.yolo, "yolo", false, "start the flavor in the harness's full bypass mode (no permission prompts)")
	fl.BoolVar(&f.noYolo, "no-yolo", false, "start the flavor without yolo, even when the profile has yolo on")
	cmd.MarkFlagsMutuallyExclusive("yolo", "no-yolo")
}

// yoloValue returns the flavor yolo the flags set: nil when neither flag is given.
func (f *flavorFlags) yoloValue() *bool {
	switch {
	case f.yolo:
		v := true
		return &v
	case f.noYolo:
		v := false
		return &v
	}
	return nil
}

func newFlavorAddCmd() *cobra.Command {
	f := &flavorFlags{}
	cmd := &cobra.Command{
		Use:   "add <harness>/<name> <flavor>",
		Short: "Add a flavor to a profile (does not write wrappers; run sync after)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFlavorAdd(cmd, args[0], args[1], f)
		},
	}
	f.bind(cmd)
	return cmd
}

// loadFlavorProfile loads the profile of a flavor command. flavor list and flavor
// remove need nothing else, so they work when the harness definition is gone.
func loadFlavorProfile(a *app, ref string) (*profile.Profile, error) {
	h, n, err := parseProfileRef(ref)
	if err != nil {
		return nil, err
	}
	return a.store.Load(h, n)
}

// flavorDefinition returns the profile's harness definition, which flavor add, edit
// and the TUI form need to check settings against (FR-014, FR-015).
func flavorDefinition(a *app, p *profile.Profile) (*harness.Definition, error) {
	def, ok := a.set.Get(p.Harness)
	if !ok {
		return nil, fmt.Errorf("unknown harness %q (run: aprofile harness list)", p.Harness)
	}
	return def, nil
}

// loadForFlavor loads the profile and its harness definition for flavor add and
// flavor edit.
func loadForFlavor(a *app, ref string) (*profile.Profile, *harness.Definition, error) {
	p, err := loadFlavorProfile(a, ref)
	if err != nil {
		return nil, nil, err
	}
	def, err := flavorDefinition(a, p)
	if err != nil {
		return nil, nil, err
	}
	return p, def, nil
}

func runFlavorAdd(cmd *cobra.Command, ref, name string, ff *flavorFlags) error {
	if err := refuseFlavorFlagValues(cmd, false); err != nil {
		return err
	}
	a, err := newApp(cmd)
	if err != nil {
		return err
	}
	p, def, err := loadForFlavor(a, ref)
	if err != nil {
		return err
	}
	if !profile.FlavorNameValid(name) {
		return flavorNameError(name)
	}
	if _, exists := p.Flavor(name); exists {
		return fmt.Errorf("profile %s already has flavor %s", p.ID(), name)
	}
	f := profile.Flavor{Name: name, Model: ff.model, Effort: ff.effort, Yolo: ff.yoloValue()}
	if err := applyFlavorEnv(&f, ff); err != nil {
		return err
	}
	if err := validateFlavor(p, def, f); err != nil {
		return err
	}
	p.Flavors = append(p.Flavors, f)
	if err := a.store.Save(p); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "added flavor %s to %s (run: aprofile sync)\n", name, p.ID())
	return nil
}

// refuseFlavorFlagValues refuses flag values that would change a flavor without
// saying so: --yolo=false or --no-yolo=false, and an empty --model or --effort.
// Falling back to the profile goes through flavor edit's --unset (FR-017).
func refuseFlavorFlagValues(cmd *cobra.Command, edit bool) error {
	if err := refuseYoloValue(cmd); err != nil {
		return err
	}
	for _, n := range []string{"model", "effort"} {
		if fl := cmd.Flags().Lookup(n); fl != nil && fl.Changed && fl.Value.String() == "" {
			if edit {
				return fmt.Errorf("--%s needs a value; to fall back to the profile, use --unset %s", n, n)
			}
			return fmt.Errorf("--%s needs a value", n)
		}
	}
	return nil
}

func flavorNameError(name string) error {
	return fmt.Errorf("flavor name %s must match ^[a-z][a-z0-9-]{0,62}[a-z0-9]$ and not be default", name)
}

// applyFlavorEnv parses --env and --env-literal into the flavor's variables with the
// rules of a profile's --env (FR-028): a reference passes after parsing, a value gets
// the secret checks; a repeated NAME is stored once, the last value wins.
func applyFlavorEnv(f *profile.Flavor, ff *flavorFlags) error {
	for _, kv := range ff.env {
		e, err := parseFlavorEnv(kv, false)
		if err != nil {
			return err
		}
		f.Env = upsertFlavorEnv(f.Env, e)
	}
	for _, kv := range ff.envLiteral {
		e, err := parseFlavorEnv(kv, true)
		if err != nil {
			return err
		}
		f.Env = upsertFlavorEnv(f.Env, e)
	}
	return nil
}

// parseFlavorEnv parses one NAME=value like --env (literal false: a reference is
// parsed, any other value gets the secret checks) or --env-literal (literal true:
// the length check is skipped).
func parseFlavorEnv(kv string, literal bool) (profile.ExtraEnvVar, error) {
	name, val, err := splitEnv(kv)
	if err != nil {
		return profile.ExtraEnvVar{}, err
	}
	if literal {
		if err := secret.ValidateValue(val, true); err != nil {
			return profile.ExtraEnvVar{}, fmt.Errorf("--env-literal %s: %w", name, err)
		}
		return profile.ExtraEnvVar{Name: name, Value: val, Literal: true}, nil
	}
	if !secret.IsReference(val) {
		if err := secret.ValidateValue(val, false); err != nil {
			return profile.ExtraEnvVar{}, fmt.Errorf("--env %s: %w", name, err)
		}
	} else if _, err := secret.ParseReference(val); err != nil {
		return profile.ExtraEnvVar{}, fmt.Errorf("--env %s: %w", name, err)
	}
	return profile.ExtraEnvVar{Name: name, Value: val}, nil
}

// validateFlavor checks a flavor for the profile p before it is stored, with the
// messages of contracts/cli.md: the name rule, at least one setting, the settings the
// harness definition can take (model, effort and its values, yolo), variable names
// the wrapper manages, and then the profile's own validation with the flavor in
// place. The CLI and the TUI use it, so both refuse the same values.
func validateFlavor(p *profile.Profile, def *harness.Definition, f profile.Flavor) error {
	if !profile.FlavorNameValid(f.Name) {
		return flavorNameError(f.Name)
	}
	if f.SetCount() == 0 {
		return fmt.Errorf("flavor %s must set at least one of --model, --effort, --yolo/--no-yolo, --env", f.Name)
	}
	if err := validateFlavorSettings(p, def, f); err != nil {
		return err
	}
	return validateWithFlavor(p, f)
}

// validateFlavorSettings refuses, with the messages of contracts/cli.md, the first
// setting of f the harness definition does not accept (FR-014, FR-015, FR-003). The
// rules are wrapper.FlavorProblems, which sync, doctor and the wrapper use too. flavor
// edit passes only the settings it changes, so a stored setting the definition no
// longer accepts never blocks an unrelated edit (sync and doctor report it).
func validateFlavorSettings(p *profile.Profile, def *harness.Definition, f profile.Flavor) error {
	problems := wrapper.FlavorProblems(p, def, f)
	if len(problems) == 0 {
		return nil
	}
	fp := problems[0]
	switch {
	case fp.Kind == "model":
		return fmt.Errorf("harness %s has no flavor model option; --model is not supported for it", def.Name)
	case fp.Kind == "effort" && fp.NoOption:
		return fmt.Errorf("harness %s has no effort option; --effort is not supported for it", def.Name)
	case fp.Kind == "effort":
		return fmt.Errorf("effort %s is not accepted by %s; accepted: %s", fp.Value, def.Name, strings.Join(def.EffortValues, ", "))
	case fp.Kind == "yolo":
		flag := "--yolo"
		if f.Yolo != nil && !*f.Yolo {
			flag = "--no-yolo"
		}
		return fmt.Errorf("harness %s has no yolo option; %s is not supported for it", def.Name, flag)
	default:
		return fmt.Errorf("variable %s is managed by aprofile for this profile (%s); a flavor cannot set it", fp.Name, fp.Why)
	}
}

// validateWithFlavor runs the profile's own validation with f added or replacing
// the flavor of the same name, without changing p.
func validateWithFlavor(p *profile.Profile, f profile.Flavor) error {
	trial := *p
	trial.Flavors = withFlavor(p.Flavors, f)
	return trial.Validate()
}

// withFlavor returns a new list with f replacing the flavor of the same name, or
// appended.
func withFlavor(flavors []profile.Flavor, f profile.Flavor) []profile.Flavor {
	out := make([]profile.Flavor, 0, len(flavors)+1)
	replaced := false
	for _, g := range flavors {
		if g.Name == f.Name {
			out = append(out, f)
			replaced = true
			continue
		}
		out = append(out, g)
	}
	if !replaced {
		out = append(out, f)
	}
	return out
}

// --- flavor edit ---

// flavorEditFlags are flavor edit's extra flags.
type flavorEditFlags struct {
	unset    []string
	unsetEnv []string
}

func newFlavorEditCmd() *cobra.Command {
	f := &flavorFlags{}
	e := &flavorEditFlags{}
	cmd := &cobra.Command{
		Use:   "edit <harness>/<name> <flavor>",
		Short: "Change a flavor's settings (does not write wrappers; run sync after)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFlavorEdit(cmd, args[0], args[1], f, e)
		},
	}
	f.bind(cmd)
	cmd.Flags().StringArrayVar(&e.unset, "unset", nil, "let a setting fall back to the profile: model, effort or yolo (repeatable)")
	cmd.Flags().StringArrayVar(&e.unsetEnv, "unset-env", nil, "remove one of the flavor's variables (repeatable)")
	return cmd
}

// flavorEditFlagNames are the flags a flavor edit can change.
var flavorEditFlagNames = []string{"model", "effort", "yolo", "no-yolo", "env", "env-literal", "unset", "unset-env"}

func runFlavorEdit(cmd *cobra.Command, ref, name string, ff *flavorFlags, ef *flavorEditFlags) error {
	if err := refuseFlavorFlagValues(cmd, true); err != nil {
		return err
	}
	a, err := newApp(cmd)
	if err != nil {
		return err
	}
	p, def, err := loadForFlavor(a, ref)
	if err != nil {
		return err
	}
	cur, ok := p.Flavor(name)
	if !ok {
		return fmt.Errorf("profile %s has no flavor %s", p.ID(), name)
	}
	changed := cmd.Flags().Changed
	anyChange := false
	for _, n := range flavorEditFlagNames {
		anyChange = anyChange || changed(n)
	}
	if !anyChange {
		return fmt.Errorf("flavor edit %s %s: nothing to change; pass at least one of --%s", p.ID(), name, strings.Join(flavorEditFlagNames, ", --"))
	}

	// The settings this edit sets, checked against the definition on their own.
	delta := profile.Flavor{Name: name, Yolo: ff.yoloValue()}
	if changed("model") {
		delta.Model = ff.model
	}
	if changed("effort") {
		delta.Effort = ff.effort
	}
	if err := applyFlavorEnv(&delta, ff); err != nil {
		return err
	}

	unset := map[string]bool{}
	for _, u := range ef.unset {
		switch u {
		case "model", "effort", "yolo":
			unset[u] = true
		default:
			return fmt.Errorf("--unset %s: must be model, effort or yolo", u)
		}
	}
	setFlag := map[string]string{}
	if changed("model") {
		setFlag["model"] = "--model"
	}
	if changed("effort") {
		setFlag["effort"] = "--effort"
	}
	if ff.yolo {
		setFlag["yolo"] = "--yolo"
	} else if ff.noYolo {
		setFlag["yolo"] = "--no-yolo"
	}
	for _, field := range []string{"model", "effort", "yolo"} {
		if unset[field] && setFlag[field] != "" {
			return fmt.Errorf("flavor %s: %s and --unset %s together", name, setFlag[field], field)
		}
	}
	for _, v := range ef.unsetEnv {
		for _, e := range delta.Env {
			if e.Name == v {
				return fmt.Errorf("flavor %s: --env %s and --unset-env %s together", name, v, v)
			}
		}
	}
	for _, field := range []string{"model", "effort", "yolo"} {
		if unset[field] && !flavorSets(cur, field) {
			return fmt.Errorf("flavor %s does not set %s", name, field)
		}
	}
	for _, v := range ef.unsetEnv {
		if !hasEnv(cur.Env, v) {
			return fmt.Errorf("flavor %s does not set %s", name, v)
		}
	}
	if err := validateFlavorSettings(p, def, delta); err != nil {
		return err
	}

	g := profile.Flavor{Name: name, Model: cur.Model, Effort: cur.Effort, Yolo: cur.Yolo, Env: append([]profile.ExtraEnvVar(nil), cur.Env...)}
	if changed("model") {
		g.Model = ff.model
	}
	if changed("effort") {
		g.Effort = ff.effort
	}
	if delta.Yolo != nil {
		g.Yolo = delta.Yolo
	}
	if unset["model"] {
		g.Model = ""
	}
	if unset["effort"] {
		g.Effort = ""
	}
	if unset["yolo"] {
		g.Yolo = nil
	}
	for _, e := range delta.Env {
		g.Env = upsertFlavorEnv(g.Env, e)
	}
	for _, v := range ef.unsetEnv {
		g.Env = removeEnv(g.Env, v)
	}
	if g.SetCount() == 0 {
		return fmt.Errorf("flavor %s must set at least one of --model, --effort, --yolo/--no-yolo, --env (use: aprofile flavor remove %s %s)", name, p.ID(), name)
	}
	if err := validateWithFlavor(p, g); err != nil {
		return err
	}
	p.Flavors = withFlavor(p.Flavors, g)
	if err := a.store.Save(p); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "updated flavor %s of %s (run: aprofile sync)\n", name, p.ID())
	return nil
}

// flavorSets reports whether f sets the field model, effort or yolo.
func flavorSets(f *profile.Flavor, field string) bool {
	switch field {
	case "model":
		return f.Model != ""
	case "effort":
		return f.Effort != ""
	case "yolo":
		return f.Yolo != nil
	}
	return false
}

func hasEnv(env []profile.ExtraEnvVar, name string) bool {
	for _, e := range env {
		if e.Name == name {
			return true
		}
	}
	return false
}

// upsertFlavorEnv replaces the variable of the same name, or appends it.
func upsertFlavorEnv(env []profile.ExtraEnvVar, v profile.ExtraEnvVar) []profile.ExtraEnvVar {
	for i := range env {
		if env[i].Name == v.Name {
			env[i] = v
			return env
		}
	}
	return append(env, v)
}

func removeEnv(env []profile.ExtraEnvVar, name string) []profile.ExtraEnvVar {
	out := env[:0:0]
	for _, e := range env {
		if e.Name != name {
			out = append(out, e)
		}
	}
	return out
}

// --- flavor remove ---

func newFlavorRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <harness>/<name> <flavor>",
		Short: "Remove a flavor from a profile (does not write wrappers; run sync after)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFlavorRemove(cmd, args[0], args[1])
		},
	}
}

func runFlavorRemove(cmd *cobra.Command, ref, name string) error {
	a, err := newApp(cmd)
	if err != nil {
		return err
	}
	p, err := loadFlavorProfile(a, ref)
	if err != nil {
		return err
	}
	return removeFlavor(a, p, name)
}

// removeFlavor deletes a flavor from the profile and saves it (flavor remove and
// the TUI). Only sync updates the wrapper.
func removeFlavor(a *app, p *profile.Profile, name string) error {
	if _, ok := p.Flavor(name); !ok {
		return fmt.Errorf("profile %s has no flavor %s", p.ID(), name)
	}
	var keep []profile.Flavor
	for _, f := range p.Flavors {
		if f.Name != name {
			keep = append(keep, f)
		}
	}
	p.Flavors = keep
	if err := a.store.Save(p); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "removed flavor %s from %s (run: aprofile sync)\n", name, p.ID())
	return nil
}

// --- flavor list ---

// flavorJSON is one flavor in flavor list --json and show --json (contracts/cli.md).
// yolo is true, false or null (not set); env uses the extra_env shape of show --json,
// literal values withheld.
type flavorJSON struct {
	Name   string         `json:"name"`
	Model  string         `json:"model,omitempty"`
	Effort string         `json:"effort,omitempty"`
	Yolo   *bool          `json:"yolo"`
	Env    []extraEnvJSON `json:"env"`
}

type flavorListJSON struct {
	FormatVersion int          `json:"format_version"`
	Profile       string       `json:"profile"`
	Flavors       []flavorJSON `json:"flavors"`
}

// flavorsToJSON describes a profile's flavors for --json, sorted by name.
func flavorsToJSON(p *profile.Profile) []flavorJSON {
	out := []flavorJSON{}
	for _, f := range sortedFlavors(p) {
		fj := flavorJSON{Name: f.Name, Model: f.Model, Effort: f.Effort, Yolo: f.Yolo, Env: []extraEnvJSON{}}
		for _, e := range f.Env {
			fj.Env = append(fj.Env, toExtraEnvJSON(e))
		}
		out = append(out, fj)
	}
	return out
}

// sortedFlavors returns the profile's flavors sorted by name.
func sortedFlavors(p *profile.Profile) []profile.Flavor {
	out := append([]profile.Flavor(nil), p.Flavors...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// describeFlavor lists only the settings a flavor sets, for people: "model opus,
// effort high, yolo off, env A, B".
func describeFlavor(f profile.Flavor) string {
	var parts []string
	if f.Model != "" {
		parts = append(parts, "model "+f.Model)
	}
	if f.Effort != "" {
		parts = append(parts, "effort "+f.Effort)
	}
	if f.Yolo != nil {
		if *f.Yolo {
			parts = append(parts, "yolo on")
		} else {
			parts = append(parts, "yolo off")
		}
	}
	if len(f.Env) > 0 {
		names := make([]string, len(f.Env))
		for i, e := range f.Env {
			names[i] = e.Name
		}
		parts = append(parts, "env "+strings.Join(names, ", "))
	}
	return strings.Join(parts, ", ")
}

func newFlavorListCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list <harness>/<name>",
		Short: "List a profile's flavors with the settings each one sets",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFlavorList(cmd, args[0], asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit machine-readable JSON")
	return cmd
}

func runFlavorList(cmd *cobra.Command, ref string, asJSON bool) error {
	a, err := newApp(cmd)
	if err != nil {
		return err
	}
	p, err := loadFlavorProfile(a, ref)
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(a.out, flavorListJSON{FormatVersion: schemaVersion, Profile: p.ID(), Flavors: flavorsToJSON(p)})
	}
	flavors := sortedFlavors(p)
	if len(flavors) == 0 {
		fmt.Fprintf(a.out, "profile %s has no flavors (add one with: aprofile flavor add %s <flavor> ...)\n", p.ID(), p.ID())
		return nil
	}
	width := 0
	for _, f := range flavors {
		width = max(width, len(f.Name))
	}
	for _, f := range flavors {
		fmt.Fprintf(a.out, "%-*s  %s\n", width, f.Name, describeFlavor(f))
	}
	return nil
}

// --- the TUI flavor form (spec 007 FR-022) ---

// flavorFormConfig derives the flavor form from the harness definition (Principle
// I) and, for an edit, pre-fills it with the stored flavor f. Its validation builds
// the flavor through the same path as flavor add, so the form refuses what the
// command refuses, with the same message.
func flavorFormConfig(p *profile.Profile, def *harness.Definition, f *profile.Flavor) tui.FlavorFormConfig {
	cfg := tui.FlavorFormConfig{HasModel: def.CarriesFlavorModel(), HasYolo: def.CarriesYolo()}
	if def.CarriesEffort() {
		cfg.EffortValues = def.EffortValues
		// A stored effort the definition no longer lists stays a choice, so the
		// form neither drops it silently nor refuses an unrelated change.
		if f != nil && f.Effort != "" && !def.AcceptsEffort(f.Effort) {
			cfg.EffortValues = append(append([]string(nil), def.EffortValues...), f.Effort)
		}
	}
	if f != nil {
		cfg.Editing = f.Name
		cfg.Values = flavorToValues(*f)
		cfg.KeptEnv = keptFormEnv(*f)
		cfg.KeptEnvRemove = fmt.Sprintf("aprofile flavor edit %s %s --unset-env NAME", p.ID(), f.Name)
	}
	editing := cfg.Editing
	cfg.Validate = func(v tui.FlavorValues) error {
		_, err := flavorFromValues(p, def, v, editing)
		return err
	}
	return cfg
}

// flavorToValues writes a stored flavor into the form's fields; a variable marked
// literal gets the "literal " prefix, so saving the unchanged form keeps it.
func flavorToValues(f profile.Flavor) tui.FlavorValues {
	v := tui.FlavorValues{Name: f.Name, Model: f.Model, Effort: f.Effort}
	if f.Yolo != nil {
		v.Yolo = tui.YoloOff
		if *f.Yolo {
			v.Yolo = tui.YoloOn
		}
	}
	var lines []string
	for _, e := range f.Env {
		if formRoundTrips(e) {
			lines = append(lines, envFormLine(e))
		}
	}
	if len(lines) > 0 {
		v.Env = strings.Join(lines, "\n") + "\n"
	}
	return v
}

// envFormLine renders a variable as one line of the form's variables field.
func envFormLine(e profile.ExtraEnvVar) string {
	line := e.Name + "=" + e.Value
	if e.Literal {
		line = "literal " + line
	}
	return line
}

// formRoundTrips reports whether a stored variable survives the form's text field
// unchanged: a value with a control character (tab, line break, escape), invalid
// UTF-8 or trailing whitespace does not, because the field rewrites such characters
// and a line's trailing whitespace is easy to lose. The edit form keeps those
// variables as stored and lists them by name.
func formRoundTrips(e profile.ExtraEnvVar) bool {
	if strings.TrimRightFunc(e.Value, unicode.IsSpace) != e.Value {
		return false
	}
	// The field also drops invalid UTF-8 and the replacement character.
	if !utf8.ValidString(e.Value) || strings.ContainsRune(e.Value, utf8.RuneError) {
		return false
	}
	return !strings.ContainsFunc(e.Value, unicode.IsControl)
}

// keptFormEnv names the variables of f the edit form keeps as stored (formRoundTrips).
func keptFormEnv(f profile.Flavor) []string {
	var names []string
	for _, e := range f.Env {
		if !formRoundTrips(e) {
			names = append(names, e.Name)
		}
	}
	return names
}

// parseFormEnv parses the variables field: one NAME=value per line, as --env takes
// it, or --env-literal with the "literal " prefix; a repeated NAME keeps the last.
func parseFormEnv(text string) ([]profile.ExtraEnvVar, error) {
	var env []profile.ExtraEnvVar
	for _, line := range strings.Split(text, "\n") {
		// Only the syntax before the value is trimmed: a value keeps its trailing
		// whitespace, as with --env and --env-literal.
		line = strings.TrimLeftFunc(line, unicode.IsSpace)
		if strings.TrimSpace(line) == "" {
			continue
		}
		kv, literal := strings.CutPrefix(line, "literal ")
		e, err := parseFlavorEnv(strings.TrimLeftFunc(kv, unicode.IsSpace), literal)
		if err != nil {
			return nil, err
		}
		env = upsertFlavorEnv(env, e)
	}
	return env, nil
}

// mergeFormEnv combines an edited flavor's stored variables with the form's lines,
// in stored order: a variable the form kept as stored (keptFormEnv) stays unless a
// line sets the same name, a shown variable takes its line's value or is dropped
// when its line was deleted, and new names follow in the order of their lines.
func mergeFormEnv(stored, lines []profile.ExtraEnvVar) []profile.ExtraEnvVar {
	byName := map[string]profile.ExtraEnvVar{}
	for _, e := range lines {
		byName[e.Name] = e
	}
	var out []profile.ExtraEnvVar
	seen := map[string]bool{}
	for _, e := range stored {
		seen[e.Name] = true
		if l, ok := byName[e.Name]; ok {
			out = append(out, l)
		} else if !formRoundTrips(e) {
			out = append(out, e)
		}
	}
	for _, e := range lines {
		if !seen[e.Name] {
			out = append(out, e)
		}
	}
	return out
}

// flavorFromValues builds and validates a flavor from the form's fields. Adding
// follows flavor add: the name rule, an unused name, each variable line parsed like
// --env (or --env-literal with the "literal " prefix), then validateFlavor. Editing
// follows flavor edit (FR-022): a setting the form does not show and an unchanged
// variables field keep their stored values, and only the settings the user changed
// are checked against the definition, so a stored setting the definition no longer
// accepts never blocks an unrelated change. editing names the flavor being edited
// ("" to add).
func flavorFromValues(p *profile.Profile, def *harness.Definition, v tui.FlavorValues, editing string) (profile.Flavor, error) {
	name := editing
	var cur *profile.Flavor
	if name == "" {
		name = v.Name
		if !profile.FlavorNameValid(name) {
			return profile.Flavor{}, flavorNameError(name)
		}
		if _, exists := p.Flavor(name); exists {
			return profile.Flavor{}, fmt.Errorf("profile %s already has flavor %s", p.ID(), name)
		}
	} else {
		c, ok := p.Flavor(name)
		if !ok {
			return profile.Flavor{}, fmt.Errorf("profile %s has no flavor %s", p.ID(), name)
		}
		cur = c
	}
	ff := &flavorFlags{model: v.Model, effort: v.Effort, yolo: v.Yolo == tui.YoloOn, noYolo: v.Yolo == tui.YoloOff}
	f := profile.Flavor{Name: name, Model: ff.model, Effort: ff.effort, Yolo: ff.yoloValue()}
	lines, err := parseFormEnv(v.Env)
	if err != nil {
		return profile.Flavor{}, err
	}
	f.Env = lines
	if cur != nil {
		f.Env = mergeFormEnv(cur.Env, lines)
	}
	if cur == nil {
		if err := validateFlavor(p, def, f); err != nil {
			return profile.Flavor{}, err
		}
		return f, nil
	}
	if !def.CarriesFlavorModel() {
		f.Model = cur.Model
	}
	if !def.CarriesEffort() {
		f.Effort = cur.Effort
	}
	if !def.CarriesYolo() {
		f.Yolo = cur.Yolo
	}
	if f.SetCount() == 0 {
		return profile.Flavor{}, fmt.Errorf("flavor %s must set at least one of --model, --effort, --yolo/--no-yolo, --env (use: aprofile flavor remove %s %s)", name, p.ID(), name)
	}
	delta := profile.Flavor{Name: name}
	if f.Model != cur.Model {
		delta.Model = f.Model
	}
	if f.Effort != cur.Effort {
		delta.Effort = f.Effort
	}
	if !sameYolo(f.Yolo, cur.Yolo) {
		delta.Yolo = f.Yolo
	}
	for _, e := range f.Env {
		if !slices.Contains(cur.Env, e) {
			delta.Env = append(delta.Env, e)
		}
	}
	if err := validateFlavorSettings(p, def, delta); err != nil {
		return profile.Flavor{}, err
	}
	if err := validateWithFlavor(p, f); err != nil {
		return profile.Flavor{}, err
	}
	return f, nil
}

// sameYolo reports whether two flavor yolo settings are equal (both unset, or both
// set to the same value).
func sameYolo(a, b *bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// saveFlavorFromForm stores the flavor the form collected: a new flavor, or the
// edited one in place of editing. Only the profile changes; sync writes the wrapper.
func saveFlavorFromForm(a *app, p *profile.Profile, def *harness.Definition, v tui.FlavorValues, editing string) error {
	f, err := flavorFromValues(p, def, v, editing)
	if err != nil {
		return err
	}
	p.Flavors = withFlavor(p.Flavors, f)
	if err := a.store.Save(p); err != nil {
		return err
	}
	verb := "added flavor %s to %s (run: aprofile sync)\n"
	if editing != "" {
		verb = "updated flavor %s of %s (run: aprofile sync)\n"
	}
	fmt.Fprintf(a.out, verb, f.Name, p.ID())
	return nil
}
