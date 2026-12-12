# Manage profiles

<!-- Sources:
aprofile:docs/README.md:66-69,73,97-107,111,118,120,161-184
aprofile:internal/profile/store.go:202-220
aprofile:internal/cli/list_show.go:72-84,111-150,172-184,332-407,436-466,597-610,799-824
aprofile:internal/cli/output.go:44-50,134-144
aprofile:internal/cli/edit.go:36-37,62-78,210-212,378-385,418-478,701-713,739-828,886-903,919-970
aprofile:internal/cli/login.go:64-105,111-134
aprofile:internal/cli/copy.go:110-137,178-214,241-265,298-318,904-915
aprofile:internal/cli/copy_checks.go:19-37
aprofile:internal/cli/hooksets.go:150-206,208-262,264-302,304-413
aprofile:internal/cli/mcp.go:35-47,70-97,100-113,155-165
aprofile:internal/mcp/refs.go:368-464
aprofile:internal/tui/forms.go:159-168,319-330
aprofile:internal/cli/ui.go:158-177
aprofile:internal/harness/builtin/codex.yaml:71-83
-->

Profiles change as your accounts and endpoints change. Some commands only read a profile, others rewrite it, and none of them touch the launcher commands on `PATH`. That separation keeps each step predictable: inspect the profile, change its record, then run `./bin/aprofile sync` so the wrappers and configuration catch up. The commands below assume `claude/work` exists and that you are in the repository checkout root, as [Get started](getting-started.md) sets up; run manager commands as `./bin/aprofile`.

## Inspect profiles

Use `list` to find a profile, then `show` one profile's details before you edit it. The details include the share level, every config directory entry with its treatment, hook sets, and whether credentials exist. Credential values are never shown.

1. List profiles:

   ```sh
   ./bin/aprofile list
   ```

   The command prints one table, sorted by harness and name, with the columns `PROFILE`, `LABEL`, `STATUS`, `SHARE`, and `GROUP`. `STATUS` reports the wrapper as `synced`, `stale`, or `missing`, or `unknown` when aprofile cannot tell, and adds `folder stale` when the launch settings the profile folder carries are out of date. A `GROUP` of `-` means the profile is isolated.

   Check: the table lists `claude/work` with its share level and history group.
   <!-- expect: contains "claude/work" -->

2. Inspect one profile:

   ```sh
   ./bin/aprofile show claude/work
   ```

   `show` reports the share level with its one-line description, the history group and how history is shared, the primary flag, the auth kind, credentials, model and endpoint, the config directory, and the wrapper status. It also reports whether the profile folder is self-contained, the yolo setting and flavors, enabled features, hook sets, and whether a `content` profile's settings differ from the default setup. The config directory entries follow, grouped by treatment such as private, linked to the default setup, the profile's own, managed by hook sets, and unclassified. The credential lines name the sources (`files`, `references`, `auth-status`), each reference with whether it resolves now, and never a value.

   Check: the output shows the share level, the hook sets, and the credential sources without any credential value.
   <!-- expect: contains "share level:" -->

Both commands accept `--json`, and every JSON document carries a `format_version`. Colored output is used on a terminal and falls back to plain text when stdout is not a terminal or `NO_COLOR` is set.

## Sign in to a profile

Run login for the profile you want the harness to use. aprofile starts the harness's own login flow with that profile's environment, so credentials created by the flow land in that profile's config directory.

1. Start the login flow for your harness:

   ```sh
   ./bin/aprofile login <harness>/<name>
   ```

   Claude Code runs `claude auth login`, Codex runs `codex login`, and OpenCode runs `opencode auth login`. Pi starts a session where you enter `/login`. Before the flow starts, `login` places the launch settings the profile folder carries, as `sync` does, and prints each `launch settings:` line with the change it made. When those settings cannot be placed, the login does not start and the error names the problem and `aprofile sync`.

   Check: the harness login flow runs with the profile's environment. This is an interactive check; complete the harness login flow in the terminal.

## Change profiles

Edit a profile when its settings need to change, and rename it when you want a clearer name. These operations update profile data, not wrappers. Run `./bin/aprofile sync` after the changes so wrapper names and configuration reflect the current profiles.

This sequence assumes `claude/work` exists and is stopped, and that `claude/team` is not already in use. It renames the work profile to `claude/team` and keeps it for the copy and hook examples below. Substitute an existing profile you intend to remove for `claude/old`.

1. Edit a profile. Preview a share-level change before applying it:

   ```sh
   ./bin/aprofile edit claude/work --share content --dry-run
   ./bin/aprofile edit claude/work --share content --yes
   ```

   `--dry-run` previews only a share level or history group change; on its own it reports that it needs `--share`, `--group`, or `--no-group`. The preview lists every config directory step, the hook-set steps, and whether profile data is replaced. `--yes` confirms a change that replaces, moves, or sets aside profile data, and is required when no terminal is attached. A share level or history group change is refused while a harness started for the profile is running. On a terminal, `edit` with no field flags opens a form with the sections Appearance, Model & auth, Launch, and Sharing & history. Off a terminal, `edit` with no field flags fails and names the flags to pass.

   Check: the dry run lists the proposed steps before the second command applies them and reports the updated profile.
   <!-- expect: contains "updated profile" -->

2. Rename a stopped profile:

   ```sh
   ./bin/aprofile rename claude/work team
   ```

   The rename is refused while a harness started for the profile is running. Where aprofile cannot tell whether it is running, it asks before continuing. `--force` skips both checks. The profile record, the config directory, the imported credential files, the managed hooks and launch records, and the set-aside history move together, and references into the credential directory follow. A rename is also refused when a record, a config directory, imported credential files, or set-aside history already exist at the destination.

   Check: aprofile reports the new name and the old wrapper to be removed by the next sync.
   <!-- expect: contains "renamed claude/work to claude/team" -->

3. Remove a profile record and retain its config directory:

   ```sh
   ./bin/aprofile remove claude/old
   ```

   Check: aprofile reports `claude/old` removed, names the retained config directory, and says its wrapper is removed by the next sync.
   <!-- expect: contains "removed profile claude/old" -->

   > [!CAUTION]
   > Use `--purge` only when you intend to delete the profile's config directory, including its credentials and state. Purge also deletes the imported credential files `import` copied for this profile and its set-aside history. It does not delete a history group's store or anything in the default setup. Purge asks for confirmation; `--yes` skips the prompt, and without a terminal the command exits with code 3 unless you pass `--yes`.

4. Refresh wrappers and config directories after changes:

   ```sh
   ./bin/aprofile sync
   ```

   Check: aprofile writes one wrapper per profile and prepares each config directory for its share level. A second run with no changes writes zero files.
   <!-- expect: exit 0 -->

## Copy profile data

Copy a profile to make a second setup or to move its owned configuration to another harness. Copy carries profile settings and owned data such as MCP servers, and converts MCP servers for a different harness. It never carries credentials or runtime state, including source history. A new target starts isolated unless you choose a history group for the target harness with `--group`.

1. Copy to a new profile whose name is not already in use, choosing its history group only if you want one:

   ```sh
   ./bin/aprofile copy claude/team codex/copied-work
   # To place a new Claude Code target in an existing Claude Code group:
   ./bin/aprofile copy claude/team claude/lab-copy --group shared
   ```

   The cross-harness example creates a Codex profile with Codex's default login kind, `chatgpt-login`, an interactive login that needs no key reference. Run `./bin/aprofile login codex/copied-work` to sign in to it. For a cross-harness target whose auth kind does need one, pass `--auth <kind>` and `--auth-key env:NAME` (or `file:/abs/path`); `--auth-key` works only across harnesses. The target's share level defaults to the source's, and `--share` overrides it. Hook sets travel with the copy where the target harness has a body for them, and `--hook-sets` and `--exclude-hook-sets` replace them.

   `--group` must name a group belonging to the target's harness. Without it, the target has no group, even when the source belongs to one; copy never carries source history. An existing target keeps its current group and share level, and `copy` refuses a `--group` or `--share` that differs, naming the `edit` command to run first and then copy again. Copying over an existing target requires `--overwrite`; aprofile lists the data it will replace, asks first, and backs it up. Off a terminal, pass `--yes`, or the command exits with code 3. Use `--adopt` to reuse a leftover config directory at a new target's location. The interactive `./bin/aprofile ui` offers the same copy operation as a form, with the source chosen from your existing profiles.

   Check: the report names the target and its share level, and names the target's history group or hints that the target is isolated.
   <!-- expect: contains "codex/copied-work" -->

2. Review MCP servers or copy selected servers between profiles:

   ```sh
   ./bin/aprofile mcp list claude/team
   # Replace server-name with a name shown by the list command.
   ./bin/aprofile mcp copy claude/team codex/copied-work server-name
   ```

   `mcp list` shows each server's name, transport, and command or URL, and masks values that look like secrets in a URL. `mcp copy` without server names copies every server; name servers to copy only those, and a name the source does not have fails the command. `--overwrite` replaces servers that already exist in the target. A cross-harness conversion does not carry values that look like secrets.

   Check: the first command lists the profile's MCP servers or says it has none; the second reports the conversion.
   <!-- expect: contains "mcp copy" -->

`list`, `show`, `mcp list`, `mcp copy`, `hook-sets list`, `hook-sets show`, and `copy` accept `--json`.

## Manage hooks and MCP servers

Hook sets keep hooks in one place and let each profile choose the sets it uses. Attach a set by editing the profile, then run `sync` to place its managed entries in the profile's hook location. `sync` records a fingerprint of every entry it places, so it updates and removes only those. Entries you or another tool add are never touched, and an entry you edited by hand is left alone and reported.

1. See which hook sets are available and who uses them:

   ```sh
   ./bin/aprofile hook-sets list
   ```

   Check: the output lists each set with the harnesses it covers and the profiles using it, or says there are no sets.
   <!-- expect: exit 0 -->

2. If no `base` set exists, create it from Claude Code's existing hooks, then list the sets again:

   ```sh
   ./bin/aprofile hook-sets import claude --name base
   ./bin/aprofile hook-sets list
   ```

   Import creates the set from the default setup's existing hooks and does not modify that setup. `--description` adds a one-line description, and `--every-profile` applies the set to every `content` profile of the harness.

   Check: the list shows `base`.
   <!-- expect: contains "created hook set base" -->

3. Attach a set that appears in the list, then sync:

   ```sh
   ./bin/aprofile edit claude/team --hook-sets base
   ./bin/aprofile sync
   ```

   A `none` profile gets only the sets it names. An `all` profile uses the hooks of the default setup and cannot attach sets, so `--hook-sets` needs `content` or `none`. Use `--exclude-hook-sets` to skip an every-profile set.

   Check: the edit reports the updated profile, and sync places or updates the managed entries for the profile's hook sets.
   <!-- expect: exit 0 -->

4. Inspect one set, then use `reapply` if you intentionally want to restore a managed hook entry you edited by hand:

   ```sh
   ./bin/aprofile hook-sets show base
   ./bin/aprofile hook-sets reapply claude/team --dry-run
   ```

   `show` prints the set's file, description, every-profile flag, its body per harness, and the profiles it applies to. `reapply` lists the entries it plans to re-place; run `./bin/aprofile hook-sets reapply claude/team` to apply the plan. The command backs up every file it changes and asks before writing; `--yes` confirms without asking, and is required off a terminal.

   Check: `show` describes `base`, and the dry run lists the hook entries aprofile plans to re-place.
   <!-- expect: exit 0 -->

`sync` also writes each profile's launch settings (model, endpoint, literal extra variables, and a key command, never a key) into the harness's own files, so the profile folder launches on its own. See [Register profiles with Corgi](corgi.md). For a one-run change use the harness's own flag (`claude-work --model <m>`, `codex-work -m <m>`); exported variables never override a profile.

Run `./bin/aprofile sync` after add, edit, rename, copy, remove, or import. Until then, `list`, `show`, and `doctor` report affected wrappers as stale. Continue with [Troubleshoot profiles](troubleshooting.md), then use the [command reference](../reference/commands.md) as needed. For choosing or changing history membership, see [Share conversation history with a group](history-groups.md).
