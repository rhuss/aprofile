# Research: Export Targets

Code-study decisions for spec 008. Each entry names the decision, the rationale and the
alternatives. All findings come from reading the repository on 2026-12-13 (branch
`008-corgi-account-inventory`, base of `main` at commit `a95a120`), which already carries spec
007's flavors and yolo.

## R1: Which commands rewrite the registry

**Decision**: The automatic target run hooks into `sync.Run` alone, after the registry write.
The spec's trigger list is corrected to "the commands that rewrite the registry", and the
clarification of 2026-12-13 (plan decisions) records the correction.

**Rationale**: `registry.Write` has exactly one non-dry-run call site
(`internal/sync/sync.go:523`). `add`, `edit`, `copy`, `rename`, `remove` and `flavor` change the
profile store and print "(run: aprofile sync)"; wrappers and the registry update only on sync
(same precedent as spec 007's clarify: "only `sync` writes wrappers"). A profile change is
complete only after the sync, so targets that run after every sync match the promise with one
hook point instead of six. `sync --dry-run` takes the dry-run branch at `sync.go:515` and
writes nothing, so it never triggers.

**Alternatives**: Run targets after each store-changing command (rejected: those commands
change nothing downstream; targets would run ahead of the registry and wrappers they describe);
run targets only when `registry.Write` reports `changed=true` (rejected: the settled no-op-sync
decision forbids change detection).

## R2: Where the target run lives in sync

**Decision**: At the end of `sync.Run`, after the registry write and PATH management, guarded by
`!opts.DryRun`, with the outcome collected in a new `Result.ExportRuns` and warnings printed by
the CLI to stderr. Target warnings are a new result list, never `Result.Problems`.

**Rationale**: `syncExit` maps `res.HasProblems()` to a non-zero exit (`internal/cli/sync.go:186`);
a failing target in `Problems` would change the exit status and violate FR-007 and SC-002.
`Profiles` (the `--json` schema) is additive (contract `specs/001-.../contracts/cli.md`, sync
`format_version`), so a new `export_targets` section rides the same additive pattern.

**Alternatives**: Print warnings inside `sync.Run` (rejected: package `sync` does not print
today; the CLI renders results); make failure a problem (rejected, violates FR-007).

## R3: Settings shape and tolerant loading

**Decision**: `Settings.Exports map[string]yaml.Node` with per-entry decode into `[]string` and
per-entry error collection (`Settings.ExportProblems`). `LoadSettings` keeps succeeding when an
`exports` entry is malformed (FR-010b); the malformed entry is skipped at run time with a
warning and reported by `doctor`.

**Rationale**: `LoadSettings` (`internal/config/config.go:202`) unmarshals strictly and its
error fails every command through `newApp`. With `Exports map[string][]string`, one shell-string
entry would break `aprofile list` on that machine, which FR-007 (a malformed entry is a warned,
skipped target) forbids. The `yaml.Node` stage keeps the rest of settings strict and localizes
the tolerance to `exports`.

**Alternatives**: A separate `exports.yaml` file (rejected: one more file for one section);
making the whole settings load lenient (rejected: loosens existing guarantees).

## R4: Wrapper path and document identity

**Decision**: The document builder computes `wrapper_path` with the same rule sync uses
(`filepath.Join(paths.BinDir, wrapperName)`, `internal/sync/sync.go:410`), with the wrapper-name
computation extracted from sync into a shared helper so the document and the registry can never
disagree.

**Rationale**: Both the registry entry and the document must name the wrapper the target will
start. The name calculation currently lives inline in sync; duplicating it invites drift
(explainability, least surprise). The document is built from the profile store
(spec clarification) plus `config.Paths`; it never reads the registry.

**Alternatives**: Read `wrapper_path` from the registry (rejected: the spec fixes the document
to the store, and an unsynced registry would leak stale paths).

## R5: Deterministic marshal precedent

**Decision**: The document marshals exactly like the registry: struct-field key order (fixed by
the JSON tags), `sort.Slice` on `(harness, name)` for profiles, flavor sort by name (flavors are
already stored sorted), `json.Encoder` with `SetIndent("", "  ")` and `SetEscapeHTML(false)`, a
trailing newline, no timestamps.

**Rationale**: `registry.Marshal` (`internal/registry/registry.go:52`) already guarantees
byte-identical output for identical state; the drift-detecting adapters the brainstorm settled
on depend on the same property for documents. Reusing the encoder settings makes the property
trivially testable (correction of the 2026-12-13 clarify: "byte-identical document").

**Alternatives**: Streaming writes, random-order maps (rejected: breaks byte-identity);
canonical JSON libraries (rejected: new dependency for what the stdlib encoder already does).

## R6: Running the command: timeout, capture, environment

**Decision**: `exec.CommandContext` with a 30-second context per target (configurable later,
constant now), `cmd.Stdin = bytes.NewReader(doc)` (the child sees EOF after the full document;
the edge case about closing stdin is satisfied by construction), stdout and stderr captured into
buffers and discarded on success, shown on failure; the child inherits aprofile's working
directory and environment untouched; targets run in sorted name order; one target's failure
never stops the others.

**Rationale**: The settled ABI (clarify 2026-12-13): configured argv verbatim, document as the
only input, no environment promises beyond absolute paths. `bytes.Reader` stdin removes the
deadlock class the spec's edge case names. Inherited environment matches "the aprofile-normal
environment" (the document's absolute paths are the only location contract). Sorted order keeps
warning output stable.

**Alternatives**: `StdinPipe` with a writer goroutine (rejected: more moving parts for the same
guarantee); configurable timeout now (rejected: YAGNI, the brainstorm wanted "a timeout bounds
it"); merged `2>&1` (rejected: the adapter's diff goes to stderr, stdout stays meaningful for
capture tests... kept separate buffers, combined only for display).

## R7: Registry extension

**Decision**: `registry.Entry` gains `export_to` ([]string, sorted, unique), `yolo` (bool) and
`flavors` ([]regFlavor{name, label, yolo}), each commented "Added additively at
format_version 1"; `FormatVersion` stays 1. The sync entry builder passes the profile's values
through; the flavor's registry yolo is the effective value (flavor explicit, else profile), the
same value the document carries.

**Rationale**: The repo's precedent adds fields at `format_version 1` with per-field comments
(features 002, 003, 004 did so). Readers that pin the version number keep working, which is the
constraint the spec states. A shared effective-yolo helper on `profile.Profile` keeps document,
registry and wrapper in agreement (one definition).

**Alternatives**: Bump to 2 (rejected: risks breaking pinning readers for zero information
gain); put flavors in a side file (rejected: one more file, no reader asked for it).

## R8: Effective yolo semantics

**Decision**: `func (p *Profile) FlavorYolo(f Flavor) bool`: `f.Yolo` when non-nil, else
`p.Yolo`. Used by the document and the registry entry; the wrapper keeps its own rendering of
the same rule (already implemented for spec 007).

**Rationale**: `Flavor.Yolo *bool` is the three-state field (spec 007): absent inherits, true
and false are explicit. One helper, one definition.

**Alternatives**: Inline the rule at each site (rejected: three copies drift).

## R9: Marker validity and copy

**Decision**: `ExportTo []string` on `profile.Profile` (`export_to,omitempty`), stored sorted
and unique. Validation in `profile.Validate`: each name non-empty, no whitespace (the load-time
guarantee; `edit --export-to` validates before writing). `copy` carries the list both
same-harness and cross-harness (the marker is a target fact, not a harness fact).

**Rationale**: The marker is trivial data the spec defines; sorted+unique storage mirrors
`hook_sets` (the existing list-valued profile field, `internal/profile/profile.go:46`). The
cross-harness carry matches the spec's "carried by `copy` like the rest of the profile"; a
Corgi-bound OpenCode profile never reaches the adapter anyway because the adapter decides what
it accepts.

**Alternatives**: Validate target names against settings (rejected: FR-001 forbids
interpretation; `doctor` reports the mismatch instead).

## R10: Constitution amendment text

**Decision**: MINOR bump 2.1.1 → 2.2.0, Principle V only, one added paragraph: user-enabled
export targets may run commands that write into herdr, corgi or cc-deck; running them is the
configured command's doing; aprofile's own code stays pull-only and ships no target command.
Sync Impact Report entry follows the house format.

**Rationale**: FR-012. MINOR because guidance materially expands without removing or redefining
a principle, matching the 2.1.0 precedent for the flavors amendment.

**Alternatives**: MAJOR (rejected: no principle is removed or redefined); PATCH (rejected: new
capability class, not a clarification).
