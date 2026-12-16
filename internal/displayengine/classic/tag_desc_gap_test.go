package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestListTagDescGap checks a list's descriptions start one space after the
// widest tag's close bracket slot, and a list marking changes adds the
// trailing marker's column before it.
func TestListTagDescGap(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	for _, lineChars := range []bool{true, false} {
		cfg := currentConfig
		cfg.Appearance.Local.LineCharacters = lineChars
		InitStyles(cfg)
		for _, marks := range []bool{false, true} {
			m := NewMenuModel("gap", "", "", []MenuItem{
				{Tag: "Alpha", Desc: "First", Selectable: true},
				{Tag: "Bravo Long", Desc: "Second", Selectable: true},
			})
			m.SetChangeMarks(marks)
			m.SetSize(100, 12)
			view := ansi.Strip(m.renderVariableHeightList())
			tagCol, _ := columnOf(t, view, "Bravo Long")
			descCol, _ := columnOf(t, view, "Second")
			want := tagDescGap(GetActiveContext(), marks)
			if got := descCol - tagCol - len("Bravo Long"); got != want {
				t.Errorf("lineChars=%v marks=%v: description %d columns after the tag; want %d", lineChars, marks, got, want)
			}
			if a, _ := columnOf(t, view, "First"); a != descCol {
				t.Errorf("lineChars=%v marks=%v: descriptions in columns %d and %d; want one", lineChars, marks, a, descCol)
			}
		}
	}
}

// TestValueListTagDescGap checks a list whose every description is a value
// puts it one space after the widest tag, marking or not, and that a list
// mixing values and plain descriptions keeps the bracket column.
func TestValueListTagDescGap(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	cfg := currentConfig
	cfg.Appearance.Local.MenuBrackets = true
	InitStyles(cfg)
	for _, marks := range []bool{false, true} {
		render := func(items []MenuItem, cursor int) string {
			m := NewMenuModel("gap", "", "", items)
			m.SetChangeMarks(marks)
			m.SetSize(100, 12)
			m.focused = true
			m.cursor = cursor
			m.list.Select(cursor)
			return ansi.Strip(m.renderVariableHeightList())
		}
		values := []MenuItem{
			{Tag: "Port", Desc: InputValueMarkup("40022"), Selectable: true},
			{Tag: "Keys File", Desc: InputValueMarkup("not set"), Selectable: true},
			{Tag: "Long Bare Row Name", Selectable: true},
		}
		view := render(values, -1)
		tagCol, _ := columnOf(t, view, "Keys File")
		valCol, _ := columnOf(t, view, "(not set)")
		if got := valCol - tagCol - len("Long Bare Row Name"); got != 1 {
			t.Errorf("marks=%v: value %d columns after the widest tag; want 1", marks, got)
		}
		// The bare row, the widest, keeps its brackets when focused.
		_, closeCh := bracketGlyphs(GetActiveContext())
		focused := render(values, 2)
		for _, line := range strings.Split(focused, "\n") {
			if strings.Contains(line, "Long Bare Row Name") && !strings.Contains(line, "Long Bare Row Name"+closeCh) &&
				!strings.Contains(line, "Long Bare Row Name "+closeCh) {
				t.Errorf("marks=%v: focused bare row lost its close bracket: %q", marks, line)
			}
		}

		mixed := render([]MenuItem{
			{Tag: "Port", Desc: InputValueMarkup("40022"), Selectable: true},
			{Tag: "Keys", Desc: "Plain", Selectable: true},
		}, -1)
		pc, _ := columnOf(t, mixed, "Keys")
		dc, _ := columnOf(t, mixed, "Plain")
		if got, want := dc-pc-len("Keys"), tagDescGap(GetActiveContext(), marks); got != want {
			t.Errorf("marks=%v: mixed list gap %d; want %d", marks, got, want)
		}
	}
}

// TestSectionWidthFollowsGap checks a section's natural width counts the gap
// its list draws: a value list's one space, then the value's close bracket,
// against a plain list's bracket column and space.
func TestSectionWidthFollowsGap(t *testing.T) {
	values := NewMenuModel("v", "", "", []MenuItem{{Tag: "Keys", Desc: InputValueMarkup("not set")}})
	plain := NewMenuModel("p", "", "", []MenuItem{{Tag: "Keys", Desc: "(not set)"}})
	_, closeCh := bracketGlyphs(GetActiveContext())
	want := tagDescGap(GetActiveContext(), false) - (1 + ansi.StringWidth(closeCh))
	if got := plain.SectionNaturalWidth(200) - values.SectionNaturalWidth(200); got != want {
		t.Errorf("plain list %d columns wider than the value list; want %d", got, want)
	}
}

// TestTagDescGapWidths checks the gap is the close bracket and a space, plus
// the trailing changed marker's column when marking.
func TestTagDescGapWidths(t *testing.T) {
	ctx := GetActiveContext()
	_, closeCh := bracketGlyphs(ctx)
	w := ansi.StringWidth(closeCh)
	if got := tagDescGap(ctx, false); got != w+1 {
		t.Errorf("gap %d; want %d", got, w+1)
	}
	if got := tagDescGap(ctx, true); got != w+2 {
		t.Errorf("marking gap %d; want %d", got, w+2)
	}
}

// TestContextMenuChangeMarks checks a context menu marking changes draws the
// markers around a changed label only, keeps the columns on every row so
// labels line up, and widens the gap before descriptions by the marker.
func TestContextMenuChangeMarks(t *testing.T) {
	left, right := ChangedIndicatorChars(GetActiveContext().LineCharacters)
	m := NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Small", SubLabel: "One row", IsRadioButton: true, MarksChanges: true},
		{Label: "Large", SubLabel: "Three rows", IsRadioButton: true, Checked: true, Changed: true, MarksChanges: true},
		{Label: "Help"},
	})
	view := ansi.Strip(m.ViewString())
	if !strings.Contains(view, left+"Large"+right) {
		t.Errorf("changed label unmarked:\n%s", view)
	}
	if strings.Contains(view, left+"Small") || strings.Contains(view, left+"Help") {
		t.Errorf("unchanged label marked:\n%s", view)
	}
	s, _ := columnOf(t, view, "Small")
	l, _ := columnOf(t, view, "Large")
	if s != l {
		t.Errorf("labels in columns %d and %d; want one", s, l)
	}
	d, _ := columnOf(t, view, "One row")
	if got, want := d-s-len("Small"), tagDescGap(GetActiveContext(), true); got != want {
		t.Errorf("description %d columns after the label; want %d", got, want)
	}

	plain := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Small", SubLabel: "One row", IsRadioButton: true},
	}).ViewString())
	ps, _ := columnOf(t, plain, "Small")
	if s != ps+1 {
		t.Errorf("marking label in column %d; want one past the plain menu's %d", s, ps)
	}
}

// TestContextMenuArrowGap checks a row's description follows its expand
// glyph by one space when that row ends furthest, as the flags menu's
// VERBOSE row does.
func TestContextMenuArrowGap(t *testing.T) {
	ctx := GetActiveContext()
	glyph := subMenuCollapsed
	if !ctx.LineCharacters {
		glyph = subMenuCollapsedAscii
	}
	view := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "Flags", SubLabel: "Toggle"},
		{Label: "VERBOSE", SubLabel: "Off", SubItems: []ContextMenuItem{{Label: "Off", IsRadioButton: true}}},
	}).ViewString())
	g, _ := columnOf(t, view, glyph)
	if d, _ := columnOf(t, view, "Off"); d-g-ansi.StringWidth(glyph) != 1 {
		t.Errorf("description %d columns after the expand glyph; want 1:\n%s", d-g-ansi.StringWidth(glyph), view)
	}
	f, _ := columnOf(t, view, "Toggle")
	if d, _ := columnOf(t, view, "Off"); f != d {
		t.Errorf("descriptions in columns %d and %d; want one", f, d)
	}
}

// TestContextMenuTitleMark checks a header marked changed marks the menu's
// title, and one only marking changes keeps the columns blank.
func TestContextMenuTitleMark(t *testing.T) {
	left, right := ChangedIndicatorChars(GetActiveContext().LineCharacters)
	items := func(changed bool) []ContextMenuItem {
		return []ContextMenuItem{
			{IsHeader: true, Label: "Borders", Changed: changed, MarksChanges: true},
			{IsSeparator: true},
			{Label: "Turn Off Borders"},
		}
	}
	on := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, items(true)).ViewString())
	off := ansi.Strip(NewContextMenuModel(0, 0, 80, 24, items(false)).ViewString())
	top := func(v string) string { return strings.Split(v, "\n")[0] }
	if !strings.Contains(top(on), left) || !strings.Contains(top(on), right) {
		t.Errorf("changed title unmarked: %q", top(on))
	}
	if strings.Contains(top(off), left) {
		t.Errorf("unchanged title marked: %q", top(off))
	}
	if ansi.StringWidth(top(on)) != ansi.StringWidth(top(off)) {
		t.Errorf("title row %d wide marked, %d unmarked; want the same", ansi.StringWidth(top(on)), ansi.StringWidth(top(off)))
	}
}

// TestLargeTitleMark checks a large title bar marks a changed title, and
// keeps the columns blank, at the same width, while unchanged.
func TestLargeTitleMark(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	cfg := currentConfig
	cfg.Appearance.Local.LargeTitleBars = true
	InitStyles(cfg)
	left, right := ChangedIndicatorChars(GetActiveContext().LineCharacters)
	render := func(changed bool) string {
		return ansi.Strip(NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
			{IsHeader: true, Label: "Borders", Changed: changed, MarksChanges: true},
			{IsSeparator: true},
			{Label: "Turn Off Borders"},
		}).ViewString())
	}
	titleRow := func(v string) string {
		for _, line := range strings.Split(v, "\n") {
			if strings.Contains(line, "Borders") && !strings.Contains(line, "Turn Off") {
				return line
			}
		}
		t.Fatalf("no title row:\n%s", v)
		return ""
	}
	on, off := titleRow(render(true)), titleRow(render(false))
	if !strings.Contains(on, left) || !strings.Contains(on, right) {
		t.Errorf("changed large title unmarked: %q", on)
	}
	if strings.Contains(off, left) {
		t.Errorf("unchanged large title marked: %q", off)
	}
	if ansi.StringWidth(on) != ansi.StringWidth(off) {
		t.Errorf("title row %d wide marked, %d unmarked; want the same", ansi.StringWidth(on), ansi.StringWidth(off))
	}
}

// TestChoiceChangeMarks checks a picker's choices mark the saved one while
// another is checked, as its dialog does, and the menu's title follows the
// row's state.
func TestChoiceChangeMarks(t *testing.T) {
	saved := 1
	row := choicesRow(radioChoiceItems(3)) // Opt1 checked
	pc := row.Choices
	row.Choices = func() *PickerChoices {
		c := pc()
		c.Saved = func() int { return saved }
		return c
	}
	row.Changed = true
	m := NewMenuModel("c", "C", "", []MenuItem{row})
	m.SetChangeMarks(true)
	check := func(wantChanged int) {
		t.Helper()
		for i, it := range m.choiceMenuItems(0) {
			if !it.MarksChanges || it.Changed != (i == wantChanged) {
				t.Errorf("saved %d, choice %d: changed %v, marks %v; want changed %v", saved, i, it.Changed, it.MarksChanges, i == wantChanged)
			}
		}
	}
	check(-1)
	saved = 2
	check(2)
	head := m.contextMenuItems(0)[0]
	if !head.IsHeader || !head.Changed || !head.MarksChanges {
		t.Errorf("header %+v; want it marked changed", head)
	}
}

// TestContextMenuSavedRadioTitleMark checks the menu of a radio list's saved
// row, while another row is checked, marks its title as the row is marked.
func TestContextMenuSavedRadioTitleMark(t *testing.T) {
	m := NewMenuModel("radios", "", "", []MenuItem{
		{Tag: "Left", IsRadioButton: true, Selectable: true},
		{Tag: "Right", IsRadioButton: true, Checked: true, Selectable: true},
	})
	m.SetSavedRadio(0)
	if h := m.contextMenuItems(0)[0]; !h.IsHeader || !h.Changed {
		t.Errorf("saved row's title %+v; want a marked header", h)
	}
	if h := m.contextMenuItems(1)[0]; h.Changed {
		t.Errorf("checked row's title marked: %+v", h)
	}
}
