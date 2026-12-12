package wrapper

import (
	"fmt"
	"strings"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/secret"
)

// This file checks a profile against its harness definition where the two meet
// (sync, doctor, show). Profile validation on load cannot: the definition is not
// available there (FR-006). Every decision comes from definition data (Principle I).

// FitIssue is one way a profile does not fit its harness definition. Fatal issues
// stop sync from rendering the profile's wrapper; the others are reported only.
type FitIssue struct {
	Fatal   bool
	Field   string // auth_kind | model | endpoint | yolo | flavor:<name>:<model|effort|yolo> | flavor:<name>:env:<VAR>
	Message string // without the profile id, e.g. `auth kind "nope" is not declared ...`
	Detail  string // the message without the field and value, for show's field line
	Fix     string
}

// AuthKindIssue reports a non-empty auth kind the definition does not declare. Such
// a wrapper would clear every auth variable and set none, so the profile would
// silently start without credentials; sync refuses it instead.
func AuthKindIssue(p *profile.Profile, def *harness.Definition) *FitIssue {
	if p.AuthKind == "" {
		return nil
	}
	if _, ok := def.AuthKind(p.AuthKind); ok {
		return nil
	}
	valid := "none"
	if len(def.AuthKinds) > 0 {
		names := make([]string, len(def.AuthKinds))
		for i, k := range def.AuthKinds {
			names[i] = k.Name
		}
		valid = strings.Join(names, ", ")
	}
	return &FitIssue{
		Fatal:   true,
		Field:   "auth_kind",
		Message: fmt.Sprintf("auth kind %q is not declared by harness %s (valid kinds: %s)", p.AuthKind, def.Name, valid),
		Detail:  fmt.Sprintf("not declared by harness %s; valid kinds: %s", def.Name, valid),
		Fix:     fmt.Sprintf("aprofile edit %s --auth-kind <kind>", p.ID()),
	}
}

// IgnoredSettingIssues reports a model or endpoint the profile sets although the
// definition declares no variable (or, for the model, no launch argument) for it,
// so neither the folder nor the wrapper can carry it.
func IgnoredSettingIssues(p *profile.Profile, def *harness.Definition) []FitIssue {
	var out []FitIssue
	add := func(field, value, varName, key string) {
		if value == "" || varName != "" {
			return
		}
		detail := fmt.Sprintf("ignored: harness %s declares no %s variable (%s)", def.Name, field, key)
		out = append(out, FitIssue{
			Field:   field,
			Message: fmt.Sprintf("%s %q is %s", field, value, detail),
			Detail:  detail,
			Fix:     fmt.Sprintf("aprofile edit %s --%s \"\"", p.ID(), field),
		})
	}
	modelCarrier := def.ModelVar
	if modelCarrier == "" && len(def.ModelArg) > 0 {
		modelCarrier = "model_arg" // passed as a launch argument (spec 004 FR-016)
	}
	add("model", p.Model, modelCarrier, "model_var")
	add("endpoint", p.Endpoint, def.EndpointVar, "endpoint_var")
	return out
}

// FitIssues returns every way p does not fit def: the auth kind first, then any
// ignored model or endpoint, then the flavor settings the harness does not accept.
func FitIssues(p *profile.Profile, def *harness.Definition) []FitIssue {
	var out []FitIssue
	if i := AuthKindIssue(p, def); i != nil {
		out = append(out, *i)
	}
	out = append(out, IgnoredSettingIssues(p, def)...)
	return append(out, FlavorIssues(p, def)...)
}

// FlavorProblem is one setting of a flavor the definition does not accept (spec 007
// FR-014): the setting kind (model, effort, yolo or env), the variable for env, the
// value shown in the message and the reason. NoOption is true when the harness has
// no option for the setting at all (model, effort or yolo), false for an effort
// value it does not list or a taken variable name; Why is the taken name's source.
// The CLI refuses the same problems that sync names, doctor reports and the wrapper
// leaves out, so the rules live in FlavorProblems only.
type FlavorProblem struct {
	Kind     string
	Name     string
	Value    string
	Reason   string
	NoOption bool
	Why      string
}

// field returns the fit issue key: flavor:<flavor>:<setting>, so show never attaches
// the issue to the profile's own model line.
func (fp FlavorProblem) field(flavor string) string {
	if fp.Kind == "env" {
		return "flavor:" + flavor + ":env:" + fp.Name
	}
	return "flavor:" + flavor + ":" + fp.Kind
}

// subject names the setting in a message: model "m", effort "high", yolo, or
// variable NAME.
func (fp FlavorProblem) subject() string {
	switch fp.Kind {
	case "env":
		return "variable " + fp.Name
	case "yolo":
		return "yolo"
	}
	return fmt.Sprintf("%s %q", fp.Kind, fp.Value)
}

// FlavorVarReason returns why a flavor may not set the variable name, or "" when it
// may (spec 007 FR-003, research R6): an APROFILE_ name, a variable the definition
// manages for every profile (config folder, model, endpoint, auth, auth_clears,
// launch_clear, HERDR_AGENT), or one of the profile's own variables. PATH, HOME,
// the wrapper's _aprofile_ temporaries and the env: source of a key reference are
// refused too: the nested-start cleanup never clears PATH and HOME, so an outer
// flavor's value would reach a nested start (SC-006), a temporary would change
// what the wrapper does, and a key's source would let a flavor switch the key.
// Variables an exec hook's env operation returns are known only at start and are
// not checked.
func FlavorVarReason(p *profile.Profile, def *harness.Definition, name string) string {
	if strings.HasPrefix(name, "APROFILE_") {
		return "APROFILE_ names are aprofile's contract"
	}
	if name == "PATH" || name == "HOME" {
		return "kept by the nested-start cleanup"
	}
	if strings.HasPrefix(name, internalPrefix) {
		return internalPrefix + " names are the wrapper's own temporaries"
	}
	if why := def.ManagedVarNames()[name]; why != "" {
		return why
	}
	for _, e := range p.ExtraEnv {
		if e.Name == name {
			return "the profile's own variable"
		}
	}
	for _, r := range p.AuthRefs {
		if r.Kind == secret.KindEnv && r.Value == name {
			return "source of the profile's key reference"
		}
	}
	return ""
}

// FlavorProblems returns the settings of f the definition does not accept, in the
// order model, effort, yolo, variables: a model, effort or yolo the harness has no
// option for, an effort value it does not list, and variables with a taken name.
// The wrapper leaves each of them out; flavor add and edit refuse them.
func FlavorProblems(p *profile.Profile, def *harness.Definition, f profile.Flavor) []FlavorProblem {
	var out []FlavorProblem
	if f.Model != "" && !def.CarriesFlavorModel() {
		out = append(out, FlavorProblem{Kind: "model", Value: f.Model, NoOption: true,
			Reason: fmt.Sprintf("harness %s declares no flavor model option (flavor_model_arg)", def.Name)})
	}
	switch {
	case f.Effort == "":
	case !def.CarriesEffort():
		out = append(out, FlavorProblem{Kind: "effort", Value: f.Effort, NoOption: true,
			Reason: fmt.Sprintf("harness %s declares no effort option (effort_arg)", def.Name)})
	case !def.AcceptsEffort(f.Effort):
		out = append(out, FlavorProblem{Kind: "effort", Value: f.Effort,
			Reason: fmt.Sprintf("harness %s accepts only %s (effort_values)", def.Name, strings.Join(def.EffortValues, ", "))})
	}
	if f.Yolo != nil && !def.CarriesYolo() {
		out = append(out, FlavorProblem{Kind: "yolo", NoOption: true,
			Reason: fmt.Sprintf("harness %s declares no yolo option (yolo)", def.Name)})
	}
	for _, e := range f.Env {
		if why := FlavorVarReason(p, def, e.Name); why != "" {
			out = append(out, FlavorProblem{Kind: "env", Name: e.Name, Why: why,
				Reason: fmt.Sprintf("managed by aprofile for this profile (%s)", why)})
		}
	}
	return out
}

// FlavorIssues reports, as non-fatal issues, a stored profile yolo and every flavor
// setting the definition does not accept (spec 007 FR-014). sync names each, doctor
// reports it with a fix, and the wrapper leaves the setting out. The fix clears the
// profile's yolo, unsets the flavor's setting, or removes the flavor when every
// setting it has is affected.
func FlavorIssues(p *profile.Profile, def *harness.Definition) []FitIssue {
	var out []FitIssue
	if p.Yolo && !def.CarriesYolo() {
		reason := fmt.Sprintf("harness %s declares no yolo option (yolo)", def.Name)
		out = append(out, FitIssue{
			Field:   "yolo",
			Message: "yolo is ignored: " + reason,
			Detail:  "ignored: " + reason,
			Fix:     fmt.Sprintf("aprofile edit %s --no-yolo", p.ID()),
		})
	}
	for _, f := range p.Flavors {
		problems := FlavorProblems(p, def, f)
		removeAll := len(problems) > 0 && len(problems) == f.SetCount()
		for _, fp := range problems {
			fix := fmt.Sprintf("aprofile flavor remove %s %s", p.ID(), f.Name)
			if !removeAll {
				if fp.Kind == "env" {
					fix = fmt.Sprintf("aprofile flavor edit %s %s --unset-env %s", p.ID(), f.Name, fp.Name)
				} else {
					fix = fmt.Sprintf("aprofile flavor edit %s %s --unset %s", p.ID(), f.Name, fp.Kind)
				}
			}
			out = append(out, FitIssue{
				Field:   fp.field(f.Name),
				Message: fmt.Sprintf("flavor %s: %s is ignored: %s", f.Name, fp.subject(), fp.Reason),
				Detail:  "ignored: " + fp.Reason,
				Fix:     fix,
			})
		}
	}
	return out
}
