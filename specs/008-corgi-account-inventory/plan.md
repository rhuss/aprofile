# Implementation Plan: Export Targets

**Branch**: `008-corgi-account-inventory` | **Date**: 2026-12-13 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/008-corgi-account-inventory/spec.md`

## Summary

Profiles gain an `export_to` marker and a versioned, deterministic export document; settings
gain an `exports` section mapping target names to argument-array commands; and the registry
write of every non-dry-run `sync` runs each configured target once, feeding it that target's
document on stdin (research R1: `sync` is the only registry-rewriting command, so this is the
one hook point). A failing, missing or hanging target only warns (30-second timeout), never
changes the exit status, and never stops the other targets. `aprofile export <target>` prints
the bytes the automatic run would send, `aprofile sync --export <target>` runs one target by
hand, `doctor` and `show` report the configuration. The registry gains `export_to`, `yolo` and
`flavors` additively at `format_version` 1 (research R6), and the constitution gets the 2.2.0
MINOR amendment of Principle V (user-enabled targets may write into other tools; aprofile's own
code stays pull-only). New `internal/export` package; no new dependencies.

## Technical Context

**Language/Version**: Go (version from `go.mod`, 1.24 or newer)

**Primary Dependencies**: cobra (CLI), gopkg.in/yaml.v3 (settings, profiles), standard library
`os/exec`; no new dependencies

**Storage**: profile YAML files and `settings.yaml` under the aprofile config dir;
`registry.json` under the data dir; no new persisted state (aprofile records nothing about what
it sent)

**Testing**: `go test ./...` (table-driven unit tests per package with `testutil` hermetic
homes; stub target scripts in `/bin/sh`), integration tests in `tests/integration`;
`make check` (gofmt, vet, tests)

**Target Platform**: macOS and Linux (no platform-specific code in this feature)

**Project Type**: CLI tool

**Performance Goals**: a sync with no configured target runs zero subprocesses and gains no
measurable time; each configured target adds at most the command's own runtime, bounded by the
30-second timeout

**Constraints**: no target-name or harness branching in core code (Principle I: target names
are data); no secrets in the document or the registry (Principle IV, SC-004); failing targets
never change any exit status (FR-007, SC-002); byte-identical documents for identical state
(FR-005); no writes outside aprofile's own files by aprofile's own code (Principle V as
amended)

**Scale/Scope**: a handful of targets, a handful of marked profiles per target; documents of at
most a few dozen entries

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Check | Result |
|-----------|-------|--------|
| I. Harness Knowledge Is Data | Target names are data (marker values and settings keys); core code never branches on a target or harness name to decide export behavior; the document builder reads definition-free profile data only | Pass |
| II. Never Fight the Harness | No writes into any harness's files; targets run after aprofile's own writes complete | Pass |
| III. Profile Isolation by Construction | No config-dir or share-level changes; the document carries location and identity fields only | Pass |
| IV. No Secrets in Generated Artifacts | The document and the registry extension enumerate display and location fields only; no model, env, auth or reference fields exist in the types (SC-004 verifies by scanning) | Pass |
| V. Transparent Wrappers, Pull-Only Integration | aprofile's own code stays pull-only and ships no target command; the 2.2.0 MINOR amendment (FR-012) states that user-enabled export targets may run commands that write into other tools | Pass with amendment (part of this feature) |
| VI. Scriptable First, Colorful Second | Everything is a CLI surface (`edit` flags, `export`, `sync --export`, `doctor`, `show`); `sync --json` gains an additive `export_targets` section; no TUI in scope | Pass |
| VII. Tests Never Touch the Real Home | All tests run under hermetic temp homes with stub target scripts; document determinism covered by byte-comparison tests | Pass |

Post-design re-check: the design keeps every row above; no Complexity Tracking entries.

## Global Constraints (copied from the spec and research)

- FR-006 trigger: the registry write of a non-dry-run `sync`, and nothing else (research R1);
  targets run whether or not the registry content changed.
- Target ABI: configured argv verbatim, document on stdin as the only input, inherited cwd and
  environment; absolute paths are the only location contract.
- Target warnings are never `Result.Problems` (they must not affect the exit status, research
  R2).
- Document determinism: sorted profiles and flavors, fixed key order, two-space indent,
  `SetEscapeHTML(false)`, trailing newline (same encoder settings as `registry.Marshal`, R5).
- Registry fields are additive at `format_version` 1 with per-field comments (R6).
- `exports` entries load leniently; a malformed entry is a doctor finding and a warned,
  skipped target, never a load failure (R3).
- Settings shape: `exports: {<name>: [argv...]}`; names are non-empty, whitespace-free strings.
- Timeout: 30 seconds per target command, constant, not configurable (spec assumption).

## Project Structure

### Documentation (this feature)

```text
specs/008-corgi-account-inventory/
├── spec.md
├── plan.md                      # this file
├── research.md                  # R1-R10: code-study decisions
├── data-model.md                # Profile/Settings/Registry extension, Document, target run
├── quickstart.md                # validation scenarios with a stub adapter
├── contracts/
│   └── export-targets.md        # document ABI, settings section, CLI surfaces
├── checklists/requirements.md
└── tasks.md                     # /speckit-tasks output
```

### Source Code (repository root)

```text
internal/
├── profile/
│   ├── profile.go               # ExportTo field; name rule in Validate; FlavorYolo helper
│   ├── store.go                 # export_to sorted, deduplicated on save
│   └── export_to_test.go
├── config/
│   └── config.go                # Settings.Exports (yaml.Node map, lenient decode),
│                                #   ExportTargets()/ExportCommand(name), ExportProblems
├── registry/
│   └── registry.go              # Entry: export_to, yolo, flavors (additive at v1)
├── export/                      # NEW package
│   ├── doc.go                   # Document/DProfile/DFlavor, version 1, deterministic Marshal
│   ├── build.go                 # Build(target) from the profile store + paths (R4 helper)
│   ├── run.go                   # Run: sorted targets, exec.CommandContext, 30s, capture
│   └── export_test.go           # table-driven: shape, order, determinism, secrets absent
├── sync/
│   └── sync.go                  # Options.ExportOnly; post-registry-write target run;
│                                #   Result.ExportRuns; registry entry extension
├── cli/
│   ├── export.go                # NEW: aprofile export <target>
│   ├── sync.go                  # --export flag, fail-fast validation, warning output,
│   │                            #   --json export_targets section
│   ├── edit.go                  # --export-to (repeatable), --unset-export-to; editValueFlags
│   ├── list_show.go             # show: export target line, --json field
│   ├── copy.go                  # verify export_to carries (same- and cross-harness)
│   └── root.go                  # register export command
└── doctor/
    └── doctor.go                # findings: unconfigured marker targets, malformed exports

tests/integration/export_targets_test.go   # quickstart scenarios end to end

docs/
├── README.md                              # exports section, target ABI pointer
└── guide/docs/
    ├── user/export-targets.md             # short new page
    └── reference/commands.md              # export, sync --export, edit --export-to rows

.specify/memory/constitution.md            # 2.2.0 MINOR amendment of Principle V
```

**Structure Decision**: single Go module; one new package (`internal/export`) because the
document and runner are one cohesive concern with no callers outside sync and the CLI; the rest
touches existing packages along their established seams.

## Design

### Marker and validation (profile)

- `Profile.ExportTo []string` (`export_to,omitempty`). `profile.Validate` (definition-free)
  checks each name is non-empty and whitespace-free; duplicates collapse; saved sorted (the
  `hook_sets` pattern).
- `Profile.FlavorYolo(f)` (R8): the single definition of effective yolo for document, registry
  and future callers.
- `edit --export-to <name>` (repeatable `StringSlice`, replaces the list) and
  `--unset-export-to` (mutually exclusive with it); both in `editValueFlags` and
  `anyProfileFlagChanged`; leave the change unsynced like every other `edit` flag. `copy`
  carries the field (assert in copy tests).

### Settings (config)

- `Settings.Exports map[string]yaml.Node` + `ExportProblems []string`. On load, each entry
  decodes into `[]string`; a failing entry becomes a problem line naming `exports.<name>` and
  is omitted from the valid set. `ExportNames() []string` sorted;
  `ExportCommand(name) ([]string, bool)`. Existing strict behavior for every other settings
  key is untouched (R3).

### Document (export)

- `Build(store, paths, target)` walks the store's profiles, keeps those marked for `target`,
  and emits the versioned document from [data-model.md](data-model.md). `wrapper_path` via the
  wrapper-name helper extracted from sync (R4); flavors via the profile's stored list and
  `FlavorYolo`; `label` via the profile's display label. Marshal with `registry.Marshal`'s
  encoder settings (R5). The builder never reads the registry (spec clarification).
- Byte-identity test: build twice, also across store reload, `bytes.Equal`.

### Runner (export)

- `Run(settings, store, paths, only string, warn func(string)) ` runs each configured target
  (or only `only`) in sorted order: `exec.CommandContext(ctx, argv...)`, 30-second context,
  `Stdin` a `bytes.Reader` holding the document, stdout/stderr into buffers. `nil` when no
  target is configured or all are malformed: zero cost. Outcome struct
  `{Target, Status, Err}`; `warn` receives one formatted line per failure (target, reason,
  captured output). No error return can fail the caller (FR-007).

### Sync integration

- `Options.ExportOnly string`. After the registry write and PATH step, when `!DryRun`:
  `Run(...)`; `Result.ExportRuns []ExportRun` (new additive `sync --json` field; separate from
  `Problems`, R2). Text output: the CLI prints each warning to stderr; a clean run prints
  nothing.
- `sync --export name`: CLI resolves settings first; an unconfigured name fails before any
  rebuild, non-zero, naming configured targets (FR-009). Also honored by the TUI's sync action
  if it calls the same path; no new TUI surface.

### Registry extension

- `Entry.ExportTo []string`, `Entry.Yolo bool`, `Entry.Flavors []RegFlavor` (exported: the JSON
  entry type is a public interface) with per-field
  "Added additively at format_version 1" comments; `FormatVersion` stays 1 (R6). Sync's entry
  builder passes the values through; `Marshal`'s sort covers ordering.

### CLI, doctor, show

- `aprofile export <target>`: builds and prints the document for any name (no settings needed
  beyond the name itself; exit 0 even for unconfigured names, FR-008).
- `doctor`: two new findings referencing existing report styles: "(a) profile X is marked for
  target Y but settings.yaml has no exports.Y", "(b) exports.Y: expected a list of arguments"
  (from `Settings.ExportProblems`).
- `show`: an export-targets line listing the marker (`--json` additive field), beside the
  flavor lines.

### Constitution and docs

- `.specify/memory/constitution.md`: 2.2.0 entry in the Sync Impact Report; Principle V gains
  the paragraph from research R10. Dependent docs: `docs/README.md` (the exports section and
  target ABI link), guide `reference/commands.md` rows, short `user/export-targets.md`.

## Implementation Phases

1. **Data and helpers**: profile field, validation, `FlavorYolo`, store save behavior, settings
   lenient `exports` loading; unit tests.
2. **Document**: `internal/export` doc types, builder, deterministic marshal; unit tests
   (shape, order, determinism, no-secret scan).
3. **Registry and sync**: entry extension, sync entry pass-through, post-write runner call,
   `ExportRuns`, `--export` flag with fail-fast, warning output, `--json` section; unit tests
   with stub targets (ok, non-zero, missing, timeout, only-one, empty document).
4. **CLI surfaces**: `export` command, `edit` flags, `show` line and JSON, copy assertions,
   `doctor` findings; unit tests.
5. **Constitution and docs**: 2.2.0 amendment, README exports section, guide page and command
   rows.
6. **Integration**: `tests/integration/export_targets_test.go` running the quickstart scenarios
   end to end.

## Complexity Tracking

No constitution violations. The Principle V change is the amendment FR-012 requires, delivered
by this feature (2.2.0), not an exception to justify.
