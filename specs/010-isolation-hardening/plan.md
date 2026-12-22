# Implementation Plan: Isolation Hardening

**Branch**: `010-isolation-hardening` | **Date**: 2026-12-22 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/010-isolation-hardening/spec.md`

## Summary

Four gaps, closed in the packages that own them. `layer` gets one check for symbolic links between a config
dir and an entry; the planner, the apply step, hook sets, history, import and the CLI commands use it. The
launch planner neutralizes the definition's endpoint variable next to the auth-clearing list. `settings pull`
compares the profile without aprofile's placements. The three data directories that hold profiles, group
stores and set-aside history become private.

## Technical Context

**Language/Version**: Go, version from `go.mod`

**Primary Dependencies**: standard library; no new module

**Storage**: files in profile config dirs and aprofile's data directory; no format change

**Testing**: `go test`: table-driven unit tests, integration tests with the built binary in a temporary home

**Target Platform**: macOS and Linux

**Project Type**: command line tool

**Performance Goals**: no measurable change; at most one `Lstat` per path component and rule. The existing
performance tests stay green.

**Constraints**: SC-007 for existing tests; no harness names or `ANTHROPIC_BASE_URL` in Go code outside tests

**Scale/Scope**: about 10 profiles, 100 rules per definition

## Constitution Check

| Principle | Result | Note |
|---|---|---|
| I. Harness Knowledge Is Data | Pass | The variable is the definition's `endpoint_var`; linked parents come from the rules. No harness is named. |
| II. Never Fight the Harness | Pass | Removes a violation: `sync` no longer writes into the default setup. The repair replaces a leaking link, which the principle allows. Modes inside config dirs stay as they are. |
| III. Isolation by Construction | Pass | Private entries can no longer end up behind a linked directory unnoticed. |
| IV. No Secrets | Pass | Notes name variables, never values. |
| V. Transparent Wrappers | Pass | Wrappers are unchanged; the folder stays the single source. |
| VI. Scriptable First | Pass | JSON changes are additive. |
| VII. Tests Never Touch the Real Home | Pass | Temporary homes only. The real-login check is manual and uses a throwaway profile. |

Re-checked after design: no change. No amendment is needed: an empty endpoint entry is a launch entry
aprofile placed.

## Design Decisions

1. **`layer/linked.go`** (new):
   - `FirstLink(configDir, rel) (link, target string, ok bool)`: the first linked component strictly above
     `rel`.
   - `LeakingParents(def, level, configDir, history) ([]LinkedParent, error)`: see data-model.md. `history`
     says whether history entries may be links (a group store is set, or history is skipped).
   - `CheckParents(...) error`: the refusal of contracts/cli.md for commands; with and without a profile.
2. **Planner** (`layer/plan.go`): `PlanWith` computes the leaking parents first. Each gives one report step
   or, with `FixLinks`, one `fix-link` step at the start of the plan. All reads of profile paths go through
   `pl.inspect`, which returns "missing" below a repaired link and "a directory" for the repaired link
   itself. Rules below an unrepaired leaking parent, and the private rule for the link itself, are skipped.
   Rules whose own path is a linked parent the plan removes are planned before the rules below them.
   `walk` output for a reported parent is dropped. `Unclassified` leaves out linked containers.
3. **Apply guard** (`layer/apply.go`): `ApplyOptions.Root` is the config dir. Before the backup and before
   each step, every step path below `Root` is checked with `FirstLink`; a hit fails the step. All callers set
   it: `PrepareConfigDirWith`, `edit --share`, history changes, `settings pull`, `hook-sets reapply`,
   `SyncProfile`, `PreviewAfter`. `Apply` returns an error for a mutating plan without `Root`, so a new
   caller cannot forget it; tests that call `Apply` directly pass their directory.
4. **Hook sets** (`hooksets/place.go`): below a leaking parent `PlanHooks` plans nothing and keeps the
   record. `PlanOptions.Repaired` lists directories repaired in this run; recorded entries below them are
   dropped before planning (research R5). For `--dry-run`, `sync` plans through `PreviewAfter`, which must not
   copy the hook location through a link that a step repairs.
5. **Launch** (`launch/doc.go`, `launch/plan.go`): `FileDoc` learns whether it is linked by a leaking parent.
   Such a file gets no steps, no feature error and keeps its record entries. Reports of config patches below
   a leaking parent are dropped as well.
6. **Sync** (`sync/sync.go`): passes the repaired directories to hook sets, skips `write-config` for a
   profile with a leaking parent and notes it, and tightens the private directories once per run.
7. **Commands**: `copy` and `mcp copy` (target), `edit --group/--no-group`, `hook-sets reapply`, `login`,
   `add --adopt` and each profile of `import cc-deck` call `CheckParents` before their first write or prompt.
   `edit --share` relies on the planner. `settings pull` skips the entry.
8. **Doctor and show**: both use `LeakingParents`; entries below are left out.
9. **Endpoint** (`harness/definition.go`, `launch/plan.go`): `Definition.NeutralizedVars()` returns
   `UnsetAuthVars()` plus `endpoint_var`. `desiredState`, `unplaced`, `authClearingGap` and
   `launchLevelEffects` use it. `UnsetAuthVars` stays as it is, so wrappers and exec hooks do not change.
   The note picks `--endpoint` for the endpoint variable and adds the key sentence when a key setting exists
   or the file holds a key command that is not recorded.
10. **Pull** (`launch/edit.go`, `cli/settings.go`): `launch.PullViews` returns the two views and a function
    that puts the non-feature placed entries back (research R4). `planSettingsPull` runs the existing merge
    and replace functions on the views. `RefreshOriginals` keeps working, because the written file holds the
    view's value at feature locations. The command loads the record before planning and fails when it is
    unreadable. If the record changed between planning and the lock, it stops with "changed by another
    aprofile command" and writes nothing.
11. **Private directories** (`config/private.go`, new): `Paths.PrivateDirs()`, `EnsurePrivateDir` for
    creation (never changes an existing directory) and `TightenPrivateDirs(dryRun)`. Creation sites: config
    dir preparation, copy, rename, import, group creation, joins that set history aside.

### Existing assertions that change (SC-007)

| Test | Reason |
|---|---|
| `tests/integration/review_gaps_test.go` (second pull lists `removed: env`) | FR-012 |
| `tests/integration/settings_pull_test.go` `TestSettingsPullKeepsLaunchEntries` (re-placed entries listed) | FR-012 |
| `tests/integration/launch_report_test.go` (copied endpoint listed as not placed, `claude/self`) | FR-007 |
| Exact lists of neutralizing entries in `internal/launch/plan_test.go` and integration tests | FR-007 |
| Direct calls of `layer.Apply` in tests get `Root` | Decision 3, no assertion changes |

Any other failing test is a regression, not a candidate for this list.

## Project Structure

### Documentation (this feature)

```text
specs/010-isolation-hardening/
├── spec.md, plan.md, research.md, data-model.md, quickstart.md
├── contracts/cli.md
├── checklists/requirements.md
└── tasks.md
```

### Source Code (repository root)

```text
internal/
├── config/private.go            # new: private directories
├── harness/definition.go        # NeutralizedVars
├── layer/linked.go              # new: linked parents
├── layer/{plan,apply,prepare,treatment,classify}.go
├── launch/{doc,plan,apply,edit}.go
├── hooksets/place.go
├── history/{group,join}.go
├── importer/importer.go
├── doctor/doctor.go
├── sync/sync.go
└── cli/{add,copy,mcp,edit,history_groups,hooksets,login,settings,list_show,sync}.go
tests/integration/{linked_parent,endpoint_neutral,private_dirs,settings_pull}_test.go
docs/README.md, docs/guide/docs/user/{corgi,troubleshooting,share-levels}.md
specs/{002,004,005,006}-*/spec.md   # amendment notes
```

**Structure Decision**: existing packages; two new files in `layer` and `config`, because each holds one rule
that several packages use.

## Order

Linked parents first (data loss), then endpoint, pull, permissions, documentation. The first three parts
touch different functions, so each is a separate commit that passes all tests.

## Complexity Tracking

No constitution violations.
