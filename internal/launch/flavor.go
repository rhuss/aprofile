package launch

import (
	"fmt"
	"sort"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/layer"
	"github.com/rhuss/aprofile/internal/profile"
)

// FlavorOverride is a flavor variable that the profile folder's settings file also
// sets (spec 007 FR-021). The harness applies the file's env block over the
// launching environment, so the folder's value wins over the one the wrapper sets
// for the flavor. show and doctor report it as information.
// Linked is true when the file is linked to the default setup; Sole is true when the
// variable is the flavor's only setting (unsetting it would empty the flavor).
type FlavorOverride struct {
	Flavor   string
	Variable string
	File     string
	Linked   bool
	Sole     bool
}

// Text describes the override for people; it names the variable, never a value.
func (o FlavorOverride) Text() string {
	file := o.File
	if o.Linked {
		file += " (linked to the default setup)"
	}
	return fmt.Sprintf("flavor %s: %s also sets %s, whose value wins over the flavor's", o.Flavor, file, o.Variable)
}

// Fix names the two ways out for a profile id: drop the entry from the file (in the
// default setup when it is linked) or drop the variable from the flavor, which
// removes the flavor when the variable is its only setting.
func (o FlavorOverride) Fix(id string) string {
	flavorFix := fmt.Sprintf("aprofile flavor edit %s %s --unset-env %s", id, o.Flavor, o.Variable)
	if o.Sole {
		flavorFix = fmt.Sprintf("aprofile flavor remove %s %s", id, o.Flavor)
	}
	where := o.File
	if o.Linked {
		where = "the default setup's " + o.File + " (every profile linked to it sees the change)"
	}
	return fmt.Sprintf("remove %s from %s, or from the flavor: %s", o.Variable, where, flavorFix)
}

// FlavorFolderOverrides returns, sorted by flavor and in each flavor's variable
// order, the flavor variables the env block of the folder's settings file (the
// definition's folder_launch.env) also sets, whether the file is the profile's own
// or linked to the default setup. leftOut names the variables the wrapper leaves
// out (a taken name, reported as a problem instead); they are skipped. A
// definition without a folder env location has none.
func FlavorFolderOverrides(p *profile.Profile, def *harness.Definition, doc Doc, leftOut func(name string) bool) []FlavorOverride {
	fl := def.FolderLaunch
	if fl == nil || fl.Env == "" || len(p.Flavors) == 0 {
		return nil
	}
	file := fl.EnvFile()
	fd := doc.Files[file]
	raw, ok := fd.JSON[fl.EnvKey()]
	if !ok || fd.leakingDir(p, def) != "" {
		return nil
	}
	env, err := layer.DecodeJSONObject(raw)
	if err != nil {
		return nil
	}
	flavors := append([]profile.Flavor(nil), p.Flavors...)
	sort.Slice(flavors, func(i, j int) bool { return flavors[i].Name < flavors[j].Name })
	var out []FlavorOverride
	for _, f := range flavors {
		for _, e := range f.Env {
			if _, set := env[e.Name]; set && (leftOut == nil || !leftOut(e.Name)) {
				out = append(out, FlavorOverride{Flavor: f.Name, Variable: e.Name, File: file,
					Linked: fd.Linked, Sole: f.SetCount() == 1})
			}
		}
	}
	return out
}
