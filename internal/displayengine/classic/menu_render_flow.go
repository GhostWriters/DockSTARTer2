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

// renderFlowContent renders the flow items at the given content width, with a 1-column
// margin each side.
func (m *MenuModel) renderFlowContent(maxWidth int) string {
	if m.FlowColumns >= 2 {
		return m.renderColumnContent(maxWidth, m.FlowColumns)
	}

	ctx := GetActiveContext()
	styles := GetStyles()
	dialogBG := styles.Dialog.GetBackground()

	// drawnCell is a cell with what goes in the gap columns around it: its
	// trailing mark (a changed marker, or the processing spinner; one column)
	// and, while focused with Menu Brackets on, its menu brackets; each blank
	// when not shown. Its lock gutter goes before the opening bracket.
	type drawnCell struct {
		gutter, text, trail, open, closeCh string
	}
	neutral := lipgloss.NewStyle().Background(dialogBG)
	blank := neutral.Render(" ")
	// after returns what follows a cell's text, up to n columns: its
	// trailing mark, then its closing bracket; without a mark the bracket
	// hugs the text, except in a marking grid, which keeps the mark's column.
	after := func(c drawnCell, n int) string {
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

	cells, rows := m.flowCells(maxWidth)
	startRow, endRow := flowVisibleRows(rows, m.MaxFlowRows, m.ViewStartY)

	// Cells are joined with the item gap: the trailing mark, the closing
	// bracket, then the next cell's gutter and opening bracket, so focus never
	// moves anything. The first cell's opening bracket takes the row's left
	// margin; the last cell's trailing mark and closing bracket take what fits
	// of the row's spare width and right margin.
	lines := make([]string, endRow-startRow)
	var previous drawnCell
	for k, pos := range cells {
		if pos.row < startRow || pos.row >= endRow {
			continue
		}
		i, item := pos.idx, m.items[pos.idx]
		isSelected := i == m.cursor && m.IsListActive()
		isDisabled := m.disabled || item.Locked
		tagStyle, keyStyle := rowTagStyles(isSelected, isDisabled)

		// A focused cell's menu brackets go in the gap columns around it, as
		// does a spinning cell's spinner.
		cellOpen, cellClose := boxBracketSlots(isSelected, ctx, neutral)
		if i == m.processingItemIdx {
			cellOpen, cellClose = m.spinSlots(ctx, neutral)
		}
		// Only a marking grid shows changed markers (see SetChangeMarks).
		changed := item.Changed && m.marksChanges()
		markL, markR := blank, blank
		if m.marksChanges() {
			markL, markR = rowMarkers(item, changed, ctx, neutral)
		}

		// Checkbox/Radio visual
		prefix := ""
		if item.IsRadioButton || item.IsCheckbox {
			// Flow/grid lists always keep their brackets, regardless of focus,
			// but the color still follows real keyboard focus (isSelected).
			content, bracket := checkboxStylePair(item.IsRadioButton, item.Checked, isSelected, isDisabled)
			prefix = renderCheckbox(item.IsRadioButton, item.Checked, ctx.LineCharacters, true, "always", content, bracket) + blank
		}

		gutterItem := item
		gutterItem.IsReferenced, gutterItem.IsCheckbox = false, false // a grid has no activity markers
		itemGutter := m.RenderItemGutter(gutterItem, neutral, "")
		if item.IsNew && !item.IsInvalid && !item.Locked && m.showLockGutter && !m.marksChanges() {
			// As App Select marks a row just added or renamed.
			arrow := subMenuCollapsed
			if !ctx.LineCharacters {
				arrow = subMenuCollapsedAscii
			}
			itemGutter = RenderThemeText("{{|MarkerAdded|}}"+arrow+"{{[-]}}", neutral) + neutral.Render(strutil.Repeat(" ", m.activityGutterWidth))
		}

		leadMark := ""
		if m.marksChanges() {
			leadMark = markL
		}
		itemContent := leadMark + prefix + styledTag(item.Tag, tagStyle, keyStyle)

		// A dropdown's value.
		if !item.IsCheckbox && !item.IsRadioButton && item.Desc != "" {
			if isSelected {
				itemContent += blank + RenderThemeText(focusedOptionValue.Replace(item.Desc), ctx.OptionValueFocused)
			} else {
				itemContent += blank + RenderThemeText(item.Desc, neutral)
			}
		}

		// Hard reset after each element to ensure background colors (like selection)
		// don't bleed into the itemSpacing gaps.
		itemContent += semstyle.CodeReset

		cell := drawnCell{gutter: itemGutter, text: itemContent, trail: markR, open: cellOpen, closeCh: cellClose}
		line := &lines[pos.row-startRow]
		if pos.x > 0 {
			*line += after(previous, 2) + neutral.Render(strutil.Repeat(" ", FlowItemSpacing-3))
		}
		*line += cell.gutter + cell.open + cell.text
		if k == len(cells)-1 || cells[k+1].row != pos.row {
			*line += after(cell, maxWidth-(pos.x+pos.width)+1)
		}
		previous = cell
	}

	// maxWidth leaves out the 1-column side margins (see renderFlow). The
	// scrollbar goes on the border (see viewSubMenu).
	lineStyle := neutral.Width(maxWidth + 2)
	for i, line := range lines {
		lines[i] = lineStyle.Render(line)
	}
	m.Scroll.Info = ScrollbarInfo{Height: len(lines)}
	if rows > len(lines) {
		m.Scroll.Info = ComputeScrollbarInfo(rows, len(lines), startRow, len(lines))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// flowCell is where an item of a wrapping flow goes: its row, its column within the
// flow's content, and its width with its gutter.
type flowCell struct {
	idx, row, x, width int
}

// flowCells lays out a wrapping flow at the given content width.
func (m *MenuModel) flowCells(maxWidth int) (cells []flowCell, rows int) {
	gutter := m.StatusGutterWidth() + m.flowMarkWidth()
	for i, item := range m.items {
		if item.IsSeparator {
			continue
		}
		width := gutter + lipgloss.Width(GetPlainText(item.Tag))
		switch {
		case item.IsCheckbox, item.IsRadioButton:
			width += GetLayout().CheckboxWidth() + 1
		case item.Desc != "":
			width += 1 + lipgloss.Width(GetPlainText(item.Desc))
		}
		cell := flowCell{idx: i, width: width}
		if n := len(cells); n > 0 {
			last := cells[n-1]
			cell.row, cell.x = last.row, last.x+last.width+FlowItemSpacing
			if cell.x+width > maxWidth {
				cell.row, cell.x = last.row+1, 0
			}
		}
		cells = append(cells, cell)
	}
	if len(cells) == 0 {
		return nil, 0
	}
	return cells, cells[len(cells)-1].row + 1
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

// flowVisibleRows returns the [startRow, endRow) window of column-mode
// rows actually drawn, given the total row count and the menu's current
// MaxFlowRows/ViewStartY scroll state. Used by both renderColumnContent and
// its hit-region counterpart so a scrolled column-mode menu can't render one
// window while hit-testing against a different one.
func flowVisibleRows(rows, maxFlowRows, viewStartY int) (startRow, endRow int) {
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

	grid := m.flowGrid(numCols)
	rows := grid.rows
	startRow, endRow := flowVisibleRows(rows, m.MaxFlowRows, m.ViewStartY)

	// Build each row: render each item then pad to its column width.
	var lines []string
	for row := startRow; row < endRow; row++ {
		var parts []string
		for col := 0; col < numCols; col++ {
			ni := col*rows + row
			colW := grid.colWidths[col]
			if ni >= len(grid.items) {
				parts = append(parts, neutralStyle.Render(strutil.Repeat(" ", colW)))
				continue
			}
			ii := grid.items[ni]
			item := m.items[ii]
			isSelected := ii == m.cursor && m.IsListActive()
			isDisabled := m.disabled || item.Locked

			tagStyle, keyStyle := rowTagStyles(isSelected, isDisabled)

			prefix := ""
			if item.IsRadioButton || item.IsCheckbox {
				// Flow/grid lists always keep their brackets, regardless of focus,
				// but the color still follows real keyboard focus (isSelected).
				content, bracket := checkboxStylePair(item.IsRadioButton, item.Checked, isSelected, isDisabled)
				open, closeCh := boxBracketSlots(isSelected, ctx, neutralStyle)
				if ii == m.processingItemIdx {
					open, closeCh = m.spinSlots(ctx, neutralStyle)
				}
				prefix = open + renderCheckbox(item.IsRadioButton, item.Checked, ctx.LineCharacters, true, "always", content, bracket) + closeCh + neutralStyle.Render(" ")
			}

			content := prefix + styledTag(item.Tag, tagStyle, keyStyle) + semstyle.CodeReset
			// Pad to column width with neutral background so hit zone is exact.
			pad := colW - grid.widths[ni]
			if pad > 0 {
				content += neutralStyle.Render(strutil.Repeat(" ", pad))
			}
			parts = append(parts, content)
		}
		// Join columns with a neutral gap.
		lines = append(lines, strings.Join(parts, neutralStyle.Render(strutil.Repeat(" ", flowColumnGap))))
	}

	// The 1-column side margins. The scrollbar goes on the border (see viewSubMenu).
	lineStyle := neutralStyle.Padding(0, 1).Width(maxWidth + 2)
	for i, line := range lines {
		lines[i] = lineStyle.Render(line)
	}
	m.Scroll.Info = ScrollbarInfo{Height: len(lines)}
	if rows > len(lines) {
		m.Scroll.Info = ComputeScrollbarInfo(rows, len(lines), startRow, len(lines))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// flowColumnGap is the gap between the columns of a column grid.
const flowColumnGap = 2

// flowGrid is how a column grid lays out its items: down each column, then on to the next.
type flowGrid struct {
	items     []int // the items' indexes, separators left out
	widths    []int // each of items' width
	colWidths []int // each column's width
	rows      int
}

// flowGrid lays the items out in numCols columns.
func (m *MenuModel) flowGrid(numCols int) flowGrid {
	g := flowGrid{colWidths: make([]int, numCols)}
	for i, item := range m.items {
		if item.IsSeparator {
			continue
		}
		width := lipgloss.Width(GetPlainText(item.Tag))
		if item.IsRadioButton || item.IsCheckbox {
			width += GetLayout().CheckboxWidth() + 1 + boxSlotsWidth(GetActiveContext())
		}
		g.items, g.widths = append(g.items, i), append(g.widths, width)
	}
	g.rows = (len(g.items) + numCols - 1) / numCols
	for i, w := range g.widths {
		g.colWidths[i/g.rows] = max(g.colWidths[i/g.rows], w)
	}
	return g
}

// GetFlowHeight returns the rows that the flow takes at maxWidth, the content width given
// to renderFlowContent. A column grid's are capped to MaxFlowRows; a wrapping flow's
// aren't, as SetSize takes its cap from them.
func (m *MenuModel) GetFlowHeight(maxWidth int) int {
	if m.FlowColumns >= 2 {
		rows := m.flowGrid(m.FlowColumns).rows
		if m.MaxFlowRows > 0 {
			rows = min(rows, m.MaxFlowRows)
		}
		return rows
	}
	_, m.lastFlowRows = m.flowCells(maxWidth)
	return m.lastFlowRows
}

// flowRowForCursor returns the row of a wrapping flow that the cursor's item is on.
func (m *MenuModel) flowRowForCursor(maxWidth int) int {
	cells, _ := m.flowCells(maxWidth)
	row := 0
	for _, c := range cells {
		if c.idx > m.cursor {
			break
		}
		row = c.row
	}
	return row
}

// rowTagStyles returns the styles of a row's tag and of its first letter.
func rowTagStyles(selected, disabled bool) (tag, key lipgloss.Style) {
	suffix := ""
	if selected {
		suffix = "Focused"
	}
	if disabled {
		tag, _ = ResolveDisabledStyle("Tag" + suffix)
		key, _ = ResolveDisabledStyle("TagKey" + suffix)
		return tag, key
	}
	return theme.ThemeSemanticStyle("{{|Tag" + suffix + "|}}"), theme.ThemeSemanticStyle("{{|TagKey" + suffix + "|}}")
}

// styledTag renders tag, its first letter, after a "[", in the key style.
func styledTag(tag string, tagStyle, keyStyle lipgloss.Style) string {
	runes := []rune(tag)
	if len(runes) == 0 {
		return ""
	}
	letter := 0
	if runes[0] == '[' && len(runes) > 1 {
		letter = 1
	}
	rest := string(runes[letter+1:])
	if strings.Contains(rest, "{{") {
		rest = RenderThemeText(rest, tagStyle)
	} else {
		rest = tagStyle.Render(rest)
	}
	return tagStyle.Render(string(runes[:letter])) + keyStyle.Render(string(runes[letter])) + rest
}
