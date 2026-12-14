# Contract: Export Targets

The interfaces this feature exposes: the export document external adapters consume, the
settings section that configures them, and the CLI surfaces. Written for adapter authors (the
Corgi adapter in corgi-extensions is the first) and for the aprofile reference.

## The export document (version 1)

Sent on the target command's stdin on every automatic run, and printed by
`aprofile export <target>`. Complete example:

```json
{
  "version": 1,
  "target": "corgi",
  "profiles": [
    {
      "harness": "claude",
      "name": "work",
      "label": "Work",
      "config_dir": "/Users/roland/.local/share/aprofile/claude/work",
      "wrapper_path": "/Users/roland/.local/share/aprofile/bin/claude-work",
      "yolo": false,
      "flavors": [
        {
          "name": "deep",
          "label": "deep · Work",
          "yolo": false
        }
      ]
    }
  ]
}
```

Field rules (spec FR-005, [data-model.md](../data-model.md)):

| Field | Meaning |
|-------|---------|
| `version` | document schema version; 1. Additive changes keep 1; breaking changes bump it |
| `target` | the target name this document was built for; a misrouted document is detectable |
| `profiles[].harness`, `name` | profile identity, `harness/name` |
| `profiles[].label` | the profile's display label: its label, or its name when it has none, the same value the registry entry's `label` field carries (the fallback keeps the two public interfaces consistent; the code review session of 2026-12-13 resolved the draft's "" wording) |
| `profiles[].config_dir` | absolute path of the profile's isolated harness config dir; starting the harness under it (e.g. via the harness's own config-dir env var) reproduces the wrapper's isolation |
| `profiles[].wrapper_path` | absolute path of the exec-style wrapper; run it with the harness's arguments, including a per-run flavor selection via the `APROFILE_FLAVOR` environment variable |
| `profiles[].yolo` | the profile's full-bypass setting; the wrapper applies it, the target need not pass it |
| `profiles[].flavors[].name` | flavor name, `-`-separated lowercase; `APROFILE_FLAVOR=<name>` selects it on a start (the reserved name `default` selects no flavor) |
| `profiles[].flavors[].label` | the flavor's display label: the flavor name, then the profile's display label (`deep · Work`); flavor first, because a launcher truncates long labels and the flavor name is what tells a profile's flavor rows apart |
| `profiles[].flavors[].yolo` | the flavor's effective yolo (explicit value, else the profile's); the wrapper applies it |

Guarantees for adapters:

- **Stability**: identical profile state yields a byte-identical document (sorted profiles and
  flavors, fixed key order, two-space indent, trailing newline). An adapter may keep its push
  in a file and diff.
- **Minimal**: no secrets, no auth data, no per-harness settings beyond the names above ever
  appear. Fields a target should not rely on can be added only with a semantics note here and a
  `version`-level decision.
- **Scope**: a document contains exactly the profiles the author marked for `target`; removing
  the last marker produces `{"version": 1, "target": ..., "profiles": []}`, which the adapter
  should treat as "hold nothing from aprofile".
- **Omission means removal**: a profile absent from a document it used to appear in was unmarked
  or removed; the adapter drops what it placed for it.

Non-guarantees: flavor models, efforts and variables are the wrapper's business
(`APROFILE_FLAVOR`); the document never carries them. The wrapper's model is what a launcher
preview sees when it asks a wrapper account for its model.

## Settings section

```yaml
exports:
  corgi:
    - /absolute/path/to/adapter
    - --arg
    - value
```

- Name: any non-empty, whitespace-free string; aprofile attaches no semantics (FR-001, FR-002).
- Value: the command as an argument array. Shell strings are a configuration error `doctor`
  names; the target is then skipped at run time with a warning.
- ABI when aprofile runs it: the configured argv, verbatim, in the aprofile command's working
  directory and environment; the document is the command's only input beyond its own
  configuration (clarify 2026-12-13). Absolute paths are the only reliable location contract
  (a daemon started from launchd may lack interactive `PATH` entries).
- Failure semantics: non-zero exit, missing executable or exceeding 30 seconds produce a
  warning naming the target (with captured output); the aprofile command's exit status never
  changes, and other targets still run (FR-007).
- Marked-but-unconfigured: nothing runs for that name at run time; `doctor` names the settings
  entry to add.

## CLI surfaces

| Surface | Behavior |
|---------|----------|
| `aprofile edit <p> --export-to <target>` (repeatable) | sets the profile's complete export list; unsynced like other `edit` flags, followed by `aprofile sync` |
| `aprofile edit <p> --unset-export-to` | clears the list |
| `aprofile show <p>` | lists the profile's export targets (text and `--json`) |
| `aprofile export <target>` | prints the document for any target name, configured or not, exactly the bytes the automatic run would send |
| `aprofile sync [--export <target>]` | after a non-dry-run sync's registry write: every configured target, or only the named one; dry run writes nothing and runs nothing |
| `aprofile sync --export <unconfigured>` | exits non-zero before rebuilding, naming the configured targets |
| `aprofile doctor` | reports (a) markers without a configured target, (b) malformed `exports` entries |
| `aprofile sync --json` | new additive `export_targets` section: per target run `{target, status ("ok" \| "failed" \| "timeout"), exit_code, error?, output?}` (exit_code: the command's own exit status whenever a process ran, -1 on a signal kill; output only on non-ok runs, capped at the first 64 KiB; malformed entries appear as failed runs with error, exit_code 0), empty when none configured |

`sync --export <target>` limits which targets run; it never limits what sync rebuilds. The
automatic text output prints only warnings about targets (a succeeding target prints nothing,
FR-007; US3 scenario 5).
