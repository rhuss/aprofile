# CLI Contracts: Default-Setup Hook Gap Resolution

**Date**: 2026-12-16 | **Feature**: 009-hook-gap-resolution

## Commands

### `aprofile hook-sets decline <harness>/<name> --event <event> [--matcher <matcher>] --command <command>`

Records the decline of that default-setup hook entry for that profile.

| Aspect | Contract |
|--------|----------|
| Profile | Resolved like every `hook-sets` profile argument (`<harness>/<name>`). |
| `--event` | Required, non-empty. |
| `--matcher` | Optional; omit when the entry has no matcher. |
| `--command` | Required, non-empty; the command exactly as the default setup holds it. |
| Success | Saves the profile with the decline added (sorted, deduplicated); prints a confirmation naming profile and entry. |
| Refusal: unknown entry | The default setup holds no matching triple: exits non-zero, changes nothing, names the event/matcher/command searched. |
| Refusal: profile cannot receive findings | `none`/`all` profile, harness without a hook location, or files-form location: exits non-zero, changes nothing, says why. |
| Refusal: already declined | Idempotent no-op: exits zero, says the decline already stands. |

### `aprofile hook-sets undecline <harness>/<name> --event <event> [--matcher <matcher>] --command <command>`

Removes that recorded decline. Same profile resolution and flags.

| Aspect | Contract |
|--------|----------|
| Success | Saves the profile without the decline; prints a confirmation. |
| Refusal: no such decline | Exits non-zero, changes nothing, names the entry searched and the profile's remaining declines. |
| Works regardless | Never blocked by the profile's share level or hook form: it is the cleanup path for stranded declines. |

### `doctor` (extended)

New information findings, one per profile and entry, wording (exact strings are a task-level
concern, shapes are not):

- gap: names profile, event, matcher (when present), command; fix line is the full `hook-sets
  decline` invocation with values shell-quoted, plus the accept description.
- stale/moot: names profile and the declined entry; fix line is the full `hook-sets undecline`
  invocation.
- Never problem severity. Gap findings never appear for `none`/`all` profiles, harnesses without
  hook locations, or files-form locations; stale and moot findings appear for every profile that
  holds a decline, including one a level change or hook-form change stranded (FR-009, US3
  scenario 4). The exception is a `content` profile whose hook location lies behind a leaking link:
  only the link is reported (spec 010 FR-003). Entries seen only through a linked hook file that
  `sync` will replace make no decline moot.

## JSON schemas (additive)

### `doctor --json` finding object

```json
{
  "profile": "claude/work",
  "severity": "info",
  "message": "...",
  "fix": "...",
  "hook_gap": {
    "kind": "gap | stale | moot",
    "event": "PreToolUse",
    "matcher": "Bash",
    "command": "rtk proxy \"$@\""
  }
}
```

`hook_gap` is present only on the three new finding kinds; `matcher` is omitted when empty. All
other findings are unchanged.

### `show --json` (and `list --json`, which shares `profileJSON`)

```json
{
  "declined_hooks": [
    {"event": "PreToolUse", "matcher": "Bash", "command": "rtk proxy \"$@\""}
  ]
}
```

Additive field on the profile object; omitted when empty. `matcher` is omitted when empty.

### `copy` report JSON

```json
{
  "declined_hooks_carried": ["PreToolUse|Bash|rtk proxy \"$@\""],
  "declined_hooks_left_out": []
}
```

Present only when a cross-harness copy drops declines; `declined_hooks_carried` present only when a
same-harness copy carries any. The entry encoding in the report is `event|matcher|command`.

## Fix-line quoting

Doctor quotes every value with the same helper the commands' flag parsing accepts: single quotes
around values with spaces or shell metacharacters, `--matcher` omitted when the matcher is empty.
Pasting a fix line into a fresh shell runs the command it names (SC-003).
