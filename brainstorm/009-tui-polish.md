# Brainstorm: Polish the TUI (`aprofile ui`)

**Date:** 2026-12-12
**Status:** idea

## Problem Framing

`aprofile ui` works, but it feels rudimentary. The author tried it during the spec 007 walkthrough
(step 13, adding a flavor) and found it hard to use:

- **No overview of flavors.** The flavors action (`f`) opens a menu of actions (`add a flavor`,
  `edit careful`, `remove careful`, `edit deep`, `remove deep`) instead of a list of the profile's
  flavors with what each one sets. To see what `deep` means, you have to open it for editing or
  leave the UI and run `aprofile flavor list`.
- **The screen piles up instead of redrawing.** After an action, the result message
  (`added flavor quick to claude/work (run: aprofile sync)`) is printed and the whole browse view
  is printed again below it, so the terminal fills with repeated profile lists. It reads like a log,
  not like an app.
- **A sync hint with no way to sync.** The message says `run: aprofile sync`, and the profile shows
  `[stale]`, but the UI offers no sync action; you have to quit and run it.

Goal: a streamlined, intuitive UI where you see your profiles and their settings (including flavors
and yolo) at a glance and change them in place, without leaving the UI or reading command hints.

Not decided yet: what the main job of the UI is (looking things up, editing, or starting a profile
or flavor), which decides how much it should do.

## Related findings already recorded

From the spec 007 code review and idea inbox:

- `tui-shows-literal-values`: the flavor edit form shows stored literal variable values in clear
  text, the first surface that does.
- `tui-obsolete-flavor-settings`: a stored flavor setting the harness no longer takes is kept but
  hidden in the form and can only be cleared with the CLI.
- R-17 (spec 007 review): a variable the TUI keeps unchanged can only be removed with the CLI
  command its note names.
- The profile form is one long page (one huh group with section titles) without list editing; a
  form-level validation only runs on submit.

## Approaches Considered

Not explored yet. Ideas to start from:

- A full-screen app that redraws in place (list of profiles on one side, the selected profile's
  details including flavors on the other), instead of separate forms printed one after another.
- A flavors view that lists the flavors with their settings, with keys to add, edit and remove the
  selected one.
- A sync action in the UI, and a clear marker for profiles whose wrapper is stale.

## Decision

None yet (status `idea`).

## Open Questions

- What is the main job of `aprofile ui`: an overview, an editor, a launcher, or all three?
- Keep huh forms inside a redrawn full-screen view, or move to a Bubble Tea app with its own views?
- Should the UI run `sync` itself after a change, offer it as an action, or keep it manual?
- How should variables with literal values be shown and edited (see `tui-shows-literal-values`)?
- Which of the spec 007 TUI findings (R-17, `tui-obsolete-flavor-settings`) belong in this work?
