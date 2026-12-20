# Version information for aprofile

Status: approved 2026-12-19 (JSON output deferred)
Size: small change

## Intent

`aprofile` cannot say which build it is: there is no `--version` flag, and the goreleaser config overrides `ldflags` with `-s -w`, which also drops goreleaser's default version injection.
Add a version report that includes the release version, the commit SHA and the build date with time, then cut release v0.3.0 so the released binaries carry it.

## Goals

- `aprofile --version` prints version, short commit SHA and build timestamp.
- Release builds (goreleaser, Homebrew) report the tag version, the release commit and the CI build time.
- Local builds (`make build`) report `git describe` output, the local commit and the local build time.
- Release v0.3.0 (new features since v0.2.0: export targets, flavor labels).

## Non-goals

- No `version` subcommand: one way to ask is enough.
- No machine-readable (JSON) version output for now. sandcast parses `--version` and does not read JSON; a `version --json` subcommand may come with the planned `aprofile export openshell` integration (sandcast brainstorm 05), which can define the fields it needs.
- No update check against GitHub releases.

## Output

```
aprofile 0.3.0 (commit 61417a1, built 2026-12-19T14:03:22Z)
```

The build time is UTC in RFC 3339 form, which is what goreleaser's `{{.Date}}` gives and avoids timezone confusion between the local machine and CI.

### Contract with sandcast

sandcast's recipe check runs `aprofile --version` in the built image and reads the first dotted number on the first output line, then compares it with the manifest's version selector (sandcast session, 2026-12-19).
The line therefore must:

- go to stdout and exit 0,
- be the first output, with nothing printed before it,
- carry the version without a leading `v` as the first dotted number.

`dev` deliberately yields no version (sandcast reports it as incompatible); `0.2.0-5-gf914676-dirty` reads as `0.2.0`.
A test pins these properties.

## Approaches

1. **Build-time injection with `-ldflags -X` (chosen).** The only way to record the build time; works the same for goreleaser and the Makefile.
2. **`runtime/debug.ReadBuildInfo` only.** No build step changes, but Go records the commit time, not the build time, and `go install` from the module proxy carries no commit at all. Used only as a fallback.
3. **Committed version file.** Goes stale and cannot carry a build time. Rejected.

## Design

- New package `internal/buildinfo` with string variables `Version`, `Commit` and `Date`, set through `-ldflags -X`, and a function that returns the formatted line.
- Fallbacks when a variable is not injected:
  - `Version`: the module version from `debug.ReadBuildInfo` (covers `go install ...@v0.3.0`), otherwise `dev`.
  - `Commit`: `vcs.revision` from build info, shortened to 7 characters, otherwise `unknown`.
  - `Date`: `unknown`.
- `internal/cli` root command sets cobra's `Version` and a version template so `--version` prints the line above.
- `.goreleaser.yaml`: ldflags become `-s -w -X .../buildinfo.Version={{.Version}} -X .../buildinfo.Commit={{.ShortCommit}} -X .../buildinfo.Date={{.Date}}`. The Homebrew test also asserts that `aprofile --version` contains the formula version.
- `Makefile`: `build` injects `git describe --tags --always --dirty`, `git rev-parse --short HEAD` and `date -u +%Y-%m-%dT%H:%M:%SZ`.
- Tests: unit tests for the formatting and each fallback, plus a CLI test for the sandcast contract (stdout, exit 0, first line, first dotted number is the version).
- Docs: one line in Get started mentioning `aprofile --version`.

## Release

After the change is merged to main: `gh release create v0.3.0 --generate-notes`, which triggers the existing release workflow (goreleaser plus Homebrew tap update).
This publishes, so it runs only after explicit confirmation.
Afterwards the sandcast session updates its work-sandbox recipe (URL, sha256 from `checksums.txt`, check `aprofile --version`) and pins `0.3.0`.

## Left to the builder

- Exact variable and function names in `internal/buildinfo`.
- Where the Get started line goes, respecting the guide's attribute markers.
