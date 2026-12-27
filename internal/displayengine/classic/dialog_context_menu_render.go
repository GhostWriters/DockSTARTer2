package classic

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// keyed renders label with its first letter, the hotkey, in key and the
// rest in style.
func keyed(label string, key, style lipgloss.Style) string {
	r := []rune(label)
	if len(r) == 0 {
		return ""
	}
	return key.Render(string(r[0])) + style.Render(string(r[1:]))
}

// blank renders n columns of a context menu's background.
func blank(n int) string {
	return theme.ThemeSemanticStyle("{{|Dialog|}}").Render(strutil.Repeat(" ", max(n, 0)))
}

// padTo returns text, cut to width columns, in style, and blanks up to width.
func padTo(text string, width int, style lipgloss.Style) string {
	text = TruncateRight(text, width)
	return style.Render(text) + blank(width-lipgloss.Width(text))
}

// rowLabel returns item's label, cut to leave room for the rest of its row.
func (m *ContextMenuModel) rowLabel(item ContextMenuItem) string {
	return TruncateRight(item.Label, m.menuW-m.rowW(item, ""))
}

// markCell renders the columns before a label for checkboxes: item's
// checkbox or radio button and a space, drawn as menu lists draw them, or
// blank for a row without one. Empty at an indent with none.
func (m *ContextMenuModel) markCell(item ContextMenuItem, focused bool) string {
	if !item.marked() {
		return blank(m.markW(item))
	}
	ctx := GetActiveContext()
	mode := ctx.CheckboxBrackets
	if item.IsRadioButton {
		mode = ctx.RadioBrackets
	}
	content, bracket := checkboxStylePair(item.IsRadioButton, item.Checked, focused, item.Disabled)
	return renderCheckbox(item.IsRadioButton, item.Checked, ctx.LineCharacters, focused, mode, content, bracket) + blank(1)
}

// changeMarks puts a rendered label between its changed markers, or their columns.
func (m *ContextMenuModel) changeMarks(item ContextMenuItem, label string) string {
	switch {
	case item.Changed:
		left, right := RenderChangedMarkers(GetActiveContext())
		return left + label + right
	case m.marks:
		return blank(1) + label + blank(1)
	}
	return label
}

// expandGlyph returns the glyph of a row with a submenu, pointing down while that's open.
func expandGlyph(open bool) string {
	lineChars := GetActiveContext().LineCharacters
	switch {
	case open && lineChars:
		return subMenuExpanded
	case open:
		return subMenuExpandedAscii
	case lineChars:
		return subMenuCollapsed
	}
	return subMenuCollapsedAscii
}

// renderItem returns item i's rows, from border to border. Labels are drawn as menus draw
// their tags, the first letter as a hotkey, and descriptions as menus draw theirs. Only
// those take the focused style; the brackets hug the label on the dialog's background.
func (m *ContextMenuModel) renderItem(i int) []string {
	ctx := GetActiveContext()
	dialog := theme.ThemeSemanticStyle("{{|Dialog|}}")
	item := m.items[i]
	switch {
	case item.IsSeparator:
		// From the marker column to a column short of the border, with any label after
		// one dash, like a menu's category line: "─Label───".
		line := "─"
		if !ctx.LineCharacters {
			line = "-"
		}
		bar := line
		if item.Label != "" {
			bar += TruncateRight(item.Label, m.menuW)
		}
		bar += strutil.Repeat(line, m.menuW+1-lipgloss.Width(bar))
		return []string{dialog.Render(bar + " ")}
	case item.IsHeader:
		return []string{padTo(item.Label, m.menuW+1, theme.ThemeSemanticStyle("{{|EnvBuiltin|}}").Bold(true)) + blank(1)}
	}

	focused := i == m.cursor && !item.Disabled
	var keyStyle, labelStyle, descStyle lipgloss.Style
	marker := blank(1)
	switch {
	case item.Disabled:
		keyStyle, _ = ResolveDisabledStyle("TagKey")
		labelStyle, _ = ResolveDisabledStyle("Tag")
		descStyle, _ = ResolveDisabledStyle("Item")
		// As a menu's lock gutter does.
		glyph := lockedMarker
		if !ctx.LineCharacters {
			glyph = lockedMarkerAscii
		}
		marker = RenderThemeText("{{|MarkerLocked|}}"+glyph+"{{[-]}}", dialog)
	case focused:
		keyStyle = theme.ThemeSemanticStyle("{{|TagKeyFocused|}}")
		labelStyle = theme.ThemeSemanticStyle("{{|TagFocused|}}")
		descStyle = theme.ThemeSemanticStyle("{{|ItemFocused|}}")
	default:
		keyStyle = theme.ThemeSemanticStyle("{{|TagKey|}}")
		labelStyle = theme.ThemeSemanticStyle("{{|Tag|}}")
		descStyle = theme.ThemeSemanticStyle("{{|Item|}}")
	}

	openW, closeW := contextBracketSlots()
	lead := marker + blank(item.Indent)
	open, closeCh := blank(openW), blank(closeW)
	if focused && ctx.MenuBrackets {
		var bracket string
		bracket, closeCh = tagBrackets(ctx, dialog)
		if item.marked() {
			// The brackets go around the box too, in the column before it.
			lead = blank(1+item.Indent-openW) + bracket
		} else {
			open = bracket
		}
	}
	label := m.rowLabel(item)
	row := lead + m.markCell(item, focused) + open + m.changeMarks(item, keyed(label, keyStyle, labelStyle)) + closeCh
	if len(item.SubItems) > 0 {
		row += blank(1) + dialog.Render(expandGlyph(m.subMenu != nil && i == m.cursor))
	}
	used := m.rowW(item, label)
	if m.inline && item.SubLabel != "" {
		row += blank(m.labelColW+1-used) + padTo(item.SubLabel, m.menuW-m.labelColW-1, descStyle)
	} else {
		row += blank(m.menuW - used)
	}
	rows := []string{MaintainBackground(row+blank(1), dialog)}
	if m.itemHeight(item) == 2 {
		col := m.subLabelCol(item)
		rows = append(rows, MaintainBackground(blank(1+col)+padTo(item.SubLabel, m.menuW-col, descStyle)+blank(1), dialog))
	}
	return rows
}

// ViewString renders the context menu as a string.
func (m *ContextMenuModel) ViewString() string {
	if m.menuW <= 0 {
		return ""
	}
	var rows []string
	for i := m.offset; i < m.shownEnd(); i++ {
		rows = append(rows, m.renderItem(i)...)
	}
	rowW := m.menuW + ctxChromeW - 2 // inside the borders
	for len(rows) < m.menuH {        // a taller item that's left out
		rows = append(rows, blank(rowW))
	}

	// Only the innermost open menu takes the keys, so only it has a focused
	// border and title markers. A submenu's title is drawn as a submenu's, a menu's as a
	// dialog's.
	ctx := GetActiveContext()
	focused := m.subMenu == nil
	titleTag := "Title"
	if m.isSub {
		titleTag = "TitleSubMenu"
		if focused {
			titleTag = "TitleSubMenuFocused"
		}
	}
	box := RenderBorderedBoxCtx(m.title, strings.Join(rows, "\n"), rowW, 0, focused, true, false, m.titleAlign(), titleTag, ctx,
		TitleBarState{Show: true, Widgets: ctxMenuWidgets, Changed: m.titleChanged, MarksChanges: m.titleMarks})

	last := m.lastOffset()
	if last == 0 || !ctx.DrawBorders {
		return box
	}
	// How far a menu too long for the screen is scrolled, as lists show it.
	border := squareBorder(ctx.LineCharacters, focused)
	if ctx.slanted() {
		border = slantedBorder(ctx.LineCharacters, focused)
	}
	tail := bottomBorderTail(border, ctx.darkEdge(), focused, scrollPercentLabel(float64(m.offset)/float64(last)), 2, ctx)
	bottom := strings.LastIndex(box, "\n") + 1
	return box[:bottom] + TruncateRight(box[bottom:], rowW+2-lipgloss.Width(tail)) + tail
}

// View implements tea.Model.
func (m *ContextMenuModel) View() tea.View { return tea.NewView(m.ViewString()) }

// Layers returns the menu and its open submenus, each one's shadow, one below it, still
// above the menu that opened it.
func (m *ContextMenuModel) Layers() []*lipgloss.Layer {
	var layers []*lipgloss.Layer
	x, y, z, id := GetLayout().EdgeIndent, GetActiveContentStartY(), ZScreen, "Dialog.ContextMenu"
	for menu := m; menu != nil; menu = menu.subMenu {
		if content := menu.ViewString(); content != "" {
			layers = append(layers, lipgloss.NewLayer(content).X(menu.menuX-x).Y(menu.menuY-y).Z(z).ID(id))
		}
		z += 2
		id += ".Sub"
	}
	return layers
}

// GetHitRegions implements HitRegionProvider. The menu's place is its own, whatever the
// offsets are.
func (m *ContextMenuModel) GetHitRegions(offsetX, offsetY int) []HitRegion {
	if m.menuW <= 0 {
		return nil
	}
	totalW := m.menuW + ctxChromeW
	regions := []HitRegion{{
		ID:     "ctxmenu.bg",
		X:      m.menuX,
		Y:      m.menuY,
		Width:  totalW,
		Height: m.menuH + m.topRows() + 1,
		ZOrder: ZDialog + 5,
		Label:  "Context Menu",
	}}
	// The close icon, above the menu's rows but below any submenu's regions.
	for _, r := range TitleBarHitRegionsFor("ctxmenu", m.menuX, m.menuY, totalW, m.largeTitle(), ctxMenuWidgets, 0) {
		r.ZOrder = ZDialog + 11
		regions = append(regions, r)
	}

	rowY := m.menuY + m.topRows()
	for i := m.offset; i < m.shownEnd(); i++ {
		item := m.items[i]
		h := m.itemHeight(item)
		if !item.IsSeparator && !item.IsHeader {
			regions = append(regions, HitRegion{
				ID:     "ctxmenu.item-" + strconv.Itoa(i),
				X:      m.menuX + 1,
				Y:      rowY,
				Width:  totalW - 2,
				Height: h,
				ZOrder: ZDialog + 10,
				Label:  item.Label,
			})
		}
		if item.split() {
			// The arrow, which opens the submenu, and the space on either side.
			regions = append(regions, HitRegion{
				ID:     "ctxmenu.arrow-" + strconv.Itoa(i),
				X:      m.menuX + 2 + m.rowW(item, m.rowLabel(item)) - ctxExpandW,
				Y:      rowY,
				Width:  3,
				Height: 1,
				ZOrder: ZDialog + 11,
				Label:  item.Label,
			})
		}
		rowY += h
	}

	if m.subMenu != nil {
		for _, r := range m.subMenu.GetHitRegions(offsetX, offsetY) {
			r.ID = "ctxmenu.sub." + r.ID
			r.ZOrder += 20 // above this menu's
			regions = append(regions, r)
		}
	}
	// A right-click acts on a menu's rows as a left-click does.
	for i := range regions {
		regions[i].RightClick = true
	}
	return regions
}
