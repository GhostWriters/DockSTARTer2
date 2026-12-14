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

// TestContextMenuDisabledMarker checks a disabled item is marked in the
// first column and an enabled one isn't.
func TestContextMenuDisabledMarker(t *testing.T) {
	m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Copy"},
		{Label: "Cut", Disabled: true},
	})
	marker := lockedMarkerAscii
	if GetActiveContext().LineCharacters {
		marker = lockedMarker
	}
	view := ansi.Strip(m.ViewString())
	if !strings.Contains(view, marker+"Cut") {
		t.Errorf("no %q before the disabled item in:\n%s", marker, view)
	}
	if strings.Contains(view, marker+"Copy") {
		t.Errorf("the enabled item is marked in:\n%s", view)
	}
}
