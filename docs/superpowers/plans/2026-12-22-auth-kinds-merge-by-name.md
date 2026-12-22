# harnesses.d auth_kinds merge-by-name Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A harnesses.d override can change a single built-in auth kind by `name` without copying the whole `auth_kinds` list.

**Architecture:** `mergeMapping` in `internal/harness/override.go` gets a second list exception next to `classification`: `auth_kinds` sequences merge by `name`, and a matching entry merges field by field through `mergeMapping`. Validation and carrier logic stay unchanged.

**Tech Stack:** Go, gopkg.in/yaml.v3 nodes.

**Spec:** `docs/superpowers/specs/2026-12-22-auth-kinds-merge-by-name-design.md`

## Global Constraints

- No new profile field, CLI flag or carrier reason.
- No harness-name branching in code (Principle I): the exception is keyed on the field name `auth_kinds`.
- `auth_kinds: null` still removes the whole list; other list fields still replace whole.

## Review Focus

- Override entry with the same name twice in one file: the second merges over the first result (sequential application); covered by `TestAuthKindsOverrideDupName`.
- Override when the built-in has no `auth_kinds` (new-harness-style field on a built-in without kinds): the override list is set as is; handled by the existing `default` branch (bv nil); no new test.
- `auth_kinds` given as a mapping instead of a list: falls through to replace, validation reports it; existing behavior, no new test.
- Entry without `name`: appended, validation fails the harness (test 4).
- `harness show` origin for `auth_kinds` stays the override file (existing `overridden` path; assert in test 1).

---

### Task 1: merge auth_kinds by name

**Files:**
- Modify: `internal/harness/override.go` (`mergeMapping`, new `mergeAuthKindsByName`)
- Test: `internal/harness/override_authkinds_test.go` (new)
- Test: `internal/launch/carrier_test.go` (end-to-end case)
- Docs: `docs/README.md:166`, `specs/004-corgi-integration/contracts/harness-definition.md` (override rules)

**Interfaces:**
- Produces: `func mergeAuthKindsByName(base, override *yaml.Node)` (unexported).

- [ ] **Step 1: Write failing tests** in `override_authkinds_test.go` using `harness.Load(dir)` with a `claude.yaml` override:
  - `TestAuthKindsOverrideMergesByName`: override `{name: api-key, folder_key: false}`, `{name: auth-token, folder_key: false}`; assert names in order `[api-key auth-token oauth-token oauth-login]`, api-key `Vars == {ANTHROPIC_API_KEY: ref}`, `FolderKey == false`, `FolderKeyFor("api-key") == false`, oauth-token unchanged, `Source["auth_kinds"] == file`, no load errors.
  - `TestAuthKindsOverrideAppendsNewName`: `{name: bedrock, vars: {AWS_BEARER_TOKEN_BEDROCK: ref}}` becomes the 5th kind.
  - `TestAuthKindsOverrideNullField`: `{name: api-key, folder_key: null}` gives `FolderKey == false`, vars kept.
  - `TestAuthKindsOverrideDupName`: two entries for api-key (`folder_key: false`, then `vars: {X_KEY: ref}`): result has vars `{X_KEY: ref}` and `FolderKey == false`.
  - `TestAuthKindsOverrideMissingName`: `{vars: {X: ref}}` makes `set.Get("claude")` fail and `set.Errors()` name field `auth_kinds`.
  - In `carrier_test.go`, `TestDecideAuthKindsOverride`: load claude with the two-entry override, `claudeProfile(t)`, expect key `CarrierWrapper` / `ReasonAuthKind`.
- [ ] **Step 2: Run** `go test ./internal/harness/ ./internal/launch/ -run 'AuthKindsOverride'`; expect FAIL (whole list replaced, vars lost / validation passes with 2 kinds).
- [ ] **Step 3: Implement** a case in `mergeMapping`: `k.Value == "auth_kinds" && bv` and `v` both sequences → `mergeAuthKindsByName(bv, v)`. For each override entry: name from `findMapValue(entry, "name")`; empty name or non-mapping → append; matching base entry → `mergeMapping(baseEntry, entry)`; else append. Update the comments of `mergeMapping` and the file header.
- [ ] **Step 4: Run** `go test ./...`; expect PASS. Then `make lint` if present (else `go vet ./...`).
- [ ] **Step 5: Docs:** add `auth_kinds` to the exception sentence in `docs/README.md:166` and the contract's override rules.
- [ ] **Step 6: Commit** on branch `feat/auth-kinds-merge`: `feat(harness): merge auth_kinds overrides by name`.
