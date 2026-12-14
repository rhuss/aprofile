package export_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/export"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Feature 008 T006: the version-1 export document (FR-005): exact shape, only the
// profiles marked for the target, deterministic bytes, and none of the fields a
// target must never see.

func mustPtr(b bool) *bool { return &b }

// openStore builds the store/set/paths triple for the current hermetic home
// without recreating the fixtures (the determinism test reloads through it).
func openStore(t *testing.T) (*profile.Store, *harness.Set, *config.Paths) {
	t.Helper()
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	set, err := harness.LoadBuiltins()
	if err != nil {
		t.Fatal(err)
	}
	return profile.NewStore(paths), set, paths
}

func exportStore(t *testing.T) (*profile.Store, *harness.Set, *config.Paths) {
	t.Helper()
	testutil.HermeticHome(t)
	store, set, paths := openStore(t)
	save := func(p *profile.Profile) {
		t.Helper()
		if err := store.Save(p); err != nil {
			t.Fatalf("save %s: %v", p.ID(), err)
		}
	}
	save(&profile.Profile{Harness: "claude", Name: "work", Label: "Work", AuthKind: "oauth-login", Model: "sonnet",
		ExportTo: []string{"corgi"},
		Flavors: []profile.Flavor{
			{Name: "deep", Model: "opus", Effort: "high", Env: []profile.ExtraEnvVar{{Name: "MAX_TOK", Value: "32000", Literal: true}}},
			{Name: "quick", Yolo: mustPtr(true)},
		}})
	save(&profile.Profile{Harness: "claude", Name: "vertex-old", Label: "Old", Model: "vertex-pro", ExportTo: []string{"backup"}})
	save(&profile.Profile{Harness: "codex", Name: "private", Yolo: true, ExportTo: []string{"corgi", "herdr"},
		Flavors: []profile.Flavor{{Name: "careful", Yolo: mustPtr(false)}}})
	return store, set, paths
}

func buildDoc(t *testing.T, store *profile.Store, set *harness.Set, paths *config.Paths, target string) []byte {
	t.Helper()
	doc, err := export.Build(store, set, paths, target)
	if err != nil {
		t.Fatalf("Build(%q): %v", target, err)
	}
	data, err := export.Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return data
}

// sortedKeys returns the JSON object's keys, sorted, to assert the exact field
// set.
func sortedKeys(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("not an object: %v (%s)", err, raw)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return strings.Join(keys, ",")
}

func TestDocumentShape(t *testing.T) {
	store, set, paths := exportStore(t)
	data := buildDoc(t, store, set, paths, "corgi")
	str := string(data)

	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, data)
	}
	if got := sortedKeys(t, data); got != "profiles,target,version" {
		t.Errorf("top-level keys = %s, want profiles,target,version\n%s", got, data)
	}
	var version int
	var target string
	json.Unmarshal(top["version"], &version)
	json.Unmarshal(top["target"], &target)
	if version != 1 || target != "corgi" {
		t.Errorf("version/target = %d/%q, want 1/corgi", version, target)
	}

	var profs []json.RawMessage
	if err := json.Unmarshal(top["profiles"], &profs); err != nil || len(profs) != 2 {
		t.Fatalf("profiles = %d entries (%v), want the two profiles marked for corgi\n%s", len(profs), err, data)
	}
	if got := sortedKeys(t, profs[0]); got != "config_dir,flavors,harness,label,name,wrapper_path,yolo" {
		t.Errorf("profile keys = %s, want exactly harness, name, label, config_dir, wrapper_path, yolo, flavors\n%s", got, data)
	}
	// Fixed key order (struct order, research R5): within the first profile, each
	// key must appear after the one before it.
	last := 0
	for _, key := range []string{`"harness":`, `"name":`, `"label":`, `"config_dir":`, `"wrapper_path":`, `"yolo":`, `"flavors":`} {
		i := strings.Index(str, key)
		if i < 0 || i < last {
			t.Errorf("key order broken at %s (found at %d, previous at %d):\n%s", key, i, last, data)
			break
		}
		last = i
	}
	if !strings.Contains(str, `"harness": "claude"`+","+"\n") && !strings.Contains(str, `"harness": "claude"`) {
		t.Errorf("first profile is not claude/work:\n%s", data)
	}
	if !strings.Contains(str, `"label": "Work"`) {
		t.Errorf("profile label missing:\n%s", data)
	}
	if !strings.Contains(str, `"config_dir": "`+paths.ProfileConfigDir("claude", "work")+`"`) {
		t.Errorf("config_dir is not the absolute profile dir:\n%s", data)
	}
	if !strings.Contains(str, `"wrapper_path": "`+paths.BinDir+"/claude-work"+`"`) {
		t.Errorf("wrapper_path is not the absolute wrapper path:\n%s", data)
	}

	var flavors []json.RawMessage
	var flavorList []struct {
		Name  string `json:"name"`
		Label string `json:"label"`
		Yolo  bool   `json:"yolo"`
	}
	if err := json.Unmarshal(profs[0], &struct {
		Flavors *[]json.RawMessage `json:"flavors"`
	}{Flavors: &flavors}); err != nil {
		t.Fatal(err)
	}
	if len(flavors) != 2 {
		t.Fatalf("work flavors = %d, want 2 (deep, quick)\n%s", len(flavors), data)
	}
	for _, f := range flavors {
		if got := sortedKeys(t, f); got != "label,name,yolo" {
			t.Errorf("flavor keys = %s, want exactly name, label, yolo\n%s", got, f)
		}
	}
	json.Unmarshal(profs[0], &struct {
		Flavors *[]struct {
			Name  string `json:"name"`
			Label string `json:"label"`
			Yolo  bool   `json:"yolo"`
		} `json:"flavors"`
	}{Flavors: &flavorList})
	if flavorList[0].Name != "deep" || flavorList[1].Name != "quick" {
		t.Errorf("flavors not sorted by name: %+v", flavorList)
	}
	// The flavor label is derived (contracts/export-targets.md): profile display
	// label plus the flavor name.
	if flavorList[0].Label != "deep · Work" {
		t.Errorf("deep label = %q, want \"deep · Work\"", flavorList[0].Label)
	}
}

func TestDocumentOrderedByHarnessThenName(t *testing.T) {
	store, set, paths := newDocStore(t)
	data := string(buildDoc(t, store, set, paths, "corgi"))
	if strings.Index(data, `"harness": "claude"`) > strings.Index(data, `"harness": "codex"`) {
		t.Errorf("profiles not ordered by harness:\n%s", data)
	}
	// Within claude: beta before work (by name); codex/private comes later.
	iBeta := strings.Index(data, `"name": "beta"`)
	iWork := strings.Index(data, `"name": "work"`)
	iPrivate := strings.Index(data, `"name": "private"`)
	if iBeta < 0 || iWork < 0 || iPrivate < 0 || !(iBeta < iWork && iWork < iPrivate) {
		t.Errorf("profiles not ordered by harness then name (beta, work, private):\n%s", data)
	}
}

func TestDocumentDeterministic(t *testing.T) {
	store, set, paths := exportStore(t)
	first := buildDoc(t, store, set, paths, "corgi")
	second := buildDoc(t, store, set, paths, "corgi")
	if !bytes.Equal(first, second) {
		t.Error("two builds of the same state differ")
	}
	// Also after a store reload (a fresh Store reads the same files).
	store2, _, paths2 := openStore(t)
	re := buildDoc(t, store2, set, paths2, "corgi")
	if !bytes.Equal(first, re) {
		t.Errorf("rebuild after reload differs:\n%s\n%s", first, re)
	}
}

func TestDocumentOnlyMarkedProfilesPerTarget(t *testing.T) {
	store, set, paths := exportStore(t)
	corgi := string(buildDoc(t, store, set, paths, "corgi"))
	herdr := string(buildDoc(t, store, set, paths, "herdr"))
	backup := string(buildDoc(t, store, set, paths, "backup"))
	proof := string(buildDoc(t, store, set, paths, "proof"))

	if !strings.Contains(corgi, `"target": "corgi"`) || !strings.Contains(backup, `"target": "backup"`) {
		t.Error("a document does not name its own target")
	}
	if !strings.Contains(corgi, `"name": "work"`) || !strings.Contains(corgi, `"name": "private"`) {
		t.Errorf("corgi document misses a marked profile:\n%s", corgi)
	}
	if strings.Contains(corgi, "vertex-old") {
		t.Errorf("an unmarked profile reached the corgi document:\n%s", corgi)
	}
	// A profile marked for two targets appears in both documents and in no
	// other's.
	if !strings.Contains(herdr, `"name": "private"`) {
		t.Errorf("codex/private is marked for herdr but absent:\n%s", herdr)
	}
	if !strings.Contains(backup, `"name": "vertex-old"`) || strings.Contains(backup, `"name": "work"`) {
		t.Errorf("backup document has the wrong membership:\n%s", backup)
	}
	if strings.Contains(proof, `"name": "private"`) || strings.Contains(proof, `"name": "work"`) {
		t.Errorf("unmarked profiles reached the proof document:\n%s", proof)
	}
	// A target with nothing marked gets a valid empty document (FR-006, US2 AS4:
	// the empty document is what lets a target remove what it placed).
	if !strings.Contains(proof, `"profiles": []`) {
		t.Errorf("empty document lacks an empty profiles array:\n%s", proof)
	}
}

func TestDocumentEscapingVerbatim(t *testing.T) {
	testutil.HermeticHome(t)
	store, set, paths := openStore(t)
	if err := store.Save(&profile.Profile{Harness: "claude", Name: "quoted", Label: `He said "naïve"`, ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	data := string(buildDoc(t, store, set, paths, "t"))
	if !strings.Contains(data, `"label": "He said \"naïve\""`) {
		t.Errorf("label not verbatim (quote escaped for JSON, non-ASCII as UTF-8):\n%s", data)
	}
	if strings.Contains(data, `u00ef`) {
		t.Errorf("non-ASCII label escaped as \\u00ef; SetEscapeHTML(false) keeps UTF-8:\n%s", data)
	}
}

func TestDocumentNoForbiddenFields(t *testing.T) {
	testutil.HermeticHome(t)
	store, set, paths := openStore(t)
	if err := store.Save(&profile.Profile{
		Harness: "claude", Name: "pp", Label: "L",
		Model: "xyz-flight-model", Endpoint: "https://xyz.example/v1", Color: "red", Icon: "⚡",
		AuthKind: "oauth-login", Share: profile.ShareNone, HistoryGroup: "crew", HerdrAgent: "agent-x",
		ExtraEnv: []profile.ExtraEnvVar{{Name: "TOKENVAL", Value: "hunter2", Literal: true}},
		Flavors:  []profile.Flavor{{Name: "deep", Model: "xyz-deep-model", Effort: "high"}},
		ExportTo: []string{"t"},
	}); err != nil {
		t.Fatal(err)
	}
	data := string(buildDoc(t, store, set, paths, "t"))
	// No secret value or secret-bearing setting value reaches the bytes.
	for _, forbidden := range []string{"hunter2", "TOKENVAL", "xyz-flight-model", "xyz-deep-model", "xyz.example", "oauth"} {
		if strings.Contains(data, forbidden) {
			t.Errorf("document contains the leaked value %q (FR-005, Principle IV):\n%s", forbidden, data)
		}
	}
	// The profile objects carry no key beyond the seven allowed ones, so no
	// forbidden field exists anywhere (a substring scan would false-positive on
	// the config_dir path, which contains ".local/share").
	var doc struct {
		Profiles []map[string]json.RawMessage `json:"profiles"`
	}
	if err := json.Unmarshal([]byte(data), &doc); err != nil || len(doc.Profiles) != 1 {
		t.Fatalf("document did not parse to one profile: %v\n%s", err, data)
	}
	if got := sortedKeys(t, mustJSON(t, doc.Profiles[0])); got != "config_dir,flavors,harness,label,name,wrapper_path,yolo" {
		t.Errorf("profile keys = %s, want exactly the seven allowed fields\n%s", got, data)
	}
}

func mustJSON(t *testing.T, m map[string]json.RawMessage) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestDocumentEffectiveYolo(t *testing.T) {
	store, set, paths := exportStore(t)
	data := buildDoc(t, store, set, paths, "corgi")
	var doc struct {
		Profiles []struct {
			Name    string `json:"name"`
			Yolo    bool   `json:"yolo"`
			Flavors []struct {
				Name string `json:"name"`
				Yolo bool   `json:"yolo"`
			} `json:"flavors"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, data)
	}
	var found bool
	for _, p := range doc.Profiles {
		if p.Name != "private" {
			continue
		}
		found = true
		// codex/private: yolo on, its careful flavor turns it off explicitly, so
		// the flavor's effective yolo is false (Profile.FlavorYolo, research R8).
		if !p.Yolo || len(p.Flavors) != 1 || p.Flavors[0].Yolo {
			t.Errorf("effective yolo wrong: profile=%v flavor=%+v (want profile true, careful false)", p.Yolo, p.Flavors)
		}
	}
	if !found {
		t.Fatalf("codex/private missing:\n%s", data)
	}
}

// newDocStore is the shape fixture of exportStore plus a second claude profile,
// to make the within-harness name ordering observable.
func newDocStore(t *testing.T) (*profile.Store, *harness.Set, *config.Paths) {
	store, set, paths := exportStore(t)
	if err := store.Save(&profile.Profile{Harness: "claude", Name: "beta", ExportTo: []string{"corgi"}}); err != nil {
		t.Fatal(err)
	}
	return store, set, paths
}

// A marked profile without flavors serializes an empty flavors array, never
// null: adapters diffing a stored copy of their last push depend on the stable
// shape (Marshal's normalization).
func TestDocumentFlavorlessProfileEmptyArray(t *testing.T) {
	testutil.HermeticHome(t)
	store, set, paths := openStore(t)
	if err := store.Save(&profile.Profile{Harness: "claude", Name: "bare", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	data := buildDoc(t, store, set, paths, "t")
	if !strings.Contains(string(data), `"flavors": []`) {
		t.Errorf("flavorless profile must carry an empty array:\n%s", data)
	}
	if strings.Contains(string(data), `"flavors": null`) {
		t.Errorf("flavorless profile serialized as null:\n%s", data)
	}
}

// A marked profile whose harness has no definition is left out of the document:
// it describes only what a sync can currently start (Build's skip rule).
func TestBuildSkipsProfileWithoutDefinition(t *testing.T) {
	testutil.HermeticHome(t)
	store, set, paths := openStore(t)
	if err := store.Save(&profile.Profile{Harness: "ghost", Name: "spooky", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(&profile.Profile{Harness: "claude", Name: "work", ExportTo: []string{"t"}}); err != nil {
		t.Fatal(err)
	}
	data := buildDoc(t, store, set, paths, "t")
	var doc struct {
		Profiles []struct {
			Harness string `json:"harness"`
			Name    string `json:"name"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, data)
	}
	if len(doc.Profiles) != 1 || doc.Profiles[0].Harness != "claude" || doc.Profiles[0].Name != "work" {
		t.Errorf("profiles = %+v, want only the defined harness's marked profile\n%s", doc.Profiles, data)
	}
	if strings.Contains(string(data), "spooky") || strings.Contains(string(data), "ghost") {
		t.Errorf("the undefined-harness profile reached the document:\n%s", data)
	}
}
