package harness_test

import (
	"reflect"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
)

// history_link_permissions: the allow rule a harness needs so that writes through
// a history group member's link do not ask (Claude Code's auto memory).

func TestBuiltinClaudeHistoryLinkPermissions(t *testing.T) {
	set, err := harness.LoadBuiltins()
	if err != nil {
		t.Fatal(err)
	}
	d, ok := set.Get("claude")
	if !ok {
		t.Fatalf("claude not loaded: %v", set.Errors())
	}
	if len(d.HistoryLinkPermissions) != 1 {
		t.Fatalf("history_link_permissions = %+v, want one", d.HistoryLinkPermissions)
	}
	hp := d.HistoryLinkPermissions[0]
	if hp.Entry != "projects/" || hp.File() != "settings.json" || hp.Key() != "permissions.allow" || hp.Why == "" {
		t.Errorf("history_link_permissions[0] = %+v", hp)
	}
	got := hp.RenderRules("/h/.claude/projects", "/h")
	want := []string{"Edit(~/.claude/projects/*/memory/**)", "Edit(//h/.claude/projects/*/memory/**)"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RenderRules under home = %q, want %q", got, want)
	}
	got = hp.RenderRules("/data/store/projects", "/h")
	want = []string{"Edit(//data/store/projects/*/memory/**)"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RenderRules outside home = %q, want %q (a {store_home} rule is skipped)", got, want)
	}
}

func TestHistoryLinkPermissionsValidation(t *testing.T) {
	base := "name: hl\nbinary: hl\nwrapper_prefix: hl\nconfig_env:\n  HL_DIR: \".\"\n" +
		"classification:\n  - { entry: settings.json, layer: settings }\n  - { entry: \"projects/\", layer: state, history: true, merge: per-file }\n" +
		"  - { entry: \"logs/\", layer: state }\n"
	perm := func(entry, location, rules string) string {
		return base + "history_link_permissions:\n  - { entry: \"" + entry + "\", location: \"" + location + "\", rules: " + rules + ", why: w }\n"
	}
	cases := map[string]string{
		"entry empty":           perm("", "settings.json#allow", `["A({store})"]`),
		"location not file#key": perm("projects/", "settings.json", `["A({store})"]`),
		"file unclassified":     perm("projects/", "other.json#allow", `["A({store})"]`),
		"no rules":              perm("projects/", "settings.json#allow", `[]`),
		"rule no placeholder":   perm("projects/", "settings.json#allow", `["A(/fixed)"]`),
	}
	for name, src := range cases {
		set := harness.LoadFromBytes(map[string][]byte{"hl.yaml": []byte(src)})
		if _, ok := set.Get("hl"); ok {
			t.Errorf("%s: definition should be rejected", name)
			continue
		}
		errs := set.Errors()
		if len(errs) != 1 || errs[0].Field != "history_link_permissions" {
			t.Errorf("%s: want one history_link_permissions error, got %v", name, errs)
		}
	}
	ok := perm("projects/", "settings.json#permissions.allow", `["A(~/{store_home}/**)", "A(/{store}/**)"]`)
	set := harness.LoadFromBytes(map[string][]byte{"hl.yaml": []byte(ok)})
	if _, found := set.Get("hl"); !found {
		t.Errorf("valid history_link_permissions rejected: %v", set.Errors())
	}
}
