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

---

## Revisit: 2026-12-11

tals merged [tals/corgi#273](https://github.com/tals/corgi/pull/273) on 2026-12-11 and closed #270.
The merged format differs from the findings above, and this session added flavors.

### Findings (merged #273, commit e8fadfb)

- The inventory is now Corgi's whole machine-wide `accounts.json` (normally
  `~/.local/state/corgi/accounts.json`), not a separate file. `corgi account refresh -i FILE|-`
  validates it, replaces it atomically and refreshes the local daemon. Omitting a registration
  removes it, and replacing the file also replaces presets created in Manage agents or with
  `corgi launcher edit`. On first read Corgi migrates its old account list and moves saved profiles
  from `agents.json` into `launches`.
- Keys are unique IDs, so `claude/private` and `codex/private` can coexist. The `provider` field
  selects the provider. This answers the key question above.
- Accounts and launches have an optional `label` (single-line Markdown); a named launch requires one.
- `model`, `effort`, `yolo`, `flags` and `env` can be set on the account and overridden per launch.
  `env` is a list of name/value pairs. The account's own launch is `default` (replacing the `_`
  label above); `"default": null` hides it.
- All launches of an account share one `command`. Corgi translates `model`, `effort` and `yolo` into
  the provider's own options (Claude Code: `--model`, `--effort`) and appends them to the command.
  `flags` and `env` reach the command unchanged.
- For a wrapper account, Corgi's preview asks the wrapper for the model ("Claude Code wrapper").
- `corgi account remove claude/work` forgets an external folder across refreshes. `corgi account
  list` has no JSON output; the file itself is readable.
- Saved custom commands (Manage agents, **+ Custom command**, at most six) are a separate feature:
  Corgi runs them as saved and adds no options. They are not part of `accounts.json`.
- Corgi's docs still use `aprofile export --format corgi | corgi account refresh -i -` as their
  example.
- The Corgi installed on the author's Mac predates #273: its `accounts.json` is the old list with
  one hand-added `claude/private`.
- After a successful replacement, `corgi account refresh -i` prints the destination path and the
  installed JSON to stderr, so the adapter's write can see exactly what Corgi accepted.
- Resuming a conversation of an inventory account, from the launcher or the history, uses the
  account's current `command`, not the one the agent first started with. A changed wrapper path
  applies to resumes as soon as it is pushed.
- A launch can set `model` or `effort` to `null` so the provider chooses, even when the account sets
  a value. The adapter does not need it: its launches set neither.
- Reloading into an older Corgi build, or `corgi update rollback`, exports the accounts in the old
  format and keeps inventory keys, wrapper commands and named launches in a private copy. When the
  newer build returns, it restores them for accounts that still exist and keeps edits made on the
  older build.

### Updated Problem Framing

The goal is unchanged: the launcher on each machine lists the author's daily profiles, each starting
through its wrapper, with no hand-run `corgi account` commands and no stale rows. New in this
session:

- A push must keep what the author set up in Corgi: hand-added accounts, launches created in Corgi
  and settings changed there.
- When Corgi holds a change that aprofile could also express, the author wants a warning, so the
  change can be adopted into the profile and the wrapper behaves the same from the shell. Changes
  aprofile cannot express stay in Corgi without a warning.
- Corgi's named launches (for example `claude/work · deep`, Opus at high effort) should exist in
  aprofile as well, as **flavors** (the author's term), usable outside Corgi.
- Only profiles the author marks go to Corgi, through a marker that names export targets
  generically.

The anti-goals above still hold: no Corgi format in aprofile's core, a failing Corgi never fails an
aprofile command, no per-workspace logic, no Omarchy.

### New Approaches Considered

Flavors and yolo come first in every approach. The approaches differ in where three things live:
merging with what Corgi already has, the record of what was last pushed, and detecting changes made
in Corgi.

#### A: The adapter does everything
- aprofile runs the target's command with the marked profiles on stdin. The adapter in
  corgi-extensions reads `accounts.json`, merges the accounts it owns, keeps its own record of the
  last push, decides what changed in Corgi and prints the warnings. `doctor` calls it in a
  check-only mode.
- Pros: aprofile stays very small.
- Cons: the three-way comparison lives in a script, where it is hardest to test, and every future
  target rebuilds it. The adapter must know which fields aprofile supports to limit its warnings.

#### B: aprofile compares, the adapter translates (chosen)
- The target's command supports two operations. Read returns the accounts the target holds for
  aprofile's profiles, translated into aprofile's terms (label, model, effort, yolo, flavors);
  launches made in Corgi appear as flavors aprofile lacks. Write takes the export into
  `accounts.json` and keeps everything aprofile does not own.
- aprofile keeps the record of what it last sent and compares the three versions itself.
- Pros: the comparison is written once, in Go, with tests, and every future target reuses it.
  Translating back can only produce fields aprofile has, so warnings are limited to what aprofile
  can express by construction. `doctor` just calls read. aprofile already records what it placed
  in other files (managed hooks, launch entries) the same way.
- Cons: the adapter translates in both directions; the protocol has two operations instead of one.

#### Dropped
- **aprofile writes Corgi's format** (`aprofile export --format corgi`, the example in Corgi's
  docs): ties aprofile releases to a format that is still moving; the author wants aprofile
  agnostic.
- **Corgi pulls from aprofile**: tals chose push.
- **Replacing Corgi's file wholesale on each push**: loses hand-added accounts and launches made in
  Corgi.
- **A reserved wrapper option (`claude-work --flavor deep`)**: could collide with an option of the
  harness itself.
- **One wrapper per flavor as the main mechanism**: adds a command on `PATH` for every flavor. It
  may come later as a convenience.
- **Launches carrying `model` and `effort` for Corgi to translate**: two translators (Corgi and
  aprofile) for the same flavor could drift apart.

### Updated Decision

Approach B, in three pieces and in this order: flavors and yolo in aprofile, export targets in
aprofile, the Corgi adapter in corgi-extensions. Reason: the three-way comparison is the hardest
logic, and B puts it once into tested Go code that every later target reuses. The decision of
2026-12-07 (a generic hook in aprofile, the adapter in corgi-extensions) stands; this revisit gives
the hook two operations.

Out of scope: aprofile writing Corgi's format; per-workspace logic; Corgi's saved custom commands;
flavor definitions shared across profiles; one wrapper per flavor; removing the doubled yolo flag.

### Updated Key Requirements

**Flavors and yolo** (the author: yolo belongs in aprofile, and what a flavor means is configured
in aprofile):

- A profile has a yolo setting and named flavors. A flavor sets any of model, effort and yolo.
  Claude's proposal: also environment variables that only the flavor sets.
- Each flavor field has three states: not set (the profile's value applies), set, and for yolo an
  explicit off. An explicit off wins over yolo in the profile.
- Flavors live in the profile file, one set per profile, because the same flavor name needs
  different model names per account (Claude's proposal). `aprofile copy` carries them.
- Managed with `aprofile flavor add|list|edit|remove`, a flavors section in the TUI profile form,
  and listed by `aprofile show` (Claude's proposal).
- Started with `APROFILE_FLAVOR=<name>` in the wrapper's environment (Claude's proposal, not
  objected to). Without it a start behaves as today. An unknown flavor stops the wrapper with a
  clear error rather than starting the plain profile (Claude's proposal).
- The harness definition declares how effort and yolo are passed (like `model_arg`) and which
  effort values are valid (Principle I). `flavor add` rejects values the harness does not accept,
  and a harness with no way to pass effort or yolo cannot have a flavor that sets it.

**Export targets:**

- `export_to: [<target>, …]` on a profile selects its targets (the author). aprofile does not
  interpret target names (the author: agnostic).
- aprofile's `settings.yaml` maps each target name to a command given as an argument array
  (Claude's proposal).
- The command supports read and write as described in approach B. Write receives only that
  target's profiles, never secret references.
- aprofile keeps a record of what it last sent per target and compares, per field, the last sent
  value, the target's current value and the profile's. Unchanged in the target: aprofile updates
  it. Changed in the target: aprofile sends the target's value back unchanged and warns, naming the
  `aprofile edit` or `aprofile flavor` command that would adopt it.
- Targets run after every command that changes the registry. A failing, slow or missing command
  warns and never changes aprofile's exit status; a timeout bounds it.
- `aprofile export <target>` prints what would be sent; `aprofile sync --export <target>` runs one
  target (the author agreed; the name avoids `--filter`, which reads as limiting what sync rebuilds).
- `aprofile doctor` reports the warnings from a read as information, and a profile marked for a
  target with no configured command.
- Constitution: the MINOR amendment of Principle V described above (hooks the user enables may
  write into other tools).

**Corgi adapter (corgi-extensions):**

- Owns the accounts whose `dir` is an aprofile profile folder. Keeps every other account, and keeps
  additions on owned accounts that aprofile cannot express (`flags`, launch settings beyond the
  flavor).
- Account key `<harness>/<name>`, `label` from the profile label, `command` the absolute wrapper
  path, `yolo` the profile's yolo.
- Each flavor becomes a launch with its label, `env` `APROFILE_FLAVOR=<name>` and its effective
  yolo as an explicit `true` or `false` (the author: export yolo; a doubled flag is fine for now).
  The launch sets no model or effort: the wrapper applies them.
- Skips harnesses Corgi does not accept (today `opencode`), exits quietly when `corgi` is not
  installed, and writes only to the local machine's Corgi.

Resolved from the open questions above: the account key (provider-qualified keys work), the label
(Corgi has one), which profiles to export (only marked ones), the hook configuration shape (target
names mapped to commands).

### Open Threads

- Removing or unmarking a profile removes its account from Corgi. Do launches made in Corgi for it
  go too?
- Does Corgi's preview pass a launch's `env` to the wrapper when it asks for the model, so a
  flavor's model shows in the launcher?
- How Codex receives effort and yolo, to record in its definition.
- Data format of the read and write exchange, and how the operation is named (an argument, or
  `key=value` lines as in the exec hook protocol).
- Whether targets also run on a `sync` that changes nothing.
- Corgi's file has no version field and rejects unknown keys: a newer adapter against an older
  Corgi fails whole. (carried over)
- `claude/private` is the daemon's default `CLAUDE_CONFIG_DIR`: does its row duplicate Corgi's
  default Claude account? (carried over)
- Adapter language and install path in corgi-extensions. (carried over)
- Spec split in aprofile: one spec each for flavors and export targets, or one spec in two phases.
- Before trying it: update the installed Corgi to a build with #273.

---

## Revisit: 2026-12-12

tals merged [tals/corgi#285](https://github.com/tals/corgi/pull/285) on 2026-12-12 (commit
`ff8f154f`): "launcher: auto-upgrade models versions and support --readonly imports". The author
accepted the simplification below.

### Findings (merged #285)

- `corgi account refresh -i - --readonly NAME` marks the inventory as externally managed. Corgi then
  never writes `accounts.json`, including its automatic model upgrades. Manage agents shows a notice
  naming NAME with an override button that unlocks Corgi edits until the next `--readonly` import.
  An import without `--readonly` also unlocks it.
- With a writable inventory, Corgi upgrades versioned model IDs in inventory entries when a newer
  one appears (`claude-opus-4-6` to `claude-opus-4-7`). Aliases such as `opus` stay unchanged, and
  choosing an older model pins the entry.
- Corgi's docs example is now `aprofile export --format corgi | corgi account refresh -i -
  --readonly aprofile`.
- Correction to the 2026-12-11 findings: the Corgi on the author's Mac is the custom build `72b5172`
  (debaser, 2026-12-11), which includes #273. Its `accounts.json` is already migrated (one account,
  key `private`). #285 is not in that build; getting it needs a debaser rebuild, and 6 of its 11
  patches currently conflict with upstream.

### Updated Problem Framing

The goal is unchanged. The 2026-12-11 requirement "presets made in Corgi survive a push" is replaced
by "presets live in aprofile (flavors), and Corgi is read-only". The adapter pushes the full
inventory with `--readonly aprofile`, so editing in Corgi becomes a deliberate exception (the
override). The author still wants to know when a push would overwrite something done in Corgi.

### Updated Decision

Approach B keeps its shape (generic export targets in aprofile, the adapter in corgi-extensions,
flavors exported as launches) and loses its most expensive part:

- No read operation and no three-way comparison. A target command has one operation: it takes the
  export on stdin and writes it.
- Before each push, the adapter compares Corgi's current `accounts.json` with its own last push. If
  they differ (the author used the override and edited in Corgi), it lists what the push would
  overwrite, or refuses (open question).
- Accounts whose `dir` is not an aprofile profile folder are copied over unchanged, so a push never
  drops them.
- Model auto-upgrade does not apply: it is off under `--readonly`, and the adapter writes no models
  (the wrapper applies them through `APROFILE_FLAVOR`).

Reason: with `--readonly`, edits in Corgi are rare and deliberate, so translating Corgi's state back
and comparing three versions per field no longer pays for itself.

### Updated Key Requirements

These replace the 2026-12-11 requirements where they differ; the rest stand.

**Flavors** (spec 007, in progress): unchanged. They are now the only place presets come from.

**Export targets:**

- The command configured for a target receives the export for that target's profiles on stdin and
  writes it. aprofile keeps no record of what it last sent and does no comparison.
- Removed: the read operation, translating Corgi's state back into aprofile's terms, per-field
  warnings about changes to adopt, and the `doctor` report of Corgi-side changes.
- Unchanged: `export_to` on profiles, `exports:` in `settings.yaml`, `aprofile export <target>`,
  `aprofile sync --export <target>`, a failing target only warns, and the Principle V amendment for
  hooks that write into other tools.

**Corgi adapter:**

- Pipes the full inventory to `corgi account refresh -i - --readonly aprofile`.
- Keeps a copy of its last push and compares it with Corgi's current `accounts.json` before writing.
- Copies over accounts whose `dir` is not an aprofile profile folder. An account Corgi registered
  for an aprofile folder (today the hand-added `private` for `claude/private`) is replaced by the
  profile's own entry, so the folder never appears twice.
- Unchanged: keys `<harness>/<name>`, label from the profile, `command` the absolute wrapper path,
  `yolo` from the profile, each flavor a launch with its label, `APROFILE_FLAVOR=<name>` and its
  effective yolo, no model or effort, harnesses Corgi does not accept skipped, quiet exit without
  `corgi`.
- Correction to 2026-12-11: a doubled yolo flag is not fine for Codex, which refuses it. Spec 007
  makes the wrapper skip its own yolo option when the caller (here Corgi) already passes one.

### Open Threads

- When Corgi's `accounts.json` differs from the adapter's last push: list what the push overwrites
  and push anyway, or refuse until the author confirms? (new)
- Where the adapter keeps its last-push copy, and what the first push does when there is none. (new)
- Shape of the export the target command receives on stdin (the registry plus flavors and yolo).
- Does Corgi's preview pass a launch's `env` to the wrapper when it asks for the model, so a
  flavor's model shows in the launcher? (carried over)
- Whether targets also run on a `sync` that changes nothing. (carried over)
- Corgi's file has no version field and rejects unknown keys: a newer adapter against an older
  Corgi fails whole. (carried over)
- Adapter language and install path in corgi-extensions. (carried over)
- Before trying it: rebuild debaser with #285.

Resolved since 2026-12-11: removing or unmarking a profile removes its account together with its
launches (launches made in Corgi no longer exist under `--readonly`); how Codex receives effort and
yolo (spec 007, research R2); the spec split (spec 007 covers flavors and yolo; export targets and
the adapter follow).

---

## Revisit: 2026-12-13

The four export-target threads were settled (the author took all of Claude's proposals), and the
launcher preview question was closed against the Corgi source.

### Findings (source check, upstream corgi)

- `src/providers/claude/launcher.ts`: for a wrapper account, the preview's `model()` builds its
  client from the account env only (`vocabulary.config_env`), never a launch's `env`, and returns
  `client.defaultFor(cwd)` with the source "Claude Code wrapper". `APROFILE_FLAVOR` is therefore
  not set during the probe: every flavor row in the launcher shows the profile's base model. The
  2026-12-12 decision (no models in the export) already made this the expected shape, and
  per-launch models stay dropped (two translators would drift). Accepted. An env-aware preview is
  a nicety to mention to tals, not a blocker.

### New Approaches Considered

The surviving options per thread:

- **Drift policy:** warn and push anyway (destroys a deliberate override edit the moment the
  warning scrolls past); push plus a backup of Corgi's file (a second file to manage for a rare,
  deliberate case); refuse with a diff (chosen).
- **Last-push copy:** inside the corgi-extensions clone (lost on a re-clone or move); beside
  Corgi's `accounts.json` (a foreign file in Corgi's state dir); adapter-owned XDG state (chosen).
- **Stdin shape:** the raw registry (sends unmarked profiles and secret references, both already
  ruled out on 2026-12-11); a purpose-built export document (chosen).
- **No-op sync:** run only when the export changed (needs a last-export record, contradicting the
  2026-12-12 removal of records); run only when the registry changed (a registry diff, state where
  bugs live); always run (chosen).

### Updated Decision

All four chosen, judged on simplicity, least surprise and debuggability. The 2026-12-12 decisions
otherwise stand.

1. **Drift: refuse.** When Corgi's `accounts.json` differs from the adapter's last push, the
   adapter prints a per-account diff of what the push would overwrite, naming the `aprofile edit`
   or `aprofile flavor` command that would adopt each change, and does not write. A hand-run
   adapter call with `--force` pushes after printing the same diff. Reason: edits behind Corgi's
   override are deliberate and meant to be adopted, the hook cannot prompt (stdin carries the
   export), and refuse-then-reconcile makes data loss impossible without a loud path.
2. **Last-push copy:** `~/.local/state/corgi-extensions/last-push.corgi.json`, one file per
   target, sitting next to `~/.local/state/corgi/accounts.json` so debugging a drift means
   diffing two adjacent readable files. The first push without a copy assumes no drift: it pushes,
   records the baseline, and prints any account whose `dir` is an aprofile folder that it is
   replacing (which covers the hand-added `private`). Drift detection starts from that baseline.
3. **Stdin: a versioned, purpose-built export document.** Only the profiles marked for the
   target, per profile `harness`, `name`, `label`, `config_dir`, `wrapper_path`, `yolo`, and
   `flavors` with `name`, `label` and the effective `yolo` each:

   ```json
   {
     "version": 1,
     "target": "corgi",
     "profiles": [
       {
         "harness": "claude", "name": "work", "label": "Work",
         "config_dir": "/…/work", "wrapper_path": "/…/bin/claude-work",
         "yolo": false,
         "flavors": [{"name": "deep", "label": "Work · deep", "yolo": true}]
       }
     ]
   }
   ```

   No secrets, color, icon, auth kind or share level; no model, effort or env, because the wrapper
   applies those from the profile folder and the adapter writes `APROFILE_FLAVOR` itself. The
   `version` field lets the document evolve without the strict-key problems Corgi's format has;
   the `target` field makes a misconfigured hook diagnosable from the warning alone.
4. **No-op sync: targets run.** Every command that rewrites the registry (including a `sync` that
   rewrites identical content) pushes. No change-detection state anywhere in aprofile; an
   identical push is exactly the no-drift case, so repeated pushes are idempotent. Cost: one
   `corgi account refresh` per registry-rewriting command, quiet and local.

Requirements deltas against 2026-12-12: the adapter bullet "keeps a copy of its last push and
compares" gains the refuse policy, the `--force` path and the copy's location; the export-target
bullet "a failing, slow or missing command warns" keeps a refused push in the warned set; the
stdin bullet is now this document instead of "the export for that target's profiles"; the run
condition is every registry rewrite, no-op syncs included.

### Open Threads

- Corgi's inventory has no version field and rejects unknown keys: a newer adapter against an
  older Corgi fails whole. Raise forward compatibility with tals? (carried over)
- Adapter language and install path in corgi-extensions. (carried over)
- Before trying the Corgi export: rebuild debaser with tals/corgi#285. (carried over)
- Optional nicety to mention to tals: an env-aware launcher preview would show a flavor's model.
  (new, optional)
