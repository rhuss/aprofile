# Quickstart: Profile Flavors and Yolo

Validation scenarios for a hermetic run. Build first: `make build` (binary `bin/aprofile`). The
automated versions live in `tests/integration` and use the stub harness that prints `STUB_ARGS`
and `STUB_ENV`; run them with `go test ./tests/integration -run Flavor`.

## 1. Flavor from the shell (User Story 1, SC-001)

```sh
./bin/aprofile add claude/work --model sonnet --share none
./bin/aprofile flavor add claude/work deep --model opus --effort high
./bin/aprofile sync
APROFILE_FLAVOR=deep claude-work --print hi
```

Expected: Claude Code receives `--model opus --effort high --print hi`, and its environment has
`APROFILE_ACTIVE_FLAVOR=deep` and no `APROFILE_FLAVOR`. `claude-work --print hi` (no variable)
receives exactly the arguments and environment it received before this feature.

## 2. Yolo matrix (User Story 2, SC-004)

```sh
./bin/aprofile edit claude/work --yolo
./bin/aprofile flavor add claude/work careful --no-yolo
./bin/aprofile flavor add claude/work fast --effort low
./bin/aprofile sync
claude-work                          # --dangerously-skip-permissions
APROFILE_FLAVOR=fast claude-work     # --dangerously-skip-permissions --effort low
APROFILE_FLAVOR=careful claude-work  # no yolo option
claude-work --dangerously-skip-permissions   # the option appears once
```

For Codex, `codex-work --yolo` on a yolo profile passes `--yolo` once and no
`--dangerously-bypass-approvals-and-sandbox` (Codex refuses the flag twice).

## 3. Unknown flavor (User Story 3, SC-003)

```sh
APROFILE_FLAVOR=dep claude-work; echo $?
```

Expected: `aprofile: profile claude/work has no flavor 'dep'; its flavors: careful, deep, fast (after changing flavors, run: aprofile sync)`
on standard error, status 2, no harness start, even when the profile has an unresolvable secret
reference or its config folder is missing.

## 4. Nested starts (SC-006)

Run `claude-work` with `APROFILE_FLAVOR=deep` where `deep` sets `--env FOO=1`; inside the stub
environment, start `codex-work`. Expected: the inner start has no `FOO`, no
`APROFILE_ACTIVE_FLAVOR`, no `APROFILE_FLAVOR_VARS`.

## 5. Management and reporting (User Story 4)

```sh
./bin/aprofile flavor list claude/work --json
./bin/aprofile flavor edit claude/work deep --unset model
./bin/aprofile show claude/work
./bin/aprofile doctor
```

Expected: `show` lists `yolo: on (wrapper-only: ...)` and the flavors; `doctor` reports the
wrapper as stale until `aprofile sync`.

## 6. Refusals

```sh
./bin/aprofile flavor add claude/work bad --effort turbo        # accepted values listed
./bin/aprofile flavor add claude/work taken --env ANTHROPIC_MODEL=y # managed name
./bin/aprofile flavor add opencode/main deep --model m          # no flavor model option
./bin/aprofile flavor add claude/work default --effort low      # reserved name
```

## Walkthrough record (T048)

Walked through on 2026-12-12 with a built `bin/aprofile` in a hermetic HOME and stub `claude` and
`codex` binaries. Every scenario behaved as described. Two deviations were in this file and are
fixed above: scenario 6 used the one-letter flavor name `x`, which the name rule refuses before the
managed-variable check, and scenario 3 left out the `(after changing flavors, run: aprofile sync)`
hint of the unknown-flavor message.
