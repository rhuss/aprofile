package export

import (
	"path/filepath"
	"slices"
	"sort"

	"github.com/rhuss/aprofile/internal/config"
	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/profile"
)

// Build walks the profile store and returns the document for the profiles
// marked for target (FR-005), built from the store's current state (never the
// registry). Paths are absolute: config_dir from the paths layout and
// wrapper_path from the one place that spells wrapper names
// (harness Set.WrapperName, research R4), the same computation the registry
// entry uses, so document and registry can never disagree.
//
// A profile that does not load, or whose harness has no definition, is left
// out: like sync (FR-022) keeping an unprocessable profile's registry entry
// unchanged, the document describes only what a sync can currently start, and
// such a profile is reported by sync's own problems either way.
func Build(store *profile.Store, set *harness.Set, paths *config.Paths, target string) (Document, error) {
	profiles, _, err := store.List()
	if err != nil {
		return Document{}, err
	}
	doc := Document{Version: DocumentVersion, Target: target}
	for _, p := range profiles {
		if !slices.Contains(p.ExportTo, target) {
			continue
		}
		wrapperName, ok := set.WrapperName(p.Harness, p.Name)
		if !ok {
			continue
		}
		dp := DProfile{
			Harness:     p.Harness,
			Name:        p.Name,
			Label:       p.DisplayLabel(),
			ConfigDir:   paths.ProfileConfigDir(p.Harness, p.Name),
			WrapperPath: filepath.Join(paths.BinDir, wrapperName),
			Yolo:        p.Yolo,
		}
		for _, f := range p.Flavors {
			// The flavor label is derived (contracts/export-targets.md): the
			// shared FlavorLabel helper is the single definition, so the document
			// and the registry entry can never drift.
			dp.Flavors = append(dp.Flavors, DFlavor{
				Name:  f.Name,
				Label: p.FlavorLabel(f),
				Yolo:  p.FlavorYolo(f),
			})
		}
		// The document's flavors are sorted here, by the builder itself
		// (FR-005 determinism; the store's load-time sorting is not relied on),
		// so Marshal's byte-identity promise holds whatever loads the profiles.
		sort.SliceStable(dp.Flavors, func(i, j int) bool { return dp.Flavors[i].Name < dp.Flavors[j].Name })
		doc.Profiles = append(doc.Profiles, dp)
	}
	sort.Slice(doc.Profiles, func(i, j int) bool {
		if doc.Profiles[i].Harness != doc.Profiles[j].Harness {
			return doc.Profiles[i].Harness < doc.Profiles[j].Harness
		}
		return doc.Profiles[i].Name < doc.Profiles[j].Name
	})
	return doc, nil
}
