# Brainstorm: Corgi Account Inventory

**Date:** 2026-12-07
**Status:** active

Upstream: issue [tals/corgi#270](https://github.com/tals/corgi/issues/270) ("Let tools that manage
agent setups add accounts to the launcher") and PR [tals/corgi#273](https://github.com/tals/corgi/pull/273)
("launcher: import account inventories from external tools", open, not merged on 2026-12-07).
Open question to tals on the account name key:
[#270 comment](https://github.com/tals/corgi/issues/270#issuecomment-7478253320).

Related: `003-corgi-integration.md` (self-contained folders, registry `model`; its "registration
is manual" requirement is what this document replaces) and the Corgi-side brainstorm
`corgi-specs/brainstorm/11-aprofile-registry.md` (revisit of 2026-12-05 proposed that Corgi pull
from an `account_sources` command; tals chose push instead).

## Problem Framing

Corgi's launcher should list the author's aprofile profiles on each machine, start each one through
its wrapper, and keep the list current when profiles are added, renamed or removed. Today every
profile is registered by hand with `corgi account add … --dir` on every machine, and a renamed or
removed profile leaves a stale row.

PR #273 gives Corgi a machine-wide account inventory that an outside tool replaces wholesale with
`corgi account refresh -i -`. tals's answer on #270: the tool pushes a new inventory whenever its
profiles change. Corgi never runs aprofile.

The author's position: managing Corgi is our job, not tals's. aprofile gets a hook point so it can
call out to tools such as Corgi after its profiles change.

Success: after any profile change, the launcher on that machine shows the daily profiles with their
models, each starting through its wrapper, with no hand-run `corgi account` commands and no stale
rows.

Anti-goals:

- aprofile's core knowing Corgi's inventory format or calling `corgi` itself.
- A failing or missing Corgi making an aprofile command fail.
- Per-workspace logic in aprofile: which profile shows in which workspace stays a Corgi setting.
- Omarchy formats or integrations (unchanged from 003).

## Findings

**The inventory in PR #273** (as of 2026-12-07; the format may still change):

- One `account-inventory.json` per machine, beside Corgi's `accounts.json`. `corgi account refresh
  -i FILE|-` validates the whole document, replaces the file atomically and tells the local daemon
  to reload. Without a running daemon it only writes the file for the next start.
- Machine-wide: there is no `--workspace` flag. Every workspace's launcher lists the imported rows;
  per workspace only hiding and order exist (`corgi launcher hide codex/private --workspace 2`, or
  Manage agents). That fits aprofile, which installs its wrappers once per machine (author's note).
- Format: `{"accounts": {"<name>": {"provider", "dir", "command"?, "launches"?}}}`. `launches` maps
  a label to `{"model"?, "effort"?}`; the label `_` (or the account's own name) is the default row.
  Without `launches` the account gets one ordinary row; an empty object gives it none.
- Validation is strict: unknown keys anywhere, a duplicate folder, an unsupported provider or a bad
  `command` rejects the whole inventory, and the previous one stays. There is no version field.
- Accepted providers are those with a Corgi sign-in: `claude`, `codex` and `pi`. aprofile's
  `opencode` profiles must be left out, or the whole inventory is rejected.
- `command[0]` must be an absolute path or a program on the daemon's `PATH`. The command must exec
  the agent, pass Corgi's arguments through and use the supplied account folder. Resumed agents
  keep using it (the PR adds a state revision for that).
- Accounts are keyed by bare name, while Corgi's own names are per provider (`codex/private`).
  `claude/private` and `codex/private` cannot both appear; with duplicate JSON keys, `JSON.parse`
  silently keeps the last. Asked on #270.
- Row ids are hashes of provider, account name and launch label, so a rename is a new row: a hide
  set on the old name does not carry over. `corgi account remove` forgets an imported folder across
  refreshes. A folder also registered by hand or by Omarchy keeps that registration.
- No label or color field. Color stays with the `account-colors` trick in corgi-extensions.

**aprofile today:** `registry.json` already carries `harness`, `name`, `label`, `model`,
`config_dir` and `wrapper_path` for every profile, written by `sync`. aprofile has no `export`
command and no hook mechanism for profile changes. Constitution Principle V (2.0.0): integration is
pull-only, and aprofile "MUST NOT import from or write into" herdr, corgi or cc-deck.

## Approaches Considered

### A: Built into aprofile
- aprofile prints the inventory (`aprofile export --format corgi`, the example #273's docs use) and
  runs `corgi account refresh -i -` itself after changes.
- Pros: one install per machine; works out of the box; matches #273's docs example.
- Cons: aprofile tracks a format Corgi owns and is still changing, so aprofile releases follow Corgi
  releases; needs a MAJOR amendment of Principle V with a Corgi-specific exception.

### B: Generic hook in aprofile, Corgi adapter in corgi-extensions (chosen)
- aprofile gains an opt-in hook point: commands listed in its settings run after profiles change,
  with `registry.json` on stdin. aprofile knows nothing about Corgi.
- corgi-extensions gains an adapter script that turns the registry into the inventory and pipes it
  to `corgi account refresh -i -`, installed by cloning and linking like the `account-colors` trick.
- Pros: the Corgi format lives next to the other Corgi glue, so a format change is a `git pull` in
  corgi-extensions; aprofile keeps its registry as the single public interface; the hook can serve
  herdr or a status line later; the constitution change is generic.
- Cons: three things to set up per machine (aprofile, a corgi-extensions clone, one hook line);
  #273's docs example names an `aprofile export --format corgi` that will not exist.

### C: Split, export in aprofile, push through the hook
- aprofile prints Corgi's format to stdout (no write into Corgi, so Principle V holds as written);
  the user's hook runs `aprofile export --format corgi | corgi account refresh -i -`.
- Pros: matches #273's docs; the push stays outside aprofile's core.
- Cons: aprofile still tracks Corgi's format and its changes.

### Dropped
- **Corgi pulls from an `account_sources` command** (corgi-specs 11, revisit 2026-12-05): tals chose
  push in #273.
- **aprofile calling `corgi` directly without a hook**: hard-codes Corgi into aprofile's core.
- **Per-workspace inventories**: Corgi has none, and aprofile's profiles are machine-wide.

## Decision

Approach B. aprofile adds a generic, opt-in hook that runs after its profiles change; the Corgi
adapter lives in corgi-extensions. Reason: the inventory format belongs to Corgi and is still
moving, so the code that tracks it should sit with the other Corgi glue, and aprofile keeps its
registry as the stable interface other tools build on. The `aprofile export --format corgi`
example in #273's docs is mentioned to tals in a PR comment rather than built.

## Key Requirements

- **Hook point in aprofile** (stated by the author: a plugin or hook architecture so aprofile can
  call out to Corgi):
  - Opt-in, configured in aprofile's `settings.yaml` as commands given as argument arrays, never
    shell strings. Claude's proposal, matching how #273 and the wrappers treat commands.
  - Runs after every command that rewrites `registry.json` (`add`, `edit`, `copy`, `remove`, `sync`
    and any rename), once per command, after the registry is written. Claude's proposal.
  - Passes the registry JSON on stdin and nothing Corgi-specific. Claude's proposal: the registry is
    already a public, versioned interface.
  - A failing, slow or missing hook prints a warning and never changes the exit status of the
    aprofile command; a timeout bounds it. Claude's proposal.
  - A way to run the hooks by hand (first install, after resetting Corgi). Claude's proposal.
- **Constitution:** Principle V says aprofile itself stays pull-only and never writes into other
  tools; user-enabled hooks may run commands that do. MINOR amendment (expanded guidance, no
  principle removed). Claude's proposal.
- **Adapter in corgi-extensions** (chosen by the author):
  - Reads the registry from stdin, writes the inventory, pipes it to `corgi account refresh -i -`.
  - Exits quietly when `corgi` is not installed.
  - Skips profiles of harnesses Corgi does not accept as accounts (today `opencode`), so one
    profile can never get the whole inventory rejected.
  - `dir` is `config_dir`; `command` is `[wrapper_path]` as an absolute path, because a daemon
    started from launchd or SSH may lack aprofile's bin folder on its `PATH` (Claude's proposal).
  - A profile with a `model` gets `"launches": {"_": {"model": …}}`, so Corgi's preview shows the
    wrapper's model instead of the one Codex saved last; a profile without one gets no `launches`.
- **Per machine:** each machine's aprofile pushes to its own daemon; nothing goes over SSH.

## Open Questions

- Account name key: how tals resolves the collision (provider-qualified keys or grouping by
  provider). Until then, the adapter needs an interim rule for `claude/private` and `codex/private`.
- Should the inventory carry the registry's `label` (no field today), or is the profile name enough?
- Default accounts: Claude's default account is the daemon's `CLAUDE_CONFIG_DIR` (currently
  `claude/private`). Does an inventory row for the same folder duplicate it? (Carried over from 003.)
- Which profiles to export: all, or only those marked for Corgi (for example `claude/vertex-old`
  and `codex/work`, not in daily use)? Hiding in Corgi works but is lost on a rename.
- Hook configuration shape and names in `settings.yaml`, and whether hooks also run on `sync`
  calls that change nothing.
- No version field in the inventory and strict key checks: a newer adapter on a machine with an
  older Corgi fails whole. Raise with tals?
- Adapter language and install path in corgi-extensions (shell with `jq`, or a small script), and
  whether it ships as a trick-like folder or a `bin/` entry.
