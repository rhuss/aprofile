# Code Review: Profile Flavors and Yolo (007-profile-flavors)

**Spec:** specs/007-profile-flavors/spec.md
**Date:** 2026-12-12
**Reviewer:** Claude (speckit-spex-gates-review-code + spex-deep-review)
**Base:** HEAD (6e6a3d8), implementation uncommitted in the worktree

## Compliance Summary

**Overall Score: 98%** (43 of 44 checks; 100% at the start of the review, FR-022 reassessed after the final Codex run)

- Functional Requirements: 25/26 (96%), FR-022 a minor deviation
- Edge Cases: 18/18 (100%)
- Success Criteria with automated checks: SC-001 to SC-006 covered by tests (tests/integration/flavor_test.go, internal/wrapper/flavor_test.go)
- Spec-declared constants: none (no `## Constants` section)

## Functional Requirements

| Requirement | Implementation | Status |
|---|---|---|
| FR-001 profile yolo, full bypass, `show` says what it does and that yolo off may still skip prompts | internal/profile/profile.go `Profile.Yolo`; internal/wrapper/wrapper.go `renderFlavor`; internal/cli/list_show.go `printYoloAndFlavors` | Compliant |
| FR-002 `add`/`edit` `--yolo`/`--no-yolo` | internal/cli/add.go `bind`, `applyValueFlags`; internal/cli/edit.go `applyEditFields` | Compliant |
| FR-003 flavor fields, env rules, taken names refused, `edit --env` refuses flavor names | internal/cli/flavor.go `validateFlavorSettings`; internal/wrapper/fit.go `FlavorVarReason`; internal/harness/flavor.go `ManagedVarNames`; internal/cli/edit.go `refuseFlavorVar` | Compliant |
| FR-004 fallback to the profile, explicit yolo off wins | internal/wrapper/wrapper.go `renderFlavorArms` (`_aprofile_yolo` override), env.go `flavorArm.args` | Compliant |
| FR-005 at least one field, name rule, unique, not `default` | internal/profile/profile.go `validateFlavors`, `FlavorNameValid` | Compliant |
| FR-006 stored with the profile | internal/profile/profile.go `Flavors` (sorted in `normalizeLists`) | Compliant |
| FR-007 selection; unset/empty/`default` plain; only the chosen flavor's references resolved | internal/wrapper/wrapper.go `renderSelection`, `renderFlavorArms` | Compliant |
| FR-008 unknown flavor: exit 2, message, sync hint, first check | internal/wrapper/wrapper.go `renderSelection` (first section after the header) | Compliant |
| FR-009 `APROFILE_FLAVOR` consumed; `APROFILE_FLAVOR_VARS` set, cleared with the `APROFILE_SET_VARS` protections | internal/wrapper/wrapper.go `renderSelection`, `renderCleanup`; env.go `contractVars`, `Environ` | Compliant |
| FR-010 flavor model wins over a folder-carried model | `flavor_model_arg` in builtin/claude.yaml and codex.yaml; env.go `flavorArms` | Compliant |
| FR-011 caller arguments after the added options | wrapper.go `set -- ... "$@"` | Compliant |
| FR-012 `APROFILE_ACTIVE_FLAVOR` set per flavor, cleared otherwise | wrapper.go `renderFlavorArms`; env.go `m.clear` | Compliant |
| FR-013 definition data (flavor model, effort, values, yolo args, equivalents, description); never both model args; no harness-name branching | internal/harness/flavor.go, definition.go, loader.go `validateFlavorFields`; env.go `flavorArm.args` | Compliant |
| FR-014 refuse unsupported settings; clearing always allowed; sync names, doctor reports, wrapper drops | internal/cli/flavor.go, add.go `yoloSupported`; internal/wrapper/fit.go `FlavorIssues`; internal/sync/sync.go; internal/doctor/doctor.go `fitFindings` | Compliant |
| FR-015 effort values | internal/cli/flavor.go `validateFlavorSettings` | Compliant |
| FR-016 `flavor add` | internal/cli/flavor.go `runFlavorAdd` | Compliant |
| FR-017 `flavor edit` with `--unset`, `--unset-env` and refusals | internal/cli/flavor.go `runFlavorEdit` | Compliant |
| FR-018 `flavor remove` | internal/cli/flavor.go `removeFlavor` | Compliant |
| FR-019 `flavor list` sorted, `--json` | internal/cli/flavor.go `runFlavorList`, `flavorsToJSON` | Compliant |
| FR-020 change only the profile, say run sync, doctor reports stale | flavor.go, edit.go messages; internal/doctor/doctor.go `wrapperFindings` (renders and compares) | Compliant |
| FR-021 `show` yolo line, wrapper-only line, flavors apart from the verdict, `--json`, folder override notes | internal/cli/list_show.go; internal/launch/carrier.go `KindYolo`; internal/launch/flavor.go `FlavorFolderOverrides`; doctor.go `flavorFolderFindings` | Compliant |
| FR-022 TUI yolo toggle and flavor add/edit/remove with CLI validation | internal/tui/forms.go (yolo toggle in the profile form), browse.go (`f` flavors action); internal/cli/ui.go `uiFlavors`; flavor.go `flavorFormConfig`, `flavorFromValues` | Minor deviation: flavors are added, edited and removed through the browse view's flavors action, not from a flavors section inside the profile form. Recommendation: evolve the spec to name the browse-view action (or add an entry point from the profile form). Validation parity with the CLI holds (fixed in review) |
| FR-023 copy: same harness carries, cross harness drops flavors, yolo only where supported, says so | internal/cli/copy.go | Compliant |
| FR-024 never written into the folder's harness settings | carrier.go (`KindYolo` is wrapper-carried); launch/plan.go only places variables | Compliant |
| FR-025 docs | docs/guide/docs/user/flavors.md, reference/commands.md, user/corgi.md, docs/README.md | Compliant |
| FR-026 constitution MINOR amendment | .specify/memory/constitution.md 2.1.0 | Compliant |

## Edge Cases

All 18 edge-case bullets map to code: effort not accepted (flavor.go), harness without model/effort/yolo option (flavor.go, add.go), stored setting not accepted (fit.go `FlavorIssues`, sync, doctor, wrapper drops it), folder-carried model (`flavor_model_arg`), caller passes the same option (caller arguments after the added ones), nested starts (`APROFILE_FLAVOR_VARS` cleanup), taken variable names (`FlavorVarReason`), flavor names and `default`, empty flavor and `--unset` to empty, `--yolo` with `--no-yolo` (cobra mutual exclusion), broken reference in another flavor (per-flavor case arm), rename (profile file moves with all fields; `TestRenameKeepsFlavors`), copy same and cross harness (copy.go), options before a subcommand (prepended on every start), `aprofile login` (`Environ`), launcher passing a yolo option (`yolo.equivalents` scan), `APROFILE_FLAVOR=default`.

## Extra Features (not in spec)

- `aprofile harness show` prints the new definition fields with their origin. Helpful; consistent with Principle I and the contracts.
- The TUI browse view gains an `f flavors` key leading to a flavor menu. This is how FR-022 is reached from the browse view; consistent with the spec.
- PATH, HOME, `_aprofile_*` names and the `env:` source of a key reference are refused as flavor variables in addition to the FR-003 list. Documented in contracts/cli.md; protects SC-006.

## Recommendations

### Spec Evolution Candidates
- FR-022: name the browse view's flavors action as the TUI's flavor section, or require an entry point from the profile form (finding R-22).
- FR-009: say that the `APROFILE_FLAVOR_VARS` cleanup protects exactly the names it lists, not the `env:` source of a folder-carried key (NOTABLE-6).
- Codex yolo and a caller's approval or sandbox option: decide whether a definition may list caller options that suppress yolo (FINDING-7, R-1).

## Deep Review Report

**Gate: PASS** (after fix round 3; the final re-review agent, Codex and CodeRabbit found no Critical or Important issue)

| Severity | Found | Fixed | Remaining |
|----------|-------|-------|-----------|
| Critical | 0 | 0 | 0 |
| Important | 11 | 10 | 0 (FINDING-7 reclassified Minor after a documentation mitigation; needs a spec decision) |
| Minor | 40 | 19 | 22 |
| Notable | 6 | - | 6 |

| Agent | Found | Fixed | Remaining | Status |
|---|---|---|---|---|
| Correctness | 5 | 4 | 0 (+1 Notable) | completed |
| Architecture & Idioms | 16 | 8 | 7 (+1 Notable) | completed |
| Security | 4 | 3 | 0 (+1 Notable) | completed |
| Production Readiness | 5 | 2 | 2 (+1 Notable; FINDING-7 counted here) | completed |
| Test Quality | 10 | 3 | 7 (two of them partly addressed) | completed |
| Re-review agents (3 rounds) | 12 | 7 | 2 (+3 Notable) | completed |
| Goal Alignment | 0 | 0 | 0 | skipped (no PR found) |
| CodeRabbit (external, 4 runs) | 0 verified (12 unverified: 2 duplicates of Codex findings, 10 refuted) | 0 | 0 | completed |
| Copilot (external) | 0 | 0 | 0 | skipped (disabled in config) |
| Codex (external, 4 runs) | 19 | 15 | 4 | completed |
| Test Suite (regression) | 0 | 0 | 0 | passed in every round |

Counts per source include duplicates merged across sources; the severity table counts each merged finding once.

MVP: Codex (19 findings, including the nested `env:` capture leak and the folder-key source leak it reproduced).

Key fixes applied:
1. `--yolo=false`/`--no-yolo=false` refused instead of silently ignored (a flavor could inherit full bypass mode).
2. An outer flavor's variable never reaches a nested start through an `env:` reference, and never becomes a nested profile's folder-carried key (SC-006).
3. Flavor contract names refused as profile variables, before any write (FR-009, FR-012).
4. TUI flavor edit follows `flavor edit`: hidden or obsolete stored settings kept, only changed settings checked, stored variables the text field cannot show kept exactly, validation on submit without trapping navigation (FR-022).
5. One rule set (`wrapper.FlavorProblems`) for CLI refusals, sync notes, doctor problems and the wrapper's omissions (FR-014).
6. Wrapper: yolo scan stops at `--`; unprintable `APROFILE_FLAVOR` values never reach the terminal; a flavor's failed reference names the flavor.
7. Copy onto an existing target keeps its yolo; `copy --json` says what carried yolo does.
8. Doctor and show: folder-override fixes that work (remove the flavor when the variable is its only setting, name a linked default file), no double reporting.
9. Tests: SC-006 with a flavor, stricter SC-004 matrix, protected temporaries, TUI parity cases, override computation.

Post-fix spec coverage: 26/26 requirements still implemented (FR-022 with the deviation noted above).

Details, rationale and every remaining Minor finding with its classification: [review-findings.md](review-findings.md).

Final checks: `nice make test` passed (845 tests, 18 packages), `go vet ./...` clean, `gofmt -l .` empty.

## Post-review fixes (2026-12-12)

The author decided the remaining findings after the deep review. Each code change was written test first (the test failed for the expected reason before the fix); each new test that closes a test gap was checked by a mutation of the code it guards (the test fails with the mutation, passes without it).

### Changed behavior

| Finding | Decision | Change | Tests |
|---|---|---|---|
| R-1 (FINDING-7), R-21 | Widen the caller-option list to "caller options that already set the permission mode" | `yolo.equivalents` renamed to `yolo.permission_options` (Go: `YoloOption.PermissionOptions`, `Definition.YoloPermissionOptions()`; `harness show` prints `yolo.permission_options`). The wrapper scan (`permissionPatterns` in internal/wrapper/wrapper.go) matches each entry exactly and, for a `--` option, also as `--opt=value`; a short option matches only exactly; the scan still stops at `--` and sees only the caller's arguments. Built-in Codex: `--dangerously-bypass-approvals-and-sandbox`, `--yolo`, `-a`, `--ask-for-approval`, `-s`, `--sandbox`, `--full-auto`. Built-in Claude Code: `--dangerously-skip-permissions`, `--permission-mode` (`--allow-dangerously-skip-permissions` sets no mode and Claude Code 2.1.336 accepts it with the bypass flag, so it is not listed). Data only, no harness-name branching. R-21 (flag/value pairs) is covered by the `--opt` and `--opt=value` matching: the option name alone decides, whatever its value | `TestYoloCallerPermissionOptions` (Codex `-a on-request`, `--ask-for-approval=never`, `--ask-for-approval never`, `--sandbox read-only`, `--sandbox=workspace-write`, `-s read-only`, `--full-auto`; Claude `--permission-mode plan`, `--permission-mode=plan`; profile yolo and flavor yolo; negatives `--sandboxed`, `--sandbox-x=1`, `-sread-only`, `-- -a`); `TestFlavorQuickstartYolo` end to end; harness field tests renamed |
| R-20 | Refuse `_aprofile_` names for profile variables | `profile.WrapperTempPrefix` and `profile.ReservedVarReason`: `Validate` (load and save) and `refuseContractVar` (`add`, `edit` `--env`/`--env-literal`, before any write) refuse the flavor contract names and `_aprofile_*` names; the wrapper's `internalPrefix` is now that constant | `TestProfileVarReservedNames`, `TestWrapperTempProfileVarRefused` (no profile created, primary flag not moved) |
| R-23 | `flavor list` and `flavor remove` without the definition | `loadFlavorProfile` (profile only) for list and remove; `flavorDefinition` only in add, edit and the TUI add/edit form (`uiFlavors` removes without it) | `TestFlavorListRemoveWithoutDefinition` (custom `harnesses.d` harness removed; list, `--json` and remove work; add and edit say `unknown harness "cx"`) |
| R-22 | Evolve the spec to the implementation | spec.md FR-022, User Story 5 (text, independent test, acceptance scenarios 1 to 3) describe the browse-view flavors action (key `f`) and the profile form's yolo toggle; FR-022 is now compliant (26/26) | existing `TestFlavorFormMatchesFlavorAdd`, `TestFormYoloMatchesFlag`, browse tests |
| R-9 (accepted) | Keep the unloadable-profile behavior; the error names the file | `Store.Load` appends `(fix or remove it in <path>)` to a decode or validation error | `TestFlavorInvalidOnLoad` asserts the path |
| R-17 (accepted) | The CLI command the form's note names removes a TUI-kept variable | recorded in the spec clarifications; no code change | existing `TestFlavorEditFormKeepsUnshowableVariables` |

Spec artifacts: spec.md (clarification bullet updated, new "Session 2026-12-12 (code review decisions)" with decisions R-1/R-21, R-22, R-20, R-9/R-17; FR-003, FR-013, FR-022, US5, edge cases, key entities), data-model.md, contracts/harness-definition.md, contracts/env-and-wrapper.md step 9, contracts/cli.md (R-20 message, R-23 rule). Docs: docs/guide/docs/user/flavors.md (the caller-option table replaces the paragraph that said Codex `-a` cannot be combined with yolo), docs/README.md (`permission_options`), docs/guide/docs/reference/commands.md (reserved profile variable names), and the constitution 2.1.0 wording ("caller options that already set the permission mode", same amendment). plan.md, tasks.md and research.md keep the old name `yolo.equivalents` as the record of the plan.

### Test gaps closed

| Finding | Test | How it fails without the code it guards |
|---|---|---|
| R-10 | `TestFlavorStartClaude`: a start that uses every temporary (flavor selection, yolo scan, `env:` capture, cleanup lists) with each `_aprofile_*` temporary seeded in the caller's environment, so a temporary the wrapper does not unset reaches the harness | Without `unset _aprofile_yolo _aprofile_caller_yolo`: `_aprofile_yolo="1"` and `_aprofile_caller_yolo=""` leak; without `renderDropSources`: `_aprofile_src_SRC="s"` leaks |
| R-11 | `TestFlavorNoSelectionUnchanged`: all four built-ins; argv compared with the pre-feature argv (`-c model="m1"` for Codex, none for the others, then the caller's arguments) and, for a profile without flavors and yolo, the pre-feature exec line itself; both checked against the renderer at 6e6a3d8 (argv and full environment identical for all four built-ins). The profile with flavors also has a flavor that turns yolo on, so the composed yolo path is covered | Dropping the profile's `model_arg` for every wrapper (plain and flavored alike, which the old plain-versus-flavored comparison accepted) fails for Codex; duplicating `"$@"` in the exec line fails the exec-line and argv checks |
| R-12 | `TestFlavorFitIssueSyncAndShow`: exact `sync` notes (`aprofile: note: profile claude/work: flavor deep: effort "turbo" is ignored: ...; fix: aprofile flavor edit claude/work deep --unset effort`, and the `flavor remove` fix for a flavor whose only setting is ignored), the exact `show` lines under each flavor, and the wrapper leaving the efforts out | Without the sync `note` call both notes are missing; without the per-flavor issue loop in `printYoloAndFlavors` the show lines are missing |
| R-13 | `TestCopySameHarnessCarriesFlavors` compares flavors with `reflect.DeepEqual`; `TestCopyCrossHarnessFlavorsAndYolo` asserts the exact line `  dropped settings: model, auth, extra_env, flavors` | A `cloneFlavors` that drops the effort passes the old count check and fails the new one; without `flavors` in the dropped list the exact line is missing |
| R-14 | `TestFlavorYoloFlags` asserts cobra's mutual-exclusion message on `flavor add` and `flavor edit`; `TestFlavorEdit` adds `--no-yolo --unset yolo` with `flavor deep: --no-yolo and --unset yolo together` | Without `MarkFlagsMutuallyExclusive` both commands succeed (yolo wins); without the `--no-yolo` branch the edit says `flavor deep does not set yolo` |
| R-15 | `TestFlavorQuickstartManage`: US4 AS1 (edit `--effort xhigh`, sync, the start passes `--model opus --effort xhigh`), AS2 (after `--unset model` the start passes only the effort), AS3 (after remove and sync, `list` and `show` no longer show the flavor and starting it exits 2 with the unknown-flavor message) | A `flavor edit` that drops the kept model fails AS1; a `flavor remove` that keeps the flavor fails AS3 |
| R-16 | `TestEnvironMatchesRenderedWrapper` runs every caller environment also against a profile with flavors (literal and `env:` variables) and yolo on, on a definition with effort and yolo options and a stub binary | A wrapper whose flavor arm also matches an empty selection exports `APROFILE_ACTIVE_FLAVOR=careful`; only the new flavored subtests fail |

### Moved to the idea inbox (not implemented)

R-2 `flavor-env-flag-parse-once`, R-3 `wrapper-managed-names-one-source`, R-4 `flavor-arms-structured-problems`, R-5 `show-flavor-issues-structured`, R-6 `flavors-sorted-invariant`, R-7 `validate-extra-env-label`, R-8 `wrapper-quote-join`, R-19 `env-error-position` (brainstorm/idea-inbox.md). The existing entry on the `args[0]` fallback is renamed `yolo-permission-options-include-args` for the new field name.

### Checks

`nice make check` (gofmt check, `go vet ./...`, `go test ./...`): exit 0; 854 tests passed (717 tests, 137 subtests), 0 failed (845 before these fixes).
- 2026-12-12: added `--approve-for-me` to Codex `yolo.permission_options` (Codex 0.177.3 refuses it next to `--dangerously-bypass-approvals-and-sandbox`); test cases in `internal/wrapper/flavor_test.go` and `internal/harness/flavor_fields_test.go`.
