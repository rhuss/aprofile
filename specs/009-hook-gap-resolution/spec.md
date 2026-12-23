# Feature Specification: Default-Setup Hook Gap Resolution

**Feature Branch**: `009-hook-gap-resolution`

**Created**: 2026-12-16

**Status**: Draft

**Input**: User description: "Resolve default-setup hook gaps per profile: doctor reports, per content
profile, each default-setup hook entry that is neither in the profile's hook location nor placed by an
applying set; recorded declines silence the finding; two commands (decline, undo) with doctor's fix
lines naming them; accepting stays the existing set-plus-sync workflow; hook-sets import unchanged."

## Clarifications

### Session 2026-12-16

- Q: Does a default-setup entry that appears more than once produce several findings, and does one
  decline cover every copy? → A: One finding per distinct entry triple; one decline covers all
  copies.
- Q: How are matchers compared when deciding coverage? → A: Exact string equality; an absent matcher
  matches only an absent matcher, and a differently written matcher is a different entry.
- Q: What syntax do the decline and undo commands use, which doctor's fix lines print? → A:
  `aprofile hook-sets decline <harness>/<name> --event <event> [--matcher <matcher>] --command
  <command>` and `aprofile hook-sets undecline` with the same flags.

### Session 2026-12-16 (spec review)

- Q: Is a matcher written as an empty string the same as an absent one? → A: Yes; the matcher
  compares as its string value, so empty and absent are equal, and only non-empty matchers
  separate entries.
- Q: What happens when the decline command names a profile that cannot receive gap findings? →
  A: It refuses; such a decline could never silence a finding, and a decline that later stops
  being able to (a share level change) is reported as moot.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See which default-setup hooks a profile is missing (Priority: P1)

Roland adds a hook to his default setup (the rtk `PreToolUse` hook in Claude's `settings.json`, say).
His `content` profiles never pick it up: hooks are not part of the settings copy (FR-018 of spec 002)
and reach a profile only through hook sets. Weeks can pass before anyone notices; the gap cost a peer
session a broken tool expectation once already. Now `doctor` names the gap: for every `content`
profile of that harness, each default-setup hook entry missing from both the profile's hook location
and the applying sets is one information finding, with a fix line that can be pasted into a shell.

**Why this priority**: the detection is the feature's whole value; everything else records or cleans
up the decision it prompts.

**Independent Test**: on a temporary home, add a hook to the default setup's hook location, create a
`content` profile without it, run `doctor`, and verify exactly one information finding naming profile,
event, matcher and command, plus a paste-ready fix line.

**Acceptance Scenarios**:

1. **Given** a `content` profile whose hook location lacks a default-setup entry that no applying set
   holds, **When** `doctor` runs, **Then** it reports one information finding for that profile naming
   the entry's event, matcher (when present) and command.
2. **Given** an entry already present in the profile's hook location (placed by a set, by Corgi, or by
   hand), **When** `doctor` runs, **Then** no gap finding appears for it.
3. **Given** the default setup's copy of a command changes, **When** `doctor` runs, **Then** the
   changed entry counts as a new entry and the finding reappears for profiles that lack it.
4. **Given** a `none` or `all` profile, or a harness whose definition declares no hook location,
   **When** `doctor` runs, **Then** no gap finding appears for it.
5. **Given** a profile whose hook location holds an edited copy of a managed entry (a command that
   differs from the default setup's), **When** `doctor` runs, **Then** the default entry is reported
   as missing, next to the existing divergence finding for the managed copy.

---

### User Story 2 - Record that a hook is declined for a profile (Priority: P2)

Some default-setup hooks should not reach a given profile: a work-only Jira hook has no business in
the personal profile, and a machine-specific tool hook is noise on the CI profile. Roland runs the
decline command that `doctor`'s fix line prints; the decision is recorded in the profile definition,
`doctor` stops mentioning the gap for that profile, `show` lists the decline with the rest of the
hook configuration, and `copy` carries it along. Nothing else changes: `sync` still places what the
sets say, and a declined entry can still arrive through a hook set Roland attaches.

**Why this priority**: without a recorded decline, the finding returns on every `doctor` run and
teaches Roland to ignore the report, which undoes User Story 1.

**Independent Test**: on a temporary home, record a decline with the command from the finding's fix
line and verify `doctor` goes quiet for that entry, `show` lists it, and `copy` carries it.

**Acceptance Scenarios**:

1. **Given** a gap finding, **When** the decline command from its fix line runs, **Then** the profile
   definition records the declined entry and a following `doctor` run reports no gap for it.
2. **Given** a profile with a decline, **When** `show` runs, **Then** the decline is listed next to
   the profile's hook sets, and `show --json` carries it in an additive field.
3. **Given** a profile with a decline, **When** `copy` runs within the same harness, **Then** the
   copy carries the decline; a cross-harness `copy` drops it.
4. **Given** a declined entry, **When** a hook set that holds the entry applies to the profile and
   `sync` runs, **Then** the entry is placed as usual and the decline stays recorded.

---

### User Story 3 - Take a decline back and keep the record honest (Priority: P3)

A decline outlives its reason: the default setup loses the hook, or a set now covers it. Roland sees
one information finding naming the ineffective decline with the undo command as its fix, runs it, and
the record is clean again. Undo also serves a plain change of mind: it removes the decline and lets
the gap finding return if the entry is still missing.

**Why this priority**: stale records that nothing points out accumulate until `show` output stops
being trusted; honesty about them keeps the whole mechanism credible.

**Independent Test**: on a temporary home, decline an entry, remove the entry from the default setup,
run `doctor`, and verify one information finding naming the stale decline with the undo command; run
it and verify the record is empty.

**Acceptance Scenarios**:

1. **Given** a decline whose entry no longer exists in the default setup (stale), **When** `doctor`
   runs, **Then** it reports one information finding naming the decline with the undo command as fix.
2. **Given** a decline whose entry is now covered by the profile's hook location or an applying set
   (moot), **When** `doctor` runs, **Then** it reports the decline the same way.
3. **Given** a decline, **When** the undo command runs, **Then** the decline is removed from the
   profile definition; a following `doctor` run reports the gap again when the entry is still
   missing from the default setup and the profile.
4. **Given** a decline recorded for a `content` profile whose share level later changes to `none`,
   **When** `doctor` runs, **Then** it reports the decline as moot with the undo command as fix,
   because no gap finding can exist for the profile anymore.

---

### Edge Cases

- What happens when the default setup declares no hooks at all? No findings; an empty hook location
  is the normal state, not a gap.
- What happens with entries that carry no matcher? They match entries with no matcher, and a
  matcher written as an empty string is no matcher; a matcher only separates entries when the
  harness's hook form has one.
- What happens when two default entries share a command under different matchers or events? They are
  distinct entries, declined and reported separately.
- What happens when the profile's hook location is linked to the default setup (hand-linked at
  `content`, or an `all` profile)? Every default entry is present, so no gaps; the detection reads
  whatever the profile's hook location holds, link or file. Declines are judged differently at
  `content`: the next `sync` replaces a link the share level does not want with the profile's own
  file, so an entry seen only through that link does not make a decline moot. *(Changed on
  2026-12-23: such a decline was reported as moot, and following the undo command brought the gap
  back after the next `sync`.)*
- What happens when a hook location is declared in the files form (a directory of plugin or
  extension files)? No gap detection; the entry triple (event, matcher, command) does not exist
  there, and set-managed links are covered by spec 002's FR-020 divergence findings.
- What happens when the decline command names an entry the default setup does not hold? The command
  refuses, changes nothing, and says what it searched; the undo command refuses the same way when no
  matching decline exists.
- What happens when the decline command names a profile that cannot receive gap findings (a `none`
  or `all` profile, or a harness without an event-groups hook location)? The command refuses,
  changes nothing, and says why: such a decline could never silence a finding. The undo command
  still works for a decline a later level change stranded.

## Requirements *(mandatory)*

### Functional Requirements

*This spec extends spec 002: FR-001 to FR-003 add a third information finding to `doctor`'s report
(next to FR-020's settings difference and `$HOME` escapes), and FR-005 to FR-007 extend the profile
definition and `copy`.*

#### Gap detection

- **FR-001**: `doctor` MUST report, for every `content` profile of a harness whose definition
  declares a hook location in the event-groups form, as information (never a problem), each
  default-setup hook entry (event, matcher when present, command) that is neither held by the
  profile's hook location nor an entry of a hook set that applies to the profile. Each finding
  names the profile, the event, the matcher and the command.
- **FR-002**: Coverage MUST be decided per whole entry: an entry is covered when the profile's hook
  location holds an entry with the same event, matcher and command, no matter who placed it, or when
  an applying hook set holds that entry. An entry whose command differs from the default setup's is
  a different entry. Matcher comparison MUST be exact string equality: an empty matcher and an
  absent one are the same no-matcher, and a differently written matcher is a different entry. The
  default setup's repeated copies of one triple count as one entry: one finding, and one decline
  covers every copy. Coverage MUST NOT depend on the managed-hooks record: entries other tools or
  the user placed count the same as aprofile's.
- **FR-003**: Each gap finding's fix MUST name the decline command for that profile and entry
  (FR-005) copy-pasteable with the entry's values shell-quoted, and describe the accept path, which
  stays the existing workflow: put the entry into a hook set that applies to the profile, then
  `sync`.
- **FR-004**: `doctor` MUST NOT produce gap findings for `none` or `all` profiles, nor for a harness
  without a declared hook location, nor for a hook location in the files form.
  *Extended by spec 010 (FR-003): while a directory above the hook location is a leaking link, the
  hook file behind it is not the profile's. For such a `content` profile `doctor` reports the link
  only, and no gap, stale or moot finding until `sync --fix-links` has repaired it. A `none` or `all`
  profile gets its moot findings as before.*

#### Declines

- **FR-005**: `aprofile hook-sets decline <harness>/<name> --event <event> [--matcher <matcher>]
  --command <command>` MUST record the decline of that default-setup hook entry for that profile.
  It MUST refuse when the default setup holds no such entry or when the profile cannot receive gap
  findings (FR-004: a `none` or `all` profile, a harness without a declared hook location, or a
  files-form one), change nothing then, and name what it searched.
- **FR-006**: A recorded decline MUST silence the gap finding (FR-001) for exactly that profile and
  entry. It MUST NOT remove or block any hook entry, and MUST NOT change what `sync` places; a set
  that applies still places a declined entry (User Story 2, scenario 4).
- **FR-007**: Declines MUST be stored in the profile definition next to `hook_sets` and
  `exclude_hook_sets`, each decline identifying the whole entry (event, matcher, command). `show`
  MUST list them and `show --json` MUST carry them as an additive field; `copy` MUST carry them
  within the same harness and MUST drop them on a cross-harness copy.
- **FR-008**: `aprofile hook-sets undecline <harness>/<name> --event <event> [--matcher <matcher>]
  --command <command>` MUST remove that recorded decline. It MUST refuse when no matching decline
  exists, change nothing then, and name what it searched.

#### Honesty and cleanup

- **FR-009**: `doctor` MUST report, as information, every decline that is ineffective: stale (the
  default setup no longer holds the entry) or moot (the entry is now covered by the profile's hook
  location or an applying set, or the profile can no longer receive gap findings per FR-004). Each
  finding's fix MUST name the undo command (FR-008) copy-pasteable with the decline's values.
  *A `content` profile behind a leaking link is the exception; see the note at FR-004.* An entry the
  profile holds only through a linked hook file that `sync` will replace does not count as covered
  here.
- **FR-010**: The gap, stale and moot findings MUST appear in `doctor`'s `--json` output through the
  existing finding schema (additive fields are allowed), each identifying profile, event, matcher,
  command and which of the three kinds it is.

#### Documentation

- **FR-011**: The README's hook-set section MUST describe the gap finding and both of its fixes
  (decline for this profile, accept through a set), and name the decline and undo commands.

### Key Entities *(include if feature involves data)*

- **Default-setup hook entry**: one entry of the default setup's hook location in the event-groups
  form, identified by event, matcher (when present) and command; the unit of detection.
- **Decline**: a recorded decision in the profile definition that one default-setup hook entry is
  intentionally absent from one profile; silences that profile's gap finding; identified by the same
  triple.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: After a hook is added to the default setup, a single `doctor` run names every
  `content` profile of that harness missing it; in the rtk scenario both Claude content profiles
  appear, each once.
- **SC-002**: While a decline stands, no repeated `doctor` or `sync` run re-reports the gap for
  the declined entry; removing the decline lets the gap finding return.
- **SC-003**: Every new capability is reachable from plain CLI commands, and every command `doctor`
  prints as a fix line runs as pasted in a fresh shell.
- **SC-004**: `none` and `all` profiles, harnesses without hook locations, and files-form hook
  locations produce zero gap findings.

## Assumptions

- Gap detection covers hook locations in the event-groups form only; the files form has no entry
  triple and stays with spec 002's divergence findings.
- Declines affect `doctor`'s findings only; `sync`, set placement and the managed-hooks record are
  untouched.
- A decline references the default setup of its own harness; a cross-harness `copy` therefore drops
  declines, like flavors (spec 007 FR-023).
- `hook-sets import` keeps its all-or-nothing behavior; no entry filter is added, and the one-time
  hand-trim stays the documented escape hatch.
- No interactive review pass in this spec; a later one can build on the decline and undo commands.
- The TUI does not gain decline editing; the commands are the only path.
- The command names printed by the fix lines are stable CLI surface: doctor prints the same syntax
  the commands accept.
