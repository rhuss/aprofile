package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/mcp"
	"github.com/rhuss/aprofile/internal/profile"
	"github.com/rhuss/aprofile/internal/testutil"
)

// Spec 010 FR-002: a parent of the target becomes a link after the command's entry
// check. Every writer of copy and mcp copy that does not go through layer.Apply
// refuses, and nothing appears below the link target.
func TestCopyWritersRefuseLinkedParent(t *testing.T) {
	set, err := harness.LoadBuiltins()
	if err != nil {
		t.Fatal(err)
	}
	opencode, _ := set.Get("opencode")
	pi, _ := set.Get("pi")
	for _, tc := range []struct {
		name, link string
		def        *harness.Definition
		write      func(src, dst string) error
	}{
		{"convertServers", "config/opencode", opencode, func(_, dst string) error {
			_, err := convertServers(opencode, dst, []mcp.Server{{Name: "s", Transport: mcp.TransportStdio, Command: "x"}}, false)
			return err
		}},
		{"carrySettings file", "config/opencode", opencode, func(src, dst string) error {
			_, _, err := carrySettings(opencode, src, dst, &copyLaunchSource{})
			return err
		}},
		{"carryOwnedLayer mixed file", "config/opencode", opencode, func(src, dst string) error {
			_, err := carryOwnedLayer(opencode, src, dst, &copyLaunchSource{})
			return err
		}},
		{"carryOwnedLayer owned file", "agent", pi, func(src, dst string) error {
			_, err := carryOwnedLayer(pi, src, dst, &copyLaunchSource{})
			return err
		}},
		{"carrySkills", "config/opencode", opencode, func(src, dst string) error {
			ok, report := carrySkills(opencode, opencode, profile.ShareNone, src, dst)
			if ok || len(report) != 1 {
				t.Errorf("carrySkills = %v, %v", ok, report)
				return nil
			}
			return errText(report[0])
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, dst, target := t.TempDir(), t.TempDir(), t.TempDir()
			for rel, content := range testutil.DefaultEntries[tc.def.Name] {
				if !strings.HasSuffix(rel, "/") {
					testutil.WriteFile(t, filepath.Join(src, filepath.FromSlash(rel)), content)
				}
			}
			testutil.WriteFile(t, filepath.Join(src, "config", "opencode", "cli.json"), "{}")
			link := filepath.Join(dst, filepath.FromSlash(tc.link))
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			err := tc.write(src, dst)
			if err == nil || !strings.Contains(err.Error(), tc.link+" became a link; nothing is written through it") {
				t.Errorf("got %v", err)
			}
			if entries, _ := os.ReadDir(target); len(entries) != 0 {
				t.Errorf("written through the link: %v", entries)
			}
		})
	}
}

type errText string

func (e errText) Error() string { return string(e) }

// FR-005: an owned entry nested below a directory the target links on purpose is
// left out of a copy instead of being written into the default setup.
func TestCarryOwnedLayerSkipsBelowIntendedLink(t *testing.T) {
	set := harness.LoadFromBytes(map[string][]byte{"n.yaml": []byte(`name: nested
binary: nested
wrapper_prefix: nested
config_env: { NESTED_HOME: "." }
default_config_location: "~/.nested"
classification:
  - { entry: "skills/", layer: content }
  - { entry: "skills/own.json", layer: owned }
  - { entry: "skills/mix.json", layer: mixed, keys: { a: owned } }
  - { entry: "top.json", layer: owned }
`)})
	def, ok := set.Get("nested")
	if !ok {
		t.Fatal(set.Errors())
	}
	src, dst, target := t.TempDir(), t.TempDir(), t.TempDir()
	for _, f := range []string{"skills/own.json", "skills/mix.json", "top.json"} {
		testutil.WriteFile(t, filepath.Join(src, filepath.FromSlash(f)), `{"a":1}`)
	}
	if err := os.Symlink(target, filepath.Join(dst, "skills")); err != nil {
		t.Fatal(err)
	}
	if _, err := carryOwnedLayer(def, src, dst, &copyLaunchSource{}); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(target); len(entries) != 0 {
		t.Errorf("written through the link: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(dst, "top.json")); err != nil {
		t.Error(err)
	}
}
