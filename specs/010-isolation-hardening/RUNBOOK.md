---
runbook_version: 1
feature: 010-isolation-hardening
status: passed
mode: light
steps_total: 9
step_results: passed,passed,passed,passed,passed,passed,passed,passed,passed
drafted_at: 013815c
drafted_fingerprint: c75ae1389ef64a368a2309a1025e29fee0bcc3913a8840000ce63aa0e3655b82
tested_at: a218b32
tested_fingerprint: da8447a777f4407edf949fc8873e292e8ab69b3825719740bfb83f1bb78b7eb5
updated: 2026-12-24
---

# Try it: Isolation hardening

<!-- runbook-status -->
> **Status:** passed · 9 of 9 steps (9 passed) · Mode: light · Tested at a218b32 · 2026-12-24
<!-- /runbook-status -->










## What you're testing

One journey in a throwaway home directory. You link a profile directory to the default setup by hand, watch aprofile leave the default setup alone, repair the link, and then look at the endpoint entry, a repeated settings pull and the private data directory.

Run every command from the root of the checkout that has this branch. Nothing touches your real home: step 1 creates a small script, `/tmp/ap010/ap`, that runs the freshly built binary with `HOME=/tmp/ap010/home`.

## Test environment

No fixtures. Everything lives in `/tmp/ap010`; step 9 removes it.

## Steps

### Step 1 of 9: Build aprofile and create the throwaway home (US1)

**Why this step:** all later steps use this binary and this home, so your real profiles stay out of it.

**Run:**

```
mkdir -p /tmp/ap010/home/.config/opencode/skills/mine /tmp/ap010/home/.claude && go build -o /tmp/ap010/aprofile ./cmd/aprofile && printf '#!/bin/sh\nexec env -i HOME=/tmp/ap010/home PATH=/usr/bin:/bin SHELL=/bin/zsh /tmp/ap010/aprofile "$@"\n' > /tmp/ap010/ap && chmod +x /tmp/ap010/ap && echo 'my skill' > /tmp/ap010/home/.config/opencode/skills/mine/SKILL.md && echo '{"theme":"x"}' > /tmp/ap010/home/.config/opencode/opencode.json && echo '{"theme":"dark"}' > /tmp/ap010/home/.claude/settings.json && /tmp/ap010/ap --version
```

**What you should see:** one line with the aprofile version, commit and build time (`dev` and `unknown` are fine for this build).

**If you see something else:** a Go error means the command did not run from the root of the checkout.

**Result:** Passed (agent-run, 2026-12-24). aprofile at commit a218b32.

### Step 2 of 9: Create an OpenCode and a Claude profile (US1)

**Why this step:** the journey needs one profile whose directory you will link, and one login profile without an endpoint.

**Needs:** step 1

**Run:**

```
/tmp/ap010/ap add opencode/work --share content && /tmp/ap010/ap add claude/work --share content --auth-kind oauth-login && /tmp/ap010/ap sync && /tmp/ap010/ap sync
```

**What you should see:** both profiles are created, the first sync lists many new entries, and the second one ends with `already up to date (0 changes)`. Warnings that the harness binaries are not on PATH are expected.

**If you see something else:** a second sync with changes means sync is not idempotent, which is a bug.

**Result:** Passed (agent-run, 2026-12-24). Both profiles created; the second sync says `already up to date (0 changes)`.

### Step 3 of 9: Link a profile directory to the default setup (US1)

**Why this step:** this is the mistake the feature protects against. The listing with checksums is the proof for later.

**Needs:** step 2

**Run:**

```
rm -r /tmp/ap010/home/.local/share/aprofile/profiles/opencode/work/config/opencode && ln -s /tmp/ap010/home/.config/opencode /tmp/ap010/home/.local/share/aprofile/profiles/opencode/work/config/opencode && (cd /tmp/ap010/home/.config/opencode && find . | sort && find . -type f | sort | xargs shasum) > /tmp/ap010/before.txt && cat /tmp/ap010/before.txt
```

**What you should see:** the default setup's two files, `opencode.json` and `skills/mine/SKILL.md`, with their checksums.

**If you see something else:** extra files such as `tui.jsonc` mean something wrote into the default setup already.

**Result:** Passed (agent-run, 2026-12-24). Two files with their checksums.

### Step 4 of 9: Sync, relink and log in through the link (US1)

**Why this step:** before this feature, sync created files in the default setup here, and `--relink` replaced its real `skills` directory with a link to itself.

**Needs:** step 3

**Run:**

```
/tmp/ap010/ap sync; /tmp/ap010/ap sync --relink --yes; /tmp/ap010/ap login opencode/work; (cd /tmp/ap010/home/.config/opencode && find . | sort && find . -type f | sort | xargs shasum) | diff /tmp/ap010/before.txt - && echo UNCHANGED
```

**What you should see:** each sync prints one `leaking-link` note for `config/opencode` with the fix `aprofile sync --fix-links`. `login` refuses with `nothing changed`. The last line is `UNCHANGED`.

**If you see something else:** any diff output means aprofile wrote into the default setup. That would be a serious bug.

**Result:** Passed (agent-run, 2026-12-24). Both syncs print one `leaking-link` note with the fix, `login` refuses with `nothing changed`, and the default setup is UNCHANGED.

### Step 5 of 9: Repair the link (US1)

**Why this step:** one command has to restore the profile without touching the default setup.

**Needs:** step 4

**Run:**

```
/tmp/ap010/ap sync --fix-links; /tmp/ap010/ap sync; ls -l /tmp/ap010/home/.local/share/aprofile/profiles/opencode/work/config/opencode; (cd /tmp/ap010/home/.config/opencode && find . | sort && find . -type f | sort | xargs shasum) | diff /tmp/ap010/before.txt - && echo UNCHANGED
```

**What you should see:** a `fix-link` step for `config/opencode`, then `already up to date (0 changes)` from the second sync. The profile's directory is real again and holds its own `opencode.json` and a `skills` link. The last line is `UNCHANGED`.

**If you see something else:** changes in the second sync mean the repair did not finish in one run.

**Result:** Passed (agent-run, 2026-12-24). One `fix-link` step; the second sync has 0 changes; the folder is real with its own `opencode.json` and a `skills` link; UNCHANGED.

### Step 6 of 9: Look at the endpoint entry of the login profile (US2)

**Why this step:** Claude Code prefers this empty entry to an exported `ANTHROPIC_BASE_URL`, so a session started from the folder does not send its token to that address.

**Needs:** step 2

**Run:**

```
grep ANTHROPIC_BASE_URL /tmp/ap010/home/.local/share/aprofile/profiles/claude/work/settings.json
```

**What you should see:** `"ANTHROPIC_BASE_URL": ""`.

**If you see something else:** no output means the entry was not placed.

**Result:** Passed (agent-run, 2026-12-24). `"ANTHROPIC_BASE_URL": ""`.

### Step 7 of 9: Pull the settings twice (US3)

**Why this step:** a pull used to report `removed: env` on every run, even right after a pull.

**Needs:** step 2

**Run:**

```
echo '{"theme":"light"}' > /tmp/ap010/home/.claude/settings.json && /tmp/ap010/ap settings pull claude/work --replace --yes; /tmp/ap010/ap settings pull claude/work --replace --yes
```

**What you should see:** the first pull lists `changed: theme` and names a backup. The second one says `nothing to change: the profile's settings already match`, without a backup.

**If you see something else:** `removed: env` in either pull is the old behavior.

**Result:** Passed (agent-run, 2026-12-24). The first pull lists `changed: theme` and a backup, the second says `nothing to change`.

### Step 8 of 9: Close an open data directory (US4)

**Why this step:** existing installations have a readable `profiles` directory, which sync now closes to other users.

**Needs:** step 2

**Run:**

```
chmod 755 /tmp/ap010/home/.local/share/aprofile/profiles && /tmp/ap010/ap sync; ls -ld /tmp/ap010/home/.local/share/aprofile/profiles; /tmp/ap010/ap sync
```

**What you should see:** a `private-dir` line ending in `(0755 -> 0700)`, then the mode `drwx------`, then `already up to date (0 changes)`.

**If you see something else:** a repeated `private-dir` line means the change did not stick.

**Result:** Passed (agent-run, 2026-12-24). `private-dir` with `(0755 -> 0700)`, then `drwx------`, then 0 changes.

### Step 9 of 9: Remove the throwaway home (US1)

**Why this step:** nothing should be left behind.

**Run:**

```
rm -rf /tmp/ap010 && ls /tmp/ap010
```

**What you should see:** `No such file or directory`.

**If you see something else:** a file listing means the removal failed.

**Result:** Passed (agent-run, 2026-12-24). The folder is gone.

## Not covered here

- **A session with a real login and an exported endpoint (FR-011).** It needs a real account. It passed on 2026-12-22 (`research.md` R1); the steps are in `quickstart.md`, section "Before release".
- `import cc-deck`, `copy`, history group joins and hook sets with a linked directory. The integration tests cover them.

## Coverage

- US1 (no writes through a linked directory): steps 3 to 5
- US2 (endpoint): step 6 shows the entry; its effect on a real session is the open check above
- US3 (settings pull): step 7
- US4 (private directories): step 8, on one of the three directories

## Results
