package classic

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/theme"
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
// column, tagDescGap(GetActiveContext(), false) after the widest label, as in menus.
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
	if gap := c2 - appCol - len("Appearance"); gap != tagDescGap(GetActiveContext(), false) {
		t.Errorf("description %d columns after the widest label; want %d", gap, tagDescGap(GetActiveContext(), false))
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
	if c, _ := columnOf(t, view, "Customize"); c-optCol-len("Options") != tagDescGap(GetActiveContext(), false) {
		t.Errorf("description %d columns after Options; want %d", c-optCol-len("Options"), tagDescGap(GetActiveContext(), false))
	}
}

// TestContextMenuUndescribedOutOfColumns checks a label wider than every
// described one, with no description itself, doesn't push the description
// column out.
func TestContextMenuUndescribedOutOfColumns(t *testing.T) {
	view := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Change Status Bar Size…"},
		{Label: "Small", SubLabel: "One row", Indent: 2},
	}).ViewString())
	col, _ := columnOf(t, view, "Small")
	if c, _ := columnOf(t, view, "One row"); c-col-len("Small") != tagDescGap(GetActiveContext(), false) {
		t.Errorf("description %d columns after Small; want %d", c-col-len("Small"), tagDescGap(GetActiveContext(), false))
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

// sepColumn returns the column the separator on row starts in.
func sepColumn(t *testing.T, view string, row int) int {
	t.Helper()
	sep := "─"
	if !GetActiveContext().LineCharacters {
		sep = "-"
	}
	line := strings.Split(view, "\n")[row]
	j := strings.Index(line, sep)
	if j < 0 {
		t.Fatalf("no separator on row %d: %q", row, line)
	}
	return len([]rune(line[:j]))
}

// TestContextMenuTitleInBorder checks a leading header becomes the top
// border's title, taking the line under it along, and that the lines
// between groups start in the disabled marker's column.
func TestContextMenuTitleInBorder(t *testing.T) {
	m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Title", IsHeader: true},
		{IsSeparator: true},
		{Label: "Options"},
		{Label: "Cut", Disabled: true},
		{IsSeparator: true},
		{Label: "Help"},
	})
	if m.title != "Title" || len(m.items) != 4 || m.items[0].Label != "Options" {
		t.Fatalf("title %q, items %+v; want the header as the title and Options first", m.title, m.items)
	}
	view := ansi.Strip(m.ViewString())
	if _, row := columnOf(t, view, "Title"); row != 0 {
		t.Errorf("title on row %d; want the top border", row)
	}
	marker := lockedMarker
	if !GetActiveContext().LineCharacters {
		marker = lockedMarkerAscii
	}
	markCol, markRow := columnOf(t, view, marker)
	if groupCol := sepColumn(t, view, markRow+1); groupCol != markCol {
		t.Errorf("group line at column %d; want the marker's %d", groupCol, markCol)
	}
}

// TestContextMenuTitledSeparator checks a separator's label follows a single
// dash, in the top-level bracket slot, with the line running on after it.
func TestContextMenuTitledSeparator(t *testing.T) {
	view := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Options"},
		{Label: "Appearance", Indent: 2},
		{Label: "Runtime", IsSeparator: true},
		{Label: "Flags", Indent: 2},
	}).ViewString())
	optCol, _ := columnOf(t, view, "Options")
	runCol, runRow := columnOf(t, view, "Runtime")
	openW, _ := contextBracketSlots()
	if start := sepColumn(t, view, runRow); runCol != start+1 || runCol != optCol-openW {
		t.Errorf("Runtime at column %d, line from %d; want one dash in, in Options' bracket slot at %d",
			runCol, start, optCol-openW)
	}
	line := []rune(strings.Split(view, "\n")[runRow])
	if end := runCol + len("Runtime"); end >= len(line) || line[end] == ' ' {
		t.Errorf("Runtime line %q; want the line running on after it", string(line))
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

// withStyles runs f with the active styles changed by edit.
func withStyles(t *testing.T, edit func(*Styles), f func()) {
	t.Helper()
	st := GetStyles()
	edit(&st)
	defer func(prev *theme.Cache[StylesKey, Styles]) { builtStyles = prev }(builtStyles)
	builtStyles = &theme.Cache[StylesKey, Styles]{}
	builtStyles.Get(ActiveStylesKey(), func() Styles { return st })
	f()
}

// TestContextMenuLargeTitle checks a titled menu takes a large title bar
// with Large Title Bars on, and its rows and click areas sit below it.
func TestContextMenuLargeTitle(t *testing.T) {
	withStyles(t, func(s *Styles) { s.DrawBorders, s.LineCharacters, s.LargeTitleBars = true, true, true }, func() {
		m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
			{Label: "Title", IsHeader: true},
			{IsSeparator: true},
			{Label: "Options"},
			{Label: "Help"},
		})
		if m.topRows() != 1+LargeTitleBarOverhead {
			t.Fatalf("top rows %d; want the border and a large title bar", m.topRows())
		}
		view := ansi.Strip(m.ViewString())
		if rows := len(strings.Split(view, "\n")); rows != m.menuH+m.topRows()+1 {
			t.Errorf("%d rows drawn; want %d:\n%s", rows, m.menuH+m.topRows()+1, view)
		}
		_, optRow := columnOf(t, view, "Options")
		for _, r := range m.GetHitRegions(0, 0) {
			if r.ID == "ctxmenu.item-0" && r.Y-m.menuY != optRow {
				t.Errorf("Options' click area on box row %d; want its drawn row %d:\n%s", r.Y-m.menuY, optRow, view)
			}
		}
		if titleCol, _ := columnOf(t, view, "Title"); titleCol > 4 {
			t.Errorf("title at column %d; want it on the left:\n%s", titleCol, view)
		}
	})
	withStyles(t, func(s *Styles) { s.LargeTitleBars = true }, func() {
		if m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{{Label: "Cut"}}); m.topRows() != 1 {
			t.Errorf("an untitled menu has %d top rows; want just the border", m.topRows())
		}
	})
}

// TestContextMenuTitleFocus checks the title carries the focus markers until
// a submenu opens from it, when the submenu's title takes them.
func TestContextMenuTitleFocus(t *testing.T) {
	for _, large := range []bool{false, true} {
		t.Run(map[bool]string{false: "small", true: "large"}[large], func(t *testing.T) { testContextMenuTitleFocus(t, large) })
	}
}

func testContextMenuTitleFocus(t *testing.T, large bool) {
	withStyles(t, func(s *Styles) { s.DrawBorders, s.LineCharacters, s.LargeTitleBars = true, true, large }, func() {
		m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
			{Label: "Title", IsHeader: true},
			{IsSeparator: true},
			{Label: "Clipboard", SubItems: []ContextMenuItem{{Label: "Copy"}}},
		})
		if view := ansi.Strip(m.ViewString()); !strings.Contains(view, "▸Title◂") {
			t.Errorf("no focus markers on the title:\n%s", view)
		}
		m.executeSelected()
		if m.subMenu == nil {
			t.Fatal("no submenu opened")
		}
		if view := ansi.Strip(m.ViewString()); strings.Contains(view, "▸") {
			t.Errorf("focus markers kept with a submenu open:\n%s", view)
		}
		if view := ansi.Strip(m.subMenu.ViewString()); !strings.Contains(view, "▸Clipboard◂") {
			t.Errorf("no focus markers on the submenu's title:\n%s", view)
		}
	})
}

// TestContextMenuSubmenuTitle checks a submenu takes the label of the row that
// opened it as a small title in its top border, even with Large Title Bars on,
// and its first item stays level with that row.
func TestContextMenuSubmenuTitle(t *testing.T) {
	withStyles(t, func(s *Styles) { s.DrawBorders, s.LineCharacters, s.LargeTitleBars = true, true, true }, func() {
		m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
			{Label: "Title", IsHeader: true},
			{IsSeparator: true},
			{Label: "Set Value", SubItems: []ContextMenuItem{{Label: "Original"}, {Label: "Default"}}},
		})
		m.executeSelected()
		sub := m.subMenu
		if sub == nil || sub.title != "Set Value" || sub.topRows() != 1 {
			t.Fatalf("submenu %+v; want the small title Set Value", sub)
		}
		view := ansi.Strip(sub.ViewString())
		if !strings.Contains(strings.Split(view, "\n")[0], "▸Set Value◂") {
			t.Errorf("no focused title in the top border:\n%s", view)
		}
		parentRow := -1
		for _, r := range m.GetHitRegions(0, 0) {
			if r.ID == "ctxmenu.item-0" {
				parentRow = r.Y
			}
		}
		for _, r := range sub.GetHitRegions(0, 0) {
			if r.ID == "ctxmenu.item-0" && r.Y != parentRow {
				t.Errorf("submenu's first item on row %d; want level with Set Value on %d", r.Y, parentRow)
			}
		}
	})
}

// TestContextMenuSubmenuBeside checks a submenu opens over the parent's right
// edge, and over its left edge when the right has no room.
func TestContextMenuSubmenuBeside(t *testing.T) {
	items := []ContextMenuItem{{Label: "Clipboard", SubItems: []ContextMenuItem{{Label: "Copy Item Title"}}}}
	m := NewContextMenuModel(0, 0, 80, 24, items)
	m.executeSelected()
	if want := m.menuX + m.menuW + ctxChromeW - subOverlap; m.subMenu.menuX != want {
		t.Errorf("submenu at column %d; want %d, over the parent's right edge", m.subMenu.menuX, want)
	}
	m = NewContextMenuModel(70, 0, 80, 24, items)
	m.executeSelected()
	if sub := m.subMenu; sub.menuX+sub.menuW+ctxChromeW != m.menuX+subOverlap {
		t.Errorf("submenu at column %d, %d wide; want it ending %d over the parent's left edge %d",
			sub.menuX, sub.menuW+ctxChromeW, subOverlap, m.menuX)
	}
}

// TestContextMenuTitleWidth checks a title wider than the items sizes the box
// to the title, its markers and the close icon, with no spare columns, small
// or large.
func TestContextMenuTitleWidth(t *testing.T) {
	for _, large := range []bool{false, true} {
		withStyles(t, func(s *Styles) { s.DrawBorders, s.LineCharacters, s.LargeTitleBars = true, true, large }, func() {
			m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
				{Label: "DOCKER_VOLUME_CONFIG", IsHeader: true},
				{Label: "Set"},
			})
			// "[×]" and the line or space after it; a large title has a
			// space before it too, and its left-aligned pad.
			want := largeTitleLeftPad + len("DOCKER_VOLUME_CONFIG") + largeTitleExtra + 1 + 4
			if !large {
				want = len("DOCKER_VOLUME_CONFIG") + titleBorderExtra + 4
			}
			if got := m.menuW + ctxChromeW - 2; got != want {
				t.Errorf("large %v: %d columns inside the borders; want %d", large, got, want)
			}
		})
	}
}
