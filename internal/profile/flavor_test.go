package profile_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/profile"
)

// Feature 007 T002: profile yolo and flavors.

func boolPtr(b bool) *bool { return &b }

func flavorProfile() *profile.Profile {
	return &profile.Profile{
		Harness: "claude", Name: "work", AuthKind: "oauth-login", Model: "sonnet", Yolo: true,
		Flavors: []profile.Flavor{
			{Name: "quick", Effort: "low"},
			{Name: "deep", Model: "opus", Effort: "high"},
			{Name: "careful", Yolo: boolPtr(false), Env: []profile.ExtraEnvVar{
				{Name: "MAX_THINKING_TOKENS", Value: "32000", Literal: true},
				{Name: "REGION", Value: "env:CLOUD_REGION"},
			}},
			{Name: "yolo", Yolo: boolPtr(true)},
		},
	}
}

func TestFlavorRoundTripSorted(t *testing.T) {
	store := newStore(t)
	if err := store.Save(flavorProfile()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(store.Path("claude", "work"))
	if err != nil {
		t.Fatal(err)
	}
	raw := string(data)
	for _, want := range []string{"yolo: true\n", "flavors:\n", "name: careful\n", "yolo: false\n", "effort: high\n", "literal: true\n"} {
		if !strings.Contains(raw, want) {
			t.Errorf("stored file lacks %q:\n%s", want, raw)
		}
	}
	// Flavors are stored sorted by name.
	order := []string{"name: careful", "name: deep", "name: quick", "name: yolo"}
	last := -1
	for _, n := range order {
		i := strings.Index(raw, n)
		if i < last {
			t.Errorf("flavors not stored sorted by name:\n%s", raw)
			break
		}
		last = i
	}

	out, err := store.Load("claude", "work")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !out.Yolo {
		t.Error("profile yolo not round-tripped")
	}
	var names []string
	for _, f := range out.Flavors {
		names = append(names, f.Name)
	}
	if !reflect.DeepEqual(names, []string{"careful", "deep", "quick", "yolo"}) {
		t.Fatalf("flavor names = %v", names)
	}
	careful, ok := out.Flavor("careful")
	if !ok || careful.Yolo == nil || *careful.Yolo {
		t.Errorf("careful yolo should be an explicit false: %+v", careful)
	}
	if len(careful.Env) != 2 || careful.Env[0].Name != "MAX_THINKING_TOKENS" || !careful.Env[0].Literal || careful.Env[1].Value != "env:CLOUD_REGION" {
		t.Errorf("careful env = %+v", careful.Env)
	}
	deep, _ := out.Flavor("deep")
	if deep.Yolo != nil || deep.Model != "opus" || deep.Effort != "high" {
		t.Errorf("deep = %+v (yolo must stay unset)", deep)
	}
	if y, _ := out.Flavor("yolo"); y.Yolo == nil || !*y.Yolo {
		t.Errorf("yolo flavor = %+v", y)
	}
	if _, ok := out.Flavor("nope"); ok {
		t.Error("Flavor(nope) should not be found")
	}
}

func TestFlavorAbsentFieldsOmitted(t *testing.T) {
	store := newStore(t)
	p := &profile.Profile{Harness: "claude", Name: "plain", AuthKind: "oauth-login"}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(store.Path("claude", "plain"))
	if strings.Contains(string(data), "yolo") || strings.Contains(string(data), "flavors") {
		t.Errorf("a profile without yolo and flavors stores neither:\n%s", data)
	}
}

func TestFlavorValidate(t *testing.T) {
	long := "a" + strings.Repeat("b", 64)
	cases := map[string]struct {
		flavors []profile.Flavor
		want    string
	}{
		"uppercase name":     {[]profile.Flavor{{Name: "Deep", Effort: "low"}}, `flavor name "Deep"`},
		"leading digit":      {[]profile.Flavor{{Name: "1x", Effort: "low"}}, `flavor name "1x"`},
		"single letter":      {[]profile.Flavor{{Name: "a", Effort: "low"}}, `flavor name "a"`},
		"trailing hyphen":    {[]profile.Flavor{{Name: "deep-", Effort: "low"}}, `flavor name "deep-"`},
		"too long":           {[]profile.Flavor{{Name: long, Effort: "low"}}, "flavor name"},
		"empty name":         {[]profile.Flavor{{Name: "", Effort: "low"}}, "flavor name"},
		"default reserved":   {[]profile.Flavor{{Name: "default", Effort: "low"}}, `flavor name "default"`},
		"duplicate":          {[]profile.Flavor{{Name: "deep", Effort: "low"}, {Name: "deep", Model: "x"}}, `flavor "deep" is defined twice`},
		"nothing set":        {[]profile.Flavor{{Name: "empty"}}, `flavor "empty" must set at least one`},
		"model control char": {[]profile.Flavor{{Name: "deep", Model: "op\nus"}}, `flavor "deep": model must not contain control characters`},
		"effort control":     {[]profile.Flavor{{Name: "deep", Effort: "hi\ngh"}}, `flavor "deep": effort must not contain control characters`},
		"env bad name":       {[]profile.Flavor{{Name: "deep", Env: []profile.ExtraEnvVar{{Name: "1BAD", Value: "x"}}}}, `flavor "deep": env name "1BAD"`},
		"env secret value":   {[]profile.Flavor{{Name: "deep", Env: []profile.ExtraEnvVar{{Name: "TOKEN", Value: "sk-abc"}}}}, `flavor "deep": env "TOKEN"`},
		"env long value":     {[]profile.Flavor{{Name: "deep", Env: []profile.ExtraEnvVar{{Name: "TOKEN", Value: strings.Repeat("x", 40)}}}}, `flavor "deep": env "TOKEN"`},
		"env bad reference":  {[]profile.Flavor{{Name: "deep", Env: []profile.ExtraEnvVar{{Name: "TOKEN", Value: "env:1BAD"}}}}, `flavor "deep": env "TOKEN"`},
		"env twice":          {[]profile.Flavor{{Name: "deep", Env: []profile.ExtraEnvVar{{Name: "A", Value: "1"}, {Name: "A", Value: "2"}}}}, `flavor "deep": env "A" is listed twice`},
	}
	for name, c := range cases {
		p := &profile.Profile{Harness: "claude", Name: "work", Flavors: c.flavors}
		err := p.Validate()
		if err == nil {
			t.Errorf("%s: Validate accepted %+v", name, c.flavors)
			continue
		}
		if !strings.Contains(err.Error(), "profile claude/work: ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q should name the profile and contain %q", name, err, c.want)
		}
	}

	// A literal-marked long value passes the length check (as for extra_env).
	ok := &profile.Profile{Harness: "claude", Name: "work", Flavors: []profile.Flavor{
		{Name: "deep", Env: []profile.ExtraEnvVar{{Name: "LONG", Value: strings.Repeat("x", 40), Literal: true}}},
		{Name: "careful", Yolo: boolPtr(false)},
		{Name: "m2", Model: "opus"},
	}}
	if err := ok.Validate(); err != nil {
		t.Errorf("valid flavors rejected: %v", err)
	}
	// Whether the harness accepts an effort value is a fit check, not a load error
	// (spec 007 edge case): a hand-edited "very high" still loads.
	spaced := &profile.Profile{Harness: "claude", Name: "work", Flavors: []profile.Flavor{{Name: "deep", Effort: "very high"}}}
	if err := spaced.Validate(); err != nil {
		t.Errorf("an effort with a space must load and be reported as a fit issue: %v", err)
	}
}

// Review R-20: a profile variable never uses a name of the wrapper: the flavor
// contract names and the _aprofile_ temporaries (a profile variable named
// _aprofile_flavor would be set by the launch section and override the selection).
func TestProfileVarReservedNames(t *testing.T) {
	for name, want := range map[string]string{
		"APROFILE_FLAVOR":       `extra env "APROFILE_FLAVOR" is reserved for the flavor contract`,
		"APROFILE_FLAVOR_VARS":  `extra env "APROFILE_FLAVOR_VARS" is reserved for the flavor contract`,
		"_aprofile_flavor":      `extra env "_aprofile_flavor" is reserved: _aprofile_ names are the wrapper's own temporaries`,
		"_aprofile_yolo":        `extra env "_aprofile_yolo" is reserved`,
		"_aprofile_src_CLAUDE":  `extra env "_aprofile_src_CLAUDE" is reserved`,
		"_aprofile_caller_yolo": `extra env "_aprofile_caller_yolo" is reserved`,
	} {
		p := &profile.Profile{Harness: "claude", Name: "work", ExtraEnv: []profile.ExtraEnvVar{{Name: name, Value: "1", Literal: true}}}
		err := p.Validate()
		if err == nil || !strings.Contains(err.Error(), "profile claude/work: "+want) {
			t.Errorf("%s: Validate = %v, want %q", name, err, want)
		}
	}
	ok := &profile.Profile{Harness: "claude", Name: "work", ExtraEnv: []profile.ExtraEnvVar{{Name: "APROFILE_MINE", Value: "1"}, {Name: "aprofile_x", Value: "1"}}}
	if err := ok.Validate(); err != nil {
		t.Errorf("names outside the reserved sets are accepted: %v", err)
	}
}

// A hand-edited file with an invalid flavor fails to load, naming the profile and
// the file to fix (review R-9: the whole profile is unloadable, as for any other
// invalid field, so the message must say where).
func TestFlavorInvalidOnLoad(t *testing.T) {
	store := newStore(t)
	if err := store.Save(&profile.Profile{Harness: "claude", Name: "work", AuthKind: "oauth-login"}); err != nil {
		t.Fatal(err)
	}
	path := store.Path("claude", "work")
	data, _ := os.ReadFile(path)
	data = append(data, []byte("flavors:\n  - name: default\n    effort: low\n")...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load("claude", "work"); err == nil || !strings.Contains(err.Error(), "claude/work") || !strings.Contains(err.Error(), "default") ||
		!strings.Contains(err.Error(), path) {
		t.Errorf("load of a reserved flavor name: %v (want the profile, the flavor and the file %s)", err, path)
	}
}
