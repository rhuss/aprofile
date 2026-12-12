# CLI Contract: Profile Flavors and Yolo

All commands that change a profile print `... (run: aprofile sync)` and never write wrappers
(spec 001 FR-006b). Errors go to standard error with a non-zero exit status.

## Profile yolo

```text
aprofile add  <harness>/<name> ... [--yolo | --no-yolo]
aprofile edit <harness>/<name> [--yolo | --no-yolo]
```

- `--yolo` and `--no-yolo` together: refused.
- On a harness whose definition has no `yolo`: `--yolo` refused, `harness <h> has no yolo option; --yolo is not supported for it`; `--no-yolo` always works (clears a stored yolo).

## Flavor commands

```text
aprofile flavor add    <harness>/<name> <flavor> [--model M] [--effort E] [--yolo | --no-yolo]
                       [--env NAME=ref|value]... [--env-literal NAME=VALUE]...
aprofile flavor edit   <harness>/<name> <flavor> [same flags] [--unset model|effort|yolo]...
                       [--unset-env NAME]...
aprofile flavor remove <harness>/<name> <flavor>
aprofile flavor list   <harness>/<name> [--json]
aprofile flavor        (no subcommand: prints help)
```

`flavor add` and `flavor edit` check settings against the profile's harness definition and fail
without it (`unknown harness "<h>" (run: aprofile harness list)`). `flavor list` and `flavor
remove` need only the profile, so they work when the definition is gone (for example after its
`harnesses.d` file was removed).

Refusals (exit 1, message names the field or value):

| Case | Message (shape) |
|------|-----------------|
| flavor exists (`add`) | `profile <id> already has flavor <f>` |
| flavor missing (`edit`, `remove`) | `profile <id> has no flavor <f>` |
| bad name or `default` | `flavor name <f> must match ^[a-z][a-z0-9-]{0,62}[a-z0-9]$ and not be default` |
| nothing set (`add`) | `flavor <f> must set at least one of --model, --effort, --yolo/--no-yolo, --env` |
| everything unset (`edit`) | `flavor <f> must set at least one of --model, --effort, --yolo/--no-yolo, --env (use: aprofile flavor remove <id> <f>)` |
| `--yolo=false` or `--no-yolo=false` (also on profile `add` and `edit`) | `--<flag> takes no value; use --yolo to turn yolo on and --no-yolo to turn it off` |
| empty `--model` or `--effort` | `--<flag> needs a value` (`edit` adds `; to fall back to the profile, use --unset <field>`) |
| effort not listed | `effort <e> is not accepted by <harness>; accepted: low, medium, ...` |
| model, effort or yolo (`--yolo`, `--no-yolo`) the harness cannot take | `harness <h> has no flavor model/effort/yolo option; --<flag> is not supported for it` (`--unset yolo` always works) |
| taken variable name (FR-003 list, plus `PATH`, `HOME` and the `env:` source of a key reference, which the nested-start cleanup keeps) | `variable <N> is managed by aprofile for this profile (<source>); a flavor cannot set it` |
| set and unset of one field, unset of a field not set | `flavor <f>: --<field> and --unset <field> together` / `flavor <f> does not set <field>` |

`flavor list` text: one line per flavor, sorted by name, `<name>  model <m>, effort <e>, yolo on|off, env A, B`
(only the fields it sets). `--json`:

```json
{
  "format_version": 1,
  "profile": "claude/work",
  "flavors": [
    {"name": "deep", "model": "opus", "effort": "high", "yolo": null, "env": []}
  ]
}
```

`yolo` is `true`, `false` or `null` (not set); `env` entries use the `extra_env` JSON shape of
`show --json` (`name`, `kind`, `reference`; literal values withheld).

## edit --env

`aprofile edit <id> --env NAME=...` and `--env-literal NAME=...` are refused when a flavor of the
profile sets `NAME`: `variable <N> is set by flavor <f>; remove it there first`. A profile
variable may not use a flavor contract name (`APROFILE_FLAVOR`, `APROFILE_ACTIVE_FLAVOR`,
`APROFILE_FLAVOR_VARS`) on `add`, `edit` or load: `profile <id>: extra env "<N>" is reserved for
the flavor contract`. Nor may it use a name starting with `_aprofile_`, which the wrapper uses
for its own temporaries (a profile variable `_aprofile_flavor` would override the flavor
selection): `profile <id>: extra env "<N>" is reserved: _aprofile_ names are the wrapper's own
temporaries`. Both refusals come before anything is written.

## show

Text additions after the launch block:

```text
yolo: on (wrapper-only: claude skips every permission prompt)
yolo: off (the wrapper adds no bypass option; the harness's own settings may still skip prompts)
flavors (apply only through the wrapper, chosen with APROFILE_FLAVOR):
  deep: model opus, effort high
  yolo: yolo on
```

The yolo line is omitted for a harness without a yolo option unless a stored yolo exists. A
flavor that turns yolo on while the profile's yolo is off gets a line `      yolo: <harness>
<description>` under it.

`folder:` verdict: yolo on adds `wrapper-only: yolo (applied as a launch option)`; flavors never
change the verdict. `show --json` adds `"yolo": bool` and `"flavors": [...]` (same shape as
`flavor list --json`) to the profile object.

## copy

- Same harness: flavors and yolo copied.
- Cross harness: `flavors` added to `dropped_settings`; yolo carried when the target definition
  has `yolo` (report line `  yolo carried: on <target harness> it <description>`; `--json`:
  `yolo_carried: true`, `yolo_description`), else `yolo` added to `dropped_settings`. An existing
  target (`--overwrite`) keeps its own yolo and flavors; the source's yolo is then in
  `dropped_settings`.

## sync and doctor

- `sync` prints `aprofile: note: profile <id>: flavor <f>: <setting> is ignored: <reason>; fix: <command>`
  for each setting the definition does not accept (the wrapper leaves it out). Fit issues use the
  field key `flavor:<name>:<setting>`, so they never annotate the profile's own `model:` line.
- `doctor` reports the same as problems with a fix: `aprofile flavor edit <id> <f> --unset <field>`
  for model, effort or yolo; `--unset-env NAME` for a variable; `aprofile flavor remove <id> <f>`
  when every setting the flavor has is affected (for example, the bad setting is its only field),
  because unsetting them one by one would end in an empty flavor. `show` and `doctor` report, as information, a
  flavor variable the folder's settings file also sets.
