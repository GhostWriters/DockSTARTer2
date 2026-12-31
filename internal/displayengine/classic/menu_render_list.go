package classic

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"

	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// vIdxBorderFlag marks a border of an instance list in lastItemMappings.
const vIdxBorderFlag = 0x40000000

// rowPadding is the space between a row's gutter and its box or tag.
const rowPadding = 1

// bracketGlyphs returns the open/close glyphs for the focused-row bracket
// indicator (App Select's [AppName], Menu Brackets), following the same
// ui.line_characters toggle as every other Unicode/ASCII glyph pair.
func bracketGlyphs(ctx StyleContext) (open, closeCh string) {
	if ctx.LineCharacters {
		return tagBracketOpen, tagBracketClose
	}
	return tagBracketOpenAscii, tagBracketCloseAscii
}

// tagBrackets returns the brackets around what has the focus in a row. They start from a
// reset, so the attributes of the text beside them don't carry into them.
func tagBrackets(ctx StyleContext, style lipgloss.Style) (open, closeCh string) {
	o, c := bracketGlyphs(ctx)
	return RenderThemeText("{{[-]}}{{|TagBrackets|}}"+o+"{{[-]}}", style), RenderThemeText("{{[-]}}{{|TagBrackets|}}"+c+"{{[-]}}", style)
}

// columnCheckbox renders a box of App Select's Add or Enable column.
func (m *MenuModel) columnCheckbox(checked, focused, disabled bool, ctx StyleContext) string {
	content, bracket := checkboxStylePair(false, checked, focused, disabled)
	return renderCheckbox(false, checked, ctx.LineCharacters, focused, ctx.CheckboxBrackets, content, bracket)
}

// tagDescGap returns the columns between a label's text and its
// description: the close bracket's, then a space, and in a list or menu
// marking changes the trailing changed marker's before them.
func tagDescGap(ctx StyleContext, marks bool) int {
	_, closeCh := bracketGlyphs(ctx)
	gap := lipgloss.Width(closeCh) + 1
	if marks {
		gap++
	}
	return gap
}

// descGap returns the columns between a tag and its description: one space
// when every description is a value, whose close bracket and changed marker
// follow it instead, else tagDescGap's.
func (m *MenuModel) descGap(ctx StyleContext, marks bool) int {
	if m.allValueDescs() {
		return 1
	}
	return tagDescGap(ctx, marks)
}

// allValueDescs reports whether the list has descriptions and every one is
// a value (see dropdownValuePrefix).
func (m *MenuModel) allValueDescs() bool {
	found := false
	for _, it := range m.items {
		if it.Desc == "" {
			continue
		}
		if !strings.HasPrefix(it.Desc, dropdownValuePrefix) {
			return false
		}
		found = true
	}
	return found
}

// buttonBracketGlyphs returns the open/close glyphs for small/flat button
// brackets, following the same ui.line_characters toggle as bracketGlyphs
// but with its own (visually distinct) glyph pair.
func buttonBracketGlyphs(ctx StyleContext) (open, closeCh string) {
	if ctx.LineCharacters {
		return buttonBracketOpen, buttonBracketClose
	}
	return buttonBracketOpenAscii, buttonBracketCloseAscii
}

// rowMarkers returns the marker columns' contents for a row of a list that
// marks changes: the theme-set markers while a theme just set the row
// (IsNew), else the changed markers while it's changed, else blanks.
func rowMarkers(item MenuItem, changed bool, ctx StyleContext, style lipgloss.Style) (left, right string) {
	switch {
	case item.IsNew:
		l, r := ">", "<"
		if ctx.LineCharacters {
			l, r = "▸", "◂"
		}
		return RenderThemeText("{{|MarkerAdded|}}"+l+"{{[-]}}", style), RenderThemeText("{{|MarkerAdded|}}"+r+"{{[-]}}", style)
	case changed:
		return RenderChangedMarkers(ctx)
	}
	return style.Render(" "), style.Render(" ")
}

// boxBracketSlots returns the menu brackets for a focused checkbox, row or
// cell: the brackets when show and Menu Brackets is on, else blanks of the
// same width.
func boxBracketSlots(show bool, ctx StyleContext, style lipgloss.Style) (open, closeCh string) {
	o, c := bracketGlyphs(ctx)
	if !show || !ctx.MenuBrackets {
		return style.Render(strutil.Repeat(" ", lipgloss.Width(o))), style.Render(strutil.Repeat(" ", lipgloss.Width(c)))
	}
	return tagBrackets(ctx, style)
}

// spinSlots returns the spinner's frame for a pair of menu bracket slots,
// each padded to its bracket's width; blanks with spinners off.
func (m *MenuModel) spinSlots(ctx StyleContext, style lipgloss.Style) (open, closeCh string) {
	o, c := bracketGlyphs(ctx)
	l, r := m.titleSpinner.Indicators()
	if l == "" {
		return boxBracketSlots(false, ctx, style)
	}
	spin := GetStyles().TagSpinner
	pad := func(s, glyph string) string {
		return spin.Render(s) + style.Render(strutil.Repeat(" ", max(0, lipgloss.Width(glyph)-lipgloss.Width(s))))
	}
	return pad(l, o), pad(r, c)
}

// renderVariableHeightList renders items vertically with dynamic heights for word wrapping
func (m *MenuModel) renderVariableHeightList() string {
	ctx := GetActiveContext()

	// Memoization Check. Skipped while an item shows a processing spinner,
	// whose frame isn't part of the key.
	if m.lastListView != "" &&
		m.processingItemIdx < 0 &&
		m.lastStyles == ActiveStylesKey() &&
		m.lastViewportHeight == m.Layout.ViewportHeight &&
		m.lastWidth == m.width &&
		m.lastHeight == m.height &&
		m.lastIndex == m.list.Index() &&
		m.lastActive == m.IsActive() &&
		m.lastListActive == m.IsListActive() &&
		m.lastLineChars == ctx.LineCharacters &&
		m.ViewStartY == m.lastViewStartY &&
		m.lastVersion == m.renderVersion &&
		m.lastColumn == m.ActiveColumn() {
		return m.lastListView
	}

	maxWidth := max(m.list.Width(), 1)
	maxHeight := m.Layout.ViewportHeight
	if maxHeight < 1 {
		maxHeight = 1
	}

	listContentWidth := maxWidth - 1
	if listContentWidth < 1 {
		listContentWidth = 1
	}

	selectedIndex := m.list.Index()
	if selectedIndex >= len(m.items) {
		selectedIndex = -1
	}

	if len(m.items) == 0 {
		return lipgloss.NewStyle().
			Background(GetStyles().Dialog.GetBackground()).
			Height(maxHeight).
			Width(listContentWidth).
			Padding(0, 1).
			Render("No results found.")
	}

	renderedItems, itemHeights, itemMappings := m.renderListRows(maxWidth)
	totalContentHeight := 0
	for _, h := range itemHeights {
		totalContentHeight += h
	}
	m.lastScrollTotal = totalContentHeight
	m.lastItemHeights = itemHeights
	m.lastItemMappings = itemMappings

	scrolls := totalContentHeight > maxHeight
	if scrolls {
		// The cursor's row stays in view, except while the scrollbar is dragged.
		if !m.Scroll.Drag.Dragging {
			y, h := 0, 1
			for i, vIdx := range itemMappings {
				if vIdx == selectedIndex {
					h = itemHeights[i]
					break
				}
				y += itemHeights[i]
			}
			if selectedIndex < 0 {
				y = 0
			}
			if y < m.ViewStartY {
				m.ViewStartY = y
			} else if y+h > m.ViewStartY+maxHeight {
				m.ViewStartY = y + h - maxHeight
			}
		}
		m.ViewStartY = min(max(m.ViewStartY, 0), totalContentHeight-maxHeight)
	}
	viewStart := 0
	if scrolls {
		viewStart = m.ViewStartY
	}

	var viewLines []string
	m.lastHitRegions = nil
	top := 0
	for i, text := range renderedItems {
		first, last := max(top, viewStart), min(top+itemHeights[i], viewStart+maxHeight)
		if first < last {
			m.lastHitRegions = append(m.lastHitRegions, m.rowHitRegions(itemMappings[i], first-viewStart, last-first, listContentWidth)...)
			viewLines = append(viewLines, strings.Split(text, "\n")[first-top:last-top]...)
		}
		top += itemHeights[i]
	}
	m.lastListView = strings.Join(viewLines, "\n")
	m.recordListMemo(ctx)
	return m.lastListView
}

// listRowCount returns how many rows the list needs at width, wrapped descriptions
// included.
func (m *MenuModel) listRowCount(width int) int {
	if !m.variableHeight {
		return len(m.items)
	}
	_, heights, _ := m.renderListRows(max(width, 1))
	total := 0
	for _, h := range heights {
		total += h
	}
	return total
}

// renderListRows draws the list's rows at maxWidth: the text of each, its height, and
// the item it belongs to (see lastItemMappings).
func (m *MenuModel) renderListRows(maxWidth int) (texts []string, heights, mappings []int) {
	ctx := GetActiveContext()
	layout := GetLayout()
	dialogBG := GetStyles().Dialog.GetBackground()
	listContentWidth := max(maxWidth-1, 1)
	selectedIndex := m.list.Index()
	if selectedIndex >= len(m.items) {
		selectedIndex = -1
	}

	tagStyleBase := theme.ThemeSemanticStyle("{{|Tag|}}")
	keyStyleBase := theme.ThemeSemanticStyle("{{|TagKey|}}")
	itemStyleBase := theme.ThemeSemanticStyle("{{|Item|}}")
	tagStyleSel := theme.ThemeSemanticStyle("{{|TagFocused|}}")
	keyStyleSel := theme.ThemeSemanticStyle("{{|TagKeyFocused|}}")
	itemStyleSel := theme.ThemeSemanticStyle("{{|ItemFocused|}}")
	// A whole disabled section (m.disabled) or a single locked item
	// (item.Locked) dims its tag/key/description -- an explicit
	// "<...>Disabled" theme tag if defined, else the normal style dimmed
	// (see ResolveDisabledStyle). Separate Focused variants so the cursor
	// stays visible on a disabled/locked row instead of every disabled row
	// looking identical regardless of focus.
	tagStyleDisabled, _ := ResolveDisabledStyle("Tag")
	keyStyleDisabled, _ := ResolveDisabledStyle("TagKey")
	itemStyleDisabled, _ := ResolveDisabledStyle("Item")
	tagStyleDisabledSel, _ := ResolveDisabledStyle("TagFocused")
	keyStyleDisabledSel, _ := ResolveDisabledStyle("TagKeyFocused")
	itemStyleDisabledSel, _ := ResolveDisabledStyle("ItemFocused")
	// CheckboxOffFocused, not the removed generic CheckboxFocused tag: used
	// for decorative focus markers with no real on/off state of their own
	// (the expand arrow, the inert "-" shown on an expanded group header's
	// Add/Enable columns), not an actual checked/unchecked glyph.
	checkboxStyleSel := theme.ThemeSemanticStyle("{{|CheckboxOffFocused|}}")
	neutralStyle := lipgloss.NewStyle().Background(dialogBG)

	var mainItems []MenuItem
	for _, item := range m.items {
		if !item.IsEditing && !item.IsSeparator {
			mainItems = append(mainItems, item)
		}
	}
	maxTagLen := max(calculateMaxTagLength(mainItems), m.minTagWidth)

	// Rows are reused by content while the list-wide settings below are
	// unchanged; none are cached while an item shows a processing spinner.
	savedTag := m.savedRadioTag()
	// Any checkbox-like row, or SetCheckboxColumn, gives every row a checkbox-width prefix.
	hasAnyCheckboxes := m.checkboxColumn
	for _, it := range m.items {
		if it.IsCheckbox || it.IsRadioButton || it.IsGroupHeader {
			hasAnyCheckboxes = true
			break
		}
	}
	allValues := m.allValueDescs()
	cacheRows := m.processingItemIdx < 0
	if stamp := fmt.Sprint(maxWidth, m.variableHeight, ActiveStylesKey(),
		m.activeColumn, m.showLockGutter, m.activityGutterWidth, m.disabled, maxTagLen,
		m.IsListActive(), savedTag, hasAnyCheckboxes, m.marksChanges(), allValues); stamp != m.rowCacheStamp || m.rowCache == nil || len(m.rowCache) > rowCacheLimit {
		m.rowCache = map[string]cachedRow{}
		m.rowCacheStamp = stamp
	}

	// fill pads a row to the list's width.
	fill := func(row string) string {
		return row + neutralStyle.Render(strutil.Repeat(" ", max(maxWidth-lipgloss.Width(row), 0)))
	}

	for i := 0; i < len(m.items); i++ {
		item := m.items[i]
		// Only a marking list shows changed markers (see SetChangeMarks).
		item.Changed = m.rowChanged(item, savedTag)
		isAppSelect := m.id == "app-select"
		isSelected := i == selectedIndex && m.IsListActive()

		// Highlight the parent header if a child item is selected
		isParentOfSelected := false
		paddingStr := neutralStyle.Render(" ")
		if item.IsGroupHeader && selectedIndex != -1 {
			selItem := m.items[selectedIndex]
			if (selItem.IsSubItem || selItem.IsAddInstance || selItem.IsEditing) && selItem.BaseApp == item.BaseApp {
				isParentOfSelected = true
			}
		}

		isDisabled := m.disabled || item.Locked

		tStyle := tagStyleBase
		kStyle := keyStyleBase
		dStyle := itemStyleBase
		if isDisabled && isSelected {
			tStyle = tagStyleDisabledSel
			kStyle = keyStyleDisabledSel
			dStyle = itemStyleDisabledSel
		} else if isDisabled {
			tStyle = tagStyleDisabled
			kStyle = keyStyleDisabled
			dStyle = itemStyleDisabled
		} else if isSelected {
			tStyle = tagStyleSel
			kStyle = keyStyleSel
			dStyle = itemStyleSel
		} else if isParentOfSelected {
			// A child instance is focused, not this header row itself -- keep the
			// app name unfocused, but still highlight the description so it's
			// clear which app's description is showing below the instance list.
			dStyle = itemStyleSel
		}

		isActuallySub := item.IsSubItem || item.IsAddInstance
		if isActuallySub {
			var subItems []MenuItem
			subGroupHasCursor := false
			j := i
			for j < len(m.items) && (m.items[j].IsSubItem || m.items[j].IsAddInstance) {
				subItems = append(subItems, m.items[j])
				if j == selectedIndex {
					subGroupHasCursor = true
				}
				j++
			}

			subLines, subH, subM := m.renderSubListSequence(subItems, i, selectedIndex, maxWidth, subGroupHasCursor, ctx)

			for k := 0; k < len(subLines); k++ {
				texts = append(texts, fill(subLines[k]))
				heights = append(heights, subH[k])
				mappings = append(mappings, subM[k])
			}

			i = j - 1
			continue
		}

		if item.IsSeparator {
			// A labeled separator is a divider line with its label one column
			// in, a column left of the tags: "─Label──────".
			lineStyle := neutralStyle.PaddingLeft(0)
			sepChar := GetStyles().SepChar
			if item.IsCategory {
				sepChar = "="
				if ctx.LineCharacters {
					sepChar = "━"
				}
			}
			// Flush with the left border (no left margin), the line runs to
			// the right border too; otherwise it leaves a matching gap.
			sepWidth := listContentWidth
			if m.noLeftMargin {
				sepWidth = maxWidth
			}
			line := lineStyle.Render(strutil.Repeat(sepChar, sepWidth))
			if item.Tag != "" {
				label := GetPlainText(item.Tag)
				lead := min(1, sepWidth)
				fill := max(sepWidth-lead-lipgloss.Width(label), 0)
				line = lineStyle.Render(strutil.Repeat(sepChar, lead) + label + strutil.Repeat(sepChar, fill))
			}
			texts = append(texts, fill(line))
			heights = append(heights, 1)
			mappings = append(mappings, i)
			continue
		}

		if item.IsEditing && !isActuallySub {
			cbStr := ""
			if item.IsCheckbox {
				content, bracket := checkboxStylePair(false, item.Checked, isSelected, isDisabled)
				cbStr = renderCheckbox(false, item.Checked, ctx.LineCharacters, true, "always", content, bracket) + neutralStyle.Render(" ")
			}
			editStr := RenderThemeText(item.Tag, dStyle)
			line := cbStr + editStr
			rowStyle := neutralStyle.Width(maxWidth)
			texts = append(texts, rowStyle.Render(line)+semstyle.CodeReset)
			heights = append(heights, 1)
			mappings = append(mappings, i)
			continue
		}

		rowKey := cachedRowKey{selected: isSelected, parentOfSelected: isParentOfSelected, disabled: isDisabled}
		contentKey := ""
		if cacheRows {
			contentKey = rowContentKey(item)
		}
		if r, ok := m.rowCache[contentKey]; cacheRows && ok && r.key == rowKey {
			texts = append(texts, r.text)
			heights = append(heights, r.height)
			mappings = append(mappings, i)
			continue
		}

		checkbox := ""
		if item.IsGroupHeader {
			cb := subMenuExpanded
			if !ctx.LineCharacters {
				cb = subMenuExpandedAscii
			}
			checkbox = tStyle.Render(cb)
		} else if item.IsRadioButton || item.IsCheckbox {
			// Regular (non-flow, non-app-select) checkbox/radio rows respect
			// the user's ui.checkbox_brackets/ui.radio_brackets setting;
			// renderCheckbox always brackets the focused row regardless.
			mode := ctx.CheckboxBrackets
			if item.IsRadioButton {
				mode = ctx.RadioBrackets
			}
			content, bracket := checkboxStylePair(item.IsRadioButton, item.Checked, isSelected, isDisabled)
			checkbox = renderCheckbox(item.IsRadioButton, item.Checked, ctx.LineCharacters, isSelected, mode, content, bracket)
		}

		var cbAdd3, cbEnabled3, cbExpand3 string
		var addOpen, addClose, enableOpen, enableClose string
		if isAppSelect && (item.IsCheckbox || item.IsGroupHeader) {
			addOpen, addClose = boxBracketSlots(isSelected && m.activeColumn == ColAdd, ctx, neutralStyle)
			enableOpen, enableClose = boxBracketSlots(isSelected && m.activeColumn == ColEnable, ctx, neutralStyle)
			// A spinning checkbox spins in its bracket slots.
			if i == m.processingItemIdx && m.processingColumn == ColAdd {
				addOpen, addClose = m.spinSlots(ctx, neutralStyle)
			} else if i == m.processingItemIdx && m.processingColumn == ColEnable {
				enableOpen, enableClose = m.spinSlots(ctx, neutralStyle)
			}
			// Expandable rows are the plain (collapsed) base-app row and the
			// group-header (expanded) row -- never sub-items or the "+ Add
			// instance..." row, which have no arrow of their own.
			canExpand := item.IsGroupHeader || (item.IsCheckbox && !item.IsSubItem && !item.IsAddInstance)

			addFocused := isSelected && m.activeColumn == ColAdd
			enableFocused := isSelected && m.activeColumn == ColEnable
			expandFocused := isSelected && m.activeColumn == ColExpand

			if item.IsGroupHeader {
				// The boxes that count are its instances', so a "-" stands for
				// these, bracketed like a box when focused.
				dash := func(focused bool) string {
					if focused {
						return checkboxStyleSel.Render("[-]")
					}
					return neutralStyle.Render(" - ")
				}
				cbAdd3, cbEnabled3 = dash(addFocused), dash(enableFocused)
			} else {
				cbAdd3 = m.columnCheckbox(item.Checked, addFocused, isDisabled, ctx)
				cbEnabled3 = m.columnCheckbox(item.Enabled, enableFocused, isDisabled, ctx)
			}

			// The arrow is bracketed as the name is, not as a checkbox.
			cbExpand3 = neutralStyle.Render("   ")
			if canExpand {
				arrow := subMenuCollapsed
				switch {
				case item.IsGroupHeader && ctx.LineCharacters:
					arrow = subMenuExpanded
				case item.IsGroupHeader:
					arrow = subMenuExpandedAscii
				case !ctx.LineCharacters:
					arrow = subMenuCollapsedAscii
				}
				open, closeCh := neutralStyle.Render(" "), neutralStyle.Render(" ")
				style := neutralStyle
				if expandFocused {
					open, closeCh = tagBrackets(ctx, neutralStyle)
					style = checkboxStyleSel
				}
				cbExpand3 = open + style.Render(arrow) + closeCh
			}
		}

		tagStr := ""
		isProcessingItem := m.processingItemIdx >= 0 && i == m.processingItemIdx
		// A list that marks changes keeps a column before every row's box or
		// label for its leading changed marker, and one after its label (or
		// dropdown value) for the trailing one; a focused row is bracketed
		// whole, outside those columns.
		marks := m.marksChanges() && !isAppSelect
		// A spinning row spins in its menu bracket slots; a group header,
		// which has none, around its label.
		spinRow := isProcessingItem && !isAppSelect && !item.IsGroupHeader
		spinHeader := isProcessingItem && !isAppSelect && item.IsGroupHeader
		bracketed := (ctx.MenuBrackets && isSelected && !isProcessingItem) || spinRow
		rowBracketed := marks && bracketed && !item.IsGroupHeader
		menuBracketsShown := bracketed && !isAppSelect && !marks &&
			!item.IsCheckbox && !item.IsRadioButton && !item.IsGroupHeader
		// slots returns the row's menu brackets, or the spinner in them.
		slots := func(show bool) (string, string) {
			if spinRow {
				return m.spinSlots(ctx, neutralStyle)
			}
			return boxBracketSlots(show, ctx, neutralStyle)
		}
		// A row whose description is a dropdown value keeps a column after
		// the value for its close bracket.
		isDropdown := strings.HasPrefix(item.Desc, dropdownValuePrefix)
		dropdownRow := menuBracketsShown && isDropdown
		if len(item.Tag) > 0 {
			runes := []rune(item.Tag)
			// App-select rows with a docs URL render the tag as a clickable
			// hyperlink (two adjacent OSC8 spans -- hotkey-letter style and
			// rest-of-name style -- both pointing at the same URL, since a
			// single hyperlink span can't carry two different text styles).
			var linkURL string
			if isAppSelect {
				linkURL = item.Metadata["docsURL"]
			}
			if linkURL != "" {
				tagStr = kStyle.Hyperlink(linkURL).Render(string(runes[0])) + tStyle.Hyperlink(linkURL).Render(string(runes[1:]))
			} else {
				tagStr = styledTag(item.Tag, tStyle, kStyle)
			}
			if spinHeader {
				spinL, spinR := m.titleSpinner.Indicators()
				if spinL != "" {
					spinStyle := GetStyles().TagSpinner
					tagStr = spinStyle.Render(spinL) + tagStr + spinStyle.Render(spinR)
				} else {
					// Spinners off: blanks keep the slots the widths assume.
					tagStr = neutralStyle.Render(" ") + tagStr + neutralStyle.Render(" ")
				}
			}
			if menuBracketsShown {
				// The open bracket takes the space before the tag, the close
				// bracket the first column of the gap after it (see spinTagExtra).
				openB, closeB := slots(true)
				// A dropdown row is bracketed whole: its close bracket follows
				// the value (see lines below).
				tagStr = openB + tagStr
				if !dropdownRow {
					tagStr += closeB
				}
			}
		}

		// menuPrefixWidth is what's between the gutter and the tag.
		menuPrefixWidth := 0
		if isAppSelect {
			menuPrefixWidth = aeRowPrefixWidth
		} else if hasAnyCheckboxes {
			menuPrefixWidth = layout.CheckboxWidth()
		}
		if marks {
			menuPrefixWidth++ // the leading changed marker's column
		}
		minGap := tagDescGap(ctx, marks)
		if allValues {
			minGap = 1 // see descGap
		}

		totalGutterWidth := m.StatusGutterWidth() + rowPadding
		availableWidth := listContentWidth - totalGutterWidth - menuPrefixWidth - (maxTagLen + minGap)
		if availableWidth < 0 {
			availableWidth = 0
		}

		var descStr string
		if (isSelected || isParentOfSelected) && item.Desc != "" {
			if focused, ok := focusedItemDesc(item.Desc); ok {
				descStr = RenderThemeText(focused, dStyle)
			} else {
				// Its own style tags would win over dStyle.
				descStr = RenderThemeText(GetPlainText(item.Desc), dStyle)
			}
		} else {
			descStr = RenderThemeText(item.Desc, dStyle)
		}
		// Too narrow a column beside the tag (a narrow side-by-side pane)
		// would wrap the description a letter or two per line: it goes on
		// its own lines below the tag instead, at the width under the tag.
		stacked := m.variableHeight && item.Desc != "" && availableWidth < MinDescBesideWidth
		descWidth := availableWidth
		if isDropdown {
			_, closeCh := bracketGlyphs(ctx)
			descWidth = max(descWidth-lipgloss.Width(closeCh), 1)
			if marks {
				descWidth = max(descWidth-1, 1) // the trailing changed marker's column
			}
		}
		if stacked {
			descWidth = max(listContentWidth-totalGutterWidth-menuPrefixWidth, 1)
		}
		wrapped := lipgloss.NewStyle().Width(descWidth).Render(descStr)
		lines := strings.Split(strings.TrimSuffix(wrapped, "\n"), "\n")
		for k, l := range lines {
			lines[k] = strings.TrimRight(l, " ")
		}
		if dropdownRow {
			_, closeB := slots(true)
			lines[len(lines)-1] += closeB
		}
		// rowOpen and rowClose are a marking list's row brackets.
		rowOpen, rowClose := slots(rowBracketed)
		markL, markR := rowMarkers(item, item.Changed, ctx, neutralStyle)
		if marks && isDropdown {
			lines[len(lines)-1] += markR + rowClose
		}
		if stacked {
			lines = append([]string{""}, lines...)
		}

		// A list of uniform rows scrolls by item.
		if !m.variableHeight {
			lines = lines[:1]
		}

		itemGutter := m.RenderItemGutter(item, neutralStyle, "")

		// Name-column focus indicator: "[AppName]", with the "[" replacing the
		// separator space before the tag (no extra width) and an unstyled "]"
		// appended right after it (accounted for via spinTagExtra-style gap
		// shrink below, since it does add a character).
		nameFocused := isAppSelect && isSelected && m.activeColumn == ColName
		nameSpins := isAppSelect && isProcessingItem && m.processingColumn == ColName
		nameSep := neutralStyle.Render(" ")
		nameClose := ""
		nameCloseWidth := 0
		if nameSpins {
			// The spinner takes the name's bracket slots.
			nameSep, nameClose = m.spinSlots(ctx, neutralStyle)
			open, closeCh := bracketGlyphs(ctx)
			nameCloseWidth = (lipgloss.Width(open) - rowPadding) + lipgloss.Width(closeCh)
		} else if nameFocused {
			nameSep, nameClose = tagBrackets(ctx, neutralStyle)
			open, closeCh := bracketGlyphs(ctx)
			// Net extra width beyond the tag's own footprint: the open
			// bracket replaces the reserved 1-char sep (extra only if wider
			// than that), plus the full width of the close bracket.
			nameCloseWidth = (lipgloss.Width(open) - rowPadding) + lipgloss.Width(closeCh)
		}

		prefixPadding := ""
		prefixWidth := 0
		// A focused checkbox or radio row is bracketed whole: the opening menu
		// bracket takes the separator before its box (see sep below), the
		// closing one the gap column after the label. App Select brackets the
		// focused box alone (see addOpen).
		boxShown := (item.IsCheckbox || item.IsRadioButton) && ((isSelected && !isProcessingItem) || spinRow) && !marks && !isAppSelect
		boxOpen, boxClose := slots(boxShown)
		// leadMark is a marking list's leading marker column.
		leadMark := ""
		if marks {
			leadMark = markL
		}
		if item.IsCheckbox || item.IsRadioButton || item.IsGroupHeader {
			if isAppSelect && (item.IsCheckbox || item.IsGroupHeader) {
				// Lead + Slot1(3) + Gap + Slot2(3) + Trail + Slot3(3) + Space(1) = aeRowPrefixWidth.
				// The gap and trail let each column header center over its
				// checkbox; the lead, the gap's ends and the trail's start hold
				// the focused checkbox's menu brackets, under its label's indicators.
				prefixPadding = addOpen + cbAdd3 + addClose + neutralStyle.Render(strutil.Repeat(" ", aeColumnGap-2)) + enableOpen +
					cbEnabled3 + enableClose + neutralStyle.Render(strutil.Repeat(" ", aeEnableTrail-1)) + cbExpand3 + nameSep
			} else {
				// Standard menus or Radio buttons: indicator followed by one space.
				prefixPadding = leadMark + checkbox + neutralStyle.Render(" ")
			}
		} else if m.checkboxColumn && !isAppSelect {
			// The checkbox and the space after it, as on a checkbox row.
			prefixPadding = leadMark + neutralStyle.Render(strutil.Repeat(" ", layout.CheckboxWidth()+1))
		} else {
			prefixPadding = leadMark
		}
		prefixWidth = lipgloss.Width(GetPlainText(prefixPadding))

		// Padding spaces are AFTER the tag to reach the description column.
		// Alignment column for descriptions: menuGutterWidth(2) + menuPrefixWidth + maxTagLen + minGap
		spinTagExtra := 0
		if spinHeader {
			// We replace the 1-char sep with spinL, and add spinR after the tag.
			// Net extra chars = +2 spinners - 1 sep = +1; shrink gap by 1 to keep desc aligned.
			spinTagExtra = 1
		} else if menuBracketsShown {
			open, closeCh := bracketGlyphs(ctx)
			spinTagExtra = lipgloss.Width(open) - rowPadding
			if !dropdownRow {
				spinTagExtra += lipgloss.Width(closeCh)
			}
		}
		if nameFocused || nameSpins {
			spinTagExtra += nameCloseWidth
		}
		gapWidth := (maxTagLen - lipgloss.Width(GetPlainText(item.Tag))) + (menuPrefixWidth - prefixWidth) + minGap - spinTagExtra
		padding := neutralStyle.Render(strutil.Repeat(" ", max(0, gapWidth)))
		if marks && !isDropdown && (gapWidth > 1 || allValues) {
			// The trailing marker's column, then the close bracket's.
			padding = markR + rowClose + neutralStyle.Render(strutil.Repeat(" ", max(0, gapWidth-1-lipgloss.Width(GetPlainText(rowClose)))))
		} else if boxShown && gapWidth > 0 {
			// The close bracket hugs the label.
			padding = boxClose + neutralStyle.Render(strutil.Repeat(" ", gapWidth-1))
		}

		firstLine := prefixPadding + tagStr + nameClose + padding + lines[0]
		indentWidth := menuPrefixWidth + maxTagLen + minGap
		if stacked {
			indentWidth = menuPrefixWidth // under the tag
		}
		indent := neutralStyle.Render(strutil.Repeat(" ", indentWidth))
		renderedItemLines := []string{firstLine}
		for j := 1; j < len(lines); j++ {
			renderedItemLines = append(renderedItemLines, indent+lines[j])
		}

		finalItem := ""
		rowStyle := neutralStyle.Width(maxWidth)
		gutterSpaces := neutralStyle.Render(strutil.Repeat(" ", m.StatusGutterWidth()))

		sep := paddingStr
		if isAppSelect || spinHeader || menuBracketsShown {
			sep = ""
		} else if boxShown {
			sep = boxOpen
		} else if marks {
			sep = rowOpen
		}
		// Continuation lines always use the normal separator width so they align
		// with the description column on line 0 (the spinner only affects line 0).
		contSep := paddingStr
		if isAppSelect {
			contSep = ""
		}

		for j, l := range renderedItemLines {
			if j > 0 {
				finalItem += "\n"
				finalItem += rowStyle.Render(gutterSpaces+contSep+l) + semstyle.CodeReset
			} else {
				finalItem += rowStyle.Render(itemGutter+sep+l) + semstyle.CodeReset
			}
		}
		texts = append(texts, finalItem)
		rowHeight := 1
		if m.variableHeight {
			rowHeight = len(lines)
		}
		heights = append(heights, rowHeight)
		mappings = append(mappings, i)
		if cacheRows {
			m.rowCache[contentKey] = cachedRow{key: rowKey, text: finalItem, height: rowHeight}
		}
	}

	return texts, heights, mappings
}

// rowHitRegions returns the hit regions, within a list width wide, of the row that
// mapping says (see lastItemMappings), drawn at y and h high.
func (m *MenuModel) rowHitRegions(mapping, y, h, width int) []HitRegion {
	idx := mapping &^ vIdxBorderFlag
	item := m.items[idx]
	if item.IsSeparator {
		return nil
	}
	id := GetMenuItemID(m.id, idx)
	region := func(suffix string, x, w int) HitRegion {
		return HitRegion{ID: id + suffix, X: x, Y: y, Width: w, Height: h}
	}
	if mapping&vIdxBorderFlag != 0 {
		return []HitRegion{region("-parent", 0, width)} // an instance list's border
	}
	if !m.groupedMode || (!item.IsCheckbox && !item.IsSubItem && !item.IsGroupHeader && !item.IsAddInstance) {
		return []HitRegion{region("", 0, width)}
	}

	layout := GetLayout()
	box := layout.CheckboxWidth()
	x := layout.StatusGutterWidth() + aeAddLead
	instance := item.IsSubItem || item.IsAddInstance
	if instance {
		x += layout.SubItemOffset()
	}
	enableX := x + box + aeColumnGap
	expandX := enableX + box + aeEnableTrail
	// An app has the expand arrow there, with its name after it; an instance has its
	// name.
	expandWidth := 3
	if instance {
		expandWidth = max(width-expandX, 1)
	}
	return []HitRegion{
		region("-border", 0, width), // the rest of the row, under the others
		region("-add", x, box),
		region("-enable", enableX, box),
		region("-expand", expandX, expandWidth),
	}
}

// rowCacheLimit bounds the row cache; past it, the cache starts over.
const rowCacheLimit = 4096

// rowContentKey identifies what a row draws: every field of item but its
// actions and help text, which don't affect how it looks.
func rowContentKey(item MenuItem) string {
	item.Action, item.SpaceAction, item.Help = nil, nil, ""
	return fmt.Sprintf("%+v", item)
}

// cachedRowKey is the per-row state a cached row rendering depends on.
type cachedRowKey struct {
	selected, parentOfSelected, disabled bool
}

// cachedRow is one list row's cached rendering.
type cachedRow struct {
	key    cachedRowKey
	text   string
	height int
}

// recordListMemo records the state renderVariableHeightList's memo check
// compares against, after a full render.
func (m *MenuModel) recordListMemo(ctx StyleContext) {
	m.lastWidth = m.width
	m.lastHeight = m.height
	m.lastIndex = m.list.Index()
	m.lastActive = m.IsActive()
	m.lastListActive = m.IsListActive()
	m.lastLineChars = ctx.LineCharacters
	m.lastViewStartY = m.ViewStartY
	m.lastVersion = m.renderVersion
	m.lastColumn = m.ActiveColumn()
	m.lastStyles = ActiveStylesKey()
	m.lastViewportHeight = m.Layout.ViewportHeight
}

// renderSubListSequence handles a contiguous sequence of sub-items by wrapping them in a border.
func (m *MenuModel) renderSubListSequence(items []MenuItem, startVisibleIndex int, selectedVisibleIndex int, maxWidth int, hasCursor bool, ctx StyleContext) ([]string, []int, []int) {
	styles := GetStyles()
	dialogBG := styles.Dialog.GetBackground()
	neutralStyle := lipgloss.NewStyle().Background(dialogBG)

	var subGroupTagMaxW int
	for _, item := range items {
		w := lipgloss.Width(GetPlainText(item.Tag))
		if item.IsEditing {
			// The opening "[" replaces one of the two blank spaces already
			// before the tag (see rowContent below), but the closing " ]" has
			// no space slot to replace -- account for those 2 extra characters
			// (the space leaves room for the hardware cursor to be visible
			// instead of sitting directly on top of "]").
			w += 2
		}
		if w > subGroupTagMaxW {
			subGroupTagMaxW = w
		}
	}

	// Instance Grid: Indent SubItemOffset, Left Pad 1, Right Pad 1, then the
	// Add checkbox's lead column, under its label's opening focus indicator.
	// Prefix = 1(sp_l) + lead + 3(cbA) + gap + 3(cbE) + trail + 1(sp) -- that single
	// separator space becomes "[" while editing (see nameSep below), same as
	// the top-level Name column, rather than reserving a permanent extra one.
	// Total width: 1(│l) + prefix + maxTag + 1(sp_r) + 1(│r).
	// It is at least wide enough for the border's corners and column labels.
	subListWidth := max(1+(1+aeAddLead+3+aeColumnGap+3+aeEnableTrail+1)+subGroupTagMaxW+1+1, 2+aeAddLead+aeLabelsWidth)
	if subListWidth > maxWidth {
		subListWidth = maxWidth
	}

	subFocused := m.IsListActive() && hasCursor

	// While renaming/adding an instance, keyboard input goes to the text
	// field, not the Add/Enable columns -- don't let the column border labels
	// keep claiming one of them has focus.
	anyEditing := false
	for _, it := range items {
		if it.IsEditing {
			anyEditing = true
			break
		}
	}
	aeBorderFocused := subFocused && !anyEditing

	var resLines []string
	var resH []int
	var resM []int

	// 1. Build Top Border, its Add label over the checkbox.
	topBorder := BuildAETopBorder(subListWidth, aeAddLead, aeBorderFocused, m.activeColumn, ctx)
	resLines = append(resLines, neutralStyle.Render(strutil.Repeat(" ", GetLayout().SubItemOffset()))+topBorder)
	resH = append(resH, 1)
	resM = append(resM, startVisibleIndex|vIdxBorderFlag) // Flag as border

	vStyleLight := lipgloss.NewStyle().Foreground(ctx.BorderColor).Background(dialogBG)
	vStyleDark := lipgloss.NewStyle().Foreground(ctx.Border2Color).Background(dialogBG)
	vBorderChar := roundedBorder(ctx.LineCharacters, subFocused).Left

	for i, item := range items {
		visibleIdx := startVisibleIndex + i
		isSelected := visibleIdx == selectedVisibleIndex && m.IsListActive()
		isDisabled := m.disabled || item.Locked

		tStyle, kStyle := rowTagStyles(isSelected, isDisabled)

		tagStr := ""
		if item.IsEditing {
			// Same bracket-style indicator as the top-level Name column,
			// themed via TagBrackets. The opening bracket is added by
			// rowContent below, replacing a blank separator space rather than
			// adding width; the closing bracket is added here with a leading
			// space so the hardware cursor (AppSelectionScreen.GetInputCursor,
			// landing right after the typed text) has room to be visible.
			_, closeB := tagBrackets(ctx, neutralStyle)
			tagStr += RenderThemeText(item.Tag, theme.ThemeSemanticStyle("{{|ItemFocused|}}")) + neutralStyle.Render(" ") + closeB
		} else {
			tagStr = styledTag(item.Tag, tStyle, kStyle)
		}

		// Sub-item Add/Enable columns respect ui.checkbox_brackets, same
		// convention as the top-level app row's cbAdd3/cbEnabled3 above. While
		// this row is being renamed, keyboard input goes to the text field,
		// not Add/Enable -- neither column should keep claiming whichever one
		// was active before editing started.
		addFocused := isSelected && subFocused && !item.IsEditing && m.activeColumn == ColAdd
		enableFocused := isSelected && subFocused && !item.IsEditing && m.activeColumn == ColEnable
		addOpen, addClose := boxBracketSlots(addFocused, ctx, neutralStyle)
		enableOpen, enableClose := boxBracketSlots(enableFocused, ctx, neutralStyle)

		checkboxA3 := m.columnCheckbox(item.Checked, addFocused, isDisabled, ctx)
		checkboxE3 := m.columnCheckbox(item.Enabled, enableFocused, isDisabled, ctx)

		// The gutter and the indent reach the left border.
		indent := neutralStyle.Render(strutil.Repeat(" ", GetLayout().SubItemOffset()-m.StatusGutterWidth()))

		// The rowContent starts with the left border, followed by a mandatory internal space.
		// The single separator before the tag becomes the open bracket while
		// editing rather than adding a new character -- matches the
		// top-level Name column's own [AppName] indicator, which does the same.
		nameSep := neutralStyle.Render(" ")
		if item.IsEditing {
			nameSep, _ = tagBrackets(ctx, neutralStyle)
		}
		// The mandatory internal space right after the border doubles as a
		// transient "you just added this" marker -- same glyph as the
		// top-level list's own expand/collapse indicator, cleared by
		// AppSelectionScreen on the next keypress/click (see IsNew's
		// clearing logic), at which point this reverts to a plain space.
		leadSpace := neutralStyle.Render(" ")
		if item.IsNew {
			arrow := subMenuCollapsed
			if !ctx.LineCharacters {
				arrow = subMenuCollapsedAscii
			}
			leadSpace = RenderThemeText("{{|MarkerAdded|}}"+arrow+"{{[-]}}", neutralStyle)
		}
		rowContent := vStyleLight.Render(vBorderChar) + leadSpace + addOpen + checkboxA3 + addClose + neutralStyle.Render(strutil.Repeat(" ", aeColumnGap-2)) +
			enableOpen + checkboxE3 + enableClose + neutralStyle.Render(strutil.Repeat(" ", aeEnableTrail-1)) + nameSep + tagStr
		rowWidth := subListWidth - 1
		pContent := rowContent + neutralStyle.Render(strutil.Repeat(" ", max(0, rowWidth-lipgloss.Width(GetPlainText(rowContent)))))

		line := m.RenderItemGutter(item, neutralStyle, "") + indent + pContent + vStyleDark.Render(vBorderChar)

		resLines = append(resLines, line+semstyle.CodeReset)
		resH = append(resH, 1)
		resM = append(resM, visibleIdx)
	}

	// 3. Build Bottom Border, its Add label over the checkbox.
	bottomBorder := BuildAEBottomBorder(subListWidth, aeAddLead, aeBorderFocused, m.activeColumn, -1, ctx)
	resLines = append(resLines, neutralStyle.Render(strutil.Repeat(" ", GetLayout().SubItemOffset()))+bottomBorder+semstyle.CodeReset)
	resH = append(resH, 1)
	resM = append(resM, startVisibleIndex|vIdxBorderFlag) // Flag as border

	return resLines, resH, resM
}

var itemDescTags = []string{"ItemListUserDefined", "ItemListUserTemplate", "ItemListDeprecated", "ItemList"}

var itemDescFocusSwap = func() *strings.Replacer {
	var pairs []string
	for _, name := range itemDescTags {
		pairs = append(pairs, "{{|"+name+"|}}", "{{|"+name+"Focused|}}", "{{|"+name+"::::", "{{|"+name+"Focused::::")
	}
	return strings.NewReplacer(pairs...)
}()

// focusedItemDesc swaps desc's item tags for their Focused variants when desc
// starts with one (plain or carrying a link URL); ok is false otherwise.
func focusedItemDesc(desc string) (focused string, ok bool) {
	for _, name := range itemDescTags {
		if strings.HasPrefix(desc, "{{|"+name+"|}}") || strings.HasPrefix(desc, "{{|"+name+"::::") {
			return itemDescFocusSwap.Replace(desc), true
		}
	}
	return "", false
}

// MinDescBesideWidth is the narrowest description column a list
// puts beside its tags or names; narrower, descriptions go below them.
const MinDescBesideWidth = 12
