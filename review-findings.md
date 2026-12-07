# Review Findings

**Date:** 2026-11-14
**PR:** https://github.com/rhuss/aprofile/pull/1
**Branch:** 006-profile-features
**Reviewed head:** `062d9b6dae3588e110f6ae0c183fa02b609f230b`
**Base:** `ec7c9996c467d605a0dfb6dd7ab0eb7e35d5be15`
**Rounds:** 0 (review only; no fixes applied)
**Gate Outcome:** FAIL
**Invocation:** standalone

## Summary

| Severity | Found | Fixed | Remaining |
|---|---:|---:|---:|
| Critical | 0 | 0 | 0 |
| Important | 4 | 0 | 4 |
| Minor | 2 | 0 | 2 |
| Notable | 1 | 0 | 1 |
| **Total** | **7** | **0** | **7** |

Eight of eleven discovered reviewers completed. CodeRabbit failed authentication; Copilot and Greptile were disabled. Hosted completion coverage remains incomplete because the enabled CodeRabbit review did not run. All seven prompt reviewers and Codex reviewed the full PR scope.

## Findings

### FINDING-1: Copy saves a profile that cannot sync

- **Severity:** Important
- **Confidence:** 99
- **File:** internal/cli/copy.go:373-374
- **Category:** correctness
- **Source:** correctness (also reported by: codex)
- **Round found:** 1
- **Resolution:** pending
- **Verdict:** confirmed

**What is wrong:** A cross-harness overwrite preserves the target's existing extra environment variables, then assigns the source's supported features at lines 373–374. There is no validation of that combined state before settings files and the profile are saved.

**Why this matters:** Create a Codex source with telemetry enabled and a Claude target with `OTEL_TRACES_EXPORTER=console`. `copy codex/src claude/dst --overwrite --yes` succeeds and reports telemetry carried. The next sync rejects the duplicate variable and leaves the target wrapper and registry entry unchanged. Both the feature and the retained environment setting are individually valid; their combination is invalid. The features and edit commands already reject this conflict during mutation. The copy should validate its final target state during preflight, before any filesystem writes, and name the conflicting variable.

**How it was resolved:** Pending. Suggested change: Build the final target profile, including carried features and retained ExtraEnv, during preflight. Check every retained extra env name against dstDef.FeatureEnvNames for each carried feature and fail with the colliding variable before any writes (or explicitly leave out and report the conflicting feature).

**Validity assessment:** Confirmed against internal/cli/copy.go:227-233, 369-374, 400-407, and 526-538: an existing cross-harness target keeps its ExtraEnv, receives carried features, and is saved without checking their combined environment names. internal/launch/plan.go:119-125 then rejects a retained variable also supplied by the carried feature. The supported-feature and parameter filtering at copy.go:477-505 does not check this collision.

### FINDING-2: Concurrent copy and sync can corrupt recovery records

- **Severity:** Important
- **Confidence:** 100
- **File:** internal/cli/copy_launch.go:109
- **Category:** production-readiness
- **Source:** production
- **Round found:** 1
- **Resolution:** pending
- **Verdict:** confirmed

**What is wrong:** Copy writes the target settings before `forgetReplaced` acquires the launch-record lock. Sync holds that lock while reading and writing both settings and recovery records, so the copy's earlier settings writes can interleave with an active sync.

**Why this matters:** A deterministic reproduction pauses sync while it owns the target lock, lets copy overwrite the target settings with source originals, then resumes sync. Sync reinserts telemetry and saves its old recovery record; copy subsequently acquires the lock and deletes that provenance. A later sync records the active exporter as its original value. Disabling telemetry then restores that active exporter instead of the source's original value. A serial control restores the correct original. The target settings writes, record invalidation, and target profile save must share one transaction lock so copy and sync cannot disagree about ownership.

**How it was resolved:** Pending. Suggested change: Acquire the same per-profile launch transaction lock before the first target settings write and hold it through provenance invalidation and target profile persistence. Expose a transaction API that can update the record under that existing lock, rather than acquiring the lock only inside forgetReplaced.

**Validity assessment:** Confirmed against internal/cli/copy_launch.go:91-109 and internal/cli/copy.go:325-351,400-407: copied settings are written before forgetReplaced calls UpdateRecord. internal/launch/record.go:138-151 acquires the launch lock only for the record update, whereas internal/launch/apply.go:91-120 holds that lock while reading and replanning settings. Thus an overlapping Apply can place managed values between the copy write and provenance deletion, losing the originals on the subsequent sync. No enclosing launch transaction lock exists in runCopy.

### FINDING-3: A partial write can leave a disabled feature active

- **Severity:** Important
- **Confidence:** 97
- **File:** internal/launch/apply.go:174-176
- **Category:** gator
- **Source:** gator (also reported by: codex)
- **Round found:** 1
- **Resolution:** pending
- **Verdict:** confirmed

**What is wrong:** The write-ahead record includes new entries only when they replace an existing value. New feature locations that were initially absent have no replacement snapshot and are excluded at lines 174–176. Their ownership is saved only after every settings file has been written.

**Why this matters:** With a valid custom harness mapping spanning two settings files, make the second file's parent directory read-only. Sync writes the first file and fails on the second. The successful first placement has no recovery record. After permissions are repaired, retrying sync treats that generated value as an original user value. Disabling the feature then restores the enabled value; disabling immediately after the failure also leaves the first entry untouched. The deterministic overlay test reproduces this without editing repository files. Journal initial absence and feature ownership before settings writes while retaining the protection against claiming unrelated user entries.

**How it was resolved:** Pending. Suggested change: Include initially absent feature locations in the write-ahead ownership record even when they have no replacement snapshot; keep ordinary unplaced user entries excluded. Add a partial multi-file write regression that retries, disables, and verifies both feature entries disappear.

**Validity assessment:** Confirmed against internal/launch/apply.go:134-155,167-176: the write-ahead record excludes initially absent feature entries without Replaced, and an error after an earlier file write returns before NewRecord is saved. On retry internal/launch/plan.go:464-475 treats the surviving unrecorded generated value as an existing original and stores it in Replaced, including when equal. The removal branch at plan.go:500-524 restores that value, so disable cannot remove the stranded feature entry.

### FINDING-4: Telemetry settings leak into a nested profile

- **Severity:** Important
- **Confidence:** 97
- **File:** internal/launch/plan.go:126-127
- **Category:** security
- **Source:** security (also reported by: codex)
- **Round found:** 1
- **Resolution:** pending
- **Verdict:** confirmed

**What is wrong:** Feature environment entries are appended to the folder settings after the planner derives `APROFILE_SET_VARS`, the list used to remove variables inherited from another profile. Feature entries also never enter the wrapper's shared environment model. A feature-only source may therefore write no tracking metadata for those values.

**Why this matters:** Enable telemetry and logs for Claude source profile A with its own collector, leave profile B's features off, and launch B from a shell inheriting A's harness environment. The reproduced B process still receives `CLAUDE_CODE_ENABLE_TELEMETRY=1`, `OTEL_LOGS_EXPORTER=otlp`, and A's collector endpoint. Another profile's logs or trace metadata can consequently be sent to A's collector despite B's off state. Include feature-derived variable names in the inherited-session provenance and shared wrapper/login cleanup model; feature-only profiles need the metadata as well. Verify both rendered wrappers and the Go login environment.

**How it was resolved:** Pending. Suggested change: Include feature-derived env names in APROFILE_SET_VARS and the shared wrapper/Environ cleanup model, while keeping the feature values carried by settings.json. Ensure a feature-only source profile also writes this metadata. Add a regression that launches a telemetry-disabled profile with the full environment of a telemetry-enabled profile and verifies the master switch, exporters, endpoint and other feature variables are removed.

**Validity assessment:** Confirmed against internal/launch/plan.go:104-127,212-230: desiredState creates APROFILE_SET_VARS from ordinary settings before feature environment entries are appended. internal/launch/carrier.go:86-138 does not include feature entries in DecideWith, and internal/wrapper/env.go:80-112 therefore omits them from its own cleanup and tracked names. The built-in Claude launch_clear at internal/harness/builtin/claude.yaml:38-45 also omits the feature variables declared at lines 345-359. Consequently env.go:162-168 cannot clear those inherited feature values on a feature-disabled nested launch.

### FINDING-5: Reconcile the byte-identical rollback promise with TOML re-encoding

- **Severity:** Notable
- **Confidence:** 100
- **File:** internal/launch/plan.go:764-773
- **Category:** goal-alignment
- **Source:** goal-alignment
- **Round found:** 1
- **Resolution:** pending
- **Verdict:** confirmed

**What is wrong:** Reconcile the byte-identical rollback promise with TOML re-encoding

**Why this matters:** Scope: changed code, full review at 062d9b6dae3588e110f6ae0c183fa02b609f230b. Spec 006 SC-002 promises that disabling a feature and syncing leaves the settings file byte-identical to its pre-enable state. A fresh CLI reproduction on a Codex chatgpt-login profile at share none starts with config.toml containing a user comment followed by model = "gpt-5"; telemetry enable/sync/disable/sync all exit 0, but the final file is only model = 'gpt-5' with the comment permanently absent. planTOML marshals the entire decoded map here and records only replaced values, so the original comment and formatting cannot be restored. This contradicts the advertised rollback fidelity and loses user annotations. This is Notable rather than a defect gate because the included spec 004 FR-004 explicitly permits TOML comment loss and normalized JSON formatting, and sync reports the re-encoding; the current specifications make conflicting promises. Reproduction evidence: goal-repro/evidence.json in the run directory. No prior review thread exists.

**How it was resolved:** Pending. Suggested change: Resolve the contract conflict explicitly: either preserve the original TOML text and change only placed paths so SC-002 holds while retaining intervening user edits, or amend spec006 SC-002 and its compliance claim to promise semantic restoration with the already documented TOML comment and formatting exception from spec004 FR-004.

**Validity assessment:** Confirmed as the stated specification conflict. internal/launch/plan.go:764-773 serializes the entire decoded TOML map with toml.Marshal after changes, and records only per-location replacement data at lines 598-623. This cannot retain original comments or formatting. specs/006-profile-features/spec.md:361-362 promises byte-identical restoration, while specs/004-corgi-integration/spec.md:277-285 explicitly permits comment loss and re-encoding. The finding already acknowledges that exception and requests reconciliation rather than claiming the implementation violates an unambiguous formatting requirement.

### FINDING-6: Plan dry-run launch changes against prepared settings

- **Severity:** Minor
- **Confidence:** 75
- **File:** internal/sync/sync.go:572
- **Category:** external
- **Source:** codex
- **Round found:** 1
- **Resolution:** pending
- **Verdict:** confirmed

**What is wrong:** Plan dry-run launch changes against prepared settings

**Why this matters:** On a first sync, config preparation is only simulated under `--dry-run`, so this call plans against absent files instead of the settings that preparation will seed. With a default Claude settings file containing `OTEL_TRACES_EXPORTER=console`, the dry run reports a new entry and omits the replacement warning; the real sync replaces that value and captures it for recovery. Feed the simulated preparation result into launch planning so the preview accurately reports replacements.

**How it was resolved:** Pending. Suggested change: Feed the simulated preparation result into launch planning so the preview accurately reports replacements.

### FINDING-7: Apply folder-carried settings before running login

- **Severity:** Minor
- **Confidence:** 75
- **File:** internal/wrapper/env.go:96-98
- **Category:** external
- **Source:** codex
- **Round found:** 1
- **Resolution:** pending
- **Verdict:** confirmed

**What is wrong:** Apply folder-carried settings before running login

**Why this matters:** When `login` follows `add` or `edit` without an intervening sync, this branch removes profile settings from the environment, but `runLogin` only prepares the config directory and never applies the launch plan. Consequently, neither the environment nor the settings file supplies the configured values. I reproduced a newly added profile with a configured model logging in with the default setup's model instead. Apply folder-carried settings before starting login, or explicitly refuse until they are synced.

**How it was resolved:** Pending. Suggested change: Apply folder-carried settings before starting login, or explicitly refuse until they are synced.

## Agent Quality Scores

| Agent | Findings | Precision | Signal/Noise |
|---|---:|---:|---:|
| correctness | 1 | 1.0 | 1.0 |
| production | 1 | 1.0 | 1.0 |
| gator | 1 | 1.0 | 1.0 |
| security | 1 | 1.0 | 1.0 |
| goal-alignment | 1 | 1.0 | 1.0 |
| codex | 2 | 0.95 | 1.0 |

**Meta-review summary:** 0 findings removed; 0 severity calibrations; 0 contradictions. The critics checked the five prompt-review findings against code; the two Codex-only findings retain their original severity under the configured external-reviewer policy.

## What Went Well

- Harness-specific feature mappings live in definition data; command flags derive from a shared catalog.
- Planning is separated from mutation, and sync replans under a cross-process lock.
- Recovery records use private permissions and validate stored paths.
- Existing tests assert replacement restoration, collision handling, drift, and shell/Go environment parity.

## Need, Fit and Goal Delivery

Need and Fit Summary:
| Judgment | Verdict | Evidence |
|----------|---------|----------|
| Need | ESTABLISHED | Linked spec006 User Story 1: Rohul runs a local OTLP collector and wants one profile to send traces/logs without hand-editing settings.json or remembering variable names. User Story 2 identifies AgentTacho accounting for Auto-mode classifier tokens. PR supplies the spec path; history is complete with no linked issues or prior personal review threads. |
| Fit | FITS | README describes named per-account harness configurations. Constitution I puts harness mechanisms in overridable definition records; II permits recorded feature-placed entries; III protects isolation; VI requires plain CLI and stable JSON. |
| Implementation value | JUSTIFIED | Two cross-harness consumers share the existing placed-entry planner, record and drift surface. The catalog-driven flags and definition-driven mappings bound the ongoing command maintenance cost. |

Goal Delivery Summary:
| Goal | Status | Evidence |
|------|--------|----------|
| FR-001/002/017: dedicated grouped status/mutation command with sync reminder and JSON | DELIVERED | cli/features.go:newFeaturesCmd, featuresStatus, featuresMutate; explicit flags derive their owners from the catalog. |
| FR-003/004/005/006/007/008: exactly two features, per-harness typed defaults/mappings, extensible command, unsupported mutations rejected | DELIVERED | feature/catalog.go; harness/features.go; builtin claude.yaml/codex.yaml; add/edit gain no feature flags. |
| FR-009: profile persistence and copy with unsupported features reported | DELIVERED | profile/profile.go:FeatureState; cli/copy.go:carryFeatures, carryFeaturesForLevel and copy reports. |
| FR-010/011/012/018: recorded idempotent JSON/TOML feature placement/removal | DELIVERED | launch/features.go:FeatureDesired; launch/plan.go:PlanWith, planJSON, planTOML; sync.go:syncLaunch; Constitution II names feature-placed entries. |
| FR-013/014: isolation restrictions and clearing on share all | DELIVERED | features.go:runFeatures rejects mutations at all; edit.go:applyEditFields clears stored states and reports disabled names. |
| FR-015/016: collision errors and show feature/drift reporting | PARTIAL | features.go:featuresMutate, checkFeatureEnvCollision, featureDriftWarnings; edit.go collision checks; list_show.go features and feature_drift fields. Cross-harness copy bypasses the mutation-time collision check (see finding above). |
| SC-002: byte-identical settings rollback | PARTIAL | Original replaced values and sibling keys survive; whole-file JSON/TOML re-encoding does not restore original formatting or TOML comments. Spec004 FR-004 acknowledges this exception, whereas spec006 SC-002 does not. Reproduced with all CLI commands exiting 0; see goal-repro/evidence.json and Notable finding. |
| Included 005 prerequisite and transitive 004 launch behavior | DELIVERED | launch/carrier.go, plan.go and wrappers implement folder-carried settings and auth neutralization; show/doctor report folder gaps. Included spec001 FR-031 explicitly withdraws Omarchy export, so that removal has a declared source. |
| Declared secret-scanner fixture exceptions | DELIVERED | .gitleaks.toml excludes Go tests/tests tree as PR states; .betterleaksignore uses explicit SHA-256 fixture exceptions. |

Undeclared Changes Summary:
| Change | Tier | Impact | Files |
|--------|------|--------|-------|
| None identified after including linked specifications and the declared prerequisite branch | - | - | - |

No undeclared changes detected.


## Test Suite Results

- Initial `make check`: formatting and vet passed; all functional tests passed, while two wrapper-overhead tests exceeded their 50 ms budgets (54.2 ms and 55.3 ms).
- Isolated rerun of those tests: passed at 34.6 ms and 33.3 ms.
- Final full `make check`: passed, including the integration suite.
- The copy/sync race, nested-profile environment leak, copy collision, partial-write recovery problem, and TOML round-trip mismatch have concrete reproductions. Passing existing tests does not cover these missing scenarios.

## Review Coverage

| Reviewer | Raw findings | Final findings as primary source | Status |
|---|---:|---:|---|
| Architecture & Idioms | 0 | 0 | completed (full scope) |
| Correctness | 1 | 1 | completed (full scope) |
| Goal Alignment | 1 | 1 | completed (full scope) |
| Production Readiness | 1 | 1 | completed (full scope) |
| Security | 1 | 1 | completed (full scope) |
| Test Quality | 0 | 0 | completed (full scope) |
| Gator (Principal Engineer) | 1 | 1 | completed (full scope) |
| Codex | 5 | 2 | completed (full scope) |
| Copilot | - | - | disabled (disabled) |
| CodeRabbit | - | - | failed (exit 1: session or Git provider authentication expired) |
| Greptile | - | - | disabled (disabled) |

## Follow-up Progress

- Mode: full initial review; no trustworthy completed personal baseline exists.
- Review history and prior-thread collection: complete. No prior personal findings, owned unresolved threads, pending questions, or carried concerns were found.
- Addressed prior sources: 0; existing open material sources: 0; prior nonblocking suggestions: 0. New findings are listed above.
- Coverage limitation: CodeRabbit authentication failure prevents a completed hosted coverage marker. This does not invalidate the completed reviewers' evidence.
- GitHub's diff endpoint rejected the PR because it exceeds 20,000 lines. Reviewers used the complete local diff between the exact PR base and head; no file-limit truncation was applied.
- No code fixes, commits, pushes, PR reviews, replies, or thread resolutions were performed.

## Remaining Findings

4 important or critical findings remain. The review gate is FAIL.

<!-- cc-review-incomplete:v1 -->
<!-- cc-review:run-id:c8dd97b8-229e-4193-aa81-460dca12f4ee -->
