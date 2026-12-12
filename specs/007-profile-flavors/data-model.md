# Data Model: Profile Flavors and Yolo

## Profile (extended)

Stored in `<config dir>/profiles/<harness>/<name>.yaml` (unchanged location).

| Field | YAML | Type | Default | Notes |
|-------|------|------|---------|-------|
| Yolo | `yolo` | bool | false (omitted) | FR-001, FR-002 |
| Flavors | `flavors` | list of Flavor | empty (omitted) | FR-003, FR-006; saved sorted by name |

Example:

```yaml
harness: claude
name: work
model: sonnet
yolo: false
flavors:
  - name: deep
    model: opus
    effort: high
  - name: yolo
    yolo: true
  - name: careful
    yolo: false
    env:
      - name: MAX_THINKING_TOKENS
        value: "32000"
        literal: true
```

## Flavor

| Field | YAML | Type | Unset means | Validation |
|-------|------|------|-------------|------------|
| Name | `name` | string | (required) | `^[a-z][a-z0-9-]{0,62}[a-z0-9]$`, not `default`, unique in the profile |
| Model | `model` | string | the profile's model | no control characters (as the profile model) |
| Effort | `effort` | string | the harness's own effort | one of the definition's `effort_values` (fit check) |
| Yolo | `yolo` | optional bool | the profile's yolo | three states: absent, `true`, `false` |
| Env | `env` | list of ExtraEnvVar | nothing extra | as `extra_env` (name, value, literal); names not taken (fit check) |

Rules:

- At least one of model, effort, yolo, env is set (FR-005).
- Definition-independent rules live in `profile.Validate` and run on every load and save.
- Definition-dependent rules (model, effort or yolo the harness cannot take; effort value not
  listed; variable name taken) are fit issues: refused when set through the CLI or TUI, named by
  `sync`, reported by `doctor`, left out of the wrapper.

Effective settings of a start (FR-004, FR-007):

| Setting | No flavor (unset, empty or `default`) | Flavor chosen |
|---------|----------------------------------------|---------------|
| Model | profile model through its current carrier | flavor model as launch argument if set (replacing the profile's `model_arg` options), else profile model |
| Effort | harness default | flavor effort if set, else harness default |
| Yolo | profile yolo | flavor yolo if set (`true`/`false`), else profile yolo |
| Variables | profile variables | profile variables plus flavor variables |

The yolo option is not added when one of the caller's own arguments (before `--`) is one of the
definition's `yolo.permission_options`, the caller options that already set the permission mode,
given exactly or, for a long option, as `--opt=value` (FR-013).

## Harness definition (new fields)

| Field | YAML | Type | Notes |
|-------|------|------|-------|
| FlavorModelArg | `flavor_model_arg` | list of string | exactly one `{model}` or `{model:toml}` placeholder; a harness without it cannot have a flavor model |
| EffortArg | `effort_arg` | list of string | exactly one `{effort}` or `{effort:toml}` placeholder |
| EffortValues | `effort_values` | list of string | required when `effort_arg` is set; each a non-empty single word |
| Yolo | `yolo` | object | absent: the harness cannot take yolo |
| Yolo.Args | `yolo.args` | list of string | the options the wrapper adds; at least one; no placeholders |
| Yolo.PermissionOptions | `yolo.permission_options` | list of string | caller options that already set the permission mode (the yolo option and its aliases, an approval policy, a sandbox, a permission mode); matched exactly and, for `--` options, as `--opt=value`; defaults to `yolo.args[0]` when empty; required when `yolo.args` has more than one entry |
| Yolo.Description | `yolo.description` | string | short text for `show` and `copy` |

Built-in values (research R1, R2):

```yaml
# claude.yaml
flavor_model_arg: ["--model", "{model}"]
effort_arg: ["--effort", "{effort}"]
effort_values: [low, medium, high, xhigh, max]
yolo:
  args: ["--dangerously-skip-permissions"]
  permission_options: ["--dangerously-skip-permissions", "--permission-mode"]
  description: "skips every permission prompt"

# codex.yaml
flavor_model_arg: ["-m", "{model}"]
effort_arg: ["-c", "model_reasoning_effort={effort:toml}"]
effort_values: [none, minimal, low, medium, high, xhigh]
yolo:
  args: ["--dangerously-bypass-approvals-and-sandbox"]
  permission_options: [--dangerously-bypass-approvals-and-sandbox, --yolo, -a, --ask-for-approval,
                       -s, --sandbox, --full-auto, --approve-for-me]
  description: "skips every approval and runs without the sandbox"
```

OpenCode and pi declare none of these fields.

## Environment contract (new names)

| Variable | Set by | When | Meaning |
|----------|--------|------|---------|
| `APROFILE_FLAVOR` | caller (shell, launcher) | before starting the wrapper | selects a flavor; consumed by the wrapper, never passed on |
| `APROFILE_ACTIVE_FLAVOR` | wrapper | only while a flavor applies | the applied flavor's name |
| `APROFILE_FLAVOR_VARS` | wrapper | only when the applied flavor sets variables | space-separated names the next wrapper clears |

A profile variable may use none of these names, nor a name starting with `_aprofile_` (the
wrapper's own temporaries); `profile.Validate` refuses them on load and save, `add` and `edit`
before any write.

## Launch report (show and doctor)

- New setting kind `yolo` with reason "applied as a launch option": appears as a wrapper-only line
  when the profile's yolo is on, which makes the folder not self-contained (as other wrapper-only
  settings do).
- Flavors are reported separately and do not change the verdict.
- Information finding: a flavor variable that the folder's settings file also sets (the folder's
  value wins).
