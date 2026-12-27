// DS2-added extensions to the textarea component.
// This file contains types, methods, and functions that are new additions
// to the forked charmbracelet/bubbles textarea — not modifications of the
// original source. Functions that were modified from the original remain in
// textarea.go.
package enveditor

import (
	"image/color"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/sergi/go-diff/diffmatchpatch"

	"DockSTARTer2/internal/colorutil"
	"DockSTARTer2/internal/tui/components/enveditor/memoization"
	"DockSTARTer2/internal/tui/components/selection"
)

// undoSnapshot captures editor state before a modifying operation.
type undoSnapshot struct {
	value    [][]rune
	lineMeta []Line
	row, col int
}

// Line represents a single line in our environment variable editor.
type Line struct {
	ReadOnly         bool
	IsVariable       bool // KEY=VALUE
	IsUserDefined    bool // can be reordered
	EditableStartCol int
	DefaultValue     string
	PendingDelete    bool   // removed by the next save; shown struck through
	InitialLine      string // the line as loaded, "" for one that's added
	IsNewLine        bool   // added by the user after loading
	IsInvalid        bool   // has a name that isn't allowed there
	IsComment        bool   // starts with # or ***
	// InitialPrevLine is the InitialLine of the line that was above this one when loaded,
	// and HadPrevLine whether there was one. A line that the user moved (DirectlyMoved)
	// counts as moved while another one is above it: rows would shift with every line
	// added or removed higher up.
	InitialPrevLine string
	HadPrevLine     bool
	DirectlyMoved   bool
}

// IsOverwrite returns true when the textarea is in overwrite (replace) mode.
func (m Model) IsOverwrite() bool { return m.Overwrite }

// ToggleOverwrite switches between insert and overwrite mode without moving
// the cursor.
func (m *Model) ToggleOverwrite() {
	m.Overwrite = !m.Overwrite
	m.updateVirtualCursorStyle()
}

// IsEditableAtCursor returns true when the cursor is on an editable position.
func (m Model) IsEditableAtCursor() bool { return m.isEditableAtCursor() }

// CurrentVariableName returns the variable key on the current cursor line, or "" if none.
func (m Model) CurrentVariableName() string {
	if m.row >= len(m.lineMeta) || !m.lineMeta[m.row].IsVariable {
		return ""
	}
	return m.rowVarName(m.row)
}

// VariableNameAt returns the variable key on row, or "" if none.
func (m Model) VariableNameAt(row int) string { return m.rowVarName(row) }

// IsNewLineKey reports whether key's line was added since the tab loaded, by the user or
// by the formatter, as its + in the gutter shows.
func (m *Model) IsNewLineKey(key string) bool {
	row := m.findVar(key, nil)
	return row >= 0 && (m.lineMeta[row].IsNewLine || m.lineMeta[row].InitialLine == "")
}

// GotoFirstEditable moves the cursor to the first editable position in the
// buffer -- the first line that's actually a variable or user-defined
// content, not merely "not ReadOnly" (a plain spacer blank line between
// comment blocks satisfies that too, without being a real editing target).
// Falls back to the last line if nothing qualifies.
func (m *Model) GotoFirstEditable() {
	for row, meta := range m.lineMeta {
		if meta.ReadOnly || meta.PendingDelete {
			continue
		}
		if !meta.IsVariable && !meta.IsUserDefined {
			continue
		}
		m.row = row
		m.col = meta.EditableStartCol
		m.repositionView()
		return
	}
	m.row = max(0, len(m.value)-1)
	m.col = 0
	m.repositionView()
}

// GotoVariable moves the cursor to the start of varName's value on its line
// that isn't staged for deletion, reporting whether it has one.
func (m *Model) GotoVariable(varName string) bool {
	row := m.findVar(varName, isKept)
	if row < 0 {
		return false
	}
	m.row, m.col = row, m.lineMeta[row].EditableStartCol
	m.repositionView()
	return true
}

// GetContent returns the reconstituted .env file content, excluding any lines
// marked as PendingDelete (those will be removed when the file is saved).
func (m *Model) GetContent() string {
	var sb strings.Builder
	needNewline := false
	for i, l := range m.value {
		if i < len(m.lineMeta) && m.lineMeta[i].PendingDelete {
			continue
		}
		if needNewline {
			sb.WriteString("\n")
		}
		sb.WriteString(string(l))
		needNewline = true
	}
	// Always end with a trailing newline.
	if needNewline {
		sb.WriteString("\n")
	}
	return sb.String()
}

// isDirectlyMoved reports whether the user moved row i and another line than at first is
// above it now.
func (m *Model) isDirectlyMoved(i int) bool {
	meta := m.lineMeta[i]
	switch {
	case !meta.DirectlyMoved:
		return false
	case i == 0:
		return meta.HadPrevLine
	default:
		return !meta.HadPrevLine || m.lineMeta[i-1].InitialLine != meta.InitialPrevLine
	}
}

// HasMovedLines reports whether any line is moved.
func (m *Model) HasMovedLines() bool {
	for i := range m.lineMeta {
		if m.isDirectlyMoved(i) {
			return true
		}
	}
	return false
}

// ActiveLines returns the buffer as a []string with PendingDelete lines excluded.
func (m *Model) ActiveLines() []string {
	out := make([]string, 0, len(m.value))
	for i, l := range m.value {
		if i < len(m.lineMeta) && m.lineMeta[i].PendingDelete {
			continue
		}
		out = append(out, string(l))
	}
	return out
}

// AllLines returns the buffer as a []string, including PendingDelete lines --
// used where a staged deletion must still count as present, e.g. when
// preserving it across ReformatEnv's preservePendingDeletes=true auto-refresh.
func (m *Model) AllLines() []string {
	out := make([]string, len(m.value))
	for i, l := range m.value {
		out[i] = string(l)
	}
	return out
}

// CurrentLineMeta returns the meta information of the current line
func (m *Model) CurrentLineMeta() (Line, bool) {
	if m.row < len(m.lineMeta) {
		return m.lineMeta[m.row], true
	}
	return Line{}, false
}

// AddVariable appends a new variable line to the editor
func (m *Model) AddVariable(key string, value string) {
	m.insertVariableAt(len(m.value), key, value)
}

func (m *Model) insertVariableAt(row int, key string, value string) {
	m.diffCache = make(map[int][]bool)
	newLine := key + "=" + value
	if key == "" && value == "" {
		newLine = ""
	}
	l := Line{
		IsVariable:    key != "",
		IsUserDefined: true,
		IsNewLine:     true,
	}

	if key != "" && m.ValidateFunc != nil {
		l.IsInvalid = !m.ValidVarName(key)
	}

	if key != "" {
		l.EditableStartCol = len(key) + 1
	}

	if row >= len(m.value) {
		m.value = append(m.value, []rune(newLine))
		m.lineMeta = append(m.lineMeta, l)
		m.row = len(m.value) - 1
	} else {
		m.value = slices.Insert(m.value, row, []rune(newLine))
		m.lineMeta = slices.Insert(m.lineMeta, row, l)
		m.row = row
	}
	m.col = 0
	if key != "" {
		m.col = len(newLine)
	}
	m.repositionView()
}

// MoveVariableUp swaps the current row with the one above it, if both can move.
func (m *Model) MoveVariableUp() { m.moveVariable(m.row - 1) }

// MoveVariableDown swaps the current row with the one below it, if both can move.
func (m *Model) MoveVariableDown() { m.moveVariable(m.row + 1) }

func (m *Model) moveVariable(to int) {
	if m.canMove(m.row) && m.canMove(to) {
		m.pushUndoSnapshot()
		m.swapWith(to)
		m.repositionView()
	}
}

// canMove reports whether row is a line of the user's, also one marked for deletion.
func (m *Model) canMove(row int) bool {
	if row < 0 || row >= len(m.lineMeta) {
		return false
	}
	meta := m.lineMeta[row]
	return meta.IsUserDefined && (!meta.ReadOnly || meta.PendingDelete)
}

// swapWith moves the cursor's line to a neighboring row. Only that line counts as moved,
// not the one that makes way.
func (m *Model) swapWith(to int) {
	from := m.row
	m.value[from], m.value[to] = m.value[to], m.value[from]
	m.lineMeta[from], m.lineMeta[to] = m.lineMeta[to], m.lineMeta[from]
	m.lineMeta[to].DirectlyMoved = true
	m.row = to
	m.InvalidateCache()
}

// DeleteCurrentVariable marks the row under the cursor as pending deletion.
// The line stays visible with strikethrough styling until the file is saved.
// Ctrl+Z (undo) can restore it. Refresh from disk also clears all pending deletes.
func (m *Model) DeleteCurrentVariable() bool {
	if m.row >= len(m.lineMeta) || m.lineMeta[m.row].ReadOnly {
		return false
	}
	m.pushUndoSnapshot()
	m.lineMeta[m.row].PendingDelete = true
	m.lineMeta[m.row].ReadOnly = true // prevent editing while pending
	m.InvalidateCache()
	return true
}

// UndeleteCurrentVariable clears the PendingDelete flag on the current line,
// restoring it to its pre-deletion state.
func (m *Model) UndeleteCurrentVariable() bool {
	if m.row >= len(m.lineMeta) || !m.lineMeta[m.row].PendingDelete {
		return false
	}
	m.pushUndoSnapshot()
	m.lineMeta[m.row].PendingDelete = false
	m.lineMeta[m.row].ReadOnly = false
	m.InvalidateCache()
	return true
}

// UndeleteVariableByName restores the line of varName that's marked for deletion.
func (m *Model) UndeleteVariableByName(varName string) bool {
	row := m.findVar(varName, func(l Line) bool { return l.PendingDelete })
	if row < 0 {
		return false
	}
	m.row = row
	return m.UndeleteCurrentVariable()
}

// DeleteVariableByName marks varName's line for deletion.
func (m *Model) DeleteVariableByName(varName string) bool {
	row := m.findVar(varName, func(l Line) bool { return !l.ReadOnly })
	if row < 0 {
		return false
	}
	m.row = row
	return m.DeleteCurrentVariable()
}

// CursorVisualCol returns the visual (screen) column of the cursor, including
// the line number gutter and prompt widths — mirrors the xOffset calculation
// used for the hardware cursor in GetInputCursor.
func (m *Model) CursorVisualCol() int {
	lineInfo := m.LineInfo()
	w := lipgloss.Width
	baseStyle := m.activeStyle().Base
	return lineInfo.CharOffset +
		w(m.promptView(0, -1)) +
		w(m.lineNumberView(0, false, -1)) +
		baseStyle.GetMarginLeft() +
		baseStyle.GetPaddingLeft() +
		baseStyle.GetBorderLeftSize()
}

// CursorVisualRow returns the visual (screen) row index of the cursor, accounting
// for wrapped lines above it.
func (m *Model) CursorVisualRow() int {
	curr := 0
	for l, lineRunes := range m.value {
		if l == m.row {
			return curr
		}
		curr += len(m.memoizedWrap(lineRunes, m.width))
	}
	return curr
}

// SetVariableValue puts newValue, quotes and all, in varName's line, and reports whether
// there's one that can be changed.
func (m *Model) SetVariableValue(varName, newValue string) bool {
	row := m.findVar(varName, func(l Line) bool { return !l.ReadOnly })
	if row < 0 {
		return false
	}
	m.pushUndoSnapshot()
	m.value[row] = []rune(string(m.value[row][:slices.Index(m.value[row], '=')+1]) + newValue)
	m.InvalidateCache()
	return true
}

// DeleteSelection deletes the active text selection (see deleteSelectionDS2
// for the read-only-line/lineMeta-sync policy), pushing its own undo
// snapshot. No-op if there's no selection -- callers that already have the
// text (e.g. the context menu's Cut action, which writes the clipboard
// itself) call this purely for the deletion side.
func (m *Model) DeleteSelection() {
	if !m.HasSelection() {
		return
	}
	m.pushUndoSnapshot()
	m.deleteSelectionDS2()
}

// findVar returns the row of name's first line that filter, if there's one, lets through,
// preferring one that isn't marked for deletion; -1 if there's none.
func (m *Model) findVar(name string, filter func(Line) bool) int {
	found := -1
	if name == "" {
		return found
	}
	for row, meta := range m.lineMeta {
		if !meta.IsVariable || m.rowVarName(row) != name || filter != nil && !filter(meta) {
			continue
		}
		if !meta.PendingDelete {
			return row
		}
		if found < 0 {
			found = row
		}
	}
	return found
}

// isKept reports whether a line isn't marked for deletion.
func isKept(l Line) bool { return !l.PendingDelete }

// GetVariableValue returns varName's value as written, quotes and all, or "" if it isn't
// there.
func (m *Model) GetVariableValue(varName string) string { return m.rowValue(m.findVar(varName, nil)) }

// GetVariableMeta returns what's known of varName's line, or false if it isn't there.
func (m *Model) GetVariableMeta(varName string) (Line, bool) {
	return m.LineMetaAt(m.findVar(varName, nil))
}

// GetVariableInitialValue returns the value varName's line had when loaded, or "" if it
// wasn't there.
func (m *Model) GetVariableInitialValue(varName string) string {
	for _, meta := range m.lineMeta {
		if name, value, ok := strings.Cut(meta.InitialLine, "="); ok && meta.IsVariable && strings.TrimSpace(name) == varName {
			return value
		}
	}
	return ""
}

// HasKeptVariable reports whether varName has a line that isn't staged for
// deletion.
func (m *Model) HasKeptVariable(varName string) bool { return m.findVar(varName, isKept) >= 0 }

// DeletedVariableValue returns the value of varName's line staged for
// deletion, and whether it has one.
func (m *Model) DeletedVariableValue(varName string) (string, bool) {
	row := m.findVar(varName, func(l Line) bool { return l.PendingDelete })
	return m.rowValue(row), row >= 0
}

// rowVarName returns the variable name on row, or "" when it has no "=".
func (m *Model) rowVarName(row int) string {
	if row < 0 || row >= len(m.value) {
		return ""
	}
	return lineVarName(m.value[row])
}

// lineVarName returns the variable name in a line, or "" when it has no "=".
func lineVarName(line []rune) string {
	return strings.TrimSpace(string(line[:max(slices.Index(line, '='), 0)]))
}

// rowValue returns what's after the "=" on row, or "" without one.
func (m *Model) rowValue(row int) string {
	if row < 0 || row >= len(m.value) {
		return ""
	}
	_, value, _ := strings.Cut(string(m.value[row]), "=")
	return value
}

// snapshot returns a deep copy of the current editor state.
func (m *Model) snapshot() undoSnapshot {
	valueCopy := make([][]rune, len(m.value))
	for i, line := range m.value {
		lc := make([]rune, len(line))
		copy(lc, line)
		valueCopy[i] = lc
	}
	metaCopy := make([]Line, len(m.lineMeta))
	copy(metaCopy, m.lineMeta)
	return undoSnapshot{value: valueCopy, lineMeta: metaCopy, row: m.row, col: m.col}
}

// restoreSnapshot applies a snapshot and refreshes caches.
func (m *Model) restoreSnapshot(s undoSnapshot) {
	m.value = s.value
	m.lineMeta = s.lineMeta
	m.ClearSelection()
	m.row = clamp(s.row, 0, max(0, len(s.value)-1))
	m.col = clamp(s.col, 0, len(m.value[m.row]))
	m.cache = memoization.NewMemoCache[line, [][]rune](m.cache.Capacity())
	m.InvalidateCache()
}

// pushUndoSnapshot saves a deep copy of the current editor state onto the undo stack.
// Any new edit clears the redo stack. The stack is capped at 100 entries.
func (m *Model) pushUndoSnapshot() {
	m.redoStack = nil // new edit invalidates redo history
	m.undoStack = append(m.undoStack, m.snapshot())
	const maxUndoDepth = 100
	if len(m.undoStack) > maxUndoDepth {
		m.undoStack = m.undoStack[1:]
	}
}

// Undo restores the most recent snapshot from the undo stack.
// The current state is pushed onto the redo stack so it can be redone.
// Returns true if a snapshot was available and restored.
func (m *Model) Undo() bool {
	if len(m.undoStack) == 0 {
		return false
	}
	m.redoStack = append(m.redoStack, m.snapshot())
	entry := m.undoStack[len(m.undoStack)-1]
	m.undoStack = m.undoStack[:len(m.undoStack)-1]
	m.restoreSnapshot(entry)
	return true
}

// Redo reapplies the most recently undone edit.
// Returns true if a redo snapshot was available and restored.
func (m *Model) Redo() bool {
	if len(m.redoStack) == 0 {
		return false
	}
	m.undoStack = append(m.undoStack, m.snapshot())
	entry := m.redoStack[len(m.redoStack)-1]
	m.redoStack = m.redoStack[:len(m.redoStack)-1]
	m.restoreSnapshot(entry)
	return true
}

// ClearUndo discards all undo and redo history. Call this after a full content
// reload (e.g. refresh) to prevent undoing across the reload boundary.
func (m *Model) ClearUndo() {
	m.undoStack = nil
	m.redoStack = nil
}

// scrollbarThumbStart returns the thumb's first track row (0-based), rounded to
// nearest as displayengine.ComputeScrollbarInfo draws it, so a click lands on the
// thumb where it's drawn.
func scrollbarThumbStart(trackH, thumbH, offset, maxOff int) int {
	if maxOff <= 0 {
		return 0
	}
	return min(((trackH-thumbH)*offset+maxOff/2)/maxOff, trackH-thumbH)
}

// fromBase returns screen coordinates within the base style's frame.
func (m *Model) fromBase(x, y int) (int, int) {
	base := m.activeStyle().Base
	return x - base.GetMarginLeft() - base.GetPaddingLeft() - base.GetBorderLeftSize(),
		y - base.GetMarginTop() - base.GetPaddingTop() - base.GetBorderTopSize()
}

// gutterWidth returns the columns before the text: the prompt and the line number.
func (m *Model) gutterWidth() int {
	return lipgloss.Width(m.promptView(0, -1)) + lipgloss.Width(m.lineNumberView(0, false, -1))
}

func (m *Model) handleMouseClick(msg tea.MouseClickMsg) {
	x, y := m.fromBase(msg.X, msg.Y)
	m.ClearSelection()

	gutter := m.gutterWidth()
	if m.totalDisplayLines() > m.height && x >= m.width+gutter {
		m.clickScrollbar(y)
		return
	}
	row := m.VisualRowToLogical(y + m.viewport.YOffset())
	if row < 0 {
		return
	}
	if x < gutter {
		if m.canMove(row) {
			m.isDragging, m.dragMoved = true, false
			m.row = row
			m.CursorStart()
		}
		return
	}

	pos := m.PositionAt(x, y)
	m.moveCursorTo(pos)
	line := m.value[pos.Row]
	selectCols := func(start, end int) {
		m.selectFrom(Position{Row: pos.Row, Col: start}, Position{Row: pos.Row, Col: end})
	}
	switch m.clicks.Track(pos) {
	case 1:
		// Where a drag may start selecting.
		selectCols(pos.Col, pos.Col)
		m.selecting = true
	case 2:
		if start, end := selection.WordBoundsAt(line, pos.Col, '='); start < end {
			selectCols(start, end)
		}
	case 3:
		// The value, or the name as the second click selected it.
		if eq := slices.Index(line, '='); eq >= 0 && pos.Col > eq {
			selectCols(eq+1, len(line))
		} else if start, end := selection.WordBoundsAt(line, pos.Col, '='); start < end {
			selectCols(start, end)
		}
	default:
		selectCols(0, len(line))
	}
}

// scrollTrack returns the scrollbar's track: the rows above it, taken by an arrow, its
// height, the thumb's height and how far the view can scroll.
func (m *Model) scrollTrack() (top, height, thumb, maxOff int) {
	height = m.height
	if height >= 2 {
		top, height = 1, height-2
	}
	total := m.totalDisplayLines()
	return top, height, max(1, height*m.height/max(total, 1)), max(total-m.height, 0)
}

// clickScrollbar scrolls to what's clicked on row y of the scrollbar, or starts dragging
// its thumb.
func (m *Model) clickScrollbar(y int) {
	top, height, thumb, maxOff := m.scrollTrack()
	start := scrollbarThumbStart(height, thumb, m.viewport.YOffset(), maxOff)
	at := y - top
	switch {
	case at < 0:
		m.viewport.ScrollUp(1)
	case at >= height:
		m.viewport.ScrollDown(1)
	case at >= start && at < start+thumb:
		m.isScrollbarDragging = true
		m.sbDragMouseOffsetY = at - start
		return
	case height > 1:
		m.viewport.SetYOffset(clamp(at*maxOff/(height-1), 0, maxOff))
	}
	m.scrolled()
}

// scrolled keeps the view where the scrollbar has put it.
func (m *Model) scrolled() {
	m.constrainCursorToView()
	m.sbScrolled = true
	m.InvalidateCache()
}

func (m *Model) handleMouseMotion(msg tea.MouseMotionMsg) {
	x, y := m.fromBase(msg.X, msg.Y)
	switch {
	case m.isScrollbarDragging:
		top, height, thumb, maxOff := m.scrollTrack()
		travel := max(height-thumb, 1)
		at := clamp(y-top-m.sbDragMouseOffsetY, 0, travel)
		// Round to nearest, the inverse of scrollbarThumbStart.
		m.viewport.SetYOffset(clamp((at*maxOff+travel/2)/travel, 0, maxOff))
		m.scrolled()

	case m.selecting:
		m.ExtendSelection(x, y)

	case m.isDragging:
		target := m.VisualRowToLogical(y + m.viewport.YOffset())
		for target >= 0 && m.row != target {
			next := m.row + 1
			if target < m.row {
				next = m.row - 1
			}
			if !m.canMove(next) {
				break
			}
			if !m.dragMoved {
				m.pushUndoSnapshot()
				m.dragMoved = true
			}
			m.swapWith(next)
		}
	}
}

func (m *Model) handleMouseRelease(_ tea.MouseReleaseMsg) {
	m.isDragging = false
	m.isScrollbarDragging = false
	m.EndSelection() // the selection stays
}

// IsDragging returns true if the user is currently dragging a line, scrollbar, or text selection.
func (m Model) IsDragging() bool {
	return m.isDragging || m.isScrollbarDragging || m.selecting
}

// invalidateDiffCache forgets the diff of a single row.
func (m *Model) invalidateDiffCache(row int) { delete(m.diffCache, row) }

func (m *Model) getDiffMask(row int) []bool {
	if m.diffCache == nil {
		m.diffCache = make(map[int][]bool)
	}
	if mask, ok := m.diffCache[row]; ok {
		return mask
	}

	if row >= len(m.lineMeta) || row >= len(m.value) {
		return nil
	}
	meta := m.lineMeta[row]
	if meta.DefaultValue == "" {
		return nil
	}

	lineRunes := m.value[row]
	if meta.EditableStartCol >= len(lineRunes) {
		return nil
	}

	valuePartRunes := lineRunes[meta.EditableStartCol:]
	// Filter out trailing newlines for diff purposes
	for len(valuePartRunes) > 0 && (valuePartRunes[len(valuePartRunes)-1] == '\n' || valuePartRunes[len(valuePartRunes)-1] == '\r') {
		valuePartRunes = valuePartRunes[:len(valuePartRunes)-1]
	}

	valuePart := string(valuePartRunes)
	defValue := meta.DefaultValue

	diffs := m.dmp.DiffMain(defValue, valuePart, false)

	mask := make([]bool, len(valuePartRunes))
	cursor := 0
	for _, d := range diffs {
		switch d.Type {
		case diffmatchpatch.DiffEqual:
			cursor += len([]rune(d.Text))
		case diffmatchpatch.DiffInsert:
			runes := []rune(d.Text)
			for i := 0; i < len(runes); i++ {
				if cursor+i < len(mask) {
					mask[cursor+i] = true
				}
			}
			cursor += len(runes)
		case diffmatchpatch.DiffDelete:
			// Deletions don't occupy space in the buffer
		}
	}
	m.diffCache[row] = mask
	return mask
}

// renderRunes formats runes with partial highlighting.
func (m *Model) renderRunes(runes []rune, l int, startIdx int, baseStyle lipgloss.Style) string {
	// Strip trailing newline so it is never included in a styled Render call —
	// styled newlines appear as a trailing colored/reversed block in the terminal.
	for len(runes) > 0 && (runes[len(runes)-1] == '\n' || runes[len(runes)-1] == '\r') {
		runes = runes[:len(runes)-1]
	}
	// wrap() (textarea.go) appends one synthetic trailing space to the last
	// wrapped row of every logical line, for cursor-navigation bookkeeping --
	// not real buffer content. The content-specific styles below apply as a
	// single Render call over the whole slice, so that space would otherwise
	// inherit whatever style the real text gets. Split it off and always
	// render it with the plain baseStyle.
	var synthetic []rune
	if l < len(m.value) {
		if syntheticFrom := len(m.value[l]) - startIdx; syntheticFrom >= 0 && syntheticFrom < len(runes) {
			synthetic = runes[syntheticFrom:]
			runes = runes[:syntheticFrom]
		}
	}
	renderTail := func(styled string) string {
		if len(synthetic) == 0 {
			return styled
		}
		return styled + baseStyle.Render(string(synthetic))
	}
	if l >= len(m.lineMeta) {
		return renderTail(baseStyle.Render(string(runes)))
	}
	meta := &m.lineMeta[l]
	if meta.PendingDelete {
		return renderTail(m.activeStyle().PendingDeleteText.Inherit(baseStyle).Render(string(runes)))
	}
	if meta.ReadOnly {
		if meta.IsComment {
			return renderTail(m.activeStyle().CommentText.Inherit(baseStyle).Render(string(runes)))
		}
		return renderTail(m.activeStyle().ReadOnlyText.Inherit(baseStyle).Render(string(runes)))
	}
	if !meta.IsVariable && !meta.IsUserDefined {
		return renderTail(baseStyle.Render(string(runes)))
	}

	// Determine if the current variable name is valid
	keyIsValid := true
	keyIsDuplicate := false
	eqIdx := slices.Index(m.value[l], '=')
	if m.ValidateFunc != nil && m.ValidationType != "" {
		key := lineVarName(m.value[l])
		if eqIdx < 0 {
			key = strings.TrimSpace(string(m.value[l]))
		}
		if len(m.value[l]) > 0 && eqIdx != 0 {
			keyIsValid = m.ValidVarName(key)
		}
		keyIsDuplicate = eqIdx > 0 && m.duplicateKeys[key] > 1
	}

	var b strings.Builder
	styles := m.activeStyle()
	modStyle := styles.ModifiedText.Inherit(baseStyle)
	invalidStyle := styles.InvalidText.Inherit(baseStyle)
	duplicateStyle := styles.DuplicateText.Inherit(baseStyle)
	builtinKeyStyle := styles.BuiltinText.Inherit(baseStyle).Inline(true)

	// Selection bounds for this logical line, computed once rather than
	// per-rune. selRowFrom/selRowTo are only meaningful when selOnLine.
	selStart, selEnd, selOK := m.Selection()
	selOnLine := selOK && l >= selStart.Row && l <= selEnd.Row
	selRowFrom, selRowTo := 0, len(m.value[l])
	if selOnLine {
		if l == selStart.Row {
			selRowFrom = selStart.Col
		}
		if l == selEnd.Row {
			selRowTo = selEnd.Col
		}
	}

	for i, r := range runes {
		fullIdx := startIdx + i

		// Selection highlight takes priority over other styles.
		if selOnLine && fullIdx >= selRowFrom && fullIdx < selRowTo {
			b.WriteString(m.activeStyle().SelectionText.Inherit(baseStyle).Render(string(r)))
			continue
		}

		// Key part highlighting
		if (eqIdx >= 0 && fullIdx < meta.EditableStartCol-1) || (eqIdx == -1 && (meta.IsVariable || meta.IsUserDefined)) {
			if !keyIsValid {
				b.WriteString(invalidStyle.Render(string(r)))
				continue
			}
			if keyIsDuplicate {
				b.WriteString(duplicateStyle.Render(string(r)))
				continue
			}
			if meta.IsUserDefined {
				b.WriteString(modStyle.Render(string(r)))
			} else {
				b.WriteString(builtinKeyStyle.Render(string(r)))
			}
			continue
		}

		// '=' or following content
		if fullIdx < meta.EditableStartCol {
			b.WriteString(baseStyle.Render(string(r)))
		} else {
			valIdx := fullIdx - meta.EditableStartCol
			mask := m.getDiffMask(l)

			isModifiedChar := false
			if mask != nil && valIdx >= 0 && valIdx < len(mask) {
				isModifiedChar = mask[valIdx]
			}

			// Note: We don't use meta.DefaultValue == "" || meta.IsUserDefined || meta.IsNewLine logic here
			// because localized diffing only applies when we have a default value to compare against.
			// Variable headers/key/equals are handled above or in caller.
			if r == '\n' || r == '\r' || !isModifiedChar {
				b.WriteString(baseStyle.Render(string(r)))
			} else {
				b.WriteString(modStyle.Render(string(r)))
			}
		}
	}
	return renderTail(b.String())
}

// isReadOnlyRow returns true if the current row shouldn't be edited at all
func (m *Model) isReadOnlyRow() bool {
	if m.row >= len(m.lineMeta) {
		return false
	}
	return m.lineMeta[m.row].ReadOnly
}

// isEditableAtCursor returns true if the cursor is at or after EditableStartCol
func (m *Model) isEditableAtCursor() bool {
	if m.row >= len(m.lineMeta) {
		return true
	}
	if m.lineMeta[m.row].ReadOnly {
		return false
	}
	if m.lineMeta[m.row].IsUserDefined {
		return true
	}
	return m.col >= m.lineMeta[m.row].EditableStartCol
}

// isBackspaceEditable returns true if a backward deletion is allowed
func (m *Model) isBackspaceEditable() bool {
	if m.row >= len(m.lineMeta) {
		return true
	}
	if m.lineMeta[m.row].ReadOnly {
		return false
	}
	if m.col == 0 {
		// Never join lines on Backspace — use Delete at end of the previous line instead.
		return false
	}
	if m.lineMeta[m.row].IsUserDefined {
		return true
	}
	return m.col > m.lineMeta[m.row].EditableStartCol
}

// ValidVarName reports whether key is a valid variable name for this
// editor's file (see ValidateFunc and ValidationType), true when nothing
// validates. In an app's own file (.env.app.*) names are bare, so the app
// is prepended (APP:KEY) before checking.
func (m *Model) ValidVarName(key string) bool {
	if m.ValidateFunc == nil {
		return true
	}
	vType := m.ValidationType
	if vType == "APPNAME" {
		vType = m.ValidationAppName
	}
	vKey := key
	if !m.ValidationIsGlobal && vType != "" && vType != "_GLOBAL_" && vType != "_BARE_" {
		if strings.HasSuffix(vType, ":") {
			vKey = vType + key
		} else {
			vKey = vType + ":" + key
		}
	}
	return m.ValidateFunc(vKey, vType)
}

// HasValidationErrors returns true if any variable name in the editor is invalid
// or if any user-defined line has content but no '=' separator.
func (m *Model) HasValidationErrors() bool {
	if m.ValidateFunc == nil || m.ValidationType == "" {
		return false
	}

	for i, lineRunes := range m.value {
		if i >= len(m.lineMeta) {
			continue
		}
		meta := &m.lineMeta[i]

		// Skip comments and truly read-only lines
		if meta.ReadOnly || meta.IsComment {
			continue
		}

		// Check for the pre-calculated IsInvalid flag derived from reclassifyCurrentLine
		if meta.IsInvalid {
			return true
		}

		// Check for "incomplete" lines: user-defined content that is NOT yet a variable (no '=')
		if meta.IsUserDefined && len(lineRunes) > 0 && !meta.IsVariable {
			return true
		}

		if name := lineVarName(lineRunes); meta.IsVariable && name != "" && !m.ValidVarName(name) {
			return true
		}
	}
	return false
}

// InvalidateCache forgets every row's diff.
func (m *Model) InvalidateCache() { m.diffCache = make(map[int][]bool) }

// SetLineCharacters sets whether the textarea should use stylized line-art
// characters for its scrollbar.
func (m *Model) SetLineCharacters(v bool) { m.LineCharacters = v }

// constrainCursorToView moves the cursor so it is within the visible viewport.
// It is used during free scrolling to prevent snap-back.
func (m *Model) constrainCursorToView() {
	minimum := m.viewport.YOffset()
	maximum := minimum + m.viewport.Height() - 1
	if row := m.cursorLineNumber(); row < minimum {
		m.setCursorLineRelative(minimum - row)
	} else if row > maximum {
		m.setCursorLineRelative(maximum - row)
	}
}

// totalDisplayLines returns the total number of lines including soft wraps.
func (m Model) totalDisplayLines() int {
	lines := 0
	for i := range m.value {
		lines += len(m.memoizedWrap(m.value[i], m.width))
	}
	return lines
}

// gutterStyleFor returns the lipgloss style that should be used for the gutter
// of the given data line, and whether the line has a non-default marker.
// Used by both promptView (renders the marker char) and promptContinuationView
// (renders a blank space in the same style).
func (m Model) gutterStyleFor(dataLine int) (style lipgloss.Style, hasMarker bool) {
	if dataLine < 0 || dataLine >= len(m.lineMeta) {
		return m.activeStyle().computedPrompt(), false
	}
	styles := m.activeStyle()
	meta := m.lineMeta[dataLine]
	if meta.PendingDelete {
		return styles.GutterDeleted, true
	}
	if meta.IsInvalid {
		return styles.GutterInvalid, true
	}
	if meta.IsVariable {
		lineContent := string(m.value[dataLine])
		if meta.IsNewLine || meta.InitialLine == "" {
			return styles.GutterAdded, true
		}
		if !meta.ReadOnly && meta.InitialLine != "" &&
			(lineContent != meta.InitialLine || m.isDirectlyMoved(dataLine)) {
			return styles.GutterModified, true
		}
	}
	return m.activeStyle().computedPrompt(), false
}

// promptContinuationView renders a blank gutter cell for soft-wrapped continuation
// rows, styled to match the marker style of the logical line's first row.
func (m Model) promptContinuationView(dataLine int) string {
	style, _ := m.gutterStyleFor(dataLine)
	return style.Render(" ")
}

// reclassifyCurrentLine updates IsVariable, EditableStartCol, and IsUserDefined
// for the current row as the user types. Keeps rendering and key-lock correct
// without a full ReclassifyEnv pass.
func (m *Model) reclassifyCurrentLine() {
	if m.row >= len(m.lineMeta) || m.row >= len(m.value) {
		return
	}
	meta := &m.lineMeta[m.row]
	// Skip pre-existing built-in variables — their key is locked.
	if meta.IsVariable && !meta.IsUserDefined && !meta.IsNewLine {
		return
	}
	line := m.value[m.row]
	eqIdx := slices.Index(line, '=')
	if eqIdx >= 0 {
		meta.IsVariable = true
		meta.EditableStartCol = eqIdx + 1
		meta.IsUserDefined = true
		if meta.InitialLine == "" {
			meta.IsNewLine = true
		}

		key := strings.TrimSpace(string(line[:eqIdx]))
		if m.ValidateFunc != nil {
			meta.IsInvalid = !m.ValidVarName(key)
		}

		// Resolve default for this user-defined key so value diffs work normally.
		if m.defaultFunc != nil && meta.DefaultValue == "" {
			if key != "" {
				meta.DefaultValue = strings.TrimSpace(m.defaultFunc(key))
				if meta.DefaultValue != "" {
					delete(m.diffCache, m.row)
				}
			}
		}
	} else {
		meta.IsVariable = false
		meta.EditableStartCol = 0

		if len(line) > 0 {
			meta.IsUserDefined = true
			if m.ValidateFunc != nil {
				// Incomplete lines (no '=') are always considered invalid for the gutter marker and saving
				meta.IsInvalid = true
			}
		} else {
			meta.IsUserDefined = false
			meta.IsInvalid = false
		}
	}
}

// syncLineMetaAfterMultilinePaste gives the numExtraLines lines that a paste added after
// startRow their metadata, and works out what each pasted line is.
func (m *Model) syncLineMetaAfterMultilinePaste(startRow, numExtraLines int) {
	if startRow+1 <= len(m.lineMeta) {
		fresh := make([]Line, numExtraLines)
		for i := range fresh {
			fresh[i] = Line{IsNewLine: true}
		}
		m.lineMeta = slices.Insert(m.lineMeta, startRow+1, fresh...)
	}

	savedRow := m.row
	for row := startRow; row <= startRow+numExtraLines && row < len(m.value); row++ {
		m.row = row
		m.reclassifyCurrentLine()
	}
	m.row = savedRow
}

// deleteSelectionDS2 deletes the selection. Callers save the undo step. Of several lines,
// which are always whole, the locked ones stay.
func (m *Model) deleteSelectionDS2() {
	start, end, ok := m.Selection()
	if !ok {
		return
	}
	m.diffCache = make(map[int][]bool)

	if start.Row == end.Row {
		if start.Row < len(m.lineMeta) && m.lineMeta[start.Row].ReadOnly {
			m.ClearSelection()
			return
		}
		line := m.value[start.Row]
		s := clamp(start.Col, 0, len(line))
		e := clamp(end.Col, 0, len(line))
		if meta := m.lineMeta[start.Row]; meta.IsVariable && !meta.IsUserDefined && !meta.IsNewLine {
			// The name of a variable that the app has can't be changed.
			s = max(s, min(meta.EditableStartCol, len(line)))
			e = max(s, e)
		}
		m.value[start.Row] = append(line[:s:s], line[e:]...)
		m.row = start.Row
		m.SetCursorColumn(s)
		m.reclassifyCurrentLine()
		m.ClearSelection()
		return
	}

	newValue := make([][]rune, 0, len(m.value))
	newMeta := make([]Line, 0, len(m.lineMeta))
	newValue = append(newValue, m.value[:start.Row]...)
	newMeta = append(newMeta, m.lineMeta[:start.Row]...)
	for row := start.Row; row <= end.Row; row++ {
		if row < len(m.lineMeta) && m.lineMeta[row].ReadOnly {
			newValue = append(newValue, m.value[row])
			newMeta = append(newMeta, m.lineMeta[row])
		}
	}
	newValue = append(newValue, m.value[end.Row+1:]...)
	newMeta = append(newMeta, m.lineMeta[end.Row+1:]...)
	m.value = newValue
	m.lineMeta = newMeta

	m.row = clamp(start.Row, 0, max(0, len(m.value)-1))
	m.SetCursorColumn(0)
	m.InvalidateCache()
	m.ClearSelection()
}

// replaceSelectionForInsert deletes the selection to make room for typed or pasted text.
// In place of several lines it leaves an empty one for that, so it doesn't end up in a
// line that stayed.
func (m *Model) replaceSelectionForInsert() {
	start, end, ok := m.Selection()
	if !ok {
		return
	}
	multiLine := start.Row != end.Row
	m.deleteSelectionDS2()
	if multiLine {
		m.insertVariableAt(m.row, "", "")
	}
}

// paste puts text in at the cursor, in place of the selection.
func (m *Model) paste(text string) {
	if text == "" || !m.isEditableAtCursor() {
		return
	}
	m.pushUndoSnapshot()
	m.replaceSelectionForInsert()
	m.insertRunes([]rune(text), true)
	m.reclassifyCurrentLine()
}

// splitLine splits the line at row at col, creating a new line below.
func (m *Model) splitLine(row, col int) {
	m.diffCache = make(map[int][]bool)
	// To perform a split, take the current line and keep the content before
	// the cursor, take the content after the cursor and make it the content of
	// the line underneath, and shift the remaining lines down by one
	head, tailSrc := m.value[row][:col], m.value[row][col:]
	tail := make([]rune, len(tailSrc))
	copy(tail, tailSrc)

	m.value = append(m.value[:row+1], m.value[row:]...)

	m.value[row] = head
	m.value[row+1] = tail

	fresh := Line{IsUserDefined: m.lineMeta[row].IsUserDefined, IsNewLine: true}
	m.lineMeta = slices.Insert(m.lineMeta, row+1, fresh)
	m.reclassifyCurrentLine()

	m.col = 0
	m.row++
	m.reclassifyCurrentLine()
}

// computedLineNumberFocused, computedLineNumberModified,
// computedLineNumberModifiedFocused, and computedLineNumberBrackets are
// DS2's line-number gutter styles, following the same computed-style
// pattern as the original StyleState methods in textarea.go.
func (s StyleState) computedLineNumberFocused() lipgloss.Style {
	return s.LineNumberFocused.
		Inherit(s.CursorLine).
		Inherit(s.Base).
		Inline(true)
}

func (s StyleState) computedLineNumberModified() lipgloss.Style {
	return s.LineNumberModified.Inherit(s.Base).Inline(true)
}

func (s StyleState) computedLineNumberModifiedFocused() lipgloss.Style {
	return s.LineNumberModifiedFocused.
		Inherit(s.CursorLine).
		Inherit(s.Base).
		Inline(true)
}

func (s StyleState) computedLineNumberBrackets() lipgloss.Style {
	return s.LineNumberBrackets.Inherit(s.Base).Inline(true)
}

// TotalDisplayLines returns the total rendered rows including soft wraps --
// the same figure the scrollbar is sized against. Compare this to Height(),
// not LineCount, when deciding whether to show a scroll-percent indicator.
func (m Model) TotalDisplayLines() int {
	return m.totalDisplayLines()
}

// LineMetaAt returns the metadata for any row by absolute index.
// Unlike CurrentLineMeta, this does not require the cursor to be on that row.
// Returns (Line{}, false) if row is out of range.
func (m *Model) LineMetaAt(row int) (Line, bool) {
	if row >= 0 && row < len(m.lineMeta) {
		return m.lineMeta[row], true
	}
	return Line{}, false
}

// YOffset returns the viewport's current vertical scroll offset (first visible line index).
func (m *Model) YOffset() int {
	return m.viewport.YOffset()
}

// VisualRowToLogical converts a visual (screen) row index to the corresponding
// logical line index, accounting for wrapped lines. Returns -1 if out of range.
func (m *Model) VisualRowToLogical(visualRow int) int {
	curr := 0
	for l, lineRunes := range m.value {
		wrapped := m.memoizedWrap(lineRunes, m.width)
		n := len(wrapped)
		if visualRow >= curr && visualRow < curr+n {
			return l
		}
		curr += n
	}
	return -1
}

// SetCursorRowStyles draws the cursor's line -- every row it wraps to --
// in styles instead of the focused ones, e.g. to mark the line being
// edited; nil draws it like the others.
func (m *Model) SetCursorRowStyles(styles *StyleState) {
	m.cursorRowStyles = styles
}

// minRemapContrast is the least contrast ratio (see colorutil.Contrast) a
// remapped style's text keeps with its background; white on white is 1.
const minRemapContrast = 2.0

// readableForeground returns fg, or when it hardly contrasts with bg,
// preferred if that contrasts, else black or white, whichever does more.
// fg is kept when either color is the terminal's default, which can't be
// measured.
func readableForeground(fg, bg, preferred color.Color) color.Color {
	if c, ok := colorutil.Contrast(fg, bg); !ok || c >= minRemapContrast {
		return fg
	}
	if c, ok := colorutil.Contrast(preferred, bg); ok && c >= minRemapContrast {
		return preferred
	}
	black, white := lipgloss.Color("#000000"), lipgloss.Color("#ffffff")
	onBlack, _ := colorutil.Contrast(black, bg)
	onWhite, _ := colorutil.Contrast(white, bg)
	if onBlack >= onWhite {
		return black
	}
	return white
}

// RemapStyles returns s with every text style's colors moved from one
// scheme to another: fromFg/fromBg (e.g. the dialog's) become toFg/toBg,
// either way round, and an unset color becomes toFg or toBg; any other
// color is kept, on toBg when it has no background of its own. Text left
// hard to read on its new background takes toFg, or black or white.
func RemapStyles(s StyleState, fromFg, fromBg, toFg, toBg color.Color) StyleState {
	remap := func(st lipgloss.Style) lipgloss.Style {
		fg, bg := st.GetForeground(), st.GetBackground()
		switch {
		case isNoColor(fg) || sameColor(fg, fromFg):
			st = st.Foreground(toFg)
		case sameColor(fg, fromBg):
			st = st.Foreground(toBg)
		}
		switch {
		case isNoColor(bg) || sameColor(bg, fromBg):
			st = st.Background(toBg)
		case sameColor(bg, fromFg):
			st = st.Background(toFg)
		}
		return st.Foreground(readableForeground(st.GetForeground(), st.GetBackground(), toFg))
	}
	for _, st := range []*lipgloss.Style{&s.Base, &s.Text, &s.CursorLine, &s.ModifiedText, &s.ReadOnlyText,
		&s.CommentText, &s.InvalidText, &s.DuplicateText, &s.BuiltinText, &s.PendingDeleteText} {
		*st = remap(*st)
	}
	return s
}

func isNoColor(c color.Color) bool {
	_, ok := c.(lipgloss.NoColor)
	return c == nil || ok
}

func sameColor(a, b color.Color) bool {
	if isNoColor(a) || isNoColor(b) {
		return false
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

// SetLineSpinner shows the spinner frame left/right in line's bracket slots
// in place of its brackets; "" for left shows none.
func (m *Model) SetLineSpinner(line int, left, right string) {
	m.spinLine, m.spinLeft, m.spinRight = line, left, right
}
