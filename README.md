# aprofile

Give each account and endpoint of your coding agents its own command.

Claude Code, Codex, OpenCode and pi each keep their login, settings and history in a single directory. If you use one of them with more than one account (work and personal, a client, a company gateway, a local model), you probably switch that directory or a few environment variables by hand. Pick the wrong one and you are logged in as the wrong person, or you find a work conversation in your personal history. aprofile gives every account its own copy of that directory and a command to start it, and you decide what the profiles share.

Profiles and groups are named `<harness>/<name>`, for example `claude/work`; `aprofile add` takes the two parts as separate words.

## Two accounts on one machine

```sh
# Create a profile for each account; each one signs in on first start
aprofile add claude/work --auth-kind oauth-login
aprofile add claude/personal --auth-kind oauth-login --group home   # join the built-in "home" group: share history with plain claude

# Write the launcher commands (claude-work, claude-personal) and put them on your PATH
aprofile sync

claude-work       # work account, with its own conversation history
claude-personal   # personal account; can resume conversations started with plain claude
```

## A company endpoint for your team

Each developer runs the same few commands once:

```sh
# A profile that talks to the company gateway with a token from your environment
aprofile add claude/corp --endpoint https://llm.example.com \
  --auth-kind auth-token --auth-key env:CORP_LLM_TOKEN --model team-default

# Optional: a "work" group, so corp and your other work profiles (say, a client
# account) continue each other's conversations, apart from your personal ones
aprofile group create claude/work
aprofile edit claude/corp --group work
aprofile sync

claude-corp       # company endpoint and model; shares history with work profiles only
claude-corp --model other-model   # one run with another model (exported variables never override a profile)
```

Logins always stay inside their profile. Per profile, you choose whether instructions, skills and settings come from your normal setup or stay separate. The guide below explains the details.

<!-- guide:begin -->
<!-- Generated from docs/guide/docs/README.md up to guide:end. Edit that file and
     run make -C docs/guide readme from the repository root. The text above
     guide:begin is hand-written and kept as it is. -->

# aprofile User Guide

<!-- Sources:
why:problem@f317daab
why:outcome@09ea6b7f
why:use-cases@17ff2fb7
aprofile:README.md:3-9,11-21,23-42
aprofile:internal/cli/group.go:54-62
aprofile:internal/cli/levels.go:14-21
aprofile:internal/cli/ui.go:17-27
aprofile:internal/cli/features.go:41-55
aprofile:specs/006-profile-features/spec.md:10
aprofile:internal/launch/plan.go:41-77
aprofile:specs/004-corgi-integration/spec.md:1-26
aprofile:specs/003-history-groups/spec.md:504
aprofile:go.mod:3
aprofile:docs/README.md:30-38,58,69,75-77,120,197
aprofile:.goreleaser.yaml:12-49
aprofile:.github/workflows/release.yml:1-28
claude-code:README.md:7
codex:README.md:1
opencode:README.md:10
pi:README.md:13-17
-->

You use Claude Code, Codex, OpenCode, or Pi with more than one account: work and personal, a client, a company gateway, a local model. Each of these tools keeps its login, settings, and history in its own configuration location or locations, so you probably switch that location or a few environment variables by hand. Pick the wrong one and you're logged in as the wrong person, or you find a work conversation in your personal history.

aprofile gives every account its own command, such as `claude-work` or `claude-personal`, with its own copy of the configuration directory. You decide per profile what the profiles share, and whether selected profiles can continue one another's conversations.

## Start here

Start here if you are an End user: [Get started](docs/guide/docs/user/getting-started.md) builds aprofile from source and launches your first profile.

The guide has three sections. Overview explains the concepts behind profiles and sharing, the End user guide walks you through the tasks, and the Reference lists the commands.

## Use cases

**Two accounts on one machine.** You need a work and a personal Claude Code account. Create both, join the personal one to the built-in `home` group, and write the launchers:

```sh
./bin/aprofile add claude/work --auth-kind oauth-login
./bin/aprofile add claude/personal --auth-kind oauth-login --group home
./bin/aprofile sync
```

Each profile signs in on first start and keeps its own history. `claude-personal` can resume conversations you started with plain `claude`.

**A company endpoint for a team.** Your team talks to a company gateway, and each developer runs the same few commands once. A profile takes the endpoint, a token from your environment, and a team model:

```sh
./bin/aprofile add claude/corp --endpoint https://llm.example.com \
  --auth-kind auth-token --auth-key env:CORP_LLM_TOKEN --model team-default
```

A `work` group then lets work profiles continue one another's conversations apart from your personal ones:

```sh
./bin/aprofile group create claude/work
./bin/aprofile edit claude/corp --group work
./bin/aprofile sync
```

**A tool that starts the harness from its folder.** Corgi, a terminal agent manager, and similar tools start an agent by setting only the harness's configuration folder. aprofile writes the launch settings the harness can read from that folder, so the tool starts the same profile without the wrapper. [Register profiles with Corgi](docs/guide/docs/user/corgi.md) explains the setup.

## What the parts are

aprofile is a command-line tool that gives every account of a coding tool its own configuration directory and a command to start it. This guide calls a supported coding agent command-line program a **harness**. A **profile** is one account or configuration of one harness, identified by the harness and a name, such as `claude/work`. A **wrapper** is the launcher aprofile creates for a profile, such as `claude-work`.

The guide covers four harnesses:

- **Claude Code** is a coding tool in your terminal that understands your codebase and helps you code through natural language.
- **Codex CLI** is a coding agent from OpenAI that runs locally on your computer.
- **OpenCode** is the open source AI coding agent.
- **Pi** is a minimal, extensible agent harness that you can customize with extensions, skills, prompt templates, and themes.

## How they fit and why together

You create profiles, then run `./bin/aprofile sync` to prepare each profile's configuration and write its wrapper. A wrapper is a self-contained launcher: at launch it needs only a POSIX shell and the harness binary. It starts the harness with the profile's login, endpoint, and model, where the profile sets them. Each profile's share level controls how much of the harness's default setup it reuses.

Only `./bin/aprofile sync` writes or removes wrappers, so after `add`, `edit`, `rename`, `copy`, `remove`, or `import`, the affected wrappers are stale until the next `./bin/aprofile sync`.

History is separate from the share level. A profile in no history group keeps its history to itself, which is the default for new profiles. Put profiles of the same harness in a history group and they can resume one another's conversations, while logins stay private. Group membership selects history; the share level keeps controlling setup reuse.

This combination lets you keep unrelated accounts separate and still let selected profiles continue one another's conversations. Group membership doesn't depend on the share level, so each choice stays meaningful on its own.

`./bin/aprofile features` turns a harness capability such as telemetry or the Auto-mode decision log on or off for one profile. The [Command reference](docs/guide/docs/reference/commands.md) documents it.

## Ways to run it

Choose a share level for how much of your normal setup a profile reuses:

- `all` uses your whole setup live; logins stay private, and history too unless grouped.
- `content` uses your instructions and skills and keeps its own settings and hooks.
- `none` shares nothing with your setup and starts clean, with only named hook sets.

Then choose history separately: leave the profile out of a group to keep its history isolated, or join a same-harness group to share its conversations. [Compare share levels](docs/guide/docs/user/share-levels.md) and [learn about history groups](docs/guide/docs/user/history-groups.md) before choosing.

You can manage profiles with `./bin/aprofile` commands or use `./bin/aprofile ui` to browse and edit them. The same operations are available for scripts.

## Status and limits

aprofile runs on Linux and macOS. Releases are built for both platforms as tar.gz archives with checksums, and a Homebrew formula is published to the `rhuss/homebrew-tap` repository. Building from source requires Go <!-- guide:attr aprofile-go-minimum -->1.24.0<!-- /guide:attr --> or newer. [Get started](docs/guide/docs/user/getting-started.md) has the build steps.

History groups are supported for Claude Code, Codex CLI, and Pi. OpenCode keeps sessions and logins in one database, so it doesn't support history groups. Resuming the same conversation in two profiles at once can interleave its transcript, so resume a conversation in one profile at a time. A history group doesn't convert conversations between harnesses.

## Where to go next

- **End user:** [Get started](docs/guide/docs/user/getting-started.md) to build aprofile from source and launch your first profile.
- Read [Profile basics](docs/guide/docs/overview/profile-basics.md) for the concepts behind profiles and sharing.
- Compare [share levels](docs/guide/docs/user/share-levels.md), then configure [history groups](docs/guide/docs/user/history-groups.md) if selected profiles should share conversations.
- Manage existing accounts with [Manage profiles](docs/guide/docs/user/manage-profiles.md).
- Start a profile in [named variants](docs/guide/docs/user/flavors.md), or register it with [Corgi](docs/guide/docs/user/corgi.md).
- Diagnose problems with [Troubleshoot profiles](docs/guide/docs/user/troubleshooting.md).
- Look up syntax in the [Command reference](docs/guide/docs/reference/commands.md), including `./bin/aprofile features`.
- Use the [table of contents](docs/guide/docs/SUMMARY.md) to follow the guide in order.

This guide describes the sources pinned on <!-- guide:attr baseline-date -->2026-12-12<!-- /guide:attr -->: <!-- guide:attr baseline-sources -->aprofile 52d763d, claude-code ec74d79, codex 640a5d9, opencode ea5c269, pi e3cbc23<!-- /guide:attr -->.

## Project information

[Project details and licensing](docs/README.md).
<!-- guide:end -->
