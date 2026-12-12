---
runbook_version: 1
feature: 007-profile-flavors
status: passed
mode: light
steps_total: 13
step_results: passed,passed,passed,passed,passed,passed,passed,passed,passed,passed,passed,passed,passed
drafted_at: 6e6a3d8
drafted_fingerprint: 0c52bbda2d82d571a24898a200f63fbe17dfe64240da3dfb363774bf738294ae
tested_at: 77a3fb4
tested_fingerprint: 78ad51bfd14cb5c8e5076e0c7f9ef62bfb810efedff13abb6a320efd46f62211
updated: 2026-12-12
---

# Try it: Profile Flavors and Yolo

<!-- runbook-status -->
> **Status:** passed · 13 of 13 steps (13 passed) · Mode: light · Tested at 77a3fb4 · 2026-12-12
<!-- /runbook-status -->














## What you're testing

Profiles get named flavors (a model, an effort, yolo, extra variables) and a yolo setting, and
the wrapper applies a flavor when `APROFILE_FLAVOR` names it. The journey builds aprofile, sets up a
sandbox where `claude` and `codex` are stub scripts that print the arguments and the active flavor
they receive, creates a Claude Code and a Codex profile, adds flavors, and then starts the wrappers
with and without a flavor. It continues with yolo, an unknown flavor, the management commands, the
refusals, and finally the TUI. Nothing touches your real profiles or starts a real agent.

## Test environment

No fixtures. Step 2 creates a sandbox under `specs/007-profile-flavors/.walkthrough/` (a separate
`HOME`, stub harness binaries and a `try.sh` helper that runs a command inside the sandbox). Remove
it afterwards with `rm -rf specs/007-profile-flavors/.walkthrough/home specs/007-profile-flavors/.walkthrough/stub specs/007-profile-flavors/.walkthrough/try.sh`.

## Steps

### Step 1 of 13: Build aprofile (US1)

**Why this step:** every later step runs the freshly built `bin/aprofile`.

**Run:**

```
make build
```

**What you should see:** `go build -o bin/aprofile ./cmd/aprofile` and no errors.

**If you see something else:** a compile error means the branch is not in a buildable state; stop
here.

**Result:** passed (agent, 2026-12-12). Output: `go build -o bin/aprofile ./cmd/aprofile`, exit 0.

### Step 2 of 13: Create the sandbox (US1)

**Why this step:** the stubs show exactly which arguments a wrapper passes, and the separate `HOME`
keeps your real profiles out of the test.

**Needs:** Step 1.

**Run:**

```
mkdir -p specs/007-profile-flavors/.walkthrough/stub specs/007-profile-flavors/.walkthrough/home && printf '#!/bin/sh\nprintf "ARGS:"; for a in "$@"; do printf " [%%s]" "$a"; done; echo\necho "ACTIVE_FLAVOR=${APROFILE_ACTIVE_FLAVOR:-none}"\n' > specs/007-profile-flavors/.walkthrough/stub/claude && cp specs/007-profile-flavors/.walkthrough/stub/claude specs/007-profile-flavors/.walkthrough/stub/codex && printf '#!/bin/sh\nW=%s\nexport HOME="$W/home" XDG_CONFIG_HOME="$W/home/.config" XDG_DATA_HOME="$W/home/.local/share" XDG_STATE_HOME="$W/home/.local/state" XDG_CACHE_HOME="$W/home/.cache"\nexport PATH="$W/stub:$XDG_DATA_HOME/aprofile/bin:%s/bin:$PATH"\nexec "$@"\n' "$(pwd)/specs/007-profile-flavors/.walkthrough" "$(pwd)" > specs/007-profile-flavors/.walkthrough/try.sh && chmod +x specs/007-profile-flavors/.walkthrough/stub/claude specs/007-profile-flavors/.walkthrough/stub/codex specs/007-profile-flavors/.walkthrough/try.sh && specs/007-profile-flavors/.walkthrough/try.sh claude hi
```

**What you should see:** `ARGS: [hi]` and `ACTIVE_FLAVOR=none` (the stub answering directly).

**If you see something else:** `permission denied` means `chmod` did not run; `command not found`
means the `PATH` line in `try.sh` is wrong.

**Result:** passed (agent). `ARGS: [hi]`, `ACTIVE_FLAVOR=none`.

### Step 3 of 13: Create a Claude Code and a Codex profile (US1)

**Why this step:** flavors belong to a profile; each harness passes them differently.

**Needs:** Step 2.

**Run:**

```
specs/007-profile-flavors/.walkthrough/try.sh aprofile add claude/work --model sonnet --auth-kind oauth-login --share none && specs/007-profile-flavors/.walkthrough/try.sh aprofile add codex/work --model gpt-a --auth-kind chatgpt-login --share none
```

**What you should see:** two lines, `created profile claude/work (run: aprofile sync)` and
`created profile codex/work (run: aprofile sync)`.

**If you see something else:** a form opening means a required value was missing; an auth error
means the auth kind name differs in this build (`aprofile harness show claude` lists them).

**Result:** passed (agent). `created profile claude/work (run: aprofile sync)` and `created profile codex/work (run: aprofile sync)`, each followed by a share-level explanation line.

### Step 4 of 13: Add a "deep" flavor to both and sync (US1)

**Why this step:** this is the core of the feature: a named variant defined in aprofile.

**Needs:** Step 3.

**Run:**

```
specs/007-profile-flavors/.walkthrough/try.sh aprofile flavor add claude/work deep --model opus --effort high && specs/007-profile-flavors/.walkthrough/try.sh aprofile flavor add codex/work deep --model gpt-b --effort high && specs/007-profile-flavors/.walkthrough/try.sh aprofile sync
```

**What you should see:** each `flavor add` confirms the flavor and ends with
`(run: aprofile sync)`; `sync` then writes the `claude-work` and `codex-work` wrappers.

**If you see something else:** an effort refusal means the built-in effort values changed; a sync
error about PATH is harmless inside the sandbox.

**Result:** passed (agent). `added flavor deep to claude/work (run: aprofile sync)`, `added flavor deep to codex/work (run: aprofile sync)`, `wrapper claude-work: written`, `wrapper codex-work: written` (55 lines in total, mostly sandbox folders being created).

### Step 5 of 13: Start without a flavor (US1)

**Why this step:** a start without `APROFILE_FLAVOR` must behave exactly as before this feature.

**Needs:** Step 4.

**Run:**

```
specs/007-profile-flavors/.walkthrough/try.sh claude-work hello; specs/007-profile-flavors/.walkthrough/try.sh codex-work hello
```

**What you should see:** Claude: `ARGS: [hello]` (its model travels in the profile folder, not as
an argument). Codex: `ARGS: [-c] [model="gpt-a"] [hello]`. Both print `ACTIVE_FLAVOR=none`.

**If you see something else:** extra options here would break SC-002 (unchanged plain starts).

**Result:** passed (agent). Claude `ARGS: [hello]`; Codex `ARGS: [-c] [model="gpt-a"] [hello]`; both `ACTIVE_FLAVOR=none`.

### Step 6 of 13: Start the deep flavor on Claude Code (US1)

**Why this step:** shows the flavor's model and effort reaching Claude Code as launch options.

**Needs:** Step 4.

**Run:**

```
APROFILE_FLAVOR=deep specs/007-profile-flavors/.walkthrough/try.sh claude-work hello
```

**What you should see:** `ARGS: [--model] [opus] [--effort] [high] [hello]` and
`ACTIVE_FLAVOR=deep`.

**If you see something else:** `ARGS: [hello]` means the wrapper was not regenerated (run Step 4's
sync again).

**Result:** passed (agent). `ARGS: [--model] [opus] [--effort] [high] [hello]`, `ACTIVE_FLAVOR=deep`.

### Step 7 of 13: Start the deep flavor on Codex (US1)

**Why this step:** Codex takes the model as `-m` and the effort as a config override, and the
profile's own model must not appear a second time.

**Needs:** Step 4.

**Run:**

```
APROFILE_FLAVOR=deep specs/007-profile-flavors/.walkthrough/try.sh codex-work hello
```

**What you should see:** `ARGS: [-m] [gpt-b] [-c] [model_reasoning_effort="high"] [hello]`, no
`model="gpt-a"`, and `ACTIVE_FLAVOR=deep`.

**If you see something else:** both model options on the line would mean the flavor model does not
replace the profile's.

**Result:** passed (agent). `ARGS: [-m] [gpt-b] [-c] [model_reasoning_effort="high"] [hello]`, no `model="gpt-a"`, `ACTIVE_FLAVOR=deep`.

### Step 8 of 13: Turn yolo on and add a careful flavor (US2)

**Why this step:** sets up the yolo rule: the profile turns yolo on, a flavor turns it off
explicitly.

**Needs:** Step 4.

**Run:**

```
specs/007-profile-flavors/.walkthrough/try.sh aprofile edit claude/work --yolo && specs/007-profile-flavors/.walkthrough/try.sh aprofile flavor add claude/work careful --no-yolo && specs/007-profile-flavors/.walkthrough/try.sh aprofile sync
```

**What you should see:** `updated profile claude/work (run: aprofile sync)`, the flavor
confirmation, and a sync without errors.

**If you see something else:** a refusal of `--yolo` would mean the Claude definition lost its yolo
option.

**Result:** passed (agent). `updated profile claude/work (run: aprofile sync)`, `added flavor careful to claude/work (run: aprofile sync)`, `wrapper claude-work: written`.

### Step 9 of 13: Check the yolo combinations (US2)

**Why this step:** yolo applies on a plain start, an explicit off in a flavor wins, and a permission
option you pass yourself replaces the wrapper's.

**Needs:** Step 8.

**Run:**

```
specs/007-profile-flavors/.walkthrough/try.sh claude-work hello; APROFILE_FLAVOR=careful specs/007-profile-flavors/.walkthrough/try.sh claude-work hello; APROFILE_FLAVOR=deep specs/007-profile-flavors/.walkthrough/try.sh claude-work hello; specs/007-profile-flavors/.walkthrough/try.sh claude-work --permission-mode plan hello
```

**What you should see:** in order: `ARGS: [--dangerously-skip-permissions] [hello]`;
`ARGS: [hello]` with `ACTIVE_FLAVOR=careful`;
`ARGS: [--dangerously-skip-permissions] [--model] [opus] [--effort] [high] [hello]`;
`ARGS: [--permission-mode] [plan] [hello]` (no bypass option).

**If you see something else:** the bypass option on the careful start means the explicit off does
not win.

**Result:** passed (agent). Plain `ARGS: [--dangerously-skip-permissions] [hello]`; careful `ARGS: [hello]`, `ACTIVE_FLAVOR=careful`; deep `ARGS: [--dangerously-skip-permissions] [--model] [opus] [--effort] [high] [hello]`; caller mode `ARGS: [--permission-mode] [plan] [hello]`.

### Step 10 of 13: Ask for a flavor that does not exist (US3)

**Why this step:** a typo must stop the start instead of silently running the plain profile.

**Needs:** Step 8.

**Run:**

```
APROFILE_FLAVOR=dep specs/007-profile-flavors/.walkthrough/try.sh claude-work hello; echo "exit=$?"
```

**What you should see:** `aprofile: profile claude/work has no flavor 'dep'; its flavors: careful,
deep (after changing flavors, run: aprofile sync)`, no `ARGS:` line, and `exit=2`.

**If you see something else:** an `ARGS:` line means the harness started anyway.

**Result:** passed (agent). `aprofile: profile claude/work has no flavor 'dep'; its flavors: careful, deep (after changing flavors, run: aprofile sync)`, no `ARGS:` line, `exit=2`.

### Step 11 of 13: List, edit and show (US4)

**Why this step:** flavors are visible and changeable without editing files.

**Needs:** Step 8.

**Run:**

```
specs/007-profile-flavors/.walkthrough/try.sh aprofile flavor list claude/work --json && specs/007-profile-flavors/.walkthrough/try.sh aprofile flavor edit claude/work deep --effort xhigh && specs/007-profile-flavors/.walkthrough/try.sh aprofile show claude/work
```

**What you should see:** JSON with `"profile": "claude/work"` and two flavors, `careful` with
`"yolo": false` and `deep` with `"model": "opus"`; the edit ending in `(run: aprofile sync)`; and
`show` with a yolo line marked wrapper-only plus a flavors block listing `careful` and `deep`
(effort `xhigh`).

**If you see something else:** `show` without the flavors block means FR-021 is not met.

**Result:** passed (agent). JSON lists `careful` (`"yolo": false`) and `deep` (`"model": "opus"`, `"yolo": null`); `updated flavor deep of claude/work (run: aprofile sync)`; `show` has `yolo: on (wrapper-only: claude skips every permission prompt)` and the flavors block with `deep: model opus, effort xhigh` (full output in `.walkthrough/step-11-show.log`).

### Step 12 of 13: Watch the refusals (US4)

**Why this step:** bad values are refused with a message that says what is accepted.

**Needs:** Step 3.

**Run:**

```
specs/007-profile-flavors/.walkthrough/try.sh aprofile flavor add claude/work fast --effort turbo; specs/007-profile-flavors/.walkthrough/try.sh aprofile flavor add claude/work leak --env ANTHROPIC_MODEL=x; specs/007-profile-flavors/.walkthrough/try.sh aprofile flavor add claude/work default --effort low
```

**What you should see:** three errors: `turbo` is not accepted (the message lists low, medium,
high, xhigh, max); `ANTHROPIC_MODEL` is managed by aprofile for this profile; `default` is a
reserved name.

**If you see something else:** any of the three being created is a validation gap.

**Result:** passed (agent). `effort turbo is not accepted by claude; accepted: low, medium, high, xhigh, max`; `variable ANTHROPIC_MODEL is managed by aprofile for this profile (model variable); a flavor cannot set it`; `flavor name default must match ^[a-z][a-z0-9-]{0,62}[a-z0-9]$ and not be default`; `flavor list` afterwards still shows only `careful` and `deep`.

### Step 13 of 13: Add a flavor in the TUI (US5)

**Why this step:** the browse view offers the same flavor management as the command line.

**Needs:** Step 8.

**Do:**

1. Run `specs/007-profile-flavors/.walkthrough/try.sh aprofile ui` in a terminal.
2. Select `claude/work` and press `f`.
3. Add a flavor `quick` with effort `low` and save.
4. Quit, then run `specs/007-profile-flavors/.walkthrough/try.sh aprofile flavor list claude/work`.

**What you should see:** the effort field offers low, medium, high, xhigh and max, and the list
shows `quick` with effort `low` next to `careful` and `deep`.

**If you see something else:** an effort value outside that list being accepted means the form
does not use the definition's values.

**Result:** passed (user, functional). The flavors action added `quick`; `flavor list` shows `quick    effort low`. Usability findings from the author: the flavors action shows a list of actions (`edit careful`, `remove careful`, ...) instead of a list of flavors with their settings, and after an action the browse view is printed again below the message instead of being redrawn in place, which is confusing. Recorded as brainstorm 009 (TUI polish).

## Not covered here

- Nested starts (SC-006): checking that a flavor's variables never reach a second wrapper started
  from inside a session needs a process tree; the integration tests cover it.
- Real harness binaries: the stubs stand in for Claude Code and Codex. Their acceptance of these
  options was checked during research (Claude Code 2.1.336, Codex 0.177.0 and 0.177.3).

## Coverage

All five user stories are covered: US1 (Steps 1 to 7), US2 (Steps 8 and 9), US3 (Step 10), US4
(Steps 11 and 12), US5 (Step 13). SC-006 is covered by automated tests only (see above).

## Results

Walked through on 2026-12-12 against `main` at 77a3fb4: 13 steps, 13 passed, 0 failed, 0 skipped (steps 1 to 12 run by the agent, step 13 by the author). Flavors start with their model and effort on Claude Code and Codex, yolo applies with an explicit off winning and a caller's permission option taking precedence, an unknown flavor exits 2 before anything starts, and the management commands and refusals behave as specified. The TUI works but needs polish (brainstorm 009).
