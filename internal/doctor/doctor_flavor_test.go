package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
	"github.com/rhuss/aprofile/internal/wrapper"
)

// Feature 007 T029: doctor and flavors.

func flavorDoctor(t *testing.T, p *profile.Profile) (*config.Paths, *harness.Set, *profile.Store) {
	t.Helper()
	testutil.HermeticHome(t)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	set, err := harness.LoadBuiltins()
	if err != nil {
		t.Fatal(err)
	}
	store := profile.NewStore(paths)
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	return paths, set, store
}

func TestDoctorFlavorFitIssues(t *testing.T) {
	p := &profile.Profile{Harness: "claude", Name: "work", AuthKind: "oauth-login",
		Flavors: []profile.Flavor{{Name: "deep", Model: "opus", Effort: "turbo"}}}
	paths, set, store := flavorDoctor(t, p)
	fs, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	f := findingWith(fs, `flavor deep: effort "turbo" is ignored`)
	if f == nil {
		t.Fatalf("no flavor finding in %+v", fs)
	}
	if f.Severity != SeverityProblem || f.Profile != "claude/work" || f.Fix != "aprofile flavor edit claude/work deep --unset effort" {
		t.Errorf("finding = %+v", *f)
	}
}

func TestDoctorFlavorFolderOverrideInfo(t *testing.T) {
	p := &profile.Profile{Harness: "claude", Name: "work", AuthKind: "oauth-login", Share: profile.ShareContent,
		Flavors: []profile.Flavor{{Name: "deep", Env: []profile.ExtraEnvVar{{Name: "MAX_THINKING_TOKENS", Value: "1"}}}}}
	paths, set, store := flavorDoctor(t, p)
	cfg := paths.ProfileConfigDir("claude", "work")
	testutil.WriteFile(t, filepath.Join(cfg, "settings.json"), `{"env": {"MAX_THINKING_TOKENS": "9"}}`)
	fs, err := Run(paths, set, store)
	if err != nil {
		t.Fatal(err)
	}
	f := findingWith(fs, "flavor deep: settings.json also sets MAX_THINKING_TOKENS, whose value wins over the flavor's")
	if f == nil {
		t.Fatalf("no folder-override finding in %+v", fs)
	}
	// MAX_THINKING_TOKENS is the flavor's only setting: the fix removes the flavor,
	// because flavor edit refuses to empty it.
	if f.Severity != SeverityInfo || !strings.Contains(f.Fix, "aprofile flavor remove claude/work deep") {
		t.Errorf("finding = %+v", *f)
	}
}

// FR-020: a flavor change leaves the wrapper stale until sync writes it.
func TestDoctorWrapperStaleAfterFlavorChange(t *testing.T) {
	p := &profile.Profile{Harness: "claude", Name: "work", AuthKind: "oauth-login"}
	paths, set, store := flavorDoctor(t, p)
	def, _ := set.Get("claude")
	cfg := paths.ProfileConfigDir("claude", "work")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(p *profile.Profile) {
		s, err := wrapper.ExpectedWith(p, def, cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		testutil.WriteFile(t, filepath.Join(paths.BinDir, "claude-work"), s)
	}
	write(p)
	stale := `wrapper "claude-work" is stale`
	if fs, _ := Run(paths, set, store); findingWith(fs, stale) != nil {
		t.Fatal("a fresh wrapper is reported stale")
	}
	p.Flavors = []profile.Flavor{{Name: "deep", Effort: "high"}}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	if fs, _ := Run(paths, set, store); findingWith(fs, stale) == nil {
		t.Error("the wrapper is not reported stale after a flavor change")
	}
	write(p)
	if fs, _ := Run(paths, set, store); findingWith(fs, stale) != nil {
		t.Error("the wrapper is still stale after it was rewritten")
	}
	p.Yolo = true
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	if fs, _ := Run(paths, set, store); findingWith(fs, stale) == nil {
		t.Error("the wrapper is not reported stale after a yolo change")
	}
}
