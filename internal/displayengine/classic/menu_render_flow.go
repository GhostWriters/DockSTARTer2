package classic

import (
	"strings"

	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"

	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// FlowItemSpacing is the gap between adjacent items on a flow-mode row: the
// left item's trailing changed marker and closing menu bracket, then the
// right item's opening menu bracket.
// Shared by renderFlowContent, GetFlowHeight, and HitRegions' flow-mode hit
// testing -- all three must agree or wrapping/hit-boxes desync from the
// actual render.
const FlowItemSpacing = 3

// focusedOptionValue swaps a dropdown value's styles (see
// DropdownValueMarkup) for their focused forms, for a focused row.
var focusedOptionValue = strings.NewReplacer(
	"{{|OptionValueBrackets|}}", "{{|OptionValueBracketsFocused|}}",
	"{{|OptionValue|}}", "{{|OptionValueFocused|}}",
)

// renderFlow renders items in a horizontal flow layout for compact menus
func (m *MenuModel) renderFlow() string {
	layout := GetLayout()
	maxWidth, _ := layout.InnerContentSize(m.width, m.height)
	// Subtract 2 for internal 1-char margin on each side (matching standard list menus)
	if maxWidth > 2 {
		maxWidth -= 2
	}
	return m.renderFlowContent(maxWidth)
}

// renderFlowContent renders the flow items at the given content width.
// Used by both renderFlow (standalone) and viewSubMenu (subMenu+flow combination).
func (m *MenuModel) renderFlowContent(maxWidth int) string {
	if m.FlowColumns >= 2 {
		return m.renderColumnContent(maxWidth, m.FlowColumns)
	}

	ctx := GetActiveContext()
	styles := GetStyles()
	dialogBG := styles.Dialog.GetBackground()

	// flowCell is an item drawn on a row, with what goes in the gap columns
	// around it: its trailing mark (a changed marker, or the processing
	// spinner; one column) and, while focused with Menu Brackets on, its
	// menu brackets; each blank when not shown. Its lock gutter goes before
	// the opening bracket.
	type flowCell struct {
		gutter, text, trail, open, closeCh string
	}
	var lines []string
	var currentLine []flowCell
	currentLineWidth := 0
	itemSpacing := FlowItemSpacing
	neutral := lipgloss.NewStyle().Background(dialogBG)
	blank := neutral.Render(" ")
	// after returns what follows a cell's text, up to n columns: its
	// trailing mark, then its closing bracket; without a mark the bracket
	// hugs the text, except in a marking grid, which keeps the mark's column.
	after := func(c flowCell, n int) string {
		first, second := c.trail, c.closeCh
		if c.trail == blank && !m.marksChanges() {
			first, second = c.closeCh, c.trail
		}
		switch {
		case n >= 2:
			return first + second
		case n == 1:
			return first
		}
		return ""
	}

	// joinLine joins a row's cells with the item gap: the trailing mark, the
	// closing bracket, then the next cell's gutter and opening bracket, so
	// focus never moves anything. The first cell's opening bracket takes the
	// row's left margin; the last cell's trailing mark and closing bracket
	// take the row's spare width and right margin.
	joinLine := func(cells []flowCell, width int) string {
		var b strings.Builder
		b.WriteString(cells[0].gutter + cells[0].open)
		for k, c := range cells {
			b.WriteString(c.text)
			if k < len(cells)-1 {
				b.WriteString(after(c, 2) + neutral.Render(strutil.Repeat(" ", itemSpacing-3)) + cells[k+1].gutter + cells[k+1].open)
				continue
			}
			// The last cell's: as much as fits in the spare width and margin.
			b.WriteString(after(c, maxWidth-width+1))
		}
		return b.String()
	}
	// The processing item's spinner takes its changed markers' slots (the
	// space before its label or value, and the column after it), so it
	// changes no widths; it shows while the dialog its action opened is up.
	spinStyle := styles.TagSpinner.Background(dialogBG)

	for i, item := range m.items {
		if item.IsSeparator {
			continue
		}
		isSelected := i == m.cursor && m.IsListActive()
		isDisabled := m.disabled || item.Locked

		var tagStyle, keyStyle lipgloss.Style
		switch {
		case isDisabled && isSelected:
			tagStyle, _ = ResolveDisabledStyle("TagFocused")
			keyStyle, _ = ResolveDisabledStyle("TagKeyFocused")
		case isDisabled:
			tagStyle, _ = ResolveDisabledStyle("Tag")
			keyStyle, _ = ResolveDisabledStyle("TagKey")
		case isSelected:
			tagStyle = theme.ThemeSemanticStyle("{{|TagFocused|}}")
			keyStyle = theme.ThemeSemanticStyle("{{|TagKeyFocused|}}")
		default:
			tagStyle = theme.ThemeSemanticStyle("{{|Tag|}}")
			keyStyle = theme.ThemeSemanticStyle("{{|TagKey|}}")
		}

		neutralStyle := lipgloss.NewStyle().Background(dialogBG)

		var spinL, spinR string
		if i == m.processingItemIdx {
			spinL, spinR = m.titleSpinner.Indicators()
		}
		hasValue := !item.IsCheckbox && !item.IsRadioButton && item.Desc != ""
		// A focused cell's menu brackets go in the gap columns around it.
		cellOpen, cellClose := boxBracketSlots(isSelected, ctx, neutralStyle)
		// Only a marking grid shows changed markers (see SetChangeMarks).
		changed := item.Changed && m.marksChanges()
		// lead is the space before the label or value, the spinner's slot.
		lead := func() string {
			if spinL != "" {
				return spinStyle.Render(spinL)
			}
			return neutralStyle.Render(" ")
		}
		markL, markR := blank, blank
		if m.marksChanges() {
			markL, markR = rowMarkers(item, changed, ctx, neutralStyle)
		}
		trail := markR
		if spinR != "" {
			trail = spinStyle.Render(spinR)
		}

		// Checkbox/Radio visual
		prefix := ""
		if item.IsRadioButton || item.IsCheckbox {
			// Flow/grid lists always keep their brackets, regardless of focus,
			// but the color still follows real keyboard focus (isSelected).
			content, bracket := checkboxStylePair(item.IsRadioButton, item.Checked, isSelected, isDisabled)
			space := lead()
			prefix = renderCheckbox(item.IsRadioButton, item.Checked, ctx.LineCharacters, true, "always", content, bracket) + space
		}

		// Tag with first-letter shortcut
		tag := item.Tag
		tagStr := ""
		if len(tag) > 0 {
			letterIdx := 0
			if strings.HasPrefix(tag, "[") && len(tag) > 1 {
				letterIdx = 1
			}
			p := tag[:letterIdx]
			f := string(tag[letterIdx])
			r := tag[letterIdx+1:]
			tagStr = tagStyle.Render(p) + keyStyle.Render(f) + tagStyle.Render(r)
		}

		itemGutter := ""
		if m.showLockGutter {
			lockChar := ""
			if item.IsInvalid {
				marker := invalidMarker
				if !ctx.LineCharacters {
					marker = invalidMarkerAscii
				}
				lockChar = RenderThemeText("{{|MarkerInvalid|}}"+marker+"{{[-]}}", neutralStyle)
			} else if item.Locked {
				marker := lockedMarker
				if !ctx.LineCharacters {
					marker = lockedMarkerAscii
				}
				lockChar = RenderThemeText("{{|MarkerLocked|}}"+marker+"{{[-]}}", neutralStyle)
			} else if item.IsNew && !m.marksChanges() {
				// Same transient "changed" indicator as App Select's
				// just-added/renamed marker, reusing the same field and glyph.
				arrow := subMenuCollapsed
				if !ctx.LineCharacters {
					arrow = subMenuCollapsedAscii
				}
				lockChar = RenderThemeText("{{|MarkerAdded|}}"+arrow+"{{[-]}}", neutralStyle)
			} else {
				lockChar = neutralStyle.Render(" ")
			}
			itemGutter = lockChar
		}

		if m.activityGutterWidth >= 1 {
			// For flow menus, we reserve space for activity but dont typically show it
			itemGutter += neutralStyle.Render(strutil.Repeat(" ", m.activityGutterWidth))
		}

		leadMark := ""
		if m.marksChanges() {
			leadMark = markL
		}
		itemContent := leadMark + prefix + tagStr

		// For non-checkbox/non-radio items (e.g. dropdowns), append the value inline.
		// Neutral space (dialogBG) breaks the selection background color in the gap only.
		if hasValue {
			// Neutral space breaks the tag background before the value color
			// starts; the leading changed marker or spinner takes it.
			space := lead()
			if isSelected {
				itemContent += space + RenderThemeText(focusedOptionValue.Replace(item.Desc), ctx.OptionValueFocused)
			} else {
				itemContent += space + RenderThemeText(item.Desc, neutralStyle)
			}
		}

		// Hard reset after each element to ensure background colors (like selection)
		// don't bleed into the itemSpacing gaps.
		itemContent += semstyle.CodeReset

		itemWidth := lipgloss.Width(GetPlainText(itemGutter + itemContent))
		cell := flowCell{gutter: itemGutter, text: itemContent, trail: trail, open: cellOpen, closeCh: cellClose}

		// Check if we need to wrap
		if currentLineWidth > 0 && currentLineWidth+itemSpacing+itemWidth > maxWidth {
			lines = append(lines, joinLine(currentLine, currentLineWidth))
			currentLine = []flowCell{cell}
			currentLineWidth = itemWidth
		} else {
			currentLine = append(currentLine, cell)
			if currentLineWidth > 0 {
				currentLineWidth += itemSpacing
			}
			currentLineWidth += itemWidth
		}
	}

	// Add final line
	if len(currentLine) > 0 {
		lines = append(lines, joinLine(currentLine, currentLineWidth))
	}

	// Clip to viewport when maxFlowRows is set -- same windowing helper
	// renderColumnContent uses for the FlowColumns>=2 grid case.
	rows := len(lines)
	startRow, endRow := columnModeVisibleRows(rows, m.MaxFlowRows, m.ViewStartY)
	visible := lines[startRow:endRow]
	scrolling := m.MaxFlowRows > 0 && rows > m.MaxFlowRows

	// 1-char side margins match MenuItemDelegate.Render; joinLine fills the
	// left one. maxWidth+2 undoes renderFlow/viewSubMenu's own
	// pre-subtraction (see this func's doc comment). The scrollbar goes on
	// the border (see viewSubMenu).
	lineStyle := lipgloss.NewStyle().Background(dialogBG).Width(maxWidth + 2)
	for i, line := range visible {
		visible[i] = lineStyle.Render(line)
	}
	m.Scroll.Info = ScrollbarInfo{Height: endRow - startRow}
	if scrolling {
		m.Scroll.Info = ComputeScrollbarInfo(rows, endRow-startRow, startRow, endRow-startRow)
	}
	return lipgloss.JoinVertical(lipgloss.Left, visible...)
}

// boxSlotsWidth returns the width of the menu bracket columns either side
// of a column grid item's checkbox or radio button.
func boxSlotsWidth(ctx StyleContext) int {
	open, closeCh := bracketGlyphs(ctx)
	return lipgloss.Width(open) + lipgloss.Width(closeCh)
}

// flowMarkWidth returns the column a marking flow grid keeps before each
// cell for its leading changed marker, or 0.
func (m *MenuModel) flowMarkWidth() int {
	if m.marksChanges() {
		return 1
	}
	return 0
}

// columnModeVisibleRows returns the [startRow, endRow) window of column-mode
// rows actually drawn, given the total row count and the menu's current
// MaxFlowRows/ViewStartY scroll state. Used by both renderColumnContent and
// its hit-region counterpart so a scrolled column-mode menu can't render one
// window while hit-testing against a different one.
func columnModeVisibleRows(rows, maxFlowRows, viewStartY int) (startRow, endRow int) {
	if maxFlowRows <= 0 {
		return 0, rows
	}
	startRow = viewStartY
	if startRow > rows-maxFlowRows {
		startRow = rows - maxFlowRows
	}
	if startRow < 0 {
		startRow = 0
	}
	endRow = startRow + maxFlowRows
	if endRow > rows {
		endRow = rows
	}
	return startRow, endRow
}

// renderColumnContent renders items in N balanced vertical columns.
// Column widths are determined by the widest item in each column.
func (m *MenuModel) renderColumnContent(maxWidth, numCols int) string {
	ctx := GetActiveContext()
	styles := GetStyles()
	dialogBG := styles.Dialog.GetBackground()
	neutralStyle := lipgloss.NewStyle().Background(dialogBG)
	colGap := 2

	// index of non-separator items in m.items
	var itemIndices []int
	for i, item := range m.items {
		if !item.IsSeparator {
			itemIndices = append(itemIndices, i)
		}
	}

	n := len(itemIndices)
	if n == 0 {
		lineStyle := lipgloss.NewStyle().Background(dialogBG).Padding(0, 1).Width(maxWidth + 2)
		return lineStyle.Render("")
	}

	// Distribute items into columns top-to-bottom.
	rows := (n + numCols - 1) / numCols

	// Measure plain-text width of each item (without selection styling).
	itemWidths := make([]int, n)
	for ni, ii := range itemIndices {
		item := m.items[ii]
		cbWidth := 0
		if item.IsRadioButton || item.IsCheckbox {
			glyph := radioOffAscii + " "
			if ctx.LineCharacters {
				glyph = radioOff + " "
			}
			cbWidth = lipgloss.Width(glyph) + boxSlotsWidth(ctx)
		}
		itemWidths[ni] = cbWidth + lipgloss.Width(GetPlainText(item.Tag))
	}

	// Find the widest item in each column.
	colWidths := make([]int, numCols)
	for col := 0; col < numCols; col++ {
		for row := 0; row < rows; row++ {
			ni := col*rows + row
			if ni >= n {
				break
			}
			if itemWidths[ni] > colWidths[col] {
				colWidths[col] = itemWidths[ni]
			}
		}
	}

	// Clip to viewport when maxFlowRows is set.
	startRow, endRow := columnModeVisibleRows(rows, m.MaxFlowRows, m.ViewStartY)

	// Build each row: render each item then pad to its column width.
	var lines []string
	for row := startRow; row < endRow; row++ {
		var parts []string
		for col := 0; col < numCols; col++ {
			ni := col*rows + row
			colW := colWidths[col]
			if ni >= n {
				// Empty cell — fill with neutral background to keep columns aligned.
				parts = append(parts, neutralStyle.Width(colW).Render(""))
				continue
			}
			ii := itemIndices[ni]
			item := m.items[ii]
			isSelected := ii == m.cursor && m.IsListActive()
			isDisabled := m.disabled || item.Locked

			var tagStyle, keyStyle lipgloss.Style
			switch {
			case isDisabled && isSelected:
				tagStyle, _ = ResolveDisabledStyle("TagFocused")
				keyStyle, _ = ResolveDisabledStyle("TagKeyFocused")
			case isDisabled:
				tagStyle, _ = ResolveDisabledStyle("Tag")
				keyStyle, _ = ResolveDisabledStyle("TagKey")
			case isSelected:
				tagStyle = theme.ThemeSemanticStyle("{{|TagFocused|}}")
				keyStyle = theme.ThemeSemanticStyle("{{|TagKeyFocused|}}")
			default:
				tagStyle = theme.ThemeSemanticStyle("{{|Tag|}}")
				keyStyle = theme.ThemeSemanticStyle("{{|TagKey|}}")
			}

			prefix := ""
			if item.IsRadioButton || item.IsCheckbox {
				// Flow/grid lists always keep their brackets, regardless of focus,
				// but the color still follows real keyboard focus (isSelected).
				content, bracket := checkboxStylePair(item.IsRadioButton, item.Checked, isSelected, isDisabled)
				open, closeCh := boxBracketSlots(isSelected, ctx, neutralStyle)
				prefix = open + renderCheckbox(item.IsRadioButton, item.Checked, ctx.LineCharacters, true, "always", content, bracket) + closeCh + neutralStyle.Render(" ")
			}

			tag := item.Tag
			tagStr := ""
			if len(tag) > 0 {
				letterIdx := 0
				if strings.HasPrefix(tag, "[") && len(tag) > 1 {
					letterIdx = 1
				}
				p := tag[:letterIdx]
				f := string(tag[letterIdx])
				r := tag[letterIdx+1:]
				tagStr = tagStyle.Render(p) + keyStyle.Render(f) + tagStyle.Render(r)
			}

			content := prefix + tagStr + semstyle.CodeReset
			// Pad to column width with neutral background so hit zone is exact.
			pad := colW - itemWidths[ni]
			if pad > 0 {
				content += neutralStyle.Render(strutil.Repeat(" ", pad))
			}
			parts = append(parts, content)
		}
		// Join columns with a neutral gap.
		lines = append(lines, strings.Join(parts, neutralStyle.Render(strutil.Repeat(" ", colGap))))
	}

	scrolling := m.MaxFlowRows > 0 && rows > m.MaxFlowRows
	visibleRows := endRow - startRow

	// The lineStyle width must match maxWidth exactly (the outer border's content width).
	// Padding(0,1) adds 1 char on each side, so inner content = maxWidth - 2.
	// The scrollbar goes on the border (see viewSubMenu).
	lineStyle := lipgloss.NewStyle().Background(dialogBG).Padding(0, 1).Width(maxWidth)
	for i, line := range lines {
		lines[i] = lineStyle.Render(line)
	}
	m.Scroll.Info = ScrollbarInfo{Height: visibleRows}
	if scrolling {
		m.Scroll.Info = ComputeScrollbarInfo(rows, visibleRows, startRow, visibleRows)
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// GetFlowHeight calculates required lines for the given maxWidth.
// maxWidth must already be the usable content width (same value passed to renderFlowContent).
func (m *MenuModel) GetFlowHeight(maxWidth int) int {
	if len(m.items) == 0 {
		m.lastFlowRows = 0
		return 0
	}

	if m.FlowColumns >= 2 {
		// Count non-separator items and divide into columns.
		n := 0
		for _, item := range m.items {
			if !item.IsSeparator {
				n++
			}
		}
		rows := (n + m.FlowColumns - 1) / m.FlowColumns
		if m.MaxFlowRows > 0 && rows > m.MaxFlowRows {
			return m.MaxFlowRows
		}
		return rows
	}

	ctx := GetActiveContext()

	lines := 1
	currentLineWidth := 0
	itemSpacing := FlowItemSpacing

	for _, item := range m.items {
		if item.IsSeparator {
			continue
		}
		// Dynamic width calculation
		cbWidth := 0
		if item.IsRadioButton || item.IsCheckbox {
			glyph := ""
			if ctx.LineCharacters {
				if item.IsRadioButton {
					glyph = radioOff + " "
				} else {
					glyph = checkOff + " "
				}
			} else {
				// ASCII glyphs also get a trailing space (matching renderFlowContent's
				// `renderCheckbox(...) + neutralStyle.Render(" ")` which adds the space).
				if item.IsRadioButton {
					glyph = radioOffAscii + " "
				} else {
					glyph = checkOffAscii + " "
				}
			}
			cbWidth = lipgloss.Width(glyph)
		}

		lockMarkerWidth := 0
		if m.showLockGutter {
			lockMarkerWidth = m.StatusGutterWidth()
		}

		itemWidth := lockMarkerWidth + m.flowMarkWidth() + cbWidth + lipgloss.Width(GetPlainText(item.Tag))

		// For non-checkbox/non-radio items, include the Desc width
		// to match renderFlow which appends Desc inline
		if !item.IsCheckbox && !item.IsRadioButton && item.Desc != "" {
			itemWidth += 1 + lipgloss.Width(GetPlainText(item.Desc))
		}

		if currentLineWidth > 0 && currentLineWidth+itemSpacing+itemWidth > maxWidth {
			lines++
			currentLineWidth = itemWidth
		} else {
			if currentLineWidth > 0 {
				currentLineWidth += itemSpacing
			}
			currentLineWidth += itemWidth
		}
	}

	// Always the true, uncapped natural row count -- MaxFlowRows for
	// FlowColumns<2 wrap mode is derived fresh inside SetSize from whatever
	// height was last given (see menu_update.go), not a stable property of
	// this content, so baking it into GetFlowHeight's own return value would
	// leak a transient, possibly-stale cap into every caller, including ones
	// (like SectionHeight, asking "how much do you actually need") that
	// must see the real natural size to avoid a stale-cap/stale-allocation
	// feedback loop. Callers that specifically want the capped, currently-
	// rendered row count (SetSize's own flowLines, hit-region button
	// positioning) apply MaxFlowRows themselves at their own call site.
	m.lastFlowRows = lines
	return lines
}

// flowRowForCursor returns which wrapped row (0-based) m.cursor's item
// currently falls on, for FlowColumns<2 wrap mode. Unlike the FlowColumns>=2
// grid case (rows derivable from index arithmetic alone), a wrap row depends
// on cumulative item width, so this replays the same line-break logic
// GetFlowHeight uses -- needed so the scrolled viewport can follow the
// keyboard cursor correctly (see SetSize's viewStartY-follows-cursor block).
func (m *MenuModel) flowRowForCursor(maxWidth int) int {
	ctx := GetActiveContext()
	row := 0
	currentLineWidth := 0
	itemSpacing := FlowItemSpacing

	for i, item := range m.items {
		if item.IsSeparator {
			continue
		}
		cbWidth := 0
		if item.IsRadioButton || item.IsCheckbox {
			glyph := ""
			if ctx.LineCharacters {
				if item.IsRadioButton {
					glyph = radioOff + " "
				} else {
					glyph = checkOff + " "
				}
			} else {
				if item.IsRadioButton {
					glyph = radioOffAscii + " "
				} else {
					glyph = checkOffAscii + " "
				}
			}
			cbWidth = lipgloss.Width(glyph)
		}

		lockMarkerWidth := 0
		if m.showLockGutter {
			lockMarkerWidth = m.StatusGutterWidth()
		}

		itemWidth := lockMarkerWidth + m.flowMarkWidth() + cbWidth + lipgloss.Width(GetPlainText(item.Tag))
		if !item.IsCheckbox && !item.IsRadioButton && item.Desc != "" {
			itemWidth += 1 + lipgloss.Width(GetPlainText(item.Desc))
		}

		if currentLineWidth > 0 && currentLineWidth+itemSpacing+itemWidth > maxWidth {
			row++
			currentLineWidth = itemWidth
		} else {
			if currentLineWidth > 0 {
				currentLineWidth += itemSpacing
			}
			currentLineWidth += itemWidth
		}

		if i == m.cursor {
			return row
		}
	}
	return row
}
