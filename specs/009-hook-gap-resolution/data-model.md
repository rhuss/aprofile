# Data Model: Default-Setup Hook Gap Resolution

**Date**: 2026-12-16 | **Feature**: 009-hook-gap-resolution

## Entities

### HookEntry (value type, not stored)

One entry of an event-groups hook location, the unit of detection.

| Field | Type | Rules |
|-------|------|-------|
| Event | string | Non-empty; the harness's event name (`PreToolUse`, ...). |
| Matcher | string | The matcher's string value; empty means no matcher (absent and empty-string are the same). |
| Command | string | Non-empty; one hook command exactly as the settings file holds it. |

Identity: the whole triple, compared by string equality. The default setup's repeated copies of one
triple are one entry. Entries are deduplicated per triple wherever they are collected (findings,
declines).

### Decline (stored)

A recorded decision in the profile definition that one default-setup hook entry is intentionally
absent from one profile. Stored under `declined_hooks` in the profile file, next to `hook_sets` and
`exclude_hook_sets`:

```yaml
declined_hooks:
  - event: PreToolUse
    matcher: Bash
    command: rtk proxy "$@"
```

| Field | Type | Rules |
|-------|------|-------|
| Event | string | Non-empty. |
| Matcher | string | Empty means no matcher; serialized only when non-empty. |
| Command | string | Non-empty. |

- Uniqueness: one decline per triple per profile (re-declining is a no-op that says so).
- Ordering: sorted by (event, matcher, command) on save, like `hook_sets`.
- Lifecycle: created by `hook-sets decline`; removed by `hook-sets undecline`; carried by `copy`
  within the same harness; dropped by a cross-harness `copy`.
- A decline silences only the gap finding (FR-006). It never blocks `sync` or set placement.

### Finding kinds (doctor, information severity)

Derived per profile, not stored:

| Kind | Condition |
|------|-----------|
| gap | A default-setup entry not covered by the profile's hook location or an applying set, and not declined. |
| stale | A decline whose triple the default setup no longer holds. |
| moot | A decline whose entry is covered (not merely seen through a linked hook file that `sync` will replace), or whose profile can no longer receive gap findings (share level no longer `content`, hook location gone or files-form). |

Scope: gap findings appear only for `content` profiles of harnesses with an event-groups hook
location; stale and moot findings appear for every profile that holds a decline, whatever its
current share level or hook form. All three kinds ride the existing `Finding` struct with additive
fields; none is ever a problem severity.

## Validation rules

- Coverage is computed against what the hook locations actually hold, never the managed-hooks
  record (FR-002).
- Matcher comparison is the decoded string value: empty and absent are equal.
- A declined entry that is also covered is legal (scenario: a set carries the entry later); it
  shows up as moot, not as an error.
- A decline matching both the stale and moot conditions reports once, as moot.
- The decline and undecline commands validate against the live default setup (decline) and the
  profile's stored declines (undecline); refusals change nothing and name what was searched.

## State transitions

```text
default setup gains entry E, profile P lacks E   ->  gap finding for (P, E)
hook-sets decline P E                            ->  decline recorded, gap silenced
default setup loses E                            ->  decline becomes stale (finding, undo fix)
P's coverage gains E (set attached, entry placed)->  decline becomes moot (finding, undo fix)
hook-sets undecline P E                          ->  decline removed; gap returns if still uncovered
P's share level changes away from content        ->  decline becomes moot
```
