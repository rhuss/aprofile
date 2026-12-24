# Quickstart: Default-Setup Hook Gap Resolution

**Date**: 2026-12-16 | **Feature**: 009-hook-gap-resolution

Runnable validation scenarios. All of them run on a temporary home
(`HOME=<tmp> XDG_*_HOME=<tmp> aprofile ...`), following Constitution VII; the automated versions of
these scenarios live in the doctor and CLI tests.

## Prerequisites

- A built `aprofile` binary on PATH.
- A scratch home with: the built-in Claude definition (default), a default setup with at least one
  hook in `settings.json` under `hooks`, and two `content` profiles of that harness
  (`claude/work`, `claude/team`), one carrying an every-profile hook set that holds the default hook and
  one without any set.

## Scenario 1: the gap appears and is declined (User Story 1 and 2)

```sh
HOME=$T aprofile doctor --json
```

Expected: one information finding per profile missing the hook, each with `hook_gap.kind: "gap"`,
naming profile, event, matcher and command, and a fix line that is a complete
`aprofile hook-sets decline ...` invocation.

```sh
HOME=$T aprofile hook-sets decline claude/work --event PreToolUse --command 'rtk proxy "$@"'   # as printed
HOME=$T aprofile doctor --json
HOME=$T aprofile show claude/work
```

Expected: `claude/work`'s gap finding is gone while `claude/team`'s remains; `show` lists the decline next
to the hook sets; `show --json` carries `declined_hooks`.

## Scenario 2: pasted fix lines run as-is (SC-003)

```sh
# export the scratch environment first: the fix lines run aprofile inside the
# receiving shell, which must resolve the scratch home too, not the real one
export HOME=$T XDG_CONFIG_HOME=$T/.config XDG_DATA_HOME=$T/.local/share XDG_STATE_HOME=$T/.local/state XDG_CACHE_HOME=$T/.cache
# the sed pipeline extracts only the decline invocations: doctor's other fix
# lines are prose remedies, not paste-ready commands
aprofile doctor | sed -n "s/^ *fix: decline it for this profile: //p" | sed 's/; or accept it:.*//' | sh
```

Expected: every extracted decline command succeeds (the other profile's finding is declined too),
and the next `doctor` run reports no gaps.

## Scenario 3: stale and moot declines are pointed out and undone (User Story 3)

```sh
# remove the hook from the default setup's settings.json, then:
HOME=$T aprofile doctor --json     # -> hook_gap.kind: "stale" with an undecline fix line
HOME=$T aprofile hook-sets undecline claude/work --event PreToolUse --command 'rtk proxy "$@"'
# re-add the hook to the default setup, attach a set holding it to claude/work, sync, then:
HOME=$T aprofile doctor --json     # -> hook_gap.kind: "moot" with an undecline fix line
```

Expected: each ineffective decline produces exactly one information finding whose fix line, run as
printed, removes the decline; afterwards `doctor` and `show` are quiet about it.

## Scenario 4: the boundaries hold (SC-004, FR-004, FR-005)

```sh
HOME=$T aprofile add claude/noneprof --share none
HOME=$T aprofile doctor --json | grep -c '"hook_gap"'          # none profiles: no findings
HOME=$T aprofile hook-sets decline claude/noneprof --event PreToolUse --command 'x'
```

Expected: the doctor run reports no `hook_gap` findings for the `none` profile; the decline command
refuses with a non-zero exit, changes nothing, and says why.

## Scenario 5: copy carries and drops declines (FR-007)

```sh
HOME=$T aprofile copy claude/work claude/twin
HOME=$T aprofile copy claude/work codex/cross
HOME=$T aprofile show claude/twin        # carries the decline
HOME=$T aprofile show codex/cross          # the decline is gone
```

Expected: the same-harness copy lists the decline; the cross-harness copy does not, and its report
names it under `declined_hooks_left_out`.
