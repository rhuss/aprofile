// Package buildinfo reports which build of aprofile is running: its version,
// commit and build time. Release builds (goreleaser) and `make build` set the
// variables below with -ldflags -X; any value left empty falls back to what Go
// embeds in the binary, or to "dev"/"unknown".
package buildinfo

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// Set at build time with -X github.com/rhuss/aprofile/internal/buildinfo.<Name>=<value>.
var (
	// Version is the release version, with or without a leading "v".
	Version string
	// Commit is the short commit SHA the binary was built from.
	Commit string
	// Date is the build time in UTC, RFC 3339 (2026-12-19T14:03:22Z).
	Date string
)

const shortSHA = 7

// Line returns the version line without the program name, for example
// "0.3.0 (commit 61417a1, built 2026-12-19T14:03:22Z)".
func Line() string {
	info, _ := debug.ReadBuildInfo() // nil when the binary carries no build info
	return line(Version, Commit, Date, info)
}

func line(version, commit, date string, info *debug.BuildInfo) string {
	if version == "" && info != nil && info.Main.Version != "(devel)" {
		version = info.Main.Version
	}
	version = strings.TrimPrefix(version, "v")
	if version == "" {
		version = "dev"
	}
	if commit == "" && info != nil {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				commit = s.Value
			}
		}
	}
	if len(commit) > shortSHA {
		commit = commit[:shortSHA]
	}
	if commit == "" {
		commit = "unknown"
	}
	if date == "" {
		date = "unknown"
	}
	return fmt.Sprintf("%s (commit %s, built %s)", version, commit, date)
}
