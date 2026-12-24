package hooksets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
)

// Spec 009: default-setup hook gap detection. A hook entry is the whole triple
// (event, matcher, command) of an event-groups hook location; coverage is decided
// per triple by exact string equality, never through the managed-hooks record
// (FR-002). A decline silences exactly one profile's gap finding for one triple
// and changes nothing else (FR-006): sync, set placement and the record are
// untouched.

// HookEntry is one entry of an event-groups hook location: event, matcher and
// command, the unit of gap detection (spec 009, data-model "HookEntry"). An empty
// matcher means the entry has none; absent and empty match as the same
// no-matcher. Identity is the whole triple, compared by string equality.
type HookEntry struct {
	Event   string
	Matcher string
	Command string
}

// ReadDefaultEntries reads the default setup's hook entries for a harness with an
// event-groups hook location: every (event, matcher, command) triple of
// def.DefaultPath(def.Hooks.File()) at key def.Hooks.Key(), deduplicated. A
// missing file or key is an empty list (an empty hook location is the normal
// state, not a gap); malformed JSON is the returned error, never a panic (FR-002).
func ReadDefaultEntries(def *harness.Definition) ([]HookEntry, error) {
	return readEntries(def, def.DefaultPath(def.Hooks.File()))
}

// ReadProfileEntries reads a profile's hook location with the same semantics as
// ReadDefaultEntries: whatever the location holds counts as coverage, no matter
// who placed it, link or file (FR-002).
func ReadProfileEntries(def *harness.Definition, configDir string) ([]HookEntry, error) {
	return readEntries(def, filepath.Join(configDir, filepath.FromSlash(def.Hooks.File())))
}

// readEntries decodes one event-groups hook location: the file at path, key
// def.Hooks.Key(). A harness without an event-groups hook location has no entry
// triples (FR-004); a missing file or key is an empty list. A whitespace-only
// file is an empty document, as PlanHooks reads it.
func readEntries(def *harness.Definition, path string) ([]HookEntry, error) {
	if def.Hooks == nil || def.Hooks.Form != harness.HookFormEventGroups {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	key := def.Hooks.Key()
	raw, ok := doc[key]
	if !ok || len(bytes.TrimSpace(raw)) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var events map[string][]json.RawMessage
	if err := json.Unmarshal(raw, &events); err != nil {
		return nil, fmt.Errorf("%s: %q is not an object of event groups: %w", path, key, err)
	}
	var out []HookEntry
	seen := map[HookEntry]bool{}
	for _, ev := range sortedKeys(events) {
		if ev == "" {
			continue // an empty event key is not a declinable entry (data-model: Event non-empty)
		}
		for _, g := range events[ev] {
			matcher := matcherOf(g)
			for _, c := range commandsOf(g) {
				e := HookEntry{Event: ev, Matcher: matcher, Command: c}
				if !seen[e] {
					seen[e] = true
					out = append(out, e)
				}
			}
		}
	}
	return out, nil
}

// setEntries returns the hook entries an applying set holds for the definition's
// harness, the same triples the reader decodes.
func setEntries(def *harness.Definition, s *Set) []HookEntry {
	b, ok := s.Bodies[def.Name]
	if !ok || b.Events == nil {
		return nil
	}
	var out []HookEntry
	for _, ev := range b.EventNames() {
		if ev == "" {
			continue // an empty event key is not a declinable entry (data-model: Event non-empty)
		}
		for _, g := range b.Events[ev] {
			matcher := matcherOf(g)
			for _, c := range commandsOf(g) {
				out = append(out, HookEntry{Event: ev, Matcher: matcher, Command: c})
			}
		}
	}
	return out
}

// coveredEntries collects the triples that cover a profile: its own hook location
// plus the bodies of the applying sets (FR-002: an entry is covered when the
// location holds it, whoever placed it, or when an applying set holds it).
func coveredEntries(def *harness.Definition, profileEntries []HookEntry, applying []*Set) map[HookEntry]bool {
	covered := map[HookEntry]bool{}
	for _, e := range profileEntries {
		covered[e] = true
	}
	for _, s := range applying {
		for _, e := range setEntries(def, s) {
			covered[e] = true
		}
	}
	return covered
}

// Gaps returns the default-setup entries the profile does not carry: each
// default entry that is neither held by the profile's hook location nor by an
// applying set, minus the declined ones (FR-001, FR-002, FR-006). The result
// keeps the default entries' order and is deduplicated per triple.
func Gaps(def *harness.Definition, defaultEntries, profileEntries []HookEntry, applying []*Set, declines []profile.Decline) []HookEntry {
	covered := coveredEntries(def, profileEntries, applying)
	declined := map[HookEntry]bool{}
	for _, d := range declines {
		declined[HookEntry{Event: d.Event, Matcher: d.Matcher, Command: d.Command}] = true
	}
	var out []HookEntry
	seen := map[HookEntry]bool{}
	for _, e := range defaultEntries {
		if covered[e] || declined[e] || seen[e] {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	return out
}

// Ineffective is a decline that no longer serves its purpose: stale (the default
// setup no longer holds the entry) or moot (the entry is covered, or the profile
// can no longer receive gap findings per FR-004). A decline matching both
// conditions reports as moot (data-model "Finding kinds").
type Ineffective struct {
	Decline profile.Decline
	Kind    string // "stale" or "moot"
}

// IneffectiveDeclines returns every recorded decline that is ineffective, one
// entry per decline, deduplicated (FR-009). canReceiveGaps is the FR-004 guard
// (content level and an event-groups hook location): when it is false every
// decline is moot, whatever the entries hold, and def is not consulted.
func IneffectiveDeclines(def *harness.Definition, defaultEntries, profileEntries []HookEntry, applying []*Set, declines []profile.Decline, canReceiveGaps bool) []Ineffective {
	if len(declines) == 0 {
		return nil
	}
	var out []Ineffective
	seen := map[profile.Decline]bool{}
	var covered map[HookEntry]bool
	var inDefault map[HookEntry]bool
	for _, d := range declines {
		if seen[d] {
			continue
		}
		seen[d] = true
		if !canReceiveGaps {
			// The profile can no longer receive gap findings (FR-004): the
			// decline could never silence one (US3 scenario 4).
			out = append(out, Ineffective{Decline: d, Kind: "moot"})
			continue
		}
		if covered == nil {
			covered = coveredEntries(def, profileEntries, applying)
			inDefault = map[HookEntry]bool{}
			for _, e := range defaultEntries {
				inDefault[e] = true
			}
		}
		entry := HookEntry{Event: d.Event, Matcher: d.Matcher, Command: d.Command}
		switch {
		case covered[entry]:
			// Moot wins over stale when both match (data-model "Finding kinds").
			out = append(out, Ineffective{Decline: d, Kind: "moot"})
		case !inDefault[entry]:
			out = append(out, Ineffective{Decline: d, Kind: "stale"})
		}
	}
	return out
}

// ShellQuote quotes v for a POSIX shell (FR-003, SC-003): single quotes around
// the whole value, a single quote inside closed, escaped and reopened, so a fix line
// pasted into a fresh shell passes the entry's values exactly as the settings file
// holds them.
func ShellQuote(v string) string {
	return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
}

// DeclineCommand renders the hook-sets decline invocation for a profile and a
// default-setup entry, the command doctor prints as a gap finding's fix line
// (FR-003): values shell-quoted, the matcher flag omitted when the entry has none.
func DeclineCommand(id string, e HookEntry) string {
	return declineCmd("decline", id, e)
}

// UndeclineCommand renders the matching hook-sets undecline invocation, the fix
// line of a stale or moot decline finding (FR-009).
func UndeclineCommand(id string, d profile.Decline) string {
	return declineCmd("undecline", id, HookEntry{Event: d.Event, Matcher: d.Matcher, Command: d.Command})
}

func declineCmd(op, id string, e HookEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "aprofile hook-sets %s %s --event %s", op, id, ShellQuote(e.Event))
	if e.Matcher != "" {
		fmt.Fprintf(&b, " --matcher %s", ShellQuote(e.Matcher))
	}
	fmt.Fprintf(&b, " --command %s", ShellQuote(e.Command))
	return b.String()
}

// EntryText names an entry in a finding message: event, matcher when present,
// and the command in double quotes.
func EntryText(e HookEntry) string {
	if e.Matcher == "" {
		return fmt.Sprintf("%s %q", e.Event, e.Command)
	}
	return fmt.Sprintf("%s %s %q", e.Event, e.Matcher, e.Command)
}
