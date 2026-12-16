package classic

import (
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

// rowLabel returns item's label, cut to leave room for the rest of its row.
func (m *ContextMenuModel) rowLabel(item ContextMenuItem) string {
	_, _, openW, closeW := contextBracketSlots()
	arrowW := 0
	if len(item.SubItems) > 0 {
		arrowW = 2 // space and expand glyph
	}
	label := item.Label
	if room := m.menuW - item.Indent - m.markW(item) - openW - closeW - arrowW; lipgloss.Width(label) > room {
		label = TruncateRight(label, max(0, room))
	}
	return label
}

// markCell renders the columns before a label for checkboxes: item's
// checkbox or radio button and a space, drawn as menu lists draw them, or
// blank for a row without one. Empty at an indent with none.
func (m *ContextMenuModel) markCell(item ContextMenuItem, focused bool, bg lipgloss.Style) string {
	w := m.markW(item)
	if w == 0 {
		return ""
	}
	if !item.marked() {
		return bg.Render(strutil.Repeat(" ", w))
	}
	ctx := GetActiveContext()
	mode := ctx.CheckboxBrackets
	if item.IsRadioButton {
		mode = ctx.RadioBrackets
	}
	content, bracket := checkboxStylePair(item.IsRadioButton, item.Checked, focused, item.Disabled)
	return renderCheckbox(item.IsRadioButton, item.Checked, ctx.LineCharacters, focused, mode, content, bracket) + bg.Render(" ")
}

// ViewString renders the context menu as a string.
func (m *ContextMenuModel) ViewString() string {
	if m.menuW <= 0 {
		return ""
	}

	ctx := GetActiveContext()
	bgStyle := theme.ThemeSemanticStyle("{{|Dialog|}}")
	// Labels are drawn as menus draw their tags, first letter as the hotkey.
	normalStyle := theme.ThemeSemanticStyle("{{|Tag|}}")
	selectedStyle := theme.ThemeSemanticStyle("{{|TagFocused|}}")
	keyStyle := theme.ThemeSemanticStyle("{{|TagKey|}}")
	keySelStyle := theme.ThemeSemanticStyle("{{|TagKeyFocused|}}")
	keyDisabledStyle, _ := ResolveDisabledStyle("TagKey")
	// Descriptions are drawn as menus draw theirs.
	itemStyle := theme.ThemeSemanticStyle("{{|Item|}}")
	itemSelStyle := theme.ThemeSemanticStyle("{{|ItemFocused|}}")
	disabledStyle, _ := ResolveDisabledStyle("Tag")
	itemDisabledStyle, _ := ResolveDisabledStyle("Item")
	open, closeCh, openW, closeW := contextBracketSlots()
	openSlot, closeSlot := strutil.Repeat(" ", openW), strutil.Repeat(" ", closeW)
	rowW := m.menuW + ctxChromeW - 2 // inside the borders

	// Compute which items are visible
	visible := m.visibleItems()
	pinned := m.pinnedCount()

	var lines []string
	for vi, item := range visible {
		var absIdx int
		if vi < pinned {
			absIdx = vi
		} else {
			absIdx = pinned + m.offset + (vi - pinned)
		}
		if item.IsSeparator {
			sepChar := "─"
			if !ctx.LineCharacters {
				sepChar = "-"
			}
			// A line separates groups, from the marker column to a column
			// short of the right border. A labeled one carries its label
			// after one dash, like a menu's category line: "─Label───".
			bar := strutil.Repeat(sepChar, m.menuW+1)
			if item.Label != "" {
				lbl := item.Label
				if room := m.menuW; lipgloss.Width(lbl) > room {
					lbl = TruncateRight(lbl, max(0, room))
				}
				bar = sepChar + lbl + strutil.Repeat(sepChar, max(0, m.menuW-lipgloss.Width(lbl)))
			}
			lines = append(lines, bgStyle.Render(bar+" "))
			continue
		}
		if item.IsHeader {
			headerStyle := theme.ThemeSemanticStyle("{{|EnvBuiltin|}}").Bold(true)
			// A header past the first row starts in the marker column, as a
			// line does.
			lbl := item.Label
			if lipgloss.Width(lbl) > m.menuW+1 {
				lbl = TruncateRight(lbl, m.menuW+1)
			}
			pad := max(0, m.menuW+1-lipgloss.Width(lbl))
			lines = append(lines, headerStyle.Render(lbl)+bgStyle.Render(strutil.Repeat(" ", pad)+" "))
			continue
		}

		focused := absIdx == m.cursor && !item.Disabled
		// The indent, then any checkbox or radio button and its space.
		indent := bgStyle.Render(strutil.Repeat(" ", item.Indent)) + m.markCell(item, focused, bgStyle)
		arrow := ""
		if len(item.SubItems) > 0 {
			// The expand glyph used elsewhere: down while its submenu is open.
			expanded := m.subMenu != nil && absIdx == m.cursor
			glyph := subMenuCollapsed
			switch {
			case expanded && ctx.LineCharacters:
				glyph = subMenuExpanded
			case expanded:
				glyph = subMenuExpandedAscii
			case !ctx.LineCharacters:
				glyph = subMenuCollapsedAscii
			}
			arrow = " " + glyph
		}
		label := m.rowLabel(item)
		changeW := m.changeMarkW()
		used := item.Indent + m.markW(item) + openW + 2*changeW + lipgloss.Width(label) + closeW + lipgloss.Width(arrow)
		// marked puts the label between its changed markers' columns.
		marked := func(s string) string {
			if !m.marks {
				return s
			}
			if item.Changed {
				l, r := RenderChangedMarkers(ctx)
				return l + s + r
			}
			return bgStyle.Render(" ") + s + bgStyle.Render(" ")
		}
		// tail renders the row after the close slot: the description in
		// style when it shares the line, then the fill. Only the label and
		// description take their own styles; the rest is the dialog's, as in
		// menus.
		tail := func(style lipgloss.Style) string {
			if !m.inline || item.SubLabel == "" {
				return bgStyle.Render(arrow + strutil.Repeat(" ", max(0, m.menuW-used)) + " ")
			}
			desc := item.SubLabel
			if room := m.menuW - m.labelColW - 1; lipgloss.Width(desc) > room {
				desc = TruncateRight(desc, max(0, room))
			}
			fill := max(0, m.menuW-m.labelColW-1-lipgloss.Width(desc))
			return bgStyle.Render(arrow+strutil.Repeat(" ", max(0, m.labelColW+1-used))) +
				style.Render(desc) + bgStyle.Render(strutil.Repeat(" ", fill)+" ")
		}
		lead := bgStyle.Render(" ") + indent + bgStyle.Render(openSlot)
		closeB := bgStyle.Render(closeSlot)

		// sub renders a description line indented under the label, only its
		// text in style.
		sub := func(style lipgloss.Style) string {
			sl := item.SubLabel
			lead := item.Indent + m.markW(item) + openW + changeW + subLabelIndent
			if room := m.menuW - lead; lipgloss.Width(sl) > room {
				sl = TruncateRight(sl, max(0, room))
			}
			pad := max(0, m.menuW-lead-lipgloss.Width(sl))
			return bgStyle.Render(" "+strutil.Repeat(" ", lead)) + style.Render(sl) + bgStyle.Render(strutil.Repeat(" ", pad)+" ")
		}

		if item.Disabled {
			// The marker column marks the row unavailable, as a menu's lock
			// gutter does.
			marker := lockedMarker
			if !ctx.LineCharacters {
				marker = lockedMarkerAscii
			}
			mark := RenderThemeText("{{|MarkerLocked|}}"+marker+"{{[-]}}", bgStyle)
			row := mark + indent + bgStyle.Render(openSlot) + marked(keyed(label, keyDisabledStyle, disabledStyle)) + closeB + tail(itemDisabledStyle)
			lines = append(lines, MaintainBackground(row, bgStyle))
		} else if focused {
			// Only the label is highlighted, as only a menu's tag is; the
			// brackets, when on, hug it on the dialog background. A checkbox
			// or radio row is bracketed whole: the opening bracket takes the
			// column before its box, the closing one the label's close slot.
			row := lead + marked(keyed(label, keySelStyle, selectedStyle)) + closeB + tail(itemSelStyle)
			if ctx.MenuBrackets && item.marked() {
				openB := RenderThemeText("{{[-]}}{{|TagBrackets|}}"+open+"{{[-]}}", bgStyle)
				closeBr := RenderThemeText("{{[-]}}{{|TagBrackets|}}"+closeCh+"{{[-]}}", bgStyle)
				before := bgStyle.Render(strutil.Repeat(" ", max(0, 1+item.Indent-lipgloss.Width(open)))) + openB
				row = before + m.markCell(item, focused, bgStyle) + bgStyle.Render(openSlot) + marked(keyed(label, keySelStyle, selectedStyle)) + closeBr + tail(itemSelStyle)
			} else if ctx.MenuBrackets {
				openB := RenderThemeText("{{[-]}}{{|TagBrackets|}}"+open+"{{[-]}}", bgStyle)
				closeBr := RenderThemeText("{{[-]}}{{|TagBrackets|}}"+closeCh+"{{[-]}}", bgStyle)
				row = bgStyle.Render(" ") + indent + openB + marked(keyed(label, keySelStyle, selectedStyle)) + closeBr + tail(itemSelStyle)
			}
			lines = append(lines, MaintainBackground(row, bgStyle))
			if !m.inline && item.SubLabel != "" {
				lines = append(lines, MaintainBackground(sub(itemSelStyle), bgStyle))
			}
		} else {
			lines = append(lines, MaintainBackground(lead+marked(keyed(label, keyStyle, normalStyle))+closeB+tail(itemStyle), bgStyle))
			if !m.inline && item.SubLabel != "" {
				lines = append(lines, MaintainBackground(sub(itemStyle), bgStyle))
			}
		}
	}

	content := strings.Join(lines, "\n")

	// Only the innermost open menu takes the keys, so only it has a focused
	// border and title markers; a menu with a submenu open is unfocused.
	focused := m.subMenu == nil
	tbs := TitleBarState{Show: true, Widgets: ctxMenuWidgets, Changed: m.titleChanged, MarksChanges: m.titleMarks}
	// A submenu's title is drawn as a submenu's, small, following the
	// Submenu Title Align setting.
	if m.isSub {
		tag := "TitleSubMenu"
		if focused {
			tag = "TitleSubMenuFocused"
		}
		return RenderBorderedBoxCtx(m.title, content, rowW, 0, focused, true, false, m.titleAlign(), tag, ctx, tbs)
	}
	// The title is drawn as a dialog's, a large title bar with Large Title
	// Bars on, always on the left.
	return RenderBorderedBoxCtx(m.title, content, rowW, 0, focused, true, false, m.titleAlign(), "Title", ctx, tbs)
}

// View implements tea.Model.
func (m *ContextMenuModel) View() tea.View {
	v := tea.NewView(m.ViewString())
	v.MouseMode = tea.MouseModeCellMotion
	v.AltScreen = true
	return v
}

// Layers implements LayeredView.
// model_view.go adds lx, ly (DialogMaximized offsets) to our layer X/Y.
// We compensate so the menu lands at exactly (menuX, menuY) in screen coordinates.
func (m *ContextMenuModel) Layers() []*lipgloss.Layer {
	content := m.ViewString()
	if content == "" {
		return nil
	}
	layout := GetLayout()
	lx := layout.EdgeIndent
	ly := GetActiveContentStartY()
	layerX := m.menuX - lx
	layerY := m.menuY - ly
	layers := []*lipgloss.Layer{
		lipgloss.NewLayer(content).X(layerX).Y(layerY).Z(ZScreen).ID("Dialog.ContextMenu"),
	}
	if m.subMenu != nil {
		subContent := m.subMenu.ViewString()
		if subContent != "" {
			subX := m.subMenu.menuX - lx
			subY := m.subMenu.menuY - ly
			// Two up, so its shadow (one below it) still sits above the menu.
			layers = append(layers, lipgloss.NewLayer(subContent).X(subX).Y(subY).Z(ZScreen+2).ID("Dialog.ContextMenu.Sub"))
		}
	}
	return layers
}

// GetHitRegions implements the hit-region interface so mouse events route correctly.
func (m *ContextMenuModel) GetHitRegions(offsetX, offsetY int) []HitRegion {
	if m.menuW <= 0 {
		return nil
	}
	var regions []HitRegion

	// The full box (border included) as a background catch-all
	totalW := m.menuW + ctxChromeW
	totalH := m.menuH + m.topRows() + 1 // menuH is already in display rows
	regions = append(regions, HitRegion{
		ID:     "ctxmenu.bg",
		X:      m.menuX,
		Y:      m.menuY,
		Width:  totalW,
		Height: totalH,
		ZOrder: ZDialog + 5,
		Label:  "Context Menu",
	})
	// The close icon, above the menu's rows but below any submenu's regions.
	for _, r := range TitleBarHitRegionsFor("ctxmenu", m.menuX, m.menuY, totalW, m.largeTitle(), ctxMenuWidgets, 0) {
		r.ZOrder = ZDialog + 11
		regions = append(regions, r)
	}

	// Per-item rows (always present; submenu regions have higher Z and take priority over their area)
	visible := m.visibleItems()
	pinned := m.pinnedCount()
	rowY := m.menuY + m.topRows()
	for vi, item := range visible {
		// Pinned items occupy their original indices; scrollable items follow.
		var absIdx int
		if vi < pinned {
			absIdx = vi
		} else {
			absIdx = pinned + m.offset + (vi - pinned)
		}
		h := m.itemHeight(item)
		if !item.IsSeparator && !item.IsHeader {
			regions = append(regions, HitRegion{
				ID:     "ctxmenu.item-" + itoa(absIdx),
				X:      m.menuX + 1,
				Y:      rowY,
				Width:  m.menuW + ctxChromeW - 2,
				Height: h,
				ZOrder: ZDialog + 10,
				Label:  item.Label,
			})
			if item.split() {
				// A split row's arrow opens its submenu: the space before
				// the glyph, the glyph and the space after.
				_, _, openW, closeW := contextBracketSlots()
				col := 1 + item.Indent + m.markW(item) + openW + lipgloss.Width(m.rowLabel(item)) + closeW
				regions = append(regions, HitRegion{
					ID:     "ctxmenu.arrow-" + itoa(absIdx),
					X:      m.menuX + 1 + col,
					Y:      rowY,
					Width:  3,
					Height: 1,
					ZOrder: ZDialog + 11,
					Label:  item.Label,
				})
			}
		}
		rowY += h
	}

	// Add submenu hit regions at higher Z, prefixed so parent can route them
	if m.subMenu != nil {
		subRegions := m.subMenu.GetHitRegions(offsetX, offsetY)
		for i := range subRegions {
			subRegions[i].ID = "ctxmenu.sub." + subRegions[i].ID
			subRegions[i].ZOrder += 20 // above parent items
		}
		regions = append(regions, subRegions...)
	}

	// A right-click acts on a menu's rows as a left-click does.
	for i := range regions {
		regions[i].RightClick = true
	}
	return regions
}
