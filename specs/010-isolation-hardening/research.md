# Research: Isolation Hardening

All checks ran on 2026-12-22 on macOS with temporary homes, dummy credentials and local listeners.

## R1. Does an empty endpoint entry stop an exported endpoint?

- **Decision**: Place `"ANTHROPIC_BASE_URL": ""` in the folder's `env` block.
- **Evidence**: Claude Code 2.1.355, started with `claude -p hi`, `CLAUDE_CONFIG_DIR` set to a scratch
  folder and `ANTHROPIC_BASE_URL` exported to a local listener:

  | Credential | Folder entry | Requests at the listener |
  |---|---|---|
  | dummy `ANTHROPIC_API_KEY` | none | 8, `POST /v1/messages` with an auth header |
  | dummy `CLAUDE_CODE_OAUTH_TOKEN` | none | 3, `POST /v1/messages` with an auth header |
  | dummy `ANTHROPIC_API_KEY` | empty | 0, the default API rejected the key |
  | dummy `CLAUDE_CODE_OAUTH_TOKEN` | empty | 0, the default API rejected the token |

- **Real login (FR-011), passed on 2026-12-22**: Roland ran `claude -p "say hi"` (Claude Code 2.1.355)
  with a `claude.ai` login in a throwaway `content` profile and `ANTHROPIC_BASE_URL` exported to a local
  listener. Claude answered normally, the login kept working, and Claude sent no request to the listener.
  The listener saw one `GET /` without a login header, sent by Corgi, which contacts new local servers. A
  first run showed two unidentified 200 responses; that listener named no sender, so the check was
  repeated with one that does.
- **Alternatives considered**: `ANTHROPIC_BASE_URL` in `auth_clears`: an exec hook could then no longer
  supply the endpoint (`reservedWrapperVar`), and an override with its own `auth_clears` would lose the
  protection. The provider's default URL as the value: needs a new definition field.

## R2. What do tools inside a session see?

- **Finding**: a `SessionStart` hook sees the variable set to an empty string, whether or not it was
  exported. The Anthropic Python SDK 2.24.0 then builds a client with an empty base URL; the TypeScript
  SDK falls back to `https://api.anthropic.com`.
- **Decision**: accept and document. Roland confirmed the empty entry on 2026-12-22, after this side
  effect was known. Workaround:
  `aprofile edit <id> --endpoint https://api.anthropic.com`.

## R3. Which code writes below a config dir?

- **Finding**: these paths check only the last component today: `layer` planner and `Apply`,
  `hooksets.PlanHooks`, `history.PlanJoin`/`PlanLeave`/`PlanDetach`, `cli` `convertServers`,
  `carryOwnedLayer`, `carrySettings`, `carrySkills`, `settings pull`, `importer.applyConfig`, and the
  `write-config` exec hook. These already check every component: `layer.loadPatchDoc`,
  `launch.readFileDoc`; `walkWithTemps` never descends into a link.
- **Decision**: one helper in `layer` (every affected package already imports it, or can without a
  cycle), used at three levels: planning, command entry (refusal), and immediately before writing.
- **Alternatives considered**: `os.Root` (Go 1.24+), which refuses escapes in the kernel-facing calls. It
  would also refuse links the profile has on purpose, and every write path would have to change.

## R4. How does a pull ignore placed entries and still update feature originals?

- **Decision**: compare "the profile as the user wrote it" with the default setup.
  `launch.WithoutPlacements` already computes that view: placed entries removed, recorded originals
  restored. The default setup's document loses the non-feature placed locations, because its values there
  can never apply.
- **Rationale**: feature entries need no special case. Their original, or its absence, is in the view and is
  compared by the normal merge or replace rules (FR-014). After the write the original is taken from the
  written file for every feature entry in it. `RefreshOriginals` compared the file before and after and missed
  a default that equals the feature's value (found in plan review, reproduced).
- **Alternatives considered**: `layer.dropPlaced`, as `show` and `doctor` use it. It ignores feature
  originals.

## R5. How are recorded hooks placed again after a repair?

- **Decision**: `PlanHooks` gets the repaired directories and drops recorded entries below them before it
  plans, so sets that still apply place their entries as new ones. Entries of detached sets disappear from
  the record, because the files are no longer in the profile.
- **Alternatives considered**: treating every recorded but missing entry as new. That would undo spec 002
  FR-028, which respects a removal by hand.

## R6. Directory modes

- **Finding**: `managed-launch/` and `backups/` are already 0700. `profiles/`, `groups/` and `set-aside/`
  come from `MkdirAll(0755)` calls several levels below them.
- **Decision**: create the three parents with 0700 before the first write below them, and let `sync` clear
  the group and other bits of existing ones. Compare the mode afterwards.
- **Alternatives considered**: 0700 for every created directory: more changes, and no more protection.

## R7. Validation of the implementation

On 2026-12-22, macOS, temporary homes only:

- `make check` passes; `GOOS=linux go build ./...` and `GOOS=linux go vet ./...` pass.
- Quickstart "By hand", run with a freshly built binary and `env -i HOME=<temp>`:
  - Linked parent: `sync`, `sync --relink --yes`, `doctor`, `show` and `login` left the listing with checksums
    of the default setup identical. `sync` and `doctor` reported the link once, `show` marked it, `login`
    refused. `sync --fix-links` prepared the entries, the next `sync` reported 0 changes.
  - Endpoint: the profile's `settings.json` holds an empty `ANTHROPIC_BASE_URL`.
  - Pull: `settings pull --replace --yes` reported nothing to change in both runs and made no backup.
  - Modes: 0755 became 0700 for all three directories with one line each; the second `sync` reported 0 changes.
- Not done: the real-login check of FR-011 (R1). It stays a manual step before release (T033).
