package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestContextMenuIndent checks an indented item's label and description
// both start Indent columns in, and the menu widens to fit them.
func TestContextMenuIndent(t *testing.T) {
	m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Options", SubLabel: "Customize"},
		{Label: "Appearance", SubLabel: "Themes and Display", Indent: 2},
	})
	view := ansi.Strip(m.ViewString())
	for _, want := range []string{"   Appearance", "   Themes and Display"} {
		if !strings.Contains(view, want) {
			t.Errorf("no %q in:\n%s", want, view)
		}
	}
	if m.menuW < 2+len("Themes and Display") {
		t.Errorf("menu %d wide; want room for the indented description", m.menuW)
	}
}
