package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/history"
	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/secret"
	"github.com/rhuss/aprofile/internal/tui"
)

// profileFlags holds the value flags shared by add and edit.
type profileFlags struct {
	model      string
	endpoint   string
	authKind   string
	authKey    string
	env        []string
	envLiteral []string
	color      string
	icon       string
	label      string
	primary    bool
	herdrAgent string
	adopt      bool
	// Feature 002: share level and hook sets (add, edit, and via copy).
	share           string
	hookSets        []string
	excludeHookSets []string
	// Feature 003: history group (add, edit, copy); edit only: leave the group.
	group   string
	noGroup bool
	// Spec 007: the profile's yolo setting (add, edit).
	yolo   bool
	noYolo bool
	// Spec 008 FR-003: the export marker (edit only).
	exportTo      []string
	unsetExportTo bool
	// edit only: preview or confirm a share level change.
	dryRun bool
	yes    bool
}

func (f *profileFlags) bind(cmd *cobra.Command) {
	fl := cmd.Flags()
	fl.StringVar(&f.model, "model", "", "model for the profile (set through the harness's model variable or launch argument)")
	fl.StringVar(&f.endpoint, "endpoint", "", "API base URL (endpoint) for the harness")
	fl.StringVar(&f.authKind, "auth-kind", "", "authentication kind (see the harness definition)")
	fl.StringVar(&f.authKey, "auth-key", "", "secret reference for the auth kind: env:NAME or file:/abs/path")
	fl.StringArrayVar(&f.env, "env", nil, "extra env var NAME=ref|value (repeatable)")
	fl.StringArrayVar(&f.envLiteral, "env-literal", nil, "extra env var NAME=VALUE stored as a literal (repeatable)")
	fl.StringVar(&f.color, "color", "", "ANSI color name or #rrggbb")
	fl.StringVar(&f.icon, "icon", "", "a single Unicode grapheme")
	fl.StringVar(&f.label, "label", "", "human-readable label (defaults to the name)")
	fl.BoolVar(&f.primary, "primary", false, "mark this profile primary for its harness")
	fl.StringVar(&f.herdrAgent, "herdr-agent", "", "set the HERDR_AGENT hint")
	fl.StringVar(&f.share, "share", "", shareFlagHelp())
	fl.StringSliceVar(&f.hookSets, "hook-sets", nil, "hook sets from the library to attach (comma-separated; not at share level all)")
	fl.StringSliceVar(&f.excludeHookSets, "exclude-hook-sets", nil, "every-profile hook sets this profile skips (comma-separated)")
	fl.StringVar(&f.group, "group", "", groupFlagHelp)
	fl.BoolVar(&f.yolo, "yolo", false, "start every launch through the wrapper in the harness's full bypass mode (no permission prompts)")
	fl.BoolVar(&f.noYolo, "no-yolo", false, "turn yolo off: the wrapper adds no bypass option")
	cmd.MarkFlagsMutuallyExclusive("yolo", "no-yolo")
}

func newAddCmd() *cobra.Command {
	f := &profileFlags{}
	cmd := &cobra.Command{
		Use:   "add <harness>/<name>",
		Short: "Create a profile",
		Args:  profileRefArgs("add"),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, n, err := parseProfileRef(args[0])
			if err != nil {
				return err
			}
			return runAdd(cmd, h, n, f)
		},
	}
	f.bind(cmd)
	cmd.Flags().BoolVar(&f.adopt, "adopt", false, "reuse an existing leftover config dir for this (harness, name)")
	return cmd
}

func runAdd(cmd *cobra.Command, harnessName, name string, f *profileFlags) error {
	if err := refuseYoloValue(cmd); err != nil {
		return err
	}
	a, err := newApp(cmd)
	if err != nil {
		return err
	}
	if !harness.NameValid(name) {
		return fmt.Errorf("profile name %q must match ^[a-z][a-z0-9-]{0,62}[a-z0-9]$", name)
	}
	def, ok := a.set.Get(harnessName)
	if !ok {
		return fmt.Errorf("unknown harness %q (run: aprofile harness list)", harnessName)
	}
	if a.store.Exists(harnessName, name) {
		return fmt.Errorf("profile %s/%s already exists", harnessName, name)
	}
	// FR-009: an unknown group (or a home join the default location cannot serve)
	// fails before anything is created.
	if f.group != "" {
		if _, err := a.checkGroupJoin(def, f.group); err != nil {
			return err
		}
	}
	// FR-002: checked before the form opens, so the user is not asked for values of a
	// profile that cannot be created.
	if err := checkWrapperClash(a, harnessName, name, ""); err != nil {
		return err
	}

	// FR-004: a leftover config dir for this (harness, name) without a profile must
	// be adopted explicitly.
	configDir := a.paths.ProfileConfigDir(harnessName, name)
	if layer.DirExists(configDir) && !f.adopt {
		return fmt.Errorf("a config dir already exists at %s without a profile; pass --adopt to reuse it", configDir)
	}
	if err := a.checkAdopted(def, name, "add"); err != nil {
		return err
	}
	// An adopted config dir may hold history; joining a group then needs the plan,
	// the confirmation and the set-aside of edit --group (FR-013, FR-014).
	if layer.DirExists(configDir) && f.group != "" {
		return exitErrorf(ExitInvalidForLevel, "--group with an adopted config dir: its history must be merged or set aside first; add %s/%s without --group, then run: aprofile edit %s/%s --group %s (nothing changed)",
			harnessName, name, harnessName, name, f.group)
	}

	// Warn when the harness binary is missing (edge case): the profile is still
	// created and sync still writes a wrapper.
	if _, err := exec.LookPath(def.Binary); err != nil {
		fmt.Fprintf(a.errOut, "aprofile: warning: harness binary %q not found on PATH; the wrapper will report this when started\n", def.Binary)
	}

	// A profile whose auth kind carries its credential in an environment variable has
	// no credential without a reference. When the user did not supply one, open the
	// form on a terminal (FR-043) or, off a terminal, fail naming the missing flag and
	// never block on a form (Scenario 9 AS3).
	if f.share == "" {
		// The form offers the levels with the effective default first (FR-007).
		f.share = a.settings.EffectiveDefaultShare()
	}
	if missing := requiredAddFlags(def, f); len(missing) > 0 {
		if !bothTTY(cmd) {
			return fmt.Errorf("profile %s/%s is missing required %s: pass %s env:NAME (or file:/abs/path), choose an interactive kind with --auth-kind, or run from a terminal to use the form",
				harnessName, name, strings.Join(missing, ", "), strings.Join(missing, " "))
		}
		v, ok, err := tui.RunProfileForm(os.Stdin, cmd.OutOrStdout(), profileFormConfig(a, def, f))
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(a.out, "add cancelled")
			return nil
		}
		applyFormValues(f, v)
	}

	return createProfileFromFlags(a, def, harnessName, name, f)
}

// createProfileFromFlags builds, validates and saves a profile from the shared value
// flags. Both the flag-driven add and the form-driven add route through it, so a
// form-entered profile is identical to the equivalent command (Constitution VI,
// SC-008).
func createProfileFromFlags(a *app, def *harness.Definition, harnessName, name string, f *profileFlags) error {
	// FR-002: a wrapper name another profile has is rejected (the ui add path
	// reaches here without runAdd's early check).
	if err := checkWrapperClash(a, harnessName, name, ""); err != nil {
		return err
	}
	if err := a.checkAdopted(def, name, "add"); err != nil {
		return err
	}
	p := &profile.Profile{
		Harness:    harnessName,
		Name:       name,
		Label:      f.label,
		Color:      f.color,
		Icon:       f.icon,
		Primary:    f.primary,
		Model:      f.model,
		Endpoint:   f.endpoint,
		HerdrAgent: f.herdrAgent,
	}
	if err := applyValueFlags(p, def, f); err != nil {
		return err
	}
	share := f.share
	if share == "" {
		share = a.settings.EffectiveDefaultShare()
	}
	level, err := profile.ParseShare(share)
	if err != nil {
		return err
	}
	p.Share = level
	if err := a.applyHookSetFlags(p, def, f.hookSets, f.excludeHookSets, true, true, true); err != nil {
		return err
	}
	if f.group != "" {
		if _, err := a.checkGroupJoin(def, f.group); err != nil {
			return err
		}
		// Checked here too, where the group is final: the form (add --adopt opening
		// it, or the ui add path) may choose a group after runAdd's early check. An
		// adopted config dir may hold history, which only edit --group merges or
		// sets aside (FR-013, FR-014).
		if layer.DirExists(a.paths.ProfileConfigDir(harnessName, name)) {
			return exitErrorf(ExitInvalidForLevel, "--group with an adopted config dir: its history must be merged or set aside first; add %s/%s without --group, then run: aprofile edit %s/%s --group %s (nothing changed)",
				harnessName, name, harnessName, name, f.group)
		}
		p.HistoryGroup = f.group
	}
	if err := p.Validate(); err != nil {
		return err
	}
	if p.Primary {
		if err := clearOtherPrimaries(a, p); err != nil {
			return err
		}
	}
	if err := a.store.Save(p); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "created profile %s (run: aprofile sync)\n", p.ID())
	fmt.Fprintf(a.out, "  share level: %s: %s\n", p.Share, levelDescription(p.Share))
	if p.HistoryGroup != "" {
		return a.joinNewProfile(def, p)
	}
	return nil
}

// requiredAddFlags returns the value flags an add cannot proceed without. The auth key
// is required when the resolved auth kind declares at least one environment variable
// (the credential is that variable's reference) and none was supplied. An interactive
// auth kind (no variables) needs no key.
func requiredAddFlags(def *harness.Definition, f *profileFlags) []string {
	kindName := f.authKind
	if kindName == "" {
		kindName = def.DefaultAuthKind
	}
	kind, ok := def.AuthKind(kindName)
	if !ok || len(kind.VarNames()) == 0 {
		return nil
	}
	if f.authKey != "" {
		return nil
	}
	return []string{"--auth-key"}
}

// profileFormConfig derives a form configuration from the harness definition (Principle
// I) and pre-fills it with any flags already given.
func profileFormConfig(a *app, def *harness.Definition, f *profileFlags) tui.ProfileFormConfig {
	var kinds []string
	for _, k := range def.AuthKinds {
		kinds = append(kinds, k.Name)
	}
	cfg := tui.ProfileFormConfig{
		AuthKinds:        kinds,
		SupportsModel:    def.CarriesModel(),
		SupportsEndpoint: def.EndpointVar != "",
		SupportsYolo:     def.CarriesYolo(),
		Values:           formValuesFromFlags(f),
		ShareOptions:     shareOptions(f.share),
	}
	if a != nil && def.SupportsGroups() {
		cfg.GroupOptions = groupOptions(a, def)
	}
	if a != nil && def.Hooks != nil {
		lib, _ := a.loadHookLibrary()
		for _, name := range sortedSetNames(lib) {
			if _, ok := lib[name].Bodies[def.Name]; !ok {
				continue
			}
			cfg.HookSetOptions = append(cfg.HookSetOptions, name)
			if lib[name].EveryProfile {
				cfg.EveryProfileSets = append(cfg.EveryProfileSets, name)
			}
		}
	}
	return cfg
}

// shareOptions lists the levels for the form, the current or default one first,
// with the single-source descriptions and use cases (FR-014, US2 AS2).
func shareOptions(current string) []tui.ShareOption {
	var out []tui.ShareOption
	for _, s := range profile.Shares {
		o := tui.ShareOption{Value: string(s), Description: levelDescription(s)}
		for _, uc := range useCasesFor(s) {
			o.UseCases = append(o.UseCases, uc.Case)
		}
		if string(s) == current {
			out = append([]tui.ShareOption{o}, out...)
		} else {
			out = append(out, o)
		}
	}
	return out
}

// formValuesFromFlags copies the value flags into the form's pre-fill values.
func formValuesFromFlags(f *profileFlags) tui.FormValues {
	return tui.FormValues{
		Label:      f.label,
		Color:      f.color,
		Icon:       f.icon,
		Model:      f.model,
		Endpoint:   f.endpoint,
		AuthKind:   f.authKind,
		AuthKey:    f.authKey,
		HerdrAgent: f.herdrAgent,
		Primary:    f.primary,

		Share:           f.share,
		HookSets:        f.hookSets,
		ExcludeHookSets: f.excludeHookSets,
		HistoryGroup:    f.group,
		Yolo:            f.yolo,
	}
}

// applyFormValues writes a form's collected values back onto the shared flags so the
// create/edit path treats them exactly like command-line flags (Constitution VI).
func applyFormValues(f *profileFlags, v tui.FormValues) {
	f.label = v.Label
	f.color = v.Color
	f.icon = v.Icon
	f.model = v.Model
	f.endpoint = v.Endpoint
	f.authKind = v.AuthKind
	f.authKey = v.AuthKey
	f.herdrAgent = v.HerdrAgent
	f.primary = v.Primary
	f.share = v.Share
	f.hookSets = v.HookSets
	f.excludeHookSets = v.ExcludeHookSets
	f.group = v.HistoryGroup
	f.yolo = v.Yolo
	f.noYolo = !v.Yolo
}

// groupOptions lists the form's history group choices (FR-027): isolated, home and
// the harness's own groups. The default setup is the implicit member of home, never
// a choice of its own (FR-017).
func groupOptions(a *app, def *harness.Definition) []tui.GroupOption {
	opts := []tui.GroupOption{{Value: "", Label: "none (isolated: the profile's history is its own)"}}
	for _, n := range a.groups().Names(def.Name) {
		label := n + ": shares history with the group's other members"
		if n == history.Home {
			label = "home: shares history with your default setup"
		}
		opts = append(opts, tui.GroupOption{Value: n, Label: label})
	}
	return opts
}

// applyValueFlags validates and applies the shared value flags onto a profile.
func applyValueFlags(p *profile.Profile, def *harness.Definition, f *profileFlags) error {
	if err := validateColor(f.color); err != nil {
		return err
	}
	if err := validateIcon(f.icon); err != nil {
		return err
	}

	// FR-003: model/endpoint are only settable for a harness whose definition can
	// carry them (a model variable or, since spec 004, a model launch argument).
	// Error here rather than silently storing a value the wrapper would drop.
	// OpenCode and pi declare neither.
	if f.model != "" && !def.CarriesModel() {
		return fmt.Errorf("harness %q has no model variable; --model is not supported for it", def.Name)
	}
	if f.endpoint != "" && def.EndpointVar == "" {
		return fmt.Errorf("harness %q has no endpoint variable; --endpoint is not supported for it", def.Name)
	}
	if f.yolo {
		if err := yoloSupported(def); err != nil {
			return err
		}
		p.Yolo = true
	}

	// Auth kind: default from the definition when not given.
	kindName := f.authKind
	if kindName == "" {
		kindName = def.DefaultAuthKind
	}
	if kindName != "" {
		kind, ok := def.AuthKind(kindName)
		if !ok {
			return fmt.Errorf("harness %q has no auth kind %q", def.Name, kindName)
		}
		p.AuthKind = kindName
		if f.authKey != "" {
			ref, err := secret.ParseAuthReference(f.authKey)
			if err != nil {
				return fmt.Errorf("--auth-key: %w", err)
			}
			vars := kind.VarNames()
			if len(vars) == 0 {
				return fmt.Errorf("auth kind %q takes no key (it uses an interactive login)", kindName)
			}
			if len(vars) > 1 {
				return fmt.Errorf("auth kind %q sets multiple variables; set them with --env instead", kindName)
			}
			if p.AuthRefs == nil {
				p.AuthRefs = map[string]secret.Reference{}
			}
			p.AuthRefs[vars[0]] = ref
		}
	} else if f.authKey != "" {
		return fmt.Errorf("--auth-key requires --auth-kind")
	}

	// Extra env (references or values subject to FR-028).
	for _, kv := range f.env {
		name, val, err := splitEnv(kv)
		if err != nil {
			return err
		}
		if err := refuseContractVar(p, name); err != nil {
			return err
		}
		if !secret.IsReference(val) {
			if err := secret.ValidateValue(val, false); err != nil {
				return fmt.Errorf("--env %s: %w", name, err)
			}
		} else if _, err := secret.ParseReference(val); err != nil {
			return fmt.Errorf("--env %s: %w", name, err)
		}
		// A repeated NAME is stored once; the last value wins (FR-001).
		upsertEnv(p, profile.ExtraEnvVar{Name: name, Value: val})
	}
	for _, kv := range f.envLiteral {
		name, val, err := splitEnv(kv)
		if err != nil {
			return err
		}
		if err := refuseContractVar(p, name); err != nil {
			return err
		}
		if err := secret.ValidateValue(val, true); err != nil {
			return fmt.Errorf("--env-literal %s: %w", name, err)
		}
		upsertEnv(p, profile.ExtraEnvVar{Name: name, Value: val, Literal: true})
	}
	return nil
}

func splitEnv(kv string) (name, value string, err error) {
	i := strings.IndexByte(kv, '=')
	if i <= 0 {
		// The input is not repeated: it may be a pasted secret.
		return "", "", fmt.Errorf("expected NAME=value (the input is not shown, it may hold a secret)")
	}
	name = kv[:i]
	value = kv[i+1:]
	if !validEnvName(name) {
		return "", "", fmt.Errorf("invalid env var name: it must match [A-Za-z_][A-Za-z0-9_]* (the input is not shown, it may hold a secret)")
	}
	return name, value, nil
}

// refuseContractVar refuses a profile variable named like a flavor contract
// variable (spec 007 FR-009, FR-012) or a wrapper temporary (_aprofile_*) before
// anything is written; profile.Validate refuses it on save and load too.
func refuseContractVar(p *profile.Profile, name string) error {
	if why := profile.ReservedVarReason(name); why != "" {
		return fmt.Errorf("profile %s: extra env %q %s", p.ID(), name, why)
	}
	return nil
}

// clearOtherPrimaries moves the primary flag off any other profile of the same
// harness (FR-001) and reports the change.
func clearOtherPrimaries(a *app, p *profile.Profile) error {
	peers, err := a.store.ListByHarness(p.Harness)
	if err != nil {
		return err
	}
	for _, peer := range peers {
		if peer.Name == p.Name || !peer.Primary {
			continue
		}
		peer.Primary = false
		if err := a.store.Save(peer); err != nil {
			return err
		}
		fmt.Fprintf(a.out, "moved primary flag from %s to %s\n", peer.ID(), p.ID())
	}
	return nil
}

// refuseYoloValue refuses --yolo=false and --no-yolo=false (spec 007): both flags
// take no value. A silently ignored "false" would leave yolo as it was, and a
// flavor would then inherit the profile's bypass mode.
func refuseYoloValue(cmd *cobra.Command) error {
	for _, n := range []string{"yolo", "no-yolo"} {
		if fl := cmd.Flags().Lookup(n); fl != nil && fl.Changed && fl.Value.String() != "true" {
			return fmt.Errorf("--%s takes no value; use --yolo to turn yolo on and --no-yolo to turn it off", n)
		}
	}
	return nil
}

// yoloSupported refuses turning yolo on for a harness whose definition declares no
// yolo option (spec 007 FR-014). Turning it off is always allowed.
func yoloSupported(def *harness.Definition) error {
	if !def.CarriesYolo() {
		return fmt.Errorf("harness %s has no yolo option; --yolo is not supported for it", def.Name)
	}
	return nil
}
