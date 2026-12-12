# Guide spec: aprofile User Guide

<!-- Sources:
aprofile:README.md:5-7,9-21,23-42
aprofile:internal/cli/group.go:54-62
aprofile:internal/history/store.go
aprofile:internal/layer/plan.go
aprofile:internal/harness/builtin/claude.yaml
aprofile:internal/harness/builtin/codex.yaml
aprofile:internal/harness/builtin/opencode.yaml
aprofile:internal/harness/builtin/pi.yaml
aprofile:specs/003-history-groups/spec.md:329,365,434,457,504
aprofile:specs/004-corgi-integration/spec.md:1-16
aprofile:brainstorm/001-aprofile-standalone-profile-cli.md:20
aprofile:go.mod:1-3
claude-code:README.md:7
codex:README.md:1
opencode:README.md:10
pi:README.md:13-17
url:https://github.com/rhuss/aprofile
-->

## Why

### Problem

You use Claude Code, Codex, OpenCode, or Pi with more than one account (work and personal, a client, a company gateway, a local model), and switching the configuration directory or a few environment variables by hand can log you in as the wrong person or mix a work conversation into your personal history. (Source: `aprofile:README.md:5`.)

### Outcome

Every account gets its own command, such as `claude-work` or `claude-personal`, with its own copy of the configuration directory, and you decide per profile what the profiles share and whether selected profiles can continue one another's conversations. (Source: `aprofile:README.md:5-7`.)

### Use cases

- **Two accounts on one machine.** Work and personal profiles each sign in on first start and keep their own history, while a profile joined to the built-in `home` group can resume conversations started with plain `claude`. (Source: `aprofile:README.md:9-21`.)
- **A company endpoint for a team.** A profile reaches the company gateway with a token from your environment and a team model, and a `work` group lets work profiles continue one another's conversations apart from your personal ones. (Source: `aprofile:README.md:23-42`.)
- **A tool that starts the harness from its folder.** aprofile writes the launch settings the harness can read from the folder, so a launcher that knows only the folder, such as Corgi, starts the same profile without the wrapper. (Source: `aprofile:specs/004-corgi-integration/spec.md:1-16`.)

### Components

- aprofile gives every account of a coding tool its own configuration directory and a command to start it. (Source: `aprofile:README.md:5`.)
- Claude Code is a coding tool in your terminal that understands your codebase and helps with coding through natural language. (Source: `claude-code:README.md:7`.)
- Codex CLI is OpenAI's coding agent that runs locally on your computer. (Source: `codex:README.md:1`.)
- OpenCode is an open source AI coding agent. (Source: `opencode:README.md:10`.)
- Pi is a minimal, extensible agent harness you can customize with extensions, skills, prompt templates, and themes. (Source: `pi:README.md:13-17`.)

### Fit

aprofile prepares a launcher for each profile and the profile's configuration from its share level, and the launcher starts the harness with the profile's login, endpoint, and model. A history group links the history entries the harness marks for sharing, so members can continue one another's conversations while logins stay private. (Source: `aprofile:internal/cli/group.go:54-62`; `aprofile:internal/layer/plan.go`; `aprofile:internal/history/store.go`; `aprofile:specs/003-history-groups/spec.md:457`.)

### Why this combination

You can keep unrelated accounts separate while letting selected profiles continue one another's conversations, and group membership is independent of the share level, so each choice stays meaningful on its own. (Source: `aprofile:specs/003-history-groups/spec.md:365`; `aprofile:README.md:5-7`.)

### Status and limits

aprofile runs on Linux and macOS and builds from source with Go <!-- guide:attr aprofile-go-minimum -->1.24.0<!-- /guide:attr --> or newer. History groups are supported for Claude Code, Codex, and Pi; OpenCode does not support them. Running one conversation through two members at once can interleave its transcript, and a history group does not convert conversations between harnesses. (Source: `aprofile:brainstorm/001-aprofile-standalone-profile-cli.md:20`; `aprofile:go.mod:1-3`; `aprofile:specs/003-history-groups/spec.md:329,434,504`.)

## The guide

### Purpose

Help End users build aprofile from source, create and launch profiles through their wrappers, choose share levels and history groups, manage profiles and hook sets, start profiles in named variants, register them with folder-based launchers such as Corgi, and look up command syntax.

### Persona and journey

- **End user**: learns what a profile separates, builds aprofile from source, creates and syncs a profile, launches its wrapper, chooses a share level and history group, manages profiles and hook sets, starts named variants, registers a profile with a folder-based launcher such as Corgi, and uses `show` or `doctor` to inspect problems.

### Sections and pages

#### Overview

- `docs/README.md` is the start page. It carries the Why card, defines aprofile and each named coding tool from its own pinned source, explains how the wrapper and profile fit together, and links readers to setup and reference pages.
- `docs/overview/profile-basics.md` is the overview section page. It explains the terms profile, harness, default setup, wrapper, and share level, then introduces the three share levels and the data that remains private at each level, including how history stays private unless profiles join a group.

#### End user guide

- `docs/user/getting-started.md` is the End user entry page. It starts with the outcome for this persona, then shows the supported build-from-source path, profile creation with an auth reference, `sync`, and launching a generated wrapper.
- `docs/user/share-levels.md` helps the reader choose `all`, `content`, or `none`. It explains what each level shares, what always stays private, the launch settings each level leaves in the profile folder, and the documented differences and limits across supported tools.
- `docs/user/history-groups.md` explains how profiles of one harness can share conversation history through `home` or a custom group, or keep history isolated without group membership. It covers the relationship between history membership and share levels, supported harnesses, and the known limits.
- `docs/user/manage-profiles.md` covers listing and inspecting profiles, signing in, editing and renaming, removal and its `--purge` confirmation, copying profiles, MCP servers, hook sets, and running `sync` after changes.
- `docs/user/flavors.md` explains flavors, named launch variants chosen at start with `APROFILE_FLAVOR`, and the per-profile yolo setting. It covers adding and starting a flavor, turning yolo on, managing flavors, the wrapper-only behavior, the unknown-name exit, and the steps after an upgrade.
- `docs/user/troubleshooting.md` uses `show` and `doctor` to inspect stale wrappers, PATH problems, missing harness binaries, unresolved references, unclassified entries, and the profile that owns a session. It gives only fixes supported by the pinned aprofile source.
- `docs/user/corgi.md` explains how a folder-based launcher such as Corgi starts a profile from its config folder without the wrapper. It covers checking a folder's launch status, registering profiles with `corgi account add`, what the folder blocks from the launching environment, what stays with the wrapper, and the known differences.

#### Reference

- `docs/reference/commands.md` is a concise command index for the End user. It groups profile, sharing, hook, MCP, flavor, feature, and diagnostic commands and points to the harness-specific documentation where appropriate.

### Diagrams

No diagrams are planned. The profile setup path is short enough to explain with numbered steps, and the share-level and history-group differences fit in tables.

### Experimental content

The baseline contains no change requests, so the guide has no experimental sections.

### Internal part

The internal part is disabled. The guide ships no internal module and contains no confidential claims.

### Sources

The guide pins this checkout and the four upstream sources that define the supported coding tools. The local source field remains `../..`; the public repository is [github.com/rhuss/aprofile](https://github.com/rhuss/aprofile). The pins in the table come from the baseline through generated attributes, so no commit is typed into the page.

| ID | Repository | Commit |
|---|---|---|
| `aprofile` | local checkout `../..` | <!-- guide:attr aprofile-commit -->4a743a4b404f049f8ea6f0c22fc3cbdef8e85c9f<!-- /guide:attr --> |
| `claude-code` | `anthropics/claude-code` | <!-- guide:attr claude-code-commit -->0ed94698aa0aeee471465fc9c867c2e8434c4d68<!-- /guide:attr --> |
| `codex` | `openai/codex` | <!-- guide:attr codex-commit -->748ab55ca7de0b647d9a7a9d9a8e70e00f28666d<!-- /guide:attr --> |
| `opencode` | `anomalyco/opencode` | <!-- guide:attr opencode-commit -->da8c0211f7c00afbf1dd96e629801fe84d205541<!-- /guide:attr --> |
| `pi` | `earendil-works/pi` | <!-- guide:attr pi-commit -->6e2222a8dda06e3d69fad46d630f152f5873567a<!-- /guide:attr --> |

No additional inputs were registered.

### Open questions

No content questions are open. The weekly drift workflow is committed at the parent repository's `.github/workflows/guide-drift.yml`, because GitHub discovers workflows only at the repository root.
