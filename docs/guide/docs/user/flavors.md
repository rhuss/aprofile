# Start a profile in named variants

<!-- Sources:
aprofile:specs/007-profile-flavors/spec.md
aprofile:internal/cli/flavor.go
aprofile:internal/wrapper/wrapper.go
aprofile:internal/harness/builtin/claude.yaml
aprofile:internal/harness/builtin/codex.yaml
-->

A profile normally starts its harness one way: one model, the harness's own effort default and its own permission prompts. A flavor is a named variant of a profile. `deep` can start the same account on the strongest model at high effort, while `quick` starts it on a cheap model at low effort. A profile also has a yolo setting that skips the harness's permission prompts. The commands below assume `claude/work` exists and that you are in the repository checkout root; run `./bin/aprofile` to use the manager.

The profile's wrapper applies flavors and yolo. aprofile never writes them into the harness's own settings files, so a start that bypasses the wrapper (for example a tool that sets only `CLAUDE_CONFIG_DIR`) uses neither.

## Add a flavor and start it

1. Add a flavor with the settings it overrides:

   ```sh
   ./bin/aprofile flavor add claude/work deep --model opus --effort high
   ```

   Check: the command prints `added flavor deep to claude/work (run: aprofile sync)`.
   <!-- expect: exit 0 -->

2. Regenerate the wrapper. Flavor commands change only the profile, and only `sync` writes wrappers:

   ```sh
   ./bin/aprofile sync
   ```

   Check: sync finishes without problems.
   <!-- expect: exit 0 -->

3. Start the flavor by setting `APROFILE_FLAVOR` for the wrapper:

   ```sh
   APROFILE_FLAVOR=deep claude-work
   ```

   Check: Claude Code starts with `--model opus --effort high`, followed by any arguments you pass. Without the variable, `claude-work` starts the same way it did before you added the flavor.

A flavor can set a model (`--model`), an effort (`--effort`), yolo (`--yolo` or `--no-yolo`) and environment variables (`--env NAME=env:SOURCE`, `--env NAME=file:/abs/path` or `--env-literal NAME=VALUE`, with the same rules as a profile's `--env`). It has to set at least one of them. Whatever it leaves out comes from the profile: the profile's model, the harness's own effort, the profile's yolo setting and the profile's environment.

Flavor names follow the profile name rule: lowercase letters, digits and hyphens, starting with a letter. The name `default` is reserved. `APROFILE_FLAVOR=default` starts the profile without flavor overrides, as an unset or empty `APROFILE_FLAVOR` does.

Each harness receives the settings in its own form, so you never type its option names:

| Setting | Claude Code | Codex CLI |
| --- | --- | --- |
| Model | `--model <m>` | `-m <m>`, in place of the profile's `-c model="..."` |
| Effort | `--effort <e>` with `low`, `medium`, `high`, `xhigh` or `max` | `-c model_reasoning_effort="<e>"` with `none`, `minimal`, `low`, `medium`, `high` or `xhigh` |
| Yolo | `--dangerously-skip-permissions` | `--dangerously-bypass-approvals-and-sandbox` |

The wrapper puts its options before your own arguments, in the order yolo, model, effort. A flavor's model also wins over a model the profile folder carries, such as the one in Claude Code's `settings.json`. OpenCode and Pi take none of these settings, and `flavor add` refuses them for those harnesses.

## Turn on yolo

Yolo is each harness's full bypass mode. Claude Code skips every permission prompt. Codex CLI also drops its sandbox, which matches Corgi's yolo.

1. Turn yolo on for every start of a profile:

   ```sh
   ./bin/aprofile edit claude/sandbox --yolo
   ```

   Check: the command prints `updated profile claude/sandbox (run: aprofile sync)`.

2. To keep the prompts on a profile but skip them now and then, add a yolo flavor instead:

   ```sh
   ./bin/aprofile flavor add claude/work yolo --yolo
   ```

3. On a yolo profile, add a flavor for the occasional run with prompts, then sync:

   ```sh
   ./bin/aprofile flavor add claude/sandbox careful --no-yolo
   ./bin/aprofile sync
   ```

   Check: `APROFILE_FLAVOR=careful claude-sandbox` starts without `--dangerously-skip-permissions`.

A flavor's explicit `--no-yolo` wins over the profile's yolo. A flavor that does not mention yolo follows the profile. To turn the profile's yolo off, run `./bin/aprofile edit <harness>/<name> --no-yolo`. Yolo off only means the wrapper adds no bypass option; the harness's own settings, such as a default permission mode in its settings file, can still skip prompts.

If you or a launcher choose the permission mode on the command line, the wrapper adds no yolo option for that start. These options count:

| Harness | Options that set the permission mode |
| --- | --- |
| Claude Code | `--dangerously-skip-permissions`, `--permission-mode` |
| Codex CLI | `--dangerously-bypass-approvals-and-sandbox` and its alias `--yolo`, `-a` and `--ask-for-approval`, `-s` and `--sandbox`, `--full-auto`, `--approve-for-me` |

A long option also counts in its `--option=value` form, for example `--permission-mode=plan`. A short option counts only on its own: write `-a never`, not `-anever`. Arguments after `--` are operands and do not count.

So on a yolo profile, `codex-work -a on-request` runs with approvals. Codex CLI refuses its bypass option next to an approval policy, and it refuses the option twice, so adding it would stop the start. On a yolo Claude Code profile, `claude-work --permission-mode plan` starts in plan mode, because the mode you pass wins over the profile's yolo.

Check: on a Codex CLI profile with yolo on, `codex-work -a on-request` starts and asks before it runs commands.

## Manage flavors

Change flavors from the command line and check the result with `show`:

```sh
./bin/aprofile flavor list claude/work
./bin/aprofile flavor edit claude/work deep --effort xhigh
./bin/aprofile flavor edit claude/work deep --unset model
./bin/aprofile flavor remove claude/work quick
./bin/aprofile show claude/work
```

- `flavor list` prints each flavor with only the settings it sets. Add `--json` for machine-readable output.
- `flavor edit` changes only the settings you pass. `--unset model`, `--unset effort` and `--unset yolo` hand a setting back to the profile, and `--unset-env NAME` removes one variable. An edit that would leave the flavor empty is refused; remove the flavor instead.
- `show` prints the profile's yolo setting and its flavors, and notes that they apply only through the wrapper.
- Every change ends with `(run: aprofile sync)`. Until you run it, `doctor` reports the wrapper as stale.

A flavor variable cannot use a name aprofile manages for the profile: the profile's own variables, the harness's config-folder, model, endpoint and auth variables, its provider switches, `HERDR_AGENT`, `PATH`, `HOME` and any `APROFILE_*` name. A flavor therefore cannot switch the provider or the endpoint.

`./bin/aprofile ui` offers the same operations: a yolo toggle in the profile form, and a flavors action (key `f`) to add, edit and remove flavors.

Check: `./bin/aprofile flavor list claude/work` lists the flavors you kept.

## When the flavor name is unknown

The wrapper checks `APROFILE_FLAVOR` before anything else. An unknown name stops the start with exit status 2; the wrapper never falls back to a plain start:

```text
aprofile: profile claude/work has no flavor 'dep'; its flavors: deep, quick (after changing flavors, run: aprofile sync)
```

A flavor you added but have not synced yet is unknown to the wrapper, which is why the message mentions `aprofile sync`.

## Nested starts and the environment contract

The wrapper consumes `APROFILE_FLAVOR`, so neither the harness nor the processes it starts see it. While a flavor applies, the wrapper sets two contract variables:

- `APROFILE_ACTIVE_FLAVOR`: the name of the applied flavor, for status lines and tools.
- `APROFILE_FLAVOR_VARS`: the names of the flavor's variables, set only when it has any.

Both are absent when no flavor applies. When an agent session started with a flavor runs another profile's wrapper, that wrapper clears the variables `APROFILE_FLAVOR_VARS` names and both contract variables, and an `env:` reference of the nested profile does not read them either, so the flavor does not leak into the nested start. `aprofile login` ignores flavors and yolo.

## After an upgrade

Wrappers written by an older aprofile do not know about flavors. Run `./bin/aprofile sync` after upgrading, and again after every flavor or yolo change.

Check: `./bin/aprofile doctor` reports no stale wrapper.
