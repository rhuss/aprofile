# Deep Review Findings

**Date:** 2026-12-12
**Branch:** 007-profile-flavors (uncommitted worktree changes on 6e6a3d8)
**Rounds:** 3 fix rounds plus a final re-review
**Gate Outcome:** PASS (0 Critical and 0 Important remaining after fix round 3 and the final re-review; FINDING-7 reclassified Minor, see there)
**Invocation:** quality-gate (speckit-spex-ship, review-code stage)

## Summary

| Severity | Found | Fixed | Remaining |
|----------|-------|-------|-----------|
| Critical | 0 | 0 | 0 |
| Important | 11 | 10 | 0 (1 reclassified Minor, see FINDING-7) |
| Minor | 40 | 19 | 22 (21 plus FINDING-7) |
| Notable | 6 | - | 6 |

**Agents completed:** 5/5 internal (Correctness, Architecture & Idioms, Security, Production Readiness, Test Quality) plus 3 re-review agents (one per fix round); Goal Alignment skipped (no PR found).
**External tools:** CodeRabbit (4 runs: 0 verified findings, 12 unverified, all checked; 2 duplicated Codex findings, the rest refuted by the code), Codex (4 runs), Copilot skipped (disabled in config).
**Agents failed:** none.

Review scope: every changed or new non-spec file of the worktree (46 files), reviewed against specs/007-profile-flavors/spec.md and its contracts. Isolation: no agent read plan.md, tasks.md, research.md, brainstorm documents or git history.

## Findings

### FINDING-1
- **Severity:** Important
- **Confidence:** 90
- **File:** internal/cli/add.go (`refuseYoloValue`), internal/cli/edit.go, internal/cli/flavor.go
- **Category:** security
- **Source:** security-agent (also reported by: correctness-agent)
- **Round found:** 1
- **Resolution:** fixed (round 1)

**What is wrong:** `--yolo` and `--no-yolo` are boolean flags, and the code only read their values. `--yolo=false` (for example from a generated `--yolo=$VAR`) was accepted, changed nothing and reported success. For `flavor add ... --yolo=false` the flavor then inherited the profile's yolo and started in full bypass mode.

**Why this matters:** It fails open on the permission mode: a caller who asked for prompts (and, on Codex, the sandbox) got `--dangerously-bypass-approvals-and-sandbox`. FR-004 says an explicit off must win.

**How it was resolved:** `refuseYoloValue` refuses `--yolo=false` and `--no-yolo=false` on `add`, `edit`, `flavor add` and `flavor edit` before anything is loaded (`--<flag> takes no value; use --yolo to turn yolo on and --no-yolo to turn it off`). Test: `TestFlavorFlagValuesRefused`.

### FINDING-2
- **Severity:** Important
- **Confidence:** 85
- **File:** internal/profile/profile.go (`FlavorContractVars`, `Validate`), internal/cli/add.go (`refuseContractVar`), internal/cli/edit.go
- **Category:** correctness
- **Source:** codex (also reported by: correctness-agent)
- **Round found:** 1 (and a follow-up from codex in round 3)
- **Resolution:** fixed (rounds 1 and 3)

**What is wrong:** A profile's own `--env`/`--env-literal` accepted `APROFILE_FLAVOR`, `APROFILE_ACTIVE_FLAVOR` and `APROFILE_FLAVOR_VARS`. Sync then placed them in the folder's `settings.json` env block or the wrapper exported them after the cleanup. Round 3 found that the refusal, then only in `Validate` at save time, came after `edit --primary` had already moved the primary flag off another profile.

**Why this matters:** FR-009 (the selection variable must never reach the harness; every nested wrapper would select a flavor or exit 2) and FR-012 (`APROFILE_ACTIVE_FLAVOR` would show a flavor that does not apply). A refused command must not change other profiles.

**How it was resolved:** `profile.Validate` refuses the three names for profile variables on load and save; `refuseContractVar` refuses them in the `add` and `edit` env loops before any write. Tests: `TestFlavorFlagValuesRefused`, `TestReservedProfileVarRefusedBeforeWrites`.

### FINDING-3
- **Severity:** Important
- **Confidence:** 80
- **File:** internal/cli/flavor.go (`flavorFormConfig`, `flavorFromValues`)
- **Category:** architecture
- **Source:** architecture-agent (also reported by: correctness-agent, codex)
- **Round found:** 1
- **Resolution:** fixed (round 1)

**What is wrong:** The TUI flavor edit validated the whole stored flavor like `flavor add`, while `flavor edit` checks only the changed settings. A stored model or yolo the definition no longer takes was pre-filled into a hidden field and made every save fail; a stored effort no longer listed was silently reset to "not set" by the select.

**Why this matters:** FR-022 requires the TUI to apply the same validation as the command line, and the spec's edge case (a `harnesses.d` override drops an option) is exactly this situation.

**How it was resolved:** When editing, settings the form hides keep their stored values, a stored effort no longer listed stays as a choice, and only changed settings go through `validateFlavorSettings`, as in `runFlavorEdit`. Test: `TestFlavorEditFormKeepsStoredSettings`.

### FINDING-4
- **Severity:** Important
- **Confidence:** 80
- **File:** internal/tui/forms.go (`RunFlavorForm`, `runFlavorFormLoop`, `newFlavorForm`)
- **Category:** correctness
- **Source:** codex (also raised unverified by coderabbit)
- **Round found:** 1
- **Resolution:** fixed (round 1)

**What is wrong:** The whole-flavor validation ran as the variables field's validator. huh runs a Text field's validator on Shift+Tab too, so with an invalid name or an empty flavor the user could not go back to fix the earlier field; aborting was the only way out.

**Why this matters:** A form that traps the user loses their input and blocks the US5 workflow.

**How it was resolved:** Validation runs on submit; a refused submit reopens the form with the values kept and the CLI's message on top, until the values pass or the user aborts. Test: `TestFlavorFormValidatesOnSubmit` (Shift+Tab works; reopened form shows the message; abort stops).

### FINDING-5
- **Severity:** Important
- **Confidence:** 80
- **File:** internal/wrapper/flavor_test.go (`TestFlavorNestedStartClears`)
- **Category:** test-quality
- **Source:** test-quality-agent
- **Round found:** 1
- **Resolution:** fixed (round 1)

**What is wrong:** SC-006 covers nested starts "with or without a flavor", but every nested start in the tests ran without `APROFILE_FLAVOR`.

**Why this matters:** A regression that applied the inner flavor before the cleanup, or kept the outer `APROFILE_FLAVOR_VARS`, would pass.

**How it was resolved:** The test now starts the inner profile with its own flavors (one without and one with variables) inside the outer flavored session and checks the outer variables are gone, `APROFILE_ACTIVE_FLAVOR` names the inner flavor and `APROFILE_FLAVOR_VARS` lists only the inner flavor's variables.

### FINDING-6
- **Severity:** Important
- **Confidence:** 80
- **File:** internal/cli/flavor.go (`validateFlavorSettings`), internal/wrapper/fit.go (`FlavorProblems`)
- **Category:** architecture
- **Source:** architecture-agent
- **Round found:** 1
- **Resolution:** fixed (round 1)

**What is wrong:** The definition-dependent flavor rules (model, effort and yolo options, effort values, taken variable names) were written twice: once for the CLI refusals and once for sync notes, doctor problems and the wrapper's omissions.

**Why this matters:** FR-014 needs both sides to cover exactly the same cases; a rule changed in one place would make the CLI accept what the wrapper silently drops, or the reverse.

**How it was resolved:** `wrapper.FlavorProblems` is the single rule set (with `NoOption` and `Why` for the messages); `validateFlavorSettings` maps the first problem to the contract message.

### FINDING-7
- **Severity:** Important at discovery; Minor after mitigation (see below)
- **Confidence:** 80
- **File:** internal/harness/builtin/codex.yaml (yolo), internal/wrapper/wrapper.go (`renderFlavor`)
- **Category:** production-readiness
- **Source:** production-readiness-agent
- **Round found:** 1
- **Resolution:** remaining (documented; needs a spec decision)

**What is wrong:** On a Codex profile or flavor with yolo on, the wrapper always adds `--dangerously-bypass-approvals-and-sandbox` unless the caller passes a yolo equivalent. A caller's `-a`/`--ask-for-approval` then makes Codex refuse to start (the flags conflict), and a caller's `--sandbox` choice has no effect while the bypass is on.

**Why this matters:** The error names a flag the user did not type, and a launcher passing a sandbox choice is overridden.

**How it was resolved:** The behavior follows the spec (yolo is added on every start; caller arguments pass through and the harness's own rules decide; the spec's way to run with prompts on a yolo profile is a `--no-yolo` flavor, US2). The flavors guide now says that a per-run approval policy cannot be combined with yolo on Codex and to use a `--no-yolo` flavor. Codex fails closed for `-a`. A code fix needs a new definition field (caller options that suppress yolo without meaning yolo), which changes the data model and the meaning of `yolo.equivalents`, so it is left for a spec decision. Reclassified Minor (ambiguous).

### FINDING-8
- **Severity:** Important
- **Confidence:** 85
- **File:** internal/wrapper/wrapper.go (`renderCapture`, `renderCleanup`), internal/wrapper/env.go (`Environ`, `flavorProtected`, `protectedFromFlavorVars`)
- **Category:** correctness
- **Source:** codex (rounds 1, 2 and 3, each time with a reproduction)
- **Round found:** 1
- **Resolution:** fixed (rounds 2 and 3)

**What is wrong:** The wrapper captures `env:` reference sources before the cleanup, so a nested profile's reference (for example `INNER_THEME=env:THEME`) read the value an outer flavor had set, although the cleanup then removed it. In round 3 Codex showed the same for the source of a nested profile's folder-carried key, which the cleanup protected (as it does for `APROFILE_SET_VARS`): an outer flavor's value became the nested profile's key.

**Why this matters:** SC-006 and constitution Principle V: a flavor never leaks into a nested start. For a key source it means using a credential the nested profile was never given.

**How it was resolved:** Round 2: a source named by the inherited `APROFILE_FLAVOR_VARS` is captured as empty (wrapper and `Environ`), so the nested start fails closed like a direct start. Round 3: the `APROFILE_FLAVOR_VARS` cleanup and capture exclusion use `flavorProtected`, the FR-009 list (PATH, HOME, config-folder variable, contract variables, `_aprofile_*`) without the folder-key sources; the `APROFILE_SET_VARS` cleanup keeps its spec 004 protections. Tests: `TestFlavorVarsNotCapturedByNestedReference`, `TestFlavorVarsClearFolderKeySource`. Note: restarting a flavor whose variable references its own name (`FOO=env:FOO`) inside its own session now fails closed, as SC-006 requires.

### FINDING-9
- **Severity:** Important
- **Confidence:** 80
- **File:** internal/cli/flavor.go (`formRoundTrips`, `keptFormEnv`, `parseFormEnv`, `mergeFormEnv`), internal/tui/forms.go (`KeptEnv` note)
- **Category:** correctness
- **Source:** codex (also: coderabbit unverified, re-review agents of rounds 1 and 2)
- **Round found:** 1
- **Resolution:** fixed (rounds 1 to 3)

**What is wrong:** The edit form showed each stored variable as a `NAME=value` line and reparsed every line on save. The text field rewrites tabs, carriage returns, escape characters, invalid UTF-8 and U+FFFD, and lines were trimmed, so an unrelated edit (for example the effort) silently changed or split stored values.

**Why this matters:** Silent data change on save; FR-022 parity with `flavor edit`, which changes only the given fields.

**How it was resolved:** Variables whose value would not survive the field (control characters, invalid UTF-8, U+FFFD, trailing whitespace) are kept as stored and listed in a note with the command that removes one; shown variables are merged per name in stored order; only leading whitespace of a line is trimmed, so new values keep trailing whitespace like `--env`. Tests: `TestFlavorEditFormKeepsUnshowableVariables`, `TestFlavorFormMatchesFlavorAdd`.

### FINDING-10
- **Severity:** Important
- **Confidence:** 80
- **File:** internal/cli/add.go (`refuseContractVar`), internal/cli/edit.go (`refuseFlavorVar`)
- **Category:** correctness
- **Source:** codex
- **Round found:** 3
- **Resolution:** fixed (round 3)

**What is wrong / why / how:** see FINDING-2 (the round 3 part): `edit --primary --env APROFILE_FLAVOR=x` cleared another profile's primary flag before the save refused the name. The refusal now comes first. Test: `TestReservedProfileVarRefusedBeforeWrites`.

### FINDING-11
- **Severity:** Important
- **Confidence:** 75
- **File:** internal/wrapper/wrapper.go, internal/wrapper/env.go
- **Category:** correctness
- **Source:** codex
- **Round found:** 3
- **Resolution:** fixed (round 3)

**What is wrong / why / how:** see FINDING-8 (the round 3 part): the folder-carried key source an outer flavor set was protected by the `APROFILE_FLAVOR_VARS` cleanup. Fixed with `flavorProtected`.

### Minor findings fixed

| # | Source | File | Issue | Round fixed |
|---|--------|------|-------|-------------|
| M-1 | codex | internal/wrapper/wrapper.go `renderFlavor` | The yolo scan treated an operand after `--` (for example `exec -- --yolo`) as the caller's yolo option and dropped the profile's | 1 |
| M-2 | codex, correctness | internal/cli/flavor.go `refuseFlavorFlagValues` | `--model ""`/`--effort ""` silently unset a field, bypassing FR-017's `--unset` rules | 1 |
| M-3 | security | internal/wrapper/wrapper.go `renderSelection` | The unknown-flavor message printed the caller's value with control characters (terminal escapes, forged lines); such a value is now described as `(a name with unprintable characters)` | 1 |
| M-4 | correctness | internal/cli/copy.go | A cross-harness copy onto an existing target overwrote the target's yolo without saying so; it now keeps the target's own, lists the source's yolo as dropped | 1 |
| M-5 | architecture | internal/launch/carrier.go `ExtraRef` | `wrapper.extraRef` duplicated `launch.extraRef`; one exported function now | 1 |
| M-6 | architecture, production | internal/launch/flavor.go, internal/doctor/doctor.go | The folder-override info suggested `flavor edit --unset-env` for a flavor's only setting (refused), reported variables already reported as problems, and did not say when the file is linked to the default setup | 1 |
| M-7 | architecture | env.go, fit.go, sync.go, ui.go, forms.go, edit.go | Inaccurate doc comments after the change | 1 |
| M-8 | architecture | specs/007-profile-flavors/contracts/cli.md | The contract gave `flavor add` the `flavor remove` hint the code (rightly) omits | 1 |
| M-9 | architecture, security | internal/cli/copy.go | `copy --json` did not say what carried yolo does on the target (`yolo_description` now published) | 1 |
| M-10 | production | internal/wrapper/wrapper.go `renderFlavorArms` | A flavor's failed reference did not name the flavor (`profile <id> flavor <name>: reference ...`) | 1 |
| M-11 | test-quality | internal/wrapper/flavor_test.go | `TestYoloMatrix` accepted a yolo option at a position other than the first when yolo should be off; no flavor-yolo plus caller-equivalent case | 1 |
| M-12 | test-quality | internal/wrapper/flavor_test.go | The `_aprofile_x` protection was seeded but never asserted | 1 |
| M-13 | codex, re-review | internal/cli/add.go `splitEnv` | A malformed `--env` echoed the raw input (or the part before `=`), which may be a pasted secret | 2, 3 |
| M-14 | codex | internal/cli/list_show.go | `show` did not say what yolo does when only a flavor turns it on (FR-001) | 2 |
| M-15 | codex | internal/harness/flavor.go | With a multi-word `yolo.args` and no `equivalents`, the `args[0]` fallback matched the option name whatever its value; `equivalents` is now required then | 2 |
| M-16 | re-review | internal/launch/report_test.go, internal/doctor/doctor_flavor_test.go | `Sole`, `Linked` and `leftOut` were only tested on hand-built values | 2 |
| M-17 | final re-review | internal/cli/add.go `refuseContractVar` | The early refusal lacked the contract's `profile <id>: ` prefix | after final review (message only) |
| M-18 | final re-review | internal/wrapper/env.go `protectedFromInherited`, fit.go `FlavorVarReason` | Doc comments still described the old shared protection rule | after final review (comments only) |
| M-19 | final re-review | internal/wrapper/flavor_test.go `TestFlavorVarsClearFolderKeySource` | The cleanup half of FINDING-8 was not guarded (the key check fails first at run time); the test now checks both cleanup case lines | after final review (test only) |

### Minor findings remaining

| # | Classification | File:line | Issue | Suggested fix |
|---|----------------|-----------|-------|---------------|
| R-1 | ambiguous | internal/harness/builtin/codex.yaml, internal/wrapper/wrapper.go `renderFlavor` | FINDING-7: Codex caller `-a`/`--sandbox` conflicts with wrapper-added yolo | Spec decision: a definition field for caller options that suppress yolo |
| R-2 | unambiguous | internal/cli/flavor.go `parseFlavorEnv`, `upsertFlavorEnv`; add.go and edit.go env loops | Third copy of the `--env`/`--env-literal` parse and validate rule; `upsertFlavorEnv` duplicates `upsertEnv` | One `parseEnvFlag(kv, literal)` and a slice-based `upsertEnv` |
| R-3 | unambiguous | internal/wrapper/fit.go `FlavorVarReason`, internal/harness/flavor.go `ManagedVarNames`, internal/wrapper/env.go `newModel` | The names a flavor may not use and the names the cleanup protects are built in three places (`HERDR_AGENT` hard-coded in the harness package) | Derive the refusal set and the protected lists from one helper in the wrapper package |
| R-4 | unambiguous | internal/wrapper/env.go `flavorArms` | Settings to drop are tracked with string keys (`"model:"`, `"env:"+name`) and yolo is re-checked separately | Return the accepted flavor and its problems from one function |
| R-5 | unambiguous | internal/cli/list_show.go `printYoloAndFlavors` | Recomputes `FlavorIssues` and parses their message text by prefix | Pass the computed issues; add a structured flavor field to `FitIssue` |
| R-6 | unambiguous | internal/cli/flavor.go `sortedFlavors`, profile.go `FlavorNames`, env.go `flavorArms`, launch/flavor.go | Flavors are sorted in five places although the store keeps them sorted | Treat sorted flavors as a profile invariant |
| R-7 | unambiguous | internal/profile/profile.go `Validate` | `"extra %w"` relies on every `validateExtraEnv` message starting with "env " | Give `validateExtraEnv` a label parameter |
| R-8 | unambiguous | internal/wrapper/wrapper.go `quoteArgs`, `quotePatterns` | Same function with different separators | One `quoteJoin(values, sep)` |
| R-9 | ambiguous | internal/profile/profile.go `validateFlavors` | One hand-edited flavor that breaks a definition-independent rule makes the whole profile unloadable, including `flavor remove`; existing pattern for other fields | Drop invalid flavors at load with a warning naming the fix, or name the file in the load error |
| R-10 | unambiguous | internal/wrapper/flavor_test.go `TestFlavorStartClaude` | The temporaries-leak loop cannot fail (temporaries are not exported unless inherited) | Seed the temporaries in the caller environment |
| R-11 | unambiguous | internal/wrapper/flavor_test.go `TestFlavorNoSelectionUnchanged`, tests/integration/flavor_test.go | SC-002 compares the new renderer with itself and covers claude and codex only | Assert the exact pre-feature argv for all four built-ins |
| R-12 | unambiguous | internal/cli/list_show_flavor_test.go | `sync` notes for flavor fit issues and `show`'s per-flavor issue lines are not asserted | Run `sync` and assert the note and the show line |
| R-13 | unambiguous | internal/cli/copy_flavor_test.go | Same-harness copy checks only the count; the cross-harness `flavors` check is a bare substring | `reflect.DeepEqual` on flavors; assert the exact dropped line |
| R-14 | unambiguous | internal/cli/flavor_test.go | The cobra `--yolo`/`--no-yolo` mutual-exclusion message and `flavor edit --no-yolo --unset yolo` are not asserted | Add the cases with their messages |
| R-15 | unambiguous | tests/integration/flavor_test.go | US4 AS1 (edit then start uses both) and AS3 (removed flavor fails as unknown after sync) are not tested end to end | Extend `TestFlavorQuickstartManage` |
| R-16 | unambiguous | internal/wrapper/environ_test.go | Environ/wrapper parity is not checked for a profile with flavors and yolo | Add a flavored profile to `TestEnvironMatchesRenderedWrapper` |
| R-17 | ambiguous | internal/cli/flavor.go `mergeFormEnv` | A variable the TUI keeps as stored cannot be removed in the TUI (the note names the CLI command) | A removal line syntax, or accept the CLI path |
| R-19 | unambiguous | internal/cli/flavor.go `parseFormEnv`, add.go `splitEnv` | Since the invalid name is no longer echoed (M-13), an error among several variable lines or `--env` flags does not say which one | Wrap with the line or flag position (`variables line 3: ...`) |
| R-20 | unambiguous | internal/profile/profile.go `Validate`, internal/wrapper/wrapper.go `renderLaunch` | A profile variable deliberately named `_aprofile_flavor` (or another `_aprofile_*` temporary) is set by the launch section and overrides the selection, so an explicit yolo-off flavor can be lost (codex, final run) | Refuse `_aprofile_` names for profile variables, as flavors already do |
| R-21 | ambiguous | internal/harness/flavor.go `YoloOption`, internal/wrapper/wrapper.go `renderFlavor` | `yolo.equivalents` match single arguments only; a flag/value pair (for example a `--permission-mode` value) cannot be declared (codex, final run). Built-in definitions are unaffected | Data-model extension: equivalents as argument sequences |
| R-22 | ambiguous (spec deviation) | internal/tui/forms.go `newProfileForm`, internal/tui/browse.go, internal/cli/ui.go `uiFlavors` | FR-022 asks for a flavors section in the TUI profile form; the implementation offers the yolo toggle in the form and flavor add, edit and remove through a separate flavors action (`f`) of the browse view, not from inside the profile form (codex, final run) | Evolve the spec to the browse-view action, or add an entry point from the profile form to the flavor menu |
| R-23 | unambiguous | internal/cli/flavor.go `loadForFlavor` | `flavor list` and `flavor remove` fail when the profile's harness definition is gone, although neither needs it (codex, final run) | Require the definition only in add, edit and the TUI form |

### Final re-review (after fix round 3)

The final re-review agent (on the exact round 3 diff), Codex and CodeRabbit found no Critical or Important issue. Findings: re-review agent 4 Minor (M-17 to M-19 applied as comment, message and test changes, R-19 remaining) and 1 Notable (NOTABLE-6); Codex 4 (R-20 to R-23, rated P2/P3 by Codex, classified Minor here because they need a deliberately misnamed variable, a hypothetical definition, a UX placement decision or a removed definition); CodeRabbit 0 verified, 1 unverified (refuted).

## Notable Observations

### NOTABLE-1
- **File:** internal/cli/list_show.go (profileJSON)
- **Category:** architecture
- **Source:** architecture-agent
- **Description:** `yolo` and `flavors` were added to `profileJSON`, which `list --json` shares, so `list --json` now also carries them; the contract only mentions `show --json`.
- **Rationale:** An undocumented additive schema change; document it or move the fields to `showJSON`.

### NOTABLE-2
- **File:** internal/harness/flavor.go (`YoloEquivalents`)
- **Category:** correctness
- **Source:** correctness-agent
- **Description:** A `harnesses.d` override that lists only an alias in `equivalents` loses `args[0]` from the scan, so a caller passing the exact flag the wrapper adds gets it twice.
- **Rationale:** Matches data-model.md; could always include `args[0]`.

### NOTABLE-3
- **File:** internal/cli/flavor.go (`flavorToValues`)
- **Category:** security
- **Source:** security-agent
- **Description:** The TUI flavor edit form shows stored literal values of flavor variables in clear text, the first surface that does (show, list, doctor and --json withhold them).
- **Rationale:** Explained by the editing use case; worth a conscious decision.

### NOTABLE-4
- **File:** internal/profile/profile.go
- **Category:** production-readiness
- **Source:** production-readiness-agent
- **Description:** A wrapper written before this feature ignores `APROFILE_FLAVOR` (silent plain start) until `sync`; an older aprofile binary drops `yolo` and `flavors` when it saves a profile.
- **Rationale:** Release note: run `aprofile sync` after upgrading, do not mix versions.

### NOTABLE-5
- **File:** internal/cli/flavor.go (`flavorFromValues`)
- **Category:** correctness
- **Source:** re-review agent (round 1)
- **Description:** A stored model or yolo the harness no longer takes is kept by the TUI edit (its field is hidden), so it can only be cleared with `flavor edit --unset`, which doctor names.
- **Rationale:** Matches FR-014 (clearing always works on the CLI) and FR-022 (same validation).

### NOTABLE-6
- **File:** specs/007-profile-flavors/spec.md (FR-009), docs/README.md
- **Category:** correctness
- **Source:** re-review agent (final)
- **Description:** FR-009 and the README say the `APROFILE_FLAVOR_VARS` cleanup has "the same protections as the existing `APROFILE_SET_VARS` cleanup"; after FINDING-8 it protects exactly the names FR-009 lists in parentheses, and no longer the `env:` source of a folder-carried key, which the `APROFILE_SET_VARS` cleanup keeps.
- **Rationale:** Wording gap only (contracts/env-and-wrapper.md is updated); a spec evolution can say it explicitly.

## Goal Alignment

Skipped: no pull request exists for the branch.

## Post-Fix Spec Coverage

The fix rounds removed code only inside functions they rewrote (the old field validator of the flavor form, the duplicated rule checks in `validateFlavorSettings`, `wrapper.extraRef`, the whole-text env shortcut). Every FR was re-checked after round 3:

| Requirement | Implementation after the fixes | Status |
|---|---|---|
| FR-001, FR-002 | profile.go `Yolo`; add.go/edit.go `--yolo`/`--no-yolo` with `refuseYoloValue`; list_show.go yolo lines | ✓ |
| FR-003, FR-004, FR-005, FR-006 | profile.go `Flavor`, `validateFlavors`, `FlavorContractVars`; fit.go `FlavorVarReason`, `FlavorProblems` | ✓ |
| FR-007, FR-008 | wrapper.go `renderSelection` (first section; exit 2) | ✓ |
| FR-009, FR-012, SC-006 | wrapper.go `renderCapture`, `renderCleanup`, `renderFlavorArms`; env.go `Environ`, `flavorProtected` | ✓ |
| FR-010, FR-011, FR-013 | flavor_model_arg/effort_arg/yolo in builtin YAML; env.go `flavorArm.args`; wrapper.go `renderFlavor` | ✓ |
| FR-014, FR-015 | fit.go `FlavorProblems`, `FlavorIssues`; flavor.go `validateFlavorSettings` | ✓ |
| FR-016 to FR-020 | flavor.go `runFlavorAdd`, `runFlavorEdit`, `removeFlavor`, `runFlavorList` | ✓ |
| FR-021 | list_show.go `printYoloAndFlavors`; launch/flavor.go `FlavorFolderOverrides`; doctor.go | ✓ |
| FR-022 | tui/forms.go `RunFlavorForm`; flavor.go `flavorFormConfig`, `flavorFromValues`; ui.go `uiFlavors` | ✓ |
| FR-023 | copy.go `applyCrossHarnessSettings`, `droppedCrossSettings` | ✓ |
| FR-024 | carrier.go `KindYolo` (wrapper carrier) | ✓ |
| FR-025, FR-026 | docs/guide/docs/user/flavors.md, reference/commands.md, docs/README.md; constitution 2.1.0 | ✓ |

All spec requirements verified after the fix loop.

## Test Suite Results

| Round | Test Command | Exit Code | Failures | Status |
|-------|-------------|-----------|----------|--------|
| baseline | nice make test | 0 | 0 | passed |
| 1 | nice go test -count=1 ./... | 0 | 0 | passed (840) |
| 2 | nice go test -count=1 ./... | 0 | 0 | passed (843) |
| 3 | nice go test -count=1 ./... | 0 | 0 | passed (845) |
| final | nice make test; go vet ./...; gofmt -l . | 0; 0; empty | 0 | passed (845 tests, 18 packages); vet clean; gofmt clean |

One expected test update per round followed an intended message change (unknown-flavor value with control characters, flavor reference label, `splitEnv` message); none were regressions.
