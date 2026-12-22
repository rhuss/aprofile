package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/rhuss/aprofile/internal/feature"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/launch"
	"github.com/rhuss/aprofile/internal/profile"
)

// The features command (spec 006): bare status lists every feature the
// profile's harness supports, grouped, with state and parameter values
// (FR-001); mutation flags update the stored feature state and remind the user
// to run sync, following edit's output contract (FR-002). add and edit gain no
// feature flags: this is the only mutation path (FR-008).

// featureJSON is one feature object of the status and mutation --json schemas
// and of show's features array (contracts/features-cli.md; a public interface).
type featureJSON struct {
	ID      string            `json:"id"`
	Enabled bool              `json:"enabled"`
	Params  map[string]string `json:"params"`
}

type featuresFlags struct {
	enable      string
	disable     string
	paramOwners map[string]string
	asJSON      bool
	dryRun      bool
}

func newFeaturesCmd() *cobra.Command {
	f := &featuresFlags{}
	var paramErr error
	cmd := &cobra.Command{
		Use:   "features <harness>/<name>",
		Short: "Show or change a profile's harness capability features (telemetry, automode-log)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if paramErr != nil {
				return paramErr
			}
			return runFeatures(cmd, args[0], f)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.enable, "enable", "", "enable a feature")
	fl.StringVar(&f.disable, "disable", "", "disable a feature; its entries are removed by the next sync")
	fl.BoolVar(&f.asJSON, "json", false, "emit machine-readable JSON")
	fl.BoolVar(&f.dryRun, "dry-run", false, "with a mutation: report the would-be changes without storing them")
	cmd.MarkFlagsMutuallyExclusive("enable", "disable")
	paramErr = registerFeatureParams(cmd, f, feature.All())
	return cmd
}

// runFeatures dispatches between the bare status form and a mutation.
func runFeatures(cmd *cobra.Command, ref string, f *featuresFlags) error {
	a, err := newApp(cmd)
	if err != nil {
		return err
	}
	h, n, err := parseProfileRef(ref)
	if err != nil {
		return err
	}
	p, err := a.store.Load(h, n)
	if err != nil {
		return err
	}
	def, ok := a.set.Get(h)
	if !ok {
		return fmt.Errorf("unknown harness %q", h)
	}
	paramOwner, paramFlags, err := featureParamMutation(cmd, f)
	if err != nil {
		return err
	}
	mutating := f.enable != "" || f.disable != "" || paramOwner != ""
	if !mutating {
		return featuresStatus(a, p, def, f.asJSON)
	}
	// FR-013: a mutation on a profile at share level all is refused with the way
	// out; the bare status form still works.
	if p.ShareLevel() == profile.ShareAll {
		return fmt.Errorf("profile %s uses share level all, whose settings are linked to the default setup; change it first with: aprofile edit %s --share content", p.ID(), p.ID())
	}
	return featuresMutate(a, p, def, f, paramOwner, paramFlags)
}

// featuresStatus prints the bare status: every feature the harness supports,
// grouped, with its state and parameter values including effective defaults
// (FR-001, FR-017).
func featuresStatus(a *app, p *profile.Profile, def *harness.Definition, asJSON bool) error {
	if err := launch.ValidateFeatures(def, p); err != nil {
		return err
	}

	type groupJSON struct {
		Name     string        `json:"name"`
		Features []featureJSON `json:"features"`
	}
	enabled := map[string]map[string]string{}
	for _, fs := range p.Features {
		enabled[fs.Feature] = fs.Params
	}
	out := struct {
		Profile string      `json:"profile"`
		Harness string      `json:"harness"`
		Groups  []groupJSON `json:"groups"`
	}{Profile: p.ID(), Harness: p.Harness, Groups: []groupJSON{}}
	var lines []string
	for _, g := range feature.Groups() {
		gj := groupJSON{Name: g, Features: []featureJSON{}}
		for _, cat := range feature.ByGroup(g) {
			if !def.SupportsFeature(cat.ID) {
				continue // features the harness does not support are not listed
			}
			params, on := enabled[cat.ID]
			resolved, err := def.ResolveFeatureParams(cat.ID, params)
			if err != nil {
				return err
			}
			fj := featureJSON{ID: cat.ID, Enabled: on, Params: resolved}
			gj.Features = append(gj.Features, fj)
		}
		if len(gj.Features) == 0 {
			continue
		}
		out.Groups = append(out.Groups, gj)
		if asJSON {
			continue
		}
		lines = append(lines, "  "+g+":")
		for _, fj := range gj.Features {
			state := "off"
			if fj.Enabled {
				state = "on"
			}
			lines = append(lines, fmt.Sprintf("    %-13s %s", fj.ID+":", state))
			for _, cp := range catParams(fj.ID) {
				if value, supported := fj.Params[cp]; supported {
					lines = append(lines, fmt.Sprintf("      %-11s %s", cp+":", value))
				}
			}
		}
	}
	if asJSON {
		return writeJSON(a.out, out)
	}
	fmt.Fprintln(a.out, p.ID())
	for _, l := range lines {
		fmt.Fprintln(a.out, l)
	}
	return nil
}

// catParams lists a feature's catalog param names in order.
func catParams(id string) []string {
	f, ok := feature.ByID(id)
	if !ok {
		return nil
	}
	var out []string
	for _, p := range f.Params {
		out = append(out, p.Name)
	}
	return out
}

// registerFeatureParams derives flag names and their single feature owner from
// the catalog. Ambiguous names are rejected before registering any flags.
func registerFeatureParams(cmd *cobra.Command, f *featuresFlags, catalog []feature.Feature) error {
	owners := map[string]string{}
	for _, cat := range catalog {
		for _, param := range cat.Params {
			if owner, exists := owners[param.Name]; exists {
				return fmt.Errorf("parameter --%s has ambiguous feature owners %s and %s", param.Name, owner, cat.ID)
			}
			if cmd.Flags().Lookup(param.Name) != nil {
				return fmt.Errorf("feature %s parameter --%s conflicts with a command flag", cat.ID, param.Name)
			}
			owners[param.Name] = cat.ID
		}
	}
	f.paramOwners = owners
	for _, cat := range catalog {
		for _, param := range cat.Params {
			kind := ""
			switch param.Type {
			case feature.TypeBool:
				kind = " (on|off)"
			case feature.TypeEnum:
				kind = " (values per harness)"
			}
			cmd.Flags().String(param.Name, "", fmt.Sprintf("%s param%s; implies enabling %s", cat.ID, kind, cat.ID))
			if cmd.Flags().Lookup("disable") != nil {
				cmd.MarkFlagsMutuallyExclusive("disable", param.Name)
			}
		}
	}
	return nil
}

// featureParamMutation collects only explicitly supplied parameters, including
// empty strings, and ensures a single feature owns the mutation.
func featureParamMutation(cmd *cobra.Command, f *featuresFlags) (string, map[string]string, error) {
	params := map[string]string{}
	owner := ""
	names := make([]string, 0, len(f.paramOwners))
	for name := range f.paramOwners {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !cmd.Flags().Changed(name) {
			continue
		}
		nextOwner := f.paramOwners[name]
		if owner != "" && owner != nextOwner {
			return "", nil, fmt.Errorf("parameter flags for %s and %s cannot be combined in one mutation", owner, nextOwner)
		}
		owner = nextOwner
		value, err := cmd.Flags().GetString(name)
		if err != nil {
			return "", nil, err
		}
		params[name] = value
	}
	return owner, params, nil
}

// featuresMutate applies --enable/--disable and the per-parameter flags
// (FR-002): paramFlags are the parameter flags given, all owned by paramOwner
// (featureParamMutation). It validates everything the spec demands at mutation
// time and stores the state with the sync reminder.
func featuresMutate(a *app, p *profile.Profile, def *harness.Definition, f *featuresFlags, paramOwner string, paramFlags map[string]string) error {
	target := f.enable
	if target == "" && f.disable == "" {
		target = paramOwner // parameter flags imply enabling their catalog owner
	}
	if f.enable != "" && paramOwner != "" && f.enable != paramOwner {
		var names []string
		for _, name := range catParams(paramOwner) {
			names = append(names, "--"+name)
		}
		return fmt.Errorf("--enable %s cannot be combined with %s's parameter flags (%s)", f.enable, paramOwner, strings.Join(names, ", "))
	}

	var changed featureJSON
	if f.disable != "" {
		if _, ok := feature.ByID(f.disable); !ok {
			return fmt.Errorf("unknown feature %q (catalog: %s)", f.disable, strings.Join(featureIDs(), ", "))
		}
		if !def.SupportsFeature(f.disable) {
			return fmt.Errorf("harness %q does not support the %s feature (--disable %s)", def.Name, f.disable, f.disable)
		}
		p.Features = withoutFeature(p.Features, f.disable)
		changed = featureJSON{ID: f.disable, Params: map[string]string{}}
	} else {
		cat, ok := feature.ByID(target)
		if !ok {
			return fmt.Errorf("unknown feature %q (catalog: %s)", target, strings.Join(featureIDs(), ", "))
		}
		if !def.SupportsFeature(target) {
			// FR-007: unsupported is an error naming the harness and the flags
			// given, never a no-op.
			return fmt.Errorf("harness %q does not support the %s feature (%s)", def.Name, target, strings.Join(givenFeatureFlags(f.enable, paramFlags), ", "))
		}
		// Merge: flags given here override; the rest keeps the stored value of an
		// enabled feature, or the harness default (signals default to off,
		// FR-011).
		params := map[string]string{}
		for _, fs := range p.Features {
			if fs.Feature == target {
				for k, v := range fs.Params {
					params[k] = v
				}
			}
		}
		for name, given := range paramFlags {
			cp, ok := cat.Param(name)
			if !ok {
				return fmt.Errorf("feature %q has no parameter --%s", target, name)
			}
			// The enum check waits for ResolveFeatureParams, which knows the
			// harness's own value list (FR-004).
			if cp.Type == feature.TypeBool {
				if err := cp.Check(given); err != nil {
					return fmt.Errorf("--%s: %w", name, err)
				}
			}
			if given == "" && cp.Type != feature.TypeString {
				return fmt.Errorf("--%s needs a value", name)
			}
			// Constitution IV: a profile never stores a credential. A URL that
			// may hold a user name or password is refused without echoing it.
			if cp.Type == feature.TypeString && hasURLCredentials(given) {
				return fmt.Errorf("--%s: the URL holds a user name or password (an '@'), which aprofile never stores in a profile; pass the URL without them (nothing changed)", name)
			}
			params[name] = given
		}
		resolved, err := def.ResolveFeatureParams(target, params)
		if err != nil {
			return err // FR-004: values outside the harness's list are rejected
		}
		// Edge cases (spec 006): the catalog's enable-time constraints, checked
		// through data so the mutation path stays feature-agnostic (FR-006).
		if err := cat.CheckConstraints(resolved); err != nil {
			return err
		}
		// FR-015: a collision with a variable the profile sets itself is a hard
		// error naming the variable, in this direction and the other (edit checks
		// its side), judged by the rule sync applies. There is no flag that
		// removes an extra env var, so the fix names the profile file it lives in.
		// This command does not run the exec hook, so a collision with a variable
		// only the hook's env output supplies is reported by the next sync instead.
		if s, collides := launch.FeatureEnvCollision(def, launch.Decide(p, def, launch.Doc{}), target); collides {
			if s.IsExtra() {
				return fmt.Errorf("extra env %s collides with an entry the %s feature places; remove the variable from the profile's extra_env (profile file: %s), or keep the variable and leave the feature off", s.Variable, target, a.store.Path(p.Harness, p.Name))
			}
			source, fix := launch.CollisionSource(s, def, p.ID(), "the profile's")
			return fmt.Errorf("env %s, set by %s, collides with an entry the %s feature places; %s, or keep it and leave the feature off", s.Variable, source, target, fix)
		}
		p.Features = append(withoutFeature(p.Features, target), profile.FeatureState{Feature: target, Params: resolved})
		p.NormalizeFeatures()
		changed = featureJSON{ID: target, Enabled: true, Params: resolved}
	}

	if f.dryRun {
		if f.asJSON {
			return writeJSON(a.out, featuresMutationJSON{Changed: []featureJSON{changed}, Reminder: "sync", DryRun: true})
		}
		fmt.Fprintf(a.out, "(dry-run) %s\n", featureChangeLine(changed))
		fmt.Fprintln(a.out, "run aprofile sync to apply")
		return nil
	}
	if err := a.store.Save(p); err != nil {
		return err
	}
	if f.asJSON {
		return writeJSON(a.out, featuresMutationJSON{Changed: []featureJSON{changed}, Reminder: "sync"})
	}
	fmt.Fprintln(a.out, featureChangeLine(changed))
	fmt.Fprintln(a.out, "run aprofile sync to apply")
	return nil
}

// withoutFeature returns the feature states without the one of feature id (a
// new slice: the caller's stays as it was).
func withoutFeature(in []profile.FeatureState, id string) []profile.FeatureState {
	var out []profile.FeatureState
	for _, fs := range in {
		if fs.Feature != id {
			out = append(out, fs)
		}
	}
	return out
}

// givenFeatureFlags names the mutation flags a user gave for a feature, in
// command-line form: --enable <id> when given, then each parameter flag sorted.
func givenFeatureFlags(enable string, paramFlags map[string]string) []string {
	var out []string
	if enable != "" {
		out = append(out, "--enable "+enable)
	}
	var params []string
	for name := range paramFlags {
		params = append(params, "--"+name)
	}
	sort.Strings(params)
	return append(out, params...)
}

// hasURLCredentials reports whether a string param may hold a user name or
// password (https://user:secret@collector). It fails closed: any '@' counts.
// An endpoint URL has no legitimate '@', while a parser misses many credential
// forms: a password with '%', a space, '#', '/' or '?' either fails to parse or
// moves the '@' out of the authority (https://u:123/ss@host), and the
// scheme-less user:secret@host:4317 parses as scheme "user" with no user info.
func hasURLCredentials(v string) bool {
	return strings.Contains(v, "@")
}

type featuresMutationJSON struct {
	Changed  []featureJSON `json:"changed"`
	Reminder string        `json:"reminder"`
	DryRun   bool          `json:"dry_run,omitempty"`
}

// featureChangeLine renders one mutation's human line.
func featureChangeLine(f featureJSON) string {
	if !f.Enabled {
		return fmt.Sprintf("%s: disabled", f.ID)
	}
	var parts []string
	for _, name := range catParams(f.ID) {
		parts = append(parts, fmt.Sprintf("%s %s", name, f.Params[name]))
	}
	if len(parts) == 0 {
		return fmt.Sprintf("%s: enabled", f.ID)
	}
	return fmt.Sprintf("%s: enabled (%s)", f.ID, strings.Join(parts, ", "))
}

func featureIDs() []string {
	var out []string
	for _, f := range feature.All() {
		out = append(out, f.ID)
	}
	return out
}

// checkFeatureEnvCollision returns an error when an extra env variable would
// collide with an entry an enabled feature places (FR-015, edit's direction):
// setting a hand-set variable over a feature's entry is never silently
// accepted. It judges the variable the edit adds with the rule sync applies.
func checkFeatureEnvCollision(p *profile.Profile, def *harness.Definition, name string) error {
	if def == nil {
		return nil
	}
	added := []launch.Setting{launch.ExtraVariable(name)}
	for _, fs := range p.Features {
		if _, collides := launch.FeatureEnvCollision(def, added, fs.Feature); collides {
			return fmt.Errorf("extra env %s collides with an entry the %s feature places; disable the feature first: aprofile features %s --disable %s", name, fs.Feature, p.ID(), fs.Feature)
		}
	}
	return nil
}

// featureDriftWarnings reports drift between a profile's recorded feature state
// and its placed entries (FR-016): entries that differ from the derived want,
// and feature entries still placed for a feature that is no longer enabled. It
// is derived from the folder status show already has (st and its error stErr,
// launch.StatusWith), so it judges the plan the folder sync state comes from. It
// never fails: a plan error (for example an env collision, FR-015) is returned
// as a warning.
func featureDriftWarnings(p *profile.Profile, def *harness.Definition, st launch.StatusReport, stErr error) []string {
	if def == nil {
		return nil // no harness definition: nothing to resolve drift against
	}
	if err := launch.ValidateFeatures(def, p); err != nil {
		return []string{err.Error()}
	}
	if len(p.Features) == 0 && len(def.Features) == 0 {
		return nil
	}
	if stErr != nil {
		return []string{fmt.Sprintf("features: %v", stErr)}
	}
	stepAt := map[string]bool{}
	for _, s := range st.Steps {
		stepAt[s.File+"#"+s.Location] = true
	}
	// Enabled features with pending steps at their locations, once per feature.
	desired := map[string]bool{} // file#location
	drifted := map[string]bool{} // feature
	for _, e := range launch.FeatureDesired(def, p) {
		key := e.File + "#" + e.Location
		desired[key] = true
		if stepAt[key] {
			drifted[e.Feature] = true
		}
	}
	var out []string
	for id := range drifted {
		out = append(out, fmt.Sprintf("%s: the placed entries differ from the recorded feature state (run: aprofile sync)", id))
	}
	// Feature locations still recorded but no longer desired (a disabled or
	// cleared feature whose entries have not been removed yet).
	for _, l := range def.FeatureLocations() {
		if st.LeakingDirs[l.File] != "" {
			continue // reported as a linked directory (spec 010 FR-003)
		}
		if !desired[l.File+"#"+l.Location] && st.Recorded(l.File, l.Location) {
			out = append(out, "entries of a disabled feature are still placed (run: aprofile sync)")
			break
		}
	}
	sort.Strings(out)
	return out
}
