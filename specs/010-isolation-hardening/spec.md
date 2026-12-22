# Feature Specification: Isolation Hardening

**Feature Branch**: `010-isolation-hardening`

**Created**: 2026-12-22

**Status**: Draft

**Input**: Brainstorm `brainstorm/012-isolation-hardening.md`: four gaps let something cross a
profile boundary or make a boundary check useless. An exported endpoint receives a login profile's
token, `sync` writes into the default setup through a linked parent directory, group stores and
profile folders are open to other local users, and `settings pull` never reports that nothing is
left to change.

## Context

All four gaps were reproduced on 2026-12-22 against the main branch (77ef0db) in a temporary home.

- **Endpoint**: spec 005 makes the profile folder neutralize the harness's auth-clearing list.
  Claude Code's endpoint variable `ANTHROPIC_BASE_URL` is not on that list; only wrappers clear it.
  A Claude Code 2.1.355 session started from the folder alone, with a dummy OAuth token and an
  exported endpoint, sent its auth header to that endpoint. With an empty folder entry for the
  variable, no request reached it and the default provider answered.
- **Linked parents**: the checks for leaking links look at the last path component only. With an
  OpenCode profile's `config/opencode` or a Pi profile's `agent` linked to the default setup, plain
  `sync` created files in the default setup and replaced an empty `skills/` there with a link to
  itself; `sync --relink --yes` did the same to a non-empty `skills/`, so its content survived only
  in aprofile's backup. `sync --fix-links` does not repair such a link, and `doctor` calls it an
  unclassified entry. This breaks Constitution Principle II.
- **Permissions**: profile folders, group stores and set-aside history are readable and traversable
  by other local users as far as aprofile's own directories are concerned. aprofile's launch
  records already live in a private directory.
- **Settings pull**: `settings pull` compares the profile's file including the entries aprofile
  placed in it, while `show` and `doctor` ignore them. `--replace` therefore always lists
  `removed: env`, and a plain pull lists a placed entry as changed whenever the default setup has
  another value for it. Every run asks, backs up and rewrites the file again.

A **linked parent** is a directory between a profile's config dir and one of its entries that is a
symbolic link.

## Clarifications

### Session 2026-12-22

Answered in ship pipeline mode with the recommended option (open to review):

- Q: Does a linked parent change the exit status of `sync`? → A: No; it is a note, like a leaking
  link today. `doctor` reports it as a problem.
- Q: When does `login` refuse? → A: Whenever the profile has a linked parent, because the harness
  itself writes the login wherever its folder leads.
- Q: Do links in the default setup's own path (a dotfiles repository, for example) count? → A: No;
  only components below the profile's config dir are checked.
- Q: What if a mode cannot really be tightened, for example on a file system without permissions?
  → A: `sync` checks the mode afterwards and reports a problem instead of a change, so it never
  claims the same change on every run.
- Q: How does machine-readable output change? → A: Only additively: linked parents and tightened
  directories appear as new steps or fields; existing fields keep their meaning.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - No command writes into the default setup through a linked directory (Priority: P1)

The user once linked `config/opencode` of an OpenCode profile to `~/.config/opencode` by hand. They
run `aprofile sync`. Nothing in `~/.config/opencode` changes. `sync` and `doctor` name the linked
directory, say that it leaks, and give `aprofile sync --fix-links` as the fix. After running that,
the profile has a real directory with the content its share level gives it, and the default setup is
still unchanged.

**Why this priority**: it is the only one of the four gaps that destroys user data, and it does so
outside the profile.

**Independent Test**: link a parent directory of a profile to a populated default setup, run each
command that writes into profiles, and compare the default setup byte for byte before and after.

**Acceptance Scenarios**:

1. **Given** a profile whose `config/opencode` (OpenCode) or `agent` (Pi) is a link to the default
   setup, **When** `sync` runs, **Then** no file, directory or link below the link target is
   created, changed or removed, and the linked directory is reported once as a leaking link with
   its target and the fix `aprofile sync --fix-links`.
2. **Given** that profile and a non-empty `skills/` in the default setup, **When**
   `sync --relink --yes` runs, **Then** the default setup's `skills/` is unchanged.
3. **Given** that profile, **When** `sync --fix-links` runs, **Then** the link is replaced with a
   real directory, the entries below it are prepared for the profile's share level in the same run,
   the default setup is unchanged, and the output says that earlier data stays in the link target.
4. **Given** the repaired profile, **When** `sync` runs again, **Then** it changes nothing.
5. **Given** that profile, **When** the user runs `doctor` or `show`, **Then** the linked directory
   is reported as a leaking link and not as an unclassified entry to classify.
6. **Given** that profile, **When** the user runs a command that would have to write below the link
   (`copy` or `mcp copy` into the profile, joining or leaving a history group, `login`), **Then**
   the command refuses before it changes anything and names the link and the fix.
7. **Given** other profiles without such a link, **When** `sync` runs, **Then** they are synced as
   usual.

---

### User Story 2 - A profile launched from its folder does not send its credentials to an exported endpoint (Priority: P1)

The user has an interactive-login Claude profile at share level `content`, registered in Corgi by
its folder. Corgi's daemon environment still exports `ANTHROPIC_BASE_URL` from an old gateway
experiment. After `aprofile sync`, a session started from the folder talks to the profile's own
provider and the gateway never sees the profile's token.

**Why this priority**: a leaked OAuth token is a credential leak, in the same class as the incident
that motivated spec 005.

**Independent Test**: create such a profile, run `sync`, start the harness with only the
config-folder variable set and the endpoint exported to a local listener; the listener receives no
request.

**Acceptance Scenarios**:

1. **Given** a Claude profile at `content` or `none` without an endpoint of its own, **When** `sync`
   runs, **Then** its settings file holds an empty entry for the endpoint variable, recorded as
   placed by aprofile, and a second `sync` changes nothing.
2. **Given** that profile, **When** a session starts from the folder alone with another endpoint
   exported, **Then** the session sees the empty value and not the exported one.
3. **Given** a profile that sets the endpoint itself (`--endpoint`, an extra variable or an
   exec-hook variable), **When** `sync` runs, **Then** no empty entry is placed and the profile's
   endpoint is used from the wrapper and, where the folder carries it, from the folder.
4. **Given** a profile without an endpoint whose own settings file holds a hand-written, non-empty
   endpoint, **When** `sync` runs, **Then** the entry becomes empty, and `sync` prints a note that
   names the variable (never its value) and the fix `aprofile edit <id> --endpoint <url>`.
5. **Given** any profile at share level `all`, **When** `sync` runs, **Then** nothing is written
   into its linked settings file.
6. **Given** that a profile gains an endpoint later, **When** `sync` runs, **Then** the empty entry
   is replaced with the profile's endpoint; when the endpoint is removed again, the empty entry
   returns.

---

### User Story 3 - A settings pull that has nothing to do says so (Priority: P2)

The user runs `aprofile settings pull claude/work --replace` and confirms. Later they run it again
to check. It answers that there is nothing to change, without a prompt, a backup or a rewrite.

**Why this priority**: a check that always reports a difference hides the real ones and trains the
user to confirm without reading.

**Independent Test**: pull twice, with and without `--replace`; the second run lists no change and
creates no backup.

**Acceptance Scenarios**:

1. **Given** a content profile whose settings match the default setup apart from entries aprofile
   placed, **When** the user runs `settings pull`, with or without `--replace` or `--dry-run`,
   **Then** it reports nothing to change, asks nothing, and creates no backup.
2. **Given** a default setup that holds its own value for an entry aprofile placed (a model, an
   endpoint, a key command), **When** the user pulls, **Then** that entry is not listed as changed
   or removed, and the profile's value stays.
3. **Given** a real difference next to placed entries, **When** the user pulls, **Then** only the
   real difference is listed, and after the pull the placed entries are in place.
4. **Given** a feature entry (spec 006) that replaced a hand-written value, and a default setup with
   another value for it, **When** the user pulls and later disables the feature, **Then** the value
   the pull brought is restored, as today, and a second pull reports nothing to change.

---

### User Story 4 - Other local users cannot read profiles or shared history (Priority: P3)

On a shared Linux machine with traversable home directories, another user cannot list or open
anything below the user's profile folders, history group stores and set-aside history.

**Why this priority**: the exposure needs a second local user and a traversable home, but the data
is transcripts of all accounts.

**Independent Test**: create the directories with open modes, run `sync`, and check that group and
others have no access to the three directories, that nothing below them changed, and that a second
`sync` changes nothing.

**Acceptance Scenarios**:

1. **Given** a fresh installation, **When** the first profile, history group or set-aside run is
   created, **Then** the directory that holds all profiles, group stores or set-aside history gives
   access to its owner only.
2. **Given** an existing installation with open directories, **When** `sync` runs, **Then** it
   removes the access of group and others from these directories, says so once, and leaves the modes
   of everything below them unchanged.
3. **Given** that installation, **When** `sync --dry-run` runs, **Then** it lists the change and
   makes none.
4. **Given** tightened directories, **When** `sync` runs again, **Then** it changes nothing.

### Edge Cases

- **Nested links**: when several components are links, the first one below the config dir is
  reported and repaired; everything below it counts as missing after the repair.
- **Dangling linked parent**: it is reported and repaired like any other; nothing is created at its
  target.
- **A linked parent that does not point at the default setup** (another disk, another profile): it
  is treated the same way, as the existing check does for an entry that is itself a link.
- **An entry nested below a directory that the profile links on purpose** (a content directory or a
  history entry with a more specific rule below it, possible with a `harnesses.d` override): nothing
  is written for the nested entry, and the intended link is not reported as a leak and not replaced
  by `--fix-links`.
- **The config dir itself is a link**: unchanged. Launch settings already refuse it; see
  Assumptions.
- **The link appears between planning and writing**: the write is refused and reported.
- **Hook sets** whose location lies below a linked parent are not placed or removed; the profile's
  hook record stays as it is, so the next `sync` after the repair completes it.
- **Share level change with a linked parent**: entries below the link are skipped and reported; the
  rest of the change applies, and `sync --fix-links` completes it.
- **Links in the default setup's own path** (`~/.config/opencode` kept in a dotfiles repository) are
  not linked parents; only components below the profile's config dir count.
- **Data written through the link earlier** (logins, sessions) stays in the link target. After the
  repair the profile may need a new login.
- **A harness without a folder `env` location or without an endpoint variable** gets no endpoint
  entry. Codex is unchanged: its login profiles ignore the exported variable (spec 005 research R2).
- **Tools started inside a session** see the endpoint variable set to an empty value. The Anthropic
  Python SDK (checked with 2.24.0) then uses an empty base URL and fails unless the caller passes
  one, while the TypeScript SDK falls back to the default. The documentation names this and the
  workaround of setting the endpoint on the profile.
- **Named keys** (`settings pull <id> env`): placed entries are ignored in the same way.
- **An unreadable launch record** during a pull: the command fails and changes nothing, instead of
  treating placed entries as the user's.
- **aprofile cannot change the mode** of one of the three directories (owned by another user): `sync`
  reports it as a problem and continues. The same holds for a file system that ignores the change.

## Requirements *(mandatory)*

### Functional Requirements

**Linked parents (amends spec 002 FR-034)**

- **FR-001**: No aprofile command MUST create, change, replace, link, move or remove anything below
  a linked parent of a profile. This covers config dir preparation at every share level, share level
  changes, `--relink`, history group joins and leaves, hook sets, launch and feature entries, config
  patches, MCP and settings writes, copying into a profile, and temporary-file cleanup.
- **FR-002**: The rule MUST hold at the moment of writing: a step planned before a parent became a
  link MUST be refused, not carried out through the link.
- **FR-003**: `sync` MUST report each linked parent once per profile, as a leaking link, with its
  path, its target and the fix `aprofile sync --fix-links`, and MUST continue with the profile's
  other entries and with other profiles, without changing its exit status. `doctor` MUST report it as a problem and `show` MUST mark
  it, with the same fix. None of them may suggest classifying it.
- **FR-004**: `sync --fix-links` MUST replace a linked parent with a real directory, never touching
  the link target, MUST prepare the entries below it in the same run as if they were missing, and
  MUST tell the user that earlier data stays in the link target. `--dry-run` MUST list exactly these
  steps.
- **FR-005**: A directory the profile links as intended (by its share level or its history group)
  MUST NOT be reported or repaired as a linked parent; entries with a more specific rule below it
  MUST be left alone.
- **FR-006**: `copy` and `mcp copy` into a profile, and history group joins and leaves, MUST
  refuse before changing anything when they would have to write below a linked parent; `login` MUST
  refuse for any linked parent, because the harness writes there itself. The error MUST name the link and the fix. `settings pull` MUST skip an entry below
  a linked parent and name the fix, as it does for a linked entry.

**Endpoint (amends spec 005 FR-001 and FR-002)**

- **FR-007**: For every profile whose harness declares a folder `env` location and an endpoint
  variable, and whose settings file is the profile's own, the folder MUST carry an empty entry for
  the endpoint variable unless the profile supplies that variable (endpoint setting, extra variable
  or exec-hook variable, whichever carrier). The variable MUST come from the harness definition.
- **FR-008**: These entries MUST be placed entries like the spec 005 entries: recorded, restored,
  removed when no longer wanted, reported as stale when they differ, listed by `--dry-run`, and
  never written at share level `all`. They MUST NOT make a folder not self-contained.
- **FR-009**: When such an entry replaces a non-empty value in the profile's own file, `sync` MUST
  print the spec 005 note, naming the variable but never the value, with the fix
  `aprofile edit <id> --endpoint <url>`.
- **FR-010**: Wrapper launches MUST behave as before, except that a hand-written endpoint in the
  profile's own settings file no longer applies (FR-009).
- **FR-011**: Before release, the team MUST repeat the listener check with a real interactive login
  and record the result in the feature's research notes. Automated tests MUST NOT use real
  credentials.

**Settings pull (amends spec 002 FR-018 and spec 004 FR-010)**

- **FR-012**: `settings pull`, with and without `--replace`, `--dry-run`, `--json` or named keys,
  MUST decide what differs without the entries recorded as placed by aprofile, on both sides. When
  nothing else differs it MUST report nothing to change and MUST NOT prompt, back up or write.
- **FR-013**: When something else differs, the listed changes MUST NOT include placed entries, and
  after the pull the placed entries MUST hold the profile's values.
- **FR-014**: For a feature entry with a recorded previous value, the pull MUST compare that
  previous value with the default setup, so disabling the feature later restores what the pull
  brought (spec 006 SC-002). Such a difference MUST be listed.
- **FR-015**: `settings pull`, `show` and `doctor` MUST agree on whether a content profile's settings
  differ from the default setup, for JSON settings files. An FR-014 difference, which only the pull
  looks at, is the one exception.

**Permissions**

- **FR-016**: The directories in aprofile's data directory that hold all profile config dirs, all
  history group stores and all set-aside history MUST give access to their owner only when aprofile
  creates them.
- **FR-017**: `sync` MUST remove the access of group and others from existing ones, MUST report that
  as a change (listed, not made, by `--dry-run`), and MUST NOT add permissions or change the mode of
  anything below them. It MUST check the result; a mode that is still open, or any failure, MUST be reported as a problem and MUST NOT stop the sync.

**Consistency and documentation**

- **FR-018**: All of this MUST stay idempotent: an unchanged installation yields no writes
  (Constitution Principle II).
- **FR-018a**: Machine-readable output (`--json`) MUST change only additively.
- **FR-019**: Specs 002 (FR-018, FR-034), 004 (FR-010) and 005 (FR-001, FR-002) MUST carry amendment
  notes, and the user documentation MUST describe the endpoint entry with its effect on tools
  started inside a session, the linked-parent report and repair, the private directories, and the
  changed pull result.

### Key Entities

- **Linked parent**: a symbolic link between a profile's config dir and an entry, not intended by
  the share level or history group. Attributes: path relative to the config dir, target.
- **Endpoint entry**: the empty folder entry for the definition's endpoint variable; a neutralizing
  entry in the sense of spec 005.
- **Placed entry**: an entry recorded in the profile's launch record (specs 004, 005, 006).
- **Private directory**: one of the three data directories that hold all profiles, all group stores
  or all set-aside history.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: With a linked parent in place, running every command of FR-001 and FR-006 leaves the
  default setup byte-identical, including its links and directory listing.
- **SC-002**: One `sync --fix-links` repairs any linked parent; the following `sync` reports 0
  changes and `doctor` no longer mentions it.
- **SC-003**: A folder-only session of a login profile with an exported endpoint sends 0 requests to
  that endpoint.
- **SC-004**: A second `settings pull` in a row, in every mode, reports nothing to change and creates
  0 backups.
- **SC-005**: After `sync`, group and others have no access to the three directories, and no mode
  below them changed.
- **SC-006**: `sync` run twice in a row reports 0 changes the second time for every profile and share
  level.
- **SC-007**: Every existing test passes, except assertions that encode the behavior changed here
  (the second pull listing `removed: env`, and lists of the exact neutralizing entries).

## Assumptions

- Decisions 1 to 3 of the brainstorm were accepted by Roland on 2026-12-22: replace a hand-written
  endpoint and print the note; close all three directories; skip, report and repair linked parents.
- Only the endpoint variable is added. Inherited model variables on a folder launch are an
  annoyance, not a leak, and stay as they are.
- The empty value is what neutralizes the variable, as in spec 005. Placing the provider's default
  URL instead would spare the Python SDK case, but needs a new definition field and was not chosen.
- No other user or service reads profile folders under a different user id. Containers that map the
  owner keep working.
- Closing the three directories is enough: their modes block access to everything below them. aprofile
  does not change modes inside a profile config dir (Constitution Principle II).
- A config dir that is itself a link is out of scope. A user may have moved a profile to another disk
  that way; launch settings already refuse it for harnesses that have them.
- The short time between the pull's write and the re-placement of launch entries stays. The pull
  holds the launch lock, and it now writes only when something differs.
- Branch `009-hook-gap-resolution` may land before or after this feature.
