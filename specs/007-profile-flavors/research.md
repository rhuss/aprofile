# Research: Profile Flavors and Yolo

All findings were checked on 2026-12-11 against Claude Code 2.1.336 and Codex 0.177.0 on macOS,
and against this repository at the `007-profile-flavors` branch point (`main` at 6e6a3d8).

## R1. Claude Code launch options

- **Decision**: flavor model `--model {model}`; effort `--effort {effort}` with values `low`,
  `medium`, `high`, `xhigh`, `max`; yolo `--dangerously-skip-permissions`; the caller options that
  already mean yolo: `--dangerously-skip-permissions`.
- **Rationale**: `claude --help` lists `--model <model>`, `--effort <level> (low, medium, high,
  xhigh, max)` and `--dangerously-skip-permissions` ("Bypass all permission checks"). Claude Code's
  model precedence puts the startup `--model` flag above the `ANTHROPIC_MODEL` environment
  variable, which is what the profile folder's `settings.json` `env` block sets (spec 004), so a
  flavor's `--model` wins over the folder-carried profile model (FR-010, FR-013). Claude Code
  accepts the yolo flag twice and accepts these options before subcommands (`claude
  --dangerously-skip-permissions --effort high mcp --help` works).
- **Alternatives considered**: `--permission-mode bypassPermissions` (equivalent effect but Corgi
  uses `--dangerously-skip-permissions`, and the same option on both sides keeps the
  caller-equivalent check simple); writing `permissions.defaultMode` into `settings.json`
  (rejected by FR-024: no writes into the folder, and it would change the default setup at share
  level `all`).

## R2. Codex launch options

- **Decision**: flavor model `-m {model}`; effort `-c model_reasoning_effort={effort:toml}` with
  values `none`, `minimal`, `low`, `medium`, `high`, `xhigh`; yolo
  `--dangerously-bypass-approvals-and-sandbox`; the caller options that already mean yolo:
  `--dangerously-bypass-approvals-and-sandbox` and `--yolo`.
- **Rationale**: `codex --help` lists `-m, --model <MODEL>` and
  `--dangerously-bypass-approvals-and-sandbox` ("Skip all confirmation prompts and execute
  commands without sandboxing"); the hidden alias `--yolo` works (`codex --yolo --version`). Codex
  has no dedicated effort flag; `-c model_reasoning_effort=…` is the only launch form, and Corgi
  uses it too. `-c` is marked "Deprecated … prefer a dedicated flag", so the flavor model uses
  `-m`. Codex refuses its yolo flag twice ("cannot be used multiple times"), which is why the
  definition lists the caller options that already mean yolo. The effort values come from Codex's
  configuration reference; `codex --help` does not list them and an unknown value is not rejected
  at option parsing, so they are recorded as data that a `harnesses.d` override can correct
  without a release.
- **Alternatives considered**: `-a never` with the sandbox kept (rejected by the author: yolo is
  each harness's full bypass, matching Corgi); `-c model=…` for the flavor model (deprecated form,
  and the profile model already uses it, which would put two model overrides on the line).

## R3. Where the wrapper checks the flavor

- **Decision**: the flavor selection block is the first section of every wrapper, before the
  capture of reference sources, the cleanup, auth and all checks. It copies `APROFILE_FLAVOR` into
  an internal `_aprofile_flavor`, unsets `APROFILE_FLAVOR`, maps `''` and `default` to no flavor,
  accepts the profile's flavor names, and otherwise prints the error on standard error and exits 2.
- **Rationale**: secret references are resolved in the auth and launch steps (exit 1 on failure),
  before the config-dir check (exit 1), the binary check (exit 127) and the pre-launch hook (its
  own status). FR-008 requires the unknown-flavor check to run first so its status is always 2.
  Internal names starting with `_aprofile_` are already protected from cleanup.
- **Alternatives considered**: checking next to the config-dir check (too late: a broken
  reference would exit 1 first).

## R4. Composing the harness command line in POSIX sh

- **Decision**: wrappers of profiles with neither flavors nor yolo keep today's exec line
  unchanged (SC-002). Other wrappers build the arguments with `set --` before `exec`: the yolo
  option is prepended when the effective yolo is on and no caller argument matches a listed
  equivalent; the chosen flavor's model and effort options are prepended in its `case` arm; the
  profile's own `model_arg` options are prepended unless the chosen flavor sets a model. The exec
  line becomes `exec '<binary>' "$@"`.
- **Rationale**: POSIX sh has no arrays; positional parameters are the only safe way to build an
  argument list from quoted parts. The resulting argv for a start without a flavor and with yolo
  off equals today's (`codex -c model="…" <caller args>`), so SC-002 holds as an argv comparison.
  Prepending keeps every wrapper option before the caller's arguments (FR-011), and options before
  subcommands are accepted by both harnesses (spec edge case, checked).
- **Alternatives considered**: one exec line per flavor arm (duplicates the whole guard and exec
  tail per flavor); `eval` of a composed string (quoting risk).

## R5. Clearing flavor variables on nested starts

- **Decision**: new contract variable `APROFILE_FLAVOR_VARS` (space-separated names), exported by
  the wrapper only when the chosen flavor sets variables. The cleanup section gains a second loop
  over the inherited value with the same protection `case` as the `APROFILE_SET_VARS` loop, then
  unsets `APROFILE_FLAVOR_VARS` and `APROFILE_ACTIVE_FLAVOR`. Both names join the protected
  contract names.
- **Rationale**: `APROFILE_SET_VARS` is carried by the folder when any launch variable is
  folder-carried (`m.setVarsWrapper = !folderVar`), and the folder's value beats the wrapper's, so
  it cannot list flavor variables (spec decision). A separate name the folder never carries avoids
  that.
- **Alternatives considered**: appending flavor names to `APROFILE_SET_VARS` (fails for Claude
  Code profiles, see above).

## R6. Names a flavor variable may not use

- **Decision**: a definition-aware helper returns the managed names: every `config_env` variable,
  `model_var`, `endpoint_var`, all auth-kind variables and `auth_clears` (`AllAuthVars`),
  `launch_clear`, `HERDR_AGENT`, plus the profile's own extra variables; any `APROFILE_` prefix is
  refused. The same helper backs `flavor add/edit` refusals, the `edit --env` refusal of names a
  flavor uses, and the stored-profile fit check.
- **Rationale**: `validateBackends` already builds a similar "owned" set; the spec decision lists
  exactly these sources. Exec-hook `env` output is only known at start and is not checked.
- **Alternatives considered**: letting the flavor value win (impossible for folder-carried
  variables without writing into the folder).

## R7. Where flavors and yolo are validated

- **Decision**: definition-independent rules (name pattern, `default` reserved, unique names, at
  least one field, model without control characters, env names and values as for `extra_env`) go
  into `profile.Validate`, so every load and save enforces them. Definition-dependent rules
  (unsupported model, effort or yolo; effort value not listed; taken variable names) go into
  `wrapper` fit checks as non-fatal issues, used three ways: refused at set time by the CLI and the
  TUI, named by `sync`, reported by `doctor`; the renderer leaves such a setting out.
- **Rationale**: matches the existing split (`profile.Validate` vs `wrapper.FitIssues` /
  `IgnoredSettingIssues`), so `sync`, `show` and `doctor` pick the new issues up through the paths
  they already use.
- **Alternatives considered**: refusing to render the wrapper for any flavor issue (one bad flavor
  would block every start of the profile).

## R8. Constitution amendment

- **Decision**: version 2.0.0 → 2.1.0 (MINOR). Principle V: named flavors chosen with
  `APROFILE_FLAVOR` are part of a profile's fixed settings, not a one-run change; contract
  variables that describe a chosen flavor (`APROFILE_ACTIVE_FLAVOR`, `APROFILE_FLAVOR_VARS`) exist
  only while a flavor applies; the wrapper consumes `APROFILE_FLAVOR`. Principle I lists the new
  definition data (flavor model and effort arguments, effort values, the yolo option, its caller
  equivalents and description).
- **Rationale**: governance defines MINOR as materially expanding guidance; no principle is
  removed and no existing rule is reversed.

## R9. TUI flavors

- **Decision**: the profile form gains a yolo toggle in the "Launch" section. Flavors get their
  own small form reached from the profile in `aprofile ui` (list, add, edit, remove), with huh
  `Validate` functions that call the same validation as the CLI, and an effort `Select` filled from
  the definition's values.
- **Rationale**: the profile form is one huh group without list editing and without validation;
  a separate flavor form keeps it small. Validating in the form satisfies the "does not save"
  scenario of User Story 5.

## R10. Tests

- **Decision**: unit tests in `internal/profile`, `internal/harness`, `internal/wrapper` (render
  substrings and `/bin/sh` launches with the stub from `launch_test.go`, Environ parity), and
  `internal/cli`; integration tests in `tests/integration` with the stub harness (`runWrapper`)
  for the yolo matrix, unknown flavor exit 2 before other checks, nested-start leaks, Codex model
  replacement and caller yolo equivalents. SC-002 is checked as an argv and environment comparison
  of a start with and without the new fields absent, since there are no golden files.
