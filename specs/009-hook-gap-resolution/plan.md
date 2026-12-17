# Implementation Plan: Default-Setup Hook Gap Resolution

**Branch**: `009-hook-gap-resolution` | **Date**: 2026-12-16 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/009-hook-gap-resolution/spec.md`

## Summary

`doctor` gains a third information finding: for every `content` profile of a harness with an
event-groups hook location, each default-setup hook entry (event, matcher, command) that is neither
in the profile's hook location nor held by an applying hook set is reported with a paste-ready fix
line. Two new `hook-sets` subcommands, `decline` and `undecline`, record and remove per-profile
declines of whole entries; declines live in the profile definition next to `hook_sets` and
`exclude_hook_sets`, silence the gap finding for that profile, and are listed by `show`, carried by
`copy` within the same harness, and reported by `doctor` when they go stale or moot. `sync`, set
placement and `hook-sets import` are untouched.

## Technical Context

**Language/Version**: Go (module `github.com/rhuss/aprofile`), single static binary.

**Primary Dependencies**: cobra for commands; standard library otherwise. No new third-party
dependencies.

**Storage**: profile definition YAML (declines, next to `hook_sets`/`exclude_hook_sets`); hook set
library YAML (read-only); harness settings JSON (read-only). The managed-hooks record stays
read-only here.

**Testing**: `go test ./...` against temporary `HOME`/XDG directories (Constitution VII);
table-driven tests for matching; doctor tests follow `doctor_hook_test.go` scaffolding.

**Target Platform**: Linux and macOS.

**Project Type**: CLI tool (scriptable first, TUI untouched).

**Performance Goals**: `doctor` reads the default setup's hook location once per harness and each
profile's hook location once; no extra passes over the library.

**Constraints**: no behavior change to `sync`, `planEventGroups`, `hook-sets import` or the
managed-hooks record; findings print hook commands, never secret values.

**Scale/Scope**: one new doctor finding class, one profile field, two CLI subcommands, `show`/`copy`
wiring, README section.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Harness Knowledge Is Data**: PASS. Gap detection reaches the default setup's and the
  profile's hooks only through `def.Hooks` (form, file, key) and `def.DefaultPath`; the
  event-groups/files-form branch reads the declared form, never a harness name. The matcher
  semantics follow the harness's own encoding, decoded by the shared helpers.
- **II. Never Fight the Harness**: PASS. Detection and decline recording write nothing into harness
  config dirs; declines live in aprofile's own profile store. Idempotent by construction (records
  only).
- **III. Profile Isolation by Construction**: PASS. Nothing new flows into profiles; the feature
  observes and records decisions. `none` and `all` profiles are excluded by FR-004.
- **IV. No Secrets in Generated Artifacts**: PASS. Findings and fix lines print hook commands, which
  are the user's own configuration, not values aprofile derived from profile settings. The library
  loader's secret checks continue to guard anything read from the default setup.
- **V. Transparent Wrappers, Pull-Only Integration**: PASS. No wrapper or external-tool changes.
- **VI. Scriptable First, Colorful Second**: PASS. Both new capabilities are CLI subcommands;
  `doctor --json` and `show --json` carry the new data as additive fields. No TUI changes.
- **VII. Tests Never Touch the Real Home**: PASS. All new tests use temporary homes; matching logic
  is table-driven.

No violations; Complexity Tracking stays empty.

## Project Structure

### Documentation (this feature)

```text
specs/009-hook-gap-resolution/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/
│   └── cli.md           # Phase 1 output: command and JSON schemas
├── checklists/
│   └── requirements.md  # specify output
└── tasks.md             # /speckit-tasks output
```

### Source Code (repository root)

```text
internal/
├── hooksets/
│   ├── gaps.go            # NEW: default-setup entry extraction, coverage matching,
│   │                      #      decline evaluation (gap / stale / moot), fix-line quoting
│   └── gaps_test.go       # NEW: table-driven matching and evaluation tests
├── doctor/
│   ├── doctor.go          # shareFindings calls the gaps evaluation and emits findings
│   └── doctor_gaps_test.go# NEW: temp-home end-to-end finding tests
├── profile/
│   ├── profile.go         # DeclinedHooks field, validation, normalization
│   └── profile_test.go    # NEW cases: decline normalization, validation, round-trip
├── cli/
│   ├── hooksets.go        # NEW subcommands: decline, undecline
│   ├── list_show.go       # show lists declines; show --json additive field
│   ├── copy.go            # carries declines within a harness, drops them across
│   ├── hooksets_gaps_test.go  # NEW: decline and undecline command tests
│   ├── list_show_gaps_test.go # NEW: show listing and JSON field tests
│   └── copy_gaps_test.go  # NEW: copy behavior for declines
README.md                  # hook-set section: the gap finding, decline and accept
```

**Structure Decision**: single Go module, existing internal packages. The pure logic (entry
extraction from the default setup, triple matching, decline evaluation) lives in `internal/hooksets`
next to the placement code it shares helpers with (`matcherOf`, `commandsOf`, `ImportFromDefault`'s
default-setup reader); `doctor` consumes it; the CLI layer only wires commands and output.

## Complexity Tracking

> **Fill ONLY if Constitution Check has violations that must be justified**

None.
