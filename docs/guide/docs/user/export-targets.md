# Push profiles to an export target

<!-- Sources:
aprofile:specs/008-corgi-account-inventory/spec.md:41-76,80-111,245-294,306-329
aprofile:specs/008-corgi-account-inventory/contracts/export-targets.md:1-97
aprofile:internal/export/build.go:19-45
aprofile:internal/export/run.go:15-63,80-104
aprofile:internal/cli/export.go:12-42
aprofile:internal/cli/sync.go:112-124,212-224
aprofile:internal/cli/edit.go:33-40,252-262
aprofile:internal/doctor/doctor.go:80-100,124-141
aprofile:docs/README.md:93-129
-->

Your profiles already appear to tools that read aprofile's registry. Export targets cover the tools that want a push instead: a launcher that keeps its own account list, a dashboard, a backup. You pick a name for the target, mark profiles with it, and put the command that does the pushing into `settings.yaml`. After that, every `aprofile sync` pushes for you; you never run the target by hand again.

aprofile itself stays out of the pushing business. It learns no tool's format and ships no adapter; the command you configure gets a versioned JSON document on standard input and does whatever the tool needs. The adapter for Corgi's launcher lives in the corgi-extensions repository; a format change there is a `git pull`, not an aprofile release.

The commands below assume `claude/work` exists, as [Get started](getting-started.md) sets up; run them as `./bin/aprofile` from the checkout root.

## Set up a target

1. Name the target and configure its command in `settings.yaml` (in aprofile's config dir, `$XDG_CONFIG_HOME/aprofile`). The command is an argument array, one entry per line:

   ```yaml
   exports:
     corgi:
       - /Users/you/src/corgi-extensions/bin/corgi-aprofile-export
   ```

2. Mark the profiles that should reach the target:

   ```sh
   ./bin/aprofile edit claude/work --export-to corgi
   ./bin/aprofile sync
   ```

3. See what a sync sends, whenever you like:

   ```sh
   ./bin/aprofile export corgi
   ```

   The output is exactly the bytes the automatic run sends: only the profiles marked for `corgi`, each with its label, its absolute config dir and wrapper path, its yolo setting, and its flavors by name, label and effective yolo. Models, efforts and flavor variables stay with the wrapper (it applies them through `APROFILE_FLAVOR`, as [Start a profile in named variants](flavors.md) explains), and no secrets ever appear.

After step 2 you are done: every later `sync` pushes again, including one that changes nothing. Unmark a profile with `--unset-export-to`; clearing the last marker sends the target an empty document, which tells it to drop what aprofile placed. `copy` carries the marker to the new profile.

## When a target misbehaves

A target that fails, is missing or hangs (30 seconds) prints a warning naming the target, its exit status and its output, and the aprofile command still succeeds; the other targets still run. Nothing in aprofile ever fails because a target did.

- `aprofile sync --export corgi` re-runs one target by hand, after a first install or a repair. It rebuilds everything as usual and runs only that target.
- `aprofile doctor` names a profile marked for a target that settings do not configure, and an `exports` entry that is not an argument array (a shell string, for example).
- `aprofile show claude/work` lists the profile's targets, and `sync --json` carries an `export_targets` section with each run's outcome.

For the exact document fields and the guarantees an adapter may rely on (byte-identical documents for unchanged profiles, absolute paths, no markers for other targets), see the contract in `specs/008-corgi-account-inventory/contracts/export-targets.md`. For the Corgi launcher itself, see [Register profiles with Corgi](corgi.md).
