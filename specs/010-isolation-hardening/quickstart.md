# Quickstart: Validate Isolation Hardening

Everything runs in a temporary home. Never use the real one.

## Automated

```bash
go vet ./... && go test ./internal/... & go test ./tests/... ; wait
```

New integration tests: `tests/integration/linked_parent_test.go`, `endpoint_neutral_test.go`,
`private_dirs_test.go`; extended: `settings_pull_test.go`.

## By hand

1. Build into a scratch directory and define a shell function that runs the binary with
   `env -i HOME=<scratch>/home PATH=/usr/bin:/bin`.
2. **Linked parent**: create `~/.config/opencode/opencode.json` and `skills/mine/SKILL.md`, add
   `opencode/work --share content`, sync, replace the profile's `config/opencode` with a link to
   `~/.config/opencode`. Take a listing with checksums, then run `sync`, `sync --relink --yes`, `doctor`,
   `show opencode/work` and `login opencode/work`. Expected: identical listing, one leaking-link report,
   `login` refuses. Run `sync --fix-links`, then `sync`: 0 changes.
3. **Endpoint**: add `claude/work --share content --auth-kind oauth-login`, sync. Expected: an empty
   `ANTHROPIC_BASE_URL` in the profile's `settings.json`.
4. **Pull**: run `settings pull claude/work --replace --yes` twice. Expected: the second run reports nothing
   to change.
5. **Modes**: `chmod 755` the three data directories, sync. Expected: 0700 and one line each; a second sync
   reports 0 changes.

## Before release (FR-011, needs a real login)

With a throwaway `content` profile that is logged in, start a local HTTP listener, export
`ANTHROPIC_BASE_URL` to it and start `claude` with only `CLAUDE_CONFIG_DIR` set to the profile folder. Expected:
a normal answer and no request from Claude at the listener. The listener should print the sender and whether a
login header is present, never its value: Corgi sends a plain `GET /` to new local servers. Record the result in
research.md R1.
