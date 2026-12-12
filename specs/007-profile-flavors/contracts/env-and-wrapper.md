# Environment and Wrapper Contract: Profile Flavors and Yolo

Extends `specs/004-corgi-integration/contracts/registry-and-env.md`. The registry is unchanged.

## New variables

| Variable | Direction | Rule |
|----------|-----------|------|
| `APROFILE_FLAVOR` | input | Selects a flavor. Empty, unset or `default`: no flavor. Consumed by the wrapper (unset before anything else) and never passed to the harness. |
| `APROFILE_ACTIVE_FLAVOR` | output | Set to the applied flavor's name; unset when no flavor applies. Protected contract variable. |
| `APROFILE_FLAVOR_VARS` | output | Space-separated names of the applied flavor's variables; unset when there are none. Never carried by the folder. Protected contract variable. |

## Wrapper order (changes in bold)

0. **Flavor selection: read and unset `APROFILE_FLAVOR`; unknown name: message on standard error, exit 2.**
1. Capture `env:` reference sources (profile and all flavors' sources). **A source an inherited `APROFILE_FLAVOR_VARS` names (and the cleanup does not protect) is captured as empty: an outer flavor's value is not the caller's own.**
2. Cleanup: inherited `APROFILE_SET_VARS` names; **inherited `APROFILE_FLAVOR_VARS` names (the protections FR-009 lists: PATH, HOME, the config-folder variable, contract variables, `_aprofile_*`; the `env:` source of a folder-carried key is not protected here, so an outer flavor's value never becomes a nested key)**; `unset` of `launch_clear`, own launch variables, `APROFILE_SET_VARS`, **`APROFILE_FLAVOR_VARS`, `APROFILE_ACTIVE_FLAVOR`**.
3. Config-dir redirect.
4. Contract variables.
5. Auth.
6. `HERDR_AGENT`.
7. Launch variables, `APROFILE_SET_VARS`.
8. **Flavor arm: the chosen flavor's variables (resolving only its references), `APROFILE_FLAVOR_VARS`, `APROFILE_ACTIVE_FLAVOR`, its model and effort options. The `unset` of the `_aprofile_src_*` capture temporaries moves from step 7 to after this step.**
9. **Yolo: effective value (profile, overridden by the flavor); skipped when one of the caller's own arguments (not the options the wrapper adds) is one of the definition's `yolo.permission_options`, the caller options that already set the permission mode: exactly, or for a long option (`--opt`) also as `--opt=value`; a short option (`-a`) matches only exactly. The scan stops at `--`: later arguments are operands. So a caller's approval policy, sandbox choice or permission mode is never combined with the wrapper's yolo option.**
10. Config-dir check, binary check, pre-launch hook.
11. Exec: today's line for profiles with no flavors and yolo off; otherwise `exec '<binary>' "$@"` after `set --` prepends, giving the argument order `[yolo] [model] [effort] <caller args>`, where model is the flavor's model option or, when the flavor sets none, the profile's `model_arg` options.

## Unknown flavor message

```text
aprofile: profile claude/work has no flavor 'dep'; its flavors: deep, quick (after changing flavors, run: aprofile sync)
aprofile: profile claude/work has no flavor 'dep'; it has no flavors (after changing flavors, run: aprofile sync)
```

A requested name with unprintable characters is shown as `(a name with unprintable characters)`, so
no control sequence reaches the terminal. A failed reference of the chosen flavor names it:
`aprofile: profile claude/work flavor deep: reference env:SRC is unset or empty` (exit 1).
