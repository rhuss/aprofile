# Version Information Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `aprofile --version` prints the version, short commit SHA and UTC build time, release and local builds inject them, and v0.3.0 is released.

**Architecture:** A new `internal/buildinfo` package holds three `-ldflags -X` variables and formats one line, falling back to Go's embedded build info when a variable is empty. The cobra root command exposes it through its built-in `--version` flag. goreleaser and the Makefile inject the values.

**Tech Stack:** Go (module `github.com/rhuss/aprofile`), cobra v1.10.2, goreleaser v2, GNU make.

**Spec:** `docs/superpowers/specs/2026-12-19-version-info-design.md`

## Global Constraints

- Output line: `aprofile <version> (commit <short-sha>, built <date>)`, e.g. `aprofile 0.3.0 (commit 61417a1, built 2026-12-19T14:03:22Z)`.
- Version carries no leading `v`; unknown version is `dev`; unknown commit and date are `unknown`.
- Date is UTC RFC 3339 with `Z` suffix (`date -u +%Y-%m-%dT%H:%M:%SZ`, goreleaser `{{.Date}}`).
- Commit is 7 characters.
- sandcast contract: the line goes to stdout, exit 0, nothing printed before it, the first dotted number on the first line is the version.
- No `version` subcommand, no JSON output.
- Work on a feature branch, not `main`. `gh release create` runs only after the user confirms.

## Review Focus

1. A tag-derived version with a leading `v` (Makefile `git describe` gives `v0.2.0-5-gf914676-dirty`) must print as `0.2.0-5-gf914676-dirty`. Test in Task 1.
2. `--version` must work with no aprofile config at all (fresh machine, sandbox image with an empty HOME): nothing may load config before printing. Test in Task 2.
3. `make build` from a tree without `.git` (source tarball) must still build and print `dev`/`unknown` instead of failing. Verification step in Task 2.
4. A `go build` inside the repo with no ldflags: Go stamps a module pseudo-version such as `v0.2.1-0.20261219120000-f914676abcde+dirty`; print it without the `v` as Go reports it (my call: honest Go semantics, sandcast never sees such builds). `(devel)` maps to `dev`. Test in Task 1.
5. A `dev` line must contain no dotted number, so sandcast reports "incompatible" instead of misreading the commit or date. Test in Task 1.

---

### Task 1: `internal/buildinfo` package

**Files:**
- Create: `internal/buildinfo/buildinfo.go`
- Test: `internal/buildinfo/buildinfo_test.go`

**Interfaces:**
- Produces:
  - `var Version, Commit, Date string` (empty by default, set with `-X github.com/rhuss/aprofile/internal/buildinfo.<Name>=...`)
  - `func Line() string`: the text after `aprofile `, e.g. `0.3.0 (commit 61417a1, built 2026-12-19T14:03:22Z)`
  - unexported `func line(version, commit, date string, info *debug.BuildInfo) string` that `Line` calls with the package variables and `debug.ReadBuildInfo()` (nil when not ok)

- [ ] **Step 1: Write the failing tests** (table test `TestLine` over `line(...)`)

| case | version | commit | date | info | want |
|---|---|---|---|---|---|
| injected | `0.3.0` | `61417a1` | `2026-12-19T14:03:22Z` | nil | `0.3.0 (commit 61417a1, built 2026-12-19T14:03:22Z)` |
| leading v stripped | `v0.2.0-5-gf914676-dirty` | `f914676` | `2026-12-19T14:03:22Z` | nil | `0.2.0-5-gf914676-dirty (commit f914676, built 2026-12-19T14:03:22Z)` |
| nothing known | `` | `` | `` | nil | `dev (commit unknown, built unknown)` |
| module version | `` | `` | `` | Main.Version `v0.3.0` | `0.3.0 (commit unknown, built unknown)` |
| devel | `` | `` | `` | Main.Version `(devel)` | `dev (commit unknown, built unknown)` |
| pseudo-version | `` | `` | `` | Main.Version `v0.2.1-0.20261219120000-f914676abcde+dirty` | `0.2.1-0.20261219120000-f914676abcde+dirty (commit unknown, built unknown)` |
| vcs revision | `` | `` | `` | Settings `vcs.revision=f914676ab12cd34ef56...` (40 chars) | starts with `dev (commit f914676,` |
| injected wins | `0.3.0` | `61417a1` | `` | Main.Version `v9.9.9`, vcs.revision `abcdef0...` | `0.3.0 (commit 61417a1, built unknown)` |

Plus `TestDevLineHasNoDottedNumber`: `regexp.MustCompile(`\d+\.\d+`).FindString(line("", "", "", nil)) == ""`.

- [ ] **Step 2: Run to verify they fail**

Run: `go test ./internal/buildinfo/`
Expected: FAIL (package does not compile, `line` undefined)

- [ ] **Step 3: Implement `buildinfo.go`**

Package doc comment says the variables are set by goreleaser and the Makefile. `strings.TrimPrefix(v, "v")` for both sources; commit from `vcs.revision` truncated to 7 when longer.

- [ ] **Step 4: Run to verify they pass**

Run: `go test ./internal/buildinfo/ && make check`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/buildinfo
git commit -m "feat(buildinfo): add version, commit and build date reporting"
```

### Task 2: `--version` flag, build injection, docs

**Files:**
- Modify: `internal/cli/root.go` (`NewRootCmd`, lines 55-86)
- Create: `internal/cli/version_test.go`
- Modify: `Makefile`
- Modify: `.goreleaser.yaml` (`builds[0].ldflags`, `brews[0].test`)
- Modify: `docs/guide/docs/user/getting-started.md` (build check, step 2)
- Modify: `docs/guide/docs/reference/commands.md` (table row after `aprofile --help`, line 120)

**Interfaces:**
- Consumes: `buildinfo.Line() string`, `buildinfo.Version` (Task 1)

- [ ] **Step 1: Write the failing test** `TestVersionFlagContract` in `internal/cli/version_test.go`

Set `buildinfo.Version, Commit, Date = "0.3.0", "61417a1", "2026-12-19T14:03:22Z"` (restore with `t.Cleanup`), `t.Setenv("HOME", t.TempDir())` and `t.Setenv("XDG_CONFIG_HOME", t.TempDir())`. Run `NewRootCmd()` with args `--version`, stdout and stderr in separate buffers. Assert:
- `err == nil`
- stderr is empty
- stdout == `aprofile 0.3.0 (commit 61417a1, built 2026-12-19T14:03:22Z)\n`
- the first match of `\d+\.\d+(\.\d+)?` in the first line is `0.3.0`

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/cli/ -run TestVersionFlagContract`
Expected: FAIL (`unknown flag: --version`)

- [ ] **Step 3: Wire the flag**

In `NewRootCmd`: `Version: buildinfo.Line()` on the root command and `root.SetVersionTemplate("aprofile {{.Version}}\n")`.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/cli/ -run TestVersionFlagContract && make check`
Expected: PASS

- [ ] **Step 5: Inject values in the Makefile**

```make
PKG := github.com/rhuss/aprofile/internal/buildinfo
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null)
COMMIT ?= $(shell git rev-parse --short=7 HEAD 2>/dev/null)
DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)
```

`build` passes `-ldflags "$(LDFLAGS)"`.

- [ ] **Step 6: Verify local builds**

Run: `make build && ./bin/aprofile --version`
Expected: `aprofile 0.2.0-<n>-g<sha>[-dirty] (commit <sha>, built <today>T..Z)`

Run: `rm -rf /private/tmp/claude-501/s/742859807729/scratchpad/notgit && mkdir -p /private/tmp/claude-501/s/742859807729/scratchpad/notgit && git archive HEAD | tar -x -C /private/tmp/claude-501/s/742859807729/scratchpad/notgit && make -C /private/tmp/claude-501/s/742859807729/scratchpad/notgit build && /private/tmp/claude-501/s/742859807729/scratchpad/notgit/bin/aprofile --version`
Expected: build succeeds, line starts with `aprofile ` and has `built <today>`; version and commit come from fallbacks (no error from git).

- [ ] **Step 7: Inject values in goreleaser**

`ldflags`:
```yaml
      - -s -w
      - -X github.com/rhuss/aprofile/internal/buildinfo.Version={{ .Version }}
      - -X github.com/rhuss/aprofile/internal/buildinfo.Commit={{ .ShortCommit }}
      - -X github.com/rhuss/aprofile/internal/buildinfo.Date={{ .Date }}
```
`brews[0].test` adds `assert_match version.to_s, shell_output("#{bin}/aprofile --version")`.

- [ ] **Step 8: Verify the release config**

Run: `goreleaser check && goreleaser build --snapshot --clean --single-target && ./dist/*/aprofile --version` (skip with a note if goreleaser is not installed locally; CI runs it on release)
Expected: config valid; line shows a snapshot version, a 7-char commit and a `Z` timestamp.

- [ ] **Step 9: Docs**

- getting-started.md step 2: replace the check `test -x ./bin/aprofile` with `./bin/aprofile --version`, keep `<!-- expect: exit 0 -->`, and say the check prints the version, commit and build time.
- commands.md: row `| \`aprofile --version\` | Show the version, commit and build time. |` after the `--help` row.

- [ ] **Step 10: Commit**

```bash
git add internal/cli/root.go internal/cli/version_test.go Makefile .goreleaser.yaml docs/guide/docs/user/getting-started.md docs/guide/docs/reference/commands.md docs/superpowers
git commit -m "feat(cli): add --version with commit and build time"
```

### Task 3: Merge and release v0.3.0

- [ ] **Step 1:** Push the branch and open a PR (draft shown to the user first); merge after review.
- [ ] **Step 2:** Ask the user to confirm, then run `gh release create v0.3.0 --target main --generate-notes`.
- [ ] **Step 3:** Watch the release workflow: `gh run watch` on the `Release` run. Expected: success, assets `aprofile-0.3.0-{darwin,linux}-{amd64,arm64}.tar.gz` and `checksums.txt`.
- [ ] **Step 4:** Verify: download the darwin/arm64 archive, check it against `checksums.txt`, run `aprofile --version`. Expected: `aprofile 0.3.0 (commit <release sha>, built 2026-...Z)`.
- [ ] **Step 5:** Draft a message to the sandcast session (pane 635) that v0.3.0 is out, with the release URL; send after the user approves.
