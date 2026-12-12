package wrapper_test

import (
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/wrapper"
)

// FR-006: a model is ignored only when the definition carries it neither as a
// variable nor as a launch argument (Definition.CarriesModel); an endpoint only
// without an endpoint variable.
func TestIgnoredSettingIssuesFollowCarriesModel(t *testing.T) {
	p := &profile.Profile{Harness: "h", Name: "x", Model: "m", Endpoint: "https://e"}
	for _, c := range []struct {
		name            string
		def             harness.Definition
		model, endpoint bool
	}{
		{"model variable", harness.Definition{Name: "h", ModelVar: "M", EndpointVar: "E"}, false, false},
		{"model argument", harness.Definition{Name: "h", ModelArg: []string{"-m", "{model}"}}, false, true},
		{"neither", harness.Definition{Name: "h"}, true, true},
	} {
		got := map[string]bool{}
		for _, fi := range wrapper.IgnoredSettingIssues(p, &c.def) {
			got[fi.Field] = true
		}
		if c.def.CarriesModel() == c.model {
			t.Fatalf("%s: fixture does not match CarriesModel", c.name)
		}
		if got["model"] != c.model || got["endpoint"] != c.endpoint {
			t.Errorf("%s: issues = %v, want model %v endpoint %v", c.name, got, c.model, c.endpoint)
		}
	}
}
