# Code Review: Isolation Hardening

**Spec:** specs/010-isolation-hardening/spec.md
**Date:** 2026-12-22
**Reviewer:** Claude (speckit.spex-gates.review-code, ship pipeline stage 7, ask=never, --no-external)
**Diff:** `git diff main...HEAD`, reviewed at eb8263d, fixes up to e0064e6. plan.md and tasks.md were not read.

## Compliance Summary

**Overall Score: 100% of the 49 items that can be assessed here, after the fixes below.** FR-011 (check with a real login) is not in the score: it is a manual release gate. It passed after this review, on 2026-12-22 (research.md R1).

- Functional Requirements: 19/19 (FR-001 to FR-019 and FR-018a, without FR-011)
- Error Handling: 5/5
- Edge Cases: 18/18
- Success Criteria: 7/7 (SC-003 only simulated by a harness stand-in; the real check is FR-011)

The first pass, by reading, found no deviation. The deep review then reproduced cases in which FR-003, FR-004, FR-006, FR-012, FR-013, FR-015 and SC-004 did not hold. All of them are fixed with a test, so the score describes the state after the fixes, not the state that was handed in.

## Detailed Review

### Functional Requirements

| Requirement | Implementation | Status |
|---|---|---|
| FR-001 nothing written below a linked parent | layer/plan.go `belowLink`, `planLeakingParents`; hooksets/place.go `PlanHooks`; launch/plan.go `leakingDir`; layer/patches.go; sync.go (`write-config` skipped with a note) | Compliant |
| FR-002 path checked again before each write | layer/linked.go `CheckPath`, `WriteFileGuarded`, `MkdirAllGuarded`, `RemoveAllGuarded`; layer/apply.go `checkPaths` before the step and after its backup; importer/copy.go `check` | Compliant |
| FR-003 one report per linked parent | plan.go `planLeakingParents`; doctor.go `linkedParentFindings`; treatment.go; list_show.go `printFolder` | Compliant (fixed: a private directory of a `home` group member) |
| FR-004 `--fix-links` repairs in one run | plan.go, hooksets and launch `ForgetRepaired`, sync.go `forgetRepaired` | Compliant (fixed: launch record, dry run with an unreadable record) |
| FR-005 intended links are left alone | linked.go `HistoryMode.Leaks`, `BelowIntendedLink` | Compliant (fixed: hook record below an intended link) |
| FR-006 refusals | linked.go `CheckParents`; copy, mcp, edit, hooksets, login, add, importer; settings.go skips; edit.go `changeShare` applies the rest | Compliant (fixed: `home` group member) |
| FR-007, FR-008 empty endpoint entry | harness/definition.go `NeutralizedVars`; launch/plan.go `desiredState` | Compliant |
| FR-009 note | launch/plan.go `keepHint`; cli/settings.go notes | Compliant (extended: the note also appears after `settings pull`) |
| FR-010 wrapper launches as before | wrapper/env.go | Compliant |
| FR-011 check with a real login | manual | Passed after this review, 2026-12-22 |
| FR-012, FR-013 pull ignores placed entries | launch/edit.go `PullViews`, `Restore`; cli/settings.go | Compliant (fixed: extra variable at a feature location, empty list, null `env`) |
| FR-014 feature originals | launch/edit.go `SetOriginals` | Compliant |
| FR-015 no difference after `--replace` | layer/settings.go `diffReplace`; layer/treatment.go `dropPlaced` | Compliant (fixed: list order) |
| FR-016 private on creation | config/private.go `EnsurePrivateDir` and its callers | Compliant |
| FR-017 `sync` closes existing ones | config/private.go `TightenPrivateDirs`; sync.go `tightenPrivateDirs` | Compliant |
| FR-018 idempotent | second runs in all integration tests; 1680 case matrix of the correctness review | Compliant |
| FR-018a JSON only additive | `private_dirs`, `notes`, category `directory` | Compliant |
| FR-019 amendments and docs | specs 002, 004, 005, 006; docs/README.md; docs/guide | Compliant |

### Error Handling

| Case | Location | Status |
|---|---|---|
| Unreadable launch record during a pull | cli/settings.go, before planning | Compliant |
| A parent becomes a link after planning | layer/apply.go, problem in `sync` | Compliant |
| Mode cannot be changed, or the change is ignored | config/private.go, problem, sync continues | Compliant |
| Hook feature entries that cannot be placed below a link | launch/plan.go, no second report | Compliant |
| Import of a profile with a linked parent | importer.go `checkParents`, others continue | Compliant |

### Edge Cases

All 18 are covered in code. Nested links had no test for the repair and got one (`TestPlanNestedLinksFix`). Tools inside a session that see the empty endpoint are an accepted, documented trade-off.

### Extra Features (Not in Spec)

- An entry that changes while its backup is made is kept and the command stops (layer/apply.go `replaceBackedUp`, `changedError`). It protects Constitution Principle II and closes a data loss that also exists on main. Keep.
- A note when a file entry beats an endpoint that only the wrapper carries (launch/plan.go `noteShadowedEndpoint`). See Spec Evolution Candidates.
- A note when a pull brings a key command without its endpoint (cli/settings.go). It follows the purpose of FR-009. Keep.

### Spec-Declared Constants

The spec has no `## Constants` section.

## Recommendations

### Critical (Must Fix)

None open.

### Spec Evolution Candidates

Decided by Roland on 2026-12-22: both stay as they are, with their warnings. Nothing to build.

- **Endpoint with a reference value:** if the profile sets its endpoint as a reference (`--env ANTHROPIC_BASE_URL=env:X`), only the wrapper carries it. A copied or hand-written endpoint in the profile's own file still wins, also for wrapper launches, so the profile's credentials go there. `sync`, `show` and `doctor` now say so. Removing the entry would be the safe behavior, but it deletes a user's value, which the spec does not allow today.
- **Pulled gateway key:** the pull brings the key command and leaves the endpoint behind, as FR-013 asks. The note warns before the confirmation. Holding the key command back would be safer.

### Optional Improvements

See the open Minor findings in [review-findings.md](review-findings.md).

## Conclusion

The code matches the spec in every item that can be checked without a real login. The feature is ready for the next stage. FR-011 passed afterwards (research.md R1).

---

## Deep Review Report

**Date:** 2026-12-22 | **Gate:** PASS after 3 fix rounds | **Invocation:** ship pipeline stage 7

**Findings:** 0 Critical, 14 Important (all fixed), 21 Minor (16 resolved, 5 open), 2 Notable (idea inbox).

| Agent | Found | Resolved | Open | Status |
|---|---|---|---|---|
| Correctness, linked parents | 5 | 5 | 0 | completed |
| Correctness, settings pull and endpoint | 6 | 6 | 0 | completed |
| Architecture and idioms | 5 + 1 Notable | 3 | 2 | completed |
| Security | 2 | 2 | 0 | completed |
| Production readiness | 3 | 3 | 0 | completed |
| Test quality | 8 + 1 Notable | 6 | 2 | completed |
| Re-review of the fixes (2 passes) | 7 | 6 | 1 | completed |
| Goal alignment | - | - | - | skipped (no PR) |
| CodeRabbit, Copilot, Codex | - | - | - | skipped (`--no-external`) |
| Total without duplicates | 35 + 2 Notable | 30 | 5 | |

One finding was reported by two agents and counts once in the total.

**Key fixes:**

1. An entry is deleted only in the state its backup has. Before, `sync --relink` lost 1667 of 1721 files that a running session wrote during the backup; now it loses none.
2. `settings pull` no longer writes `null` over an empty list, no longer calls lists with another order equal under `--replace`, and hides an extra variable at the location of a disabled feature.
3. `settings pull` tells the user when an endpoint was emptied, or when a gateway key is pulled without its endpoint.
4. `sync --fix-links` forgets launch entries below the repaired link, so a later disable restores no stale value.
5. The hook record is dropped at share level `all` below a linked directory, so the way back places the hooks again.
6. `settings pull` and `hook-sets reapply` stop when something changed while the prompt was open or the backup ran.

**No path was found** by which a command writes, moves or deletes anything in the default setup through a link: 1680 combinations with the real binary (3 harness definitions, 3 share levels, 3 history modes, 4 kinds of targets, 4 flag sets).

**Open checks:** the third fix round (e0064e6) was tested but not reviewed by a separate agent. Nothing was run on Linux; the code builds and vets for it.

Details: [review-findings.md](review-findings.md)
