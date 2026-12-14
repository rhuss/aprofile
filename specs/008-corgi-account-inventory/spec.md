# Feature Specification: Export Targets

**Feature Branch**: `008-corgi-account-inventory`

**Created**: 2026-12-13

**Status**: Draft

**Input**: Brainstorm `brainstorm/008-corgi-account-inventory.md`, revisits of 2026-12-11,
2026-12-12 and 2026-12-13, piece 2 of approach B: generic, opt-in export targets in aprofile. The
flavors and yolo they carry are spec `007-profile-flavors`. The Corgi adapter is a later,
separate piece in the corgi-extensions repository; this spec defines only the contract it
consumes.

## Context

aprofile's registry is its public interface, and integration so far is pull-only: herdr and Corgi
read what aprofile publishes, and aprofile never writes into them (constitution Principle V).
Corgi's launcher now also accepts pushed account inventories (tals/corgi#273, extended by
tals/corgi#285): an external tool calls `corgi account refresh -i - --readonly aprofile` and the
launcher lists the pushed accounts, each starting through its wrapper, with no hand-run `corgi
account` commands. Someone has to do the pushing, and the author's position is that managing
Corgi is aprofile's job to enable, not Corgi's.

This feature adds the generic half of that: **export targets**. A profile is marked with one or
more target names; the user's settings map each target name to a command; after every change to
its profiles, aprofile runs each configured target command once, feeding it a versioned document
that describes the profiles marked for it. aprofile does not interpret target names, does not
know any target's format and ships no target commands: the command that translates the document
into Corgi's inventory lives next to the other Corgi glue in corgi-extensions, so a format change
there is a `git pull`, not an aprofile release. The same hook point serves a future herdr or
status-line target unchanged.

The document a target receives is purpose-built, not the raw registry: it carries only the
profiles marked for that target, and none of the fields a target must never see (secret
references, color, icon, auth kind, share level). Flavors from spec 007 appear in it by name and
label with their effective yolo; their model, effort and environment variables stay in the
profile, applied by the wrapper through `APROFILE_FLAVOR`, so there is exactly one translator per
flavor value (the wrapper) and no drift between a start from the shell and one from a launcher.

## Clarifications

### Session 2026-12-13 (brainstorm)

- Q: When the target's state drifted from what was last pushed, does aprofile overwrite or
  refuse? → A: Neither: the comparison belongs to the target command, which keeps its own record
  of its last push. aprofile keeps no record of what it sent and does no comparison; a target
  that refuses (exits non-zero) is a warned failure like any other.
- Q: What does a target command receive on stdin? → A: The versioned export document below, for
  that target's marked profiles only.
- Q: Do targets also run on a `sync` that changes nothing? → A: Yes. Every command that rewrites
  the registry runs the targets, including rewrites with identical content. Identical pushes are
  the no-drift case, so they are idempotent, and no change-detection state exists in aprofile.
- Q: Does Corgi's launcher preview pass a launch's `env` to the wrapper when it asks for the
  model? → A: No (`src/providers/claude/launcher.ts` in Corgi builds the probe from the account
  env only), so a flavor row shows the profile's model in the launcher. Accepted: the export
  carries no models, and per-launch models stay dropped because two translators would drift.
- Q: Should the registry pass to targets wholesale? → A: No. A purpose-built document sends the
  least a target needs and keeps unmarked profiles and secret references out (decided with the
  2026-12-11 requirements).

### Session 2026-12-13 (clarify)

- Q: Must identical profile state always produce an identical document? → A: Yes. Profiles are
  ordered by harness then name, flavors by name, object keys and formatting are fixed, so a
  rewrite that changes nothing produces a byte-identical document. Adapters that keep a copy of
  what they last pushed and diff it against the target's state depend on this.
- Q: What exactly does a target command see when aprofile runs it? → A: Its configured argument
  array, verbatim, and the document as its only input on stdin; aprofile appends no arguments and
  passes none through the environment. The command runs in the aprofile command's working
  directory, and the document's absolute paths are the only location contract it may rely on.
- Q: Is the document built from the registry or from the profile store? → A: From the profile
  store, the current state of the profiles, so an unsynced marker or flavor shows in
  `aprofile export` immediately. Every registry rewrite happens from the store, so a document
  built from the store is exactly what the next automatic run sends. The registry's own new
  fields (FR-011) are for pull-readers; the document builder never reads the registry.

### Session 2026-12-13 (code review decisions)

- Q: What environment does a target command inherit? → A: The aprofile command's full
  environment and working directory, unchanged: aprofile adds nothing and removes nothing. The
  adapter needs the caller's `PATH` for its own tools (`corgi`, `jq`), and the document's
  absolute paths remain the only location contract aprofile itself promises. This replaces the
  draft assumption of a "minimal" environment, which the run never had.
- Q: What counts as a valid target name, beyond non-empty and no whitespace? → A: No control
  characters either: names reach aprofile's own terminal output (doctor, `show`, `sync`
  warnings), so a name must not carry terminal escape sequences (the codebase's control
  character rule, as `bin_dir` already enforces).
- Q: A malformed `exports` entry is skipped, but how is its warning delivered at run time? →
  A: As its own target outcome: one warned, failed entry in the run results (stderr warning,
  `sync --json` `export_targets`), exactly like a target command that fails, in addition to
  the doctor report. `sync --export <malformed>` fails fast with the reason.
- Q: A target exits 0 while a background process it spawned still holds the output pipes: did
  it succeed? → A: Yes. The bounded grace exists for that case; the run counts as ok and
  stays silent (the command's own work finished).
- Q: How much of a failing target's output is shown? → A: The first 64 KiB, clearly marked as
  truncated: the warning serves diagnosis, and a chatty target must not flood the terminal,
  memory or `sync --json` during the bounded window.

### Session 2026-12-13 (plan decisions)

- Q: Which commands run the targets, given how aprofile actually works? → A: Exactly the
  commands that rewrite the registry. Today that is `sync` alone: `add`, `edit`, `copy`,
  `rename`, `remove` and `flavor` change the profile store and tell the author to run
  `aprofile sync`, whose registry write is what makes any profile change complete (wrappers and
  registry update only there). Every sync runs the targets after the registry write, changed or
  not, so the promise "after any profile change, the target is current" holds: the change is
  done by the sync that follows it. `sync --dry-run` writes nothing and never runs targets.
- Q: Does the registry's format version number rise for the new fields? → A: No. The registry's
  established convention (specs 001, 002, 003, 004) adds fields at `format_version` 1 with a
  per-field comment; raising the number would break readers that pin it, which FR-011 forbids
  ("without breaking existing readers"). FR-011's "raised accordingly" is met by that
  convention.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Mark profiles and push to a target (Priority: P1)

The author's daily profiles should appear in Corgi's launcher. They add an `exports` section to
their settings mapping the name `corgi` to the adapter command as an argument array, mark the
daily profiles for `corgi`, and continue working as before. The next `aprofile sync` rebuilds the
registry and then runs the target once, feeding it the document; the adapter turns it into
Corgi's inventory and refreshes the daemon. `aprofile export corgi` shows, at any time, exactly
what would be sent.

**Why this priority**: This is the whole value: one settings section and one marker per profile,
and every later change reaches the target with no further commands.

**Independent Test**: Configure a target whose command is a script that copies stdin to a file,
mark two profiles, run `aprofile sync`, and compare the captured document against
`aprofile export corgi`.

**Acceptance Scenarios**:

1. **Given** a configured target `corgi` and profiles `claude/work` and `claude/private` marked
   for it, **When** the author runs `aprofile sync`, **Then** the target command runs exactly
   once, after the registry is written, and receives on stdin a document whose `profiles`
   contains exactly those two.
2. **Given** `claude/work` has a flavor `deep` while `claude/vertex-old` is not marked, **When**
   the document is built, **Then** the flavor appears under `claude/work` with its name, its
   label and its effective yolo, and `claude/vertex-old` appears nowhere in the document.
3. **Given** flavor `deep` sets a model, an effort and a variable, **When** the document is
   built, **Then** the flavor's entry carries none of them; they stay in the profile for the
   wrapper to apply.
4. **Given** a profile whose environment or endpoint settings hold secret values, **When** the
   document is built, **Then** it contains no secret values and no references to them.
5. **Given** the author runs `aprofile export corgi`, **Then** stdout is the document the
   automatic run would send, and nothing else.

---

### User Story 2 - Every registry rewrite pushes, no-op rewrites included (Priority: P1)

Targets must never depend on the author remembering them. Every command that rewrites the
registry runs the targets once when it finishes; today that is `sync`, the command that makes
any profile change complete (`add`, `edit`, `copy`, `rename`, `remove`, `flavor` change the
store and hand over to it). A `sync` that rewrites identical content runs the targets too, so a
push is idempotent and no change-detection state exists anywhere in aprofile.

**Why this priority**: The promise is "after any profile change, the target is current";
skipping some trigger commands would make that promise conditional.

**Independent Test**: Repeat `aprofile sync` without changing anything and count target runs;
then change a profile with `aprofile edit`, sync, and count again.

**Acceptance Scenarios**:

1. **Given** a marked profile and a configured target, **When** the author changes the profile's
   label with `aprofile edit` and runs `aprofile sync`, **Then** the target runs after the
   registry is written, with the new label in the document.
2. **Given** no change to any profile, **When** the author runs `aprofile sync`, **Then** the
   target runs anyway and receives a document identical to the previous one.
3. **Given** a marked profile, **When** the author removes it with `aprofile remove` and runs
   `aprofile sync`, **Then** the target runs and the document no longer contains it.
4. **Given** the last profile marked for a target, **When** the author clears its marker and
   runs `aprofile sync`, **Then** the target still runs and receives a document with an empty
   `profiles` array, so the target can remove what it previously placed.
5. **Given** a registry rewrite that fails before the registry is written, **When** the command
   errors, **Then** no target runs.
6. **Given** `aprofile sync --dry-run`, **When** it runs, **Then** no target runs and nothing is
   sent anywhere.

---

### User Story 3 - A failing target never breaks aprofile (Priority: P1)

The target command is outside aprofile's control: it may be missing (a fresh machine, no
corgi-extensions clone), fail (the adapter refuses because the target's state drifted), or hang.
None of that may turn an aprofile command into a failure, and the other targets must still run.

**Why this priority**: Principle V in spirit: a missing or broken companion tool must never fail
an aprofile command; without that, enabling a target is a risk.

**Independent Test**: Point a target at a missing command, a failing script and a sleeping
script, run each aprofile command, and compare exit statuses and warnings with a run where no
target is configured.

**Acceptance Scenarios**:

1. **Given** a target command that exits non-zero after printing a diff to stderr, **When**
   `aprofile sync` runs it, **Then** aprofile prints a warning that names the target, its exit
   status and its output, and aprofile itself exits 0.
2. **Given** a target whose configured command does not exist, **When** any registry-rewriting
   command runs, **Then** aprofile warns that the target is not runnable and the command
   succeeds.
3. **Given** a target command that never terminates, **When** it runs, **Then** aprofile kills
   it after a bounded timeout, warns, and the aprofile command completes normally.
4. **Given** two configured targets of which the first fails, **When** a registry-rewriting
   command runs, **Then** the second target still runs.
5. **Given** a target command that succeeds, **When** it runs, **Then** its output is discarded
   and the aprofile command prints nothing about the target.

---

### User Story 4 - Run one target by hand (Priority: P2)

After a first install, after resetting the target, or after the author fixed a broken target,
they need to push again without touching a profile. `aprofile sync --export corgi` rebuilds as
usual but runs only that target; `aprofile export corgi` prints the document for piping and
debugging.

**Why this priority**: The automatic path needs a repair path, but it is only needed when
something was already set up.

**Independent Test**: Break a target's configuration, repair it, and restore the push with a
single `aprofile sync --export` call.

**Acceptance Scenarios**:

1. **Given** two configured targets, **When** the author runs `aprofile sync --export corgi`,
   **Then** the registry is rebuilt as usual and only the `corgi` target runs.
2. **Given** no profile marked for `proof`, **When** the author runs `aprofile export proof`,
   **Then** stdout is a valid document whose `profiles` array is empty.
3. **Given** no `migration` target in settings, **When** the author runs
   `aprofile sync --export migration`, **Then** the command exits non-zero with a message that
   names the configured targets.

---

### User Story 5 - doctor and show report target configuration (Priority: P2)

A marker without a command is a silent no-op. `aprofile doctor` reports profiles marked for a
target that settings do not configure, and a malformed `exports` section; `aprofile show` lists
a profile's targets so the marker is visible next to everything else.

**Why this priority**: The automatic path is only trustworthy if its blind spots are reported
somewhere the author already looks.

**Independent Test**: Mark a profile for an unconfigured target, run `doctor`, and read the
report naming the missing settings key; configure it and confirm the warning disappears.

**Acceptance Scenarios**:

1. **Given** a profile marked for `herdr` with no `herdr` entry in `exports`, **When** the author
   runs `aprofile doctor`, **Then** the report names the profile and the settings key to add.
2. **Given** an `exports` entry whose command is not an argument array (for example a shell
   string), **When** the author runs `aprofile doctor`, **Then** the report names the entry as a
   configuration error, and at run time the target is skipped with a warning.
3. **Given** a profile marked for two targets, **When** the author runs `aprofile show`, **Then**
   the output lists both target names.

---

### Edge Cases

- The last profile marked for a target is unmarked or removed: the target still receives a valid
  document with an empty `profiles` array (User Story 2, scenario 4); a configured target with no
  marked profiles receives the same empty document on every rewrite.
- A profile is marked for several targets: each target's document contains it; the documents are
  independent and each names only its own target.
- A profile's marker lists the same target twice: the document and the registry list it once.
- A profile is marked for a target that settings do not configure: nothing runs for it at run
  time (there is no command to warn about), and `doctor` names it (FR-010).
- Two aprofile commands run concurrently: both may run the targets; targets are expected to be
  idempotent, and aprofile serializes nothing.
- The document is written to the target's stdin and stdin is closed before aprofile waits for
  exit, so a large document cannot deadlock a target that answers only after reading all of it.
- A profile's `name` or flavor `label` contains characters a target treats specially: aprofile
  sends them verbatim; escaping is the target adapter's business.
- The registry rewrite is a rename: the target runs once, after the write, with the document
  reflecting the new name.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: A profile MUST carry an `export_to` field: a list of target names it is exported
  to, empty when the profile is exported nowhere. aprofile MUST NOT interpret target names: any
  name accepted by a profile is valid for aprofile and is only looked up in settings. The same
  name appears once.
- **FR-002**: The user's settings MUST map each target name to a command given as an argument
  array (argv, never a shell string) under an `exports` section. aprofile MUST NOT ship,
  recommend or hard-code any target command, and MUST NOT know any target's data format. When
  aprofile runs a target, it passes the configured array verbatim and appends no arguments; the
  document on stdin is the command's only input beyond its own configuration.
- **FR-003**: `aprofile edit <profile> --export-to <target>` (repeatable) MUST set the profile's
  complete export list, and `aprofile edit <profile> --unset-export-to` MUST clear it. Both
  leave the change unsynced, like the other `edit` flags.
- **FR-004**: `aprofile show <profile>` MUST list the profile's export targets.
- **FR-005**: The export document MUST be a JSON object with a `version` integer (1), a `target`
  string naming the target it was built for, and a `profiles` array. Each profile entry MUST
  carry `harness`, `name`, `label`, `config_dir` (absolute), `wrapper_path` (absolute), `yolo`,
  and a `flavors` array whose entries carry the flavor's `name`, `label` and effective `yolo`
  (the flavor's explicit value wins over the profile's, spec 007). The document MUST contain
  only profiles marked for that target, and MUST NOT contain secret values, secret references,
  color, icon, auth kind, share level, model, effort, environment variables or endpoints. It
  MUST be deterministic: profiles ordered by harness then name, flavors by name, fixed key order
  and formatting, so the same profile state always yields a byte-identical document. It is built
  from the profile store, never read from the registry (FR-011's fields serve pull-readers
  only).
- **FR-006**: After every command that rewrites the registry, once per command and after the
  registry is written, aprofile MUST run every configured target's command exactly once, with
  that target's document on stdin, whether or not any profile is marked for it (an empty
  document included) and whether or not the rewrite changed anything. A rewrite that fails
  before the registry is written MUST NOT run targets, and neither MUST a dry run that writes
  nothing.
- **FR-007**: A target command that fails to start, exits non-zero, or exceeds a bounded timeout
  MUST produce a warning naming the target and, when there is any, the command's captured
  output; it MUST NOT change the exit status of the aprofile command, and it MUST NOT stop the
  remaining targets from running. A target that succeeds MUST NOT change aprofile's own output.
- **FR-008**: `aprofile export <target>` MUST print the document the automatic run would send
  for that target to stdout, and nothing else, for any target name (configured or not).
- **FR-009**: `aprofile sync --export <target>` MUST rebuild and sync as usual and then run only
  the named target, not the others. For a target no command is configured for, it MUST exit
  non-zero with a message naming the configured targets.
- **FR-010**: `aprofile doctor` MUST report (a) each profile marked for a target that settings
  do not configure, naming the settings entry to add, and (b) each `exports` entry whose command
  is not an argument array. At run time a malformed entry is a warned, skipped target (FR-007).
- **FR-011**: The registry (the public, versioned interface) MUST be extended additively with
  each profile's `export_to`, `yolo` and `flavors` (name, label, effective yolo), without
  breaking existing readers; the format version is raised accordingly. Generated registries MUST
  NOT contain secret values.
- **FR-012**: The constitution MUST be amended (MINOR, Principle V): integration remains
  pull-only for aprofile's own code, which continues to neither import from nor write into
  herdr, corgi or cc-deck; export targets the user enables may run commands that write into
  those tools, and running them is the configured command's doing, not aprofile's.

### Key Entities

- **Export target**: a name the user chooses, with the command settings map it to. Existing only
  as a settings key and a marker value; aprofile attaches no semantics.
- **Export marker** (`export_to`): the list of target names on a profile. Trivial data, carried
  by `copy` like the rest of the profile.
- **Export document**: the versioned JSON a target receives; per target, built from the profiles
  marked for it. The contract this spec fixes; the only coupling to adapters in other
  repositories.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: On a machine with a working adapter configured, a single `aprofile sync` (or any
  profile-changing command) brings the target's view up to date; no hand-run target command is
  part of any everyday flow.
- **SC-002**: Across every aprofile command, the exit status never differs because of a target:
  with a failing, missing or hanging target, commands succeed exactly as they do with none
  configured.
- **SC-003**: Profiles not marked for a target never appear in that target's document or in the
  output of `aprofile export <target>` (verifiable by diffing documents against the marked set).
- **SC-004**: The document and the extended registry contain no secret values for profiles whose
  settings hold secrets (verifiable by scanning generated output with the secret patterns
  `doctor` already knows).
- **SC-005**: Adding a new target (a new name in settings and in a profile's marker) works
  without any aprofile change or release; no aprofile command output names any specific target
  the user did not configure.

## Assumptions

- Flag shapes for setting and clearing the marker (`--export-to` repeatable as a complete list,
  `--unset-export-to` to clear) follow the existing `edit` flag conventions; the exact spelling
  is a plan-detail choice (Claude's proposal).
- The run timeout defaults to 30 seconds per target command and is not configurable in this
  feature (Claude's proposal; the brainstorm only required "a timeout bounds it").
- Target names are non-empty strings without whitespace or control characters; aprofile
  validates no more than that (Claude's proposal; the control-character rule was added in the
  code review session).
- A target runs with the aprofile command's working directory and inherits its environment
  unchanged; the adapter relies on absolute paths (the document's paths are absolute), not on
  aprofile's environment (Claude's proposal; the brainstorm stressed daemon `PATH`
  independence; the environment is inherited, not sanitized, per the code review session).
- The registry extension of FR-011 is this spec's answer to spec 007's note that the export spec
  extends the registry; additive fields, minor version bump (Claude's proposal).
- The TUI gains no export-target editing in this feature; the marker is set from the command
  line (scope discipline; add a form field when there is evidence of pain).
- Spec 007's flavors and yolo are complete and unchanged by this spec; this spec only reads
  their stored values.
