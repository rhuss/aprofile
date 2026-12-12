# Profile basics

<!-- Sources:
aprofile:README.md:3-7,9-21
aprofile:specs/001-aprofile-standalone-profile-cli/spec.md:17-25
aprofile:docs/README.md:13-22,30-38,58,77-85,106,120,197
aprofile:internal/cli/levels.go:14-23,74-83
aprofile:internal/cli/help_sharing.go:45-48,54,133-135
aprofile:internal/config/config.go:38-53
aprofile:specs/003-history-groups/spec.md:26-29,323-329,361-366,504
aprofile:internal/harness/builtin/codex.yaml:143-144
aprofile:internal/harness/builtin/opencode.yaml:88-90
aprofile:internal/cli/list_show.go:278-280,417
aprofile:internal/doctor/doctor.go:248-251
aprofile:go.mod:3
claude-code:README.md:7
codex:README.md:1
opencode:README.md:10
pi:README.md:13-17
-->

## Why this matters

You use Claude Code, Codex, OpenCode, or Pi with more than one account: work and personal, a client, a company gateway, a local model. Switching the configuration directory or a few environment variables by hand can log you in as the wrong person or mix a work conversation into your personal history. aprofile gives every account its own command and its own copy of the configuration directory, and you decide what the profiles share.

This page gives you the terms and the two choices the rest of the End user guide builds on: how much of your usual setup a profile reuses, and whether selected profiles can continue one another's conversations. Read it once, then continue with [Get started](../user/getting-started.md) to create your first profile.

## What a profile is

A **harness** is a coding agent command-line program. aprofile supports four:

- **Claude Code** is an agentic coding tool in your terminal that understands your codebase and helps with coding tasks and Git workflows through natural language.
- **Codex CLI** is a coding agent from OpenAI that runs locally on your computer.
- **OpenCode** is the open source AI coding agent.
- **Pi** is a minimal, extensible agent harness that you customize with extensions, skills, prompt templates, and themes.

A **profile** is one account or configuration of one harness, identified by the harness and a name, such as `claude/work`. A **wrapper** is a small generated launcher on your `PATH`, such as `claude-work`, that starts the harness with the profile's environment. The **default setup** is the harness's own configuration in its usual location, such as `~/.claude`, which you use when you start the harness without a wrapper.

aprofile can reuse parts of the default setup for a profile. Only `aprofile sync` writes wrappers, so after you add, edit, rename, copy, remove, or import a profile, its wrapper stays stale until the next `./bin/aprofile sync`.

## What a share level changes

A **share level** controls how much of the harness's default setup a profile uses. Choose it per profile, according to how closely you want that profile to follow your usual configuration:

| Share level | What it means for you |
| --- | --- |
| `all` | Uses your whole setup live; logins stay private, history too unless grouped. |
| `content` | Uses your instructions and skills; keeps its own settings and hooks. |
| `none` | Shares nothing with your setup; starts clean, with only named hook sets. |

New profiles use `content` unless `default_share` in `<config dir>/aprofile/settings.yaml` sets another default. At every level, logins stay private; history and memory stay private unless you put profiles in a history group. Logs and caches stay private too.

## What stays private

History membership is a separate choice from the share level. A **history group** is a named set of profiles of one harness that share one conversation history. A profile in no group is isolated and keeps its history to itself, which is the default for new profiles. The built-in `home` group uses your default setup as its store, so its members share history with the plain `claude` (or `codex`, `pi`). A group you create keeps its history in aprofile's data directory.

Members share the history entries the harness declares for sharing, and only one copy of a conversation exists on disk: each member's history entry is a link to the group's store. When a member resumes a conversation, it runs with that member's own login, endpoint, and model. Membership doesn't depend on the share level. A `none` profile can join `home` and then shares only its history.

Credentials and other runtime state stay private at every share level and in every group. Settings continue to follow the profile's share level. Copying a profile doesn't copy its history. So two profiles can share setup without sharing conversations, and two profiles can share history while keeping their account details separate. For the membership choices and commands, see [History groups](../user/history-groups.md).

History groups work with Claude Code, Codex CLI, and Pi. OpenCode stores sessions and logins in one database, so it doesn't support them. Running the same conversation through two group members at once can interleave its transcript, and a history group doesn't convert conversations between different harnesses.

Codex CLI and OpenCode also read skills from `~/.agents/skills`, and OpenCode also reads `~/.claude/skills`. Those locations are outside the harness's configuration directory, so no share level can isolate them. `./bin/aprofile show` and `./bin/aprofile doctor` report them.

aprofile runs on Linux and macOS and builds from source with Go <!-- guide:attr aprofile-go-minimum -->1.24.0<!-- /guide:attr --> or newer.

Continue with [Get started](../user/getting-started.md) to create your first profile, or [Compare share levels](../user/share-levels.md) for the settings, plugin, and hook details.
