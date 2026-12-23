# Get started

<!-- Sources:
aprofile:README.md:3-5,11-21,82,84,86,90
url:https://github.com/rhuss/aprofile
aprofile:go.mod:1-3
aprofile:Makefile:9-10
aprofile:.goreleaser.yaml:3-52
aprofile:.github/workflows/release.yml:3-28
aprofile:internal/profile/profile.go:29-31
aprofile:internal/cli/add.go:48-87,139-163,227-228
aprofile:internal/cli/output.go:120-143
aprofile:internal/cli/list_show.go:332-352,800-825
aprofile:internal/cli/login.go:24-34,75-134
aprofile:internal/cli/sync.go:69-89,143
aprofile:internal/cli/history_groups.go:85-96
aprofile:internal/harness/builtin/claude.yaml:64-78,109-112
aprofile:internal/secret/secret.go:84-106,142-146
aprofile:internal/secret/render.go:8-60
aprofile:internal/wrapper/wrapper.go:1-12,420-443
claude-code:README.md:7
-->

aprofile is a command-line tool for managing named accounts or configurations of coding harnesses. Claude Code is a coding tool that runs in your terminal and works on your codebase. A profile is one account or configuration of one harness, identified by the harness and a name. A wrapper is the named launcher aprofile creates for a profile.

This walkthrough builds aprofile, creates the `claude/work` profile, and launches its `claude-work` wrapper. Named launchers free you from switching configuration directories by hand. The profile's history stays private while it belongs to no history group.

The commands below assume you are in the aprofile repository checkout root. Run manager commands as `./bin/aprofile`; launch profile wrappers such as `claude-work` directly.

## Build aprofile

Clone the repository and build aprofile from source. The build requires Go <!-- guide:attr aprofile-go-minimum -->1.24.0<!-- /guide:attr --> or newer and `make`.

The repository also ships release packaging. GoReleaser builds aprofile for macOS and Linux on amd64 and arm64, publishes `tar.gz` archives with a SHA-256 checksum file, and publishes a Homebrew formula to the `rhuss/homebrew-tap` tap. A GitHub Actions workflow runs GoReleaser when a release is created. This walkthrough uses the source build.

1. Clone the repository and enter its directory.

   ```sh
   git clone https://github.com/rhuss/aprofile.git
   cd aprofile
   ```

   Check: the checkout contains the Go module, build file, and command source.

   ```sh
   test -f go.mod && test -f Makefile && test -d cmd/aprofile
   ```
   <!-- expect: exit 0 -->

2. Check that Go meets the version in the module, then build aprofile.

   ```sh
   go version
   make build
   ```

   Check: the build creates `./bin/aprofile`, which prints its version, commit and build time.

   ```sh
   ./bin/aprofile --version
   ```
   <!-- expect: exit 0 -->

## Create a profile

Claude Code defines four authentication kinds. `api-key`, `auth-token`, and `oauth-token` use secret references; `oauth-login` runs Claude Code's interactive login flow. This example uses `oauth-token` with an environment reference. Keep the secret value out of the command and the profile settings.

1. Install Claude Code and make its `claude` command available on `PATH`.

   Check: your shell can find Claude Code.

   ```sh
   command -v claude
   ```
   <!-- expect: exit 0 -->

2. Export the token in the shell that will run the wrapper. The value stays in your shell environment; do not paste it into the aprofile command.

   ```sh
   export WORK_TOKEN='your-token'
   ```

   Check: a child shell can read a nonempty value without printing it.

   ```sh
   sh -c 'test -n "${WORK_TOKEN:-}"'
   ```
   <!-- expect: exit 0 -->

3. Create the `work` profile with `env:WORK_TOKEN`, a reference to that variable. A profile reference is one argument in the `<harness>/<name>` form.

   ```sh
   ./bin/aprofile add claude/work --label "Work" --color blue --icon W \
     --auth-kind oauth-token --auth-key env:WORK_TOKEN
   ```

   `--auth-key` accepts only `env:NAME` or `file:/absolute/path`; aprofile rejects any other value. If you leave the key out, `aprofile add` opens an interactive form on a terminal and fails off a terminal, naming the missing flag. At launch, the wrapper resolves the reference and stops before starting Claude Code when the variable is unset or empty.

   Check: the displayed auth reference resolves. The output shows the reference, not its secret value.

   ```sh
   ./bin/aprofile show claude/work
   ```
   <!-- expect: contains "work" and contains "resolves" -->

Claude Code's other authentication kind, `oauth-login`, needs no reference. It runs the harness's interactive login flow. `./bin/aprofile login claude/work` writes the launch settings the profile folder can hold, then starts that flow with the profile environment. A profile with this kind signs in on its first start.

## Sync and launch

Run `sync` to prepare the profile configuration, write its wrapper, write the launch settings the profile folder can hold, and put aprofile's bin directory on `PATH`. Changes to a profile can leave wrappers stale until you run `./bin/aprofile sync` again.

1. Sync the profile.

   ```sh
   ./bin/aprofile sync
   ```

   If sync adds aprofile's bin directory to a shell startup file, open a new shell to apply the PATH change. If it prints manual PATH instructions, follow them.

   Check: your shell finds the profile wrapper.

   ```sh
   command -v claude-work
   ```
   <!-- expect: exit 0 -->

2. Confirm the exported token remains available in the shell where you launch the wrapper.

   If you opened a new shell after `sync`, export `WORK_TOKEN` again first: shell exports do not carry over to a new terminal.

   Check: a child shell can read the same nonempty value.

   ```sh
   sh -c 'test -n "${WORK_TOKEN:-}"'
   ```
   <!-- expect: exit 0 -->

3. Start Claude Code through the profile wrapper.

   ```sh
   claude-work
   ```

   Check: Claude Code starts in your terminal. This check is interactive. The wrapper replaces itself with Claude Code and passes your arguments through.

After the first launch works, continue with [Compare share levels](share-levels.md), then [Share conversation history with a group](history-groups.md). You can later [manage profiles](manage-profiles.md), [troubleshoot problems](troubleshooting.md), or look up syntax in the [command reference](../reference/commands.md). A new profile starts isolated, with its history to itself.
