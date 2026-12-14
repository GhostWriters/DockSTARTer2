package classic

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type splitActionMsg struct{}

// splitMenu returns a menu whose only row is split: an action and a submenu.
func splitMenu() *ContextMenuModel {
	return NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{{
		Label:    "Flags",
		Action:   func() tea.Msg { return splitActionMsg{} },
		SubItems: []ContextMenuItem{{Label: "YES"}},
	}})
}

// ran reports whether cmd runs the split row's action.
func ran(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(splitActionMsg)
	return ok
}

// TestContextMenuSplitRow checks a split row runs its action from the label
// (click, Enter) and opens its submenu from the arrow, a right-click or the
// right arrow key.
func TestContextMenuSplitRow(t *testing.T) {
	cases := []struct {
		name   string
		msg    tea.Msg
		action bool
	}{
		{"label click", LayerHitMsg{ID: "ctxmenu.item-0", Button: tea.MouseLeft}, true},
		{"Enter", tea.KeyPressMsg{Code: tea.KeyEnter}, true},
		{"arrow click", LayerHitMsg{ID: "ctxmenu.arrow-0", Button: tea.MouseLeft}, false},
		{"right-click", LayerHitMsg{ID: "ctxmenu.item-0", Button: tea.MouseRight}, false},
		{"right arrow", tea.KeyPressMsg{Code: tea.KeyRight}, false},
	}
	for _, c := range cases {
		m := splitMenu()
		_, cmd := m.Update(c.msg)
		if got := ran(cmd); got != c.action || (m.subMenu != nil) == c.action {
			t.Errorf("%s: action %v, submenu open %v; want action %v", c.name, got, m.subMenu != nil, c.action)
		}
	}
}

// TestContextMenuSplitArrowRegion checks a split row's arrow region covers
// its glyph, and only a split row has one.
func TestContextMenuSplitArrowRegion(t *testing.T) {
	m := splitMenu()
	view := ansi.Strip(m.ViewString())
	glyph := subMenuCollapsedAscii
	if GetActiveContext().LineCharacters {
		glyph = subMenuCollapsed
	}
	col, _ := columnOf(t, view, glyph)
	glyphX := m.menuX + col
	var found bool
	for _, r := range m.GetHitRegions(0, 0) {
		if r.ID == "ctxmenu.arrow-0" {
			found = true
			if glyphX < r.X || glyphX >= r.X+r.Width {
				t.Errorf("arrow region %d..%d misses the glyph at %d", r.X, r.X+r.Width-1, glyphX)
			}
		}
	}
	if !found {
		t.Error("no arrow region on the split row")
	}
	plain := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{{Label: "Clipboard", SubItems: []ContextMenuItem{{Label: "Copy"}}}})
	for _, r := range plain.GetHitRegions(0, 0) {
		if strings.HasPrefix(r.ID, "ctxmenu.arrow-") {
			t.Error("a row with only a submenu has an arrow region")
		}
	}
}

// TestContextMenuMarks checks checkbox and radio rows draw their glyphs
// before the label, checked ones differently, and every label in the menu
// starts in one column.
func TestContextMenuMarks(t *testing.T) {
	view := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "YES", IsCheckbox: true, Checked: true},
		{Label: "FORCE", IsCheckbox: true},
		{Label: "VERBOSE", SubItems: []ContextMenuItem{{Label: "Off", IsRadioButton: true}}},
	}).ViewString())
	yesCol, yesRow := columnOf(t, view, "YES")
	forceCol, forceRow := columnOf(t, view, "FORCE")
	verboseCol, _ := columnOf(t, view, "VERBOSE")
	if yesCol != forceCol || yesCol != verboseCol {
		t.Errorf("labels start at %d, %d, %d; want one column", yesCol, forceCol, verboseCol)
	}
	lines := strings.Split(view, "\n")
	yesMark := []rune(lines[yesRow])[yesCol-ctxMarkW : yesCol]
	forceMark := []rune(lines[forceRow])[forceCol-ctxMarkW : forceCol]
	if string(yesMark) == string(forceMark) || strings.TrimSpace(string(yesMark)) == "" {
		t.Errorf("marks %q (checked) and %q (unchecked); want a checked glyph that differs", string(yesMark), string(forceMark))
	}
}

type pickMsg struct{ label string }

// flagsLikeMenu returns a menu like the flags menu: a VERBOSE row whose
// description is its radio list's pick, and a checkbox, built from level
// and on, with the builder set.
func flagsLikeMenu(level *int, on *bool) *ContextMenuModel {
	names := []string{"Off", "1 Details", "2 Layers"}
	build := func() []ContextMenuItem {
		levels := make([]ContextMenuItem, len(names))
		for i, n := range names {
			levels[i] = ContextMenuItem{Label: n, IsRadioButton: true, Checked: i == *level,
				Action: func() tea.Msg { return pickMsg{n} }}
		}
		return []ContextMenuItem{
			{Label: "VERBOSE", SubLabel: names[*level], SubItems: levels},
			{Label: "FORCE", IsCheckbox: true, Checked: *on, Action: func() tea.Msg { return pickMsg{"FORCE"} }},
		}
	}
	m := NewContextMenuModel(0, 0, 80, 24, build())
	m.SetBuilder(build)
	return m
}

// TestContextMenuMarksStayOpen checks a checkbox click runs its action and
// leaves the menu open, and a radio pick in a submenu runs its action and
// closes only the submenu.
func TestContextMenuMarksStayOpen(t *testing.T) {
	level, on := 0, false
	m := flagsLikeMenu(&level, &on)
	_, cmd := m.Update(LayerHitMsg{ID: "ctxmenu.item-1", Button: tea.MouseLeft})
	if cmd == nil || cmd() != (pickMsg{"FORCE"}) || m.isClosed {
		t.Error("a checkbox click didn't run its action, or closed the menu")
	}
	m.Update(LayerHitMsg{ID: "ctxmenu.item-0", Button: tea.MouseLeft})
	if m.subMenu == nil {
		t.Fatal("VERBOSE didn't open its levels")
	}
	_, cmd = m.Update(LayerHitMsg{ID: "ctxmenu.sub.ctxmenu.item-2", Button: tea.MouseLeft})
	if cmd == nil || cmd() != (pickMsg{"2 Layers"}) || m.subMenu != nil || m.isClosed {
		t.Errorf("a level pick: action run %v, levels open %v, menu closed %v; want run, levels closed, menu open",
			cmd != nil, m.subMenu != nil, m.isClosed)
	}
	// Esc in the levels closes only them, with no command.
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if _, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape}); cmd != nil || m.subMenu != nil {
		t.Error("Esc in the levels did more than close them")
	}
}

// TestContextMenuRebuild checks Rebuild redraws the marks from the builder,
// keeping the highlight and an open submenu, which shows the new pick.
func TestContextMenuRebuild(t *testing.T) {
	level, on := 0, false
	m := flagsLikeMenu(&level, &on)
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	level, on = 1, true
	m.Rebuild()
	if m.cursor != 0 || m.subMenu == nil || !m.items[1].Checked || !m.subMenu.items[1].Checked || m.subMenu.items[0].Checked {
		t.Errorf("after a rebuild: cursor %d, levels open %v, FORCE %v; want the highlight and levels kept, the new marks shown",
			m.cursor, m.subMenu != nil, m.items[1].Checked)
	}
}

// TestContextMenuChoiceWidth checks a row showing its radio list's pick has
// room for every pick, so the menu keeps its width as the pick changes.
func TestContextMenuChoiceWidth(t *testing.T) {
	level, on := 0, false
	w := flagsLikeMenu(&level, &on).menuW
	level = 1
	if got := flagsLikeMenu(&level, &on).menuW; got != w {
		t.Errorf("width %d with pick %q, %d with %q; want one width", w, "Off", got, "1 Details")
	}
}

// TestContextMenuMarkIndents checks only rows at an indent with checkboxes
// keep their columns: a parent row above stays at its own indent.
func TestContextMenuMarkIndents(t *testing.T) {
	view := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Flags", SubLabel: "Not saved"},
		{Label: "VERBOSE", Indent: 2, SubItems: []ContextMenuItem{{Label: "Off", IsRadioButton: true}}},
		{Label: "YES", Indent: 2, IsCheckbox: true},
	}).ViewString())
	flagsCol, _ := columnOf(t, view, "Flags")
	verboseCol, _ := columnOf(t, view, "VERBOSE")
	yesCol, _ := columnOf(t, view, "YES")
	if verboseCol != yesCol || yesCol-flagsCol != 2+ctxMarkW {
		t.Errorf("Flags at %d, VERBOSE %d, YES %d; want VERBOSE and YES together, %d past Flags", flagsCol, verboseCol, yesCol, 2+ctxMarkW)
	}
}

// TestContextMenuRightClickSelects checks a right-click on a row does what a
// left-click does: runs it, or opens a plain submenu.
func TestContextMenuRightClickSelects(t *testing.T) {
	m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Copy", Action: func() tea.Msg { return splitActionMsg{} }},
		{Label: "Clipboard", SubItems: []ContextMenuItem{{Label: "Paste"}}},
	})
	if _, cmd := m.Update(LayerHitMsg{ID: "ctxmenu.item-0", Button: tea.MouseRight}); !ran(cmd) {
		t.Error("a right-click didn't run the row")
	}
	if m.Update(LayerHitMsg{ID: "ctxmenu.item-1", Button: tea.MouseRight}); m.subMenu == nil {
		t.Error("a right-click didn't open the plain submenu")
	}
}

// TestContextMenuSubmenuToggles checks a click that opens a row's submenu
// closes it when it's open: the arrow, a right-click, or a plain submenu
// row's own click. A split row's label still runs its action.
func TestContextMenuSubmenuToggles(t *testing.T) {
	for _, hit := range []LayerHitMsg{
		{ID: "ctxmenu.arrow-0", Button: tea.MouseLeft},
		{ID: "ctxmenu.item-0", Button: tea.MouseRight},
	} {
		m := splitMenu()
		m.Update(hit)
		if m.Update(hit); m.subMenu != nil {
			t.Errorf("%s button %v twice: submenu still open", hit.ID, hit.Button)
		}
	}
	m := splitMenu()
	m.Update(LayerHitMsg{ID: "ctxmenu.arrow-0", Button: tea.MouseLeft})
	if _, cmd := m.Update(LayerHitMsg{ID: "ctxmenu.item-0", Button: tea.MouseLeft}); !ran(cmd) {
		t.Error("the label didn't run its action with the submenu open")
	}
	plain := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{{Label: "Clipboard", SubItems: []ContextMenuItem{{Label: "Copy"}}}})
	click := LayerHitMsg{ID: "ctxmenu.item-0", Button: tea.MouseLeft}
	plain.Update(click)
	if plain.Update(click); plain.subMenu != nil {
		t.Error("a second click on a plain submenu row left it open")
	}
}
