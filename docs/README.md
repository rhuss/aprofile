# aprofile project details

For setup and everyday use, start with the [user guide](../README.md):

- [Build and launch your first profile](guide/docs/user/getting-started.md)
- [Choose a share level](guide/docs/user/share-levels.md)
- [Manage profiles](guide/docs/user/manage-profiles.md)
- [Troubleshoot profiles](guide/docs/user/troubleshooting.md)
- [Command reference](guide/docs/reference/commands.md)

This document covers configuration internals, integration, and extending aprofile.

## Built-in harnesses

Four harnesses ship built in. Each is described entirely by data, using the same format a user definition uses.

| Harness | Binary | Wrapper prefix | Config dir lever | Model / endpoint | Default auth |
|---------|--------|----------------|------------------|------------------|--------------|
| Claude Code | `claude` | `claude-` | `CLAUDE_CONFIG_DIR` | `ANTHROPIC_MODEL` / `ANTHROPIC_BASE_URL` | auth token (env based) |
| Codex | `codex` | `codex-` | `CODEX_HOME` | model as launch argument (`-c model="..."`); endpoint `OPENAI_BASE_URL` | ChatGPT login |
| OpenCode | `opencode` | `opencode-` | the XDG base set (`XDG_DATA_HOME`, `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`, `XDG_STATE_HOME`) | not carried in this slice | provider login |
| pi | `pi` | `pi-` | `PI_CODING_AGENT_DIR` (plus a session pin) | not carried in this slice | login |

Model and endpoint are settable only for a harness whose definition can carry them: a model or endpoint variable, or, for the model, a launch argument (`model_arg`). Claude declares both variables; Codex declares the endpoint variable and passes the model as `-c model="..."` before your own arguments, so a `-m` you pass still wins for that run (Codex saves `/model` picks into `config.toml`, so aprofile never writes the model there); OpenCode and pi declare neither. `add` and `edit` reject `--model` or `--endpoint` for a harness that cannot carry them rather than silently dropping the value.

## Self-contained profile folders

`sync` writes each profile's launch settings (model, endpoint, literal extra variables and a command that reads the key) into the harness's own files wherever the harness reads them there, so a tool that only sets the config-folder variable (Corgi, for example) launches the profile correctly. For Claude Code these are entries of the `env` block of `settings.json` plus `apiKeyHelper`; for Codex an `auth` command block in the provider that `model_provider` selects in `config.toml` (its `env_key` is replaced, recorded and restored when the block goes). The key command holds a file path or a variable name, never a key. aprofile records the entries it placed in `<data dir>/aprofile/managed-launch/<harness>/<name>.json`, restores them when edited, removes exactly those when the profile no longer sets them, and leaves everything else in the files alone. A setting the folder cannot carry stays with the wrapper; `show` and `doctor` name each one with its reason. See [Register profiles with Corgi](guide/docs/user/corgi.md).

When the settings file is the profile's own (Claude Code at `content` or `none`), the folder also holds empty `env` entries for the harness's auth variables, its provider switches and its endpoint variable (`ANTHROPIC_BASE_URL`), except the ones the profile sets itself. They override exported values, so a session started from the folder alone does not send its credentials to a provider or endpoint left over in the launching environment. When `sync` empties a value you wrote into the file by hand, it prints a note with the variable's name and the command that keeps it, for the endpoint `aprofile edit <harness>/<name> --endpoint <url>`.

Tools started inside such a session see the endpoint variable set to an empty string. The Anthropic Python SDK (checked with 2.24.0) then uses an empty base URL and fails unless the caller passes one; the TypeScript SDK falls back to its default. If you run such tools, set the endpoint on the profile: `aprofile edit <harness>/<name> --endpoint https://api.anthropic.com`.

**When you upgrade:** the first `sync` empties a hand-written `ANTHROPIC_BASE_URL` in the settings file of a `content` or `none` profile that has no endpoint of its own. This also hits a copied gateway setup: a `content` profile starts with a copy of your default settings, so a gateway endpoint there came along, with or without its key command. After the sync, the gateway key goes to the default endpoint until you set the endpoint on the profile. The note `sync` prints says so. The same `sync` closes three data directories for other users (see [the layer model](#the-layer-model)).

## History groups

Some profiles should continue each other's conversations, others should only share among themselves, and some must stay apart. A history group is a set of profiles of one harness that share one conversation history: a conversation started in one member can be resumed in another with the harness's own resume (`claude-lab --resume <id>`), and it then runs with that member's login, endpoint and model. There is only one copy of the conversation on disk; the members' history entries are links to the group's store.

- `home` is built in for every harness that supports groups. Its store is your default setup, so its members share history with the plain `claude` (or `codex`, `pi`). Join it with `--group home`.
- Your own groups are made with `aprofile group create claude/work`. Their history lives in aprofile's data directory (`<data dir>/aprofile/groups/<harness>/<group>/`), apart from the default setup. Join with `--group work`.
- A profile in no group is isolated: its history is its own. That is the default for new profiles.

Logins, settings and all other runtime state stay private in every group, and membership does not depend on the share level: a `none` profile can join `home` and then shares only its history.

| # | Use case | Group | Why |
|---|----------|-------|-----|
| H1 | Personal aliases (other endpoints or accounts) continue each other's conversations and those of the plain default setup | `--group home` | Each alias links its history to the default setup; logins, endpoints and models stay per profile |
| H2 | Work profiles continue each other's conversations, never personal ones | `--group work` | aprofile group create claude/work first; work history lives apart from the default setup |
| H3 | A client profile that must never see other history or memory, and whose history no other profile sees | `no group` | The profile's history is its own (isolated), as without history groups |
| H4 | A demo profile with a clean history | `no group` | Nothing from other conversations shows up |

```sh
aprofile group create claude/work
aprofile add claude/acme --auth-kind oauth-login --group work
aprofile add claude/lab --endpoint https://lab.example.com --group home
aprofile edit claude/personal --group home --dry-run   # what a join moves and sets aside
aprofile edit claude/client --no-group                 # back to its own, fresh history
aprofile group list
```

Naming a group that does not exist fails with exit code 2 and lists the harness's groups, so a typo never starts a new empty history. Joining with existing history moves each conversation file into the group's store where no file of that name exists yet, and sets everything else aside (prompt history, databases, colliding project memory) under `<data dir>/aprofile/set-aside/<harness>/<name>/<timestamp>/` with a manifest; nothing in the store is overwritten and nothing is deleted. `edit` lists the plan first, asks once (or needs `--yes`) when anything moves or is set aside, and refuses while the profile runs. Leaving a group removes only the links; the group's history stays and the profile starts with fresh, empty history. `group delete` refuses while a group has members and keeps the store unless you pass `--purge`; `home` cannot be created, renamed or deleted.

Running the same conversation in two profiles at the same time is not prevented and can interleave its transcript, so resume a conversation in one profile at a time. Shared conversations also show which account wrote them, because transcripts carry account identifiers. OpenCode keeps sessions and logins in one database, so it does not support history groups; `aprofile harness show <name>` lists each harness's history entries and notes such as pi's session format migration.

`doctor` reports a member whose history entry became a real file or directory, a link to the wrong store, a missing store and a profile of a group that does not exist; `sync` recreates missing links but never moves data or writes into your default setup, and `sync --relink` restores a replaced link after a backup.

## The layer model

Every entry of a profile's config dir belongs to one category, declared by the harness definition:

- **credentials**: per profile, created by the harness or `login`, never linked, never copied, never written to the registry or wrappers.
- **state** (sessions, transcripts, history, logs, caches, databases with their `-wal`/`-shm` companions, locks): per profile, created empty, never linked, never copied. The one exception is opt-in: the entries a definition marks as history (`history: true`) are linked to the group store for a member of a history group.
- **owned** (MCP servers, model and endpoint settings): per profile, carried over by `copy`.
- **content** (instructions such as `CLAUDE.md`, skills, agents, commands, prompts, themes, keybindings), **settings** (permissions, enabled plugins, status line), the **plugin store** (installed plugin code) and the **hook location**: what the share level decides about, as described in the [share-level comparison](guide/docs/user/share-levels.md).

A structured file may instead be **mixed**, with a layer per top-level key. Claude's `.claude.json`, for example, holds account keys (credentials), `mcpServers` (owned) and project trust (state) in one file. A mixed file is always a real per-profile file and is never linked. When aprofile creates it (not at `none`, where it starts minimal), it copies the settings-like keys and the owned keys once from the default setup, and they belong to the profile from then on; state and credentials keys are never copied. A key the definition does not declare is copied unless its name looks like a credential (token, secret, password, API key, auth or account data, or a name ending in "key"). An entry the definition does not classify is left in place and reported, never linked or copied. The built-in definitions have no catch-all rule.

aprofile does not regenerate, overwrite or delete files a harness writes at runtime, except for explicit operations that ask first and back up what they replace: `remove --purge` (asks; it deletes, it does not back up), `copy --overwrite`, a level change to `all`, `settings pull`, `sync --relink` and `hook-sets reapply`. `import --overwrite-credentials` backs up what it replaces but does not ask: the flag itself is the explicit request. Config patches merge into existing files and preserve keys aprofile does not own. `sync` adds, updates and removes the hook entries of a profile's hook sets in the profile's own hook location without asking, because it only ever touches the entries it placed itself; every other entry stays as it is. `sync` is idempotent: a second run with no changes writes zero files.

A symbolic link above an entry takes everything below it out of the profile. If `config/opencode` of an OpenCode profile is a link to `~/.config/opencode`, for example, writing "into the profile" would change the default setup. aprofile writes nothing below such a link: `sync` reports it once as a leaking link and continues with the other entries and profiles, `doctor` reports a problem, `show` marks the directory, and `copy`, `mcp copy`, `login`, `hook-sets reapply`, `import cc-deck` and history group changes refuse before they change anything. `settings pull` skips the entries below the link, and `edit --share` applies the rest of the level change. `aprofile sync --fix-links` replaces the link with a real directory and prepares the entries below it in the same run. The link target stays as it is, with everything written through the link so far, so the profile may need a new login. A leftover config dir without a profile is not visited by `sync`: remove the link by hand before you adopt the directory. Links the profile has on purpose, by its share level or history group, are not affected.

The directories that hold all profiles, all history group stores and all set-aside history (`profiles/`, `groups/` and `set-aside/` in the data directory) give access to their owner only, which keeps other local users out of everything below them. `sync` closes existing ones, lists that as a change and leaves the modes below them alone. If one of the three is itself a link, `sync` prints a note and does not touch the target's mode.

## Wrappers and the environment contract

A wrapper is a small POSIX-sh launcher. It is self-contained: at launch it needs only a POSIX shell and the harness binary, and it invokes nothing else except the harness's exec hook when the definition declares a `pre-launch` operation. It always sets the profile's config dir variable and a neutral contract that other tools can read:

```
APROFILE_HARNESS  APROFILE_NAME  APROFILE_LABEL
APROFILE_COLOR    APROFILE_ICON  APROFILE_CONFIG_DIR
APROFILE_SHARE    APROFILE_HISTORY_GROUP
```

`APROFILE_HISTORY_GROUP` is the profile's history group (empty when isolated), so a tool such as a session browser can tell which profiles share a history; the registry carries it as `history_group`.

A profile can hold flavors, named launch variants with their own model, effort, yolo and variables, and a yolo setting that starts the harness in its full bypass mode (see [Start a profile in named variants](guide/docs/user/flavors.md)). A caller chooses a flavor with `APROFILE_FLAVOR=<name>`. The wrapper reads it before anything else, unsets it, and never passes it to the harness. An unset or empty value, or `default`, starts the profile without flavor overrides; an unknown name stops the start with exit status 2 and a message on standard error that names the profile and its flavors, before any other check. While a flavor applies, the wrapper also sets `APROFILE_ACTIVE_FLAVOR` (the flavor's name) and, when the flavor sets variables, `APROFILE_FLAVOR_VARS` (their names, separated by spaces). Both exist only while a flavor applies. Every wrapper clears the names an inherited `APROFILE_FLAVOR_VARS` lists, with the same protections as `APROFILE_SET_VARS` (never `PATH`, `HOME`, a config-folder variable, a contract variable or the wrapper's own temporaries) except that the `env:` source of a folder-carried key is cleared too, so an outer flavor's value never becomes a nested profile's key, and an `env:` reference never reads those names' inherited values, so a flavor never leaks into a nested start. `aprofile login` applies no flavor and no yolo.

A profile's settings are fixed for every launch: the folder (or, where the folder cannot hold a setting or the harness rewrites it, the wrapper) is the single source. Flavors do not change that rule: a flavor is a named set of fixed settings that a start chooses with `APROFILE_FLAVOR`, not a one-run change, and only the wrapper applies flavors and yolo. A caller's exported `ANTHROPIC_MODEL` or `ANTHROPIC_BASE_URL` never changes a profile; one-run changes go through the harness's own flags (`claude-work --model <m>`, `codex-work -m <m>`). Before launching, every wrapper clears the launch variables a profile session may have left (the definition's `launch_clear` names, every name in an inherited `APROFILE_SET_VARS`, and its own launch variables), never exports a setting the folder carries, and sets the settings only it carries unconditionally. `APROFILE_SET_VARS` names every launch variable the profile supplies and every `env` entry its features place in the folder (such as the telemetry switches); the folder carries it when it carries any of them, so sessions started without the wrapper pass it on. Authentication variables are always set from the profile (or, when the folder carries the key, only checked: the wrapper fails with the same message when the reference does not resolve, but exports no key); the wrapper clears every other auth kind's variables and the variables the definition lists in `auth_clears`. For Claude Code these are the provider switches and their settings (`CLAUDE_CODE_USE_VERTEX`, `CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_FOUNDRY`, `ANTHROPIC_VERTEX_PROJECT_ID`, `CLOUD_ML_REGION` and similar), so a provider exported in your shell cannot redirect a profile; a profile that should use a cloud provider sets the switch itself with `--env`, either as a value or as a pass-through such as `--env CLOUD_ML_REGION=env:CLOUD_ML_REGION`, which reads the caller's value from before the clear. `aprofile login` builds the same environment as the wrapper, including the exec hook's `env` variables. Integration with other tools is pull-only: aprofile publishes a machine-readable registry at `<data dir>/registry.json` and the `APROFILE_*` contract, and requires no changes in, and writes nothing into, those tools.

IDE extensions write lock files into the config dir of the session that started them. An IDE launched from a shell that runs a profile wrapper inherits that profile; one started outside a wrapper talks to the default setup only. To have an IDE use a profile, start it from such a shell.

## Registry and command-line integration

| Command | What it does |
|---------|--------------|
| `aprofile add <harness>/<name>` | Create a profile. Flags: `--share`, `--group`, `--hook-sets`, `--exclude-hook-sets`, `--model`, `--endpoint`, `--auth-kind`, `--auth-key`, `--env`, `--env-literal`, `--color`, `--icon`, `--label`, `--primary`, `--herdr-agent`, `--adopt`. |
| `aprofile list` | List profiles grouped by harness (`--json` for a stable schema). |
| `aprofile show <harness>/<name>` | Show one profile: its share level, every config-dir entry with its treatment and reason, hook sets, and whether it has credentials (never the values): credential files in the config dir, whether each auth reference resolves now, and the exec hook's `auth-status` answer, which covers logins kept in the macOS Keychain. |
| `aprofile edit <harness>/<name>` | Change a profile's fields. `--share` applies a level change and `--group <group>` or `--no-group` a history group change, each with `--dry-run` and `--yes`. `--export-to <target>` (repeatable) sets the complete list of export targets and `--unset-export-to` clears it; neither is written into any target until the next `sync`. |
| `aprofile group list\|show\|create\|delete` | Manage history groups (`--json`; `delete --purge` also removes the store). |
| `aprofile rename <harness>/<name> <new-name>` | Rename a profile, moving its file, config dir and imported credential files together (references into that dir follow). Refused while the profile runs; where aprofile cannot check that, it asks first. `--force` skips both. |
| `aprofile remove <harness>/<name>` | Remove a profile. `--purge` also deletes its config dir and the credential files `import` copied for it (after confirmation). |
| `aprofile sync` | Write one wrapper per profile, prepare each config dir for its share level, place hook sets, publish the registry, and manage the PATH block. Idempotent. Removes temp entries (`.aprofile-tmp-*`, `.aprofile-new-*`) an interrupted aprofile write left in a config dir once they (and, for a directory, everything in it) are older than a minute, and counts each removal as a change; an entry that an interrupted directory swap left only in its `.<entry>.aprofile-new-*-old` temp is renamed back instead, and a temp entry it cannot remove or restore is a problem. The summary counts problems (`0 changes, 2 problems (see above)`); a run with problems is never reported as up to date. `--fix-links` repairs leaking links, a linked directory above entries included, `--relink` restores links a harness replaced with a real file. After the registry write it runs every configured export target (see below), a no-op sync included; `--dry-run` runs none. `--export <target>` runs only that target and never limits what the sync rebuilds. |
| `aprofile export <target>` | Print the export document a sync would send that target: a versioned JSON of the profiles marked for it (nothing else), for any target name, configured or not. Pipe it to an adapter, or use it to inspect what the launcher integration will see. |
| `aprofile login <harness>/<name>` | Run the harness's own login flow with the profile's environment: the definition's `login_command` (`claude auth login`, `codex login`, `opencode auth login`; pi starts a session where you run `/login`), or the exec hook's `login` operation when the definition declares one. Before the flow starts, it places the launch settings the profile folder carries, as `sync` does, and names each change (a replaced entry of your own by name, never its value); when they cannot be placed, the login does not start and the error names the problem and `aprofile sync`. |
| `aprofile copy <h>/<n> <h>/<n>` | Copy a profile within or across harnesses, converting MCP servers. `--overwrite` replaces an existing target's copied parts: it backs up what it replaces under `<data dir>/backups/` and asks first, and in a non-interactive run it requires `--yes` and exits with code 3 without it. `--adopt` reuses a leftover config dir; `--auth-key env:NAME` supplies the key a cross-harness target's auth kind needs. The target is in no history group unless `--group` names one of its harness; copy never carries history. |
| `aprofile mcp list <h>/<n>` / `mcp copy <from> <to> [server...]` | Inspect or copy MCP servers. |
| `aprofile harness list` / `harness show <name>` | Inspect the effective harness definitions, the origin of each field and rule, and what each share level shares. |
| `aprofile harness classify <harness> <entry> --as <category>` | Classify one entry in `harnesses.d`, merged with the built-in rules. |
| `aprofile settings pull <h>/<n> [key...]` | Refresh a `content` profile's settings from the default setup (merge, or `--replace`). Entries aprofile placed itself are no difference, so when nothing else differs the command says there is nothing to change and neither asks nor backs up. A note tells you when a key command comes along without its endpoint, or when a hand-written endpoint is emptied. |
| `aprofile hook-sets list\|show\|import\|reapply` | Manage the hook-set library. |
| `aprofile hook-sets decline\|undecline <harness>/<name>` | Record or take back that a default-setup hook entry is intentionally absent from one profile (`--event`, `--matcher`, `--command`). |
| `aprofile help sharing` | The share-level guide in the terminal. |
| `aprofile registry path` | Print the registry location. Each registry entry carries `harness`, `name`, `label`, `color`, `icon`, `auth_kind`, `model` (the profile's configured model, `""` when unset; added at format version 1), `primary`, `config_dir`, `wrapper_path`, `share`, `history_group`, and additively `export_to`, `yolo` and `flavors` (`name`, `label` and the effective `yolo` each; spec 008). |
| `aprofile import cc-deck` | One-time import of existing cc-deck profiles (never modifies cc-deck files). The report, `--dry-run` included, names each credential file it copies from outside cc-deck's own folders (path only). A cc-deck `backend` maps to environment variables through the harness definition's `backends` block; a profile with a backend the definition does not declare is skipped. |
| `aprofile doctor` | Check for configuration problems (see below). |
| `aprofile ui` | Browse and edit profiles interactively. |

Every operation is available as a non-interactive command. The interactive UI is a convenience layer over those same operations, so anything you can do in the UI you can also script. Commands that list or show data support `--json`, and so does `sync` (with or without `--dry-run`); every JSON document carries a `format_version`. Colored, icon-rich output is used on a terminal and falls back to plain text when stdout is not a terminal or `NO_COLOR` is set.

Only `sync` writes or removes wrappers. After `add`, `edit`, `rename`, `copy`, `remove` or `import`, the affected wrappers are stale until the next `sync`; `list`, `show` and `doctor` report them as such. After `remove` or `rename` the old wrapper stays on `PATH` until the next `sync` removes it, and both commands say so. `list` prints one line about wrappers that carry the aprofile marker but belong to no profile, and `doctor` reports each of them as a problem with the fix `aprofile sync`.

Wrapper names (`<wrapper_prefix>-<name>`) are unique: `add`, `rename`, `copy` and `import` refuse a profile whose wrapper name another profile already has and name that profile. Two harness definitions that declare the same `wrapper_prefix` are reported as a definition error.

## Export targets

Profiles can push to tools that read Corgi-style account inventories, and to anything else that
can consume a document from stdin. A profile is marked with one or more target names
(`aprofile edit <harness>/<name> --export-to <target>`), and `settings.yaml` maps each name to
the command that does the pushing, as an argument array:

```yaml
exports:
  corgi:
    - /absolute/path/to/corgi-extensions/bin/corgi-aprofile-export
```

After every registry write of a `sync` (a no-op sync included; a `--dry-run` never), aprofile
runs every configured target once, feeding it a versioned JSON document of the profiles marked
for it: identity, label, absolute config dir and wrapper path, the profile's yolo, and each
flavor's name, label and effective yolo (the wrapper applies the flavor itself through
`APROFILE_FLAVOR`). The document is deterministic, carries no secrets and no fields a target
must not see, and `aprofile export <target>` prints exactly the bytes the automatic run sends.
aprofile attaches no meaning to a target name and ships no target command; the adapter that
translates the document into a tool's own format lives with that tool's glue (the Corgi adapter
in corgi-extensions is the first). Commands that fail, cannot start or hang (30-second
timeout) print a warning naming the target and never change the aprofile command's exit
status; the other targets still run. `aprofile sync --export <target>` runs one target by
hand, and `doctor` reports markers without a configured command and malformed `exports`
entries. The full contract, for adapter authors, is
`specs/008-corgi-account-inventory/contracts/export-targets.md`.

## Secret references

aprofile never writes a secret value into any artifact it generates (wrappers, the registry, the profile store, harness definitions, command output or `--json`). Secrets are stored as references and resolved only when a wrapper runs:

- `env:NAME` reads the secret from an environment variable at launch.
- `file:/absolute/path` reads the first line of a file at launch.

Auth options accept only references. A value that looks like a secret (a known token prefix such as `sk-`, `ghp_` or `xox`, or a long value with no spaces) is rejected with a message asking for a reference. If a reference cannot be resolved at launch, the wrapper stops with a message naming the profile and the reference, and never starts the harness.

aprofile copies secret values only verbatim and with a warning: into credentials-layer files, into a profile's own settings copy or seeded MCP file (`config.toml`, pi's `agent/mcp.json`) when the default setup's file holds them, into the target of a same-harness `copy`, which carries the owned layer verbatim (including tokens a harness wrote into MCP server env or headers) and names each secret-looking value in its report (a cross-harness `copy` and `mcp copy` drop such values instead), and into the backups that `import`, `copy --overwrite`, level changes, `settings pull`, `sync --relink` and `hook-sets reapply` make. Backups are written with private permissions under `<data dir>/backups/`. Never commit an MCP configuration file that embeds a token; keep such files out of version control and use references instead.

## Harness definitions and the exec hook

All per-harness knowledge lives in definition records, not in code that branches on a harness name. Built-in definitions are embedded in the binary; you can add a harness or override individual fields of a built-in by dropping a file into `<config dir>/aprofile/harnesses.d/`. A file whose `name` matches a built-in overrides only the fields it sets: maps merge by key, scalars and lists replace, and an explicit null removes an inherited entry. Two lists are exceptions. `classification` merges by `entry`, so one added rule does not need a copy of the built-in list, and `{ entry: X, layer: null }` removes a rule. `auth_kinds` merges by `name`: an entry naming a built-in kind merges into it field by field, so `{ name: api-key, folder_key: false }` keeps the kind's variables and only moves its key to the wrapper, and an entry with a new name adds a kind. The slice one layer `shared` still loads in user files, read as `content`, and `doctor` reports it.

A definition's `config_patches` list sets keys in a JSON or TOML file of the profile config dir on every `sync`: `{ file: settings.json, merge: { env: { FOO: "1" } } }`. A patch merges nested maps key by key and leaves every other key as it was; it never removes a key, never creates an absent file, and never writes through a link, so a file linked to the default setup is reported and left alone. A file is rewritten only when a patched value differs (keeping its mode), and `sync` lists each patch it applied with the keys it set. TOML files are re-encoded when a patch changes them, so their comments are lost.

A definition also declares, as data, how the harness takes a flavor's settings: `flavor_model_arg` lists the options that carry a flavor's model (with `{model}` or `{model:toml}` once; a launch argument wins over a model the folder or a variable carries), `effort_arg` the options that carry an effort (with `{effort}` or `{effort:toml}` once) and `effort_values` the values the harness accepts, and `yolo` its full bypass mode: `args` (the options the wrapper adds), `permission_options` (the caller options that already set the permission mode: the yolo option and its aliases, and options that choose another mode such as an approval policy, a sandbox or a permission mode; when one of the caller's arguments is such an option, exactly or for a long option as `--option=value`, the wrapper adds no yolo option; the first of `args` when left out, required when `args` has more than one entry) and `description` (what yolo does, shown by `show` and `copy`). A harness without one of them cannot take that setting; adding it in `harnesses.d` is enough to support it. The built-in Claude Code and Codex definitions declare all of them; OpenCode and Pi declare none.

A definition's `backends` block tells `import cc-deck` which environment each cc-deck model backend implies, for example Claude Code's `vertex: { env: { CLAUDE_CODE_USE_VERTEX: "1", ANTHROPIC_VERTEX_PROJECT_ID: "{project}", CLOUD_ML_REGION: "{region}" }, credentials_var: GOOGLE_APPLICATION_CREDENTIALS }`. Values may use the `{project}` and `{region}` placeholders, filled from the cc-deck profile; `credentials_var` receives the profile's credentials file. To import a backend the built-in does not know, add it in `harnesses.d`.

For behavior a definition cannot express, aprofile calls an executable named `aprofile-harness-<name>` on `PATH` with the operation as its only argument, passing `key=value` lines on standard input and reading `key=value` lines from standard output. Every call receives `harness`, `profile` and `config_dir`.

| Operation | Called by | Extra input | Output |
|-----------|-----------|-------------|--------|
| `env` | `sync`, when rendering the wrapper; `login`, for the same environment; `list`, `show` and `doctor`, to tell whether the wrapper is stale | `auth_kind`, `model`, `endpoint` | any `VAR=value` (secrets must be references) |
| `pre-launch` | the wrapper, before it replaces itself | none | none (exit status only) |
| `write-config` | `sync`, after preparing the config dir | `auth_kind`, `model`, `endpoint` | `changed=true` or `changed=false` |
| `auth-status` | `show`, `doctor` | `auth_kind` | `status=` one of `ok`, `missing`, `unknown`, plus optional `detail` |
| `login` | `login` | `auth_kind` | none (interactive) |

The extra inputs `auth_kind`, `model` and `endpoint` are sent only when the profile sets them; a missing key means unset. aprofile calls only the operations the definition lists. The `login` hook's output goes straight to the terminal (it reads keyboard input from `/dev/tty`); when it exits 64 or is not installed, `aprofile login` falls back to the definition's `login_command`. Exit status 64 means "not supported" and is treated as a no-op. Any other non-zero exit, output that is not `key=value` lines or more than 1 MiB of it, or a timeout (ten seconds, except `login` and `pre-launch`) aborts the command with an error naming the hook and operation. A timeout kills the hook with every process it started, and an operation that timed out is not called again in the same command, so `list` or `doctor` over many profiles waits for a hanging hook once. `list` shows the wrapper status `unknown` when the `env` operation fails and prints the reason once per harness on standard error.

When the definition declares an operation but `aprofile-harness-<name>` is not on `PATH`: for `env`, `sync` reports a problem once for the harness and keeps the old wrappers of its profiles, and `login` fails; for `pre-launch`, the wrapper stops before the harness starts (exit 127) and `sync` notes the missing hook once per harness. For `write-config`, `sync` notes it once per harness and carries on; `show` reports `auth-status` as not installed; `login` falls back to `login_command`. `write-config` is not called under `sync --dry-run`, and only `changed=true` counts as a change.

## Authoring hook sets

Hook sets keep hooks in one place and let each profile pick the ones it uses. Each set is one file in `<config dir>/aprofile/hooks.d/<name>.yaml` with a body per harness, in that harness's own hook format (aprofile never translates hooks between harnesses):

```yaml
name: jira
description: Link Jira keys in tool output
every_profile: false
bodies:
  claude:
    PostToolUse:
      - matcher: Bash
        hooks: [{ type: command, command: ~/.local/share/hooks/jira-link.sh }]
  opencode:
    files: [jira-link.ts]      # in hooks.d/files/jira/, linked into the profile
```

```sh
aprofile hook-sets import claude --name base       # start from your existing hooks
aprofile edit claude/work --hook-sets base,jira    # attach by name
aprofile edit claude/work --exclude-hook-sets rtk  # skip an every-profile set
aprofile sync                                      # places, updates and removes managed entries
aprofile hook-sets list
```

A set marked `every_profile: true` applies to every `content` profile of the harnesses it has a body for; a `none` profile gets only the sets it names, and an `all` profile uses the hooks of the default setup and cannot attach sets. `sync` records a fingerprint of every hook entry it places, so it updates and removes only those. Entries you or another tool add are never touched. When you edit a managed entry by hand, `sync` leaves it alone and reports it; `aprofile hook-sets reapply <profile>` restores the set's version: `--dry-run` shows the change, and the command backs the file up and asks before writing.

`doctor` also looks the other way: for every `content` profile it compares the default setup's hooks with what the profile has. A default-setup hook entry (event, matcher and command together) that is neither in the profile's own hook location nor placed by an applying hook set is reported as information, once per profile, with a fix line you can paste into a shell. Two ways to react:

```sh
# the hook should not reach this profile: record the decision, and doctor goes quiet
aprofile hook-sets decline claude/work --event PreToolUse --matcher Bash --command 'rtk proxy "$@"'

# it should reach the profile: put the entry into a hook set that applies to it, then
aprofile sync
```

A decline silences that one finding for that one profile; it never blocks `sync`, which still places the entry when a set carries it. Declines are stored in the profile file next to `hook_sets` (`aprofile show` lists them, `copy` carries them within the same harness and drops them across harnesses). `doctor` keeps the record honest: a decline that went stale (the default setup no longer holds the entry) or moot (the entry is covered now, or the profile can no longer receive the finding) is reported with `aprofile hook-sets undecline` and the same flags as its fix, which is also the plain way to take a decline back.

Two alternatives need no hook set:

- Guard inside the hook script on `APROFILE_NAME` or `APROFILE_SHARE`, for example `[ "$APROFILE_NAME" = work ] || exit 0`. Every wrapper sets both.
- For larger bundles, enable a plugin per profile. At `content` and `none` the enabled plugin set lives in each profile's own settings, so enabling a plugin affects that profile only; at `all` it is shared with the default setup.

## doctor

`aprofile doctor` (with `--json`) checks: the bin dir is on `PATH`; wrapper shadowing by a same-named executable earlier on `PATH`; stale or missing wrappers; missing harness binaries; unclassified config-dir entries (aprofile's own temp entries from an interrupted write are not entries and are never reported); state or credentials entries that are links; a directory above entries that is a link (fix: `aprofile sync --fix-links`); linked entries a harness replaced with a real file; managed hook entries edited by hand; hook sets that are referenced but missing, and scripts they reference that do not exist; deprecated `shared` rules and catch-all rules in user definitions; invalid definitions and hook sets; references that cannot be resolved now; a declared exec hook that is not on `PATH` (once per harness); a failing exec-hook `env` operation; the exec-hook `auth-status` result where a hook implements it; wrappers that carry the aprofile marker but belong to no profile (fix: `aprofile sync`); a profile whose auth kind its harness definition does not declare; a model or endpoint on a harness that cannot carry it; a profile folder whose placed launch entries are stale (fix: `aprofile sync`); launch entries in a settings file that aprofile did not place (fix: remove the entry or set it on the profile); a profile marked for an export target that settings do not configure and an `exports` entry that is not an argument array (fix: add or correct the `exports.<name>` entry). As information it reports whether each profile folder is self-contained and names each wrapper-only setting with its reason, and it lists `content` profiles whose settings differ from the default setup, seeded mixed-file keys that differ from the default setup, undeclared mixed-file keys of the default setup (once per harness, names only, never values), `$HOME` escapes, default-setup entries that no profile borrows because they are unclassified, default-setup hook entries a `content` profile neither holds nor gets from an applying hook set (with a paste-ready `aprofile hook-sets decline` fix line and the accept path through a hook set), and declines that went stale or moot (with a paste-ready `aprofile hook-sets undecline` fix line). Each finding names the affected profile, if any, its severity (`problem` or `info`) and a fix. The exit status counts problems only.

## Platforms

aprofile runs on Linux and macOS and follows the XDG base directories with the usual fallbacks (`~/.config`, `~/.local/share`, `~/.local/state`) on both. Inside a profile session whose wrapper redirects an XDG variable into the profile (OpenCode does), aprofile ignores that redirected value and uses the fallback, so its own config stays where it was. The test suite runs on both platforms and never reads or writes the real home directory of the user running it.
## Maintaining the guide

Edit the guide introduction in [guide/docs/README.md](guide/docs/README.md). The repository's root README is generated from that page with adjusted links and a link to this document. From the repository root, refresh it with:

```sh
make -C docs/guide readme
```

The guide's `make check` verifies that the generated README is up to date.

## Licensing

No project license is currently declared in this repository.
