package classic

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func longMenu(rows, screenH int) *ContextMenuModel {
	items := make([]ContextMenuItem, rows)
	for i := range items {
		items[i] = ContextMenuItem{Label: fmt.Sprintf("Row %d", i), Help: fmt.Sprintf("help %d", i)}
	}
	return NewContextMenuModel(5, 5, 80, screenH, items)
}

// TestContextMenuLong checks that a menu shows every row the screen has room for, and
// how far it's scrolled when that's not all of them.
func TestContextMenuLong(t *testing.T) {
	if view := ansi.Strip(longMenu(20, 40).ViewString()); !strings.Contains(view, "Row 19") || strings.Contains(view, "%") {
		t.Errorf("20 rows on a tall screen:\n%s", view)
	}

	withStyles(t, func(s *Styles) { s.DrawBorders = true }, func() {
		m := longMenu(40, 24)
		if m.menuY < 1 || m.menuY+m.menuH+m.topRows()+1 > 24 {
			t.Errorf("menu at row %d, %d rows; want it on the screen", m.menuY, m.menuH)
		}
		if view := ansi.Strip(m.ViewString()); !strings.Contains(view, "0%") {
			t.Errorf("no scroll position in:\n%s", view)
		}
		for _, step := range []struct {
			key  tea.KeyPressMsg
			want string
		}{
			{tea.KeyPressMsg{Code: tea.KeyEnd}, "Row 39"},
			{tea.KeyPressMsg{Code: tea.KeyHome}, "Row 0"},
			{tea.KeyPressMsg{Code: tea.KeyPgDown}, fmt.Sprintf("Row %d", m.menuH)},
		} {
			m.Update(step.key)
			if got := m.items[m.cursor].Label; got != step.want {
				t.Errorf("%s highlights %q, want %q", step.key, got, step.want)
			}
			if m.cursor < m.offset || m.cursor >= m.shownEnd() {
				t.Errorf("%s: row %d isn't among those shown, %d to %d", step.key, m.cursor, m.offset, m.shownEnd()-1)
			}
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
		if view := ansi.Strip(m.ViewString()); !strings.Contains(view, "100%") {
			t.Errorf("no 100%% at the end of:\n%s", view)
		}
	})
}

// TestContextMenuMouseInSubmenu checks that hovering and the wheel act on the open
// submenu, whose item's help is shown.
func TestContextMenuMouseInSubmenu(t *testing.T) {
	m := NewContextMenuModel(5, 5, 80, 24, []ContextMenuItem{
		{Label: "First", Help: "first"},
		{Label: "More", Help: "more", SubItems: []ContextMenuItem{{Label: "One", Help: "one"}, {Label: "Two", Help: "two"}}},
	})
	m.moveCursor(1)
	m.openSubMenu()
	sub := m.subMenu
	if m.HelpText() != "one" {
		t.Errorf("help %q with the submenu open, want its item's", m.HelpText())
	}
	m.Update(tea.MouseMotionMsg{X: sub.menuX + 3, Y: sub.menuY + sub.topRows() + 1})
	if sub.cursor != 1 || m.cursor != 1 || m.HelpText() != "two" {
		t.Errorf("hovering the submenu's second row: its cursor %d, the menu's %d, help %q", sub.cursor, m.cursor, m.HelpText())
	}
	m.Update(tea.MouseMotionMsg{X: m.menuX + 2, Y: m.menuY + m.topRows()})
	if m.cursor != 1 || m.subMenu == nil {
		t.Error("hovering the menu under an open submenu moved its highlight")
	}
}

// TestContextMenuArrowWithMarks checks that a split row's arrow is clickable where it's
// drawn in a menu with changed markers.
func TestContextMenuArrowWithMarks(t *testing.T) {
	m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Flags", Changed: true, Action: func() tea.Msg { return nil }, SubItems: []ContextMenuItem{{Label: "YES"}}},
	})
	col, _ := columnOf(t, ansi.Strip(m.ViewString()), ansi.Strip(expandGlyph(false)))
	for _, r := range m.GetHitRegions(0, 0) {
		if r.ID == "ctxmenu.arrow-0" {
			if r.X != m.menuX+col-1 {
				t.Errorf("arrow drawn at %d, its region starts at %d; want the column before", m.menuX+col, r.X)
			}
			return
		}
	}
	t.Error("no arrow region")
}

// TestContextMenuResize checks that an open submenu follows its row when the menu moves.
func TestContextMenuResize(t *testing.T) {
	m := NewContextMenuModel(5, 18, 80, 24, []ContextMenuItem{
		{Label: "First"}, {Label: "Second"}, {Label: "More", SubItems: []ContextMenuItem{{Label: "One"}}},
	})
	m.moveCursor(1)
	m.moveCursor(1)
	m.openSubMenu()
	m.SetSize(80, 14)
	if want := m.menuY + m.topRows() + 2 - 1; m.subMenu.menuY != min(want, 14-1-m.subMenu.menuH-m.subMenu.topRows()-1) {
		t.Errorf("submenu at row %d beside a row at %d", m.subMenu.menuY, want+1)
	}
}

// TestContextMenuOpenBeside checks a menu goes under the item that it's for, over it, with
// its shadow between, when it only fits there, or else in the right half of the screen.
func TestContextMenuOpenBeside(t *testing.T) {
	items := []ContextMenuItem{{IsHeader: true, Label: "Row"}, {Label: "One"}, {Label: "Two"}, {Label: "Three"}}
	const itemH = 2
	for _, tt := range []struct {
		name           string
		screenH, itemY int
		left           int
		top            func(boxH int) int
	}{
		{"room under it", 30, 5, 6, func(int) int { return 5 + itemH }},
		{"room over it", 30, 26, 6, func(boxH int) int { return 26 - 1 - boxH }},
		{"no room", 12, 6, 40, func(boxH int) int { return 12 - 1 - boxH }},
	} {
		m := NewContextMenuModel(5, tt.itemY, 80, tt.screenH, items)
		m.OpenBeside(itemH)
		m.SetSize(80, tt.screenH)
		if box := m.GetHitRegions(0, 0)[0]; box.X != tt.left || box.Y != tt.top(box.Height) {
			t.Errorf("%s: %d rows at %d, %d; want them at %d, %d", tt.name, box.Height, box.X, box.Y, tt.left, tt.top(box.Height))
		}
	}
}
