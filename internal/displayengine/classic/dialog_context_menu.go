package classic

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ctxChromeW is the box's width beyond menuW: the borders, the marker
// column and the right padding. A title needs a marker column each side;
// in the top border, also a connector each side (titleBorderExtra), which a
// large title bar doesn't have (largeTitleExtra).
const (
	ctxChromeW       = 2 + 1 + 1
	titleBorderExtra = 4
	largeTitleExtra  = 2
)

// ctxMarkW is the columns a checkbox or radio button takes before a label:
// the glyph and a space.
const ctxMarkW = 3 + 1

// subLabelIndent is how far a description sits in from its label when
// descriptions go underneath.
const subLabelIndent = 2

// ctxExpandW is the columns of the glyph that says a row has a submenu, and of the
// space before it.
const ctxExpandW = 2

// ctxMenuWidgets are every menu level's title widgets: a close icon that
// does what Esc does there.
var ctxMenuWidgets = []WidgetDef{{
	ID:         IDTitleWidgetClose,
	Label:      "Close",
	HelpText:   "Close this menu.",
	Glyph:      closeWidget,
	GlyphAscii: closeWidgetAscii,
	IconName:   "Exit",
}}

// ctxCloseHitID is the close icon's hit region ID.
const ctxCloseHitID = "ctxmenu." + IDTitleWidgetClose

// ContextMenuModel is a menu that opens where it was right-clicked, over the screen or
// dialog there. It knows its place on the screen itself: it counts as maximized, and its
// layers undo the offset that a maximized dialog gets.
type ContextMenuModel struct {
	title        string // shown in the top border
	titleChanged bool   // marked as changed
	titleMarks   bool   // has columns for that marker
	items        []ContextMenuItem
	build        func() []ContextMenuItem // rebuilds the items (SetBuilder); nil: they're fixed

	cursor int
	offset int // the first item shown

	clickX, clickY   int
	itemY            int // the first row of the item that it opens beside, 0 without one
	screenW, screenH int

	// What recalculate works out: the box's place, the columns between its marker column
	// and right padding, and its rows below the title.
	menuX, menuY int
	menuW, menuH int
	// inline puts every description on its label's line, a space after the
	// furthest end of a described row's label, marker, close bracket or
	// expand glyph (labelColW), when the whole menu fits that way.
	inline    bool
	labelColW int
	// markIndents are the indents with a checkbox or radio button row; every
	// row at one of them keeps the columns for one (markW), so its labels
	// line up.
	markIndents map[int]bool
	marks       bool // rows have the changed markers' columns (see ContextMenuItem.Changed)

	isSub    bool              // a submenu, whose title is drawn small
	subMenu  *ContextMenuModel // the open submenu
	isClosed bool              // a submenu that its parent is to drop
	picked   bool              // with isClosed: closed by a pick, whose command the parent runs
}

// NewContextMenuModel creates a context menu positioned near (clickX, clickY).
// screenW and screenH are the full terminal dimensions.
func NewContextMenuModel(clickX, clickY, screenW, screenH int, items []ContextMenuItem) *ContextMenuModel {
	m := &ContextMenuModel{clickX: clickX, clickY: clickY, screenW: screenW, screenH: screenH, cursor: -1}
	m.setItems(items)
	return m
}

// OpenBeside has the menu leave the item that it's for in view: height rows from where it
// was clicked. It goes under the item, or over it when it only fits there. When it fits
// neither way, it goes in the right half of the screen, away from the item's name.
func (m *ContextMenuModel) OpenBeside(height int) {
	m.itemY, m.clickY = m.clickY, m.clickY+height
	m.recalculate()
}

// splitTitle returns a leading header, the border's title, and the items
// after it and the line under it.
func splitTitle(items []ContextMenuItem) (ContextMenuItem, []ContextMenuItem) {
	if len(items) == 0 || !items[0].IsHeader {
		return ContextMenuItem{}, items
	}
	title, items := items[0], items[1:]
	if len(items) > 0 && items[0].IsSeparator && items[0].Label == "" {
		items = items[1:]
	}
	return title, items
}

// SetBuilder gives the menu the function its items came from, for Rebuild.
func (m *ContextMenuModel) SetBuilder(build func() []ContextMenuItem) { m.build = build }

// Rebuild remakes the items from the menu's builder, after a checkbox or
// radio button changed what they show. The highlight and an open submenu
// stay where they were.
func (m *ContextMenuModel) Rebuild() {
	if m.build != nil {
		m.setItems(m.build())
	}
}

// setItems puts items in the menu, keeping the highlight and passing an
// open submenu its new items, or closing it when its row has none.
func (m *ContextMenuModel) setItems(items []ContextMenuItem) {
	title, items := splitTitle(items)
	if !m.isSub { // whose title is the row that opened it
		m.title, m.titleChanged, m.titleMarks = title.Label, title.Changed, title.MarksChanges || title.Changed
	}
	m.items = items
	if !m.selectable(m.cursor) {
		m.cursor = max(slices.IndexFunc(items, ContextMenuItem.selectable), 0)
		m.subMenu = nil
	}
	m.recalculate()
	if m.subMenu == nil {
		return
	}
	if subs := items[m.cursor].SubItems; len(subs) > 0 {
		m.subMenu.setItems(subs)
		m.placeSubMenu()
	} else {
		m.subMenu = nil
	}
}

// IsMaximized reports that the menu places itself.
func (m *ContextMenuModel) IsMaximized() bool { return true }

// Init implements tea.Model.
func (m *ContextMenuModel) Init() tea.Cmd { return nil }

// HelpText returns the highlighted item's help, for the help line.
func (m *ContextMenuModel) HelpText() string {
	switch {
	case m.subMenu != nil:
		return m.subMenu.HelpText()
	case m.cursor < len(m.items):
		return m.items[m.cursor].Help
	}
	return ""
}

// ─── Layout ──────────────────────────────────────────────────────────────────

// recalculate sizes the menu to its items and the screen, and places it. Its descriptions
// share their labels' lines, in a column of their own, when the whole menu fits that way.
// Otherwise they all go underneath, but for disabled items', which are left off.
func (m *ContextMenuModel) recalculate() {
	m.markIndents = map[int]bool{}
	m.marks = false
	for _, item := range m.items {
		if item.marked() {
			m.markIndents[item.Indent] = true
		}
		m.marks = m.marks || item.Changed || item.MarksChanges
	}

	labelW, stackedW, descW := m.topRowW()-(ctxChromeW-2), 0, 0
	m.labelColW = 0
	for _, item := range m.items {
		switch {
		case item.IsSeparator && item.Label != "":
			// From the marker column: a dash, the label, a dash.
			labelW = max(labelW, lipgloss.Width(item.Label)+1)
		case item.IsHeader:
			// From the marker column.
			labelW = max(labelW, lipgloss.Width(item.Label)-1)
		}
		if item.IsSeparator || item.IsHeader {
			continue
		}
		w := m.rowW(item, item.Label)
		labelW = max(labelW, w)
		if item.SubLabel == "" {
			continue // only labels with a description place its column
		}
		m.labelColW = max(m.labelColW, w)
		// A description showing a radio list's pick has room for any pick.
		subW := max(lipgloss.Width(item.SubLabel), item.choiceW())
		descW = max(descW, subW)
		if !item.Disabled {
			stackedW = max(stackedW, m.subLabelCol(item)+subW)
		}
	}
	widest := max(m.screenW-4, 12) - ctxChromeW
	inlineW := max(labelW, m.labelColW+1+descW)
	m.inline = descW > 0 && inlineW <= widest
	m.menuW = max(labelW, stackedW)
	if m.inline {
		m.menuW = inlineW
	}
	m.menuW = min(max(m.menuW, 8), widest)

	rows := 0
	for _, item := range m.items {
		rows += m.itemHeight(item)
	}
	chromeH := m.topRows() + 1
	m.menuH = min(rows, max(m.screenH-2-chromeH, 2)) // 2: the tallest item
	m.offset = min(m.offset, m.lastOffset())

	// Right of the click and down from it, as far as the screen's edges let it.
	m.menuX = max(min(m.clickX+1, m.screenW-1-m.menuW-ctxChromeW), 1)
	m.menuY = max(min(m.clickY, m.screenH-1-m.menuH-chromeH), 1)
	if m.itemY > 0 && m.menuY < m.clickY {
		if over := m.itemY - 1 - m.menuH - chromeH; over >= 1 {
			m.menuY = over
		} else {
			m.menuX = max(m.menuX, min(m.screenW/2, m.screenW-1-m.menuW-ctxChromeW))
		}
	}
}

// contextBracketSlots returns the columns that the brackets around a focused row's label
// take with Menu Brackets on. Every row keeps them either way, as menus do, so the setting
// never moves a label.
func contextBracketSlots() (openW, closeW int) {
	open, closeCh := bracketGlyphs(GetActiveContext())
	return lipgloss.Width(open), lipgloss.Width(closeCh)
}

// changeMarkW returns the columns each side of a label keeps for its changed
// marker: one when the menu marks changes, else none.
func (m *ContextMenuModel) changeMarkW() int {
	if m.marks {
		return 1
	}
	return 0
}

// markW returns the columns item keeps before its label for a checkbox or
// radio button: ctxMarkW at an indent with one, else none.
func (m *ContextMenuModel) markW(item ContextMenuItem) int {
	if m.markIndents[item.Indent] {
		return ctxMarkW
	}
	return 0
}

// rowW returns the columns that item's row takes with label, up to where its description
// may begin.
func (m *ContextMenuModel) rowW(item ContextMenuItem, label string) int {
	openW, closeW := contextBracketSlots()
	w := item.Indent + m.markW(item) + openW + 2*m.changeMarkW() + lipgloss.Width(label) + closeW
	if len(item.SubItems) > 0 {
		w += ctxExpandW
	}
	return w
}

// subLabelCol returns the column item's description begins in when it's under the label.
func (m *ContextMenuModel) subLabelCol(item ContextMenuItem) int {
	openW, _ := contextBracketSlots()
	return item.Indent + m.markW(item) + openW + m.changeMarkW() + subLabelIndent
}

// itemHeight returns the number of display rows an item occupies: two for
// an enabled item with a description, unless descriptions share their
// labels' lines.
func (m *ContextMenuModel) itemHeight(item ContextMenuItem) int {
	if !m.inline && item.selectable() && item.SubLabel != "" {
		return 2
	}
	return 1
}

// topRowW returns the width inside the borders the title row needs: the
// title with its markers, if any, and the close icon, as the box renderer
// lays them out.
func (m *ContextMenuModel) topRowW() int {
	ctx := GetActiveContext()
	widgetW := lipgloss.Width(GetPlainText(BuildInactiveTitleWidgetsFor(ctxMenuWidgets, ctx)))
	side := widgetW + 1 // the icon and the line or space after it
	if m.title == "" {
		return side + 1
	}
	markW := 0
	if m.titleMarks {
		markW = 2 // the changed markers
	}
	if m.largeTitle() {
		w := lipgloss.Width(m.title) + largeTitleExtra + markW + 1 + side
		if m.titleAlign() == "left" {
			w += largeTitleLeftPad
		}
		return w
	}
	section := WidthOfTitleSegment(m.title, true, ctx) + markW
	if m.titleAlign() == "left" {
		return section + side
	}
	// Centered: the room right of the title, half the spare, takes the icon.
	return section + 2*side - 1
}

// titleAlign returns where the title sits: a submenu's follows the
// Submenu Title Align setting; a menu's is on the left.
func (m *ContextMenuModel) titleAlign() string {
	if m.isSub {
		return GetActiveContext().SubmenuTitleAlign
	}
	return "left"
}

// largeTitle reports whether the title takes a large title bar, as a dialog's
// do with Large Title Bars on.
func (m *ContextMenuModel) largeTitle() bool {
	return m.title != "" && !m.isSub && GetActiveContext().LargeTitleBars
}

// topRows returns the rows above the first item: the top border, and a
// large title bar's extra rows.
func (m *ContextMenuModel) topRows() int {
	if m.largeTitle() {
		return 1 + LargeTitleBarOverhead
	}
	return 1
}

// SetSize fits the menu into a screen of another size.
func (m *ContextMenuModel) SetSize(screenW, screenH int) {
	m.screenW, m.screenH = screenW, screenH
	m.recalculate()
	m.showCursor()
	if m.subMenu != nil {
		m.subMenu.screenW, m.subMenu.screenH = screenW, screenH
		m.placeSubMenu()
	}
}

// ─── Moving about ────────────────────────────────────────────────────────────

// selectable reports whether there's an item i that can be highlighted.
func (m *ContextMenuModel) selectable(i int) bool {
	return i >= 0 && i < len(m.items) && m.items[i].selectable()
}

// shownEnd returns the index after the last item shown.
func (m *ContextMenuModel) shownEnd() int {
	rows := 0
	for i := m.offset; i < len(m.items); i++ {
		if rows += m.itemHeight(m.items[i]); rows > m.menuH {
			return i
		}
	}
	return len(m.items)
}

// lastOffset returns the offset that shows the end of the list.
func (m *ContextMenuModel) lastOffset() int {
	rows := 0
	for i := len(m.items) - 1; i >= 0; i-- {
		if rows += m.itemHeight(m.items[i]); rows > m.menuH {
			return i + 1
		}
	}
	return 0
}

// showCursor scrolls the highlighted item into view.
func (m *ContextMenuModel) showCursor() {
	m.offset = min(m.offset, m.cursor)
	for m.cursor >= m.shownEnd() {
		m.offset++
	}
}

// moveCursor highlights the next item in delta's direction, 1 or -1, that can be.
func (m *ContextMenuModel) moveCursor(delta int) {
	for next := m.cursor + delta; next >= 0 && next < len(m.items); next += delta {
		if m.selectable(next) {
			m.cursor = next
			m.showCursor()
			return
		}
	}
	if delta < 0 {
		m.offset = 0 // shows the headings above the first one
	}
}

// moveToEnd highlights the first item, or for a delta of -1 the last one.
func (m *ContextMenuModel) moveToEnd(delta int) {
	m.cursor = -1
	if delta < 0 {
		m.cursor = len(m.items)
	}
	m.moveCursor(delta)
	m.cursor = min(max(m.cursor, 0), max(len(m.items)-1, 0)) // with nothing to highlight
}

// jumpToLetter highlights the next item whose label starts with letter, wrapping around,
// as a menu's hotkeys do.
func (m *ContextMenuModel) jumpToLetter(letter string) {
	for i := 1; i <= len(m.items); i++ {
		at := (m.cursor + i) % len(m.items)
		first := []rune(strings.TrimSpace(m.items[at].Label))
		if m.selectable(at) && len(first) > 0 && strings.EqualFold(string(first[0]), letter) {
			m.cursor = at
			m.showCursor()
			return
		}
	}
}

// scrollBy scrolls by delta items, and keeps the highlight in view.
func (m *ContextMenuModel) scrollBy(delta int) {
	if m.subMenu != nil {
		m.subMenu.scrollBy(delta)
		return
	}
	m.offset = min(max(m.offset+delta, 0), m.lastOffset())
	end := m.shownEnd()
	for i := m.offset; m.cursor < m.offset && i < end; i++ {
		if m.selectable(i) {
			m.cursor = i
		}
	}
	for i := end - 1; m.cursor >= end && i >= m.offset; i-- {
		if m.selectable(i) {
			m.cursor = i
		}
	}
}

// executeSelected runs the highlighted item's action or opens its submenu.
func (m *ContextMenuModel) executeSelected() tea.Cmd {
	if len(m.items) == 0 {
		return closeContextMenu
	}
	item := m.items[m.cursor]
	switch {
	case !item.selectable():
		return nil
	case item.Action != nil:
		// A radio pick in a submenu closes the submenu, back to the menu
		// showing the pick.
		if item.IsRadioButton && m.isSub {
			m.isClosed, m.picked = true, true
		}
		return item.Action
	case len(item.SubItems) > 0:
		m.openSubMenu()
		return nil
	}
	return closeContextMenu
}

func closeContextMenu() tea.Msg { return CloseDialogMsg{} }

// openSubMenu opens the focused item's submenu, if it has one, beside the
// menu so the menu stays in view. The item's label is its title.
func (m *ContextMenuModel) openSubMenu() {
	if !m.selectable(m.cursor) || len(m.items[m.cursor].SubItems) == 0 {
		return
	}
	item := m.items[m.cursor]
	m.subMenu = &ContextMenuModel{title: item.Label, isSub: true, screenW: m.screenW, screenH: m.screenH, cursor: -1}
	m.subMenu.setItems(item.SubItems)
	m.placeSubMenu()
}

// subOverlap is how far a submenu's box sits over its parent's edge; its
// shadow shows it lies on top.
const subOverlap = 2

// placeSubMenu sizes the open submenu and puts its box over the parent's
// right edge (recalculate places a box one column past its click), its title beside the
// row that opened it. Pushed back from the screen's right edge it would cover more of the
// parent, so it opens over the parent's left edge instead, when that fits.
func (m *ContextMenuModel) placeSubMenu() {
	sub := m.subMenu
	rightX := m.menuX + m.menuW + ctxChromeW - subOverlap
	sub.clickX = rightX - 1
	sub.clickY = m.menuY + m.topRows() - 1
	for i := m.offset; i < m.cursor; i++ {
		sub.clickY += m.itemHeight(m.items[i])
	}
	sub.recalculate()
	if sub.menuX != rightX {
		if leftX := m.menuX - (sub.menuW + ctxChromeW) + subOverlap; leftX >= 1 {
			sub.menuX = leftX
		}
	}
}

// AppendContextMenuTail returns items with the entries every context menu ends in: a
// Clipboard submenu with clipItems, if there are any, and Help, which shows help, or the
// general help for nil.
func AppendContextMenuTail(items []ContextMenuItem, clipItems []ContextMenuItem, help *HelpContext) []ContextMenuItem {
	divide := func() {
		if len(items) > 0 && !items[len(items)-1].IsSeparator {
			items = append(items, ContextMenuItem{IsSeparator: true})
		}
	}
	divide()
	if len(clipItems) > 0 {
		items = append(items, ContextMenuItem{
			Label:    "Clipboard",
			Help:     "Access clipboard operations.",
			SubItems: clipItems,
		})
	}
	divide()
	return append(items, ContextMenuItem{
		Label:  "Help",
		Help:   "Display keyboard shortcuts and context information (F1 or ?).",
		Action: func() tea.Msg { return TriggerHelpMsg{CapturedContext: help} },
	})
}
