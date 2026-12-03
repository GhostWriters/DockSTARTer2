package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
)

// TestPromptInsOvrRegionCoversTheLabel checks the prompt dialog's INS/OVR
// region covers the label and its tees where they're drawn.
func TestPromptInsOvrRegionCoversTheLabel(t *testing.T) {
	m := newPromptDialogModel("Spinner Speed", "Enter frame speed", false, func(string, bool) tea.Msg { return nil }, console.PromptValue{Initial: "120"})
	m.SetSize(80, 30)
	m.SetFocused(true)
	view := m.ViewString()
	rows := strings.Split(view, "\n")
	found := false
	for _, r := range m.GetHitRegions(0, 0) {
		if !strings.HasSuffix(r.ID, "."+displayengine.IDInsOvr) {
			continue
		}
		found = true
		row := []rune(ansi.Strip(rows[r.Y]))
		i := strings.Index(string(row), "INS")
		col := len([]rune(string(row)[:max(i, 0)]))
		t.Logf("region %q x=%d w=%d y=%d; row %q; INS at %d", r.ID, r.X, r.Width, r.Y, string(row), col)
		if i < 0 || r.X != col-1 || r.Width != 5 {
			t.Errorf("region columns %d-%d, label drawn at %d-%d", r.X, r.X+r.Width-1, col-1, col+3)
		}
	}
	if !found {
		t.Fatal("no INS/OVR region")
	}
}
