# Brainstorm: Isolation Hardening

**Date:** 2026-12-22
**Status:** active

Seeded from the idea inbox: `neutralize-anthropic-base-url`, `intermediate-symlink-checks`, `history-store-permissions`, `settings-pull-ignore-placed-entries`. Related: [006 Neutralize provider switches](006-neutralize-provider-switches.md) and spec 005, spec 002 (`--fix-links`, `settings pull`), spec 003 (group stores), spec 006 (feature entries).

Roland confirmed the recommended answers on 2026-12-22 (see Decisions). Items still marked *(proposal)* are the author's call.

## Problem Framing

Four small gaps let something cross a profile boundary, or make a boundary check useless. All were checked against `main` at 77ef0db on 2026-12-22, with aprofile built from source in a temporary `HOME`.

**1. An exported `ANTHROPIC_BASE_URL` receives a login profile's token.** The variable is in Claude's `launch_clear`, so wrappers clear it. The folder neutralizes only the auth-clearing list (`UnsetAuthVars()` in `desiredState`, `internal/launch/plan.go`), which does not contain it. Measured with Claude Code 2.1.355, a dummy `CLAUDE_CODE_OAUTH_TOKEN`, a local listener and only `CLAUDE_CONFIG_DIR` pointing at the folder:

| `settings.json` `env` | Exported base URL | Result |
|---|---|---|
| no entry | listener | `POST /v1/messages` with the auth header reached the listener |
| `"ANTHROPIC_BASE_URL": ""` | listener | no request reached the listener; the default API answered |

The same held for `ANTHROPIC_API_KEY`. An empty entry therefore works, as it does for the provider switches. Not tested: a real interactive login (Keychain or `.credentials.json`).

**2. `sync` writes into the default setup through a linked parent directory.** The planner, `doctor` and the hook placement look only at the last path component (`inspect` in `internal/layer/plan.go`). `config_patches` and launch entries already check every component (`loadPatchDoc`, `readFileDoc`). With `config/opencode` (OpenCode) or `agent` (Pi) linked by hand to the default setup:

- plain `sync` creates files there (`tui.jsonc`, `cli.json`, `agent/settings.json`, `agent/logs/`);
- plain `sync` replaces an empty default `skills/` directory with a link to itself;
- `sync --relink --yes` does the same to a non-empty `skills/`. The content survives only in aprofile's backup;
- `sync --fix-links` does not repair the link, and `doctor` calls it an "unclassified entry" to classify.

This breaks Constitution II ("never modified by `sync`"). It is more serious than the inbox entry suggests.

**3. Group stores and set-aside directories are 0755.** They collect transcripts of several profiles. The harness decides the modes below them, and Claude Code creates some session directories as 0755. On a machine whose home directory is traversable, other local users can list and possibly read them. Profile config dirs have the same mode. The review calls this a constitution-level choice, but the constitution says nothing about modes.

**4. `settings pull` never reaches "nothing to change".** `--replace` lists `removed: env` on every run for a Claude `content` profile, then backs up, rewrites and places the same entries again. The plain merge has the same fault: with a profile model and a different `env.ANTHROPIC_MODEL` in the default setup it reports `changed: env.ANTHROPIC_MODEL` forever. `show` and `doctor` already ignore placed entries (`TreatmentsWithPlaced`, `dropPlaced`), so they disagree with the pull.

**Success:** a folder launch of a login profile talks only to the endpoint the profile was set up for, no aprofile command writes below a linked directory of a profile, and a second `settings pull` does nothing.

**Anti-goals:**

- Blanking an endpoint the profile supplies itself.
- Writing into a linked default setup, or following a link in order to repair it.
- Go code that names a harness or `ANTHROPIC_BASE_URL` (Constitution I).

## Approaches Considered

### Endpoint variable

- **A: Neutralize the definition's `endpoint_var` with the auth-clearing list (chosen, proposal).** One change in `desiredState`, driven by a field every definition already has. The existing "supplied names" rule keeps endpoints set with `--endpoint`, `--env` or an exec hook.
- **B: Add `ANTHROPIC_BASE_URL` to Claude's `auth_clears`.** One line of data, but `reservedWrapperVar` would then reject an exec hook that supplies the endpoint, and an override that lists its own `auth_clears` would lose the protection.
- **C: Neutralize all of `launch_clear`.** Also blanks model variables. An inherited model is an annoyance, not a credential leak, and the effect of empty model variables is unverified.

### Linked parent directories

- **A: Skip, report, and repair on request (chosen).** Nothing below a linked parent is planned. The link is reported once as a leaking link, and `sync --fix-links` replaces it with a real directory. This is what already happens when the last component is a link.
- **B: Fail the profile's sync.** Safe, but it treats a parent link more harshly than a leaking credentials link, which is only reported.
- **C: Repair automatically.** Removes a link the user made by hand without asking.

### Permissions

- **A: Close the parent directories (chosen).** `profiles/`, `groups/` and `set-aside/` below aprofile's data directory become 0700, for new and existing installations. A closed parent covers everything below it, whatever modes a harness uses, and no profile config dir is touched. `managed-launch/` already works this way.
- **B: Only `groups/` and `set-aside/`.** The literal inbox item. It leaves the same transcripts readable in every isolated profile.
- **C: Change modes recursively.** Touches files the harness owns (Constitution II).

### Settings pull

- **A: Plan the pull without the placed entries (chosen).** Same view as `show` and `doctor`.
- **B: Only suppress the message.** Keeps the pointless prompt, backup and rewrite.

## Key Requirements

**Endpoint**

- Where the folder can carry `env` entries (share level `content` or `none`), it carries an empty entry for the definition's `endpoint_var`, unless the profile supplies that variable. The entry is placed, recorded, restored and removed like the spec 005 entries.
- A hand-written, non-empty endpoint in the profile's own settings file is replaced, and `sync` prints the spec 005 note. The fix it names is `aprofile edit <id> --endpoint <url>`, not `--env`. This follows spec 005.
- Share level `all` stays unprotected and keeps its existing `auth-clearing` report. Codex is unchanged: it has no folder `env` location, and spec 005 research R2 found that login profiles ignore the exported variable.
- Tests: a failing planner test first, then an integration test in which a folder-only launch with an exported base URL sees an empty value. Repeat the manual listener check with a real login before release and record it in the research notes.

**Linked parents**

- One shared check walks every component between the config dir and an entry. The planner, treatments (`show`), `doctor`, hook placement, `copy`, `mcp copy`, `settings pull` and history joins use it.
- Nothing is created, replaced, linked, moved or removed below a linked component. The apply step checks again right before it writes, so a missed planner path cannot write through a link.
- Each linked parent is reported once, as a leaking link with its target and the fix `aprofile sync --fix-links`. The "unclassified, classify it" hint goes away for these.
- `--fix-links` removes the link only, creates a real directory and never touches the target. The same or the next `sync` fills the directory for the share level. Data written through the link stays in the default setup, and the message says so: a Pi profile may need a new login.
- An entry nested below a directory that the share level links on purpose (possible with a `harnesses.d` override) is skipped, and the intended link is not reported as a leak.
- Regression tests cover the three reproduced writes, including `--relink --yes` with a non-empty default `skills/`, and compare the default setup byte for byte before and after.

**Permissions**

- `profiles/`, `groups/` and `set-aside/` are created 0700, and `sync` tightens existing ones. It only removes group and other access. Modes below them stay as they are. A second `sync` changes nothing, and `--dry-run` lists the change.

**Settings pull**

- Merge and `--replace` ignore the locations in the profile's launch record. If nothing else differs, the result is "nothing to change": no prompt, no backup, no write.
- A feature entry that replaced a hand-written value is compared by its recorded original, so a pull still updates what disabling the feature restores (spec 006 SC-002).
- `tests/integration/review_gaps_test.go` currently asserts `removed: env` on the second pull. That assertion changes to "nothing to change".

## Out of Scope

- The moment between the pull's write and the placement of the entries. The pull holds the launch lock, and after this change it writes only when something really differs. *(proposal)*
- `replaced-values-may-hold-secrets`, `endpoint-url-embedded-credentials` and `launch-record-version-skew` stay in the inbox.

## Overlap With Other Work

- Branch `009-hook-gap-resolution` (unmerged) changes `internal/doctor/doctor.go`, `internal/hooksets/place.go`, `internal/cli/copy.go` and `docs/README.md`, which this work also touches.
- The `auth_kinds` merge design (`docs/superpowers/specs/2026-12-22-auth-kinds-merge-by-name-design.md`, uncommitted) changes the definition loader and `docs/README.md`. Only the README overlaps.

## Decisions

Accepted by Roland on 2026-12-22, relayed by the coordinating session:

1. `sync` replaces a hand-written endpoint in a profile's own settings file with an empty entry when the profile supplies none, and prints the note.
2. `groups/`, `set-aside/` and `profiles/` become 0700. Existing directories are tightened.
3. A linked parent directory is skipped and reported. `sync --fix-links` is the repair; `sync` does not fail for that profile.

Branch `009-hook-gap-resolution` does not have to land first.

## Open Questions

None.
