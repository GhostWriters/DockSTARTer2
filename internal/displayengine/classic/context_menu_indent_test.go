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
// first column, before its bracket slot, and an enabled one isn't.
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
	if !strings.Contains(view, marker+" Cut") {
		t.Errorf("no %q before the disabled item in:\n%s", marker, view)
	}
	if strings.Contains(view, marker+" Copy") {
		t.Errorf("the enabled item is marked in:\n%s", view)
	}
}

// TestContextMenuBrackets checks the focused label, indented or not, is
// bracketed when Menu Brackets is on, and the menu is as wide either way.
func TestContextMenuBrackets(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	items := []ContextMenuItem{{Label: "Options"}, {Label: "Appearance", Indent: 2}}

	cfg := currentConfig
	cfg.Appearance.Local.MenuBrackets = false
	InitStyles(cfg)
	off := NewContextMenuModel(0, 0, 80, 24, items)
	open, closeCh := bracketGlyphs(GetActiveContext())
	if view := ansi.Strip(off.ViewString()); strings.Contains(view, open+"Options"+closeCh) {
		t.Errorf("brackets with Menu Brackets off in:\n%s", view)
	}

	cfg.Appearance.Local.MenuBrackets = true
	InitStyles(cfg)
	on := NewContextMenuModel(0, 0, 80, 24, items)
	if on.menuW != off.menuW {
		t.Errorf("menu %d wide with brackets, %d without; want the same", on.menuW, off.menuW)
	}
	if view := ansi.Strip(on.ViewString()); !strings.Contains(view, " "+open+"Options"+closeCh) {
		t.Errorf("no bracketed Options in:\n%s", view)
	}
	on.moveCursor(1)
	if view := ansi.Strip(on.ViewString()); !strings.Contains(view, "   "+open+"Appearance"+closeCh) {
		t.Errorf("no bracketed, indented Appearance in:\n%s", view)
	}
}

// TestContextMenuExpandGlyph checks a submenu item shows the expand glyph
// used elsewhere, pointing down while its submenu is open.
func TestContextMenuExpandGlyph(t *testing.T) {
	m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Clipboard", SubItems: []ContextMenuItem{{Label: "Copy"}}},
	})
	closed, open := subMenuCollapsedAscii, subMenuExpandedAscii
	if GetActiveContext().LineCharacters {
		closed, open = subMenuCollapsed, subMenuExpanded
	}
	if view := ansi.Strip(m.ViewString()); !strings.Contains(view, "Clipboard  "+closed) {
		t.Errorf("no %q after the closed submenu item in:\n%s", closed, view)
	}
	m.executeSelected()
	if view := ansi.Strip(m.ViewString()); !strings.Contains(view, "Clipboard  "+open) {
		t.Errorf("no %q after the open submenu item in:\n%s", open, view)
	}
}
