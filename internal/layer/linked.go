package layer

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
)

// Linked parents (spec 010): a symbolic link between a profile's config dir and an
// entry below it. Everything below such a link belongs to another place (often the
// default setup), so aprofile neither reads it as the profile's nor writes there.

// LinkedParent is one link above at least one entry the definition names.
type LinkedParent struct {
	Rel    string // slash-separated path of the link, relative to the config dir
	Target string // what the link points at, as stored
}

// HistoryMode says how the links of history entries are meant. The zero value is an
// isolated profile, whose history entries are private.
type HistoryMode struct {
	// Member is true for a member of a history group, and while history entries are
	// left alone (PlanOptions.SkipHistory): their links are intended.
	Member bool
	// Store is the store of the profile's group, when known: the planner itself
	// removes a link into it from an entry that is not history (any more).
	Store HistoryStore
}

// HistoryOf is the mode of a stored profile when its group store is not at hand. A
// nil profile is isolated.
func HistoryOf(p *profile.Profile) HistoryMode {
	return HistoryMode{Member: p != nil && p.HistoryGroup != ""}
}

// historyMode is the mode a plan with these options uses.
func (o PlanOptions) historyMode() HistoryMode {
	return HistoryMode{Member: o.SkipHistory || o.HistoryStore != nil, Store: o.HistoryStore}
}

// HistoryMode is the mode a preparation with these options uses.
func (o PrepareOptions) HistoryMode() HistoryMode {
	return HistoryMode{Member: o.SkipHistory || o.HistoryStore != nil, Store: o.HistoryStore}
}

// Leaks reports whether a link at rel, which holds other entries, is not one the
// profile has on purpose: the link of an unclassified container or of a private
// entry leaks; a borrowable entry's link and a history link of a group member are
// handled by the entry's own rule.
func (h HistoryMode) Leaks(def *harness.Definition, rel, target string) bool {
	res := Classify(def, rel)
	if res.Unclassified {
		return true
	}
	if !private(res.Layer) || (res.Rule.History && h.Member) {
		return false
	}
	if h.Store != nil && h.Store.IsHome() {
		return true // the link holds other entries, so it was never history: the default setup's
	}
	return res.Rule.IsGlob() || !linksIntoStore(h.Store, res.Rule, rel, target)
}

// linksIntoStore reports whether the link of an entry that is not history leads to
// the entry's place in the group store hs. The home store is the default setup,
// where only a state entry can have been history: a borrowable entry's link there is
// the share level's own, and any other private link there is a leak that only
// --fix-links replaces (spec 002).
func linksIntoStore(hs HistoryStore, rule *harness.EntryRule, rel, target string) bool {
	return hs != nil && samePath(target, hs.EntryPath(rel)) && (!hs.IsHome() || rule.Layer == harness.LayerState)
}

// FirstLink returns the first symbolic link strictly above the profile-relative
// path rel and below configDir. configDir itself and rel itself do not count.
func FirstLink(configDir, rel string) (link, target string, ok bool) {
	cur := configDir
	segs := strings.Split(path.Clean(filepath.ToSlash(rel)), "/")
	for i := range segs[:len(segs)-1] {
		cur = filepath.Join(cur, segs[i])
		c := inspect(cur)
		if !c.exists {
			return "", "", false
		}
		if c.link {
			return strings.Join(segs[:i+1], "/"), c.target, true
		}
	}
	return "", "", false
}

// RepairedDirs lists the directories whose leaking link the steps replace with an
// empty directory. The entries below them are missing afterwards, not removed by hand.
func RepairedDirs(steps []Step) []string {
	var out []string
	for _, s := range steps {
		if s.Kind == StepFixLink && s.IsDir {
			out = append(out, s.Entry)
		}
	}
	return out
}

// BelowIntendedLink reports whether the entry rel of a classification rule lies
// below a directory the profile links on purpose: nothing is written for it (FR-005).
// The loader allows no rule below a history entry, so the history group does not
// matter.
func BelowIntendedLink(def *harness.Definition, configDir, rel string) bool {
	link, target, ok := FirstLink(configDir, rel)
	return ok && !HistoryMode{}.Leaks(def, link, target)
}

// namedPaths lists every path the definition names below a config dir: the
// classification rules, the hook, MCP and folder launch locations, the config
// patches and the feature locations. A glob rule counts with its pattern, so the
// directories above it are the ones above the pattern.
func namedPaths(def *harness.Definition) []string {
	var out []string
	add := func(p string) {
		if p != "" {
			out = append(out, p)
		}
	}
	for _, r := range def.Classification {
		add(r.Path())
	}
	if def.Hooks != nil {
		add(def.Hooks.File())
	}
	add(def.MCP.File())
	if fl := def.FolderLaunch; fl != nil {
		add(fl.EnvFile())
		if fl.KeyCommand != nil {
			add(fl.KeyCommand.File())
		}
	}
	for _, cp := range def.ConfigPatches {
		add(cp.File)
	}
	for _, l := range def.FeatureLocations() {
		add(l.File)
	}
	return out
}

// LeakingParents returns the linked parents of a profile config dir that are not
// intended, sorted by path, each once. When several components of a path are links,
// only the first one below the config dir counts.
func LeakingParents(def *harness.Definition, configDir string, hist HistoryMode) []LinkedParent {
	var out []LinkedParent
	seen := map[string]bool{}
	for _, p := range namedPaths(def) {
		link, target, ok := FirstLink(configDir, p)
		if !ok || seen[link] {
			continue
		}
		seen[link] = true
		if hist.Leaks(def, link, target) {
			out = append(out, LinkedParent{Rel: link, Target: target})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out
}

// CheckParents refuses command for a config dir (<...>/<harness>/<name>) with a
// leaking parent, naming the link and the fix (FR-006). Callers run it before their
// first write or prompt. A nil profile means that the config dir has none yet:
// sync does not visit it, so the link has to be removed by hand.
func CheckParents(def *harness.Definition, p *profile.Profile, configDir string, hist HistoryMode, command string) error {
	parents := LeakingParents(def, configDir, hist)
	if len(parents) == 0 {
		return nil
	}
	lp := parents[0]
	fix := "run: aprofile sync --fix-links"
	if p == nil {
		fix = fmt.Sprintf("remove the link %s by hand (its target is not touched)", filepath.Join(configDir, filepath.FromSlash(lp.Rel)))
	}
	return fmt.Errorf("profile %s/%s: %s is a link -> %s, so %s would write outside the profile; nothing changed; %s",
		def.Name, filepath.Base(configDir), lp.Rel, lp.Target, command, fix)
}

// Below reports whether the profile-relative path rel lies strictly below dir.
func Below(rel, dir string) bool { return strings.HasPrefix(filepath.ToSlash(rel), dir+"/") }

// belowRoot returns path relative to root in slash form, or ok=false when it is
// root itself or lies outside it.
func belowRoot(root, path string) (string, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	return rel, rel != "." && rel != ".." && !strings.HasPrefix(rel, "../")
}

// CheckPath refuses a write at path when a directory between the config dir root and
// path is a link. It runs right before the write, so a parent that became a link
// after the write was planned is caught (FR-002). A path outside root (a backup, a
// group store) is not checked; an empty root is a mistake of the caller.
func CheckPath(root, path string) error {
	if root == "" {
		return fmt.Errorf("%s: no config dir given to check the path against (a bug in aprofile)", path)
	}
	rel, ok := belowRoot(root, path)
	if !ok {
		return nil
	}
	if link, _, linked := FirstLink(root, rel); linked {
		return fmt.Errorf("%s: %s became a link; nothing is written through it", path, link)
	}
	return nil
}

// WriteFileGuarded is config.WriteFileAtomic for a file of the config dir root that
// is refused below a link.
func WriteFileGuarded(root, path string, data []byte, mode os.FileMode) error {
	if err := CheckPath(root, path); err != nil {
		return err
	}
	return config.WriteFileAtomic(path, data, mode)
}

// MkdirAllGuarded is os.MkdirAll for a directory of the config dir root that is
// refused below a link.
func MkdirAllGuarded(root, path string, mode os.FileMode) error {
	if err := CheckPath(root, path); err != nil {
		return err
	}
	return os.MkdirAll(path, mode)
}

// RemoveAllGuarded is os.RemoveAll for an entry of the config dir root that is
// refused below a link. An entry that is itself a link is removed, never its target.
func RemoveAllGuarded(root, path string) error {
	if err := CheckPath(root, path); err != nil {
		return err
	}
	return os.RemoveAll(path)
}
