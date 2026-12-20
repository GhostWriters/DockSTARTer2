package classic

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// itemHeight returns the number of display rows an item occupies: two for
// an enabled item with a description, unless descriptions share their
// labels' lines. A disabled item's description shows only on its line.
func (m *ContextMenuModel) itemHeight(item ContextMenuItem) int {
	if !m.inline && !item.Disabled && !item.IsSeparator && !item.IsHeader && item.SubLabel != "" {
		return 2
	}
	return 1
}

// ctxChromeW is the box's width beyond menuW: the borders, the marker
// column and the right padding. A title needs a marker column each side;
// in the top border, also a connector each side (titleBorderExtra), which a
// large title bar doesn't have (largeTitleExtra).
const (
	ctxChromeW       = 2 + 1 + 1
	titleBorderExtra = 4
	largeTitleExtra  = 2
)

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
	// Centred: the room right of the title, half the spare, takes the icon.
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

// ctxMarkW is the columns a checkbox or radio button takes before a label:
// the glyph and a space.
const ctxMarkW = 3 + 1

// subLabelIndent is how far a description sits in from its label when
// descriptions go underneath.
const subLabelIndent = 2

// contextBracketSlots returns the glyphs a focused row's label is bracketed
// with when Menu Brackets is on, and the columns each takes. Every row keeps
// those columns either way, as menus do, so the setting never moves a label.
func contextBracketSlots() (open, closeCh string, openW, closeW int) {
	open, closeCh = bracketGlyphs(GetActiveContext())
	return open, closeCh, lipgloss.Width(open), lipgloss.Width(closeCh)
}

// ContextMenuModel is a small positioned popup menu that appears near the cursor.
// It is designed to be shown via ShowDialogMsg so AppModel stacks it on the dialog stack.
//
// Positioning: the model stores the raw right-click coordinates (clickX, clickY).
// IsMaximized() returns true so model_view.go uses DialogMaximized mode, giving
// lx=EdgeIndent(1), ly=ContentStartY(1)=3. The Layers() method compensates with
// layer.X = menuX-lx, layer.Y = menuY-ly so the menu lands at exactly (menuX, menuY).
type ContextMenuModel struct {
	items   []ContextMenuItem
	cursor  int // currently highlighted item index
	clickX  int // original right-click screen position
	clickY  int
	screenW int
	screenH int

	// Computed positions (set in recalculate)
	menuX int
	menuY int
	menuW int    // inner content width (without border)
	title string // shown in the top border
	isSub bool   // a submenu: its title stays small, as a dialog submenu's does
	// inline puts every description on its label's line, a space after the
	// furthest end of a described row's label, marker, close bracket or
	// expand glyph (labelColW), when the whole menu fits that way.
	inline    bool
	labelColW int
	// markIndents are the indents with a checkbox or radio button row; every
	// row at one of them keeps the columns for one (markW), so its labels
	// line up.
	markIndents map[int]bool
	menuH       int // inner content height (without border)
	// marks gives every row the changed markers' columns (see
	// ContextMenuItem.Changed); titleChanged and titleMarks mark the title.
	marks, titleChanged, titleMarks bool

	offset     int // scroll offset for long menus
	maxVisible int // max items to show at once (default 12)

	subMenu  *ContextMenuModel // open submenu, managed internally
	isClosed bool              // set when submenu wants to close (signals parent to nil it)
	picked   bool              // with isClosed: closed by a pick, whose command the parent runs

	build func() []ContextMenuItem // rebuilds the items (SetBuilder); nil: they're fixed
}

// NewContextMenuModel creates a context menu positioned near (clickX, clickY).
// screenW and screenH are the full terminal dimensions.
func NewContextMenuModel(clickX, clickY, screenW, screenH int, items []ContextMenuItem) *ContextMenuModel {
	head, items := splitTitle(items)
	m := &ContextMenuModel{
		title:        head.Label,
		titleChanged: head.Changed,
		titleMarks:   head.MarksChanges || head.Changed,
		items:        items,
		cursor:       0,
		clickX:       clickX,
		clickY:       clickY,
		screenW:      screenW,
		screenH:      screenH,
		maxVisible:   12,
	}
	m.cursor = m.firstSelectable()
	m.recalculate()
	return m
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
	if m.build == nil {
		return
	}
	head, items := splitTitle(m.build())
	m.titleChanged, m.titleMarks = head.Changed, head.MarksChanges || head.Changed
	m.setItems(items)
}

// setItems puts items in the menu, keeping the highlight and passing an
// open submenu its new items, or closing it when its row has none.
func (m *ContextMenuModel) setItems(items []ContextMenuItem) {
	m.items = items
	if m.cursor >= len(items) || items[m.cursor].IsSeparator || items[m.cursor].IsHeader || items[m.cursor].Disabled {
		m.cursor = m.firstSelectable()
	}
	m.recalculate()
	if m.subMenu == nil {
		return
	}
	if len(items) == 0 {
		m.subMenu = nil
		return
	}
	if subs := items[m.cursor].SubItems; len(subs) > 0 && !items[m.cursor].Disabled {
		m.subMenu.setItems(subs)
		m.placeSubMenu()
	} else {
		m.subMenu = nil
	}
}

// IsMaximized satisfies the interface checked by model_view.go.
// Returning true makes model_view.go use DialogMaximized positioning.
// Our Layers() compensates using the same layout values.
func (m *ContextMenuModel) IsMaximized() bool { return true }

// Init implements tea.Model.
func (m *ContextMenuModel) Init() tea.Cmd { return nil }

// HelpText returns the help text for the currently focused item (for the helpline).
func (m *ContextMenuModel) HelpText() string {
	if m.cursor >= 0 && m.cursor < len(m.items) {
		return m.items[m.cursor].Help
	}
	return ""
}

// --- internal helpers ---

func (m *ContextMenuModel) recalculate() {
	// Compute content width = max label/sublabel length, capped to screen.
	// Items with SubItems get a space and an expand glyph (2 extra columns).
	// Every item label keeps a bracket slot on each side.
	// Descriptions share their labels' lines, in their own column, when the
	// whole menu fits that way; otherwise they all go underneath, except
	// disabled items', which are left off.
	_, _, openW, closeW := contextBracketSlots()
	m.markIndents = map[int]bool{}
	m.marks = false
	for _, item := range m.items {
		if item.marked() {
			m.markIndents[item.Indent] = true
		}
		m.marks = m.marks || item.Changed || item.MarksChanges
	}
	changeW := m.changeMarkW()
	labelW, colW, stackedW, descW := 0, 0, 0, 0
	for _, item := range m.items {
		if item.IsSeparator {
			if item.Label != "" {
				// From the marker column: a dash, the label, a dash.
				labelW = max(labelW, lipgloss.Width(item.Label)+1)
			}
			continue
		}
		if item.IsHeader {
			// A header starts in the marker column, outside the columns.
			labelW = max(labelW, lipgloss.Width(item.Label)-1)
			continue
		}
		// The row ends after its label, changed marker, close slot and any
		// expand glyph; a description follows the furthest end a space on.
		w := item.Indent + m.markW(item) + openW + 2*changeW + lipgloss.Width(item.Label) + closeW
		if len(item.SubItems) > 0 {
			w += 2 // space and expand glyph
		}
		labelW = max(labelW, w)
		// Only labels with a description place the description column.
		if item.SubLabel == "" {
			continue
		}
		colW = max(colW, w)
		// A description showing a radio list's pick has room for any pick.
		subW := max(lipgloss.Width(item.SubLabel), item.choiceW())
		descW = max(descW, subW)
		if !item.Disabled {
			stackedW = max(stackedW, item.Indent+m.markW(item)+openW+changeW+subLabelIndent+subW)
		}
	}
	labelW = max(labelW, m.topRowW()-(ctxChromeW-2))
	// Cap to screen
	maxAllowedW := m.screenW - 4
	if maxAllowedW < 12 {
		maxAllowedW = 12
	}
	inlineW := max(labelW, colW+1+descW)
	m.inline = descW > 0 && inlineW+ctxChromeW <= maxAllowedW
	m.labelColW = colW
	maxW := max(labelW, stackedW)
	if m.inline {
		maxW = inlineW
	}
	if maxW < 8 {
		maxW = 8
	}
	totalBoxW := maxW + ctxChromeW
	if totalBoxW > maxAllowedW {
		totalBoxW = maxAllowedW
		maxW = totalBoxW - ctxChromeW
	}
	m.menuW = maxW

	// Visible item count (capped to maxVisible items).
	visibleItems := len(m.items)
	if visibleItems > m.maxVisible {
		visibleItems = m.maxVisible
	}

	// Total display rows = sum of itemHeight for each visible item.
	visibleRows := 0
	for i, item := range m.items {
		if i >= visibleItems {
			break
		}
		visibleRows += m.itemHeight(item)
	}
	m.menuH = visibleRows

	// The rows, the top border with any large title bar, the bottom border.
	totalBoxH := visibleRows + m.topRows() + 1

	// Compute position: prefer right/below click
	x := m.clickX + 1
	y := m.clickY

	// Clamp to screen edges
	if x+totalBoxW > m.screenW-1 {
		x = m.screenW - 1 - totalBoxW
	}
	if y+totalBoxH > m.screenH-1 {
		y = m.screenH - 1 - totalBoxH
	}
	if x < 1 {
		x = 1
	}
	if y < 1 {
		y = 1
	}

	m.menuX = x
	m.menuY = y
}

func (m *ContextMenuModel) firstSelectable() int {
	for i, item := range m.items {
		if !item.IsSeparator && !item.IsHeader && !item.Disabled {
			return i
		}
	}
	return 0
}

func (m *ContextMenuModel) moveCursor(delta int) {
	next := m.cursor + delta
	// Skip separators, headers, and disabled items
	for next >= 0 && next < len(m.items) && (m.items[next].IsSeparator || m.items[next].IsHeader || m.items[next].Disabled) {
		next += delta
	}
	if next < 0 || next >= len(m.items) {
		return
	}
	m.cursor = next
	// Adjust scroll offset (relative to scrollable items, i.e. after pinned header)
	pinned := m.pinnedCount()
	scrollCursor := m.cursor - pinned
	scrollVisible := m.maxVisible - pinned
	if scrollCursor < m.offset {
		m.offset = scrollCursor
	}
	if scrollCursor >= m.offset+scrollVisible {
		m.offset = scrollCursor - scrollVisible + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

// jumpToLetter moves the cursor to the next enabled item whose label starts
// with letter, wrapping around, as a menu's hotkeys do.
func (m *ContextMenuModel) jumpToLetter(letter string) {
	letter = strings.ToLower(letter)
	for i := 1; i <= len(m.items); i++ {
		idx := (m.cursor + i) % len(m.items)
		it := m.items[idx]
		if it.IsSeparator || it.IsHeader || it.Disabled {
			continue
		}
		if r := []rune(strings.TrimSpace(it.Label)); len(r) > 0 && strings.ToLower(string(r[0])) == letter {
			m.moveCursor(idx - m.cursor)
			return
		}
	}
}

func (m *ContextMenuModel) scrollBy(delta int) {
	pinned := m.pinnedCount()
	scrollable := len(m.items) - pinned
	scrollVisible := m.maxVisible - pinned
	m.offset += delta
	if m.offset < 0 {
		m.offset = 0
	}
	maxOff := scrollable - scrollVisible
	if maxOff < 0 {
		maxOff = 0
	}
	if m.offset > maxOff {
		m.offset = maxOff
	}
	// Keep cursor within visible scrollable range
	isUnselectable := func(i int) bool {
		return m.items[i].IsSeparator || m.items[i].IsHeader || m.items[i].Disabled
	}
	scrollCursor := m.cursor - pinned
	if scrollCursor < m.offset {
		m.cursor = m.offset + pinned
		for m.cursor < len(m.items) && isUnselectable(m.cursor) {
			m.cursor++
		}
	}
	if scrollCursor >= m.offset+scrollVisible {
		m.cursor = m.offset + scrollVisible - 1 + pinned
		for m.cursor >= 0 && isUnselectable(m.cursor) {
			m.cursor--
		}
	}
}

func (m *ContextMenuModel) executeSelected() tea.Cmd {
	if m.cursor < 0 || m.cursor >= len(m.items) {
		return func() tea.Msg { return CloseDialogMsg{} }
	}
	item := m.items[m.cursor]
	if item.Disabled {
		return nil
	}
	if action := item.Action; action != nil {
		// A radio pick in a submenu closes the submenu, back to the menu
		// showing the pick.
		if item.IsRadioButton && m.isSub {
			m.isClosed, m.picked = true, true
		}
		return action
	}
	if len(item.SubItems) > 0 {
		m.openSubMenu()
		return nil
	}
	return func() tea.Msg { return CloseDialogMsg{} }
}

// openSubMenu opens the focused item's submenu, if it has one, beside the
// menu so the menu stays in view.
func (m *ContextMenuModel) openSubMenu() {
	if m.cursor < 0 || m.cursor >= len(m.items) {
		return
	}
	item := m.items[m.cursor]
	if item.Disabled || len(item.SubItems) == 0 {
		return
	}
	// Count display rows from top of menu to the selected item
	rowOffset := 0
	for i := m.offset; i < m.cursor; i++ {
		rowOffset += m.itemHeight(m.items[i])
	}
	subClickY := m.menuY + m.topRows() - 1 + rowOffset
	// Titled with the row that opened it, in its top border; placeSubMenu
	// sets its column.
	sub := NewContextMenuModel(m.menuX, subClickY, m.screenW, m.screenH, item.SubItems)
	sub.title, sub.isSub = item.Label, true
	m.subMenu = sub
	m.placeSubMenu()
}

// subOverlap is how far a submenu's box sits over its parent's edge; its
// shadow shows it lies on top.
const subOverlap = 2

// placeSubMenu sizes the open submenu and puts its box over the parent's
// right edge (recalculate places a box one column past its click). Pushed
// back from the screen's right edge it would cover more of the parent, so it
// opens over the parent's left edge instead, when that fits.
func (m *ContextMenuModel) placeSubMenu() {
	sub := m.subMenu
	rightX := m.menuX + m.menuW + ctxChromeW - subOverlap
	sub.clickX = rightX - 1
	sub.recalculate()
	if sub.menuX != rightX {
		if leftX := m.menuX - (sub.menuW + ctxChromeW) + subOverlap; leftX >= 1 {
			sub.menuX = leftX
		}
	}
}

// pinnedCount returns the number of leading header/separator items that are
// always shown at the top regardless of scroll offset.
func (m *ContextMenuModel) pinnedCount() int {
	for i, item := range m.items {
		if !item.IsHeader && !item.IsSeparator {
			return i
		}
	}
	return len(m.items)
}

func (m *ContextMenuModel) visibleItems() []ContextMenuItem {
	pinned := m.pinnedCount()
	scrollable := m.items[pinned:]
	end := m.offset + m.maxVisible - pinned
	if end > len(scrollable) {
		end = len(scrollable)
	}
	if m.offset > len(scrollable) {
		return m.items[:pinned]
	}
	return append(m.items[:pinned:pinned], scrollable[m.offset:end]...)
}

// parseIntSafe parses an integer string, returning -1 on failure.
func parseIntSafe(s string) int {
	n := 0
	if s == "" {
		return -1
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// itoa converts an int to a decimal string without importing strconv.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// AppendContextMenuTail appends a separator, a Clipboard submenu (if clipItems is non-empty),
// another separator, and a Help item to the given items slice.
// If hCtx is provided, it will be used when triggering the Help dialog.
func AppendContextMenuTail(items []ContextMenuItem, clipItems []ContextMenuItem, hCtx *HelpContext) []ContextMenuItem {
	// Add separator before tail items if list is not empty and last item isn't a separator
	if len(items) > 0 && !items[len(items)-1].IsSeparator {
		items = append(items, ContextMenuItem{IsSeparator: true})
	}

	// Clipboard Submenu
	if len(clipItems) > 0 {
		items = append(items, ContextMenuItem{
			Label:    "Clipboard",
			Help:     "Access clipboard operations.",
			SubItems: clipItems,
		})
	}

	// Another separator before Help (if we added Clipboard or had prior items)
	if len(items) > 0 && !items[len(items)-1].IsSeparator {
		items = append(items, ContextMenuItem{IsSeparator: true})
	}

	// Help Item
	items = append(items, ContextMenuItem{
		Label: "Help",
		Help:  "Display keyboard shortcuts and context information (F1 or ?).",
		Action: func() tea.Msg {
			return TriggerHelpMsg{CapturedContext: hCtx}
		},
	})

	return items
}
