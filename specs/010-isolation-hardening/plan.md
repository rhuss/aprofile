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

1. **`layer/linked.go`** (new). `HistoryMode` is none (zero value) or member, with the store when it is known;
   skipped history counts as member.
   - `FirstLink(configDir, rel string) (link, target string, ok bool)`: the first linked component strictly
     above `rel`.
   - `LeakingParents(def, configDir string, hist HistoryMode) []LinkedParent`: data-model.md. The share level
     does not matter: a borrowable link is always handled by its own rule. A link of an entry that is not
     history into the profile's own group store is handled by its rule too (spec 003 FR-022a).
   - `CheckParents(def, p, configDir, hist, command string) error`: the refusal of contracts/cli.md; a nil
     profile selects the "by hand" fix. The id in the message comes from the definition and the config dir.
   - `WriteFileGuarded(root, path string, data, mode)`, `MkdirAllGuarded(root, path, mode)` and
     `RemoveAllGuarded(root, path)`: check `FirstLink` right before acting, for code that does not go through
     `Apply`.
2. **Planner** (`layer/plan.go`): `PlanWith` computes the leaking parents first. Each gives one report step
   or, with `FixLinks`, one `fix-link` step at the start of the plan. All reads of profile paths go through
   `pl.inspect`, which returns "missing" below a repaired link and "a directory" for the repaired link
   itself. Rules below an unrepaired leaking parent, and the private rule for the link itself, are skipped.
   A rule that is a path prefix of another rule is planned before it; the order is otherwise unchanged. When
   the plan turns such a parent into a link (`link`, `replace-with-link`, `link-history`,
   `relink-history`) or leaves it linked on purpose, nothing below it is planned; a step the caller will
   skip because it needs a confirmation (`PlanOptions.Safe`) does not count. When the plan removes the
   parent's link, the rules below are planned as missing. `walk` output for a reported parent is dropped.
   `Unclassified` leaves out linked containers.
3. **Apply guard** (`layer/apply.go`): `ApplyOptions.Root` is the config dir. Before the backup and before
   each step (again after a backup), every step path below `Root` is checked with `FirstLink`; a hit fails
   the step. All callers set
   it: `PrepareConfigDirWith`, `edit --share`, history changes, `settings pull`, `hook-sets reapply`,
   `SyncProfile`, `PreviewAfter`. `Apply` returns an error for a mutating plan without `Root`, so a new
   caller cannot forget it; tests that call `Apply` directly pass their directory. The writers outside
   `Apply` use the guarded helpers of DD 1: `convertServers`, `carrySettings`, `carryOwnedLayer`,
   `carrySkills` (`cli/copy.go`), `copier` and `mixedWrite.write` (`importer`). Launch entries and config
   patches already re-check.
4. **Hook sets** (`hooksets/place.go`): below a link above the hook location, leaking or intended, `PlanHooks`
   plans nothing and keeps the record; it checks the config dir itself. `PlanOptions` gets
   `Repaired []string`: recorded entries below a repaired directory are dropped before planning (research
   R5). `PreviewAfter` derives them from the steps it gets (`layer.RepairedDirs`); a real `sync` drops the
   entries from the stored record before the repair (`ForgetRepaired`), so a run that fails half way loses
   nothing. `PreviewAfter` recreates a link above the hook location in its scratch copy
   instead of copying through it, so the steps repair it there or nothing is planned below it. Callers pass
   only the steps the real run would apply (`sync` leaves out needs-confirm steps). `sync --dry-run` uses it
   only when a parent is repaired.
5. **Launch** (`launch/doc.go`, `launch/plan.go`): `FileDoc.LinkedAt` holds the linked component, `""` for
   the file itself. `PlanWith` judges it with the profile: below a leaking parent the file gets no steps, no
   feature error and keeps its record entries. `show` names the linked directory once instead of share level
   `all`, and `doctor` leaves the settings out, because it reports the link (FR-003). `Doc.Project` takes the repaired directories and treats files below them as missing, so
   the dry run shows the entries and the wrapper of the real run (`internal/wrapper/env.go` passes them
   on). Config patches below a leaking parent are not reported separately, and their dry run follows a
   planned repair.
6. **Sync** (`sync/sync.go`): passes the repaired directories to hook sets and launch, skips `write-config`
   for a profile with a leaking parent and notes it, and tightens the private directories once per run.
7. **Commands**: `copy` and `mcp copy` (target), `hook-sets reapply`, `login`, `add --adopt` and each profile
   of `import cc-deck` (also under `--dry-run`) call `CheckParents` before their first write or prompt. For
   `--group` and `--no-group` the call sits at the start of `applyEditFields` (`cli/edit.go`), before
   `confirmGroupFirst` and `changeShare`, so a combined `--share` changes nothing either. `edit --share`
   alone relies on the planner. `settings pull` skips the entry.
8. **Doctor and show**: both use `LeakingParents`; entries below are left out.
9. **Endpoint** (`harness/definition.go`, `launch/plan.go`): `Definition.NeutralizedVars()` returns
   `UnsetAuthVars()` plus `endpoint_var`. `desiredState`, `unplaced`, `authClearingGap` and
   `launchLevelEffects` use it. `UnsetAuthVars` stays as it is, so wrappers and exec hooks do not change.
   The note picks `--endpoint` for the endpoint variable. It adds the key sentence when the profile has a key
   setting, sets a variable of `AllAuthVars()` as an extra or hook variable, or the file holds a key command
   that is not recorded. The note and its wording stay for every replaced non-empty value, a hand edit
   of a placed empty entry included (spec 005), with one exception: no note when the entry is recorded and
   the file's recorded `APROFILE_SET_VARS` still lists the variable. Then aprofile placed the value for a
   setting the profile has since dropped.
10. **Pull** (`launch/edit.go`, `cli/settings.go`):
    `PullViews(def, file string, profileDoc, defaultDoc []byte, rec, wanted Record) (Views, error)` returns the
    two views. `wanted` is the record the launch plan would write (`Result.NewRecord`); only recorded
    entries it still contains count as placed, so a setting the profile dropped without a sync is taken out
    of the profile view, and neither hides the default's value nor is put back. The exec hook's env output is therefore read before planning.
    `Views.Restore(result) ([]byte, error)` puts the non-feature placed entries back (research R4). The pull
    runs the existing merge and replace functions on the views and takes secret warnings from the default
    view; a settings directory compares its JSON files with the views too. After the write,
    `SetOriginals(rec, def, configDir, wanted, files)` sets the original of every feature entry in the files
    the pull wrote to the value in the written file, or to none, and forgets the entries `wanted` does not
    list, so the next sync does not remove what the pull brought to their place. It replaces `RefreshOriginals`, which skips an entry whose value did not change and so misses a
    default that equals the feature's value. The command loads the record before planning and fails when it is
    unreadable. If the record or the file changed between planning and the lock, it stops and writes nothing.
11. **Private directories** (`config/private.go`, new): `Paths.PrivateDirs()`, `EnsurePrivateDir(path)` for
    creation (missing ancestors get their usual mode, the directory itself 0700, an existing one is never
    changed) and `TightenPrivateDirs(dryRun)`. Creation sites: every command that can be the first to write
    below one of the three: `sync`, `login`, `copy`, `settings pull`, `edit --share`, `hook-sets reapply`,
    `add --group`, import, group creation, joins that set history aside. `mcp copy` and rename need a config
    dir that exists, so they never create one of the three.

### Existing assertions that change (SC-007)

| Test | Reason |
|---|---|
| `tests/integration/review_gaps_test.go` (second pull lists `removed: env`) | FR-012 |
| `tests/integration/settings_pull_test.go` `TestSettingsPullKeepsLaunchEntries` (re-placed entries listed) | FR-012 |
| `tests/integration/launch_report_test.go` (copied endpoint listed as not placed, `claude/self`) | FR-007 |
| Exact lists of neutralizing entries in `internal/launch/plan_test.go` and integration tests | FR-007 |
| `internal/launch/edit_test.go` `TestRefreshOriginals` (an unchanged value keeps its old original) | FR-014 |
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
├── layer/{plan,apply,prepare,treatment,classify,patches}.go
├── launch/{doc,plan,apply,edit,report}.go
├── wrapper/{wrapper,env}.go      # repaired directories in RenderOptions
├── hooksets/place.go
├── history/{group,join}.go
├── importer/{importer,copy}.go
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
