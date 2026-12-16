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
