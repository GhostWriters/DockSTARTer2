package classic

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// columnOf returns the column text starts in within view.
func columnOf(t *testing.T, view, text string) (col, row int) {
	t.Helper()
	for i, line := range strings.Split(view, "\n") {
		if j := strings.Index(line, text); j >= 0 {
			return len([]rune(line[:j])), i
		}
	}
	t.Fatalf("no %q in:\n%s", text, view)
	return 0, 0
}

// TestContextMenuIndent checks an indented item's label starts Indent
// columns in, and with room each description shares its label's line in one
// column, descGap after the widest label, as in menus.
func TestContextMenuIndent(t *testing.T) {
	m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Options", SubLabel: "Customize"},
		{Label: "Appearance", SubLabel: "Themes and Display", Indent: 2},
	})
	view := ansi.Strip(m.ViewString())
	optCol, optRow := columnOf(t, view, "Options")
	appCol, appRow := columnOf(t, view, "Appearance")
	if appCol-optCol != 2 {
		t.Errorf("Appearance %d columns in from Options; want 2", appCol-optCol)
	}
	c1, r1 := columnOf(t, view, "Customize")
	c2, r2 := columnOf(t, view, "Themes and Display")
	if r1 != optRow || r2 != appRow || c1 != c2 {
		t.Errorf("descriptions at %d:%d and %d:%d; want on their labels' rows (%d, %d) in one column",
			r1, c1, r2, c2, optRow, appRow)
	}
	if gap := c2 - appCol - len("Appearance"); gap != descGap {
		t.Errorf("description %d columns after the widest label; want %d", gap, descGap)
	}
}

// TestContextMenuHeaderOutOfColumns checks a header wider than every label
// doesn't push the description column out.
func TestContextMenuHeaderOutOfColumns(t *testing.T) {
	view := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "A_MUCH_LONGER_HEADER_TITLE", IsHeader: true},
		{Label: "Options", SubLabel: "Customize"},
	}).ViewString())
	optCol, _ := columnOf(t, view, "Options")
	if c, _ := columnOf(t, view, "Customize"); c-optCol-len("Options") != descGap {
		t.Errorf("description %d columns after Options; want %d", c-optCol-len("Options"), descGap)
	}
}

// TestContextMenuStackedDescriptions checks that without room for both
// columns every description goes under its label, subLabelIndent further in.
func TestContextMenuStackedDescriptions(t *testing.T) {
	m := NewContextMenuModel(0, 0, 40, 24, []ContextMenuItem{
		{Label: "Options", SubLabel: "Customize"},
		{Label: "Appearance", SubLabel: "Themes and Display", Indent: 2},
	})
	view := ansi.Strip(m.ViewString())
	appCol, appRow := columnOf(t, view, "Appearance")
	descCol, descRow := columnOf(t, view, "Themes and Display")
	if descRow != appRow+1 || descCol-appCol != subLabelIndent {
		t.Errorf("description at %d:%d; want under Appearance (%d:%d), %d columns further in",
			descRow, descCol, appRow, appCol, subLabelIndent)
	}
}

// TestContextMenuDisabledDescription checks a disabled item's description
// shows on its line, and is left off when descriptions go underneath.
func TestContextMenuDisabledDescription(t *testing.T) {
	items := []ContextMenuItem{
		{Label: "Options", SubLabel: "Customize"},
		{Label: "Appearance", SubLabel: "Themes and Display", Indent: 2, Disabled: true},
	}
	view := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, items).ViewString())
	_, appRow := columnOf(t, view, "Appearance")
	if _, descRow := columnOf(t, view, "Themes and Display"); descRow != appRow {
		t.Errorf("description on row %d; want on Appearance's row %d", descRow, appRow)
	}
	view = ansi.Strip(NewContextMenuModel(0, 0, 40, 24, items).ViewString())
	if strings.Contains(view, "Themes") {
		t.Errorf("disabled description shown under its label:\n%s", view)
	}
}

// TestContextMenuHeaderAlign checks a header starts in the separator's
// column, left of the items' bracket slot.
func TestContextMenuHeaderAlign(t *testing.T) {
	view := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Title", IsHeader: true},
		{IsSeparator: true},
		{Label: "Options"},
	}).ViewString())
	sep := "─"
	if !GetActiveContext().LineCharacters {
		sep = "-"
	}
	headCol, _ := columnOf(t, view, "Title")
	// The space keeps the box's top border from matching.
	if sepCol, _ := columnOf(t, view, " "+sep+sep); headCol != sepCol+1 {
		t.Errorf("header at column %d; want the separator's %d", headCol, sepCol+1)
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

// TestContextMenuLetterKeys checks a letter moves to the next enabled item
// starting with it, wrapping around and skipping disabled ones.
func TestContextMenuLetterKeys(t *testing.T) {
	m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Options"},
		{Label: "Appearance", Indent: 2},
		{Label: "Open", Disabled: true},
		{Label: "Server", Indent: 2},
		{IsSeparator: true},
		{Label: "Overrides"},
	})
	press := func(letter string) string {
		m.Update(tea.KeyPressMsg{Code: []rune(letter)[0], Text: letter})
		return m.items[m.cursor].Label
	}
	for _, step := range []struct{ key, want string }{
		{"s", "Server"}, {"o", "Overrides"}, {"O", "Options"}, {"a", "Appearance"}, {"x", "Appearance"},
	} {
		if got := press(step.key); got != step.want {
			t.Errorf("%q: on %q; want %q", step.key, got, step.want)
		}
	}
}
