# Implementation Plan: Profile Flavors and Yolo

**Branch**: `007-profile-flavors` | **Date**: 2026-12-11 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/007-profile-flavors/spec.md`

## Summary

Profiles gain a yolo setting and named flavors (model, effort, yolo, variables). The generated
POSIX sh wrapper selects a flavor from `APROFILE_FLAVOR` as its very first step (unknown name:
exit 2), applies the flavor's variables and options, adds the harness's yolo option unless the
caller already passed an equivalent, and publishes `APROFILE_ACTIVE_FLAVOR` and
`APROFILE_FLAVOR_VARS` so nested starts clear what a flavor set. How each harness takes a flavor
model, an effort and yolo is new harness definition data (`flavor_model_arg`, `effort_arg`,
`effort_values`, `yolo`), filled for Claude Code and Codex from the checks in
[research.md](research.md). Management is a new `aprofile flavor` command group, `--yolo`/`--no-yolo`
on `add`/`edit`, a TUI flavor form, and reporting in `show`, `copy`, `sync` and `doctor`. The
constitution gets a MINOR amendment (2.1.0) for Principle V and Principle I.

## Technical Context

**Language/Version**: Go (version from `go.mod`, 1.24 or newer)

**Primary Dependencies**: cobra (CLI), gopkg.in/yaml.v3 (profiles, definitions), charmbracelet/huh (TUI forms); no new dependencies

**Storage**: profile YAML files under the aprofile config dir; harness definitions embedded YAML plus `harnesses.d` overrides

**Testing**: `go test ./...` (unit tests per package, `/bin/sh` wrapper launches with a stub binary, integration tests in `tests/integration` with the stub harness); `make check` (gofmt, vet, tests)

**Target Platform**: macOS and Linux; generated wrappers are POSIX sh

**Project Type**: CLI tool

**Performance Goals**: wrapper start-up stays within the existing 50 ms budget of `BenchmarkWrapperStartup` (`internal/wrapper/render_bench_test.go`), also for a profile with 3 flavors and yolo on; the wrapper adds only shell `case` and loop work, no extra processes

**Constraints**: no harness-name branching in core code (Principle I); no writes into the profile folder for flavors or yolo (FR-024); secrets never in generated artifacts (Principle IV, references resolve at start); start without flavor and with yolo off keeps the harness argv and environment unchanged (SC-002)

**Scale/Scope**: a handful of flavors per profile; four built-in harnesses, two of which (Claude Code, Codex) get the new definition data

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Check | Result |
|-----------|-------|--------|
| I. Harness Knowledge Is Data | Flavor model, effort, effort values, yolo option, its caller equivalents and description are definition fields; core code reads them generically; OpenCode and pi simply lack them | Pass (Principle I list extended by the amendment) |
| II. Never Fight the Harness | No writes into the profile folder or harness settings; options are passed at launch | Pass |
| III. Profile Isolation by Construction | Flavors live in the profile file; nested starts clear flavor variables through `APROFILE_FLAVOR_VARS`; share levels and history groups unaffected | Pass |
| IV. No Secrets in Generated Artifacts | Flavor variables use the existing reference forms; the wrapper resolves only the chosen flavor's references at start; literals follow `extra_env` rules | Pass |
| V. Transparent Wrappers, Pull-Only Integration | Wrappers stay exec-style; per-start flavor choice and conditional contract variables need the 2.1.0 amendment (FR-026); registry unchanged | Pass with amendment |
| VI. Scriptable First, Colorful Second | `flavor list --json`, `show --json` additions, plain text output, TUI optional | Pass |
| VII. Tests Never Touch the Real Home | Tests use `testutil.HermeticHome` and the stub harness | Pass |

Post-design re-check: the design keeps every row above; no Complexity Tracking entries.

## Global Constraints (copied from the spec)

- Flavor names: `^[a-z][a-z0-9-]{0,62}[a-z0-9]$`, unique per profile, `default` reserved (selecting it means no flavor).
- Unknown flavor: exit status 2, message on standard error, checked before every other wrapper check.
- `APROFILE_FLAVOR` is consumed; `APROFILE_ACTIVE_FLAVOR` and `APROFILE_FLAVOR_VARS` exist only while a flavor applies (and the latter only when it sets variables).
- Cleanup protections: never PATH, HOME, config_env variables, contract variables, `_aprofile_*`.
- Argument order: `[yolo] [model] [effort] <caller args>`; yolo option once, skipped when a caller argument is an equivalent.
- Only `sync` writes wrappers; no writes into the profile folder for yolo or flavors.

## Project Structure

### Documentation (this feature)

```text
specs/007-profile-flavors/
├── spec.md
├── plan.md               # this file
├── research.md           # R1-R10: harness facts and design decisions
├── data-model.md         # Profile, Flavor, definition fields, env contract
├── quickstart.md         # validation scenarios
├── contracts/
│   ├── cli.md                 # commands, flags, messages, JSON
│   ├── env-and-wrapper.md     # contract variables and wrapper order
│   └── harness-definition.md  # new definition fields and validation
├── checklists/requirements.md
└── tasks.md              # /speckit-tasks output
```

### Source Code (repository root)

```text
internal/
├── profile/
│   ├── profile.go            # Yolo, Flavors, Flavor type; Validate rules
│   ├── store.go              # flavors sorted on save
│   └── flavor_test.go
├── harness/
│   ├── definition.go         # FlavorModelArg, EffortArg, EffortValues, Yolo; Expand helpers; ManagedVarNames
│   ├── loader.go             # validation, allFieldNames
│   ├── builtin/claude.yaml   # new fields (R1)
│   ├── builtin/codex.yaml    # new fields (R2)
│   └── flavor_fields_test.go
├── wrapper/
│   ├── env.go                # model: flavor arms, yolo, protected names; Environ clearing for login
│   ├── wrapper.go            # selection block, cleanup loop, flavor arm, yolo, set -- exec
│   ├── fit.go                # flavor and yolo fit issues
│   └── flavor_test.go        # render + /bin/sh launch matrix, Environ parity
├── launch/
│   ├── carrier.go            # setting kind yolo, reason "applied as a launch option"
│   └── report.go             # ReasonText, SettingName for yolo
├── cli/
│   ├── flavor.go             # aprofile flavor add|edit|remove|list
│   ├── add.go, edit.go       # --yolo/--no-yolo; edit --env refusal of flavor names
│   ├── list_show.go          # show text and JSON
│   ├── copy.go               # same-harness copy, cross-harness report
│   ├── harness.go            # harness show lines for new fields
│   ├── root.go               # register flavor command
│   └── flavor_test.go
├── doctor/doctor.go          # flavor fit findings, folder-overrides-flavor-variable info
├── sync/sync.go              # notes for ignored flavor settings (through FitIssues)
└── tui/
    ├── forms.go              # yolo toggle; flavor form
    ├── browse.go, view.go    # flavor action and key help in aprofile ui
    └── browse_test.go

tests/integration/flavor_test.go   # end-to-end scenarios from quickstart.md

docs/
├── README.md                          # env contract: new variables
└── guide/docs/
    ├── user/flavors.md                # new page
    ├── user/corgi.md                  # yolo and flavors stay with the wrapper
    ├── reference/commands.md          # flavor commands, --yolo
    └── SUMMARY.md

.specify/memory/constitution.md        # 2.1.0 amendment
```

**Structure Decision**: single Go module; the feature touches existing packages and adds
`internal/cli/flavor.go` plus tests and one guide page.

## Design

### Profile and validation

- `Profile.Yolo bool` (`yolo,omitempty`), `Profile.Flavors []Flavor` (`flavors,omitempty`),
  `Flavor{Name, Model, Effort string; Yolo *bool; Env []ExtraEnvVar}`. Saved sorted by name.
- `profile.Validate` adds definition-independent rules (data-model.md). Env entries reuse the
  existing `extra_env` checks.

### Harness definition

- New fields and validation per [contracts/harness-definition.md](contracts/harness-definition.md).
- Helpers: `ExpandFlavorModelArg(model)`, `ExpandEffortArg(effort)` (same placeholder handling as
  `ExpandModelArg`, TOML escaping for `:toml`), `CarriesFlavorModel()`, `CarriesEffort()`,
  `CarriesYolo()`, `YoloEquivalents()`, and `ManagedVarNames()` (research R6).

### Wrapper

- Rendering order per [contracts/env-and-wrapper.md](contracts/env-and-wrapper.md).
- `newModel` gains the flavor arms (per flavor: variables to set with their carrier form, model
  options, effort options, effective yolo), skipping settings with fit issues.
- Profiles with neither flavors nor yolo keep today's exec line; the selection block and the
  `APROFILE_FLAVOR_VARS` cleanup are rendered for every wrapper (FR-008, SC-006).
- `contractVars` gains `APROFILE_ACTIVE_FLAVOR` and `APROFILE_FLAVOR_VARS`.
- `Environ` (login) drops `APROFILE_FLAVOR`, `APROFILE_ACTIVE_FLAVOR` and clears inherited
  `APROFILE_FLAVOR_VARS` names; it applies no flavor and no yolo.

### Fit checks

- `FlavorIssues(p, def)` (non-fatal): flavor model, effort or yolo the harness cannot take; effort
  not in `effort_values`; taken variable names; profile yolo on a harness without yolo.
- CLI and TUI refuse when an issue would arise from the change; `sync` prints notes; `doctor`
  reports problems; the renderer leaves the setting out.

### CLI

- `aprofile flavor` group per [contracts/cli.md](contracts/cli.md), following the `group`/`mcp`
  command pattern (`parseProfileRef`, `writeJSON`, `format_version`).
- `add`/`edit`: `--yolo`, `--no-yolo` (mutually exclusive), added to `editValueFlags` and
  `anyProfileFlagChanged`; `edit --env`/`--env-literal` refuse names a flavor sets.
- `show`: yolo line, flavors block, JSON fields; launch report setting kind `yolo`.
- `copy`: same-harness copies flavors and yolo; cross-harness drops flavors and reports yolo.
- `harness show`: lines for the new fields.

### TUI

- Profile form: yolo toggle in the "Launch" section (only when the harness has yolo).
- Flavor form from the profile view in `aprofile ui`: list, add, edit, remove; name, model (only
  when the harness has a flavor model option), effort select (definition values), yolo select
  (not set, on, off), variables as `NAME=value` lines; huh `Validate` calls the shared validation.

### Constitution and docs

- Constitution 2.1.0 per research R8, with a Sync Impact Report entry.
- Guide page `user/flavors.md`, command reference rows, `docs/README.md` env contract, `SUMMARY.md`.

## Implementation Phases

1. **Data**: profile fields and validation; definition fields, validation, helpers, built-in data.
2. **Wrapper**: selection, cleanup, flavor arms, yolo, exec composition, Environ; fit issues.
3. **CLI**: `flavor` commands; `--yolo`; `edit --env` refusal; `show`, `copy`, `harness show`, `sync` notes, `doctor`.
4. **TUI**: yolo toggle and flavor form.
5. **Docs and constitution**: amendment, guide, references, env contract.
6. **Integration tests**: quickstart scenarios end to end.

## Complexity Tracking

No constitution violations: the Principle V tension is resolved by the 2.1.0 amendment that is
part of this feature (FR-026).
