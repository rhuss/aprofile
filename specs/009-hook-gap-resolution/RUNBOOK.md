---
runbook_version: 1
feature: 009-hook-gap-resolution
status: passed
mode: light
steps_total: 8
step_results: passed,passed,passed,passed,passed,passed,passed,passed
drafted_at: 1017c9e
drafted_fingerprint: 203970931c59e1db7f4ab01b4876e3cb41b16adf8f750e321890fbe42b2c49b8
tested_at: c410f95
tested_fingerprint: 203970931c59e1db7f4ab01b4876e3cb41b16adf8f750e321890fbe42b2c49b8
updated: 2026-12-24
---

# Try it: Default-Setup Hook Gap Resolution

<!-- runbook-status -->
> **Status:** passed · 8 of 8 steps (8 passed) · Mode: light · Tested at c410f95 · 2026-12-24
<!-- /runbook-status -->










## What you're testing

`doctor` names, per `content` profile, each default-setup hook entry the profile is missing (FR-001). You resolve each gap your way: decline it for that profile (`hook-sets decline`), or accept it through a hook set as before. You then see that `copy` carries declines within a harness, that `doctor` notices a decline whose hook is gone, and that `hook-sets undecline` takes it back.

Run every command from the root of the checkout that has this branch. Nothing touches your real home: step 1 creates a small script, `/tmp/ap009/ap`, that runs the freshly built binary with `HOME=/tmp/ap009/home`.

## Test environment

No fixtures. Everything lives in `/tmp/ap009`; step 8 removes it.

## Steps

### Step 1 of 8: Build aprofile and create the throwaway home (US1)

**Why this step:** the journey must run the code on this branch, and never against your real profiles.

**Run:**

```
mkdir -p /tmp/ap009/home/.claude && go build -o /tmp/ap009/aprofile ./cmd/aprofile && printf '#!/bin/sh\nexec env -i HOME=/tmp/ap009/home PATH=/usr/bin:/bin SHELL=/bin/zsh /tmp/ap009/aprofile "$@"\n' > /tmp/ap009/ap && chmod +x /tmp/ap009/ap && /tmp/ap009/ap --version
```

**What you should see:** one line with the aprofile version and commit (`built unknown` is fine for this build).

**If you see something else:** a Go error means the command did not run from the root of the checkout.

**Result:** Passed (agent-run, 2026-12-24). aprofile 0.3.2-0.20261223070656-c410f9573761 (commit c410f95).

### Step 2 of 8: Put a hook into the default setup (US1)

**Why this step:** a gap exists only when the default setup holds a hook the profiles lack. This adds exactly one.

**Needs:** step 1

**Run:**

```
echo '{"permissions": {}, "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "echo rtk-proxy"}]}]}}' > /tmp/ap009/home/.claude/settings.json && cat /tmp/ap009/home/.claude/settings.json
```

**What you should see:** the JSON line you just wrote, with the `PreToolUse` hook.

**If you see something else:** a missing directory means step 1 did not finish.

**Result:** Passed (agent-run, 2026-12-24). The file holds the one hook.

### Step 3 of 8: Add two content profiles (US1)

**Why this step:** `content` profiles keep their own hooks, so neither gets the default setup's hook. Two of them show that the report is per profile.

**Needs:** step 2

**Run:**

```
/tmp/ap009/ap add claude/work --share content --auth-kind oauth-login; /tmp/ap009/ap add claude/team --share content --auth-kind oauth-login; /tmp/ap009/ap sync 2>&1 | grep hooks; /tmp/ap009/ap sync
```

**What you should see:** both profiles are created. The first sync notes for each of them that the default setup's hooks were not copied (`PreToolUse (1 group)`). The second sync ends with `already up to date (0 changes)`. Warnings that the claude binary is not on PATH are expected.

**If you see something else:** `already exists` means an earlier run was not removed; run step 8 and start again.

**Result:** Passed (agent-run, 2026-12-24). Both profiles created; the first sync names `PreToolUse (1 group)` for each, the second says `already up to date (0 changes)`.

### Step 4 of 8: See both gaps (US1)

**Why this step:** this is the core promise: one `doctor` run names every `content` profile that misses the hook (SC-001).

**Needs:** step 3

**Run:**

```
/tmp/ap009/ap doctor 2>&1 | grep -A1 "default setup's hook"
```

**What you should see:** two `info:` findings, one for `claude/team` and one for `claude/work`. Each says that the hook `PreToolUse Bash "echo rtk-proxy"` is neither in this profile nor placed by an applying hook set. Each has a fix line with a complete `aprofile hook-sets decline ...` command and the way to accept the hook through a hook set.

**If you see something else:** no output means the hook of step 2 is missing, or the profiles are not at share level `content`.

**Result:** Passed (agent-run, 2026-12-24). Two findings, `claude/team` and `claude/work`, each with a complete decline command and the way to accept the hook.

### Step 5 of 8: Decline the hook for one profile (US2)

**Why this step:** a decline silences the finding for exactly that profile, and `show` lists it (FR-006, FR-007).

**Needs:** step 4

**Run:**

```
/tmp/ap009/ap hook-sets decline claude/work --event PreToolUse --matcher Bash --command 'echo rtk-proxy'; /tmp/ap009/ap doctor 2>&1 | grep "default setup's hook"; /tmp/ap009/ap show claude/work | grep "declined hooks"
```

**What you should see:** `declined for claude/work: ...`, then only the finding for `claude/team`, then a `declined hooks:` line for `claude/work`.

**If you see something else:** a refusal lists the hooks the default setup holds; event, matcher and command must match exactly.

**Result:** Passed (agent-run, 2026-12-24). Declined; only the finding for `claude/team` is left; `show` lists the declined hook.

### Step 6 of 8: Copy the profile with its decline (US2)

**Why this step:** a decline belongs to one harness's default setup, so `copy` carries it within Claude and leaves it out for Codex (FR-007).

**Needs:** step 5

**Run:**

```
/tmp/ap009/ap copy claude/work claude/twin 2>&1 | grep declined; /tmp/ap009/ap copy claude/work codex/cross 2>&1 | grep declined; /tmp/ap009/ap show claude/twin | grep declined; /tmp/ap009/ap show codex/cross | grep -c declined
```

**What you should see:** `declined hooks carried:` for the first copy and `declined hooks left out:` for the second, each naming `PreToolUse|Bash|echo rtk-proxy`. Then the `declined hooks:` line of `claude/twin`, and `0` for `codex/cross`.

**If you see something else:** `already exists` means the step ran before; the results of the first run still count.

**Result:** Passed (agent-run, 2026-12-24). Carried to `claude/twin`, left out for `codex/cross` with the reason; `show` lists it for the twin, 0 lines for codex.

### Step 7 of 8: Watch the decline go stale and take it back (US3)

**Why this step:** `doctor` keeps the record honest. When the hook leaves the default setup, it names each decline that no longer has a purpose, with the command to remove it (FR-008, FR-009).

**Needs:** step 6

**Run:**

```
echo '{"permissions": {}}' > /tmp/ap009/home/.claude/settings.json; /tmp/ap009/ap doctor 2>&1 | grep -A1 "declined default-setup hook"; /tmp/ap009/ap hook-sets undecline claude/work --event PreToolUse --matcher Bash --command 'echo rtk-proxy'; /tmp/ap009/ap doctor 2>&1 | grep "declined default-setup hook"
```

**What you should see:** two stale findings, for `claude/twin` and `claude/work`, each with an `aprofile hook-sets undecline ...` fix line. After `took the decline back for claude/work: ...`, only the finding for `claude/twin` is left.

**If you see something else:** `is moot` instead of `is stale` means the profile holds the hook itself.

**Result:** Passed (agent-run, 2026-12-24). Stale findings for `claude/twin` and `claude/work` with the undecline command; after the undecline only `claude/twin` is left.

### Step 8 of 8: Remove the throwaway home (US1)

**Why this step:** nothing should be left behind.

**Run:**

```
rm -rf /tmp/ap009 && ls /tmp/ap009
```

**What you should see:** `No such file or directory`.

**If you see something else:** a file listing means the removal failed.

**Result:** Passed (agent-run, 2026-12-24). The folder is gone.

## Not covered here

- Accepting a hook through a hook set: that is spec 002's existing workflow, unchanged here.
- The refusals for `none` and `all` profiles, and a decline that became moot after a share level change. The automated tests cover them.
- A hook file behind a linked directory (spec 010): `doctor` then reports the link only. No built-in harness keeps its event hooks below a directory, so this needs a definition of your own; the automated tests cover it.

## Coverage

- **US1** (see the gaps): steps 1 to 4, fully.
- **US2** (record a decline): steps 5 and 6, fully.
- **US3** (undo and honesty): step 7 covers stale declines and the undo command; moot declines are under Not covered here.

## Results
