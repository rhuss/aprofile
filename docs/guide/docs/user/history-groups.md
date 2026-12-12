# Share conversation history with a group

<!-- Sources:
aprofile:docs/README.md:32-38,56,58,60
aprofile:internal/cli/group.go:54-63,74-89,91-120,138-176,194-245,247-299
aprofile:internal/cli/history_groups.go:17-22,53-64,70-96,115-258,292-315
aprofile:internal/cli/harness.go:239-250
aprofile:internal/cli/add.go:64,107-110,202-214
aprofile:internal/cli/edit.go:34-37,209-219,325-362
aprofile:internal/cli/list_show.go:339-342,395-399
aprofile:internal/history/group.go:25-26,134-140,170-203,250-304,306-347
aprofile:internal/history/join.go:23-37,84-134,239-282,284-329
aprofile:internal/history/store.go:58-85
aprofile:internal/layer/plan.go:56-59
aprofile:internal/doctor/doctor.go:210-221,719-730
aprofile:internal/sync/sync.go:325-330
aprofile:internal/harness/builtin/claude.yaml:276-289
aprofile:internal/harness/builtin/codex.yaml:100-109
aprofile:internal/harness/builtin/pi.yaml:46-49
aprofile:internal/harness/builtin/opencode.yaml:50-60
aprofile:specs/003-history-groups/spec.md:66-70,274-306,311-357,359-385,391-414,415-440,504-506
-->

Use a history group when two profiles of the same harness should continue the same conversations. Membership controls history only. A profile's share level still decides which settings, content, and plugins it borrows from the default setup, so a profile at share level `none` can join `home` and share only its conversations. Run the commands below from the aprofile checkout root with `./bin/aprofile`. See [Compare share levels](share-levels.md) for the separate setup-sharing choice.

## Choose who shares history

Pick a group based on which profiles should see the same conversations. New profiles start isolated, and a group holds profiles of one harness only. A group never spans two harnesses.

| Choice | Who shares history | Where the history lives |
| --- | --- | --- |
| No group | Only that profile | In the profile's own store |
| `home` | Members of `home` and the harness's default setup | In the default setup |
| Custom group | Profiles of that harness that join the named group | In aprofile's data directory, apart from the default setup |

Claude Code, Codex CLI, and Pi declare history entries, so they support history groups. OpenCode declares none and does not support them: it keeps sessions and logins in one database, and a group cannot separate the two. Run `./bin/aprofile harness show <harness>` to see a harness's history entries and their merge mode, or to read that it has none.

1. List the groups before choosing a destination.

   Check: each supported harness appears with its groups, and `home` comes first.

   ```sh
   ./bin/aprofile group list
   ```
   <!-- expect: contains "home (built in)" -->

`./bin/aprofile show <harness>/<name>` reports whether a profile is isolated or which group it belongs to. For a `none` profile in `home`, it also says that the profile shares history with your default setup although it borrows nothing else. `./bin/aprofile group show <harness>/<group>` lists the group's members and its history entries with their merge mode.

## Create and join a group

This walkthrough assumes you completed [Get started](getting-started.md), exported `WORK_TOKEN`, and have a stopped `claude/work` profile. It creates a second profile, `claude/lab`, so you can confirm that both members share the group. Stop a profile before you change its membership. Other members may keep running during a join, because it never overwrites or changes a file the store already holds.

Joining makes the profile's harness history entries point to the group's store. The examples use the group name `shared`; pick another name if that one already exists and replace it in the commands below.

1. Create a custom group when the list does not already contain it.

   ```sh
   ./bin/aprofile group create claude/shared
   ```

   Group names follow the profile name rules, and `home` is reserved. The built-in `home` group already exists, so do not create it.

   Check: `group show` describes the new group and its empty store.

   ```sh
   ./bin/aprofile group show claude/shared
   ```
   <!-- expect: contains "history group claude/shared" -->

2. Preview how `claude/work` would join. The dry run prints the plan and changes nothing.

   Check: the output starts with `(dry-run)` and says whether anything would move or be set aside.

   ```sh
   ./bin/aprofile edit claude/work --group shared --dry-run
   ```
   <!-- expect: contains "(dry-run)" -->

3. Apply the same change after you review the plan.

   Check: aprofile reports that the profile joined `shared`.

   ```sh
   ./bin/aprofile edit claude/work --group shared
   ```
   <!-- expect: contains "joined history group shared" -->

   When existing history would move or be set aside, aprofile asks once before it changes anything. Off a terminal, pass `--yes`. A membership change is refused with exit code 4 while the profile is running. Run `./bin/aprofile sync` afterward to update the wrapper and the registry.

   Check: the profile details name `shared` as its history group.

   ```sh
   ./bin/aprofile show claude/work
   ```
   <!-- expect: contains "shares history with the members of history group shared" -->

4. Add `claude/lab` to the same group with the token reference from Get started.

   ```sh
   ./bin/aprofile add claude/lab --label "Lab" --auth-kind oauth-token \
     --auth-key env:WORK_TOKEN --group shared
   ./bin/aprofile sync
   ```

   Check: both profiles are members of the group.

   ```sh
   ./bin/aprofile group show claude/shared
   ```
   <!-- expect: contains "lab, work" -->

To join the default setup instead, use `--group home`. A `home` join is allowed only when the default location can serve as the harness's history store. It must exist, must be a real directory rather than a symbolic link, must not lie inside aprofile's data directory, and must not be a profile's config directory.

> [!NOTE]
> A group name that does not exist fails with exit code 2 and lists the harness's groups, so a typo never starts a new empty history.

## Resume in another member

Once two profiles of one harness share a group, use that harness's normal resume command from either member. For example, a Claude Code conversation can be resumed through the other Claude Code profile with its native `--resume <id>` option. It then runs with that member's login, endpoint, and model. There is only one copy of the conversation on disk.

1. Start or resume a conversation through one member's wrapper, and note its conversation ID.
2. Resume that conversation with `claude-lab`, using Claude Code's own resume command and the ID.

   Check: Claude Code opens the conversation through its native resume flow, with the profile's own login, endpoint, and model. This is an interactive check; verify the transcript, then exit Claude Code.

   ```sh
   claude-lab --resume <id>
   ```

Run `./bin/aprofile sync` after profile edits because wrappers stay stale until sync updates them.

## Leave a group

Leaving separates a profile's future history from the group's store. aprofile removes the profile's history links and gives it fresh, empty private history entries. The group, its store, and the history of the other members stay as they are.

1. Leave the group with `claude/lab` to return that profile to isolated history.

   Check: aprofile reports that the profile left `shared`.

   ```sh
   ./bin/aprofile edit claude/lab --no-group
   ```
   <!-- expect: contains "left history group shared" -->

   Check: `show` reports the profile as isolated.

   ```sh
   ./bin/aprofile show claude/lab
   ```
   <!-- expect: contains "isolated" -->

   Run `./bin/aprofile sync` to refresh the wrapper and the registry.

2. When you no longer need the group, move `claude/work` out as well, sync, and delete the now-empty group.

   ```sh
   ./bin/aprofile edit claude/work --no-group
   ./bin/aprofile sync
   ./bin/aprofile group delete claude/shared
   ```
   <!-- expect: exit 0 -->

   Without `--purge`, aprofile removes the group record and keeps its store, and the output names the store path. A new group of the same name is refused while that kept store exists, so move or remove the store by hand first.

   Check: aprofile reports that the group does not exist.

   ```sh
   ./bin/aprofile group show claude/shared
   ```
   <!-- expect: exit 2 -->

## Limits and recovery

Review the join plan before you approve it. A running profile cannot change groups, and aprofile does not prevent the same conversation from running in two profiles at once. Two writers can interleave a transcript, so keep each conversation active in one profile at a time. aprofile prints this warning whenever a profile joins a group.

When a join finds existing history, the result depends on the merge mode of each entry. A `per-file` directory entry moves each regular file whose relative path does not exist in the store yet. A file at a path the store already holds is set aside, and the store file is never overwritten. A `none` entry is set aside as a whole, and so is any other entry that cannot merge, including a symbolic link inside a per-file directory. A join therefore does not promise that every history file merges.

Set-aside items are kept under aprofile's data directory in a timestamped directory with a `manifest.json`. The manifest records the profile, the group, the creation time, and each item's original path and reason. `./bin/aprofile show <harness>/<name>` lists the set-aside history of a profile, and `./bin/aprofile doctor` reports it as information. If a join stops partway through, `doctor` and `sync` report the member's history entry that is still a real entry and name `aprofile edit <profile> --group <group>` to complete the join. `sync` recreates a missing link, and `sync --relink` backs up a replaced link before it restores it.

Shared transcripts can show which account wrote them because they carry account identifiers. `home` cannot be created, renamed, or deleted, and no group can be renamed: create the new group, move each member with `edit --group`, then delete the old group. A custom group cannot be deleted while it has members; move those profiles elsewhere or use `--no-group` first.

Use `--purge` only when you want the empty custom group's stored history deleted as well. For example, `./bin/aprofile group delete claude/shared --purge` asks for confirmation and then deletes the group record and its store. Off a terminal, add `--yes`. aprofile refuses to purge a store outside its data directory, and a `home` store is never deleted.

For OpenCode, history groups are unavailable because its definition declares no history entries. A profile of OpenCode has no group to join.

Continue with [Manage profiles](manage-profiles.md), then [Troubleshoot profiles](troubleshooting.md) or the [command reference](../reference/commands.md).
