# Data Model: Isolation Hardening

No stored format changes. The launch record, the hook record and profile files keep their versions.

## Linked parent (`layer.LinkedParent`)

| Field | Meaning |
|---|---|
| `Rel` | Slash-separated path of the link, relative to the config dir |
| `Target` | What the link points at, as stored |

**Found by**: for every path a classification rule, the hook location, the MCP location, `folder_launch`, a
config patch or a feature names (for a glob rule, its directory part), the first symbolic link strictly
above the path.

**Leaking or intended**:

| The link itself is | Result |
|---|---|
| not classified (a container such as `config/opencode`) | leaking |
| credentials, state, owned or mixed | leaking, one report for both roles |
| a history entry of a group member, or history is skipped | intended |
| content, settings, plugin store or hook location | intended: its own rule links or unlinks it |

Nothing is planned below an intended link, also when the same plan creates it. When the plan itself removes
that link, the entries below it are planned as missing in the same run.

**States**: `leaking` -> (`sync --fix-links`) -> `repaired` (real directory, entries planned as missing) ->
(same run) -> prepared.

## Endpoint entry

A desired `env` entry with an empty value for the definition's `endpoint_var`. Wanted when the folder can
carry `env` entries and no setting of the profile has that variable. Recorded like every placed entry,
without an original.

## Pull view

| Document | Content |
|---|---|
| Profile view | Profile file without placed entries, feature originals restored; an `env` object this empties is dropped when the default view has none |
| Default view | Default setup's file without the locations of non-feature placed entries; an `env` object this empties is dropped |
| Written file | Result of the merge or replace on the views, plus the non-feature placed entries with their current values |

## Private directory

`<data>/profiles`, `<data>/groups`, `<data>/set-aside`.

| Found | `sync` | Reported as |
|---|---|---|
| missing | nothing | nothing |
| no group/other bits | nothing | nothing |
| group/other bits set | clears them, keeps all others, checks the result | change, or problem if still open |
| a symbolic link | nothing | note |
