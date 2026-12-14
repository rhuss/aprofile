# Data Model: Export Targets

## Profile (extended)

Stored in `<config dir>/profiles/<harness>/<name>.yaml` (unchanged location).

| Field | YAML | Type | Default | Notes |
|-------|------|------|---------|-------|
| ExportTo | `export_to` | list of string | empty (omitted) | FR-001; stored sorted, duplicates collapsed on load and save |

Target-name rule (the only one aprofile applies, FR-001): non-empty, no whitespace. Nothing else
is validated against settings; `doctor` reports markers without a configured command (FR-010).

`copy` carries `export_to` unchanged, same-harness and cross-harness (key entity rule).

## Settings (extended)

| Field | YAML | Type | Notes |
|-------|------|------|-------|
| Exports | `exports` | map of name → command array | FR-002; loaded leniently (research R3) |

```yaml
exports:
  corgi:
    - /Users/roland/Projects/upstream/corgi/corgi-extensions/bin/corgi-aprofile-export
```

Each entry decodes as a `[]string` (argv, never a shell string). An entry that fails to decode
becomes a `Settings.ExportProblems` line ("exports.corgi: expected a list of arguments") and is
skipped at run time with a warning; the rest of settings still loads. The command's first
element SHOULD be an absolute path (adapters on machines whose daemon lacks the bin dir need
it; the document's paths are absolute, the executable is the adapter's own business).

## Registry (extended, additive at format_version 1)

`registry.Entry` gains, per profile:

| Field | JSON | Type | Notes |
|-------|------|------|-------|
| ExportTo | `export_to` | []string | FR-011; sorted, unique; empty array when none |
| Yolo | `yolo` | bool | FR-011; the profile's yolo; `false` when unset |
| Flavors | `flavors` | []RegFlavor | FR-011; sorted by name; empty array when none |

`RegFlavor` (exported: the registry entry type is a public interface): `name` (string),
`label` (string), `yolo` (bool, the effective value).

`FormatVersion` stays 1 (research R6; the additive convention the registry already follows).
Secrets never appear here or in the document (Principle IV).

## Export document (version 1)

Built from the profile store and `config.Paths` (never the registry), per target, and sent on
the target command's stdin. Go shape (JSON key order fixed by declaration order):

```go
type Document struct {
    Version  int       `json:"version"`   // 1
    Target   string    `json:"target"`
    Profiles []DProfile `json:"profiles"`
}

type DProfile struct {
    Harness     string    `json:"harness"`
    Name        string    `json:"name"`
    Label       string    `json:"label"`
    ConfigDir   string    `json:"config_dir"`
    WrapperPath string    `json:"wrapper_path"`
    Yolo        bool      `json:"yolo"`
    Flavors     []DFlavor `json:"flavors"`
}

type DFlavor struct {
    Name  string `json:"name"`
    Label string `json:"label"`
    Yolo  bool   `json:"yolo"` // effective: flavor's explicit value, else the profile's
}
```

Rules:

- `profiles` holds exactly the store's current profiles marked for `target` (ordered by harness,
  then name; flavors by name).
- `config_dir` and `wrapper_path` are absolute; `wrapper_path` comes from the shared
  wrapper-name helper (research R4).
- Fields that never appear: model, effort, endpoints, environment variables, colors, icons,
  auth kind, auth references, share level, secret values, secret references (FR-005).
- Marshal is deterministic: fixed key order, two-space indent, `SetEscapeHTML(false)`, trailing
  newline; identical store state yields a byte-identical document (clarify 2026-12-13).

## Effective yolo

One definition, `profile.Profile.FlavorYolo(f)`: `f.Yolo` when set, else the profile's `Yolo`
(research R8). The document, the registry entry and (already, spec 007) the wrapper all express
this same rule.

## Target run (runtime only, persisted nowhere)

| Concept | Detail |
|---------|--------|
| Trigger | after the registry write of a non-dry-run `sync` (research R1) |
| Scope | every configured target, or only `Options.ExportOnly` when set (`sync --export`) |
| Command | configured argv, verbatim; document on stdin (`bytes.Reader`); inherited cwd and environment |
| Order | target names, sorted |
| Timeout | 30 s per command (`exec.CommandContext`); timeout kills and warns |
| Outcome | `ok`, `failed` (non-zero exit or start failure), `timeout`; captured output discarded on `ok`, shown in the warning otherwise |
| Exit status | never affects the aprofile command's (FR-007); carried in `sync.Result.ExportRuns`, printed to stderr by the CLI, additive `export_targets` in `sync --json` |
| State kept | none; aprofile records nothing about what it sent |
