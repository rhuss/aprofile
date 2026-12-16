package hooksets_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/hooksets"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 009: default-setup hook gap detection. The reader and the pure matching
// logic are table-driven (research R9); the doctor end-to-end tests live in
// internal/doctor/doctor_gaps_test.go.

// gapDefYAML declares an event-groups hook location like Claude Code's, with the
// default setup under the hermetic home.
const gapDefYAML = `name: gapdemo
binary: sh
wrapper_prefix: gapdemo
config_env:
  GAPDEMO_DIR: "."
default_config_location: "~/.gapdemo"
hooks:
  location: "settings.json#hooks"
  form: event-groups
`

func gapDef(t *testing.T) *harness.Definition {
	t.Helper()
	set := harness.LoadFromBytes(map[string][]byte{"gapdemo.yaml": []byte(gapDefYAML)})
	if errs := set.Errors(); len(errs) > 0 {
		t.Fatalf("definition errors: %v", errs)
	}
	def, _ := set.Get("gapdemo")
	return def
}

// writeDefaultSettings writes the default setup's settings.json.
func writeDefaultSettings(t *testing.T, def *harness.Definition, doc string) {
	t.Helper()
	path := def.DefaultPath(def.Hooks.File())
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, path, doc)
}

// T002: the default-setup reader decodes event groups into (event, matcher,
// command) triples; a missing file or key is an empty list, an empty-string
// matcher equals an absent one, repeated copies of one triple collapse.
func TestReadDefaultEntries(t *testing.T) {
	testutil.HermeticHome(t)
	def := gapDef(t)

	cases := []struct {
		name    string
		json    string
		want    []hooksets.HookEntry
		wantErr string
	}{
		{
			name: "missing file is an empty list",
			json: "",
			want: nil,
		},
		{
			name: "missing key is an empty list",
			json: `{"other": {}}`,
			want: nil,
		},
		{
			name: "whitespace-only file is an empty document",
			json: "  \n",
			want: nil,
		},
		{
			name: "null key is an empty list",
			json: `{"hooks": null}`,
			want: nil,
		},
		{
			name: "empty key is an empty list",
			json: `{"hooks": {}}`,
			want: nil,
		},
		{
			name: "event groups decode into triples",
			json: `{"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "rtk proxy \"$@\""}]}]}}`,
			want: []hooksets.HookEntry{{Event: "PreToolUse", Matcher: "Bash", Command: `rtk proxy "$@"`}},
		},
		{
			name: "no matcher group and several commands",
			json: `{"hooks": {"Stop": [{"hooks": [{"command": "a.sh"}, {"command": "b.sh"}]}]}}`,
			want: []hooksets.HookEntry{
				{Event: "Stop", Command: "a.sh"},
				{Event: "Stop", Command: "b.sh"},
			},
		},
		{
			name: "empty matcher equals absent matcher",
			json: `{"hooks": {"Stop": [{"matcher": "", "hooks": [{"command": "a.sh"}]}, {"hooks": [{"command": "a.sh"}]}]}}`,
			want: []hooksets.HookEntry{{Event: "Stop", Command: "a.sh"}},
		},
		{
			name: "repeated copies of one triple collapse",
			json: `{"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"command": "x"}]}, {"matcher": "Bash", "hooks": [{"command": "x"}]}]}}`,
			want: []hooksets.HookEntry{{Event: "PreToolUse", Matcher: "Bash", Command: "x"}},
		},
		{
			name: "two entries sharing a command under different matchers stay distinct",
			json: `{"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"command": "x"}]}, {"matcher": "Read", "hooks": [{"command": "x"}]}]}}`,
			want: []hooksets.HookEntry{
				{Event: "PreToolUse", Matcher: "Bash", Command: "x"},
				{Event: "PreToolUse", Matcher: "Read", Command: "x"},
			},
		},
		{
			name: "empty event key is not an entry",
			json: `{"hooks": {"": [{"hooks": [{"command": "x"}]}]}}`,
			want: nil,
		},
		{
			name:    "hooks key that is not an object of event groups is the error",
			json:    `{"hooks": "nope"}`,
			wantErr: "is not an object of event groups",
		},
		{
			name:    "malformed JSON is the error",
			json:    `{"hooks": {"PreToolUse": `,
			wantErr: "not valid JSON",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.json == "" {
				_ = os.Remove(def.DefaultPath(def.Hooks.File()))
			} else {
				writeDefaultSettings(t, def, tc.json)
			}
			got, err := hooksets.ReadDefaultEntries(def)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("ReadDefaultEntries error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ReadDefaultEntries: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("entries = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// T002: the profile-location reader has the same semantics as the default-setup
// reader, and reads through a link to the default setup.
func TestReadProfileEntries(t *testing.T) {
	testutil.HermeticHome(t)
	def := gapDef(t)
	writeDefaultSettings(t, def, `{"hooks": {"Stop": [{"hooks": [{"command": "a.sh"}]}]}}`)
	dir := t.TempDir()

	// No hook file of its own: an empty list.
	got, err := hooksets.ReadProfileEntries(def, dir)
	if err != nil || len(got) != 0 {
		t.Fatalf("missing profile hook location: %+v, %v", got, err)
	}

	// Its own file decodes the same way.
	testutil.WriteFile(t, filepath.Join(dir, "settings.json"), `{"hooks": {"Stop": [{"matcher": "X", "hooks": [{"command": "b.sh"}]}]}}`)
	got, err = hooksets.ReadProfileEntries(def, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []hooksets.HookEntry{{Event: "Stop", Matcher: "X", Command: "b.sh"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %+v, want %+v", got, want)
	}

	// A hook location linked to the default setup reads its entries (the edge
	// case: at content hand-linked, or an all profile).
	linked := t.TempDir()
	if err := os.Symlink(def.DefaultPath(def.Hooks.File()), filepath.Join(linked, "settings.json")); err != nil {
		t.Fatal(err)
	}
	got, err = hooksets.ReadProfileEntries(def, linked)
	if err != nil {
		t.Fatal(err)
	}
	want = []hooksets.HookEntry{{Event: "Stop", Command: "a.sh"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("linked entries = %+v, want %+v", got, want)
	}
}

// T006: coverage is decided per whole triple (FR-002): same event, matcher and
// command means covered, whoever placed it; a differing command or matcher is a
// different entry; an applying set covers; repeated default copies are one entry.
func TestGaps(t *testing.T) {
	def := gapDef(t)
	rtk := hooksets.HookEntry{Event: "PreToolUse", Matcher: "Bash", Command: `rtk proxy "$@"`}

	_, lib := library(t, map[string]string{
		"cover": `name: cover
bodies:
  gapdemo:
    PreToolUse:
      - matcher: Bash
        hooks: [{ type: command, command: "rtk proxy \"$@\"" }]
`,
		"other": `name: other
bodies:
  gapdemo:
    PreToolUse:
      - matcher: Bash
        hooks: [{ type: command, command: different.sh }]
`,
	})

	cases := []struct {
		name           string
		defaults       []hooksets.HookEntry
		profileEntries []hooksets.HookEntry
		applying       []*hooksets.Set
		want           []hooksets.HookEntry
	}{
		{
			name:     "uncovered default entry is a gap",
			defaults: []hooksets.HookEntry{rtk},
			want:     []hooksets.HookEntry{rtk},
		},
		{
			name:           "same triple in the profile covers, whoever placed it",
			defaults:       []hooksets.HookEntry{rtk},
			profileEntries: []hooksets.HookEntry{rtk},
			want:           nil,
		},
		{
			name:           "a differing command is a different entry",
			defaults:       []hooksets.HookEntry{rtk},
			profileEntries: []hooksets.HookEntry{{Event: "PreToolUse", Matcher: "Bash", Command: "edited.sh"}},
			want:           []hooksets.HookEntry{rtk},
		},
		{
			name:           "a differing matcher is a different entry",
			defaults:       []hooksets.HookEntry{rtk},
			profileEntries: []hooksets.HookEntry{{Event: "PreToolUse", Matcher: "Read", Command: rtk.Command}},
			want:           []hooksets.HookEntry{rtk},
		},
		{
			name:           "an absent matcher only covers an absent matcher",
			defaults:       []hooksets.HookEntry{{Event: "PreToolUse", Command: rtk.Command}},
			profileEntries: []hooksets.HookEntry{{Event: "PreToolUse", Matcher: "Bash", Command: rtk.Command}},
			want:           []hooksets.HookEntry{{Event: "PreToolUse", Command: rtk.Command}},
		},
		{
			name:     "an applying set that holds the entry covers",
			defaults: []hooksets.HookEntry{rtk},
			applying: []*hooksets.Set{lib["cover"]},
			want:     nil,
		},
		{
			name:     "an applying set with a different entry does not cover",
			defaults: []hooksets.HookEntry{rtk},
			applying: []*hooksets.Set{lib["other"]},
			want:     []hooksets.HookEntry{rtk},
		},
		{
			name:     "repeated default copies are one gap",
			defaults: []hooksets.HookEntry{rtk, rtk},
			want:     []hooksets.HookEntry{rtk},
		},
		{
			name: "an empty default setup has no gaps",
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := hooksets.Gaps(def, tc.defaults, tc.profileEntries, tc.applying, nil)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Gaps = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// ApplyingSets (T004): the named and every-profile sets of a profile, invalid
// sets excluded, at all none at all.
func TestApplyingSets(t *testing.T) {
	def := gapDef(t)
	_, lib := library(t, map[string]string{
		"named": `name: named
bodies:
  gapdemo:
    Stop: [{ hooks: [{ command: a.sh }] }]
`,
		"every": `name: every
every_profile: true
bodies:
  gapdemo:
    Stop: [{ hooks: [{ command: b.sh }] }]
`,
		"badform": `name: badform
bodies:
  gapdemo:
    files: [x.sh]
`,
	})

	named := profileFor("named", profile.ShareContent)
	named.HookSets = []string{"named"}
	applying, _ := hooksets.ApplyingSets(def, lib, named)
	if len(applying) != 2 || applying[0].Name != "every" || applying[1].Name != "named" {
		var names []string
		for _, s := range applying {
			names = append(names, s.Name)
		}
		t.Errorf("applying = %v, want [every named]", names)
	}

	// The named badform set is excluded: its body does not fit the form.
	mixed := profileFor("badform", profile.ShareContent)
	mixed.HookSets = []string{"badform"}
	applying, _ = hooksets.ApplyingSets(def, lib, mixed)
	if len(applying) != 1 || applying[0].Name != "every" {
		t.Errorf("invalid set should be excluded, got %+v", applying)
	}

	// At none only named sets apply; at all none do.
	atNone := profileFor("named", profile.ShareNone)
	atNone.HookSets = []string{"named"}
	applying, _ = hooksets.ApplyingSets(def, lib, atNone)
	if len(applying) != 1 || applying[0].Name != "named" {
		t.Errorf("none-level named set should apply, got %+v", applying)
	}
	atAll := profileFor("named", profile.ShareAll)
	atAll.HookSets = []string{"named"}
	applying, _ = hooksets.ApplyingSets(def, lib, atAll)
	if len(applying) != 0 {
		t.Errorf("no set applies at share level all, got %+v", applying)
	}
}

// profileFor builds a profile of the gapdemo harness at a share level.
func profileFor(name string, level profile.Share) *profile.Profile {
	return &profile.Profile{Harness: "gapdemo", Name: name, Share: level}
}

// T018/T020: stale and moot classification (FR-009, data-model "Finding
// kinds"): stale when the default setup no longer holds the entry, moot when it
// is covered or the profile can no longer receive gaps; moot wins when both
// match; an effective decline reports nothing; duplicates collapse.
func TestIneffectiveDeclines(t *testing.T) {
	def := gapDef(t)
	rtk := hooksets.HookEntry{Event: "PreToolUse", Matcher: "Bash", Command: "rtk-hook"}
	covered := hooksets.HookEntry{Event: "Stop", Command: "covered.sh"}

	_, lib := library(t, map[string]string{
		"cover": `name: cover
bodies:
  gapdemo:
    Stop: [{ hooks: [{ command: covered.sh }] }]
`,
	})

	cases := []struct {
		name           string
		defaults       []hooksets.HookEntry
		profileEntries []hooksets.HookEntry
		applying       []*hooksets.Set
		declines       []profile.Decline
		canReceive     bool
		want           []hooksets.Ineffective
	}{
		{
			name:       "effective decline reports nothing",
			defaults:   []hooksets.HookEntry{rtk},
			declines:   []profile.Decline{{Event: rtk.Event, Matcher: rtk.Matcher, Command: rtk.Command}},
			canReceive: true,
			want:       nil,
		},
		{
			name:       "stale when the default setup lost the entry",
			defaults:   []hooksets.HookEntry{rtk},
			declines:   []profile.Decline{{Event: "Stop", Command: "gone.sh"}},
			canReceive: true,
			want:       []hooksets.Ineffective{{Decline: profile.Decline{Event: "Stop", Command: "gone.sh"}, Kind: "stale"}},
		},
		{
			name:           "moot when the profile's location covers the entry",
			defaults:       []hooksets.HookEntry{covered},
			profileEntries: []hooksets.HookEntry{covered},
			declines:       []profile.Decline{{Event: covered.Event, Command: covered.Command}},
			canReceive:     true,
			want:           []hooksets.Ineffective{{Decline: profile.Decline{Event: covered.Event, Command: covered.Command}, Kind: "moot"}},
		},
		{
			name:       "moot when an applying set covers the entry",
			defaults:   []hooksets.HookEntry{covered},
			applying:   []*hooksets.Set{lib["cover"]},
			declines:   []profile.Decline{{Event: covered.Event, Command: covered.Command}},
			canReceive: true,
			want:       []hooksets.Ineffective{{Decline: profile.Decline{Event: covered.Event, Command: covered.Command}, Kind: "moot"}},
		},
		{
			name:       "moot when the profile can no longer receive gaps",
			defaults:   []hooksets.HookEntry{rtk},
			declines:   []profile.Decline{{Event: rtk.Event, Matcher: rtk.Matcher, Command: rtk.Command}},
			canReceive: false,
			want:       []hooksets.Ineffective{{Decline: profile.Decline{Event: rtk.Event, Matcher: rtk.Matcher, Command: rtk.Command}, Kind: "moot"}},
		},
		{
			// data-model: a decline matching both the stale and moot conditions
			// reports once, as moot (covered wins over the missing default entry).
			name:           "moot wins over stale when both match",
			profileEntries: []hooksets.HookEntry{covered},
			declines:       []profile.Decline{{Event: covered.Event, Command: covered.Command}},
			canReceive:     true,
			want:           []hooksets.Ineffective{{Decline: profile.Decline{Event: covered.Event, Command: covered.Command}, Kind: "moot"}},
		},
		{
			name:     "duplicate declines report once",
			defaults: []hooksets.HookEntry{},
			declines: []profile.Decline{
				{Event: "Stop", Command: "gone.sh"},
				{Event: "Stop", Command: "gone.sh"},
			},
			canReceive: true,
			want:       []hooksets.Ineffective{{Decline: profile.Decline{Event: "Stop", Command: "gone.sh"}, Kind: "stale"}},
		},
		{
			name:       "no declines, no findings",
			defaults:   []hooksets.HookEntry{rtk},
			canReceive: true,
			want:       nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := hooksets.IneffectiveDeclines(def, tc.defaults, tc.profileEntries, tc.applying, tc.declines, tc.canReceive)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("IneffectiveDeclines = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// T010: ShellQuote single-quotes values so a fix line pasted into a fresh shell
// passes the entry's values unchanged (SC-003).
func TestShellQuote(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain", `'plain'`},
		{"with space", `'with space'`},
		{`has 'single' quote`, `'has '\''single'\'' quote'`},
		{`rtk proxy "$@"`, `'rtk proxy "$@"'`},
		{"with `backtick`", `'with ` + "`" + `backtick` + "`" + `'`},
		{"", "''"},
	}
	for _, tc := range cases {
		if got := hooksets.ShellQuote(tc.in); got != tc.want {
			t.Errorf("ShellQuote(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
