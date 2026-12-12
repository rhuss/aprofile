# Feature Specification: Profile Flavors and Yolo

**Feature Branch**: `007-profile-flavors`

**Created**: 2026-12-11

**Status**: Draft

**Input**: Brainstorm `brainstorm/008-corgi-account-inventory.md`, section "Revisit: 2026-12-11",
piece 1 of approach B: named flavors per profile (model, effort, yolo, environment variables),
a yolo setting on the profile, selection at launch with `APROFILE_FLAVOR=<name>`, management
through `aprofile flavor`, the TUI and `aprofile show`. Export targets and the Corgi adapter are
later specs.

## Context

A profile today starts its harness one way: one model, the harness's own effort default, and
the harness's own permission prompts. The author often wants the same account started in a few
fixed variants: a "deep" run on the strongest model at high effort, a "quick" run on a cheap
model at low effort, or a run that skips permission prompts (yolo). Corgi's launcher now has
the same idea as named launches per account. Without support in aprofile, each variant means
typing harness-specific options by hand (`--model`, `--effort`, `--dangerously-skip-permissions`
for Claude Code; `-c model_reasoning_effort=...` and `--dangerously-bypass-approvals-and-sandbox`
for Codex), and
the variant exists nowhere outside the launcher that knows it.

This feature makes such variants part of the profile. A **flavor** is a named set of overrides
on top of the profile; the profile also gains a **yolo** setting. Both are defined in aprofile
and applied by the profile's wrapper, so a flavor behaves the same whether it is started from a
shell or, in a later spec, from Corgi (which will start the wrapper with `APROFILE_FLAVOR` set).

Flavors are per profile because the same name needs different values per account: "deep" is an
alias such as `opus` on a subscription, a Vertex model ID on a company account, and a GPT model
on Codex.

## Clarifications

### Session 2026-12-11 (brainstorm)

- Q: Where are flavors defined? → A: In aprofile, per profile; what "deep" means (model,
  effort) is configured in aprofile, not in Corgi.
- Q: Does yolo belong in aprofile? → A: Yes, both on the profile and per flavor.
- Q: A flavor with yolo off on a profile with yolo on? → A: An explicit "off" in the flavor wins;
  a flavor that does not mention yolo uses the profile's setting.
- Q: How is a flavor chosen at launch? → A: `APROFILE_FLAVOR=<name>` in the wrapper's
  environment; an unknown name is an error, never a silent plain start.

### Session 2026-12-11 (clarify)

- Q: Do flavor commands and `edit --yolo` write the wrapper themselves? → A: No. Only `sync`
  writes wrappers (spec 001, FR-006b), as for `edit` and `copy`. The commands change the profile
  and say to run `aprofile sync`; `doctor` reports the wrapper as stale until then.
- Q: How does `flavor edit` unset a field so it falls back to the profile? → A: `--unset <field>`
  (repeatable; `model`, `effort`, `yolo`) and `--unset-env NAME` for one flavor variable.
- Q: Under which name does the started session see the applied flavor? → A:
  `APROFILE_ACTIVE_FLAVOR`, set to the flavor's name and removed when no flavor applies. The
  selection variable `APROFILE_FLAVOR` is consumed by the wrapper and never passed on.
- Q: Which exit status does an unknown flavor give? → A: 2. The check runs first, before the
  pre-launch hook and before secret references are resolved, so the status is never one of the
  wrapper's other failures (1 for a missing config folder or an unresolved reference, 127 for a
  missing harness binary, or a pre-launch hook's own status).

### Session 2026-12-11 (spec review decisions)

- Q: What does yolo mean for Codex, which can drop approvals alone (`-a never`) or approvals and
  the sandbox (`--dangerously-bypass-approvals-and-sandbox`)? → A: Yolo is each harness's full
  bypass mode, the same as Corgi's yolo, so a flavor behaves the same from the shell and from
  Corgi. For Codex that drops the sandbox too. `show` says what yolo does for the harness.
- Q: What if a flavor variable has the same name as one the profile or the wrapper already sets?
  → A: Refused by `flavor add` and `flavor edit`: the profile's own variables (which the folder
  may carry and which would win), the definition's model, auth and config-folder variables, and
  every `APROFILE_*` name.
- Q: How are a flavor's variables kept out of nested starts, given that the list of launch
  variables may live in the profile folder? → A: A new contract variable `APROFILE_FLAVOR_VARS`,
  set only by the wrapper and never carried by the folder, names the applied flavor's variables.
  Every wrapper clears the variables it names before starting and protects it like the other
  contract variables.
- Q: Codex refuses its yolo flag twice; what does the wrapper do when the caller already passes
  one? → A: The definition lists the caller options that already set the permission mode (Codex:
  `--dangerously-bypass-approvals-and-sandbox`, `--yolo`, and since the code review also
  `-a`/`--ask-for-approval`, `-s`/`--sandbox`, `--full-auto` and `--approve-for-me`); the wrapper
  adds its own yolo
  option only when none of them is among the caller's arguments. See Session 2026-12-12 (code
  review decisions).
- Q: Flavors chosen per start and conditional contract variables strain Principle V; how is that
  settled? → A: A MINOR constitution amendment in this feature: named flavors are part of the
  profile's fixed settings, and a contract variable may exist only while it applies.
- Q: Which names may a flavor variable not use? → A: Everything the wrapper manages: the profile's
  own variables, the definition's config-folder, model, endpoint and auth variables, the
  `auth_clears` and `launch_clear` names, `HERDR_AGENT`, and `APROFILE_*`; since the code review
  also `PATH`, `HOME`, names starting with `_aprofile_`, and the `env:` source of the profile's key
  reference, which the nested-start cleanup keeps. A flavor cannot switch
  the provider or the endpoint. Variables from an exec hook's `env` output are known only at start
  and are not checked.
- Q: How does `show` present yolo and flavors? → A: Profile yolo on adds a wrapper-only line,
  because a start without the wrapper does not apply it. Flavors are listed separately and do not
  change the self-contained verdict, because they are chosen per start.
- Q: What does `APROFILE_FLAVOR=default` do? → A: A plain start without flavor overrides, matching
  Corgi, where `default` is the account's own launch.

### Session 2026-12-12 (plan review decisions)

- Q: Can a stored yolo be cleared on a harness that has no yolo option? → A: Yes. Only turning yolo
  on (profile `--yolo`, flavor `--yolo` or `--no-yolo`) is refused there; `aprofile edit --no-yolo`
  and `aprofile flavor edit --unset yolo` always work, and `doctor` names them as the fix.
- Q: Does `show` print a yolo line for a harness without a yolo option? → A: No, unless a stored
  yolo exists, which the fit issue then reports.
- Q: Does the unknown-flavor message mention `sync`? → A: Yes, as a short hint, because a flavor
  added but not yet synced is unknown to the wrapper.

### Session 2026-12-12 (code review decisions)

- Q: A Codex caller passes `-a on-request` or `--sandbox read-only` to a yolo profile; Codex refuses
  the approval policy together with the wrapper's bypass option, and a sandbox choice means nothing
  while the bypass is on. What does the wrapper do? → A: The definition's list of caller options
  that already mean yolo becomes the list of caller options that already set the permission mode
  (`yolo.permission_options`, formerly `yolo.equivalents`). When one of the caller's own arguments
  (before `--`, never an option the wrapper added) is one of them, exactly or, for a long option,
  in its `--opt=value` form, the wrapper adds no yolo option: a mode the caller chose wins over the
  profile's or the flavor's yolo. A short option such as `-a` matches only exactly. Codex lists
  `--dangerously-bypass-approvals-and-sandbox`, `--yolo`, `-a`, `--ask-for-approval`, `-s`,
  `--sandbox` and `--full-auto` (Corgi's rule), plus `--approve-for-me`, which Codex 0.177.3 refuses
  next to its bypass flag; Claude Code lists `--dangerously-skip-permissions`
  and `--permission-mode` (`--allow-dangerously-skip-permissions` sets no mode and combines with the
  bypass, so it is not listed). The list is definition data, no core code branches on a harness.
- Q: Where does the TUI manage flavors? → A: In the `aprofile ui` browse view, through a flavors
  action of the selected profile (key `f`) that adds, edits and removes flavors with the same
  validation as `aprofile flavor`. The profile form itself offers the yolo toggle; it has no
  flavors section (the spec evolves to the implementation).
- Q: May a profile's own variable use a name of the wrapper's temporaries, such as
  `_aprofile_flavor`? → A: No. The launch section would set it and override the flavor selection,
  so an explicit yolo-off flavor could be lost. `add`, `edit` (`--env`, `--env-literal`) and
  profile validation on load and save refuse names starting with `_aprofile_`, as they refuse the
  flavor contract names and as flavors already do.
- Q: A hand-edited flavor breaks a rule that needs no definition (for example the name `default`);
  what happens? → A: Accepted as is: the profile fails to load, as for any other invalid field, and
  the load error names the profile file to fix. A variable the TUI flavor form keeps as stored
  (its value cannot be shown in the text field) is removed with the command the form's note names,
  `aprofile flavor edit <id> <flavor> --unset-env NAME`.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Define a flavor and start it from the shell (Priority: P1)

The author wants `claude/work` to have a "deep" variant that runs Opus at high effort. They run
`aprofile flavor add claude/work deep --model opus --effort high` and `aprofile sync`, then
start it with `APROFILE_FLAVOR=deep claude-work`. Claude Code starts in the profile's folder
with Opus at high effort. Starting `claude-work` without the variable starts the profile exactly as before.

**Why this priority**: This is the core value: a named, reusable variant that works outside any
launcher. Everything else builds on it.

**Independent Test**: Add a flavor to a profile, start the wrapper with and without
`APROFILE_FLAVOR`, and inspect the harness command line the wrapper runs.

**Acceptance Scenarios**:

1. **Given** `claude/work` with model `sonnet` and a flavor `deep` (model `opus`, effort
   `high`), **When** the author runs `APROFILE_FLAVOR=deep claude-work`, **Then** Claude Code
   starts with model `opus` and effort `high`, in the profile's config folder, with the caller's
   arguments passed through unchanged.
2. **Given** the same profile, **When** the author runs `claude-work` without
   `APROFILE_FLAVOR`, **Then** the harness starts exactly as it did before this feature.
3. **Given** a flavor that sets only the effort, **When** it is started, **Then** the model is
   the profile's model.
4. **Given** `codex/private` with a flavor `deep` (effort `high`), **When** it is started,
   **Then** Codex receives the effort in its own form, without the author knowing that form.

---

### User Story 2 - Yolo on the profile and per flavor (Priority: P1)

The author wants a sandbox profile that never asks for permission, and on `claude/work` a
"yolo" flavor that skips prompts only when chosen. They run `aprofile edit claude/sandbox
--yolo` and `aprofile flavor add claude/work yolo --yolo`. On `claude/sandbox` they also add a
flavor `careful --no-yolo` for the occasional run with prompts.

**Why this priority**: Yolo is the second setting the author named explicitly, and its
inheritance rule (explicit off wins) is the part most likely to surprise if wrong.

**Independent Test**: Set yolo on a profile and on flavors in the three states, start each
combination, and check whether the harness's yolo option is passed.

**Acceptance Scenarios**:

1. **Given** a profile with yolo on, **When** it is started without a flavor, **Then** the
   harness runs in its yolo (full bypass) mode.
2. **Given** a profile with yolo on and a flavor that does not mention yolo, **When** the flavor
   is started, **Then** the harness runs in its yolo mode.
3. **Given** a profile with yolo on and a flavor with yolo explicitly off, **When** the flavor is
   started, **Then** the wrapper does not pass the harness's yolo option.
4. **Given** a profile with yolo off and a flavor with yolo on, **When** the flavor is started,
   **Then** the harness runs in its yolo mode.

---

### User Story 3 - An unknown flavor stops the start (Priority: P1)

A launcher or a typo asks for `APROFILE_FLAVOR=dep claude-work`, but the profile has no flavor
`dep`. The wrapper stops with an error that names the profile and its flavors, and does not start
the harness.

**Why this priority**: Starting the plain profile instead would silently run the wrong model or
the wrong permission mode, which is worse than an error.

**Independent Test**: Start a wrapper with a flavor name the profile lacks and check the exit
status, the message and that no harness process started.

**Acceptance Scenarios**:

1. **Given** `claude/work` with flavors `deep` and `quick`, **When** started with
   `APROFILE_FLAVOR=dep`, **Then** the wrapper exits with status 2, prints that `claude/work` has no
   flavor `dep`, lists `deep, quick` and hints to run `aprofile sync` after changing flavors, and the
   harness does not start.
2. **Given** a profile with no flavors, **When** started with `APROFILE_FLAVOR=deep`, **Then**
   the wrapper exits with status 2 and says the profile has no flavors.
3. **Given** `APROFILE_FLAVOR` set to an empty value, **When** the wrapper starts, **Then** it
   behaves as if no flavor was chosen.

---

### User Story 4 - Manage flavors from the command line (Priority: P2)

The author lists, changes and removes flavors without editing files: `aprofile flavor list
claude/work`, `aprofile flavor edit claude/work deep --effort xhigh`, `aprofile flavor remove
claude/work quick`. `aprofile show claude/work` shows the profile's yolo setting and each flavor
with what it overrides.

**Why this priority**: Needed for day-to-day use, but User Story 1 already delivers value with
`add` alone.

**Independent Test**: Run add, list, edit and remove on a profile and compare the listed flavors,
the profile file and `show` output after each step.

**Acceptance Scenarios**:

1. **Given** a flavor `deep` with model `opus` and effort `high`, **When** the author runs
   `aprofile flavor edit claude/work deep --effort xhigh`, **Then** the effort changes, the model
   stays `opus`, and the next start of the flavor uses both.
2. **Given** a flavor that sets the model, **When** the author edits it to unset the model,
   **Then** the flavor uses the profile's model from then on.
3. **Given** a flavor `quick`, **When** the author removes it, **Then** it no longer appears in
   `list` or `show`, and starting it fails as an unknown flavor.
4. **Given** a profile with flavors and yolo on, **When** the author runs `aprofile show`,
   **Then** the output lists yolo and each flavor with only the fields it sets, and says these
   apply only when the profile is started through its wrapper.
5. **Given** any command that changes yolo or a flavor, **When** it succeeds, **Then** it says to
   run `aprofile sync`;
   after the sync the wrapper reflects the change, and until then `doctor` reports the wrapper as
   stale.

---

### User Story 5 - Manage flavors in the TUI (Priority: P3)

In `aprofile ui`, the profile form offers a yolo toggle, and the browse view offers a flavors
action for the selected profile (key `f`). Through it the author adds, changes and removes flavors
with the same rules as the command line.

**Why this priority**: Convenience on top of the command line.

**Independent Test**: In the browse view, open the flavors action of a profile, add and edit a
flavor, save, and compare the result with the same change made through `aprofile flavor`.

**Acceptance Scenarios**:

1. **Given** `claude/work` selected in the browse view, **When** the author chooses the flavors
   action (`f`), adds a flavor with a model and an effort and saves, **Then** the profile has the
   same flavor that `aprofile flavor add` with those values would create.
2. **Given** the flavor form, **When** the author enters an effort value the harness does not
   accept, **Then** the form names the accepted values and does not save.
3. **Given** the profile form for a harness with a yolo option, **When** the author turns the yolo
   toggle on and saves, **Then** the profile has yolo on, as `aprofile edit --yolo` would set it.

---

### Edge Cases

- **Effort value the harness does not accept**: `flavor add` and `flavor edit` reject it and
  list the values the harness accepts.
- **Harness with no way to pass a model, effort or yolo**: a flavor (or the profile, for yolo)
  cannot set it; the command says that this harness does not support the setting, as `add` and
  `edit` already do for a model on a harness that cannot carry one.
- **A stored setting the current definition does not accept** (a hand-edited profile, a
  `harnesses.d` override, a release that drops an effort value, or a flavor variable whose name
  became taken): `sync` names each setting it
  leaves out, `doctor` reports it as a problem with a fix, and the wrapper does not pass it, as for
  a model the harness cannot carry today.
- **The profile's model is carried by its folder** (spec 004, for example Claude Code's
  `settings.json`): a flavor's model still takes effect when the flavor is chosen.
- **Caller passes the same option**: `APROFILE_FLAVOR=deep claude-work --model haiku` passes the
  caller's `--model` after the flavor's options; the harness's own rule for repeated options
  decides, as with the profile's model today.
- **Nested starts**: an agent session started with a flavor runs a tool that starts another
  wrapper. The flavor choice must not leak into that start: the wrapper consumes
  `APROFILE_FLAVOR` instead of passing it on, and the next wrapper clears the variables listed in
  `APROFILE_FLAVOR_VARS`.
- **Flavor variable with a taken name**: a flavor variable named like one of the profile's own
  variables, a model, auth or config-folder variable, or an `APROFILE_*` name is refused, because
  the profile folder's value could silently win over it.
- **Flavor names**: the profile name rule (lowercase letters, digits and hyphens, starting with a
  letter, ending with a letter or digit, at most 64 characters). `default` is
  reserved (it names an account's own launch in Corgi, which a later spec exports to). Names are
  unique within a profile.
- **A flavor that sets nothing**: rejected; a flavor must override at least one setting. A
  `flavor edit --unset` that would empty the flavor is refused and points to `flavor remove`.
- **Contradicting options**: `--yolo` together with `--no-yolo` is refused.
- **A broken secret reference in another flavor**: the wrapper resolves only the chosen flavor's
  references, so a broken reference in a flavor that was not chosen never blocks a start.
- **Rename of a profile**: its flavors and yolo setting stay with it.
- **Copy within the same harness**: the copy gets the source's flavors and yolo setting.
- **Copy to another harness**: flavors are not carried (model names and effort values differ
  between harnesses); the copy reports that they were left out. The yolo setting is carried if
  the target harness supports it, otherwise left out with a note.
- **Options before a harness subcommand**: with yolo on, `claude-work mcp list` or
  `codex-work login status` receive the yolo and flavor options before the subcommand. Checked on
  2026-12-11: Claude Code 2.1.336 and Codex 0.177.0 accept them there, so the wrapper adds them on
  every start; planning re-checks the subcommands the definitions rely on.
- **`aprofile login`**: ignores flavors and yolo; logging in is not a session start. It drops
  `APROFILE_FLAVOR` and `APROFILE_ACTIVE_FLAVOR` and clears the names an inherited
  `APROFILE_FLAVOR_VARS` lists, like the wrapper.
- **Corgi or another launcher also passes a yolo option or another permission mode**: the wrapper
  sees one of the options the definition lists as setting the permission mode among the caller's
  arguments (exactly, or as `--opt=value`) and does not add its own, so the harness receives the
  yolo option once (Codex refuses it twice) and never together with a caller's approval policy,
  sandbox choice or permission mode (Codex refuses `-a` with its bypass option).
- **A hand-edited flavor that breaks a rule needing no definition** (name, `default`, nothing set,
  a control character): the profile fails to load, as for any other invalid field, and the error
  names the profile file to fix.
- **The harness definition is gone** (for example a removed `harnesses.d` file): `flavor list` and
  `flavor remove` still work; `flavor add`, `flavor edit` and the TUI flavor form need the
  definition and say the harness is unknown.
- **`APROFILE_FLAVOR=default`**: a plain start without flavor overrides.

## Requirements *(mandatory)*

### Functional Requirements

**Profile yolo**

- **FR-001**: A profile MUST have a yolo setting, off by default, that makes every start through
  the profile's wrapper run in the harness's full bypass mode (no permission prompts; for Codex
  also no sandbox, matching Corgi's yolo), unless the chosen flavor turns yolo off. `show` MUST
  say what yolo does for the profile's harness. Yolo off only means the wrapper adds no yolo
  option; the harness's own settings (for example a default permission mode in its settings file)
  may still skip prompts, and `show` MUST say so.
- **FR-002**: `aprofile add` and `aprofile edit` MUST accept `--yolo` and `--no-yolo` to set
  and clear it.

**Flavors**

- **FR-003**: A profile MUST be able to hold named flavors. A flavor MAY set a model, an effort,
  yolo (on or explicitly off), and environment variables using the same forms and validation the
  profile's `--env` and `--env-literal` accept (spec 001, FR-028). A flavor variable MUST NOT use
  a name the wrapper manages: a variable the profile sets, the definition's config-folder, model,
  endpoint and auth variables, its `auth_clears` and `launch_clear` names, `HERDR_AGENT`, an
  `APROFILE_*` name, `PATH`, `HOME`, a name starting with `_aprofile_`, or the `env:` source of the
  profile's key reference (the nested-start cleanup keeps these, so a flavor value in them would
  leak). So a flavor cannot switch the provider or the endpoint. Variables from an exec
  hook's `env` output are not checked. `flavor add` and `flavor edit` MUST refuse a taken name, and
  `aprofile edit --env` and `--env-literal` MUST refuse a name one of the profile's flavors uses.
  A profile's own variable (`add` and `edit` `--env`, `--env-literal`, and on load and save) MUST
  NOT use a flavor contract name (`APROFILE_FLAVOR`, `APROFILE_ACTIVE_FLAVOR`,
  `APROFILE_FLAVOR_VARS`) or a name starting with `_aprofile_`, which the wrapper uses for its own
  temporaries; the commands refuse it before anything is written.
- **FR-004**: Every flavor field that is not set MUST fall back to the profile: the profile's
  model, the harness's own effort default, the profile's yolo setting, and the profile's
  environment. An explicit yolo off in a flavor MUST win over yolo on in the profile.
- **FR-005**: A flavor MUST set at least one field. Flavor names MUST follow the profile name rule
  (`^[a-z][a-z0-9-]{0,62}[a-z0-9]$`), be unique within the profile, and not be `default`.
- **FR-006**: Flavors MUST be stored with the profile, one set per profile.

**Starting a flavor**

- **FR-007**: The wrapper MUST start the flavor named by `APROFILE_FLAVOR` when that variable
  is set, not empty and not `default`. When it is unset, empty or `default`, the wrapper MUST start with the profile's own
  settings and no flavor overrides; with yolo off, the harness command line is unchanged from
  before this feature (SC-002). The wrapper MUST resolve only the chosen flavor's secret
  references.
- **FR-008**: When `APROFILE_FLAVOR` names a flavor the profile does not have, the wrapper MUST
  exit with status 2 and a message on standard error naming the profile, the requested flavor and
  the profile's flavors (or that it has none) with a hint to run `aprofile sync` after changing
  flavors, and MUST NOT start the harness. This check MUST run
  first, before every other check of the wrapper (config folder, harness binary, secret
  references, pre-launch hook).
- **FR-009**: The wrapper MUST NOT pass `APROFILE_FLAVOR` on to the harness or to processes the
  harness starts. It MUST name the applied flavor's variables in `APROFILE_FLAVOR_VARS`, a
  contract variable the profile folder never carries, and remove it when no flavor applies or the
  flavor sets no variables. Every wrapper MUST clear the variables an inherited
  `APROFILE_FLAVOR_VARS` names before it starts, with the same protections as the existing
  `APROFILE_SET_VARS` cleanup (never PATH, HOME, the config-folder redirect, contract variables or
  the wrapper's own temporaries), with one difference: the `env:` source of a folder-carried key is
  not protected here, so an outer flavor's value never becomes a nested profile's key. It MUST
  protect `APROFILE_FLAVOR_VARS` like the other contract variables.
- **FR-010**: A flavor's model MUST take effect when the flavor is started, including when the
  profile's own model is carried by the profile folder.
- **FR-011**: The wrapper MUST keep passing all caller arguments to the harness, after the
  options it adds.
- **FR-012**: The wrapper MUST publish the applied flavor's name as `APROFILE_ACTIVE_FLAVOR` in
  the aprofile environment contract, and MUST remove that variable when no flavor applies, so
  status lines and tools can show which flavor runs and a nested start never shows an outer one.

**Harness definitions (Principle I)**

- **FR-013**: The harness definition MUST declare, as data, how the harness receives a flavor's
  model as a launch argument (needed where the profile's own model is carried by the folder, which
  a variable cannot override), how it receives an effort value, how it receives yolo, and which
  effort values it accepts, plus a short description of what yolo does for the harness (shown by
  `show` and `copy`). Built-in definitions MUST declare these for Claude Code and Codex. The
  profile's own model keeps its current carrier; when a flavor sets the model, the wrapper passes
  the flavor's model argument instead of the profile's model argument (never both), and the
  argument wins over a model carried by a variable or by the folder. The definition also lists the
  caller options that already set the permission mode (the yolo option and its aliases, and every
  other option that chooses a mode, such as an approval policy, a sandbox or a permission mode);
  the wrapper MUST NOT add its own yolo option when one of the caller's own arguments before `--`
  is one of them, exactly or, for a long option, in its `--opt=value` form. No core logic may
  branch on harness names.
- **FR-014**: Setting a model or effort (in a flavor) or yolo (on the profile or in a flavor) for
  a harness whose definition declares no way to pass it MUST be refused by the command that sets
  it (for yolo: profile `--yolo`, flavor `--yolo` and `--no-yolo`), and reported by `doctor` (and
  named by `sync`) when it appears in a stored profile. Clearing is always allowed: `aprofile edit
  --no-yolo` and `aprofile flavor edit --unset yolo` work on every harness. The same applies to a stored flavor variable whose name is
  taken (FR-003), for example after `harnesses.d` adds a variable: `sync` names it, `doctor`
  reports it with a fix, and the wrapper does not pass that flavor variable.
- **FR-015**: `aprofile flavor add` and `edit` MUST reject an effort value the definition does
  not list, naming the accepted values.

**Management**

- **FR-016**: `aprofile flavor add <harness>/<name> <flavor>` MUST create a flavor from
  `--model`, `--effort`, `--yolo`, `--no-yolo`, `--env` and `--env-literal`, and fail if the
  flavor exists. `--yolo` together with `--no-yolo` MUST be refused.
- **FR-017**: `aprofile flavor edit <harness>/<name> <flavor>` MUST change only the fields given.
  `--unset <field>` (repeatable; `model`, `effort`, `yolo`) MUST unset a field so it falls back to
  the profile, and `--unset-env NAME` MUST remove one of the flavor's variables. An edit that
  would leave the flavor with no field set MUST be refused with a pointer to `flavor remove`.
  Setting and unsetting the same field in one call, and unsetting a field or variable the flavor
  does not set, MUST be refused with a message naming the field.
- **FR-018**: `aprofile flavor remove <harness>/<name> <flavor>` MUST delete the flavor.
- **FR-019**: `aprofile flavor list <harness>/<name>` MUST list the profile's flavors with the
  fields each sets, sorted by name, and MUST offer `--json` output with a stable schema.
- **FR-020**: Commands that change yolo or flavors MUST change only the profile and MUST say to
  run `aprofile sync`; only `sync` writes wrappers (spec 001, FR-006b). `doctor` MUST report the
  wrapper as stale until the sync.
- **FR-021**: `aprofile show` MUST report the profile's yolo setting (omitted for a harness without
  a yolo option unless a stored yolo exists) and its flavors. Profile yolo
  on MUST appear as a wrapper-only line (spec 004, FR-020), because a start without the wrapper
  does not apply it. Flavors MUST be listed separately, marked as applying only through the
  wrapper, and MUST NOT change the self-contained verdict, because they are chosen per start.
  `show --json` MUST include both. `show` and
  `doctor` MUST report, as information, a flavor variable that the profile folder's settings file
  also sets, because the folder's value wins over it (as spec 004 FR-020b does for launch
  entries).
- **FR-022**: The TUI profile form MUST offer the yolo setting. The `aprofile ui` browse view MUST
  offer a flavors action for the selected profile (key `f`) that adds, edits and removes its
  flavors, applying the same validation as the command line.
- **FR-023**: `aprofile copy` MUST carry flavors and the yolo setting to a profile of the same
  harness. A copy to another harness MUST leave flavors out and MUST carry yolo only when the
  target harness supports it, and it MUST say what it left out. When yolo is carried to another
  harness, the copy MUST say what yolo does on the target (FR-013).
- **FR-024**: aprofile MUST NOT write yolo or flavors into the profile folder's harness settings;
  they live in the profile and the wrapper only, so a folder linked to the default setup is never
  changed by them.
- **FR-025**: The user guide, the command reference and the documented environment contract MUST
  describe flavors, yolo and what it means per harness, the `APROFILE_FLAVOR` selection variable,
  `APROFILE_ACTIVE_FLAVOR`, `APROFILE_FLAVOR_VARS` and the unknown-flavor error.
- **FR-026**: The constitution MUST be amended (MINOR) so that Principle V covers flavors: named
  flavors chosen with `APROFILE_FLAVOR` are part of a profile's fixed settings (not a one-run
  change), and a contract variable may exist only while it applies (`APROFILE_ACTIVE_FLAVOR`,
  `APROFILE_FLAVOR_VARS`).

### Key Entities

- **Profile**: gains a yolo setting (on or off) and a set of flavors.
- **Flavor**: a name plus optional overrides: model, effort, yolo (on or explicitly off) and
  environment variables. Belongs to exactly one profile.
- **Harness definition**: gains, as data, the way the harness takes a flavor's model as a launch
  argument, the way it takes an effort value, the way it takes yolo, the list of effort values it
  accepts, a short description of what yolo does, and the caller options that already set the
  permission mode.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A user can define a flavor and start it with three commands (add, sync, start) and
  no knowledge of the harness's option names.
- **SC-002**: Starting any profile without a flavor and with yolo off produces the same harness
  invocation as before this feature, for every built-in harness.
- **SC-003**: In every tested case, a start with an unknown flavor name does not start the
  harness, and its message names the available flavors.
- **SC-004**: All six combinations of profile yolo (on, off) and flavor yolo (on, explicitly off,
  not set), plus both profile settings without a flavor, start with the expected permission mode.
- **SC-005**: Adding support for effort and yolo to another harness requires only a change to
  its definition, no change to aprofile's core.
- **SC-006**: Any start from a nested session, with or without a flavor, inherits neither the outer
  flavor's variables nor `APROFILE_ACTIVE_FLAVOR`.

## Assumptions

- Profile-level effort is not part of this feature: without a flavor, the harness's own effort
  setting applies, as today.
- One flavor applies per start; flavors do not combine.
- Planning verifies that a launch argument for the model (Claude Code `--model`) wins over the
  model the profile folder carries (`ANTHROPIC_MODEL` in `settings.json`).
- The later export spec (Corgi) relies on `APROFILE_FLAVOR` and on the reserved name `default`;
  this spec does not change `registry.json`, which the export spec extends.
- The exact effort values and option forms for Claude Code and Codex are verified against
  current releases during planning and recorded in their definitions.
- Out of scope: export targets, the Corgi adapter, flavor definitions shared across profiles,
  and one wrapper command per flavor.
