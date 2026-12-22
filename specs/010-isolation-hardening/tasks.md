# Tasks: Isolation Hardening

**Input**: Design documents from `/specs/010-isolation-hardening/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/cli.md

**Tests**: required and written first (Constitution Principle VII). Every test runs in a temporary home.

**Format**: `[ID] [P?] [Story] Description`. [P] means different files and no open dependency.

"DD n" is Design Decision n in plan.md.

## Phase 1: Setup

- [X] T001 Add an integration test helper in `tests/integration/linked_parent_test.go` that takes a snapshot of a directory tree (path, type, mode, link target, content hash) and compares two snapshots; use it to assert that a default setup is unchanged (SC-001)

## Phase 2: Foundational

- [X] T002 Write failing table tests in `internal/layer/linked_test.go` for `FirstLink` and `LeakingParents` covering every row of data-model.md "Linked parent": unclassified container, private entry that is also a parent (`data/opencode`), history entry with and without a group and with skipped history, content directory with a nested override rule, nested links (first wins), dangling link, glob rule, link in the default setup's own path (not reported); and for the guarded write helpers
- [X] T003 Implement `FirstLink`, `LeakingParents`, `CheckParents` and the guarded write helpers (messages of contracts/cli.md "Refusals", with and without a profile) in `internal/layer/linked.go` (DD 1)

**Checkpoint**: the shared check exists; nothing uses it yet.

## Phase 3: User Story 1 - No writes through a linked directory (P1)

**Goal**: no aprofile command writes below a linked parent; it is reported once and repaired with `--fix-links`.

**Independent test**: `go test ./tests/integration -run LinkedParent`

### Tests first

- [X] T004 [US1] Write failing integration tests in `tests/integration/linked_parent_test.go` for OpenCode (`config/opencode`, `data/opencode`) and Pi (`agent`): `sync`, `sync --relink --yes` with a non-empty default `skills/`, `sync --fix-links` followed by `sync` (0 changes), `sync --fix-links --dry-run` listing the same steps as the real run, `sync --json`, and a second profile without a link that is synced as usual (scenarios 1 to 4 and 7)
- [X] T005 [P] [US1] Write failing planner tests in `internal/layer/plan_test.go`: one report per linked parent, no steps below it, fix-link first and children planned as missing, no "unclassified" report for the link, nested rule below an intended link left alone, a parent link the plan itself removes at another share level, and a parent the plan itself links on a fresh profile with the nested rule before and after it (nothing created in the default setup) (FR-001, FR-003 to FR-005)
- [X] T006 [P] [US1] Write failing tests in `internal/layer/apply_test.go`: a step below a component that became a link after planning is refused before the backup and before any write, for every mutating step kind, and a mutating plan without `Root` is an error (FR-002)

### Implementation

- [X] T007 [US1] Implement DD 2 in `internal/layer/plan.go`, `internal/layer/classify.go` and `internal/layer/prepare.go`
- [X] T008 [US1] Implement DD 3 in `internal/layer/apply.go` and set `Root` in every caller: `internal/layer/prepare.go`, `internal/cli/edit.go`, `internal/cli/history_groups.go`, `internal/cli/settings.go`, `internal/cli/hooksets.go`, `internal/hooksets/place.go`; pass it in existing tests that call `Apply`; use the guarded helpers in `internal/cli/copy.go`, `internal/importer/copy.go` and `internal/importer/importer.go`, with a test per writer in which the parent becomes a link after the entry check (FR-002)
- [X] T009 [US1] Write failing tests in `internal/hooksets/hooksets_test.go` and implement DD 4 in `internal/hooksets/place.go`: both hook forms, record kept below a leaking parent, recorded hooks of applying sets placed again after a repair, detached sets not placed again, a hook removed by hand elsewhere still respected, preview without reading through a link, for an unrepaired parent (no steps) and a repaired one; add the options to `SyncProfile` and `PreviewAfter` (FR-004, scenario 9)
- [X] T010 [US1] Write failing tests in `internal/launch/linked_test.go` and implement DD 5 in `internal/launch/doc.go` and `internal/launch/plan.go` with a test definition whose settings file is nested: no steps, no feature error, record entries kept, dry run after a planned repair shows the entries and the wrapper of the real run (`internal/wrapper/wrapper.go`, `internal/wrapper/env.go`), and `internal/launch/report.go`: `show` and `doctor` name the linked directory
- [X] T011 [US1] Implement DD 6 (repaired directories, `write-config` skipped with a note, no separate config patch reports, dry run equal to the real run including hooks and skipped needs-confirm steps) in `internal/sync/sync.go` and `internal/layer/patches.go`, with tests in `internal/sync/sync_hooks_test.go` (SC-002)
- [ ] T012 [US1] Write failing tests for scenario 6 in `tests/integration/linked_parent_test.go` and call `CheckParents` before the first write or prompt, also under `--dry-run`, in `internal/cli/copy.go`, `internal/cli/mcp.go`, `internal/cli/edit.go` (start of `applyEditFields`), `internal/cli/hooksets.go`, `internal/cli/login.go` and `internal/cli/add.go` (FR-006); cover `edit --share` combined with `--group` and with `--no-group` (nothing changed), and `--adopt` with a linked parent and the "by hand" fix
- [ ] T013 [US1] Write a failing test for scenario 8 in `internal/importer/importer_test.go` (new profile, `--overwrite`, `--overwrite-credentials`, second profile imported, `--dry-run`) and check each profile before its first write in `internal/importer/importer.go`
- [ ] T014 [US1] Write failing tests and implement the `edit --share` edge case (entries below the link reported, the rest applied, completed by `--fix-links`, preview equal to the applied changes) in `tests/integration/linked_parent_test.go` and `internal/cli/edit.go`
- [ ] T015 [US1] Write failing tests in `internal/doctor/doctor_share_test.go` and `internal/cli/list_show_test.go` and implement DD 8, including the direct `PlanHooks` call in doctor, in `internal/doctor/doctor.go`, `internal/layer/treatment.go` and `internal/cli/list_show.go` (scenario 5, contracts/cli.md)

**Checkpoint**: US1 complete; full test suite green.

## Phase 4: User Story 2 - Endpoint neutralized in the folder (P1)

**Goal**: a folder launch ignores an exported endpoint.

**Independent test**: `go test ./internal/launch ./tests/integration -run Endpoint`

- [ ] T016 [US2] Write failing tests in `internal/launch/plan_test.go`: empty entry at `content` and `none` for every auth kind, none when the endpoint is set by `--endpoint`, an extra variable (literal or reference) or a hook variable, nothing at `all`, transition when an endpoint is added and removed (no note), a hand edit of the empty entry (note), second plan empty, a definition without `endpoint_var`, a definition with an endpoint but no auth variables (FR-007, FR-008)
- [ ] T017 [US2] Write failing tests in `internal/launch/plan_test.go` for the note: `--endpoint` fix, never the value, key sentence for a folder key, a wrapper key, a token set as an extra variable and a key command aprofile did not place, no key sentence for a login profile without one (FR-009)
- [ ] T018 [US2] Implement DD 9: `NeutralizedVars` in `internal/harness/definition.go` with a test in `internal/harness/login_clears_test.go`, and its use in `internal/launch/plan.go`, `internal/launch/apply.go` and `internal/cli/edit.go`
- [ ] T019 [US2] Write integration tests in `tests/integration/endpoint_neutral_test.go` with the stub harness: folder-only launch with an exported endpoint sees the empty value, wrapper launch of a profile with an endpoint is unchanged, copied gateway setup prints the note, `show` reports the folder as self-contained (scenarios 1 to 6, FR-010)
- [ ] T020 [US2] Update the assertions plan.md names for FR-007 in `internal/launch/plan_test.go`, `tests/integration/launch_report_test.go` and the integration tests with exact entry lists

**Checkpoint**: US1 and US2 complete; full test suite green.

## Phase 5: User Story 3 - Settings pull that has nothing to do (P2)

**Goal**: a second pull reports nothing to change.

**Independent test**: `go test ./internal/launch ./tests/integration -run Pull`

- [ ] T021 [US3] Write failing tests in `internal/launch/edit_test.go` for `PullViews` and `SetOriginals` (data-model.md "Pull view"; default equal to the feature's value, with and without an original): neutralizing entries, model, endpoint, key command, feature entry with and without an original, an `env` object that only held placed entries on either side, a default `env` that is empty on purpose, placed entries put back with their current values
- [ ] T022 [US3] Write failing integration tests in `tests/integration/settings_pull_test.go`: two pulls in a row for merge, `--replace`, `--dry-run`, `--json` and a named key; no prompt and no backup; a real difference next to placed entries; a feature enabled before and after the default setup gains a value, then disabled; a default equal to the feature's value with a second pull and a disable; a model removed with `edit` but not synced while the default setup has its own; no secret warning for a value that is not copied; `show` and `doctor` after a whole-file `--replace`; an unreadable launch record; a record changed between planning and writing (FR-012 to FR-015)
- [ ] T023 [US3] Implement DD 10 in `internal/launch/edit.go` and `internal/cli/settings.go`, including the skip of an entry below a linked parent (FR-006)
- [ ] T024 [US3] Update the assertions plan.md names for FR-012 in `tests/integration/review_gaps_test.go` and `tests/integration/settings_pull_test.go`, and for FR-014 in `internal/launch/edit_test.go`

**Checkpoint**: US1 to US3 complete; full test suite green.

## Phase 6: User Story 4 - Private data directories (P3)

**Goal**: other local users cannot enter profiles, group stores or set-aside history.

**Independent test**: `go test ./internal/config ./tests/integration -run Private`

- [ ] T025 [P] [US4] Write failing tests in `internal/config/private_test.go` for every row of data-model.md "Private directory", including special mode bits kept, no permission added, a mode that stays open reported as a failure, and missing ancestors created with their usual mode
- [ ] T026 [US4] Implement `internal/config/private.go` (DD 11)
- [ ] T027 [US4] Write failing integration tests in `tests/integration/private_dirs_test.go`: fresh `add` and `sync`, `group create`, a join that sets history aside, `copy`, `mcp copy`, `settings pull`, `edit --share`, `rename` and `import` each as the first writer create private directories; `sync` tightens open ones and leaves everything below alone; dry run; `--json`; second sync 0 changes; a linked directory gives a note (scenarios 1 to 4)
- [ ] T028 [US4] Call `EnsurePrivateDir` at the creation sites in `internal/sync/sync.go`, `internal/cli/login.go`, `internal/cli/copy.go`, `internal/cli/mcp.go`, `internal/cli/settings.go`, `internal/cli/hooksets.go`, `internal/cli/edit.go`, `internal/cli/history_groups.go`, `internal/importer/importer.go` and `internal/history/group.go`, and tighten and report in `internal/sync/sync.go` and `internal/cli/sync.go` (contracts/cli.md "Private directories")

**Checkpoint**: all stories complete; full test suite green.

## Phase 7: Polish

- [ ] T029 [P] Update `docs/README.md` and `docs/guide/docs/user/corgi.md`, `docs/guide/docs/user/troubleshooting.md`, `docs/guide/docs/user/share-levels.md` (FR-019): endpoint entry with its effect on tools inside a session, linked-parent report and repair, private directories, pull result, and an upgrade note that names the copied gateway setup; follow `docs/guide/guide-rules.yaml`
- [ ] T030 [P] Add amendment notes to `specs/002-profile-isolation-levels/spec.md` (FR-018, FR-028, FR-034), `specs/004-corgi-integration/spec.md` (FR-010, FR-020b), `specs/005-neutralize-provider-switches/spec.md` (FR-001, FR-002) and `specs/006-profile-features/spec.md` (edge case for entries that cannot be placed)
- [ ] T031 Add one test in `tests/integration/linked_parent_test.go` that runs every command of FR-001 and FR-006 against one linked profile and compares the default setup before and after (SC-001), and one in `tests/integration/sync_idempotent_test.go` for SC-006 over all harnesses and share levels
- [ ] T032 Run `make check`, build for Linux with `GOOS=linux go build ./...`, walk through quickstart.md "By hand" in a temporary home, and record the results in `specs/010-isolation-hardening/research.md`

- [ ] T033 **Release gate, not for the pipeline**: Roland runs the real-login check of quickstart.md "Before release" (FR-011) and the result goes into `specs/010-isolation-hardening/research.md` R1. Implementation leaves this task unchecked

## Dependencies

- T001 to T003 before everything else.
- US1: T004 to T006 before T007; T007 before T008; T008 before T009 to T014; T015 after T007, T009 and T010.
- US2, US3 and US4 do not depend on each other. T023 needs T003 for the skip. T028 and T011 both edit
  `internal/sync/sync.go`, so they run one after the other.
- Phase 7 after all stories; T031 before T032.

## Parallel Examples

- US1: T005 and T006 after T004.
- After US1: T016 and T017 (one file, together), T021, T025.
- Polish: T029 and T030.

## Implementation Strategy

US1 alone is worth shipping: it stops the data loss. US2 follows because of the credential leak, then US3 and
US4. Each phase ends with a commit that passes the full suite.
