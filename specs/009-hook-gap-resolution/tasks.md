# Tasks: Default-Setup Hook Gap Resolution

**Input**: Design documents from `/specs/009-hook-gap-resolution/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/cli.md, quickstart.md

**Tests**: The constitution mandates test-first development (Principle VII: "a failing test precedes
the implementation"), so every phase writes its tests first.

**Organization**: Tasks are grouped by user story; the stories build on each other here (US2
silences what US1 reports, US3 cleans up what US2 records) but each phase's independent test stands
on its own.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files; a [P] task never shares a file with a task it
  depends on; sequencing still follows Dependencies & Execution Order)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- Paths are repository-relative from the module root

## Global Constraints

Every task inherits these; they come from the constitution and the spec.

- Go, module `github.com/rhuss/aprofile`; standard library and the existing dependencies only, no
  new third-party module (Constitution, Technical Constraints).
- Platforms: Linux and macOS; this feature needs no platform-specific code.
- Tests run against temporary `HOME`/XDG directories and never touch the real home (Principle VII);
  new behavior is test-first, a failing test precedes the implementation.
- `gofmt` and `go vet` stay clean; the full suite is green before merge.
- `sync`, `PlanHooks` placement, `hook-sets import` and the managed-hooks record stay untouched
  (FR-006 and the spec's assumptions).
- Findings and fix lines print hook commands only, never secret values (Principle IV).

## Interfaces

Names and signatures the tasks share.

- `internal/profile`: `type Decline struct { Event, Matcher, Command string }`, yaml keys `event`,
  `matcher` (omitted when empty), `command`; field `Profile.DeclinedHooks []Decline`, yaml key
  `declined_hooks`, normalized on save (sorted by event, matcher, command; deduplicated per
  triple).
- `internal/hooksets`: `type HookEntry struct { Event, Matcher, Command string }`;
  `func ReadDefaultEntries(def *harness.Definition) ([]HookEntry, error)` (event-groups form;
  a missing file or key is an empty list, malformed JSON is the error, never a panic);
  `func ReadProfileEntries(def *harness.Definition, configDir string) ([]HookEntry, error)` (the
  same semantics for the profile's hook location);
  `func ApplyingSets(def *harness.Definition, lib map[string]*Set, p *profile.Profile) ([]*Set,
  []invalidSet)` (the loop `PlanHooks` uses today with its `Applies` and `ValidateFor` guards;
  invalid sets are excluded from the applying list and returned for PlanHooks' reporting; the
  definition parameter is what `ValidateFor` needs);
  `func Gaps(def *harness.Definition, defaultEntries, profileEntries []HookEntry, applying []*Set) []HookEntry`
  (uncovered default entries, deduplicated per triple, set bodies count as coverage; T014 adds a
  `declines []profile.Decline` parameter that silences declined entries, and the `shareFindings`
  caller passes the profile's `DeclinedHooks`);
  `type Ineffective struct { Decline profile.Decline; Kind string }` (`Kind` is `"stale"` or
  `"moot"`; a decline matching both conditions reports as moot);
  `func IneffectiveDeclines(def *harness.Definition, defaultEntries, profileEntries []HookEntry, applying []*Set, declines []profile.Decline, canReceiveGaps bool) []Ineffective`
  (one entry per decline, deduplicated);
  `func ShellQuote(v string) string` (shell single-quoting; the commands parse what it prints).
- `internal/cli`: `newHookSetsDeclineCmd() *cobra.Command` and `newHookSetsUndeclineCmd()
  *cobra.Command`, registered by `newHookSetsCmd()`, flags `--event`, `--matcher`, `--command`.

---

## Phase 1: Foundational (Blocking Prerequisites)

**Purpose**: The data and helpers every story needs. No user-visible behavior yet.

- [x] T001 [P] Failing table tests for the `declined_hooks` profile field in
  internal/profile/profile_test.go: normalization (sorted by event, matcher, command; one decline
  per triple; matcher serialized only when non-empty), validation (event and command non-empty),
  YAML round-trip.
- [x] T002 [P] Failing table tests for the default-setup hook entry reader in
  internal/hooksets/gaps_test.go: missing hook file or key is an empty entry list, event groups
  decode into (event, matcher, command) triples, an empty-string matcher equals an absent one,
  repeated copies of one triple collapse into one entry.
- [x] T003 [P] Implement the `Decline` struct and `DeclinedHooks` field in
  internal/profile/profile.go, next to `hook_sets`/`exclude_hook_sets` (constraints: uniqueness one
  per triple, sorting by event, matcher, command, matcher omitted when empty, event and command
  non-empty). Makes T001 pass.
- [x] T004 [P] Extract the applying-set loop from `PlanHooks` into an `ApplyingSets` helper in
  internal/hooksets/place.go and call it from `PlanHooks` (no behavior change; existing
  internal/hooksets tests stay green).
- [x] T005 [P] Implement the default-setup hook entry reader in internal/hooksets/gaps.go: read
  `def.DefaultPath(def.Hooks.File())`, decode key `def.Hooks.Key()` as event groups for the
  event-groups form (reuse the `ImportFromDefault` decode and `matcherOf`/`commandsOf`), return
  deduplicated entries; a missing file or key is an empty list, malformed JSON is the returned
  error, never a panic. Makes T002 pass.

**Checkpoint**: The profile stores declines and the entry reader works; user story work can begin.

---

## Phase 2: User Story 1 - See which default-setup hooks a profile is missing (Priority: P1) 🎯 MVP

**Goal**: `doctor` reports one information finding per content profile and missing default-setup
entry, with a paste-ready decline fix line and the accept description.

**Independent Test**: On a temp home, one `doctor --json` run reports the gap finding (kind `gap`,
event, matcher, command, `hook_gap` JSON field) for a content profile lacking the entry, nothing for
`none`/`all` profiles, and a diverged-copy profile reports the default entry as a gap next to its
existing divergence finding; the
finding's fix text names the decline command and the accept path.

- [x] T006 [P] [US1] Failing table tests for coverage evaluation in internal/hooksets/gaps_test.go:
  same event+matcher+command means covered (whoever placed it), a differing command or matcher is a
  different entry, an entry held by an applying set counts as covered, repeated default copies are
  one entry.
- [x] T007 [P] [US1] Failing doctor end-to-end tests in internal/doctor/doctor_gaps_test.go
  covering spec acceptance scenarios 1-5: gap reported per content profile, covered entry silent,
  changed command re-surfaces, `none`/`all` profiles, hook-location-less harnesses and files-form
  hook locations silent, diverged managed copy still reported as a gap, a malformed default or
  profile hook location becomes one problem finding
  naming the file while doctor completes; plus the FR-010 `hook_gap` JSON shape and the FR-003 fix
  text.
- [x] T008 [US1] Implement coverage evaluation and gap computation in internal/hooksets/gaps.go:
  default entries minus (profile hook-location entries, applying-set entries) per whole triple.
  Makes T006 pass.
- [x] T009 [US1] Wire the gap findings into `shareFindings` in internal/doctor/doctor.go: guard on
  `content` level and the event-groups form, severity info, message naming profile, event, matcher
  and command, additive `hook_gap` JSON field per contracts/cli.md. Makes T007 pass.
- [x] T010 [US1] Add the shared shell-quoting helper `ShellQuote` in internal/hooksets/gaps.go with
  table tests in internal/hooksets/gaps_test.go (plain value, value with spaces, value with a
  single quote, value with `$` and backticks), and render the fix lines in
  internal/doctor/doctor.go: the full `aprofile hook-sets decline <id> --event ...
  [--matcher ...] --command ...` invocation with quoted values, plus the accept description ("put
  the entry into a hook set that applies, then `aprofile sync`").

**Checkpoint**: The detection works end to end; the decline command the fix line prints becomes real
in User Story 2.

---

## Phase 3: User Story 2 - Record that a hook is declined for a profile (Priority: P2)

**Goal**: `hook-sets decline` records the decision in the profile definition, silences that
profile's gap finding, is listed by `show`, and travels with `copy`.

**Independent Test**: Run the decline command a doctor fix line printed; a following `doctor` run is
quiet for that entry while other profiles keep their findings; `show` lists the decline next to the
hook sets; a same-harness `copy` carries it and a cross-harness `copy` drops it with a
`declined_hooks_left_out` report entry.

- [x] T011 [P] [US2] Failing CLI tests for `hook-sets decline` in internal/cli/hooksets_gaps_test.go:
  records the decline (T001/T003 shape) and silences the finding, refuses when the default setup
  holds no such entry (naming what was searched), refuses for `none`/`all` profiles and harnesses
  without an event-groups hook location, idempotent re-decline reports the standing decline, and
  `sync` still places a declined entry an applying set holds, decline intact (US2 scenario 4).
- [x] T012 [P] [US2] Failing show and copy tests: `declined hooks:` line next to `hook sets:` and
  the `declined_hooks` JSON field in internal/cli/list_show_gaps_test.go; same-harness carry,
  cross-harness drop and the report fields in internal/cli/copy_gaps_test.go.
- [x] T013 [US2] Implement `hook-sets decline <harness>/<name> --event <event> [--matcher <matcher>]
  --command <command>` in internal/cli/hooksets.go per contracts/cli.md (profile resolution like
  `reapply`, FR-005 refusals, sorted deduplicated write). Makes T011 pass.
- [x] T014 [US2] Extend `Gaps` in internal/hooksets/gaps.go with a `declines []profile.Decline`
  parameter that silences exactly that profile's declined entries, and pass `p.DeclinedHooks` from
  `shareFindings` in internal/doctor/doctor.go (FR-006: placement untouched; a set still places a
  declined entry).
- [x] T015 [US2] List declines in `show` and carry `declined_hooks` in `show --json` (and the shared
  profile JSON) in internal/cli/list_show.go per contracts/cli.md. Makes the show half of T012 pass.
- [x] T016 [US2] Carry declines in `copy` within the same harness and drop them across harnesses,
  with `declined_hooks_carried`/`declined_hooks_left_out` report fields, in internal/cli/copy.go.
  Makes the copy half of T012 pass.

**Checkpoint**: The full workflow works: detect, decline, quiet, list, copy.

---

## Phase 4: User Story 3 - Take a decline back and keep the record honest (Priority: P3)

**Goal**: `hook-sets undecline` removes a decline, and `doctor` points out stale and moot declines
with paste-ready undo fix lines.

**Independent Test**: Decline an entry, remove the entry from the default setup, and one `doctor`
run reports the stale decline with an undecline fix line that, pasted, empties the record; a set
covering a declined entry yields a moot finding; a share-level change away from `content` yields a
moot finding for the stranded decline.

- [x] T017 [P] [US3] Failing CLI tests for `hook-sets undecline` in internal/cli/hooksets_gaps_test.go:
  removes the decline and lets the gap return, refuses when no matching decline exists (naming what
  was searched), still works for a decline stranded by a level change.
- [x] T018 [P] [US3] Failing doctor tests for stale and moot findings in
  internal/doctor/doctor_gaps_test.go: stale (default setup lost the entry), moot (entry covered by
  the location or an applying set), moot (profile can no longer receive gap findings, including a
  level change to `none`/`all`, US3 scenario 4), each with the `hook_gap` kind and an undecline
  fix line (FR-009, FR-010).
- [x] T019 [US3] Implement `hook-sets undecline <harness>/<name> --event <event> [--matcher <matcher>]
  --command <command>` in internal/cli/hooksets.go per contracts/cli.md (FR-008). Makes T017 pass.
- [x] T020 [US3] Implement stale/moot evaluation and its findings in internal/hooksets/gaps.go and
  internal/doctor/doctor.go, with the undecline fix lines; they appear for every profile holding a
  decline, outside the gap guard's content-level check. Makes T018 pass.

**Checkpoint**: All eight stages of the record lifecycle hold (see data-model.md state transitions).

---

## Phase 5: Polish & Cross-Cutting Concerns

- [x] T021 [P] Document the gap finding, both fixes and the two commands in the README.md hook-set
  section (FR-011).
- [x] T022 Run `gofmt`, `go vet` and the full test suite (`go test ./...`) until green.
- [x] T023 Run the quickstart.md scenarios against a temporary home and record the outcome.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Foundational (Phase 1)**: blocks all stories; T003/T004/T005 need T001/T002 written first.
- **US1 (Phase 2)**: after Phase 1; tests T006/T007 precede implementation T008-T010.
- **US2 (Phase 3)**: after US1 (the decline command's fix line and the silencing build on the gap
  evaluation).
- **US3 (Phase 4)**: after US2 (stale/moot evaluate recorded declines).
- **Polish (Phase 5)**: after all stories.

### Parallel Opportunities

- T001 and T002 (different test files); then T003, T004, T005 (different implementation files).
- T006 and T007; T011 and T012; T017 and T018 (test-writing pairs).
- T021 alongside nothing else in Phase 5, but it can start once US2 names the commands.

### Within Each Story

Tests first (they must fail), then implementation, then wiring; same-file tasks stay sequential
(T009 before T010, T013 before T014).

---

## Implementation Strategy

### MVP First (User Story 1)

Foundational + US1 deliver the detection, the feature's whole value. Validate with the US1
independent test, then continue: US2 makes the printed decline command real and the report quiet
for recorded decisions, US3 closes the honesty loop.

### Incremental Delivery

Each checkpoint leaves `doctor` consistent: after US1 it reports gaps; after US2 it respects
declines; after US3 it also cleans up dead ones.

---

## Notes

- [P] tasks never share a file with a task they depend on.
- Every task ends with the affected package's tests run (`go test ./internal/<pkg>/...`).
- No task may change `PlanHooks` placement behavior, `hook-sets import`, or the managed-hooks record
  (FR-006, spec assumptions).
- Values printed by doctor and values parsed by the commands share the one quoting helper (SC-003).
