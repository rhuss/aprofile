# CLI Contract: Isolation Hardening

Text in angle brackets varies. Values of variables and credentials are never printed.

## Linked parents

`sync`, once per linked parent, exit status unchanged:

```text
aprofile: note: config-dir <id>: report <path> (leaking-link: <rel> is a link -> <target>, so everything below it belongs to another place; nothing below it was changed; run: aprofile sync --fix-links)
```

`sync --fix-links`: step kind `fix-link` with `Entry` = `<rel>`, followed by the steps for the entries below it.
Its note says that the link target is unchanged and that earlier data, logins included, stays there.

`sync` for a definition with the `write-config` hook operation: note that the operation was not run because
of the linked directory.

`doctor` (problem):

```text
[<id>] directory "<rel>" is a symlink -> <target> (everything below it leaks across profiles)
    fix: run: aprofile sync --fix-links
```

`show` lists `<rel>` with status `leaking-link` and omits the entries below it. `show --json` adds one entry
with category `directory` and status `leaking-link`. Its existing list `folder.wrapper_only` still names each
launch setting only the wrapper carries (FR-018a); below a linked parent the reason is `linked-dir:<rel>`. The
text output names the directory once instead.

Refusals of `copy`, `mcp copy`, `edit --group`, `edit --no-group`, `hook-sets reapply` and `login`, exit 1,
before any write and any prompt, and also under `--dry-run`:

```text
profile <id>: <rel> is a link -> <target>, so <command> would write outside the profile; nothing changed; run: aprofile sync --fix-links
```

`import cc-deck`: the same message as that profile's failure; other profiles continue, and the exit status is
the one a failed profile gives today. `--dry-run` reports the same failure.

Config dir without a profile (`add --adopt`, `copy --adopt`, `import`): the fix is
`remove the link <path> by hand (its target is not touched)`.

`settings pull`: `<entry>: skipped (below the link <rel>; run: aprofile sync --fix-links)`.

A parent that becomes a link between planning and writing: the step fails with
`<path>: <rel> became a link; nothing is written through it`, a problem in `sync`.

## Endpoint entry

- Step text: `<id>: settings.json: set env ANTHROPIC_BASE_URL`, or `replaced user entry env ...`.
- Note when a non-empty value is replaced:

```text
<file>: the profile's own env <VAR> is replaced by an empty entry, so a launch from the folder no longer uses it; to keep it, set it on the profile: aprofile edit <id> --endpoint <url>
```

- No note when the entry is recorded and the recorded `APROFILE_SET_VARS` in the file still lists the
  variable: aprofile placed that value, and the profile no longer has the setting. A hand edit of the empty
  entry gets the note.
- Added when a key or token stays configured, also as an extra variable: `; until then the configured key goes to the harness's default endpoint`.
- The profile sets the endpoint, but only its wrapper carries it (a reference value), and the profile's own file
  holds another one: the entry stays, and each `sync` prints the note `<file>: the profile's own env <VAR> wins
  over the endpoint set on the profile, ...` with the way to remove it.

## Settings pull

- Only placed entries differ: `nothing to change: the profile's settings already match`, no prompt, no
  backup, exit 0. `--json` returns an empty `changes` list.
- Otherwise `changes` lists real differences only. A list with the same items in another order or number is one
  under `--replace`.
- Notes on standard error, and in the additional `--json` list `notes` (omitted when empty): the endpoint note
  above when the placement after the pull empties an endpoint, and a note when the default setup's key command is
  pulled while its endpoint is not, because the profile has none of its own.
- The profile, its settings or its launch record changed while the prompt was open: error, nothing changed.
- `env` in the profile's file is not an object: only a whole-file `--replace` repairs it; every other pull fails
  and names that command.
- An unreadable launch record: error, nothing changed.

## Private directories

`sync` change line and `--dry-run` line:

```text
private-dir <path>: access for group and others removed (<old mode> -> <new mode>)
```

`sync --json` gets an additional top-level list `private_dirs` with `path`, `old_mode`, `new_mode`; it is
omitted when empty. A mode that stays open is a problem. A linked directory gives the note
`private-dir <path>: is a link; the mode of its target was left alone`.
