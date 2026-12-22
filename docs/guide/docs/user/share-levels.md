# Choose a share level

<!-- Sources:
aprofile:internal/cli/help_sharing.go:45-54,65-74,95-135,220-236,254-269
aprofile:internal/cli/levels.go:14-23,74-83
aprofile:internal/config/config.go:38-53
aprofile:internal/cli/settings.go:33-52,92-97,110-125,148-164,207-292
aprofile:internal/cli/copy.go:123,241-266
aprofile:internal/cli/features.go:88-93
aprofile:internal/launch/features.go:30-45
aprofile:internal/layer/plan.go:19-27,525-580
aprofile:internal/cli/list_show.go:410-417
aprofile:internal/cli/ui.go:132
aprofile:internal/harness/builtin/claude.yaml:25-35,272-290,311-343
aprofile:internal/harness/builtin/codex.yaml:57-67,94-109,126-152
aprofile:internal/harness/builtin/opencode.yaml:50-98
aprofile:internal/harness/builtin/pi.yaml:41-71
aprofile:docs/README.md:17-22,26-29,32-38,58,62-73,99-110,122,193
aprofile:specs/002-profile-isolation-levels/spec.md:363-364,616-617
aprofile:specs/010-isolation-hardening/spec.md:243-333
claude-code:README.md:7
codex:README.md:1
opencode:README.md:10
pi:README.md:15-17
-->

A share level controls which parts of a harness's default setup a profile uses. Choose one that fits the account you are setting up, then preview the change before applying it. Run the commands from the repository checkout root with `./bin/aprofile`.

At every level, logins are always private, and history and memory are private unless you put profiles in a history group.

## Choose a level

Use `all` when the profile should behave like your default setup. Choose `content` when you want shared instructions and skills but separate settings. Choose `none` when the profile should start clean. Which one fits your account?

1. Check the profile's current treatment of each entry.

   ```sh
   ./bin/aprofile show claude/work
   ```

   Check: the output names the profile's share level and its description, then groups entries by treatment with a reason for each.
   <!-- expect: contains "share level:" -->

2. Preview a level change. Replace `content` with `all` or `none` if that is your choice.

   ```sh
   ./bin/aprofile edit claude/work --share content --dry-run
   ```

   Check: the output lists the planned steps and changes nothing.
   <!-- expect: contains "share level" -->

3. If the preview matches your intent, apply that same change.

   ```sh
   ./bin/aprofile edit claude/work --share content
   ```

   Check: aprofile reports the profile update and the level it now uses. Run `./bin/aprofile sync` afterward so the wrapper reflects the change.
   <!-- expect: contains "updated profile claude/work" -->

New profiles use `content` by default, unless `default_share` in `<config dir>/aprofile/settings.yaml` names another level. You can set the level when adding, editing, copying, or importing a profile, or in the `./bin/aprofile ui` form. A copy keeps the source's level unless `--share` names another one, and copying onto an existing target with a different level is refused with the command that changes it first.

## Launch settings at each level

For Claude Code, at `content` and `none` the profile has its own `settings.json`, so `sync` places the profile's launch settings there and the folder launches on its own. At `all` the settings file is linked to the default setup, which aprofile never writes: the launch settings stay with the wrapper, and `edit --share all --dry-run` reports that they become wrapper-only. `aprofile login` places the same launch settings before it starts the harness's login flow. Codex keeps its key command in `config.toml`, which is the profile's own at every level. Claude Code and Codex are the built-in harnesses whose profile folders carry launch settings.

## What each level shares

A share level and history-group membership answer different questions. The share level controls setup entries; a history group selects which history entries profiles of the same harness share. Membership does not change how settings, content, credentials, or plugins follow the selected share level.

| Entry | `all` | `content` | `none` |
|---|---|---|---|
| Credentials | Private | Private | Private |
| Conversation history entries, when ungrouped | Private to this profile | Private to this profile | Private to this profile |
| Conversation history entries, when grouped and supported | Shared with group members | Shared with group members | Shared with group members |
| Other runtime state, such as logs and caches | Private | Private | Private |
| Owned data, such as MCP servers and model settings | Private | Private | Private; starts empty |
| Content, such as instructions and skills | Linked to the default setup | Linked to the default setup | Not present |
| Settings, such as permissions and enabled plugins | Linked to the default setup, with no feature entries | Own copy, taken once | Own minimal setup |
| Plugin store | Linked to the default setup | Linked to the default setup | Private |
| Hooks | The default setup's hooks | Named hook sets and every-profile hooks | Named hook sets only |

Credentials stay private regardless of group membership. Each harness marks the history entries it can share; those entries may live in a sessions directory, while process state, logs, and caches stay private. Settings continue to follow the table.

At `all` there are no feature entries, because features need `content` or `none`: `aprofile features` refuses a change on an `all` profile and points you to `content`. Moving a profile to `all` clears its feature state. The [command reference](../reference/commands.md) covers the command.

The built-in harnesses are Claude Code, a terminal coding tool; Codex CLI, a coding agent that runs locally; OpenCode, an open source coding agent; and Pi, a minimal, extensible agent harness. Their configuration directories differ: Claude Code uses `CLAUDE_CONFIG_DIR`, Codex uses `CODEX_HOME`, OpenCode uses XDG base directory variables, and Pi uses `PI_CODING_AGENT_DIR` plus a session directory. This affects where aprofile applies the sharing rules, not the meaning of the levels.

> [!NOTE]
> Some entries behave differently because of where a harness keeps them.
>
> - Claude Code keeps its hooks inside `settings.json`, so at `all` they come with the linked file; at `content` and `none`, aprofile places the hook sets there.
> - Codex keeps its MCP servers in `config.toml`, which is the profile's own at every level, `all` included.
> - OpenCode keeps its MCP servers in `opencode.json`, a mixed file that is never linked. At `all` and `content` it starts as a copy of the default setup's, and at `none` it starts minimal.
> - Pi has no separate plugin store; its extensions are single files.

Two skill locations sit outside any profile configuration, so no share level can separate them. Codex and OpenCode read skills from `~/.agents/skills`, and OpenCode also reads `~/.claude/skills`. Both are shared with every profile, `none` included. `./bin/aprofile show` lists them under `$HOME escapes`, and `./bin/aprofile doctor` reports them as information.

### History and sessions

An ungrouped profile keeps its history to itself, whether its share level is `all`, `content`, or `none`. A grouped profile shares the history entries its harness supports with the members of its group, again regardless of its share level. For example, a profile at `none` can join a history group; its settings and credentials still follow the share rules above.

History groups select entries among profiles of one harness. Claude Code, Codex CLI, and Pi support history groups. OpenCode does not, because it keeps sessions and logins in one database. See [Share conversation history with a group](history-groups.md) for choosing membership and managing groups.

Copying a profile does not copy history, whether the target uses the same harness or another harness. A cross-harness copy converts supported configuration such as MCP servers; it does not convert transcripts into another harness's format. To share selected history, use a supported group within one harness.

If a session seems to have disappeared after changing profiles, follow [Check which profile owns the session](troubleshooting.md#check-which-profile-owns-the-session).

## Limits to know

A share level works only while the profile's directories are its own. If you replaced one with a link by hand, aprofile writes nothing below it until you repair it; see [Follow a reported fix](troubleshooting.md#follow-a-reported-fix).

`all` links the settings entries to the default setup. If two profiles change settings at the same time, one change can overwrite the other. At `all` and `content`, a harness's plugin store is linked too, so concurrent plugin installs or updates write to the same store. Use `content` to keep settings separate, or `none` to keep both settings and the plugin store separate.

Changing to `all` replaces a settings file that the profile owned with the shared file. aprofile backs up the profile's file under `<data dir>/backups/` and asks before proceeding. A non-interactive command needs `--yes`; without it, the command exits with code 3. A level change is refused while a harness for that profile is running, with exit code 4. Other level changes add or remove links and create profile copies without deleting profile data.

At `content`, settings are copied from the default setup once and remain profile-specific. Preview a refresh for `claude/work` with `./bin/aprofile settings pull claude/work --dry-run`; run it without `--dry-run` to apply the change after a confirmation and a backup. The pull merges by default, so keys only the profile has stay, and `--replace` makes the pulled keys an exact copy. It accepts a list of keys to limit the pull and never touches the hook location or owned keys. Launch settings and empty entries that aprofile placed in the profile are not compared: they keep their values, and when nothing else differs the pull reports `nothing to change` without asking or making a backup. For an active feature the pull compares the value the feature replaced, so the default setup's value applies once you disable the feature. Only a `content` profile has settings to pull into: `settings pull` refuses a profile at `all` or `none`, and at `none` it suggests moving to `--share content` first. At `none`, the harness starts with its first-run onboarding.

Check: the profile output reflects the selected level and reports whether its wrapper is synced.

```sh
./bin/aprofile show claude/work
```
<!-- expect: contains "share level:" -->

Continue with [Share conversation history with a group](history-groups.md), then [Manage profiles](manage-profiles.md). The [troubleshooting guide](troubleshooting.md) and [command reference](../reference/commands.md) cover common fixes and syntax.
