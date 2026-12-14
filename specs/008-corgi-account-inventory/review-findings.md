# Deep Review Findings

**Date:** 2026-12-13
**Branch:** `008-corgi-account-inventory`
**Rounds:** 3 (plus one pre-loop quality fix and a scoped re-review pass)
**Gate Outcome:** PASS
**Invocation:** ship pipeline, stage 7 (review-code), ask=smart
**Spec compliance (stage 1):** 100% (see [REVIEW-CODE.md](REVIEW-CODE.md))

## Summary

| Severity | Found | Fixed | Remaining |
|----------|-------|-------|-----------|
| Critical | 0 | 0 | 0 |
| Important | 10 | 10 | 0 |
| Minor | 17 | 16 | 1 |
| Notable | 1 | - | 1 |
| **Total** | **28** | **26** | **2** |

**Agents completed:** 5/5 internal (correctness, architecture, security, production readiness, test quality)
**Agents skipped:** Goal Alignment (no PR on this branch)
**External tools:** Codex completed (7 findings); CodeRabbit failed (harness command dispatch was unavailable all session, five attempts recorded); Copilot disabled in config
**Test suite:** passed in every fix round (`go test ./...`, 20 packages)

Dedup note: the malformed-exports-entry silent skip was found independently by three agents (correctness, architecture, test quality); it counts once. Codex's label finding was resolved as a contract amendment (see FINDING-10).

## Findings

### FINDING-1 (Important, fixed round 1; found by correctness, architecture and test agents)
- **File:** internal/export/run.go, internal/config/config.go
- **What:** A malformed `exports` entry was skipped silently at run time: it landed in `ExportProblems` (doctor-only), never in `ExportNames()`, so no warning appeared during a sync. FR-010 requires a warned, skipped target; US5 scenario 2 promises a run-time warning.
- **Fix:** Malformed entries (and, since round 3, invalid names) get their own failed, warned `ExportRun`, surfaced live via `Options.ExportWarn` and in `sync --json`; `sync --export <malformed>` fails fast with the reason. Pinned by `TestSyncMalformedEntryWarnsAtRunTime`, `TestExportSettingsInvalidNameKeyLenient`, `TestSyncExportEmptyNameFailsFast`.

### FINDING-2 (Important, fixed round 1; production agent; also flagged as test gap)
- **File:** internal/export/run.go:105-108
- **What:** Unbounded capture of target stdout/stderr: a chatty target could fill memory and flood the warning and `sync --json` during the 32-second worst-case window.
- **Fix:** `cappedBuffer` keeps the first 64 KiB and marks the tail truncated. Pinned by `TestSyncOutputCaptureCapped`.

### FINDING-3 (Important, fixed round 1; test agent)
- **File:** internal/cli/export_test.go (`TestSyncExportUnconfiguredFailsFast`)
- **What:** Wrong-reason pass: the registry baseline was captured after both failing attempts, so a regression moving validation after the rebuild would pass unnoticed.
- **Fix:** Baseline captured before the first attempt; byte-equality asserted after.

### FINDING-4 (Important, fixed round 1; test agent)
- **File:** (absence across the suite)
- **What:** The registry's effective-flavor-yolo path (`regFlavors` using `FlavorYolo`) had no test; a hand-computed registry test was vacuous and a regression would be silent on the public interface.
- **Fix:** `TestRegistryCarriesEffectiveFlavorYolo` (profile yolo true, flavor explicit false, registry entry carries both).

### FINDINGS 5-10 (Important, fixed round 3; Codex, P2)
- **FINDING-5** internal/cli/sync.go: `--export ""` (explicitly passed empty, e.g. an unset shell variable) silently meant "run every target". Fix: `--export` with an empty value fails fast naming the configured targets. Pinned by `TestSyncExportEmptyNameFailsFast`.
- **FINDING-6** internal/config/config.go: `exports` keys were not name-validated; an empty or whitespace key became a runnable target no marker could ever match, invisible to doctor. Fix: invalid keys are malformed entries (doctor + run-time warning). Pinned by `TestExportSettingsInvalidNameKeyLenient`.
- **FINDING-7** internal/cli/sync.go: `sync --json` outcomes lacked the `exit_code` the contract promised, forcing consumers to parse Go error text. Fix: `ExportRun.ExitCode` from `ProcessState.ExitCode()` (also on the ErrWaitDelay path; -1 on a signal kill) carried into the JSON. Pinned by the extended JSON test.
- **FINDING-8** internal/cli/edit.go: `StringSliceVar` split `--export-to prod,eu` into two markers; target names are opaque (FR-001) and may contain commas. Fix: `StringArrayVar`. Pinned by `TestEditExportToCommaNameStaysSingle`.
- **FINDING-9** internal/profile/profile.go: the name rule was spelled in ASCII only, so Unicode whitespace (NBSP, U+2028, NEL) passed. Fix: `unicode.IsSpace`/`unicode.IsControl`, applied in the profile rule and the settings key check. Pinned by four new rejection cases.
- **FINDING-10** internal/export/build.go: the document's `label` used `DisplayLabel()` (name fallback) while the contract text said `""` when unset. Resolution: contract amendment, not change: the display-label fallback keeps the document and the registry's public `label` fields identical, so the adapter contract now states it explicitly (contracts/export-targets.md). Recorded as resolved by contract clarification.

### Minor findings, fixed
- **Timeout misclassification window** (correctness agent, round 1): the outcome switch checked the deadline before `err == nil`, so a target finishing at the deadline could read as timed out. Fixed: success checked first.
- **`"flavors": null`** for flavorless profiles (correctness agent, round 1): document shape now normalizes to `[]`, matching the registry. Pinned by `TestDocumentFlavorlessProfileEmptyArray`.
- **Dead `warn` parameter / silent multi-30s stalls** (architecture + production agents, round 1): the never-wired callback was replaced by a real `Options.ExportWarn` the CLI sets, so warnings print as they happen instead of after every target finished.
- **Marshal comment accuracy** (architecture agent, round 1): Build now sorts flavors itself; comment matches.
- **`Options.ExportOnly` naming** (architecture agent, round 1): renamed to `ExportTarget`.
- **Control characters in target names** (security agent, round 1): terminal-escape injection into aprofile's own output closed; extended to Unicode in round 3.
- **Environment inheritance assumption** (security agent, round 1): the spec's "minimal environment" draft assumption was wrong; the spec now states the inherited environment is the contract (Clarifications, code review session).
- **`ErrWaitDelay` false failure** (production agent, round 1; re-review sharpened it in round 2): a target exiting 0 while a grandchild holds the pipes counted as failed, then (round 2 fix) as a timeout when the orphan outlived the deadline; now always ok, checked before the deadline case.
- **Registry aliasing** (production agent round 1, Codex P3 round 3): `Marshal`'s normalization mutated caller slices through shared backing arrays; both `ExportTo` and `Flavors` are now rebuilt before sorting.
- **Doctor malformed test weak assertion** (test agent, round 1): the paired marker finding is now asserted, not fallen through.
- **Ghost-harness Build branch untested** (test agent, round 1): `TestBuildSkipsProfileWithoutDefinition`.
- **TrimSpace weakened byte-identity** (test agent, round 1): the integration comparison is now exact.
- **`sync --json` failing-target path untested** (test agent, round 1): `TestSyncJSONFailingTargetKeepsStdoutClean` (clean stdout, live stderr warning, structured fields).
- **io.Copy accounting comment** (re-review, round 2): reworded; the behavior was right, the stated reason was not.
- **Two stale rule comments** (re-review, round 2): profile field doc and edit comment now carry the control-character rule.

### Minor, remaining (1)
- **Process-group kill on timeout** (production agent, round 1; deliberately deferred): `exec.CommandContext` kills only the direct child, so a killed target's grandchildren survive as orphans. aprofile itself stays bounded (WaitDelay) and the spec requires only that ("targets are expected to be idempotent; aprofile serializes nothing"), but the standard hardening (`SysProcAttr.Setpgid` plus a group-kill `Cancel`) needs a deliberate Unix-only design the constitution's platform rule asks to sit behind a small interface. Deferred rather than rushed into the last fix round.

### Notable observations (1)
- **Doctor reloads settings** (architecture agent): `doctor.Run` re-loads settings although its only CLI caller already holds them via `newApp`, keeping an unreachable error branch for library callers. Self-containment on `paths` is defensible; revisit if doctor grows more settings-dependent checks.

## Goal Alignment

Skipped: no pull request exists for this branch (goal delivery is covered by the 100% spec compliance matrix in REVIEW-CODE.md).

## Post-Fix Spec Coverage

Code was removed during the fix loop (the end-of-run warning path, the in-place normalization), so every FR was re-verified after the rounds:

| Requirement | Implementation | Status |
|-------------|---------------|--------|
| FR-001 marker, name rule | internal/profile (Validate, sortedUnique); Unicode rule round 3 | ✓ |
| FR-002 exports argv, no shipped commands | internal/config, internal/export/run.go runOne; names opaque (StringArray) | ✓ |
| FR-003 edit flags | internal/cli/edit.go, both flags, exclusive | ✓ |
| FR-004 show lists targets | internal/cli/list_show.go | ✓ |
| FR-005 document | internal/export/{doc,build}.go; deterministic, empty-array flavors, no forbidden fields | ✓ |
| FR-006 trigger | internal/sync/sync.go export.Run after registry write, !DryRun | ✓ |
| FR-007 failure isolation | run.go classification (success first), capped capture, live warnings, exit-status invariance | ✓ |
| FR-008 export cmd | internal/cli/export.go | ✓ |
| FR-009 sync --export | fail-fast (empty, malformed, unconfigured), runs only the named target | ✓ |
| FR-010 doctor | both findings; run-time warning now also present (stronger than the spec's floor) | ✓ |
| FR-011 registry extension | additive at format_version 1, Equal, no caller mutation | ✓ |
| FR-012 constitution 2.2.0 | .specify/memory/constitution.md | ✓ |

All spec requirements verified after the fix loop.

## Test Suite Results

| Round | Command | Exit | Failures | Status |
|-------|---------|------|----------|--------|
| 1 | go test ./... | 0 | 0 | passed |
| 2 | go test ./... | 0 | 0 | passed |
| 3 | go test ./... | 0 | 0 | passed |

## Remaining Findings

None blocking. The one remaining Minor (process-group kill) and the one Notable (doctor settings reload) are recorded above with their rationale; neither affects spec compliance or correctness of the feature.
