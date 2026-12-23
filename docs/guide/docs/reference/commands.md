# Command reference

<!-- Sources:
aprofile:README.md:3-9
aprofile:README.md:13-21
aprofile:docs/README.md:93-120
aprofile:docs/README.md:19-24
aprofile:docs/README.md:141
aprofile:Makefile:9-10
aprofile:internal/cli/root.go:55-86
aprofile:internal/cli/output.go:118-141
aprofile:internal/cli/add.go:48-68
aprofile:internal/cli/add.go:70-87
aprofile:internal/cli/add.go:510-517
aprofile:internal/cli/list_show.go:72-84
aprofile:internal/cli/list_show.go:172-184
aprofile:internal/cli/edit.go:23-39
aprofile:internal/cli/edit.go:85-90
aprofile:internal/cli/edit.go:701-713
aprofile:internal/cli/edit.go:886-903
aprofile:internal/cli/sync.go:69-89
aprofile:internal/cli/login.go:24-34
aprofile:internal/cli/login.go:76-105
aprofile:internal/cli/copy.go:110-137
aprofile:internal/cli/import.go:25-54
aprofile:internal/cli/group.go:54-70
aprofile:internal/cli/group.go:74-89
aprofile:internal/cli/group.go:91-120
aprofile:internal/cli/group.go:138-175
aprofile:internal/cli/group.go:194-245
aprofile:internal/cli/group.go:247-298
aprofile:internal/cli/harness.go:46-58
aprofile:internal/cli/harness.go:94-106
aprofile:internal/cli/harness.go:307-322
aprofile:internal/cli/settings.go:33-53
aprofile:internal/cli/help_sharing.go:15-31
aprofile:internal/cli/hooksets.go:109-116
aprofile:internal/cli/hooksets.go:150-206
aprofile:internal/cli/hooksets.go:208-262
aprofile:internal/cli/hooksets.go:264-302
aprofile:internal/cli/hooksets.go:304-317
aprofile:internal/cli/mcp.go:35-46
aprofile:internal/cli/mcp.go:100-113
aprofile:internal/cli/registry.go:9-32
aprofile:internal/cli/flavor.go:24-44
aprofile:internal/cli/flavor.go:56-92
aprofile:internal/cli/flavor.go:310-325
aprofile:internal/cli/flavor.go:498-507
aprofile:internal/cli/flavor.go:607-619
aprofile:internal/cli/features.go:38-60
aprofile:internal/cli/features.go:84-93
aprofile:internal/feature/catalog.go:115-139
aprofile:internal/profile/profile.go:226-256
aprofile:internal/cli/doctor.go:16-28
aprofile:internal/cli/ui.go:17-27
-->

The commands below show their syntax. From a source checkout, run them as `./bin/aprofile <command>` from the repository root.

Pass a profile as one `<harness>/<name>` argument, for example `claude/work`. The older form with the harness and the name as two words is rejected with a hint naming the slash form.

## Profile commands

| Command | Purpose |
|---|---|
| `aprofile add <harness>/<name>` | Create a profile. Common options include `--share`, `--group`, `--hook-sets`, `--exclude-hook-sets`, `--model`, `--endpoint`, `--auth-kind`, `--auth-key`, `--env`, `--env-literal`, `--color`, `--icon`, `--label`, `--primary`, `--herdr-agent`, `--yolo`, `--no-yolo`, and `--adopt`. `--model` works for every harness that can carry a model: Claude Code through `ANTHROPIC_MODEL` and Codex as `-c model="..."`. `--yolo` starts every launch through the wrapper in the harness's full bypass mode and is refused for a harness without a yolo option (OpenCode and Pi). `--adopt` reuses an existing leftover config dir for this profile. |
| `aprofile list` | List profiles grouped by harness. Add `--json` for machine-readable output. |
| `aprofile show <harness>/<name>` | Show one profile: its share level, every config dir entry with its treatment and reason, hook sets, and whether it has credentials (never the values). Add `--json` for machine-readable output. |
| `aprofile edit <harness>/<name>` | Change a profile's fields with the same value flags as `add`. `--group <group>` joins or moves history membership; `--no-group` leaves it, and they cannot be combined. With `--share`, `--group`, or `--no-group`, `--dry-run` previews and `--yes` confirms changes that replace, move, or set aside profile data without prompting. `--yolo` turns yolo on; `--no-yolo` turns it off and works on every harness, so a stored yolo can always be cleared. `--export-to <target>` (repeatable) sets the complete list of export targets; `--unset-export-to` clears it, and the two cannot be combined. `--env` and `--env-literal` refuse the flavor contract names (`APROFILE_FLAVOR`, `APROFILE_ACTIVE_FLAVOR`, `APROFILE_FLAVOR_VARS`) and names starting with `_aprofile_`, which the wrapper uses for its own temporaries. |
| `aprofile rename <harness>/<name> <new-name>` | Rename a profile, moving its file, config dir, and imported credential files together; references into that dir follow. Refused while the profile runs, and where aprofile cannot check that it asks first. `--force` skips both. |
| `aprofile remove <harness>/<name>` | Remove a profile. `--purge` also deletes its config dir and the credential files `import` copied for it after confirmation; `--yes` skips the prompt. |
| `aprofile sync` | Write one wrapper per profile, prepare config dirs, place hook sets, publish the registry, and manage the PATH block. It is idempotent. After the registry write it runs every configured export target (see [Push profiles to an export target](../user/export-targets.md)); a no-op sync runs them too, and `--dry-run` runs none. `--export <target>` runs only that target, never limiting what the sync rebuilds; an unconfigured name exits non-zero before anything is rebuilt. `--fix-links` repairs leaking links, a linked directory above entries included; `--relink` restores links a harness replaced with a real file; `--require-path` exits non-zero when the bin dir could not be put on PATH; `--remove-path` removes aprofile's PATH block from the shell startup file; `--yes` confirms `--relink` without asking; `--json` emits machine-readable output (the additive `export_targets` section lists each target run's outcome). |
| `aprofile login <harness>/<name>` | Run the harness's own login flow with the profile's environment, using its declared `login_command` or the exec hook's `login` operation. Before the flow starts, it places the launch settings the profile folder carries, as `sync` does, and names each change, including an entry of your own it replaces. When they cannot be placed, the login does not start. |
| `aprofile copy <harness>/<name> <harness>/<name>` | Copy a profile within or across harnesses. `--share` sets the target's share level (default: the source's); `--hook-sets` and `--exclude-hook-sets` set its hook sets. `--group <group>` puts a new target in a group of its harness; otherwise it is isolated, and copy never transfers history. `--overwrite` replaces only what the copy writes if the target exists, listing it, asking first, and backing it up; off a terminal it requires `--yes` and exits with code 3 without it. `--adopt` reuses a leftover config dir; `--auth` and `--auth-key` supply the auth kind and key a cross-harness target needs; `--label`, `--color`, and `--icon` override the carried values; `--json` emits a machine-readable conversion report. |
| `aprofile import cc-deck` | Import cc-deck profiles without modifying or deleting a cc-deck file. `--dry-run` previews; `--source` and `--source-data` select the source directories; `--share` sets the imported share level; `--overwrite` replaces an existing profile's settings and owned layer while keeping its credentials and state; `--overwrite-credentials` replaces credentials too after backing up the old ones; `--json` emits machine-readable output. |

Profile changes, flavor and yolo changes included, can leave wrappers stale until `aprofile sync` runs. Only `sync` writes or removes wrappers. A start with an unknown `APROFILE_FLAVOR` exits with status 2 before anything else. See [Manage profiles](../user/manage-profiles.md) for procedures and [Start a profile in named variants](../user/flavors.md) for flavors and yolo.

## Sharing, hooks, and MCP

| Command | Purpose |
|---|---|
| `aprofile group list` | List the history groups of every harness that supports them, home first. Use `--harness <name>` to filter or `--json` for machine-readable output. |
| `aprofile group show <harness>/<group>` | Show a group's store, members, and history entries. Add `--json` for machine-readable output. |
| `aprofile group create <harness>/<group>` | Create a history group and its empty store. Add `--json` for machine-readable output. |
| `aprofile group delete <harness>/<group>` | Delete a group with no members. Its store is kept by default; `--purge` also deletes it after confirmation, and `--yes` confirms without a terminal prompt. `--json` emits machine-readable output. |
| `aprofile harness list` | List harnesses with the source of each definition. Add `--json` for machine-readable output. |
| `aprofile harness show <name>` | Show one harness definition, the origin of each field, and each share level's treatment. Add `--json` for machine-readable output. |
| `aprofile harness classify <harness> <entry> --as <category>` | Add or change one classification rule in `harnesses.d`, merged with the built-in rules by entry. Categories are `content`, `settings`, `plugin-store`, `state`, `credentials`, and `owned`; `--dry-run` shows the file that would be written. |
| `aprofile settings pull <harness>/<name> [key...]` | Refresh selected settings in a `content` profile from the default setup. The default mode merges; `--replace` makes the pulled keys or the whole file an exact copy. Entries aprofile placed itself are no difference, so when nothing else differs the command neither asks nor backs up. `--dry-run` previews, `--yes` confirms off a terminal, and `--json` emits the change plan. |
| `aprofile help sharing` | Print the share-level guide in the terminal. |
| `aprofile hook-sets list` / `show <name>` | List hook sets with the harnesses they cover and the profiles using them, or show one set's bodies and the profiles it applies to. Both take `--json`. |
| `aprofile hook-sets import <harness> --name <set>` | Create a hook set from the harness's default hooks without changing the default setup. `--description` adds a one-line description; `--every-profile` applies the set to every content profile of the harness. |
| `aprofile hook-sets reapply <harness>/<name>` | Re-place the profile's current hook-set entries, replacing diverged ones after a backup. `--dry-run` previews; `--yes` confirms without prompting. |
| `aprofile mcp list <harness>/<name>` | List a profile's MCP servers. Add `--json` for machine-readable output. |
| `aprofile mcp copy <from-harness>/<name> <to-harness>/<name> [server...]` | Convert selected MCP servers from one profile into another. `--overwrite` replaces servers already in the target; `--json` emits a machine-readable conversion report. |
| `aprofile registry path` | Print the registry file location. |
| `aprofile export <target>` | Print the export document a sync would send that target: a versioned JSON of the profiles marked for it and nothing else, for any target name, configured or not. The output is pipeable (`aprofile export corgi \| the-adapter`) and byte-identical to what the automatic run sends. |

Groups cannot be renamed; the hidden `aprofile group rename` command only explains this limitation. Create a new group, move members with `edit --group`, then delete the old group. History groups select history within one harness. See [History groups](../user/history-groups.md) for full procedures. Compare [share levels](../user/share-levels.md) before changing profile sharing. See [Manage profiles](../user/manage-profiles.md) for hook sets, MCP servers, and command procedures.

## Flavors and features

| Command | Purpose |
|---|---|
| `aprofile flavor add <harness>/<name> <flavor>` | Add a flavor, a named launch variant chosen at start with `APROFILE_FLAVOR=<flavor>`. Options: `--model`, `--effort` (one of the harness's effort values), `--yolo` or `--no-yolo`, `--env NAME=ref\|value`, and `--env-literal NAME=VALUE`. A flavor sets at least one of them; the rest falls back to the profile. The name `default` is reserved. |
| `aprofile flavor edit <harness>/<name> <flavor>` | Change only the given settings. `--unset model\|effort\|yolo` (repeatable) lets a setting fall back to the profile; `--unset-env NAME` removes one variable. An edit that would leave the flavor empty is refused. |
| `aprofile flavor remove <harness>/<name> <flavor>` | Remove a flavor from a profile. |
| `aprofile flavor list <harness>/<name>` | List a profile's flavors with the settings each one sets, sorted by name. Add `--json` for machine-readable output. |
| `aprofile features <harness>/<name>` | Show or change a profile's harness capability features. Without flags it lists every feature the harness supports, grouped, with its state and parameter values. `--enable <feature>` and `--disable <feature>` change one feature and cannot be combined; a feature's parameter flags (`--traces`, `--logs`, `--endpoint`, `--protocol`) set a value and imply enabling that feature. `--dry-run` reports the changes a mutation would store; `--json` emits machine-readable output. A mutation is refused at share level `all`, whose settings are linked to the default setup. |

Flavors apply at launch: the wrapper reads `APROFILE_FLAVOR` before anything else. An unset or empty value, or `default`, starts the profile without flavor overrides; an unknown name stops the start with exit status 2. Run `aprofile sync` after every flavor change.

## Diagnostics and help

| Command | Purpose |
|---|---|
| `aprofile doctor` | Check profiles and config dirs for isolation and configuration problems. Add `--json` for machine-readable findings. |
| `aprofile ui` | Browse and edit profiles interactively (add, edit, flavors, copy, remove). The same operations are available as commands. |
| `aprofile --help` | Show top-level command help. Append `--help` to a command for its usage and flags. |
| `aprofile --version` | Show the version, commit and build time. |

Use [Troubleshoot profiles](../user/troubleshooting.md) to investigate doctor findings. Run `aprofile <command> --help` when you need available flags.
