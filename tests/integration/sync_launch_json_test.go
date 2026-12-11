package integration

import (
	"encoding/json"
	"testing"
)

// syncLaunchStep is one config_dir step of sync --json (contracts/cli.md).
type syncLaunchStep struct {
	Action   string `json:"action"`
	Path     string `json:"path"`
	Note     string `json:"note"`
	Mutating bool   `json:"mutating"`
}

// syncSteps runs sync --json with args and returns the config_dir steps of one
// profile, decoded from stdout only.
func (e *env) syncSteps(profileID string, args ...string) []syncLaunchStep {
	e.t.Helper()
	out, errOut, err := e.tryRunSplit(nil, append([]string{"sync", "--json"}, args...)...)
	if err != nil {
		e.t.Fatalf("sync --json %v: %v\n%s\n%s", args, err, out, errOut)
	}
	var res struct {
		Profiles []struct {
			Profile   string `json:"profile"`
			ConfigDir struct {
				Steps []syncLaunchStep `json:"steps"`
			} `json:"config_dir"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		e.t.Fatalf("sync --json %v: %v\n%s", args, err, out)
	}
	for _, p := range res.Profiles {
		if p.Profile == profileID {
			return p.ConfigDir.Steps
		}
	}
	e.t.Fatalf("sync --json %v has no profile %s:\n%s", args, profileID, out)
	return nil
}

func hasStep(steps []syncLaunchStep, want syncLaunchStep) bool {
	for _, s := range steps {
		if s == want {
			return true
		}
	}
	return false
}

// The sync --json launch-step contract (contracts/cli.md): config_dir.steps
// carry action launch-set, launch-replace-user or launch-remove, path the file and
// note the location, all mutating. The first dry run plans against the
// settings.json preparation copies from the default setup (spec 004 FR-021), so
// it names the replaced user entry exactly as the real sync does.
func TestSyncJSONLaunchSteps(t *testing.T) {
	e := newEnv(t)
	e.writeDefaultClaudeSettings(`{"env":{"ANTHROPIC_BASE_URL":"http://user.example"}}`)
	e.run(nil, "add", "claude", "work", "--auth-kind", "oauth-login", "--share", "content",
		"--model", "gw-model", "--endpoint", "http://127.0.0.1:18801")

	set := syncLaunchStep{Action: "launch-set", Path: "settings.json", Note: "env.ANTHROPIC_MODEL", Mutating: true}
	replace := syncLaunchStep{Action: "launch-replace-user", Path: "settings.json", Note: "env.ANTHROPIC_BASE_URL", Mutating: true}
	for _, args := range [][]string{{"--dry-run"}, nil} {
		steps := e.syncSteps("claude/work", args...)
		if !hasStep(steps, set) {
			t.Errorf("sync --json %v lacks %+v:\n%+v", args, set, steps)
		}
		if !hasStep(steps, replace) {
			t.Errorf("sync --json %v lacks %+v:\n%+v", args, replace, steps)
		}
		for _, s := range steps {
			if s.Note == "env.ANTHROPIC_BASE_URL" && s.Action == "launch-set" {
				t.Errorf("sync --json %v plans the user's entry as new: %+v", args, s)
			}
		}
	}

	// The model leaves the profile: its placed entry is removed.
	e.run(nil, "edit", "claude/work", "--model", "")
	remove := syncLaunchStep{Action: "launch-remove", Path: "settings.json", Note: "env.ANTHROPIC_MODEL", Mutating: true}
	for _, args := range [][]string{{"--dry-run"}, nil} {
		if steps := e.syncSteps("claude/work", args...); !hasStep(steps, remove) {
			t.Errorf("sync --json %v lacks %+v:\n%+v", args, remove, steps)
		}
	}
}
