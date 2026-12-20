package buildinfo

import (
	"regexp"
	"runtime/debug"
	"strings"
	"testing"
)

func TestLine(t *testing.T) {
	const fullSHA = "f914676ab12cd34ef56ab78cd90ef12ab34cd56e"
	vcs := func(rev string) []debug.BuildSetting {
		return []debug.BuildSetting{{Key: "vcs.revision", Value: rev}}
	}
	tests := []struct {
		name                  string
		version, commit, date string
		info                  *debug.BuildInfo
		want                  string
		wantPrefix            bool
	}{
		{name: "injected", version: "0.3.0", commit: "61417a1", date: "2026-12-19T14:03:22Z",
			want: "0.3.0 (commit 61417a1, built 2026-12-19T14:03:22Z)"},
		{name: "leading v stripped", version: "v0.2.0-5-gf914676-dirty", commit: "f914676", date: "2026-12-19T14:03:22Z",
			want: "0.2.0-5-gf914676-dirty (commit f914676, built 2026-12-19T14:03:22Z)"},
		{name: "nothing known",
			want: "dev (commit unknown, built unknown)"},
		{name: "module version", info: &debug.BuildInfo{Main: debug.Module{Version: "v0.3.0"}},
			want: "0.3.0 (commit unknown, built unknown)"},
		{name: "devel", info: &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			want: "dev (commit unknown, built unknown)"},
		{name: "pseudo-version", info: &debug.BuildInfo{Main: debug.Module{Version: "v0.2.1-0.20261219120000-f914676abcde+dirty"}},
			want: "0.2.1-0.20261219120000-f914676abcde+dirty (commit unknown, built unknown)"},
		{name: "vcs revision", info: &debug.BuildInfo{Settings: vcs(fullSHA)},
			want: "dev (commit f914676,", wantPrefix: true},
		{name: "injected wins", version: "0.3.0", commit: "61417a1",
			info: &debug.BuildInfo{Main: debug.Module{Version: "v9.9.9"}, Settings: vcs(fullSHA)},
			want: "0.3.0 (commit 61417a1, built unknown)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := line(tt.version, tt.commit, tt.date, tt.info)
			if tt.wantPrefix {
				if !strings.HasPrefix(got, tt.want) {
					t.Errorf("line() = %q, want prefix %q", got, tt.want)
				}
				return
			}
			if got != tt.want {
				t.Errorf("line() = %q, want %q", got, tt.want)
			}
		})
	}
}

// A dev build must carry no dotted number: sandcast reads the first dotted
// number as the version and must report such a build as incompatible.
func TestDevLineHasNoDottedNumber(t *testing.T) {
	if m := regexp.MustCompile(`\d+\.\d+`).FindString(line("", "", "", nil)); m != "" {
		t.Errorf("dev line contains dotted number %q", m)
	}
}
