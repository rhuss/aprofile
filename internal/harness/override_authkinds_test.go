package harness_test

import (
	"reflect"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
)

// loadClaudeOverride loads the built-ins with a harnesses.d/claude.yaml holding
// body and returns the set and the override file path.
func loadClaudeOverride(t *testing.T, body string) (*harness.Set, string) {
	t.Helper()
	dir := t.TempDir()
	file := dir + "/claude.yaml"
	writeExec(t, file, "name: claude\n"+body)
	set, _ := harness.Load(dir)
	return set, file
}

func authKind(t *testing.T, d *harness.Definition, name string) harness.AuthKind {
	t.Helper()
	k, ok := d.AuthKind(name)
	if !ok {
		t.Fatalf("auth kind %s missing", name)
	}
	return k
}

func authKindNames(d *harness.Definition) []string {
	var names []string
	for _, k := range d.AuthKinds {
		names = append(names, k.Name)
	}
	return names
}

// An override entry whose name matches a built-in kind merges into it field by
// field; the other built-in kinds stay as they are, in order.
func TestAuthKindsOverrideMergesByName(t *testing.T) {
	set, file := loadClaudeOverride(t, "auth_kinds:\n  - {name: api-key, folder_key: false}\n  - {name: auth-token, folder_key: false}\n")
	if errs := set.Errors(); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	d, _ := set.Get("claude")
	if got, want := authKindNames(d), []string{"api-key", "auth-token", "oauth-token", "oauth-login"}; !reflect.DeepEqual(got, want) {
		t.Errorf("auth kinds = %v, want %v", got, want)
	}
	ak := authKind(t, d, "api-key")
	if !reflect.DeepEqual(ak.Vars, map[string]string{"ANTHROPIC_API_KEY": "ref"}) || ak.FolderKey {
		t.Errorf("api-key = %+v, want vars kept and folder_key false", ak)
	}
	if at := authKind(t, d, "auth-token"); !reflect.DeepEqual(at.Vars, map[string]string{"ANTHROPIC_AUTH_TOKEN": "ref"}) || at.FolderKey {
		t.Errorf("auth-token = %+v, want vars kept and folder_key false", at)
	}
	if d.FolderKeyFor("api-key") {
		t.Error("FolderKeyFor(api-key) should be false")
	}
	if ot := authKind(t, d, "oauth-token"); !reflect.DeepEqual(ot.Vars, map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "ref"}) {
		t.Errorf("oauth-token changed: %+v", ot)
	}
	if d.Source["auth_kinds"] != file {
		t.Errorf("source auth_kinds = %q, want %q", d.Source["auth_kinds"], file)
	}
}

func TestAuthKindsOverrideAppendsNewName(t *testing.T) {
	set, _ := loadClaudeOverride(t, "auth_kinds:\n  - {name: bedrock, vars: {AWS_BEARER_TOKEN_BEDROCK: ref}}\n")
	d, ok := set.Get("claude")
	if !ok {
		t.Fatalf("claude: %v", set.Errors())
	}
	if got, want := authKindNames(d), []string{"api-key", "auth-token", "oauth-token", "oauth-login", "bedrock"}; !reflect.DeepEqual(got, want) {
		t.Errorf("auth kinds = %v, want %v", got, want)
	}
}

func TestAuthKindsOverrideNullField(t *testing.T) {
	set, _ := loadClaudeOverride(t, "auth_kinds:\n  - {name: api-key, folder_key: null}\n")
	d, ok := set.Get("claude")
	if !ok {
		t.Fatalf("claude: %v", set.Errors())
	}
	ak := authKind(t, d, "api-key")
	if ak.FolderKey || !reflect.DeepEqual(ak.Vars, map[string]string{"ANTHROPIC_API_KEY": "ref"}) {
		t.Errorf("api-key = %+v, want folder_key removed and vars kept", ak)
	}
}

// Two entries with the same name apply in order; vars is a mapping, so it merges by
// key like any mapping.
func TestAuthKindsOverrideDupName(t *testing.T) {
	set, _ := loadClaudeOverride(t, "auth_kinds:\n  - {name: api-key, folder_key: false}\n  - {name: api-key, vars: {X_KEY: ref}}\n")
	d, ok := set.Get("claude")
	if !ok {
		t.Fatalf("claude: %v", set.Errors())
	}
	ak := authKind(t, d, "api-key")
	if ak.FolderKey || !reflect.DeepEqual(ak.Vars, map[string]string{"ANTHROPIC_API_KEY": "ref", "X_KEY": "ref"}) {
		t.Errorf("api-key = %+v, want vars ANTHROPIC_API_KEY and X_KEY, folder_key false", ak)
	}
	if n := len(d.AuthKinds); n != 4 {
		t.Errorf("auth kinds = %v, want 4", authKindNames(d))
	}
}

func TestAuthKindsOverrideMissingName(t *testing.T) {
	set, _ := loadClaudeOverride(t, "auth_kinds:\n  - {vars: {X_KEY: ref}}\n")
	if _, ok := set.Get("claude"); ok {
		t.Fatal("claude should fail to load with a nameless auth kind")
	}
	found := false
	for _, e := range set.Errors() {
		if e.Field == "auth_kinds" {
			found = true
		}
	}
	if !found {
		t.Errorf("errors %v should name auth_kinds", set.Errors())
	}
}
