# Contract: harness definition additions (feature 004)

Extends `specs/001-aprofile-standalone-profile-cli/contracts/harness-definition.md` and the
spec 002/003 additions. All fields are optional; a definition without them keeps every launch
setting in the wrapper. User files in `harnesses.d` override them with the existing merge rules
(mappings merge by key, lists replace, explicit `null` removes). Since 2026-12-22,
`auth_kinds` merges by `name` instead: an entry naming a built-in kind merges into it field by
field (`{name: api-key, folder_key: false}`), a new name is appended.

```yaml
# Claude Code (built-in)
folder_launch:
  env: "settings.json#env"
  key_command:
    location: "settings.json#apiKeyHelper"
    form: shell
launch_clear:
  - ANTHROPIC_MODEL
  - ANTHROPIC_BASE_URL
  - ANTHROPIC_DEFAULT_OPUS_MODEL
  - ANTHROPIC_DEFAULT_SONNET_MODEL
  - ANTHROPIC_DEFAULT_HAIKU_MODEL
  - ANTHROPIC_DEFAULT_FABLE_MODEL
  - CLAUDE_CODE_SUBAGENT_MODEL
auth_kinds:
  - { name: api-key,    vars: { ANTHROPIC_API_KEY: ref },       folder_key: true }
  - { name: auth-token, vars: { ANTHROPIC_AUTH_TOKEN: ref },     folder_key: true }
  - { name: oauth-token, vars: { CLAUDE_CODE_OAUTH_TOKEN: ref } }   # folder_key: false
  - { name: oauth-login, vars: {} }
```

```yaml
# Codex (built-in)
folder_launch:
  key_command:
    location: "config.toml#model_providers"
    form: provider-auth
    selector: model_provider
    replaces: [env_key]
model_arg: ["-c", "model={model:toml}"]
launch_clear: [OPENAI_BASE_URL]
auth_kinds:
  - { name: chatgpt-login, vars: {} }
  - { name: api-key, vars: { OPENAI_API_KEY: ref }, folder_key: true }
```

## Forms

| Form | Writes | Value |
|---|---|---|
| (env) | one entry per folder-carried variable in the object at `folder_launch.env` | the literal value; `""` for neutralizing entries |
| `shell` | a string at `key_command.location` | for `file:`: `k=; IFS= read -r k < '<path>'; [ -n "$k" ] \|\| { printf '%s\n' 'aprofile: reference file:<path> is missing, unreadable or empty' >&2; exit 1; }; printf '%s' "$k"`; for `env:`: `[ -n "${NAME:-}" ] \|\| { printf '%s\n' 'aprofile: reference env:NAME is unset or empty' >&2; exit 1; }; printf '%s' "$NAME"` |
| `provider-auth` | table `auth` inside `<location>.<selected>` where `<selected>` is the value of top-level `<selector>` | `command = "sh"`; for `file:` `args = ["-c", <script>, "aprofile-key", "<path>"]` with the script `k=; IFS= read -r k < "$1"; [ -n "$k" ] \|\| { printf 'aprofile: reference file:%s is missing, unreadable or empty\n' "$1" >&2; exit 1; }; printf "%s" "$k"` (the path arrives as `$1`, never in the script text); for `env:` `args = ["-c", <script>]` with the script `[ -n "${NAME:-}" ] \|\| { printf '%s\n' 'aprofile: reference env:NAME is unset or empty' >&2; exit 1; }; printf "%s" "$NAME"` |

Both key command forms fail closed, like the wrapper: a `file:` reference that is missing, unreadable or has an empty first line, or an `env:` variable that is unset or empty, makes the command exit 1 with the message above on standard error, so the harness reports the helper failure with its cause instead of sending an empty key.
They read the first line with the wrapper's own `IFS= read -r`, so they print exactly the value the wrapper resolves for the same reference.
The commands hold a path or a variable name, never a key value; a path is single-quoted and a variable name validated, so no value can inject shell code.

`{model:toml}` in `model_arg` expands to the model as a TOML basic string (`"…"` with `\` and `"`
escaped); `{model}` expands to the raw model. The wrapper shell-quotes each argument.

## Validation errors (file and field named, FR-012 of spec 001)

- `folder_launch.env` / `key_command.location`: not `file#key`, or file not classified.
- `folder_launch.env` / `key_command.location`: file is not a `.json` or `.toml` file.
  *Amended by spec 006 (FR-010, FR-012): the launch planner, which also places feature entries
  in JSON env blocks and nested TOML paths, parses and writes each file by its format, told by
  its extension in any letter case, so a file of another format cannot take launch entries.
  Before, such a file was parsed as JSON. A launch record entry left from an older definition in
  a file of another format is dropped when the file is gone and the definition no longer names
  it; while the file exists, sync reports that it cannot place launch settings there.*
- `key_command.form`: unknown form; `provider-auth` without `selector`.
- `launch_clear`: invalid name, config-folder variable, or `APROFILE_*`.
- `model_arg`: placeholder missing or repeated.
- `auth_kinds[].folder_key: true` without `folder_launch.key_command`.

`harness show` prints each new field with its origin, like existing fields.
