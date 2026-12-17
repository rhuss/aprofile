---
runbook_version: 1
feature: 009-hook-gap-resolution
status: drafted
mode: light
steps_total: 8
step_results: pending,pending,pending,pending,pending,pending,pending,pending
drafted_at: 22fd938
drafted_fingerprint: 5bbe71234049b795e5c269724ef8be946a848d86959de986af2a6d893f2ab6a5
tested_at:
tested_fingerprint:
updated: 2026-12-16
---

# Try it: Default-Setup Hook Gap Resolution

<!-- runbook-status -->
> **Status:** drafted · 0 of 8 steps · Mode: light · Drafted at 22fd938 · 2026-12-16
<!-- /runbook-status -->

## What you're testing

`doctor` names, per `content` profile, each default-setup hook entry the profile is missing
(FR-001), and you resolve each gap your way: decline it for that profile (`hook-sets decline`),
or accept it through a hook set as before. You then watch `doctor` keep the record honest: a
decline whose hook vanished goes stale, `hook-sets undecline` takes it back, and `copy` carries
declines within a harness. The journey runs entirely inside a throwaway home.

## Test environment

None: the steps create a throwaway home under a `mktemp` directory and build the binary into it.
Nothing is started or stopped, and deleting that directory removes everything.

## Steps

### Step 1 of 8: Create the throwaway home (US1)

**Why this step:** every later command must read and write the scratch home, never your real one
(Constitution VII), so the environment comes first.

**Run:**

```
T="$(mktemp -d)"
export HOME="$T" XDG_CONFIG_HOME="$T/.config" XDG_DATA_HOME="$T/.local/share" XDG_STATE_HOME="$T/.local/state" XDG_CACHE_HOME="$T/.cache"
mkdir -p "$T/bin"
```

**What you should see:** no output, no errors. `echo "$T"` prints a path under your temp dir.

**If you see something else:** an error from `mktemp` means the temp dir is unwritable; stop and
fix that before anything else, or every later command would touch your real home.

**Result:**

### Step 2 of 8: Build aprofile into the scratch home (US1)

**Why this step:** the journey must exercise the code on this branch, so the binary is built from
this checkout into the scratch home.

**Needs:** Step 1 (the exported environment and `$T/bin`).

**Run:**

```
go build -o "$T/bin/aprofile" .
```

**What you should see:** no output and a `$T/bin/aprofile` file (`ls -l "$T/bin/aprofile"` shows
a fresh binary).

**If you see something else:** compile errors mean the working tree is not the reviewed state;
check `git status` before continuing.

**Result:**

### Step 3 of 8: Put a hook in the default setup (US1)

**Why this step:** the gap exists only when the default setup holds a hook the profiles lack; this
seeds exactly one such entry.

**Needs:** Step 1 (the exported environment).

**Run:**

```
mkdir -p "$HOME/.claude"
printf '%s\n' '{"permissions": {}, "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "echo rtk-proxy"}]}]}}' > "$HOME/.claude/settings.json"
```

**What you should see:** no output, and `$HOME/.claude/settings.json` holds the `hooks` key with
the `PreToolUse` entry (check with `cat "$HOME/.claude/settings.json"`).

**If you see something else:** a permission error means `$HOME` still points at your real home;
re-run Step 1's exports in this shell before continuing.

**Result:**

### Step 4 of 8: Add two content profiles (US1)

**Why this step:** content profiles keep their own hook location (FR-018 of spec 002), so both
miss the default setup's new hook; two profiles prove the report is per profile.

**Needs:** Steps 1 to 3 (environment, binary, default setup).

**Run:**

```
"$T/bin/aprofile" add claude/a --share content
"$T/bin/aprofile" add claude/b --share content
```

**What you should see:** each command reports the created profile; neither output mentions hooks
(the settings copy excludes the hook location).

**If you see something else:** a message about a missing harness or definition means the built
binary does not carry the built-in Claude definition; rebuild with Step 2.

**Result:**

### Step 5 of 8: See both gaps (US1)

**Why this step:** this is the feature's core promise: one `doctor` run names every content
profile missing the entry (SC-001).

**Needs:** Steps 1 to 4.

**Run:**

```
"$T/bin/aprofile" doctor
```

**What you should see:** two information findings, one for `claude/a` and one for `claude/b`, each
saying the default setup's hook `PreToolUse` (`Bash`) `echo rtk-proxy` is neither in the profile
nor placed by an applying hook set, and each with a fix line starting
`decline it for this profile: "$T/bin/aprofile" hook-sets decline ...` followed by the accept
description. Other findings (for example the bin dir PATH hint) may also appear; the two gap
findings are the ones this step is about.

**If you see something else:** no gap findings usually mean the default setup's `settings.json` is
not where Step 3 wrote it (check `$HOME`) or the profiles are not at `content` (check
`"$T/bin/aprofile" show claude/a`).

**Result:**

### Step 6 of 8: Decline for one profile and see the report go quiet (US2)

**Why this step:** a recorded decline silences exactly that profile's finding and is visible in
`show` (FR-006, FR-007).

**Needs:** Step 5 (the reported gap and its fix line).

**Run:**

```
"$T/bin/aprofile" hook-sets decline claude/a --event PreToolUse --matcher Bash --command 'echo rtk-proxy'
"$T/bin/aprofile" doctor
"$T/bin/aprofile" show claude/a
```

**What you should see:** the decline command reports the recorded decline; the second `doctor`
run reports `claude/b`'s gap but nothing for `claude/a`; `show claude/a` lists the decline next to
the hook sets, and `"$T/bin/aprofile" show claude/a --json` carries a `declined_hooks` entry with
the event, matcher and command.

**If you see something else:** a refusal naming what was searched means the entry triple does not
match the default setup exactly (event, matcher and command compare as whole strings); copy the
decline command from Step 5's fix line instead of typing it.

**Result:**

### Step 7 of 8: Watch the decline go stale and take it back (US3)

**Why this step:** `doctor` keeps the record honest: a decline whose hook left the default setup
is reported with the undo command as its fix (FR-009, FR-008).

**Needs:** Step 6 (the recorded decline).

**Run:**

```
printf '%s\n' '{"permissions": {}}' > "$HOME/.claude/settings.json"
"$T/bin/aprofile" doctor
"$T/bin/aprofile" hook-sets undecline claude/a --event PreToolUse --matcher Bash --command 'echo rtk-proxy'
"$T/bin/aprofile" show claude/a
```

**What you should see:** after the first `doctor` run, one information finding for `claude/a`
saying the declined hook is stale because the default setup no longer holds it, with an
`undecline` fix line; after the undecline command, `show claude/a` no longer lists a decline.

**If you see something else:** a moot finding instead of a stale one means the profile still
holds the entry somewhere (Step 6 may have added a set); the fix line still removes the decline,
so run it and continue.

**Result:**

### Step 8 of 8: Copy carries and drops declines (US2)

**Why this step:** `copy` carries declines within the same harness and drops them across
harnesses, with a report naming what was left out (FR-007).

**Needs:** Step 6 (claude/a holds a decline again; if Step 7 removed it, re-run Step 6's decline
command first).

**Run:**

```
"$T/bin/aprofile" hook-sets decline claude/a --event PreToolUse --matcher Bash --command 'echo rtk-proxy'
"$T/bin/aprofile" copy claude/a claude/a2
"$T/bin/aprofile" copy claude/a codex/c
"$T/bin/aprofile" show claude/a2
```

**What you should see:** `show claude/a2` lists the decline it inherited; the cross-harness copy
report names the decline under `declined_hooks_left_out`; `"$T/bin/aprofile" show codex/c` lists
no declined hooks.

**If you see something else:** a refusal from `copy` usually means the target profile name is
taken; pick another name and re-run the failing command.

**Result:**

## Not covered here

- The `none`/`all`-profile refusals of the decline command (FR-004, FR-005) and the moot finding
  for a decline stranded by a share-level change (US3 scenario 4): both need profile states this
  linear journey does not pass through; the automated suite pins them
  (`internal/doctor/doctor_gaps_test.go`, `internal/cli/hooksets_gaps_test.go`).
- Accepting a hook through a hook set: that is spec 002's existing workflow, unchanged here.

## Coverage

- **US1** (see the gaps): Steps 1 to 5, fully.
- **US2** (record a decline): Steps 6 and 8, fully.
- **US3** (undo and honesty): Step 7 covers stale and the undo command; the moot-by-coverage and
  moot-by-level cases are listed under Not covered here.

## Results
