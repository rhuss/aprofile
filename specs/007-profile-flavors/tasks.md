---
description: "Task list for 007-profile-flavors"
---

# Tasks: Profile Flavors and Yolo

**Input**: Design documents from `specs/007-profile-flavors/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/ (cli.md, env-and-wrapper.md, harness-definition.md), quickstart.md

**Tests**: Required (TDD). Within each story, write the listed tests first and watch them fail before the implementation tasks.

**Organization**: Tasks are grouped by user story (spec.md US1 to US5).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: US1 to US5 from spec.md
- Paths are repository-relative

---

## Phase 1: Setup

**Purpose**: Confirm the baseline before changes.

- [X] T001 Run `go test ./...` and `go vet ./...` on the branch point and record the pass counts in `specs/007-profile-flavors/baseline.txt` (the pre-existing gofmt issue in `internal/tui/forms.go` from commit b32eb22 is fixed in T038)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Profile and harness definition data that every story needs.

### Tests first

- [X] T002 [P] Write failing tests in `internal/profile/flavor_test.go` for `Profile.Yolo` and `Profile.Flavors`: YAML round trip (`yolo`, `flavors` with `name`, `model`, `effort`, `yolo` as absent/true/false, `env` as `extra_env` entries), flavors saved sorted by name, and `Validate` refusing: a name not matching `^[a-z][a-z0-9-]{0,62}[a-z0-9]$`, the name `default`, duplicate names, a flavor with none of model/effort/yolo/env set, a model with control characters, an env entry with an invalid name or value (same rules as `extra_env`)
- [X] T003 [P] Write failing tests in `internal/harness/flavor_fields_test.go`: built-in `claude` has `flavor_model_arg: ["--model","{model}"]`, `effort_arg: ["--effort","{effort}"]`, `effort_values: [low, medium, high, xhigh, max]`, `yolo.args: ["--dangerously-skip-permissions"]`, `yolo.equivalents: ["--dangerously-skip-permissions"]`, a non-empty `yolo.description`; built-in `codex` has `flavor_model_arg: ["-m","{model}"]`, `effort_arg: ["-c","model_reasoning_effort={effort:toml}"]`, `effort_values: [none, minimal, low, medium, high, xhigh]`, `yolo.args: ["--dangerously-bypass-approvals-and-sandbox"]`, `yolo.equivalents: ["--dangerously-bypass-approvals-and-sandbox","--yolo"]`; `opencode` and `pi` have none; `ExpandFlavorModelArg` and `ExpandEffortArg` expand `{model}`, `{model:toml}`, `{effort}`, `{effort:toml}` with TOML escaping; `ManagedVarNames()` contains config_env, model_var, endpoint_var, all auth vars and `auth_clears`, `launch_clear` and `HERDR_AGENT`
- [X] T004 [P] Write failing loader validation tests in `internal/harness/flavor_fields_test.go` (`LoadFromBytes` cases, one error each naming the field): `flavor_model_arg` without or with two placeholders; `effort_arg` without placeholder; `effort_arg` without `effort_values`; `effort_values` without `effort_arg`; duplicate or whitespace effort values; `yolo.args` empty or with a placeholder; a `yolo.equivalents` entry not starting with `-`; an empty or multi-line `yolo.description`; plus `TestLaunchFieldsInAllFieldNames`-style check that the four new field names are in `allFieldNames`

### Implementation

- [X] T005 Add `Yolo bool` (`yaml:"yolo,omitempty"`), `Flavors []Flavor` (`yaml:"flavors,omitempty"`) and type `Flavor{Name, Model, Effort string; Yolo *bool; Env []ExtraEnvVar}` with yaml tags `name`, `model,omitempty`, `effort,omitempty`, `yolo,omitempty`, `env,omitempty` in `internal/profile/profile.go`; extend `Validate` with the T002 rules (reuse the `extra_env` checks for flavor env); sort flavors by name in `normalizeLists` or before save in `internal/profile/store.go`; add `(*Profile).Flavor(name) (*Flavor, bool)`
- [X] T006 Add `FlavorModelArg []string` (`flavor_model_arg`), `EffortArg []string` (`effort_arg`), `EffortValues []string` (`effort_values`), `Yolo *YoloOption` (`yolo`) with `YoloOption{Args, Equivalents []string; Description string}` to `internal/harness/definition.go`, plus `ExpandFlavorModelArg`, `ExpandEffortArg` (shared placeholder expansion with `ExpandModelArg`), `CarriesFlavorModel`, `CarriesEffort`, `CarriesYolo`, `YoloEquivalents` (defaults to `Args[0]`), `AcceptsEffort(v)` and `ManagedVarNames()` (research R6)
- [X] T007 Add validation for the new fields per `specs/007-profile-flavors/contracts/harness-definition.md` and append `flavor_model_arg`, `effort_arg`, `effort_values`, `yolo` to `allFieldNames` in `internal/harness/loader.go`
- [X] T008 [P] Add the built-in values from `specs/007-profile-flavors/data-model.md` with a comment citing research R1 to `internal/harness/builtin/claude.yaml`
- [X] T009 [P] Add the built-in values from `specs/007-profile-flavors/data-model.md` with a comment citing research R2 to `internal/harness/builtin/codex.yaml`
- [X] T010 Print the new fields in `aprofile harness show` text output (`line(...)` entries next to `model_arg`) in `internal/cli/harness.go`

Run T041 (constitution amendment) at the end of this phase, before any wrapper change, so the code never contradicts Principle V as written.

**Checkpoint**: T002 to T004 pass; `go test ./internal/profile ./internal/harness` green.

---

## Phase 3: User Story 1 - Define a flavor and start it from the shell (Priority: P1) MVP

**Goal**: `aprofile flavor add` plus `APROFILE_FLAVOR=<name>` starts the harness with the flavor's model, effort and variables.

**Independent Test**: add a flavor, `sync`, run the wrapper with and without `APROFILE_FLAVOR`, inspect argv and environment.

### Tests first

- [X] T011 [P] [US1] Write failing `/bin/sh` launch tests in `internal/wrapper/flavor_test.go` (reuse the stub from `internal/wrapper/launch_test.go`): Claude profile with model `sonnet` and flavor `deep` (model `opus`, effort `high`): `APROFILE_FLAVOR=deep` gives args `--model opus --effort high <caller args>` (wrapper options before caller args), env has `APROFILE_ACTIVE_FLAVOR=deep` and no `APROFILE_FLAVOR`; no variable gives the same argv and env as a profile without flavors (SC-002); a flavor with only effort keeps the profile model; with the profile model carried by the folder (`ANTHROPIC_MODEL` in the profile's `settings.json` `env` block) the flavor still passes `--model opus` (FR-010); caller arguments with spaces, empty strings and glob characters (`'a b'`, `''`, `'*'`) reach the stub unchanged after the `set --` composition (FR-011); Codex profile with model `gpt-a` (`model_arg`) and flavor model `gpt-b`: args contain `-m gpt-b` and no `-c model=...` (never both); Codex effort renders `-c model_reasoning_effort="high"`
- [X] T012 [P] [US1] Write failing tests in `internal/wrapper/flavor_test.go` for flavor variables: literal and `env:`/`file:` reference values set only for the chosen flavor; a broken reference in a flavor that is not chosen does not block a start; a broken reference in the chosen flavor fails closed (exit 1, message names the profile, stub not started); `APROFILE_FLAVOR_VARS` lists the chosen flavor's variable names and is absent when none; nested start: a second wrapper run with the first run's environment clears the names in `APROFILE_FLAVOR_VARS`, `APROFILE_ACTIVE_FLAVOR` and `APROFILE_FLAVOR_VARS` (same protections as the `APROFILE_SET_VARS` loop: never PATH, HOME, config_env, contract variables, `_aprofile_*`); extend `TestEnvironMatchesRenderedWrapper` in `internal/wrapper/environ_test.go` so `Environ` (login) drops `APROFILE_FLAVOR`, `APROFILE_ACTIVE_FLAVOR` and the inherited `APROFILE_FLAVOR_VARS` names and applies no flavor
- [X] T013 [P] [US1] Write failing tests in `internal/wrapper/fit_flavor_test.go` for `FlavorIssues`: flavor model on a harness without `flavor_model_arg`, effort on a harness without `effort_arg`, effort not in `effort_values`, flavor variable named like a `ManagedVarNames()` entry, a profile extra variable or an `APROFILE_*` name; each issue is non-fatal with `Field` set to `flavor:<name>:<setting>` (so `show` never attaches it to the profile's own `model:` line) and `Message` `flavor <f>: <setting> is ignored: <reason>`; the fix is `aprofile flavor edit <id> <f> --unset <field>` for model, effort or yolo, `--unset-env NAME` for a variable, and `aprofile flavor remove <id> <f>` when the bad setting is the flavor's only field; the renderer leaves the setting out
- [X] T014 [P] [US1] Write failing CLI tests in `internal/cli/flavor_test.go` for `aprofile flavor add <harness>/<name> <flavor>` with `--model`, `--effort`, `--env`, `--env-literal`: creates the flavor, prints `(run: aprofile sync)`, does not write the wrapper; refusals per `specs/007-profile-flavors/contracts/cli.md` (exists, bad name, `default`, nothing set, effort not accepted with accepted values listed, unsupported model/effort for the harness, taken variable name)

### Implementation

- [X] T015 [US1] Add `FlavorIssues(p, def)` and include it in `FitIssues` in `internal/wrapper/fit.go`, so `sync` notes (`internal/sync/sync.go`, `internal/cli/sync.go`), `show` problems and `doctor` `fitFindings` pick the issues up
- [X] T016 [US1] Extend the wrapper model in `internal/wrapper/env.go`: per flavor arm (variables with literal or reference form, `ExpandFlavorModelArg`, `ExpandEffortArg`, whether it replaces the profile `model_arg` options), skipping settings with `FlavorIssues`; add `APROFILE_ACTIVE_FLAVOR` and `APROFILE_FLAVOR_VARS` to `contractVars`; extend `Environ` per T012
- [X] T017 [US1] Render in `internal/wrapper/wrapper.go` per `specs/007-profile-flavors/contracts/env-and-wrapper.md`: selection block as the first section (read `APROFILE_FLAVOR` into `_aprofile_flavor`, unset it, `''`/`default` mean no flavor; unknown handling is T025), capture of all flavors' `env:` sources, the inherited `APROFILE_FLAVOR_VARS` cleanup loop with the existing protection `case`, `unset APROFILE_FLAVOR_VARS APROFILE_ACTIVE_FLAVOR`, the flavor `case` arm after the launch variables (resolve only the chosen flavor's references via `internal/secret/render.go`), and the `set --` argument composition with `exec '<binary>' "$@"` giving the order `[yolo] [model] [effort] <caller args>`; move the existing `unset` of the `_aprofile_src_*` capture temporaries from the end of `renderLaunch` to after the flavor arm, so flavor `env:` references resolve; keep today's exec line for profiles with neither flavors nor yolo
- [X] T018 [US1] Create `internal/cli/flavor.go` with the `flavor` parent command (no args: help) and `flavor add`, following the `group`/`mcp` pattern (`parseProfileRef`, shared `--env`/`--env-literal` parsing from `internal/cli/add.go` `splitEnv`), refusing via `validateFlavor(p *profile.Profile, def *harness.Definition, f profile.Flavor) error` (defined here: profile validation plus `FlavorIssues` for that flavor, CLI messages from `contracts/cli.md`); register it in `internal/cli/root.go`

**Checkpoint**: T011 to T014 pass; `go test ./internal/wrapper ./internal/cli` green.

---

## Phase 4: User Story 2 - Yolo on the profile and per flavor (Priority: P1)

**Goal**: profile yolo and per-flavor yolo with the three-state rule; the harness's yolo option passed once.

**Independent Test**: the six combinations of profile yolo (on, off) and flavor yolo (on, explicit off, not set), plus both profile settings without a flavor (SC-004).

### Tests first

- [X] T019 [P] [US2] Write failing `/bin/sh` launch tests in `internal/wrapper/flavor_test.go` for the yolo matrix of SC-004 on Claude (`--dangerously-skip-permissions`) and Codex (`--dangerously-bypass-approvals-and-sandbox`); a caller argument matching a `yolo.equivalents` entry (Claude `--dangerously-skip-permissions`; Codex `--dangerously-bypass-approvals-and-sandbox` and `--yolo`) suppresses the wrapper's own yolo option so it appears exactly once; the scan looks only at the caller's arguments, never at options the wrapper added
- [X] T020 [P] [US2] Write failing CLI tests in `internal/cli/flavor_test.go` and `internal/cli/edit_flavor_test.go`: `add`/`edit --yolo` and `--no-yolo` set and clear `Profile.Yolo`; both together refused; on a harness without `yolo`, `--yolo` refused with `harness <h> has no yolo option; --yolo is not supported for it` while `edit --no-yolo` clears a stored yolo; `flavor add --yolo`/`--no-yolo` set `Flavor.Yolo` to true/false, both together refused, refused on a harness without `yolo` (both flags) while `flavor edit --unset yolo` always works; the doctor fix for a stored yolo on such a harness is `aprofile edit <id> --no-yolo`; `FlavorIssues` reports profile yolo stored on a harness without `yolo`; `add`/`edit --yolo` print `(run: aprofile sync)` and leave the wrapper unwritten

### Implementation

- [X] T021 [US2] Add effective yolo to the wrapper model in `internal/wrapper/env.go` (profile value, overridden by the flavor's explicit value) and render in `internal/wrapper/wrapper.go` the equivalents scan over `"$@"` and the `set --` prepend of `yolo.args`
- [X] T022 [US2] Add `--yolo`/`--no-yolo` to `profileFlags` in `internal/cli/add.go` and to `editValueFlags`, `anyProfileFlagChanged` and `applyEditFields` in `internal/cli/edit.go`, with the refusals from T020
- [X] T023 [US2] Add `--yolo`/`--no-yolo` to `flavor add` in `internal/cli/flavor.go`; extend `FlavorIssues` in `internal/wrapper/fit.go` for yolo on a harness without `yolo`

**Checkpoint**: T019 and T020 pass.

---

## Phase 5: User Story 3 - An unknown flavor stops the start (Priority: P1)

**Goal**: unknown `APROFILE_FLAVOR` exits 2 before anything else; empty and `default` start plainly.

**Independent Test**: run wrappers with unknown, empty and `default` flavor names, including a profile with an unresolvable reference and a missing config folder.

### Tests first

- [X] T024 [P] [US3] Write failing `/bin/sh` launch tests in `internal/wrapper/flavor_test.go`: `APROFILE_FLAVOR=dep` on a profile with flavors `deep`, `quick` exits 2, prints `aprofile: profile claude/work has no flavor 'dep'; its flavors: deep, quick (after changing flavors, run: aprofile sync)` on standard error, stub not started; on a profile without flavors prints `...; it has no flavors (after changing flavors, run: aprofile sync)`; exit 2 also when the profile has an unresolvable `env:` reference, a missing config folder, a missing harness binary or a failing pre-launch hook (check runs first); `APROFILE_FLAVOR=` and `APROFILE_FLAVOR=default` start without flavor overrides and without `APROFILE_ACTIVE_FLAVOR`; values `*`, `deep;id`, `$(id)`, a value with a newline, ` deep` and `DEEP` give exit 2 and are printed literally (no expansion, no command run)

### Implementation

- [X] T025 [US3] Complete the selection block in `internal/wrapper/wrapper.go`: `case` over the profile's flavor names, otherwise `printf` the T024 message with the requested name as an argument (never interpolated into the format) to standard error and `exit 2`; render it for every wrapper, including profiles without flavors

**Checkpoint**: T024 passes.

---

## Phase 6: User Story 4 - Manage flavors from the command line (Priority: P2)

**Goal**: list, edit, remove, show, doctor, copy, and the `edit --env` refusal.

**Independent Test**: run add, list, edit and remove and compare `list`, the profile file and `show` after each step.

### Tests first

- [X] T026 [P] [US4] Write failing CLI tests in `internal/cli/flavor_test.go` for `flavor edit` (changes only given fields; `--unset model|effort|yolo` repeatable; `--unset-env NAME`; refusals: emptying the flavor points to `flavor remove`, set and unset of one field, unset of a field or variable not set, unknown flavor), `flavor remove` (unknown flavor refused), `flavor edit` and `flavor remove` print `(run: aprofile sync)` and leave the wrapper unwritten, `aprofile rename` keeps flavors and yolo, `flavor list` text (sorted, only set fields) and `--json` per `specs/007-profile-flavors/contracts/cli.md` (`format_version`, `profile`, `flavors` with `yolo` true/false/null, `env` entries `name`/`kind`/`reference`, literal values withheld)
- [X] T027 [P] [US4] Write failing tests in `internal/cli/edit_flavor_test.go`: `edit --env NAME=...` and `--env-literal` refused when a flavor sets `NAME` (`variable <N> is set by flavor <f>; remove it there first`)
- [X] T028 [P] [US4] Write failing tests in `internal/cli/list_show_flavor_test.go` and `internal/launch/report_test.go`: `show` prints `yolo: on (wrapper-only: <harness> <description>)` or the yolo-off line (no yolo line for a harness without a yolo option unless a stored yolo exists), and the flavors block; yolo on adds a `wrapper-only: yolo (applied as a launch option)` line and makes the folder not self-contained; flavors do not change the verdict; `show --json` has `yolo` and `flavors`; the profile's own `model:` line carries no flavor issue; `show` (text and JSON) reports, as information, a flavor variable the folder's settings file also sets
- [X] T029 [P] [US4] Write failing tests in `internal/doctor/doctor_flavor_test.go`: flavor fit issues reported as problems with a fix (`aprofile flavor edit <id> <f> --unset <field>`); a flavor variable that the profile folder's settings file also sets reported as information; wrapper reported stale after a flavor change until `sync`
- [X] T030 [P] [US4] Write failing tests in `internal/cli/copy_flavor_test.go`: same-harness copy carries flavors and yolo (deep copy); cross-harness copy adds `flavors` to `dropped_settings`, carries yolo to a target with `yolo` and prints `  yolo carried: on <target> it <description>`, otherwise adds `yolo` to `dropped_settings`; JSON report fields match

### Implementation

- [X] T031 [US4] Add `flavor edit`, `flavor remove` and `flavor list` (text and `--json`) to `internal/cli/flavor.go`
- [X] T032 [US4] Refuse flavor-owned names in `edit --env`/`--env-literal` in `internal/cli/edit.go`
- [X] T033 [US4] Add setting kind `yolo` with reason "applied as a launch option" in `internal/launch/carrier.go` (`DecideWith` when `p.Yolo` and the harness has `yolo`) and its `SettingName`/`ReasonText` in `internal/launch/report.go`
- [X] T034 [US4] Extend `show` text and `showJSON`/`profileJSON` in `internal/cli/list_show.go` (yolo line with the definition description, the yolo-off note, flavors block, JSON fields, the information line for flavor variables the folder's settings file also sets)
- [X] T035 [US4] Extend `internal/doctor/doctor.go`: info finding for flavor variables the folder's settings file also sets (read with `launch.ReadDoc`); flavor fit issues flow through `fitFindings`
- [X] T036 [US4] Extend `applySameHarnessSettings`, `applyCrossHarnessSettings`, `droppedCrossSettings` and the report output in `internal/cli/copy.go`

**Checkpoint**: T026 to T030 pass.

---

## Phase 7: User Story 5 - Manage flavors in the TUI (Priority: P3)

**Goal**: yolo toggle and flavor form in `aprofile ui`.

**Independent Test**: add and edit a flavor in the form and compare with the CLI result.

### Tests first

- [X] T037 [P] [US5] Write failing tests in `internal/cli/form_parity_test.go` and `internal/tui/forms_test.go`: the yolo toggle in the profile form gives the same profile as `--yolo`; the flavor form's values give the same flavor as `flavor add` with the same values; the effort field offers the definition's `effort_values`; the form's validation refuses an unaccepted effort and a taken variable name with the CLI messages

### Implementation

- [X] T038 [US5] Add `Yolo` to `FormValues` and a yolo toggle to the "Launch" section (only when the harness has `yolo`) in `internal/tui/forms.go`, mapped in `applyFormValues` (`internal/cli/add.go`) and `applyEditForm` (`internal/cli/edit.go`); first run `gofmt -w internal/tui/forms.go` to fix the pre-existing formatting issue from commit b32eb22
- [X] T039 [US5] Add a flavor form (name, model when the harness has `flavor_model_arg`, effort select, yolo select not set/on/off, variables as `NAME=value` lines) with huh `Validate` calling the `validateFlavor` closure passed in a `FlavorFormConfig{EffortValues []string; HasModel bool; Validate func(profile.Flavor) error}`, in `internal/tui/forms.go`
- [X] T040 [US5] Reach the flavor form from the profile view in `aprofile ui` (list, add, edit, remove): browse action in `internal/tui/browse.go`, key help in `internal/tui/view.go`, wiring in `internal/cli/ui.go`, and a browse test in `internal/tui/browse_test.go`

**Checkpoint**: T037 passes.

---

## Phase 8: Polish & Cross-Cutting Concerns

- [X] T041 Amend `.specify/memory/constitution.md` to 2.1.0 per research R8: Principle V (flavors are fixed settings chosen with `APROFILE_FLAVOR`; `APROFILE_ACTIVE_FLAVOR` and `APROFILE_FLAVOR_VARS` exist only while a flavor applies; the wrapper consumes `APROFILE_FLAVOR`), Principle I list (flavor model and effort arguments, effort values, yolo option, equivalents, description), Sync Impact Report entry, footer version and date
- [X] T042 [P] Write `docs/guide/docs/user/flavors.md` (flavors, yolo per harness, `APROFILE_FLAVOR`, unknown-flavor error, nested starts, and that wrappers must be regenerated with `aprofile sync` after upgrading and after every flavor change) and add it to `docs/guide/docs/SUMMARY.md`
- [X] T043 [P] Add the `flavor` commands and `--yolo`/`--no-yolo` to `docs/guide/docs/reference/commands.md`
- [X] T044 [P] Add `APROFILE_FLAVOR`, `APROFILE_ACTIVE_FLAVOR` and `APROFILE_FLAVOR_VARS` to the environment contract in `docs/README.md`, add the new definition fields to its "Harness definitions" section, and qualify its statement that a profile's settings are fixed for every launch (flavors are fixed settings chosen per start)
- [X] T045 Write `tests/integration/flavor_test.go` covering the `specs/007-profile-flavors/quickstart.md` scenarios with the stub harness (`newEnv`, `runWrapper`): flavor start, yolo matrix including Codex caller `--yolo`, unknown flavor exit 2, nested start, management commands, refusals; SC-005: a `harnesses.d` override gives `opencode` `effort_arg`, `effort_values` and `yolo`, and the CLI accepts them and the wrapper passes them with no code change; FR-024: after `edit --yolo`, `flavor add` and `sync`, the profile folder's `settings.json` and `config.toml` are byte-identical to a sync without them
- [X] T046 Extend `BenchmarkWrapperStartup` in `internal/wrapper/render_bench_test.go` with a profile that has 3 flavors and yolo on, started with `APROFILE_FLAVOR` set; run `go test ./internal/wrapper -run '^$' -bench WrapperStartup` and confirm both cases stay within the 50 ms budget
- [X] T047 Run `gofmt -l .`, `go vet ./...` and `go test ./...`; fix failures introduced by this feature
- [X] T048 Walk through `specs/007-profile-flavors/quickstart.md` against a built `bin/aprofile` in a hermetic HOME and record any deviation
- [X] T049 Update `docs/guide/docs/user/corgi.md` ("What stays with the wrapper") to mention that yolo and flavors apply only through the wrapper
- [X] T050 Run `make check` (gofmt check, vet, tests) as the final gate

---

## Dependencies & Execution Order

- Phase 1 → Phase 2 → stories.
- US1 (Phase 3) is the base for US2 and US3 (same wrapper sections). US3's selection block extends T016.
- US4 depends on US1 (flavor command file and fit issues) and US2 (yolo for `show` and `copy`).
- US5 depends on US1, US2 and US4 validation.
- Phase 8 after the stories; T041 to T044 can start once the contracts are stable (after US3).

### Parallel opportunities

- Phase 2: T002, T003, T004 (tests); T008 and T009 (data files).
- US1: T011 to T014 (four test files).
- US2: T019, T020. US4: T026 to T030. Phase 8: T042, T043, T044.

### Parallel example (US1 tests)

```text
T011 internal/wrapper/flavor_test.go (launch matrix)
T013 internal/wrapper/fit_test.go (FlavorIssues)
T014 internal/cli/flavor_test.go (flavor add)
```

## Implementation Strategy

1. MVP: Phases 1 to 3 (US1) give named flavors from the shell.
2. Add US2 (yolo) and US3 (unknown flavor), both P1, before any release.
3. US4 makes flavors manageable and visible; US5 adds the TUI.
4. Phase 8 amends the constitution, documents the feature and runs the end-to-end checks.
