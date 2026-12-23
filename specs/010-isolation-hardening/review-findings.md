# Deep Review Findings

**Date:** 2026-12-22
**Branch:** `010-isolation-hardening`
**Rounds:** 3
**Gate Outcome:** PASS
**Invocation:** ship pipeline, stage 7 (review-code), ask=never, `--no-external`
**Spec compliance (stage 1):** see [REVIEW-CODE.md](REVIEW-CODE.md)

## Summary

| Severity | Found | Resolved | Open |
|----------|-------|-------|-----------|
| Critical | 0 | 0 | 0 |
| Important | 14 | 14 | 0 |
| Minor | 21 | 16 | 5 |
| Notable | 2 | - | 2 |
| **Total** | **37** | **30** | **7** |

**Agents completed:** correctness (two parts), architecture, security, production readiness, test quality, plus two re-review passes over the fixes
**Agents skipped:** goal alignment (no PR)
**External tools:** none (`--no-external`)

"On main" means that the problem existed before this branch.

## Important findings (all fixed)

### FINDING-1: a replacement deletes what was written during its backup
- **File:** internal/layer/apply.go. **Source:** correctness A. **On main:** yes. **Fixed:** round 1
- **What:** a confirmed `replace-with-link` copied the entry to the backup and then deleted the live one. Files a running session wrote in between were in neither. Reproduced with `sync --relink --yes`: 1667 of 1721 files lost.
- **Fix:** the state is taken before the backup, the entry is renamed aside and compared, and it is put back when it differs. Pinned by `TestApplyKeepsWhatWasWrittenDuringBackup`. The reproduction now loses 0 files.

### FINDING-2: a pull with `--replace` ignores the order of a list
- **File:** internal/layer/settings.go. **Source:** correctness B. **On main:** hidden by the constant `removed: env`. **Fixed:** round 1
- **What:** the pull said "nothing to change" while `show` and `doctor` kept reporting a difference (FR-015).
- **Fix:** such a list counts as changed. Pinned by `TestSettingsPullReplaceListOrder`.

### FINDING-3: an extra variable at a feature location is not hidden
- **File:** internal/launch/edit.go. **Source:** correctness B. **On main:** same symptom. **Fixed:** round 1
- **What:** with the feature off, `--env OTEL_EXPORTER_OTLP_ENDPOINT=...` made every pull list a change, back up and rewrite (FR-012, FR-013, SC-004).
- **Fix:** feature entries are told apart by what the plan places (`Result.FeaturePlaced`), not by location. Pinned by `TestSettingsPullExtraVariableAtFeatureLocation`.

### FINDING-4: a merge writes `null` over an empty list
- **File:** internal/layer/settings.go. **Source:** correctness B. **On main:** yes. **Fixed:** round 1
- **Fix:** the copied list is never nil. Pinned by `TestSettingsPullEmptyListAndNullEnv`.

### FINDING-5: the pull empties a hand-written endpoint without a note
- **File:** internal/cli/settings.go. **Source:** correctness B. **Introduced here.** **Fixed:** round 1
- **What:** the placement after a pull dropped its notes, and the next `sync` had nothing left to say.
- **Fix:** the notes are printed and added to `--json`. Pinned by `TestSettingsPullEndpointNote`.

### FINDING-6: a pulled gateway key goes to the default endpoint without a note
- **File:** internal/launch/edit.go, internal/cli/settings.go. **Source:** security. **Introduced here.** **Fixed:** round 1 (warning)
- **What:** the placed empty entry hides the default setup's endpoint, but its key command is pulled.
- **Fix:** a note before the confirmation, also with `--dry-run` and `--json`. Pinned by `TestSettingsPullGatewayKeyWithoutEndpoint`.

### FINDING-7: a file entry beats an endpoint only the wrapper carries
- **File:** internal/launch/plan.go. **Source:** security. **On main:** yes. **Fixed:** round 1 (warning only)
- **What:** with `--env ANTHROPIC_BASE_URL=env:X`, a copied or hand-written endpoint in the file wins, also for the wrapper, and `sync` said nothing.
- **Fix:** `sync` and `login` print a note. The entry itself stays, because the spec does not allow removing it. Pinned by `TestEndpointInFileBeatsWrapperOnlyEndpoint`.

### FINDING-8: the hook record survives share level `all`
- **File:** internal/hooksets/place.go. **Source:** correctness A. **Introduced here.** **Fixed:** round 1
- **What:** with a hook location below a directory the level links, the way back to `content` took the hooks for removed by hand. Needs a user definition.
- **Fix:** the record is kept only below a leaking link. Pinned by `TestHooksBelowIntendedLinkRoundTrip`.

### FINDING-9: a repair keeps stale launch entries
- **File:** internal/sync/sync.go, internal/launch/edit.go. **Source:** correctness A. **Introduced here.** **Fixed:** round 1
- **What:** disabling a feature later restored an old value, or deleted the user's value from the fresh copy (FR-004). Needs a user definition.
- **Fix:** `launch.ForgetRepaired` before the repair, the same in the dry run. Pinned by `TestSyncRepairForgetsLaunchRecord`.

### FINDING-10 to FINDING-13: guards without a test
- **Source:** test quality (surviving mutants). **Introduced here.** **Fixed:** round 1
- The config dir root of the import copiers (`TestApplyConfigRefusesLinkedParent`), the repair of nested links (`TestPlanNestedLinksFix`), the report of a private directory that stays open (`TestTightenPrivateDirsFailureIsProblem`), and private directories created by `edit --group` and by a `sync` that recreates a store (`TestPrivateDirsCreatedByJoinAndStoreRecreation`).

### FINDING-14: a file changed during its backup is overwritten
- **File:** internal/layer/apply.go. **Source:** re-review 1. **On main:** yes. **Fixed:** round 2
- **What:** FINDING-1 for steps that carry the new content, such as `settings.json`.
- **Fix:** the state is compared before the write. Pinned by `TestApplyKeepsFileWrittenDuringBackup`.

## Minor findings, resolved

| # | Finding | Source | Resolution |
|---|---|---|---|
| 15 | `--replace` no longer repaired an `env` that is not an object | correctness B, production | repairs it again; other pulls name that way out |
| 16 | `"env": null` in the default setup was a difference forever | correctness B | counts as no `env` |
| 17 | `hook-sets reapply` reverted what the harness wrote at the prompt | correctness A | plans again, stops on a change |
| 18 | a private directory linked to the default setup was replaced by plain `sync` for a `home` member | correctness A | leaks like any other, needs `--fix-links` |
| 19 | the pull did not notice an edited profile or a changed `rules/` at the prompt | production | both stop the pull |
| 20 | the dry run listed a repair that an unreadable hook record stops | production | same outcome in both, with the fix in the text |
| 21 | a guarded write without a root wrote unguarded | architecture | an error now |
| 22 | paths of the private directories built in two places | architecture | one source |
| 23 | `show --json` lists launch settings below a link one by one | architecture | kept on purpose (FR-018a), described in contracts/cli.md |
| 24 | no test for a directory that only the hook location names | test quality | test added; for launch and feature locations the loader wants a rule |
| 25 | `TestLinkedParentEveryCommand` ignored exit status and output | test quality | both checked per command |
| 26 | a share level change with a leftover copy was not saved | re-review 1 | finished and saved, with a warning |
| 27 | wrong path in an error when a concurrent sync restored the entry | re-review 1 | corrected |
| 28 | `hook-sets reapply` lost an edit made after its backup | re-review 2 | files compared before and after the backup |
| 29 | the pull took its own write for a foreign change of the directory | re-review 2 | accepted as its own |
| 30 | the preview of a share level change failed on a leftover in its scratch dir | re-review 2 | ignored there |

## Remaining Findings (5 Minor)

- **31 (architecture):** `HistoryMode` is built in several places, and the launch code decides without the group store. The results differ only for a user definition that turns a history directory into plain state. One constructor would settle it.
- **32 (architecture):** the repair note for a single leaking entry says that earlier data "stays in the default setup", which is wrong for a link to another place. An existing test pins the text, and no requirement of this spec asks for the change. The other texts of this finding are corrected.
- **33 (test quality):** the exceptions for intended links have no test in import, `carrySettings`, the pull note and `leakingDir`.
- **34 (test quality):** some reporting conditions can be removed without a failing test: missing history entries and the hook key in `show`, the history permission check in `doctor`, the flavor override check. The key command case got a test.
- **35 (re-review):** an interrupted `hook-sets reapply` can leave a temp file in a hook directory, which `sync` neither restores nor removes. A backup exists.

Related, not counted: when Pi's `agent/extensions` itself is the link, `sync` unlinks it but reports the recorded hook as removed by hand; `aprofile hook-sets reapply` places it. Main does the same.

## Notable Observations

Both are in `brainstorm/idea-inbox.md`: the repair preview as one type, and a test hook for late link checks.

## Post-Fix Spec Coverage

The fixes replaced code but removed no requirement. All functional requirements of the table in REVIEW-CODE.md still have their implementation.

## Test Suite Results

| Round | Command | Failures | Status |
|-------|---------|----------|--------|
| 1 | affected packages and selected integration tests (machine overloaded) | 0 | passed |
| 2 | `make fmt-check vet`, `GOOS=linux go build ./...`, `go test -p 2 -parallel 2 -count=1 ./...` | 0 | passed |
| 3 | the same | 0 | passed |

After round 1 the property test of the correctness review passed 750 seeds, among them the two variants that had failed.
`TestHistoryGroupJoinTwoThousandFilesUnderFiveSeconds` failed for two reviewers while the machine was overloaded, on main as well. It passed in both final runs.
Existing assertions are unchanged. Two unit tests of the pull view pass a plan instead of a record, `TestSettingsBelowLeakingLink` calls `ForgetRepaired` before its real run, as `sync` does (FR-004), and `TestLinkedParentEveryCommand` got stricter.
