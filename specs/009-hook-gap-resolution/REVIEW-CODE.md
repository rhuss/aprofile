# Code Review: Default-Setup Hook Gap Resolution

**Spec:** specs/009-hook-gap-resolution/spec.md
**Date:** 2026-12-16
**Reviewer:** Claude (speckit.spex-gates.review-code, ship pipeline stage 7, ask=smart)
**Diff:** `git diff main...HEAD` (23 files, +3188/-21 before the review fixes; 15 source files reviewed, spec artifacts excluded)

## Compliance Summary

**Overall Score: 100%**

- Functional Requirements: 11/11 (100%)
- Error Handling: 7/7 (100%)
- Edge Cases: 7/7 (100%)
- Non-Functional: 4/4 (100%; SC-001..SC-004 each verified by tests)

## Detailed Review

### Functional Requirements

#### FR-001 (gap findings per content profile, information severity)
**Implementation:** internal/doctor/doctor.go `hookGapFindings` (SeverityInfo, names profile, event, matcher, command via `EntryText`); internal/hooksets/gaps.go `Gaps`.
**Status:** Compliant. Verified by `TestDoctorReportsHookGaps` (strengthened during the deep review to assert each profile appears exactly once, SC-001).

#### FR-002 (coverage per whole entry, exact string equality, dedup, no managed-record dependency)
**Implementation:** gaps.go `readEntries` (dedup per triple, reads whatever the location holds), `coveredEntries` (location + applying sets), `matcherOf` (empty matcher == absent).
**Status:** Compliant. The managed-hooks record is never consulted; `ReadProfileEntries` reads the raw hook location. Table-driven cases pin equality, empty-matcher, and repeated-copy semantics; the review loop added the shared-command-different-matcher case.

#### FR-003 (paste-ready decline fix line plus accept description)
**Implementation:** gaps.go `DeclineCommand` + `ShellQuote` (POSIX single-quoting, `'\''` escape); doctor's fix text embeds the full invocation and describes the accept path (set + sync).
**Status:** Compliant. `TestDoctorFixLineDeclinesAsPasted` runs the printed command in a fresh shell (SC-003); the review loop added the undecline counterpart with single-quote escaping.

#### FR-004 (no findings for none/all, hookless harnesses, files form)
**Implementation:** doctor.go `canReceiveGaps` plus the `shareFindings` early return.
**Status:** Compliant. `TestDoctorHookGapBoundaries` covers all three exclusion reasons; during the review the hookless-harness case moved to share `content` so it exercises the hook-location guard itself.

#### FR-005 (decline command, four refusal cases, names what it searched)
**Implementation:** internal/cli/hooksets.go `runHookSetsDecline`: refuses for none/all (ExitInvalidForLevel), hookless, files-form harnesses and unknown entries; validates against the live default setup before any write.
**Status:** Compliant. Tests cover every refusal plus idempotence; the review loop added the malformed-default-location refusal.

#### FR-006 (decline silences exactly one profile+entry; never blocks sync)
**Implementation:** gaps.go `Gaps` subtracts declined triples; place.go/sync never consult declines (the `ApplyingSets` extraction is behavior-preserving and keeps doctor's coverage in lockstep with what sync places).
**Status:** Compliant. `TestDoctorDeclineSilencesGap` and `TestHookSetsDeclineDoesNotBlockSync` verify.

#### FR-007 (declines stored, shown, carried, dropped cross-harness)
**Implementation:** internal/profile/profile.go `DeclinedHooks` (`declined_hooks`, sorted, deduped, validated, stored next to `hook_sets`/`exclude_hook_sets`); internal/cli/list_show.go text + `--json` `declined_hooks`; internal/cli/copy.go same-harness carry, cross-harness drop with report fields.
**Status:** Compliant. Round-trip, show, JSON, copy-carry, copy-drop and report-only-when-present all tested.

#### FR-008 (undecline command, refusal names the search)
**Implementation:** internal/cli/hooksets.go `runHookSetsUndecline`; never blocked by share level or hook form (the cleanup path for stranded declines).
**Status:** Compliant. The review loop added a multi-decline removal test so index-based removal is verified.

#### FR-009 (stale and moot findings with undo fix)
**Implementation:** gaps.go `IneffectiveDeclines` (moot wins over stale; deduped) + doctor.go `strandedDeclineFindings` (level/hook-form changes strand a decline as moot) + `declineFinding` with the paste-ready undecline fix.
**Status:** Compliant. Stale, moot-covered, moot-after-level-change and moot-without-hook-location all tested.

#### FR-010 (doctor --json additive schema)
**Implementation:** doctor.go `Finding.HookGap` (`hook_gap`, `omitempty`; kind gap/stale/moot; matcher omitted when empty).
**Status:** Compliant. The review loop added a test asserting the matcher key is absent for matcher-less entries.

#### FR-011 (README)
**Implementation:** docs/README.md: the hook-set section describes the gap finding, both reactions (decline example, accept through a set + sync), decline storage and the stale/moot honesty findings; the doctor list names the three new finding kinds.
**Status:** Compliant.

### Error Handling

| Case | Location | Status |
|------|----------|--------|
| Malformed default hook location | doctor.go: one problem finding per harness, doctor completes | Compliant (made per-harness during the review; previously per-profile) |
| Malformed profile hook location | reported once by the PlanHooks check; gap evaluation does not duplicate | Compliant |
| Decline: unknown entry / ineligible profile / malformed default | refuses, changes nothing, names what it searched | Compliant |
| Undecline: no matching decline | refuses, changes nothing, names the search and the remaining declines | Compliant |
| Doctor exit status | counts problems only; gap/stale/moot are information | Compliant |

### Edge Cases

All seven spec edge cases verified in code and tests: no hooks declared (empty list, no findings); matcher-less entries (empty == absent); shared command under different matchers (distinct triples, now table-tested); linked hook location (read through the link, `all` excluded by FR-004 anyway); files form (no entry triples); decline naming a missing entry (refuses); decline for an ineligible profile (refuses, undecline still works when stranded).

### Extra Features (Not in Spec)

- `defaultEntriesCache`: reads each harness's default hook entries (and read errors) once per doctor run; internal performance memoization consistent with the plan's performance goal.
- `declined_hooks_carried` / `declined_hooks_left_out` copy report fields: declared in contracts/cli.md, additive.
- `ApplyingSets` extraction in place.go: shares the applying-set loop between sync and doctor so coverage cannot drift; PlanHooks behavior is unchanged (test-verified).
- `testutil.goBin`: test-infrastructure fix (hermetic PATH pinning broke the `go` lookup); not user-facing.
- Reuse of the pre-existing `ExitInvalidForLevel` exit code for the share-level refusal.

No scope creep found.

### Spec-Declared Constants

The spec has no `## Constants` section; this check does not apply.

## Code Quality Notes

1. **Minor (left open, documented):** six architecture refactors (shared can-receive-gaps predicate, Decline<->HookEntry conversion helper, shared events-to-triples decoder, split IneffectiveDeclines API, kind constants, narrow ApplyingSets signature). All are behavior-neutral; details in [review-findings.md](review-findings.md).
2. **Notable (captured to the idea inbox):** copy carries declines into none/all targets where they are instantly moot; the copy report's pipe-joined encoding is ambiguous for commands containing `|`; declines persist hook commands without the FR-028 secret-shape check other hook-write paths apply; decline event/matcher reach the terminal without control-character validation; doctor evaluates coverage twice per content profile (quantified negligible).
3. Go style matches the codebase: FR-citing comments, sorted deterministic storage, table-driven tests, hermetic homes throughout.

## Recommendations

### Critical (Must Fix)

None.

### Spec Evolution Candidates

None. The code and spec tell the same story; the two CodeRabbit findings against spec artifacts were documentation defects (quickstart isolation, a stale tasks.md criterion), both fixed during the review.

### Optional Improvements

- [x] Applied during review (see Deep Review Report below): 15 fixes across tests, doctor output hygiene, reader robustness, and runbook correctness.
- [ ] The six architecture refactors in review-findings.md #17-#22, for a follow-up cleanup pass.

## Conclusion

The implementation matches the specification on every requirement, error path and edge case. Compliance is 100%; the deep review gate passed after two fix rounds.

---

## Deep Review Report

**Date:** 2026-12-16 | **Gate:** PASS after 2 fix rounds | **Invocation:** ship pipeline stage 7 (quality-gate), ask=smart

**Agents:** Correctness, Architecture & Idioms, Security, Production Readiness, Test Quality (5/5 completed); Goal Alignment skipped (no PR). **External:** CodeRabbit completed (initial + uncommitted re-review, 4 findings, 3 fixed, 1 unverified recorded); Codex failed (usage limit, zero findings, pipeline continued); Copilot skipped (disabled in config).

**Findings totals:** 0 Critical, 3 Important (all fixed), 17 Minor (11 fixed, 6 documented), 6 Notable (1 resolved, 5 captured to the idea inbox).

| Agent                   | Found | Fixed | Remaining | Status    |
|-------------------------|-------|-------|-----------|-----------|
| Correctness             |     3 |     2 |         1 | completed |
| Architecture & Idioms   |     8 |     1 |         7 | completed |
| Security                |     2 |     0 |         2 | completed |
| Production Readiness    |     2 |     1 |         1 | completed |
| Test Quality            |     8 |     8 |         0 | completed |
| Goal Alignment          |     - |     - |         - | skipped (no PR) |
| CodeRabbit (external)   |     4 |     3 |         1 | completed |
| Codex (external)        |     - |     - |         - | failed (usage limit) |
| Copilot (external)      |     - |     - |         - | skipped (disabled in config) |
| Test Suite (regression) |     0 |     0 |         0 | passed all rounds |
|-------------------------|-------|-------|-----------|-----------|
| Total (deduped)         |    27 |    15 |        12 |           |

*(The re-review agents and CodeRabbit converged on the quickstart pipeline issue; it counts once. One stage-1 fix, the mangled `'\''` escape in the ShellQuote comment, was applied before the agents ran.)*

**Key fixes applied:**

1. SC-001's "each profile once" is now actually asserted in `TestDoctorReportsHookGaps` (per-profile counts, not membership).
2. The quickstart's doctor-to-shell pipeline is isolated (scratch HOME/XDG exported for the receiving shell) and extracts only the decline invocations, so pasted fix lines run end-to-end (SC-003).
3. tasks.md's Phase 2 independent test no longer contradicts T007, the spec's US1 scenario 5 and the implemented test about the diverged-copy gap.
4. A malformed default hook location is one problem finding per harness (not per profile), profile-less, matching doctor's existing per-harness precedent.
5. Empty event keys no longer produce undeclinable entries (the reader skips them on both the default and set sides; the data model requires non-empty events).
6. Seven test gaps closed: nohooks boundary at content level, multi-decline undecline, not-an-object branch, decline-vs-malformed-default, undecline pasted from a stale finding with `'\''` escaping, shared-command-different-matcher triples, doctor --json matcher-key omission.
7. `matcherOf`/`commandsOf` now document their deliberate decode-error swallow; the `goBin` GOROOT fallback lost its IIFE and gained the exec-bit check.

**Remaining findings (6 Minor):** the architecture refactors listed in review-findings.md #17-#22, each with the reason it stayed out of an autonomous fix loop. **Notable (5):** captured to `brainstorm/idea-inbox.md`.

**Post-fix spec coverage:** all 11 FRs re-verified after the rounds; full table in [review-findings.md](review-findings.md).

**Gate rationale:** Critical + Important = 0 after two rounds; `make test` green throughout; every remaining item is documented with rationale. Details: [review-findings.md](review-findings.md).
