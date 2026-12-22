package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/launch"
)

// copyLaunchSource presents source settings before aprofile's placements, without
// mutating the source. replaced tracks exactly what the copy wrote in the target:
// nil keys mean a whole file; nonempty keys mean only those mixed-file subtrees.
type copyLaunchSource struct {
	restored map[string][]byte
	replaced map[string][]string
}

// newCopyLaunchSource reads the source profile's settings as they are without
// the entries aprofile placed (launch.WithoutPlacements): the target sync places
// its own afresh and captures the genuine source values as its recovery data.
func newCopyLaunchSource(def *harness.Definition, srcDir, recordPath string) (*copyLaunchSource, error) {
	rec, err := launch.Load(recordPath)
	if err != nil {
		return nil, err
	}
	restored, err := launch.WithoutPlacements(def, launch.ReadDocFor(def, srcDir, rec), rec)
	if err != nil {
		return nil, fmt.Errorf("restore source settings for copy: %w", err)
	}
	return &copyLaunchSource{restored: restored}, nil
}

func (s *copyLaunchSource) read(srcDir, rel string) ([]byte, error) {
	if data, ok := s.restored[filepath.ToSlash(rel)]; ok {
		return data, nil
	}
	return os.ReadFile(filepath.Join(srcDir, rel))
}

func (s *copyLaunchSource) markFile(rel string) {
	if s.replaced == nil {
		s.replaced = map[string][]string{}
	}
	s.replaced[filepath.ToSlash(rel)] = nil
}

func (s *copyLaunchSource) markKeys(rel string, keys []string) {
	if len(keys) == 0 {
		return
	}
	if s.replaced == nil {
		s.replaced = map[string][]string{}
	}
	rel = filepath.ToSlash(rel)
	if old, ok := s.replaced[rel]; ok && old == nil {
		return
	}
	s.replaced[rel] = append(s.replaced[rel], keys...)
}

// copyTree is the package-level copyTreeWith reading through the source view
// (restored bytes for regular source files that exist and are copied) and
// marking every file it writes as replaced.
func (s *copyLaunchSource) copyTree(srcDir, dstDir, rel string) error {
	return copyTreeWith(dstDir, srcDir, dstDir, rel, func(r string) ([]byte, error) { return s.read(srcDir, r) }, s.markFile)
}

// forgetReplaced drops the record entries of what the copy replaced in the
// target. A copied file has fresh originals: retaining its old target recovery
// metadata would restore unrelated target values when the copied feature is
// disabled. Untouched files and mixed-file keys retain their existing
// provenance. The caller holds the target's record lock (launch.UpdateRecord)
// across the writes and this update.
func (s *copyLaunchSource) forgetReplaced(rec *launch.Record) {
	if len(s.replaced) == 0 {
		return
	}
	kept := make([]launch.Entry, 0, len(rec.Entries))
	for _, e := range rec.Entries {
		keys, replaced := s.replaced[e.File]
		if replaced && keys != nil {
			replaced = false
			for _, key := range keys {
				if e.Location == key || strings.HasPrefix(e.Location, key+".") {
					replaced = true
					break
				}
			}
		}
		if !replaced {
			kept = append(kept, e)
		}
	}
	rec.Entries = kept
}
