# Idea Inbox

Out-of-scope ideas captured from reviews and conversations, waiting for a brainstorm.

### remove-cc-deck-import
- **Source**: conversation
- **Date**: 2026-11-04
- **Reference**: 002-profile-isolation-levels (clarify session)
- **Summary**: Remove `aprofile import cc-deck` (slice one FR-045, about 700 lines in
  `internal/importer/` and `internal/cli/import.go`). There is a single cc-deck installation,
  which can be ported by hand with `aprofile add <harness>/<name> --adopt --share <level>`.
  Removal touches the code and tests, retires FR-045 and the `import --overwrite*` exceptions
  (constitution Principle II, slice one FR-019), the "one-time cc-deck import" scope line in the
  constitution's Technical Constraints, and the README.
> Spec 002 keeps `import` working and only records that it picks a share level the same way `add`
> does (global default or `--share`), so the cleanup can happen independently.

### intermediate-symlink-checks

- **Source**: deep-review
- **Date**: 2026-11-04
- **Reference**: 002-profile-isolation-levels
- **Summary**: Link checks look only at the final path component; a symlinked intermediate directory (for example a hand-linked `config/opencode`) is not detected.

> Writes beneath such a directory would reach the default setup; a helper that checks every component between the config dir and the entry would close this.

### shared-treatment-decision-table

- **Source**: deep-review
- **Date**: 2026-11-04
- **Reference**: 002-profile-isolation-levels
- **Summary**: `layer.Treatments` reimplements the planner's per-category decision table instead of sharing one function.

> Two copies of the table are the most likely place for `show`, dry runs and `sync` to drift apart (SC-006).

### split-event-groups-planner

- **Source**: deep-review
- **Date**: 2026-11-04
- **Reference**: 002-profile-isolation-levels
- **Summary**: `planEventGroups` holds several record-state transitions in one long function.

> Splitting it into classify, resolve divergence and assemble steps would make each transition testable on its own.

### importer-external-credential-paths

- **Source**: deep-review
- **Date**: 2026-11-06
- **Reference**: 001-aprofile-standalone-profile-cli
- **Summary**: `import cc-deck` copies any absolute credential file that cc-deck's config names, from any location, into a private copy.

> This matches cc-deck's own behavior, and the trust boundary is the user's config. Listing files outside cc-deck's own folders in `--dry-run` would make that visible.

### flag-value-drop-keeps-server

- **Source**: deep-review
- **Date**: 2026-11-06
- **Reference**: 001-aprofile-standalone-profile-cli
- **Summary**: When an MCP conversion drops a whole `--flag=value` argument, the server is still written and starts without that option.

> It is reported in the drop list, but a server that loses a credential flag may fail at runtime; a stronger signal (or a per-server skip option) could help.

### sync-summary-with-problems

- **Source**: deep-review
- **Date**: 2026-11-06
- **Reference**: 001-aprofile-standalone-profile-cli
- **Summary**: sync's summary says "0 changes" next to "completed with problems".

> The summary line could count problems too, so a run with a missing hook doesn't read as fully up to date.

### history-store-permissions

- **Source**: deep-review
- **Date**: 2026-11-07
- **Reference**: 003-history-groups
- **Summary**: Group stores and set-aside dirs are 0755 like profile dirs, yet they collect transcripts of several profiles.

> Tighten to 0700 together with profile dirs if those ever change.

### former-history-link-record

- **Source**: deep-review
- **Date**: 2026-11-07
- **Reference**: 003-history-groups
- **Summary**: Nothing records which links aprofile created as history links, so a home member's former history entry reclassified to a private category cannot be told apart from a hand-made leak.

> A small per-profile record of history links would let sync detach former history links safely without weakening the spec 002 --fix-links contract.

### join-removes-emptied-tree-principle

- **Source**: deep-review
- **Date**: 2026-11-07
- **Reference**: 003-history-groups
- **Summary**: Constitution Principle II does not name the join's removal of an emptied entry tree explicitly.

> Consider naming it in the next constitution amendment.

### list-json-carries-flavors

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: `list --json` now carries each profile's `yolo` and `flavors` because it shares `profileJSON` with `show --json`; the contract mentions only `show`.

> An additive, undocumented schema change to machine-readable output; document it or move the fields to `showJSON`.

### yolo-permission-options-include-args

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: A `harnesses.d` override whose `yolo.permission_options` (formerly `yolo.equivalents`) omits `args[0]` drops it from the caller scan, so the exact flag the wrapper adds can be passed twice.

> The wrapper's own yolo option always means yolo; the scan could include it by definition.

### tui-shows-literal-values

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: The TUI flavor edit form shows stored literal variable values in clear text, the first surface that does.

> show, list, doctor and --json withhold literal values; the edit form needs them to edit, but this deserves a conscious decision.

### mixed-version-upgrade-note

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: A wrapper written before flavors ignores `APROFILE_FLAVOR` until sync, and an older binary drops `yolo` and `flavors` when it saves a profile.

> A release note: run `aprofile sync` after upgrading and do not mix aprofile versions.

### tui-obsolete-flavor-settings

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: A stored flavor model or yolo the harness no longer takes is kept by the TUI edit (its field is hidden) and can only be cleared with `flavor edit --unset`.

> Matches FR-014 and FR-022 today; a TUI could offer clearing such settings.

### flavor-vars-protection-wording

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: FR-009 says the `APROFILE_FLAVOR_VARS` cleanup has the same protections as `APROFILE_SET_VARS`; it now deliberately clears a folder-carried key's `env:` source that the other cleanup keeps.

> Say so in the spec and README when the spec evolves.

### flavor-env-flag-parse-once

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: `internal/cli/flavor.go` (`parseFlavorEnv`, `upsertFlavorEnv`) holds a third copy of the `--env`/`--env-literal` parse and validate rule next to the `add` and `edit` loops, and `upsertFlavorEnv` duplicates `upsertEnv` (review R-2).

> One `parseEnvFlag(kv, literal)` and a slice-based `upsertEnv` would serve the profile and the flavor commands.

### wrapper-managed-names-one-source

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: The names a flavor may not use (`wrapper.FlavorVarReason`, `harness.ManagedVarNames`) and the names the cleanup protects (`wrapper.newModel`) are built in three places, with `HERDR_AGENT` hard-coded in the harness package (review R-3).

> Derive the refusal set and the protected lists from one helper in the wrapper package.

### flavor-arms-structured-problems

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: `wrapper.flavorArms` tracks the settings to drop with string keys (`"model:"`, `"env:"+name`) and checks yolo separately (review R-4).

> One function that returns the accepted flavor together with its problems would remove the key strings.

### show-flavor-issues-structured

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: `printYoloAndFlavors` in `internal/cli/list_show.go` recomputes `FlavorIssues` and parses their message text by prefix to place them under each flavor (review R-5).

> Pass the computed issues in and give `FitIssue` a structured flavor field.

### flavors-sorted-invariant

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: Flavors are sorted in five places (`sortedFlavors`, `FlavorNames`, `flavorArms`, `internal/launch/flavor.go`) although the store saves them sorted (review R-6).

> Treat sorted flavors as a profile invariant established on load and save.

### validate-extra-env-label

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: `profile.Validate` wraps extra variable errors as `"extra %w"`, which relies on every `validateExtraEnv` message starting with "env " (review R-7).

> A label parameter on `validateExtraEnv` would make the profile and flavor messages explicit.

### wrapper-quote-join

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: `quoteArgs` and `quotePatterns` in `internal/wrapper/wrapper.go` are the same function with different separators (review R-8).

> One `quoteJoin(values, sep)`; `permissionPatterns` could build on it too.

### env-error-position

- **Source**: deep-review
- **Date**: 2026-12-12
- **Reference**: 007-profile-flavors
- **Summary**: Since a malformed `--env` value is no longer echoed (it may be a secret), an error among several flavor variable lines or `--env` flags does not say which one failed (review R-19).

> Wrap the error with the line or flag position, for example `variables line 3: ...`.
### neutralize-anthropic-base-url

- **Source**: deep-review
- **Date**: 2026-11-10
- **Reference**: 005-neutralize-provider-switches
- **Summary**: Folder launches do not neutralize `ANTHROPIC_BASE_URL` (in `launch_clear`, not the auth-clearing list), so an exported base URL can redirect a login profile's OAuth bearer.

> Same threat class as the Vertex incident, with a credential leak instead of re-billing; spec 005 FR-001 scopes only the auth-clearing list.

### settings-pull-ignore-placed-entries

- **Source**: deep-review
- **Date**: 2026-11-10
- **Reference**: 005-neutralize-provider-switches
- **Summary**: `settings pull --replace` lists "removed: env" for every Claude profile at content because the diff ignores the launch record.

> Never reaches "nothing to change"; prompt and backup on every run; short window without neutralizing entries.

### empty-vs-unset-child-env

- **Source**: deep-review
- **Date**: 2026-11-10
- **Reference**: 005-neutralize-provider-switches
- **Summary**: Child processes of a folder launch see the auth-clearing names set to empty rather than unset.

> Tools that distinguish empty from unset may behave differently; a troubleshooting note would help.

### launch-record-version-skew

- **Source**: deep-review
- **Date**: 2026-11-10
- **Reference**: 005-neutralize-provider-switches
- **Summary**: An older aprofile binary's sync removes the neutralizing entries and a newer one re-adds them.

> The record format version did not change, so mixed binaries flip the folder between protected and unprotected.

### replaced-values-may-hold-secrets

- **Source**: deep-review
- **Date**: 2026-11-13
- **Reference**: 006-profile-features
- **Summary**: Capturing a hand-written Codex exporter subtree in the launch record's Replaced field can store authentication headers in a 0644 file.

> Spec 006's FR-012 mandates replace-and-restore and its Assumptions defer secret-bearing params, so this is a recorded tension; revisit when an OTLP-headers parameter lands (refuse secret-bearing subtrees, or store recovery data outside the record).

### endpoint-url-embedded-credentials

- **Source**: deep-review
- **Date**: 2026-11-13
- **Reference**: 006-profile-features
- **Summary**: The telemetry endpoint is a free string, so a URL with embedded user:pass credentials would land in the profile-private settings.json.

> V1 defers secret-bearing params; the ref/literal question the spec defers should also cover endpoint URLs when it is picked up.

### doctor-duplicated-settings-load

- **Source**: deep-review
- **Date**: 2026-12-13
- **Reference**: 008-corgi-account-inventory
- **Summary**: doctor.Run re-loads settings.yaml although its only CLI caller (runDoctor) already holds the loaded settings from newApp, keeping an unreachable error branch for library callers.

> Passing the loaded *config.Settings (as doctor already takes set and store) would remove the double load and the dead branch; revisit if doctor grows more settings-dependent checks.

### copy-carries-dead-declines

- **Source**: deep-review
- **Date**: 2026-12-16
- **Reference**: 009-hook-gap-resolution
- **Summary**: A same-harness `copy` carries declines into a `none`/`all` target unconditionally, where no gap finding can ever exist, so doctor immediately reports every carried decline as moot.

> FR-007 has no share-level exception, so this is spec-conformant; a level rule ("a target at none/all carries no declines, reported as left out") would mirror `carryFeaturesForLevel` if a future spec revision wants it.

### copy-report-pipe-encoding

- **Source**: deep-review
- **Date**: 2026-12-16
- **Reference**: 009-hook-gap-resolution
- **Summary**: The copy report encodes declines as pipe-joined strings ("event|matcher|command", contract-mandated), ambiguous when a hook command contains `|`, while doctor's `hook_gap` and show's `declined_hooks` carry the same triple as a structured object.

> A structured element (the `declineJSON` shape) would make the feature's three JSON surfaces consistent and unambiguous; the contract would need the same update.

### decline-command-secret-shape

- **Source**: deep-review
- **Date**: 2026-12-16
- **Reference**: 009-hook-gap-resolution
- **Summary**: A decline persists the default setup's hook command verbatim into the profile YAML without the secret-shaped-value check that `hook-sets import` and the library loader apply, and which the profile package's own doc comment promises on every load.

> Spec 009's FR-007 mandates storing the whole triple, so this is a recorded tension with spec 002's FR-028; either apply `secret.CheckPrefix` to decline fields or document `declined_hooks` as the FR-028 exception.

### decline-values-terminal-escaping

- **Source**: deep-review
- **Date**: 2026-12-16
- **Reference**: 009-hook-gap-resolution
- **Summary**: Decline event and matcher values reach the terminal raw in doctor messages, show output and fix lines (only the command is `%q`-escaped); `ExportTo` names reject control characters for exactly this reason, and nothing validates decline fields for them.

> A `hasControl` check in `Profile.Validate` or `%q`-escaping the matcher in `EntryText` would close the hardening gap; the threat model is weak (values originate in the user's own files).

### doctor-double-coverage-pass

- **Source**: deep-review
- **Date**: 2026-12-16
- **Reference**: 009-hook-gap-resolution
- **Summary**: For each content profile doctor runs `PlanHooks` (which computes `ApplyingSets` with `ValidateFor` over every library set and reads the profile hook file) and then `hookGapFindings` recomputes `ApplyingSets` and re-reads the same file.

> Quantified as microseconds against the two exec-hook subprocesses per profile, so no fix is owed today; exposing `Applying` on `HookPlan` would remove the double work and pin the plan's view and the coverage view together by construction.

### opencode-history-groups

- **Source**: conversation
- **Date**: 2026-12-16
- **Reference**: 003-history-groups; EnMaaS profile refresh design (~/.config/aprofile/design/2026-12-16-enmaas-profile-refresh-design.md)
- **Summary**: OpenCode keeps sessions in one SQLite database (data/opencode), so history groups cannot relink or merge its conversations the way they do for Claude Code, Codex and Pi. One-profile-per-model setups therefore fragment OpenCode sessions. A group would share the data dir across profiles (excluding data/opencode/auth.json, a credentials entry) and needs a story for two standalone servers writing one database.

> Filed while restructuring the EnMaaS profiles to one profile per model; the design accepted the split for now.

### repair-preview-as-one-type

- **Source**: deep-review
- **Date**: 2026-12-22
- **Reference**: 010-isolation-hardening
- **Summary**: The dry-run view of a repaired directory travels as two fields, `Repaired` and `Projected`, through three option structs (config patches, launch planner, wrapper renderer). They are only correct together.

> A caller that sets one and not the other gets a preview that differs from the real run, without an error. Bundle both in one `layer` type when another consumer appears.

### test-hook-for-late-link-checks

- **Source**: deep-review
- **Date**: 2026-12-22
- **Reference**: 010-isolation-hardening
- **Summary**: Four late link checks (temp file restore and removal, config patch write, launch entry write) can be removed without a failing test, because earlier checks in the same function cover everything except the short window right before the write.

> Only a test hook between the two checks could reach them. Worth it if one of these functions grows.
