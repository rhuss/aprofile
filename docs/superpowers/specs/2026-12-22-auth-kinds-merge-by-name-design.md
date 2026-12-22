# harnesses.d: merge `auth_kinds` by name

## Why

In an OpenShell sandbox, a Claude `api-key` profile must pass its key as `ANTHROPIC_API_KEY` (wrapper carrier), not as `apiKeyHelper` (folder carrier). Claude Code sends the helper's output in both `x-api-key` and `Authorization: Bearer`, and the OpenShell proxy refuses the second copy with `credential_placement_mismatch` (403), so the session looks hung (upstream: ai-openshell/openshell#6795).

The sandbox override in `harnesses.d/claude.yaml` sets `folder_key: false` for `api-key` and `auth-token`. Because lists replace the built-in whole, it has to copy all four auth kinds, and that copy goes stale silently when the built-in changes.

## Goal

A harnesses.d override can change one auth kind without copying the list:

```yaml
name: claude
auth_kinds:
  - {name: api-key, folder_key: false}
  - {name: auth-token, folder_key: false}
```

The key then goes to the wrapper with the existing reason `auth-kind` ("auth kind api-key cannot be carried by the folder"). `folder_launch.key_command` stays, so sync still removes an `apiKeyHelper` written by an earlier sync.

## Non-goals

- No new profile field, CLI flag or carrier reason.
- No per-entry origin marking in `aprofile harness show`: `auth_kinds` is marked as coming from the override file, as today.
- Removing a built-in auth kind through an override (my call: an unused kind is harmless, and a removal marker can come later if needed). Before this change, replacing the whole list could drop a kind; that is no longer possible.

## Approaches

- **A. Profile field `key_carrier: wrapper`** with a new reason. Explicit, but a new concept, and every sandbox profile has to set it.
- **B. Merge `auth_kinds` by `name` in overrides** (chosen). No new concept, and it fixes the staleness problem for any auth-kind tweak. It adds a second exception to "lists replace", next to `classification`.
- **C. Ignore `folder_key` without `key_command`.** Smallest, but weakens validation and reports the misleading reason `no-support`.

Roland picked B: the condition belongs to the machine, which is what harnesses.d is for.

## Merge rules

When both the built-in and the override have an `auth_kinds` sequence:

- An override entry whose `name` matches a built-in entry merges into it field by field, with the same rules as any mapping (maps merge by key, scalars and lists replace, explicit null removes the field). `{name: api-key, folder_key: false}` keeps `vars`.
- An override entry with a new `name` is appended.
- An override entry without `name` is appended unchanged, so validation reports it (same as `classification`).
- Validation runs on the merged result as before (for example `folder_key: true` still needs `key_command`).
- `auth_kinds: null` still removes the whole list.

## Tests first

1. Partial entry `{name: api-key, folder_key: false}` on the built-in claude definition: merged kind keeps `vars: {ANTHROPIC_API_KEY: ref}`, `folder_key` is false, the other three kinds are unchanged and in their original order.
2. New name is appended after the built-in kinds.
3. A field set to null inside a matching entry is removed from that entry.
4. Entry without `name`: the harness fails to load with an `auth_kinds` error.
5. End to end: with the two-entry override above, `launch.Decide` for a claude `api-key` profile gives the key `CarrierWrapper` with `ReasonAuthKind`.
6. Regression: `classification` merge and the other list fields (still replace whole) behave as before.

## Docs

Update the override paragraph in `docs/README.md` (line 166) and the harness-definition contract to name `auth_kinds` as the second by-key list. The work-sandbox override shrinks to the two entries above (done by the sandbox session after release).

## Left to the builder

Whether to generalize `mergeRulesByEntry` into one by-key list merge with a per-field strategy (replace the entry vs. merge fields), or to add a separate function.
