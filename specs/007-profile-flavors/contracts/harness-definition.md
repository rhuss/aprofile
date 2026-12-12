# Harness Definition Contract: Flavor and Yolo Fields

Extends `specs/004-corgi-integration/contracts/harness-definition.md`. Field shapes and built-in
values are in `../data-model.md`.

Validation (load error naming the field, as for other fields):

- `flavor_model_arg`: single-line entries, exactly one `{model}` or `{model:toml}` placeholder.
- `effort_arg`: single-line entries, exactly one `{effort}` or `{effort:toml}` placeholder;
  requires non-empty `effort_values`.
- `effort_values`: unique, non-empty, no whitespace; only valid with `effort_arg`.
- `yolo.args`: at least one entry, single-line, no placeholders. `yolo.permission_options`: the
  caller options that already set the permission mode (the yolo option, its aliases and every
  other option that chooses a mode, such as an approval policy or a sandbox); single-line entries
  starting with `-`; defaults to `yolo.args[0]`; required when `yolo.args` has more than one entry
  (the `args[0]` fallback would match the option name whatever its value). The wrapper matches each
  entry exactly and, for an entry starting with `--`, also in its `--opt=value` form; a short
  option such as `-a` matches only exactly (an attached value such as `-anever` is not recognized).
  `yolo.description`: required, non-empty, single line.
- All new names are added to `allFieldNames` (origin tracking in `harness show`) and printed by
  `harness show`. Overrides in `harnesses.d` follow the usual merge (mappings by key, lists
  replace, null removes).
