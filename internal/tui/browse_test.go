package tui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// Spec 007 T040: the browse view reaches a profile's flavors with f.

func TestBrowseFlavorsAction(t *testing.T) {
	m := browseModel{rows: sortRows(sampleRows)}
	if !strings.Contains(m.View(), "f flavors") {
		t.Errorf("key help lacks the flavors action:\n%s", m.View())
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	next, cmd := next.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	res := next.(browseModel).result
	if res.Action != ActionFlavors || res.Selected == nil || res.Selected.Harness != "claude" || res.Selected.Name != "work" {
		t.Errorf("result = %+v (selected %+v), want flavors of claude/work", res, res.Selected)
	}
	if cmd == nil {
		t.Error("f must end the browse view so the CLI can run the action")
	}
}

// The flavor menu offers adding a flavor and editing or removing each one.
func TestFlavorMenuChoices(t *testing.T) {
	got := flavorMenuChoices([]string{"deep", "quick"})
	want := []FlavorChoice{
		{Action: FlavorAdd},
		{Action: FlavorEdit, Name: "deep"}, {Action: FlavorRemove, Name: "deep"},
		{Action: FlavorEdit, Name: "quick"}, {Action: FlavorRemove, Name: "quick"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("choices = %+v, want %+v", got, want)
	}
	if got := flavorMenuChoices(nil); !slices.Equal(got, []FlavorChoice{{Action: FlavorAdd}}) {
		t.Errorf("choices without flavors = %+v", got)
	}
	for _, c := range want {
		if c.Label() == "" {
			t.Errorf("choice %+v has no label", c)
		}
	}
}
