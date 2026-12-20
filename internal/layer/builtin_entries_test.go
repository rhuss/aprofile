package layer_test

import (
	"testing"

	"github.com/rhuss/aprofile/internal/harness"
	"github.com/rhuss/aprofile/internal/layer"
)

// Entries other tools and newer harness versions leave in profile config dirs,
// seen on disk on 2026-12-20: Corgi's hook integration (lock and settings backup),
// Claude Code's interrupted .claude.json writes, and Codex's usage counters and
// auth lock. Classified so sync and doctor stop reporting them as unclassified.
func TestBuiltinCorgiAndUsageEntries(t *testing.T) {
	set, err := harness.LoadBuiltins()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		harness, entry string
		want           harness.Layer
	}{
		{"claude", ".corgi-hooks.lock", harness.LayerState},
		{"claude", "settings.json.corgi-backup", harness.LayerState},
		{"claude", ".claude.json.tmp.11392.b41b8f6b699d", harness.LayerState},
		{"codex", ".corgi-hooks.lock", harness.LayerState},
		{"codex", "settings.json.corgi-backup", harness.LayerState},
		{"codex", "mention_usage.json", harness.LayerState},
		{"codex", "mention_usage.lock", harness.LayerState},
		{"codex", "slash_command_usage.json", harness.LayerState},
		{"codex", "slash_command_usage.lock", harness.LayerState},
		{"codex", "auth.json.lock", harness.LayerCredentials},
	}
	for _, c := range cases {
		d, ok := set.Get(c.harness)
		if !ok {
			t.Fatalf("%s not loaded", c.harness)
		}
		r := layer.Classify(d, c.entry)
		if r.Unclassified || r.Layer != c.want {
			t.Errorf("%s %s = %q (unclassified %v), want %q", c.harness, c.entry, r.Layer, r.Unclassified, c.want)
		}
	}
	// The temp-file glob must not swallow the real file.
	claude, _ := set.Get("claude")
	if r := layer.Classify(claude, ".claude.json"); r.Layer != harness.LayerMixed {
		t.Errorf(".claude.json = %q, want mixed", r.Layer)
	}
}
