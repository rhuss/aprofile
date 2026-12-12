# Brainstorm: Flavors that pin Claude Code's model tiers

**Date:** 2026-12-12
**Status:** idea

## Problem Framing

A gateway profile, such as the private enMaaS setup, has to pin every model tier Claude Code uses, not only the main model. Claude Code asks for its own default models for the opus, sonnet, haiku and fable tiers and for subagents, and a gateway that serves only `rits/...` models does not have them. The working enMaaS profiles therefore set five variables next to the model:

- `ANTHROPIC_DEFAULT_OPUS_MODEL`, `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_DEFAULT_HAIKU_MODEL`, `ANTHROPIC_DEFAULT_FABLE_MODEL`
- `CLAUDE_CODE_SUBAGENT_MODEL`

The goal was one Claude profile per endpoint with one flavor per model (`claude/enmaas` with flavors `glm` and `deepseek`), as Codex and Pi now have. That fails: all five variables are in `claude.yaml`'s `launch_clear` list, and `flavor add` refuses every `launch_clear` name ("managed by aprofile for this profile (launch_clear); a flavor cannot set it"). A flavor can change only the main model (through `--model`), so a DeepSeek flavor would run subagents and the other tiers on whatever the profile pins.

Workaround in place since 2026-12-12: two Claude profiles without flavors, `claude/enmaas-glm` and `claude/enmaas-deepseek`, each fully pinned.

## Why the restriction exists

The tier variables are in `launch_clear` so that a nested start never inherits another profile's pins: every wrapper clears them before it sets the profile's own values. Spec 007 then reserves every `launch_clear` name for the profile, together with the model, endpoint and auth variables, so that a flavor can never switch the provider or the endpoint.

Allowing a flavor to set a tier pin keeps that protection: the wrapper still clears the inherited value first and sets the flavor's value afterwards, and `APROFILE_FLAVOR_VARS` names it for nested starts.

## Constraint: the folder wins over the flavor

Claude Code applies the `env` block of the profile's `settings.json` over exported variables (spec 007 FR-021, the flavor notes in `show`). A tier pin the profile sets itself is folder-carried, so a flavor's exported value for the same name would silently lose. aprofile already refuses flavor variables that the profile sets, and reports other overlaps, so the tier pins can only work in flavors when the profile itself sets none of them.

That leaves a gap: a start without a flavor runs unpinned.

## Direction

1. **Narrow lift.** Let a flavor set `launch_clear` names other than the harness's own model and endpoint variables (`model_var`, `endpoint_var`). `ANTHROPIC_MODEL` and `ANTHROPIC_BASE_URL` stay reserved: the flavor model already travels as `--model`, and the endpoint rule ("a flavor never switches the provider or the endpoint") stays simple to explain.
2. **Start flavor.** An optional per-profile setting (for example `start_flavor: glm`) that the wrapper applies when `APROFILE_FLAVOR` is unset or empty, so every start of a flavor-pinned profile is fully pinned. `APROFILE_FLAVOR=default` keeps meaning "no flavor overrides".

With both, `claude/enmaas` holds the gateway endpoint, the key and the model-independent variables, and the flavors `glm` and `deepseek` each hold their model and its five pins.

## Alternatives considered

- **Lift every `launch_clear` name.** Rejected: it would let a flavor set the endpoint variable and blur the provider rule.
- **Pass flavor variables as a settings overlay** (`claude --settings '{"env": {...}}'`), which beats the folder like `--model` does. This would also let a profile keep default pins that a flavor overrides, but it is Claude-specific, depends on how Claude Code merges `--settings` with the user settings, and adds a second path for flavor variables. Worth revisiting if a start flavor proves insufficient.
- **A harness field for tier variables that follow the flavor model** (the wrapper sets all five to the flavor's model). Simple for the gateway case, but it hides five variables behind one setting and cannot express different models per tier.

## Related: Pi flavors

The built-in `pi.yaml` declares no `model_arg`, `flavor_model_arg` or `effort_arg`, so Pi profiles take no model and no flavors. Pi accepts `--model <provider>/<id>` and `--thinking <level>`, and a local `harnesses.d/pi.yaml` override with those fields works: `pi/enmaas` now has a model and the flavors `glm` and `deepseek`. The built-in definition could declare them, with `effort_values` `off, minimal, low, medium, high, xhigh, max`.

The same override classifies `agent/models.json` as `owned`, where Pi keeps custom providers; the built-in definition leaves it unclassified.

## Related: OpenCode flavors

OpenCode 2.5.1 takes no `--model` on its main command (only `opencode run -m`), so a `model_arg` would break interactive starts. `opencode/enmaas` gets its flavors another way:

- The provider and the default model live in the profile's own `opencode.json` (a mixed file, never linked), with the key read through OpenCode's `{file:...}` substitution.
- Each flavor sets `OPENCODE_CONFIG_CONTENT` to `{"model":"<provider>/<id>"}`, inline config that OpenCode merges over the file.
- The profile's `opencode.json` sets `server.standalone: true`. Without it, a start hands the session to the profile's background service, which was started with an earlier environment and ignores the flavor's variable (tested: the deepseek flavor still answered with GLM until the service was stopped and standalone was set).

Options for aprofile:

- Document this as the OpenCode recipe for model flavors.
- Let the OpenCode definition declare a flavor model variable (for example `flavor_model_env: OPENCODE_CONFIG_CONTENT` with a `{"model":"{model}"}` template), so `flavor add --model` works for OpenCode as it does for the other harnesses.
- Have `sync` or `doctor` warn when an OpenCode profile has flavors but its `opencode.json` does not set `server.standalone`, because the flavors then apply only while no background service runs.

## Open Questions

- Does the start flavor belong in the profile file, in the registry and the `APROFILE_*` contract (Corgi shows flavors), or both?
- Should `flavor add` refuse a tier pin when the profile sets a different value at the profile level, or report it like a folder overlap?
- Does `copy` carry a start flavor across harnesses, or drop it with the flavors (spec 007 FR-023)?
- Constitution: spec 007's rule that a flavor cannot use a name aprofile manages needs an amendment naming the allowed `launch_clear` names.
