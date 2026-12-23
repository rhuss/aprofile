# Register profiles with Corgi

<!-- Sources:
aprofile:README.md:82,90
aprofile:docs/README.md:21-28,89,113
aprofile:specs/001-aprofile-standalone-profile-cli/spec.md:402-409
aprofile:specs/004-corgi-integration/spec.md:16-20,73-80,84-85,110-112,155-157,160-184,188-207,225-226,243-244,262-283,308-333,349-373,377-382,385-399,412-415,478-483
aprofile:specs/004-corgi-integration/tasks.md:122
aprofile:specs/005-neutralize-provider-switches/spec.md:15-33,48-73,107-134,159-186,192-233,235-246,254-262,280-299
aprofile:specs/010-isolation-hardening/spec.md:243-333
aprofile:specs/007-profile-flavors/spec.md:338-346,389-397,403-419,441-453,461-464,499-507
aprofile:internal/harness/builtin/claude.yaml:10-13,25-45,47-62,68-107
aprofile:internal/harness/builtin/codex.yaml:10-12,15-46,48-55,57-66,73-79,94-97
aprofile:internal/launch/carrier.go:11-45,47-61,85-149,165-175,200-239,255-277
aprofile:internal/launch/plan.go:239-273
aprofile:internal/launch/apply.go:18-24,30-37,45-59
aprofile:internal/launch/report.go:36-85,87-123,125-154
aprofile:internal/cli/list_show.go:40-48,355-362,465-490,527-570
aprofile:internal/doctor/doctor.go:748-783
aprofile:internal/sync/sync.go:428-442,600-620
aprofile:internal/registry/registry.go:28-50
-->

Corgi, and any tool that starts an agent by setting only the harness's config-folder variable (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`), can launch an aprofile profile directly from its folder. `aprofile sync` writes each profile's launch settings into the harness's own files wherever the harness can read them there, so the folder carries its model, endpoint, literal extra variables and a command that reads the key. aprofile never runs, configures or writes into Corgi. Registration stays a one-time manual step that you do in Corgi itself. The commands below assume you are in the aprofile checkout root and use `./bin/aprofile`.

## Check which profiles launch from their folder

1. Bring every folder up to date.

   ```sh
   ./bin/aprofile sync
   ```

   Check: sync exits 0. When it places launch entries, it lists them (`settings.json: set env ANTHROPIC_MODEL`, `config.toml: set model_providers.<p>.auth`) and never prints a value.
   <!-- expect: exit 0 -->

2. Look at each profile's folder status. If you renamed `claude/work` in [Manage profiles](manage-profiles.md), use `claude/team` instead.

   ```sh
   ./bin/aprofile show claude/work
   ./bin/aprofile doctor
   ```

   Check: `folder:` says `self-contained`, `self-contained (needs NAME in the launching environment)`, or `not self-contained` with one `wrapper-only:` line per setting the folder cannot carry. `folder sync:` says `synced`.
   <!-- expect: exit 0 -->

## Register each profile

Use Corgi's own account command with the folder path from `aprofile show <harness>/<name>` (`config dir:`) or from the registry (`config_dir`). Replace the example profiles with your own names; the walkthrough has `claude/work`:

```sh
corgi account add claude work-deepseek --dir "$(./bin/aprofile show claude/work-deepseek --json | jq -r .config_dir)"
corgi account add codex work-glm --dir "$(./bin/aprofile show codex/work-glm --json | jq -r .config_dir)"
```

The registry (`./bin/aprofile registry path`) lists every profile with its `config_dir`, `label`, `color`, `icon` and `model`, plus its harness, name, auth kind, primary flag, wrapper path, share level and history group, so a script can register all of them from one file.

## Clean up old Corgi rows once

- Remove rows that point at old cc-deck folders and duplicate accounts with `corgi account remove`.
- Delete saved custom commands that started a wrapper or exported keys; the folder now carries those settings.
- Hide default rows that duplicate a named profile.

## What the folder blocks from the launching environment

A launching tool can carry stale exports, such as `CLAUDE_CODE_USE_VERTEX=1`, `ANTHROPIC_API_KEY` or `ANTHROPIC_BASE_URL` from an old shell. The wrapper clears these before it starts the harness. For a folder launch, `aprofile sync` writes an empty `env` entry into the profile's own `settings.json` for each provider switch and auth variable on Claude Code's clearing list and for the endpoint variable `ANTHROPIC_BASE_URL`. An empty entry neutralizes the exported value, so it has no effect. This applies to every Claude profile at share level `content` or `none`, whatever its auth kind, so a Claude subscription login stays on its login and its token does not go to an exported gateway.

Names the profile sets itself are left alone: its endpoint (`--endpoint`), its extra variables (a provider switch set with `--env` keeps its value), exec-hook variables and the token or key the wrapper supplies (`CLAUDE_CODE_OAUTH_TOKEN` of an `oauth-token` profile).

A value you wrote into the profile's `settings.json` by hand is emptied as well, unless the profile sets that variable. `sync` prints a note that names the variable and the command that keeps it, for the endpoint `./bin/aprofile edit claude/<name> --endpoint <url>`. Look for this note on the first sync after an upgrade if your default setup uses a gateway: a `content` profile started with a copy of those settings, and its gateway key goes to the default endpoint until you set the endpoint on the profile.

A login profile at share level `all` cannot get these entries, because its `settings.json` is the linked default setup, which aprofile never writes. Started from the folder alone, it inherits whatever provider switches and keys the launching tool exports. `show` lists `wrapper-only: auth-clearing` for it and `doctor` reports the gap as information. Start such a profile through its wrapper, or give it its own settings with `./bin/aprofile edit claude/<name> --share content` and run `./bin/aprofile sync`.

Codex needs no such entries: a Codex login profile started from `CODEX_HOME` alone ignores exported `OPENAI_API_KEY` and `OPENAI_BASE_URL`.

## What stays with the wrapper

Some settings cannot live in the folder. `show` and `doctor` name each one with the reason:

| Setting | Why it stays with the wrapper |
| --- | --- |
| An extra variable given as a reference (`env:`/`file:`) | Writing it into the folder would turn it into a literal secret |
| A Claude `oauth-token` key | The harness cannot read it through a key command |
| Any Claude Code setting of a profile at share level `all` | Its `settings.json` is linked to the default setup, which aprofile never writes (a Codex `config.toml` is never linked, so Codex keys stay in the folder) |
| Auth clearing of a Claude login profile at share level `all` (`auth-clearing`) | The linked `settings.json` cannot hold the empty entries that block exported provider switches and keys |
| A Codex key without a custom provider in `config.toml` | The folder has no provider block to carry it |
| A key read from a variable aprofile clears (`env:ANTHROPIC_AUTH_TOKEN`, `env:OPENAI_API_KEY`) | The folder would read an emptied variable |
| The Codex model | Codex saves `/model` picks into `config.toml`, so the wrapper passes `-c model="..."` instead |
| A variable from the exec hook's `env` operation | The hook's output is part of the wrapper that `sync` renders, so the folder never carries it |
| An extra variable named `PATH` (`bootstrap`) | The harness program is looked up with `PATH` before it starts, so a value in its own `settings.json` would come too late |
| Any setting of an OpenCode or pi profile | These harnesses read no launch settings from their folder |
| The profile's yolo setting | The wrapper adds the harness's yolo option at launch; aprofile never writes yolo into the harness's settings |
| Flavors | A start chooses a flavor with `APROFILE_FLAVOR`, which only the wrapper reads and never passes on |

A key referenced as `env:NAME` is carried by the folder, but the launching tool must have `NAME` in its environment.

Yolo and flavors apply only when a profile starts through its wrapper. `show` lists yolo as a `wrapper-only:` line and lists flavors apart from the folder verdict. A flavor's model takes effect through the wrapper even when the folder carries the profile's model, and the registry's `model` stays the profile's configured model. A launcher that wants a flavor starts the wrapper with `APROFILE_FLAVOR=<name>` set; see [Start a profile in named variants](flavors.md).

## Known differences

- Corgi's model column for a Claude folder reads the `model` key Claude Code writes on `/model` and can show a stale pick; the session itself starts on the profile's model.
- A Codex folder started without the wrapper follows the last saved `/model` pick, because aprofile passes the Codex model only as a launch argument.
- Tools started inside a session see `ANTHROPIC_BASE_URL` set to an empty string when the profile has no endpoint. The Anthropic Python SDK (checked with 2.24.0) then fails unless the caller passes a base URL; the TypeScript SDK uses its default. Set the endpoint on the profile if you run such tools: `./bin/aprofile edit claude/<name> --endpoint https://api.anthropic.com`.
- One-run changes go through the harness's own flags: `claude-work --model <m>`, `codex-work-glm -m <m>`. Exported `ANTHROPIC_MODEL` or `ANTHROPIC_BASE_URL` no longer override a profile.
