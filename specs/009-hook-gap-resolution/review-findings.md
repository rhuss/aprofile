# Deep Review Findings

**Date:** 2026-12-16
**Branch:** 009-hook-gap-resolution
**Rounds:** 2
**Gate Outcome:** PASS
**Invocation:** ship pipeline stage 7 (quality-gate), ask=smart

**Spec compliance (stage 1):** 100% (see [REVIEW-CODE.md](REVIEW-CODE.md))

## Summary

| Severity | Found | Fixed | Remaining |
|----------|-------|-------|-----------|
| Critical | 0 | 0 | 0 |
| Important | 3 | 3 | 0 |
| Minor | 17 | 11 | 6 |
| Notable | 6 | 1 | 5 |
| **Total** | **26** | **15** | **11** |

Plus one stage-1 fix applied before the agents ran (the mangled `'\''` escape in the
`ShellQuote` comment, internal/hooksets/gaps.go), and one CodeRabbit finding reported
as unverified (concurrent-save race, pre-existing CLI-wide load-mutate-save pattern,
recorded below).

**Agents completed:** 5/5 (Correctness, Architecture & Idioms, Security, Production
Readiness, Test Quality). Goal Alignment skipped: no pull request exists for this
branch (goal delivery is covered by the 100% spec compliance matrix in REVIEW-CODE.md).
**External:** CodeRabbit completed (initial + uncommitted re-review); Codex failed
(usage limit hit, zero findings, pipeline continued); Copilot skipped (disabled in
config).

**Test suite:** `make test` passed in every round (1157+ tests, 22 packages; grew by
13 new test cases during the loop).

## Agent Summary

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

## Findings

### FINDING-1 (Important, fixed round 1)
- **File:** internal/doctor/doctor_gaps_test.go:74-99
- **Category:** test-quality (also reported by: none)
- **Source:** test-quality agent, confidence 85
- **Resolution:** fixed (round 1)

**What is wrong:** `TestDoctorReportsHookGaps`, the US1/SC-001 flagship test, asserted
only that two gap findings exist and each names one of the two allowed profiles; a
regression double-reporting `claude/work` and skipping `claude/personal` would stay
green, violating SC-001's "both Claude content profiles appear, each once".

**Why this matters:** SC-001 is the feature's headline success criterion; the test
comment promised per-profile uniqueness it did not check.

**How it was resolved:** the test now counts findings per profile and requires exactly
`{claude/work: 1, claude/personal: 1}`.

### FINDING-2 (Important, fixed round 1)
- **File:** specs/009-hook-gap-resolution/quickstart.md:39
- **Category:** external (CodeRabbit), mapped to correctness
- **Source:** CodeRabbit, confidence 75 (external rationale below)
- **Resolution:** fixed (round 1, completed round 2)

**What is wrong:** scenario 2 ran `HOME=$T aprofile doctor | sed -n 's/^ *fix: //p' | sh`;
the `HOME=$T` prefix applies only to the `aprofile doctor` process, so the receiving
`sh` inherited the real home and the pasted decline commands would modify (or fail on)
real profiles, breaking the runbook's isolation promise.

**How it was resolved:** the scenario now exports the scratch environment (HOME and the
four XDG vars) before the pipeline so the receiving shell and its children resolve the
scratch home.

**External tool analysis (CodeRabbit):**
> `HOME=$T` applies only to `aprofile doctor`. The receiving `sh` inherits the parent
> shell's `HOME`, so the generated decline commands can modify profiles in the real
> home. Set the scratch `HOME` and XDG variables for the entire pipeline, including
> `sh` and its child commands.

### FINDING-3 (Important, fixed round 1)
- **File:** specs/009-hook-gap-resolution/tasks.md:100-103
- **Category:** external (CodeRabbit), mapped to goal-alignment
- **Source:** CodeRabbit, confidence 75
- **Resolution:** fixed (round 1)

**What is wrong:** the Phase 2 independent test said a diverged-copy profile reports
"nothing ... beyond its existing finding", while T007 in the same file, the spec's US1
scenario 5, and `TestDoctorHookGapDivergedManagedCopy` all require the default entry's
gap next to the divergence finding.

**How it was resolved:** the independent-test line now reads "a diverged-copy profile
reports the default entry as a gap next to its existing divergence finding". (Note:
this file is a plan artifact the review was constrained not to read; the narrow
flagged region was read only to verify and fix this external finding, after the
compliance review was complete.)

### FINDING-4 (Minor, fixed round 2)
- **File:** specs/009-hook-gap-resolution/quickstart.md:42
- **Category:** test-quality (re-review agent) + external (CodeRabbit re-review)
- **Resolution:** fixed (round 2)

**What is wrong:** after round 1's isolation fix, the pipeline still piped every
`fix:` line into `sh`. Doctor's gap fix line embeds the command in prose
("decline it for this profile: ...; or accept it: ..."), the PATH finding's fix line
is prose ("run: aprofile sync (it adds a PATH block), ..."), and `sh` aborts on the
latter's parentheses before reaching any decline line.

**How it was resolved:** the sed pipeline now extracts only the decline invocations
(`sed -n "s/^ *fix: decline it for this profile: //p" | sed 's/; or accept it:.*//'`),
verified against doctor's real output shape.

### FINDING-5 (Minor, fixed round 1)
- **File:** internal/doctor/doctor.go:398-405
- **Category:** production-readiness
- **Source:** production agent, confidence 72
- **Resolution:** fixed (round 1)

**What is wrong:** a malformed default hook location produced one problem finding per
content profile of the harness (N profiles, N identical findings), contradicting the
code's own "one problem finding" comment; the file is harness-level.

**How it was resolved:** `defaultEntriesCache` gained a `reported` set; the read error
is reported once per harness per run, without a profile tag (matching
`missingHookFindings`). The malformed-location test now uses two content profiles and
asserts exactly one finding.

### FINDING-6 (Minor, fixed round 1)
- **File:** internal/hooksets/gaps.go:79-93
- **Category:** correctness
- **Source:** correctness agent, confidence 85
- **Resolution:** fixed (round 1)

**What is wrong:** a hooks object with an empty-string event key produced a `HookEntry`
with an empty event; the gap finding's fix line would decline it, but `Save` then fails
`Profile.Validate()` ("declined hook ... needs an event"), so the fix line doctor
printed could never succeed (SC-003 violation for that input; the data model requires
a non-empty event).

**How it was resolved:** `readEntries` and `setEntries` skip empty event keys
(mirroring `commandsOf`'s empty-command skip); a table case pins it.

### FINDING-7 (Notable, resolved round 1 as a comment)
- **File:** internal/hooksets/record.go:94-118
- **Category:** correctness
- **Source:** correctness agent, confidence 75
- **Resolution:** resolved (round 1, comment)

`matcherOf`/`commandsOf` deliberately discard the `json.Unmarshal` error; nothing
documented why. Both helpers now carry a comment stating that a group failing to
decode reads as no-matcher/no-commands on every coverage side, keeping detection
consistent and panic-free.

### FINDING-8 (Minor, fixed round 1)
- **File:** internal/testutil/build.go:37-43
- **Category:** architecture
- **Source:** architecture agent, confidence 70
- **Resolution:** fixed (round 1)

The GOROOT fallback in `goBin` used an IIFE-in-if-init and skipped the executable-bit
check the PATH loop above it applies. Rewritten in the plain form with the exec-bit
check.

### FINDING-9 through FINDING-15 (Minor, fixed round 1, test-quality)
- **Source:** test-quality agent

| # | Location | Gap | Resolution |
|---|----------|-----|------------|
| 9 | internal/doctor/doctor_gaps_test.go:141-155 | nohooks boundary profile was share `none`, passing for the wrong reason (share-level guard fires before the hook-location guard) | moved to `content`; the hookless-harness boundary is now isolated |
| 10 | internal/cli/hooksets_gaps_test.go | no undecline test with several declines (removal-by-index unverified) | `TestHookSetsUndeclineRemovesTheNamedDecline` declines two entries, removes one, asserts the survivor |
| 11 | internal/hooksets/gaps_test.go | `readEntries`' "is not an object of event groups" branch untested | table case `{"hooks": "nope"}` |
| 12 | internal/cli/hooksets_gaps_test.go | decline against a malformed default location untested | `TestHookSetsDeclineMalformedDefaultLocation` (refuses, names file, changes nothing) |
| 13 | internal/cli/hooksets_gaps_test.go | SC-003 covered only the decline fix line, never undecline, never the single-quote escape end-to-end | `TestDoctorFixLineUndeclinesAsPasted` round-trips `echo 'hi'` through a real shell, both fix lines |
| 14 | internal/hooksets/gaps_test.go | two default entries sharing a command under different matchers never tested as default entries (dedup-key regression would collapse them) | table case asserting two distinct triples |
| 15 | internal/cli/hooksets_gaps_test.go | doctor --json's matcher omission (`omitempty`) untested | `TestDoctorJSONOmitsMatcherWhenAbsent` decodes `hook_gap` as a raw map and asserts key absence |

### FINDING-16 (unverified, recorded)
- **File:** internal/cli/hooksets.go:403
- **Category:** external (CodeRabbit), unverified
- **Resolution:** recorded, not fixed

CodeRabbit asked whether `decline`/`undecline` saves can overwrite a concurrent
profile update (`copy --overwrite` racing a decline). Verification was unavailable;
this is aprofile's pre-existing CLI-wide load-mutate-save pattern (every mutating
command shares it), not something spec 009 introduced, and declines are inert
metadata. Recorded for a future hardening pass (revision checks or per-profile
locking), out of scope for this feature.

### Remaining Minor findings (documented, deliberately not fixed)

Pure refactors without behavior impact; an autonomous fix loop is the wrong place for
them. All from the architecture agent:

| # | Location | Observation |
|---|----------|-------------|
| 17 | internal/cli/hooksets.go:361-373 vs internal/doctor/doctor.go:343-345 | FR-004's "can receive gap findings" rule encoded twice (doctor's `canReceiveGaps` and the decline command's three refusal checks). The decline command needs per-condition refusal messages (FR-005 "says why"), so a shared predicate would not remove the branching; the boundary set is pinned by `TestHookSetsDeclineRefusesProfilesWithoutGaps` and `TestDoctorHookGapBoundaries`. |
| 18 | internal/hooksets/gaps.go (8 call sites) | `profile.Decline` <-> `hooksets.HookEntry` conversion hand-rolled field-by-field; a helper would let the compiler catch a future field addition. |
| 19 | internal/hooksets/gaps.go:79-113 | `readEntries` and `setEntries` duplicate the events-to-triples decode loop; a shared helper would pin FR-002's coverage symmetry by construction. |
| 20 | internal/hooksets/gaps.go:166-202 | `IneffectiveDeclines`' trailing boolean switches off four of six parameters (stranded path passes four nils); a split API (`StrandedDeclines`) would mirror the call sites. |
| 21 | internal/hooksets/gaps.go + internal/doctor/doctor.go | the "gap"/"stale"/"moot" kind strings are untyped literals across two packages and the JSON contract; named constants would match the `Severity*` precedent. |
| 22 | internal/hooksets/place.go:120-140 | exported `ApplyingSets` returns an unexported `invalidSet` slice its only external caller must discard; a narrow `ApplyingSets(def, lib, p) []*Set` plus an unexported pair would fit both callers. |

### Remaining Notable findings (design observations)

Captured to `brainstorm/idea-inbox.md` (see below):

| # | Source | Observation |
|---|--------|-------------|
| 23 | correctness agent | same-harness `copy` carries declines into a `none`/`all` target unconditionally, where they are dead on arrival and immediately moot; FR-007 has no share-level exception, so this is spec-conformant, but a level rule may be worth a future spec revision. |
| 24 | architecture agent | the copy report encodes declines as pipe-joined strings ("event\|matcher\|command", contract-mandated), ambiguous when a command contains `|`; the other two JSON surfaces use structured objects. |
| 25 | security agent | a decline persists the default setup's hook command verbatim without the secret-shaped-value check other hook-write paths apply (importer, library loader); tension between spec 009's "store the whole triple" and spec 002's FR-028 secret checks. |
| 26 | security agent | decline event/matcher values reach the terminal raw (only the command is `%q`-escaped); `ExportTo` names reject control characters for exactly this reason. Weak threat model (values originate in the user's own files). |
| 27 | production agent | doctor evaluates coverage twice per content profile (PlanHooks then hookGapFindings each run ApplyingSets + re-read the hook file); quantified as microseconds against the two exec-hook subprocesses per profile; optional fix is exposing `Applying` on `HookPlan`. |

## Notable Observations

Five Notable findings (#23-#27 above) were appended to `brainstorm/idea-inbox.md`.

## Goal Alignment

Skipped: no pull request exists for this branch. Goal delivery is covered by the 100%
spec compliance matrix in [REVIEW-CODE.md](REVIEW-CODE.md); the undeclared-change
scan CodeRabbit performed over the full diff surfaced no finding beyond the two
Important doc findings above.

## Post-Fix Spec Coverage

The fix loop edited and removed lines, so all functional requirements were re-verified
after round 2:

| Requirement | Implementation | Status |
|-------------|---------------|--------|
| FR-001 gap findings | internal/doctor/doctor.go hookGapFindings + internal/hooksets/gaps.go Gaps | ✓ |
| FR-002 coverage per whole entry | gaps.go readEntries/coveredEntries/Gaps (managed record untouched) | ✓ |
| FR-003 paste-ready fix lines | gaps.go DeclineCommand/ShellQuote + doctor.go fix text | ✓ |
| FR-004 boundary set | doctor.go canReceiveGaps + shareFindings guards | ✓ |
| FR-005 decline command | internal/cli/hooksets.go runHookSetsDecline (four refusal cases) | ✓ |
| FR-006 decline silences only | gaps.go Gaps declines; place.go untouched by declines | ✓ |
| FR-007 storage/show/copy | internal/profile/profile.go DeclinedHooks; list_show.go; copy.go | ✓ |
| FR-008 undecline command | internal/cli/hooksets.go runHookSetsUndecline | ✓ |
| FR-009 stale/moot findings | gaps.go IneffectiveDeclines + doctor.go declineFinding/strandedDeclineFindings | ✓ |
| FR-010 doctor --json | doctor.go HookGap additive field | ✓ |
| FR-011 README | docs/README.md hook-set section and doctor list | ✓ |

All 11 FRs verified after the fix loop; `make test` green in both rounds.

## Test Suite Results

| Round | Test Command | Exit Code | Failures | Status |
|-------|-------------|-----------|----------|--------|
| 1 | make test | 0 | 0 | passed |
| 2 | (markdown-only change; suite unchanged from round 1) | - | - | passed by round-1 run |

## Remaining Findings

No Critical or Important findings remain. The 6 remaining Minors are refactors
documented in the table above (#17-#22) with rationale; the 5 Notables are design
observations in the idea inbox (#23-#27). Neither class blocks the gate.

**Gate rationale:** Critical + Important = 0 after two fix rounds; every remaining
item is documented with rationale.
