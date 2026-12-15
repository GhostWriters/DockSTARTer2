package screens

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/strutil"
)

// addVarList is one of the Add Variable dialog's list boxes (Variable
// Templates, Stock Variables): its rows, the selected row, the first row
// shown, and its scrollbar. A row is a name with an optional value in a
// column beside it, wrapped within the column, or below the name when the
// column would be narrower than displayengine.MinDescBesideWidth. Stock
// Variables' rows (and its All row) have a checkbox before the name.
type addVarList struct {
	id    string // the rows' hit region ID; the box's is boxID()
	title string
	items []addVarItem
	empty string // shown, not selectable, when there are no items

	// disabled draws the rows dimmed, with no focused row; the dialog ignores
	// keys and clicks for a disabled list.
	disabled bool

	cursor  int
	offset  int // first item shown
	visRows int // rows the box shows; set by setHeight

	itemW  int // width of a row after the three blank columns and the checkbox; set by setWidth
	leadW  int // width of the checkbox and its space, 0 without; set by setWidth
	labelW int // width of the name column; set by setWidth
	valueW int // width of the value column, before the notes; set by setWidth

	sbAbsTopY  int // absolute screen Y of the first row; set by hitRegions
	sbDrag     displayengine.ScrollbarDragState
	lastSbInfo displayengine.ScrollbarInfo
}

// boxID is the hit region ID of the box: its borders and scrollbar.
func (l *addVarList) boxID() string { return l.id + "_box" }

// columns returns an item's name and value, without its note; the value is
// empty for a row with one column.
func (it addVarItem) columns() (name, value string) {
	switch it.kind {
	case addVarKindTemplate:
		return it.tag, it.label
	case addVarKindStock:
		return it.label, it.subLabel
	}
	return it.label, ""
}

// checkable reports whether an item's row has a checkbox.
func (it addVarItem) checkable() bool {
	return it.kind == addVarKindStock || it.kind == addVarKindAll
}

// cell returns what's drawn beside an item's name: its value, then its note
// in the notes column after the widest value (see setWidth).
func (l *addVarList) cell(it addVarItem) string {
	_, value := it.columns()
	if it.note == "" {
		return value
	}
	return value + strutil.Repeat(" ", max(l.valueW-lipgloss.Width(value), 0)+2) + it.note
}

// setWidth sets the widths rows are drawn at, for a box sInnerW wide inside
// its borders: the three blank columns (see RenderTwoColumnRow), a checkbox
// when the rows have them, then the widest name, then the widest value,
// then the notes. The All row's label doesn't widen the name column.
func (l *addVarList) setWidth(sInnerW int) {
	l.leadW = 0
	for _, it := range l.items {
		if it.checkable() {
			l.leadW = lipgloss.Width(displayengine.RenderCheckboxGlyph(false, false, false)) + 1
			break
		}
	}
	l.itemW = max(sInnerW-3-l.leadW, 1)
	l.labelW, l.valueW = 0, 0
	for _, it := range l.items {
		if it.kind == addVarKindAll {
			continue
		}
		name, value := it.columns()
		l.labelW = max(l.labelW, lipgloss.Width(name))
		l.valueW = max(l.valueW, lipgloss.Width(value))
	}
	l.labelW = min(l.labelW, l.itemW)
}

// setHeight sets the rows a box boxH high (borders included) shows.
func (l *addVarList) setHeight(boxH int) {
	l.visRows = max(boxH-2, 1)
	l.clampScroll()
}

// valueLines returns an item's value wrapped to its column, and whether the
// column is below the name instead of beside it.
func (l *addVarList) valueLines(it addVarItem) (lines []string, below bool) {
	value := l.cell(it)
	if value == "" {
		return nil, false
	}
	w := l.itemW - l.labelW - 2
	if w < displayengine.MinDescBesideWidth {
		below = true
		w = max(l.itemW-2, 1)
	}
	return strings.Split(ansi.Hardwrap(ansi.Wordwrap(value, w, ""), w, true), "\n"), below
}

// rowsOf returns the rows item i takes.
func (l *addVarList) rowsOf(i int) int {
	lines, below := l.valueLines(l.items[i])
	if below {
		return 1 + len(lines)
	}
	return max(len(lines), 1)
}

// totalRows returns the rows all the items take.
func (l *addVarList) totalRows() int {
	n := 0
	for i := range l.items {
		n += l.rowsOf(i)
	}
	return n
}

// offsetRows returns the rows the items above the first shown take.
func (l *addVarList) offsetRows() int {
	n := 0
	for i := 0; i < l.offset && i < len(l.items); i++ {
		n += l.rowsOf(i)
	}
	return n
}

// lastVisible returns the last item that fits, whole, from offset (the
// first item counts even when it doesn't fit).
func (l *addVarList) lastVisible() int {
	rows, last := 0, l.offset
	for i := l.offset; i < len(l.items); i++ {
		r := l.rowsOf(i)
		if rows+r > l.visRows && i > l.offset {
			break
		}
		rows += r
		last = i
	}
	return last
}

// clampScroll keeps the cursor on an item and scrolls it into view.
func (l *addVarList) clampScroll() {
	if len(l.items) == 0 {
		l.cursor, l.offset = 0, 0
		return
	}
	l.cursor = min(max(l.cursor, 0), len(l.items)-1)
	l.offset = min(max(l.offset, 0), l.cursor)
	for l.offset < l.cursor && l.lastVisible() < l.cursor {
		l.offset++
	}
}

// moveCursor moves the cursor delta items, reporting false (and staying
// put) past either end.
func (l *addVarList) moveCursor(delta int) bool {
	n := l.cursor + delta
	if n < 0 || n >= len(l.items) {
		return false
	}
	l.cursor = n
	l.clampScroll()
	return true
}

// indexAt returns the item drawn at screen row screenY, or -1.
func (l *addVarList) indexAt(screenY int) int {
	rowY := l.sbAbsTopY
	budget := l.visRows
	for i := l.offset; i < len(l.items) && budget > 0; i++ {
		h := min(l.rowsOf(i), budget)
		if screenY >= rowY && screenY < rowY+h {
			return i
		}
		rowY += h
		budget -= h
	}
	return -1
}

// applySbDrag scrolls to the scrollbar thumb dragged to mouseY, keeping the
// cursor in view; it reports whether the list moved.
func (l *addVarList) applySbDrag(mouseY int) bool {
	total := l.totalRows()
	if total <= l.visRows || len(l.items) == 0 {
		return false
	}
	offRows, _ := l.sbDrag.ScrollOffset(mouseY, l.sbAbsTopY, total-l.visRows, l.lastSbInfo)
	newIdx := len(l.items) - 1
	for i, rows := 0, 0; i < len(l.items); i++ {
		if rows >= offRows {
			newIdx = i
			break
		}
		rows += l.rowsOf(i)
	}
	if newIdx == l.offset {
		return false
	}
	l.offset = newIdx
	if l.cursor < l.offset {
		l.cursor = l.offset
	} else if last := l.lastVisible(); l.cursor > last {
		l.cursor = last
	}
	return true
}

// valueLine draws a value line under the first: the three blank columns
// and the checkbox's, indent columns, then the value, in the value column's
// style.
func (l *addVarList) valueLine(value string, indent int, focused bool) string {
	bg := displayengine.GetStyles().Dialog.GetBackground()
	neutral := lipgloss.NewStyle().Background(bg)
	valStyle := displayengine.GetStyles().ItemNormal.Background(bg)
	switch {
	case l.disabled:
		valStyle, _ = displayengine.ResolveDisabledStyle("Item")
		valStyle = valStyle.Background(bg)
	case focused:
		valStyle = displayengine.GetStyles().ItemFocused
	}
	// A row is itemW+leadW+2 wide: the three blank columns, then leadW.
	room := max(l.itemW-1-indent, 0)
	if lipgloss.Width(value) > room {
		value = displayengine.TruncateRight(value, room)
	}
	trail := max(room-lipgloss.Width(value), 0)
	return neutral.Render(strutil.Repeat(" ", 3+l.leadW+indent)) + valStyle.Render(console.Literal(value)) + neutral.Render(strutil.Repeat(" ", trail))
}

// renderItem draws an item's rows.
func (l *addVarList) renderItem(it addVarItem, focused bool) []string {
	name, _ := it.columns()
	opts := TwoColumnRowOpts{Disabled: l.disabled}
	if l.leadW > 0 {
		opts.Lead = strutil.Repeat(" ", l.leadW)
		if it.checkable() {
			bg := displayengine.GetStyles().Dialog.GetBackground()
			glyph := displayengine.RenderCheckboxGlyph(it.checked, focused, l.disabled)
			if it.some {
				glyph = displayengine.RenderSomeCheckedGlyph(focused, l.disabled)
			}
			opts.Lead = glyph + lipgloss.NewStyle().Background(bg).Render(" ")
			opts.Bracketed = focused
		}
	}
	rowW := l.itemW + l.leadW // RenderTwoColumnRow takes the lead out
	values, below := l.valueLines(it)
	if len(values) == 0 || below {
		rows := []string{RenderTwoColumnRow(name, "", focused, l.labelW, rowW, opts)}
		for _, v := range values {
			rows = append(rows, l.valueLine(v, 2, focused))
		}
		return rows
	}
	rows := []string{RenderTwoColumnRow(name, values[0], focused, l.labelW, rowW, opts)}
	for _, v := range values[1:] {
		rows = append(rows, l.valueLine(v, l.labelW+2, focused))
	}
	return rows
}

// render draws the list in its titled box, boxH high, after setWidth.
func (l *addVarList) render(sInnerW, boxH int, focused bool, ctx displayengine.StyleContext) string {
	l.setHeight(boxH)
	var lines []string
	if len(l.items) == 0 && l.empty != "" {
		lines = append(lines, l.valueLine(l.empty, 0, false))
	}
	budget := l.visRows
	for i := l.offset; i < len(l.items) && budget > 0; i++ {
		rows := l.renderItem(l.items[i], i == l.cursor && focused && !l.disabled)
		if len(rows) > budget {
			if i > l.offset {
				break
			}
			rows = rows[:budget]
		}
		lines = append(lines, rows...)
		budget -= len(rows)
	}
	box, info := RenderListInBorderedBox(l.title, lines, l.totalRows(), l.visRows, l.offsetRows(), sInnerW, boxH, focused, ctx)
	l.lastSbInfo = info
	return box
}

// hitRegions returns the box's hit regions, its top-left corner at boxX,
// boxY and boxW wide, after setWidth and setHeight.
func (l *addVarList) hitRegions(boxX, boxY, boxW, z int) []displayengine.HitRegion {
	l.sbAbsTopY = boxY + 1
	l.lastSbInfo = displayengine.ComputeScrollbarInfo(l.totalRows(), l.visRows, l.offsetRows(), l.visRows)
	return ListBoxHitRegions(l.boxID(), l.id, boxX, boxY, boxW, l.visRows, z, l.title, l.lastSbInfo, nil)
}

// matchesHit reports whether a hit region ID is this list's rows, box or
// scrollbar.
func (l *addVarList) matchesHit(id string) bool {
	return id == l.id || id == l.boxID() || strings.HasPrefix(id, l.boxID()+".")
}
