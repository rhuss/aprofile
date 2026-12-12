# Data Model: Profile Features (Curated Harness Capability Toggles)

**Date**: 2026-11-13 | **Spec**: [spec.md](spec.md) | **Plan**: [plan.md](plan.md)

## Entities

### Feature catalog entry (`internal/feature`)

| Field | Type | Notes |
|-------|------|-------|
| `ID` | string | `telemetry`, `automode-log`; stable, used in CLI flags and records |
| `Group` | string | display group: `telemetry` or `logging` |
| `Params` | []Param | ordered; empty for automode-log |

**Param**:

| Field | Type | Notes |
|-------|------|-------|
| `Name` | string | `traces`, `logs`, `endpoint`, `protocol` |
| `Type` | enum | `bool`, `string`, `enum` |
| `Values` | []string | for `enum` params; cross-harness union, validated per harness against the capability mapping |

Built-in v1 catalog: `telemetry` (group telemetry; params traces:bool, logs:bool,
endpoint:string, protocol:enum), `automode-log` (group logging; no params).

### Capability mapping (harness definition YAML, `features:` key)

Per feature id, in each `internal/harness/builtin/*.yaml` and overridable in `harnesses.d`:

| Field | Type | Notes |
|-------|------|-------|
| `params` | map name → param support | `default` (value), `values` (enum list, per harness) |
| `place` | []placement rule | ordered; the entries an enabled feature places |

**Placement rule**:

| Field | Type | Notes |
|-------|------|-------|
| `file` | string | definition-classified settings path, e.g. `settings.json`, `config.toml` |
| `location` | string | launch-record location: `env.<NAME>` (JSON env) or dotted TOML path (`otel.exporter`) |
| `value` | literal or `{param:<name>}` | resolved against feature state; literals for fixed values |
| `when` | param name (optional) | rule applies only when the bool param is on (telemetry signals) |

Claude Code `features.telemetry` places (in order): `env.CLAUDE_CODE_ENABLE_TELEMETRY=1`,
`env.OTEL_TRACES_EXPORTER=otlp` (when traces), `env.OTEL_LOGS_EXPORTER=otlp` (when logs),
`env.OTEL_EXPORTER_OTLP_ENDPOINT={param:endpoint}`, `env.OTEL_EXPORTER_OTLP_PROTOCOL={param:protocol}`,
`env.CLAUDE_CODE_ENHANCED_TELEMETRY_BETA=1` (when traces). A signal that is off places its
exporter entry as `none` (FR-011), so the rule set covers both branches of each signal.
`features.automode-log` places `env.AUTOMODE_DECISION_LOG=1`.

Codex `features.telemetry` places: `otel.exporter` and `otel.trace_exporter` (inline-table
values per research R1, `none` for off signals), `otel` endpoint/protocol fields as required by
the encoding. Codex declares no `automode-log`.

Validation rules (loader): feature ids must exist in the catalog; param names must match the
catalog; enum `values`/`default` must be consistent (default ∈ values); placement `file` must
be a classified settings path the profile owns at `content`/`none`.

### Feature state (profile record, `internal/profile`)

```yaml
features:
  - feature: telemetry
    params:
      traces: "on"
      logs: "off"
      endpoint: https://otlp.example.com
      protocol: http/protobuf
```

| Field | Type | Notes |
|-------|------|-------|
| `Feature` | string | catalog id |
| `Params` | map[string]string | string values; validated at mutation time; invalid stored values load with a `LoadWarning` and place nothing |

Lifecycle: created/updated by `features` mutations; carried by `copy` (dropped with a report
line when the target harness lacks the feature); cleared by `edit --share all` (with a
warning); deleted with the profile.

### Launch record entries (new `original` field, new producers)

Feature placement uses `launch.Entry{File, Location, Replaced, Original}`. The record gains
one optional field, `original` (`omitempty`); the format version stays 1, and a record without
the field reads as before:

- `Replaced` is used only by provider-auth key blocks (spec 004 FR-009): the keys of the
  selected provider an `auth` block replaced, each with its raw TOML value
  (`"replaced": {"env_key": "\"OPENAI_API_KEY\""}`). Feature entries never write it.
- `Original` holds, for a feature entry that replaced a hand-written value, that whole value,
  restored when the feature is disabled (SC-002): raw JSON for a JSON file (`"console"`,
  `null` or `""`, so an explicit empty or null value is restored too), and a TOML document
  `value = ...` for a TOML file, so a nested table round-trips. It is empty when the entry
  replaced nothing; a captured value is never empty in either encoding.
- JSON env entries: `File: settings.json`, `Location: env.OTEL_TRACES_EXPORTER`, `Original`
  holds the hand-written value it replaced.
- Nested TOML entries: `File: config.toml`, `Location: otel.exporter` (dotted path; the
  existing dotted-path convention covers nested subtrees), `Original` holds the replaced value
  or subtree.
- Legacy records: records written before `original` existed kept a feature entry's whole
  original under the empty key of `Replaced` (`"replaced": {"": "\"console\""}`). Loading a
  record (and planning from one) moves that value to `Original` and drops the empty key, so
  such records keep restoring what their feature entries replaced; the next save writes the
  new form.

State transitions (maintained by `sync`, idempotent): absent → placed (feature enabled),
placed → removed with restore of `Original` (feature disabled), placed → reported stale
(value differs from the derived want), orphaned → removed (record entry without desired
state, e.g. after `edit --share all`).

Storage protocol (new with this feature):

- **Per-profile lock.** Every transaction on a profile's record takes an exclusive
  cross-process `flock` on `<data>/aprofile/managed-launch/<harness>/<name>.json.lock` and
  holds it until the transaction ends: `sync` and `login` (which places the folder's launch
  entries before the login flow, FR-020) hold it across load, plan, settings write and
  record save, so two concurrent runs cannot interleave and lose a recovery value. `sync`
  lists the profiles before it takes the lock, so under the lock it reads the profile again
  and changes nothing for it (a problem naming the profile) when another command saved it in
  between. `copy` holds the target's lock while it writes the target's settings files,
  prepares its config dir, forgets the recovery values of what it replaced and saves the
  target profile; `settings pull` holds it while it merges the default setup's settings,
  refreshes the originals of the feature entries it overwrote and places the launch entries
  again. Record-only updates (`edit --share all` dropping linked files), `rename` (which locks
  the old and new paths in sorted order) and `remove --purge` take the same lock. Dry runs
  only read and take no lock. The lock is released when the file is closed, also when the
  process dies.
- **Persistent lock files.** The `.lock` files are created with mode 0600 and are never
  removed, not even when the record is deleted, renamed or never existed: unlinking a lock file
  would let a new caller lock a fresh inode while a waiter still holds the old one. A deleted
  or renamed profile can therefore leave an empty `<name>.json.lock` behind; it holds no data
  and is safe to delete by hand when no aprofile process runs.
- **Private permissions.** Feature records can hold a replaced hand-written value
  (`Original`), which may be a private setting such as an exporter credential, so records are
  private. Record files are written with mode 0600, and the `managed-launch` directory and its
  per-harness directories with 0700. Every save repairs these modes, even when the record content is
  unchanged (records and directories that earlier versions created with 0644 and 0755 are
  tightened on the next `sync`); a rename repairs the record's mode before it moves.
  Directories above `managed-launch` (the XDG data directory) keep their permissions.

## Relationships

- Profile 1..* FeatureState (ordered by feature id in the record).
- FeatureState *..1 catalog Feature (id reference; unknown ids at load warn and place
  nothing).
- Capability mapping: harness *..* catalog feature (a harness supports a subset).
- FeatureState + capability mapping → desired launch entries → launch Record entries.

## Invariants

- The record never stores values aprofile derived, only locations and replaced user values
  (Principle IV).
- A profile at share level `all` has no feature placements; mutations are refused and stored
  state is cleared on the way in via `edit --share all` (FR-013/FR-014).
- A feature's env names never collide with the profile's extra env names (checked at mutation
  time, both directions; drift reported at sync/show time).
- Placement is idempotent: two syncs yield one state (Principle II).
