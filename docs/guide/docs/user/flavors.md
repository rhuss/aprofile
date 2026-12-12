# Start a profile in named variants

<!-- Sources:
aprofile:specs/007-profile-flavors/spec.md:17-34,45-46,50-52,55-61,65-68,88-99,103-109,113-129,301-310,319-321,333,341-466
aprofile:internal/cli/flavor.go:20-32,46-65,80-92,128-181,228-273,310-325,330-451,498-539,541-646
aprofile:internal/wrapper/wrapper.go:91-129,131-196,207-247,263-295,304-328
aprofile:internal/wrapper/fit.go:124-195
aprofile:internal/harness/builtin/claude.yaml:46-62
aprofile:internal/harness/builtin/codex.yaml:18-45
aprofile:internal/cli/list_show.go:548-590
aprofile:internal/cli/edit.go:252-260,378
aprofile:internal/profile/profile.go:250-256
aprofile:internal/secret/secret.go:84-125
aprofile:docs/README.md:77,87-90,120,126-131,141
aprofile:specs/007-profile-flavors/review-findings.md:261-266
-->

A profile normally starts its harness one way: one model, the harness's own effort default and its own permission prompts. A flavor is a named variant of a profile. You can keep `deep` for the strongest model at high effort and `quick` for a cheap model at low effort, then pick one when you start the profile. A profile also has a yolo setting that starts its harness in the full bypass mode, with no permission prompts.

The profile's wrapper applies flavors and yolo. aprofile never writes them into the harness's own settings files, so only a start through the wrapper uses them. A tool that starts the profile from its config folder alone, such as Corgi, gets neither.

The commands below assume `claude/work` exists and that you are in the repository checkout root, as [Get started](getting-started.md) sets up; run manager commands as `./bin/aprofile`. If you renamed the profile in [Manage profiles](manage-profiles.md), use `claude/team` instead.

## Add a flavor and start it

1. Add a flavor with the settings it overrides:

   ```sh
   ./bin/aprofile flavor add claude/work deep --model opus --effort high
   ```

   Check: the command prints `added flavor deep to claude/work (run: aprofile sync)`.
   <!-- expect: contains "added flavor deep to claude/work (run: aprofile sync)" -->

2. Regenerate the wrapper. Flavor commands change only the profile, and only `sync` writes wrappers:

   ```sh
   ./bin/aprofile sync
   ```

   Check: `sync` finishes without problems.
   <!-- expect: exit 0 -->

3. Start the flavor by setting `APROFILE_FLAVOR` for the wrapper:

   ```sh
   APROFILE_FLAVOR=deep claude-work
   ```

   Check: Claude Code starts with `--model opus --effort high` before your own arguments. Without the variable, `claude-work` starts the same way it did before you added the flavor.

A flavor can set a model (`--model`), an effort (`--effort`), yolo (`--yolo` or `--no-yolo`) and environment variables (`--env NAME=env:SOURCE`, `--env NAME=file:/absolute/path`, or `--env-literal NAME=VALUE`). These take the same forms as a profile's `--env` and `--env-literal`: a `file:` path is absolute, and a value that looks like a secret needs a reference. It has to set at least one of them. Whatever it leaves out comes from the profile: the profile's model, the harness's own effort, the profile's yolo setting and the profile's environment.

Flavor names follow the profile name rule: lowercase letters, digits and hyphens, starting with a letter, ending with a letter or digit, at most 64 characters. The name `default` is reserved. `APROFILE_FLAVOR=default` starts the profile without flavor overrides, as an unset or empty `APROFILE_FLAVOR` does.

Each harness receives the settings in its own form, so you never type its option names:

| Setting | Claude Code | Codex CLI |
| --- | --- | --- |
| Model | `--model <m>` | `-m <m>`, in place of the profile's `-c model="..."` |
| Effort | `--effort <e>` with `low`, `medium`, `high`, `xhigh` or `max` | `-c model_reasoning_effort="<e>"` with `none`, `minimal`, `low`, `medium`, `high` or `xhigh` |
| Yolo | `--dangerously-skip-permissions` | `--dangerously-bypass-approvals-and-sandbox` |

The wrapper puts its options before your own arguments, in the order yolo, model, effort. A flavor's model also wins over a model the profile folder carries, such as `ANTHROPIC_MODEL` in Claude Code's `settings.json`. OpenCode and Pi declare none of these settings, so `flavor add` refuses a model, an effort or a yolo setting for them; a flavor that sets only variables still works.

## Turn on yolo

Yolo is each harness's full bypass mode. Claude Code skips every permission prompt. Codex CLI also drops its sandbox, which matches Corgi's yolo.

1. Turn yolo on for every start of a profile:

   ```sh
   ./bin/aprofile edit claude/work --yolo
   ```

   Check: the command prints `updated profile claude/work (run: aprofile sync)`.
   <!-- expect: contains "updated profile claude/work (run: aprofile sync)" -->

2. To keep the prompts on a profile but skip them now and then, add a yolo flavor instead:

   ```sh
   ./bin/aprofile flavor add claude/work yolo --yolo
   ```

   Check: the command prints `added flavor yolo to claude/work (run: aprofile sync)`.
   <!-- expect: contains "added flavor yolo to claude/work (run: aprofile sync)" -->

3. On a yolo profile, add a flavor for the occasional run with prompts, then sync:

   ```sh
   ./bin/aprofile flavor add claude/work careful --no-yolo
   ./bin/aprofile sync
   ```

   Check: `APROFILE_FLAVOR=careful claude-work` starts without `--dangerously-skip-permissions`.

A flavor's explicit `--no-yolo` wins over the profile's yolo. A flavor that does not mention yolo follows the profile. To turn the profile's yolo off, run `./bin/aprofile edit <harness>/<name> --no-yolo`. Yolo off only means the wrapper adds no bypass option; the harness's own settings, such as a default permission mode in its settings file, can still skip prompts.

OpenCode and Pi declare no yolo option. `--yolo` is refused for them, while `--no-yolo` always works to clear a stored setting.

If you or a launcher choose the permission mode on the command line, the wrapper adds no yolo option for that start. These options count:

| Harness | Options that set the permission mode |
| --- | --- |
| Claude Code | `--dangerously-skip-permissions`, `--permission-mode` |
| Codex CLI | `--dangerously-bypass-approvals-and-sandbox` and its alias `--yolo`, `-a` and `--ask-for-approval`, `-s` and `--sandbox`, `--full-auto`, `--approve-for-me` |

A long option also counts in its `--option=value` form, for example `--permission-mode=plan`. A short option counts only on its own: write `-a never`, not `-anever`. Arguments after `--` are operands and do not count.

So on a yolo profile, `codex-work -a on-request` starts with the approval policy you pass instead of the bypass. Codex CLI refuses its bypass option next to an approval policy, and it refuses the option twice, so adding it would stop the start. On a yolo Claude Code profile, `claude-work --permission-mode plan` starts in plan mode, because the mode you pass wins over the profile's yolo.

## Manage flavors

Change flavors from the command line and check the result with `show`:

```sh
./bin/aprofile flavor list claude/work
./bin/aprofile flavor edit claude/work deep --effort xhigh
./bin/aprofile flavor edit claude/work deep --unset model
./bin/aprofile flavor remove claude/work yolo
./bin/aprofile show claude/work
```

- `flavor list` prints each flavor with only the settings it sets, sorted by name. Add `--json` for machine-readable output.
- `flavor edit` changes only the settings you pass. `--unset model`, `--unset effort` and `--unset yolo` hand a setting back to the profile, and `--unset-env NAME` removes one variable. An edit that would leave the flavor with nothing set is refused and points to `flavor remove`.
- `show` prints the profile's yolo setting and its flavors, and notes that they apply only through the wrapper.
- Every change ends with `(run: aprofile sync)`. Until you run it, `doctor` reports the wrapper as stale.

A flavor variable cannot use a name aprofile manages for the profile. That covers the profile's own variables, the harness's config-folder, model, endpoint and auth variables, the names its definition clears, `HERDR_AGENT`, `PATH`, `HOME`, names starting with `_aprofile_`, any `APROFILE_*` name, and the environment variable a key reference reads. A flavor therefore cannot switch the provider or the endpoint.

`./bin/aprofile ui` offers the same operations: a yolo toggle in the profile form, and a flavors action (key `f`) to add, edit and remove flavors.

Check: `flavor list` still lists the flavor you kept.

```sh
./bin/aprofile flavor list claude/work
```
<!-- expect: contains "deep" -->

## When the flavor name is unknown

The wrapper checks `APROFILE_FLAVOR` before anything else. An unknown name stops the start with exit status 2, and the wrapper never falls back to a plain start. For a profile with flavors `deep` and `quick`, the message looks like this:

```text
aprofile: profile claude/work has no flavor 'dep'; its flavors: deep, quick (after changing flavors, run: aprofile sync)
```

A flavor you added but have not synced yet is unknown to the wrapper, which is why the message mentions `aprofile sync`.

Check: the wrapper stops with exit status 2.

```sh
APROFILE_FLAVOR=dep claude-work
```
<!-- expect: exit 2 -->

## Nested starts and the environment contract

The wrapper consumes `APROFILE_FLAVOR`, so neither the harness nor the processes it starts see it. While a flavor applies, the wrapper sets two contract variables:

- `APROFILE_ACTIVE_FLAVOR`: the name of the applied flavor, for status lines and tools.
- `APROFILE_FLAVOR_VARS`: the names of the flavor's variables, set only when it has any.

Both are absent when no flavor applies. When an agent session started with a flavor runs another profile's wrapper, that wrapper clears the variables `APROFILE_FLAVOR_VARS` names and both contract variables. An `env:` reference of the nested profile does not read them either, so the flavor does not leak into the nested start. `aprofile login` ignores flavors and yolo.

## After an upgrade

Flavors and yolo are written into the wrapper by `sync`, and only `sync` writes or removes wrappers. A wrapper therefore keeps the script it was generated with until the next `sync`. A wrapper written before flavors existed ignores `APROFILE_FLAVOR`, so `APROFILE_FLAVOR=deep claude-work` starts the plain profile until you sync. Run `./bin/aprofile sync` after upgrading aprofile, and again after every flavor or yolo change.

> [!WARNING]
> Do not save a profile that uses flavors or yolo with an older aprofile binary. When it saves the profile, it drops both settings.

Check: `doctor` reports no stale wrapper.

```sh
./bin/aprofile doctor
```
<!-- expect: not-contains "stale" -->
