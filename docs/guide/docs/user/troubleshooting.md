# Troubleshoot profiles

<!-- Sources:
aprofile:README.md:86
aprofile:docs/README.md:28,56,60,99,104,191-193
aprofile:internal/cli/doctor.go:30-73
aprofile:internal/doctor/doctor.go:34-48,74-141
aprofile:internal/doctor/doctor.go:147-205,207-284
aprofile:internal/doctor/doctor.go:293-374,389-412
aprofile:internal/doctor/doctor.go:449-507,516-573,575-597
aprofile:internal/doctor/doctor.go:609-677,719-732,748-783
aprofile:internal/cli/list_show.go:86-146,225-408,410-466,528-545,799-825
aprofile:internal/cli/sync.go:69-89,138-151,182-200
aprofile:internal/sync/path.go:20-45
aprofile:internal/sync/sync.go:597-610
aprofile:internal/config/config.go:267-273
aprofile:internal/history/join.go:305-329,338-365
aprofile:internal/layer/plan.go:56-65,353-408
aprofile:internal/layer/tempfiles.go:43-64,88-98
aprofile:internal/history/group.go:120-131,166
aprofile:internal/harness/builtin/claude.yaml:344-355
aprofile:internal/cli/group.go:194-245
aprofile:internal/cli/history_groups.go:85-96
aprofile:internal/cli/hooksets.go:304-317,353-358
aprofile:internal/launch/report.go:161-178
aprofile:internal/wrapper/fit.go:30-75,197-226
aprofile:internal/wrapper/shadow.go:31-37
aprofile:specs/010-isolation-hardening/spec.md:243-333
-->

When a profile behaves differently than expected, start with what aprofile recorded for it. `show` reports one profile and every configuration entry with its treatment, and `doctor` checks those same records and prints a finding for each problem, with a severity and a fix. Run the commands below as `./bin/aprofile` from the repository checkout root. They use `claude/team`, the `claude/work` profile after the rename in [Manage profiles](manage-profiles.md); use `claude/work` if you have not renamed it.

## Inspect the profile

`show` prints the harness, name, share level, history group, history line, auth kind, model and endpoint, config directory, and wrapper path with its status. It then prints the folder status, yolo and flavor settings, enabled features, and the hook sets. Every config-directory entry follows, grouped by treatment: private, linked to the default setup, history, the profile's own, managed by hook sets, unclassified, and `$HOME` escapes. An entry whose status is not ok carries that status in brackets.

Credentials are reported without their values: which sources `show` found, whether each auth reference resolves now, and the exec hook's `auth-status` answer where the harness implements that operation. `list` scans every profile at once, with one row per profile and its wrapper status, share level, and history group.

1. Inspect the profile that is having trouble.

   Check: the report identifies `claude/team` and prints no secret value.

   ```sh
   ./bin/aprofile show claude/team
   ```
   <!-- expect: contains "claude/team" -->

2. Scan all profiles when you do not know which one is affected. The status column says `synced` for a wrapper that matches what `sync` writes, `stale` or `missing` when it does not, and `unknown` when the exec hook could not answer. It adds `folder stale` to the status of a stale profile folder, and a line below the table names each leftover wrapper.

   Check: the header names the columns `PROFILE`, `LABEL`, `STATUS`, `SHARE`, and `GROUP`, with one row per profile.

   ```sh
   ./bin/aprofile list
   ```
   <!-- expect: contains "PROFILE" -->

## Run doctor

`doctor` checks installation-wide conditions and every profile. The installation-wide checks cover the bin directory on `PATH`, wrapper shadowing, and a declared exec hook that is not on `PATH`. At the profile level it reports stale or missing wrappers, a missing harness binary, a failing `env` operation, the `auth-status` result, unclassified config-directory entries, and state or credentials entries that are links. It also reports linked entries a harness replaced with a real file, managed hook entries edited by hand, and missing hook sets and scripts. Unresolvable references, leftover wrappers, profile settings a definition does not declare, and the profile folder's launch settings are reported as well. Definition-level checks report invalid harness definitions and hook sets, and deprecated or catch-all classification rules. History groups add findings for a missing store, a member whose history entry is not a link, and a member whose settings lack the rule that lets the harness write through the history link.

Each finding names the affected profile when it has one, a severity of `problem` or `info`, and a fix where one exists. The text output prints `info: ` in front of an informational finding, and prints each fix on its own line after the message. The exit status counts problems only, so informational findings do not fail the command. `--json` emits the same findings with the fields `profile`, `severity`, `message`, and `fix`.

1. Run the check.

   Check: the output pairs each finding with its fix, or prints `no problems found`.

   ```sh
   ./bin/aprofile doctor
   ```
   <!-- expect: matches /no problems found|fix:/ -->

2. Read the findings as JSON when you script the check. The document carries a format version and a list of findings.

   Check: every finding carries a `severity` of `problem` or `info`.

   ```sh
   ./bin/aprofile doctor --json
   ```
   <!-- expect: matches /"severity": "(problem|info)"/ -->

## Follow a reported fix

Start with the fix printed beside the finding. The cases below explain what the common findings mean and what to do next.

1. Run sync when the bin directory is missing from `PATH`, or a wrapper is missing or stale. `sync` writes one wrapper per profile, prepares each config directory, places hook sets, publishes the registry, and manages the `PATH` block. It adds a marked block to your shell startup file, or prints the line to add by hand when it cannot edit the file. Open a new shell after it adds the block. A stale wrapper is one whose content differs from what `sync` would write, so the finding and the fix use the same comparison.

   Check: sync exits 0; when it has nothing left to do it reports `already up to date (0 changes)`.

   ```sh
   ./bin/aprofile sync
   ```
   <!-- expect: exit 0 -->

   When you script the check, add `--require-path`: sync then exits non-zero if it could not put its bin directory on `PATH` and left that step to you.

2. Remove the shadowing executable when doctor says a wrapper is shadowed by a same-named executable earlier on `PATH`. The finding names that executable. The alternative is to put aprofile's bin directory first on `PATH`.

3. Install the harness when doctor reports that its binary is not installed. The wrapper prints the same problem when you start it, so doctor surfaces it ahead of time.

4. Follow the `auth-status` finding. When credentials are missing, log in to the profile again. When the status is unknown, verify that profile's login. When the hook itself failed, the fix names the hook command to run by hand, so you can fix it or remove the operation from `exec_hook.operations` in a `harnesses.d` override.

   Check: the login flow runs in the profile's environment and exits 0.

   ```sh
   ./bin/aprofile login claude/team
   ```
   <!-- expect: exit 0 -->

5. Classify an unclassified entry, or remove it from the config directory. `show` lists the entry under `unclassified`, and `doctor` reports it because aprofile does not know how to treat it. Classify it in the harness definition with the category that fits; the accepted categories are `content`, `settings`, `plugin-store`, `state`, `credentials`, and `owned`. aprofile's own temp entries from an interrupted write are never reported as unclassified.

   Check: the command accepts the category and exits 0.

   ```sh
   ./bin/aprofile harness classify claude RTK.md --as content
   ```
   <!-- expect: exit 0 -->

6. Set the environment variable or file when a reference cannot be resolved, or correct the reference. The finding names the variable and the reference, never a resolved value.

7. Repair a leaking link with `sync --fix-links` when a state, credentials, owned, or mixed entry is a symbolic link. The command replaces the link with an empty private entry. The link target is unchanged, and earlier data stays where it was.

   Check: sync exits 0 and reports the entry it replaced.

   ```sh
   ./bin/aprofile sync --fix-links
   ```
   <!-- expect: exit 0 -->

   A directory above entries can be the link instead, for example `config/opencode` of an OpenCode profile or `agent` of a Pi profile. Everything below it then belongs to another place, often your default setup. `doctor` says `directory "config/opencode" is a symlink`, `show` marks the directory `leaking-link`, and sync reports it once and changes nothing below it. Commands that write into the profile, such as `copy`, `mcp copy`, `login` and `hook-sets reapply`, refuse until you repair it. The same command replaces the link with a real directory and prepares the entries below it. Logins and sessions written through the link stay in its target, so you may have to log in again.

   When the directory has no profile yet (`add --adopt`, `copy --adopt` or `import cc-deck`), remove the link by hand. Its target is not touched.

8. Restore a link a harness replaced with a real file, using `sync --relink`. It lists the affected entries, backs up the real entries, and asks before it writes. Approve only when the plan shows the change you want.

   > [!WARNING]
   > Relinking replaces the real entry with a link to the profile's target. Without `--relink`, sync leaves the real entry in place, so the profile keeps its own copy.

   Check: the command lists the entries it would relink and asks before it writes.

   ```sh
   ./bin/aprofile sync --relink
   ```
   <!-- expect: contains "relink in" -->

9. Restore a managed hook entry you edited by hand with `aprofile hook-sets reapply`. Preview the plan first; the real run backs up every file it changes and asks before writing. When a hook set is referenced but missing, or a script it names does not exist, restore the set or script, or change the profile's hook sets with `aprofile edit`.

   Check: the dry run lists the entries it would re-place and changes nothing.

   ```sh
   ./bin/aprofile hook-sets reapply claude/team --dry-run
   ```
   <!-- expect: contains "(dry-run) reapply hook sets for claude/team" -->

10. Remove leftover wrappers and the remains of interrupted writes with `aprofile sync`. A leftover wrapper carries the aprofile marker but belongs to no profile; `remove` and `rename` leave it until the next sync removes it. Sync also removes aprofile's temp entries (`.aprofile-tmp-*` and `.aprofile-new-*`) once they, and for a directory everything in it, are older than a minute, and it counts each removal as a change. When an interrupted directory swap left an entry only in its `.<entry>.aprofile-new-*-old` temp, sync renames that temp back instead. A temp entry it cannot remove or restore is reported as a problem, and the run is then not reported as up to date.

11. Check the owner or the file system when sync cannot close one of its data directories. The directories that hold all profiles, group stores and set-aside history give access to their owner only, and sync removes the access of group and others from existing ones. It reports a problem when the mode cannot be changed, for example because another user owns the directory or the file system keeps no permissions. The rest of the sync still runs. A directory that is itself a link gets a note, and the mode of its target stays as it is.

12. Correct the definition when doctor reports an invalid harness definition or an invalid hook set. It also reports a rule that uses the deprecated layer `shared` (read as content) and a catch-all glob rule that links every unknown entry to the default setup. Change the deprecated rule to `content`, `settings`, or `plugin-store`, and classify entries one by one with `aprofile harness classify` before you remove a catch-all. A profile that fails to load, or one whose harness has no definition, is a problem too; fix or remove the profile file, or install the harness definition.

13. Bring a hand-edited profile back in line with its definition. An auth kind the definition does not declare stops sync from rendering the wrapper; fix it with `aprofile edit <harness>/<name> --auth-kind <kind>`. A model or endpoint the harness cannot carry is reported and dropped; clear it with `aprofile edit <harness>/<name> --model ""` or `--endpoint ""`. A yolo setting the harness does not take is reported as ignored, and `--no-yolo` clears it. A flavor setting the harness does not take is reported the same way, and its fix unsets that setting on the flavor or removes the flavor.

Most informational findings describe how the profile is put together, and most carry the fix that applies to them. They report whether a profile folder is self-contained and name each setting only the wrapper supplies, with the reason. They list a `content` profile whose settings differ from the default setup, with `aprofile settings pull <harness>/<name> --dry-run` to refresh it, and seeded mixed-file keys that differ from the default setup, to reconcile or accept. They name undeclared keys of a mixed file in the default setup once per harness, without values. They name `$HOME` escapes, which every profile shares and no share level can separate, and default-setup entries no profile borrows because they are unclassified, with `aprofile harness classify` as the fix. They report hook sets attached to a profile at share level `all`, which are ignored, with `aprofile edit <harness>/<name> --share content` to use them. They report the kept store of a deleted history group, which you move or remove by hand.

## Check the profile folder

`show` prints `folder:` and `folder sync:`. The folder is self-contained when it carries every launch setting; otherwise `show` names each setting only the wrapper supplies, with the reason. `folder sync:` says `stale` when the entries aprofile placed no longer match what sync would write. aprofile records those entries, restores them when you edit them, and removes exactly those when the profile no longer sets them, and it leaves everything else in the files alone.

1. Read the folder lines of the profile.

   Check: the report has a `folder:` line and a `folder sync:` line.

   ```sh
   ./bin/aprofile show claude/team
   ```
   <!-- expect: contains "folder sync:" -->

2. Run sync when the folder is stale, or when doctor reports `profile folder is stale`. Sync re-places the launch entries aprofile recorded. When it empties a value you added by hand, it prints a note with the command that sets the value on the profile.

   Check: `show` then reports the folder and its wrapper as `synced`.

   ```sh
   ./bin/aprofile sync
   ./bin/aprofile show claude/team
   ```
   <!-- expect: contains "synced" -->

3. Remove an entry doctor names as unplaced when a settings file sets a launch value the profile does not set, or set that value on the profile with `aprofile edit`. The finding names the file and the location, never the value. For a linked file, the fix is to remove the entry from the default setup or to use share level `content`.

4. Fix a settings file that aprofile cannot read or parse. Sync reports a problem, exits non-zero, and leaves that profile's wrapper and registry entry unchanged until the file is valid, so the profile keeps working with its previous wrapper.

## Check which profile owns the session

A conversation lives in one history store, and group membership decides which profiles can resume it. An isolated profile keeps its history to itself. The members of a history group share that group's store. Leaving a group removes the profile's history links and gives it fresh, empty history. Changing the share level leaves membership alone, and a copied profile never carries the source's history.

1. Inspect the profile you originally used. Its history line names the group, and its history entries appear under `history, linked to the history group store`.

   Check: the report names the profile and the group it shares history with.

   ```sh
   ./bin/aprofile show claude/team
   ```
   <!-- expect: contains "shares history with the members of history group" -->

2. Inspect the group to see its members, store, and history entries with their merge mode. Replace `shared` with the group that `show` named.

   Check: the report starts with the group and prints its store, members, and history entries.

   ```sh
   ./bin/aprofile group show claude/shared
   ```
   <!-- expect: contains "history group claude/shared" -->

3. Repair a group name that does not exist. Doctor reports the profile's group error together with the groups the harness has, and the fix is an existing group or no group at all.

   Check: aprofile reports that the profile left its group and now keeps its history to itself.

   ```sh
   ./bin/aprofile edit claude/team --no-group
   ```
   <!-- expect: contains "left history group" -->

4. Run sync when a history entry links somewhere other than the group's store, or when the link is missing. Sync relinks the entry or recreates the missing link, and it recreates a store entry that was removed by hand. Sync never moves data, and it never writes into your default setup unless you join that group explicitly.

   Check: `show` lists the entry under `history, linked to the history group store` again.

   ```sh
   ./bin/aprofile sync
   ./bin/aprofile show claude/team
   ```
   <!-- expect: contains "history, linked to the history group store" -->

5. Restore a history entry that became a real entry with `sync --relink`, which backs it up and asks first, or merge its eligible history into the group with `aprofile edit <harness>/<name> --group <group>`. Doctor names the entry and both options.

6. Recreate a missing group store with `aprofile sync`. Doctor reports the missing store and says that the history it held is gone; sync recreates the store's entries empty.

7. Add the allow rule that doctor names when a member's settings file lacks it. Claude Code asks before each auto-memory write through the history link until the rule for the group store is present. The finding quotes the rule to add and the file to add it to, under `permissions.allow`. This finding is informational.

   Check: doctor reports the finding with the rule to add.

   ```sh
   ./bin/aprofile doctor
   ```
   <!-- expect: contains "permissions.allow" -->

8. Find set-aside history when a join moved data aside. `show` lists each set-aside run directory with its item count, and the manifest in that directory records each profile-relative path and why it was set aside. aprofile does not restore these entries automatically; doctor reports them as information and suggests moving items back by hand if you need them, and `aprofile remove --purge` deletes them with the profile.

   Check: the report has a set-aside history block with one line per run.

   ```sh
   ./bin/aprofile show claude/team
   ```
   <!-- expect: contains "set-aside history" -->

See [Share conversation history with a group](history-groups.md) for how membership and leaving affect history. Continue with the [command reference](../reference/commands.md) for command syntax.
