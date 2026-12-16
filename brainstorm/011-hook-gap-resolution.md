# Brainstorm: Resolving default-setup hook gaps per profile

**Date:** 2026-12-16
**Status:** active

## Problem Framing

A hook added to the default setup's hook location reaches an `all` profile automatically but never a `content` profile.
Hooks are not part of the settings copy: `settings pull` excludes the hook location and aprofile's owned keys (FR-018), and hooks reach a profile only through hook sets (FR-023).
That is the isolation of spec 002 working as intended: a profile's hook configuration changes only when the user says so.

The gap is that nothing names it.
When the rtk `PreToolUse` hook was added to the default setup, both Claude content profiles ran without it until a peer session noticed, and `doctor` could not have said so: its settings comparison (the FR-020 information finding) deliberately excludes the hook location.
Roland's decisions carry the design: content profiles never pick up a new default-setup hook automatically; aprofile points out the gap per profile and he chooses; a decision to decline a hook for a profile is recorded so `doctor` stops mentioning it.

A second, smaller gap sits in `hook-sets import` (FR-031): it copies every hook of the default setup into the set, including hooks that are per-profile in nature, such as Corgi's 13 launcher hooks, so a bootstrapped set needs hand-trimming before it works as an every-profile set.

Success looks like: after a hook lands in the default setup, `doctor` names each content profile missing it with a fix line; a recorded decline silences the finding; everything stays command-driven.
A failure would be a new hook silently reaching profiles, or `doctor` repeating a decline that was already made.

## Approaches Considered

### A: Doctor detection plus a small command vocabulary

`doctor` reports, per content profile, each default-setup hook entry (event, matcher, command) that is neither in the profile's hook location nor placed by an applying set, at info severity.
Its fix lines name two commands, copy-pasteable: decline an entry for a profile, undo a decline.
Accepting a hook stays the existing workflow: put the entry in a set that applies, then `sync`.

- Pros: scriptable, testable, one new surface; the decline record keeps `doctor` honest without a UI.
- Cons: a gap on several profiles means several commands unless a set covers them.

### B: An interactive pass

One command walks every gap on every profile, asking accept or decline per entry.

- Pros: quickest to a clean state after a batch of new hooks.
- Cons: a second surface to build and test, and the underlying state hides behind a UI.

### C: Automatic pickup

Content profiles inherit new default-setup hooks unless excluded, mirroring settings.

- Rejected: a new hook silently changing what a profile runs is exactly what the isolation decisions rule out; `doctor` would report bookkeeping instead of choices.

## Decision

Approach A.
The interactive pass (B) is deliberately deferred, not rejected: it can be built later on top of A's commands.
Automatic pickup (C) contradicts the agreed isolation.

Detection details, confirmed with the choice: whole-entry matching, so an entry already present with the same command never shows (Corgi's per-profile hooks stay invisible) and a changed command counts as a new hook that re-surfaces, which also keeps sets honest when the default setup's copy moves on.

Under A, the import gap dissolves instead of getting a feature: `hook-sets import` stays all-or-nothing for bootstrapping a library, the routine case is `doctor` naming the gap per profile followed by decline or set, and the one-time hand-trim stays the escape hatch for a fresh machine.

## Key Requirements

- `doctor` reports, for `content` profiles only (`none` and `all` are out of scope), each default-setup hook entry (event, matcher, command) that is neither in the profile's hook location nor placed by an applying set, at info severity: a missing hook is a choice, not drift.
- Whole-entry matching: a changed command is a new hook; a recorded decline silences the finding for that profile.
- Declines live in the profile definition next to `hook_sets` and `exclude_hook_sets`, are listed by `show`, survive `copy`, and can be taken back.
- Two commands, decline an entry for a profile and undo a decline, with `doctor`'s fix lines naming them copy-pasteable.
- Accepting a hook stays the existing workflow: put the entry in a set that applies, then `sync`.
- `hook-sets import` is unchanged (all-or-nothing, FR-031).

## Open Questions

- Command syntax for addressing a hook entry on the decline and undo commands (`doctor` prints it; the exact flags are for the spec).
- Storage shape of a decline in the profile definition (which fields identify an entry).
- Stale declines: what happens when the default-setup entry behind a decline disappears.
- Whether the TUI edit form shows declines.
