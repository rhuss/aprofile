# Research: Default-Setup Hook Gap Resolution

**Date**: 2026-12-16 | **Feature**: 009-hook-gap-resolution

Research resolved every technical unknown by reading the current code; no question needed a user
decision beyond the spec's clarifications.

## R1: Where do the gap findings live in doctor?

- **Decision**: `shareFindings` (internal/doctor/doctor.go) gains the gap, stale and moot findings.
  It already runs per profile with the harness definition, the loaded library and the profile, and
  already guards `def.Hooks == nil || ShareAll` before the hook-set findings; the new findings sit
  behind the same guard extended to `ShareContent` plus the event-groups form.
- **Rationale**: one place already owns per-profile hook honesty (missing sets, missing scripts,
  divergences); the settings-difference information finding (FR-020) sits in the same function, and
  the spec calls the gap finding its sibling.
- **Alternatives considered**: a separate `gapsFindings` pass in `doctor.Run` (rejected: duplicates
  the definition/level guards and the library load).

## R2: How is the default setup's hook location read?

- **Decision**: factor a small reader out of `ImportFromDefault` (internal/hooksets/importer.go):
  given a definition, read `def.DefaultPath(def.Hooks.File())`, unmarshal the key
  `def.Hooks.Key()` into `map[string][]json.RawMessage` for the event-groups form, and decode each
  matcher group into (matcher, commands) with the existing `matcherOf`/`commandsOf` helpers
  (internal/hooksets/record.go). A missing file or key is an empty entry list, not an error (an
  empty hook location is the normal state).
- **Rationale**: `ImportFromDefault` already owns exactly this reading (FR-031) including the
  missing-key semantics; sharing it keeps one decoder for the event-groups form and satisfies
  Constitution I (declared form, not harness names).
- **Alternatives considered**: reading through the managed-hooks record (rejected: FR-002 forbids
  record-dependent coverage); re-implementing the decode in doctor (rejected: second decoder).

## R3: How are "applying sets" determined for coverage?

- **Decision**: extract the applying-set loop from `PlanHooks` (internal/hooksets/place.go:59-101)
  into a helper (`ApplyingSets(lib, p) []*Set` plus the same validity guard) and use it for
  coverage; `PlanHooks` then calls the same helper.
- **Rationale**: the spec's coverage rule is "held by a hook set that applies to the profile", the
  exact predicate `PlanHooks` already computes with `Applies(s, p)` and `ValidateFor`; one helper
  prevents drift between what sync places and what doctor counts as covering.
- **Alternatives considered**: counting only sets named in `hook_sets` (rejected: misses
  every-profile sets); counting placement from the record (rejected: FR-002).

## R4: How is the profile's own hook location read for coverage?

- **Decision**: the same event-groups decode as R2, applied to the profile's hook location
  (`configDir` + `def.Hooks.File()`, key `def.Hooks.Key()`). Present-but-different entries simply do
  not match; diverged managed entries keep their existing problem finding from `PlanHooks`
  (User Story 1, scenario 5).
- **Rationale**: coverage is "an entry with the same event, matcher and command is present, no
  matter who placed it"; reading the location beats reading the record.
- **Alternatives considered**: semantic matcher containment (rejected: spec clarification chose
  exact string equality for explainability).

## R5: Where do the decline and undecline commands live, and how do they address entries?

- **Decision**: subcommands of the existing `hook-sets` command (internal/cli/hooksets.go):
  `hook-sets decline <harness>/<name> --event <event> [--matcher <matcher>] --command <command>`
  and `hook-sets undecline` with the same flags, per the spec's clarification. The command resolves
  the profile like `reapply` does, refuses per FR-005/FR-008, and writes the profile store.
- **Rationale**: `reapply` is the per-profile precedent inside `hook-sets`; the entry triple flags
  are what doctor's fix lines print, so hand-typed and pasted commands share one syntax.
- **Alternatives considered**: `aprofile edit --decline-hook` flags (rejected: two surfaces for one
  operation, and the fix line would grow unwieldy); a top-level `hooks` command group (rejected:
  no existing group to hang it on).

## R6: How do show and show --json carry declines?

- **Decision**: `show` prints a `declined hooks:` line next to `hook sets:` (internal/cli/
  list_show.go), and `showJSON` gains an additive `declined_hooks` array with one object per
  decline (`event`, `matcher`, `command`); the format version of the JSON schema is unchanged
  because the field is additive.
- **Rationale**: FR-007 asks for listing next to the hook sets; the additive array follows the
  `hook_sets` field precedent and Constitution VI's stable-schema rule.
- **Alternatives considered**: folding declines into the `hook_sets` array with a reason
  (rejected: declines are not sets; mixing kinds breaks the field's meaning).

## R7: How does copy treat declines?

- **Decision**: copy carries `DeclinedHooks` within the same harness and drops them on a
  cross-harness copy, mirroring the flavors precedent (spec 007 FR-023, copy_flavor_test.go); the
  copy report's carried/left-out lists gain a `declined_hooks` pair of fields only when non-empty.
- **Rationale**: a decline addresses one harness's hook location; the spec's assumption says
  cross-harness copies drop them.
- **Alternatives considered**: carrying them across harnesses (rejected: the triple would reference
  a foreign hook location and could never match).

## R8: What do the fix lines look like?

- **Decision**: gap: `aprofile hook-sets decline <id> --event <e> [--matcher <m>] --command <c>`
  (values shell-quoted, matcher flag omitted when empty) plus the accept description ("put the
  entry into a hook set that applies, then `aprofile sync`"); stale/moot: the matching
  `hook-sets undecline` command. The quoting helper is shared, so doctor prints exactly the syntax
  the commands accept (SC-003).
- **Rationale**: FR-003/FR-009; one quoting helper avoids drift between fix lines and CLI parsing.
- **Alternatives considered**: entry IDs or indexes (rejected: unstable across runs, unscriptable).

## R9: What is the test scaffolding?

- **Decision**: pure matching/evaluation tests table-driven in `internal/hooksets/gaps_test.go`
  (triple equality, empty-vs-absent matcher, dedup, stale/moot classification); doctor end-to-end
  tests in `internal/doctor/doctor_gaps_test.go` on temporary homes following
  `doctor_hook_test.go`; CLI tests for decline/undecline refusals and show/copy wiring next to the
  existing command tests. Test-first per Constitution VII.
- **Rationale**: the matching rules are the riskiest logic; doctor's existing hook tests provide
  the temp-home setup to copy.
- **Alternatives considered**: none needed; the scaffolding exists.
