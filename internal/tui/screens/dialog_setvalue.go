package screens

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/tui/components/sinput"
)

type setValueFocus int

const (
	setValueFocusInput setValueFocus = iota
	setValueFocusList
	setValueFocusSave
	setValueFocusCancel
	setValueFocusExit
)

// setValueDialogModel is the "Set Value" dialog (F2) that mimics bash menu_value_prompt.sh.
// It shows a FormatMenuHeading block (with live current-value update), a text input
// pre-filled with the current value, and a scrollable list of preset options.
type setValueDialogModel struct {
	width   int
	height  int
	focused bool

	displayengine.TitleBarFocus
	buttons *displayengine.ButtonRow

	varName     string
	appName     string
	appDesc     string
	filePath    string // shown in heading; empty = omit
	origVal     string // original value at open time (shown in heading)
	varHelp     string
	docMarkdown string
	docAppName  string

	// input is the value field, owned by inputSection (an input section
	// like every other text box; see NewSinputSection), which draws it.
	input        *sinput.Model
	inputSection *displayengine.MenuModel
	inputRelY    int // row of input text within dialog (for hardware cursor)
	sbAbsTopY    int // absolute screen Y of scrollbar top (up arrow); set in GetHitRegions
	sbDrag       displayengine.ScrollbarDragState
	lastSbInfo   displayengine.ScrollbarInfo
	opts         []appenv.VarOption
	cursor       int
	offset       int
	maxVis       int

	focus    setValueFocus
	onSave   func(string) tea.Cmd // non-nil in standalone mode: write value directly
	onCancel tea.Cmd              // non-nil in standalone mode: quit instead of CloseDialogMsg{}

	// exitAction is Exit's confirmation: the editor's, which mentions unsaved
	// changes. Nil: the standard one. Exit always asks.
	exitAction func() tea.Cmd

	// restores marks a variable whose line is staged for deletion: Done
	// brings it back even with the value unchanged (see ApplyVarValueMsg).
	restores bool
}

// newSetValueDialog constructs the Set Value dialog.
// onSave and onCancel are nil in normal (tabbed editor) mode.
// In standalone CLI mode, onSave writes the value to the env file and quits;
// onCancel is tea.Quit so Cancel/Esc exits the TUI instead of returning to a parent screen.
func newSetValueDialog(
	varName, appName, appDesc, filePath, origVal string,
	opts []appenv.VarOption,
	helpText, docMarkdown, docAppName string,
	onSave func(string) tea.Cmd,
	onCancel tea.Cmd,
) *setValueDialogModel {
	section, inp := displayengine.NewSinputSection(setValueInputID, "Current Value", origVal)
	section.SetInsOvrLabel(true)
	inp.CharLimit = 512

	m := &setValueDialogModel{
		varName:      varName,
		appName:      appName,
		appDesc:      appDesc,
		filePath:     filePath,
		origVal:      origVal,
		varHelp:      helpText,
		docMarkdown:  docMarkdown,
		docAppName:   docAppName,
		input:        inp,
		inputSection: section,
		opts:         opts,
		focus:        setValueFocusInput,
		maxVis:       8,
		onSave:       onSave,
		onCancel:     onCancel,
	}
	section.SetInputHelp(&displayengine.HelpContext{
		ScreenName:  m.setValueTitle(),
		PageTitle:   "Editing",
		PageText:    "Type to enter a custom value for " + varName + ".",
		ItemText:    "Press Enter to save or Esc to cancel.",
		DocMarkdown: docMarkdown,
		DocAppName:  docAppName,
	})
	m.buttons = displayengine.NewButtonRow([]displayengine.ButtonDef{
		{Label: "Done", ZoneID: "Save", Disabled: func() bool { return m.doneDisabled() }},
		{Label: "Cancel", ZoneID: "Cancel"},
		{Label: "Exit", ZoneID: "Exit"},
	})
	return m
}

// setValueTitle returns the dialog title, prefixing with the app nicename for app-specific files.
func (m *setValueDialogModel) setValueTitle() string {
	if m.appName != "" && strings.Contains(m.filePath, ".env.app.") {
		return "Set Value: " + m.appName + ":" + m.varName
	}
	return "Set Value: " + m.varName
}

// Title implements tui.ScreenModel for standalone use.
func (m *setValueDialogModel) Title() string { return m.setValueTitle() }

// MenuName implements tui.ScreenModel; the standalone var editor has no menu alias.
func (m *setValueDialogModel) MenuName() string { return "" }

// HasDialog implements tui.ScreenModel.
func (m *setValueDialogModel) HasDialog() bool { return false }

func (m *setValueDialogModel) IsDestructive() bool {
	return true
}

func (m *setValueDialogModel) Init() tea.Cmd {
	return sinput.Blink
}

func (m *setValueDialogModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if tickCmd, ok := m.buttons.Update(msg); ok {
		return m, tickCmd
	}

	if m.HandleWidgetClearPress(msg) {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.recalc()
		return m, nil

	case tea.KeyPressMsg:
		if handled, cmd := m.HandleTitleBarKey(msg, nil); handled {
			m.focus = setValueFocusCancel
			return m, tea.Batch(cmd, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm()))
		}
		switch {
		case key.Matches(msg, displayengine.Keys.Esc):
			m.focus = setValueFocusCancel
			return m, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm())
		case key.Matches(msg, displayengine.Keys.ForceQuit):
			return m, m.cancelOrConfirm()

		case m.focus == setValueFocusInput && displayengine.IsTypedText(msg):
			// "." and "," are typed, not focus shortcuts, in the input.
			return m, m.updateInput(msg)

		case key.Matches(msg, displayengine.Keys.Tab), key.Matches(msg, displayengine.Keys.CycleTab):
			m.cycleFocus(+1)
			return m, nil

		case key.Matches(msg, displayengine.Keys.ShiftTab), key.Matches(msg, displayengine.Keys.CycleShiftTab):
			m.cycleFocus(-1)
			return m, nil

		case key.Matches(msg, displayengine.Keys.Up):
			if m.focus == setValueFocusList {
				m.moveCursor(-1)
			}
			return m, nil

		case key.Matches(msg, displayengine.Keys.Down):
			if m.focus == setValueFocusList {
				m.moveCursor(+1)
			}
			return m, nil

		case key.Matches(msg, displayengine.Keys.Left) && m.focus != setValueFocusInput:
			switch m.focus {
			case setValueFocusSave:
				m.focus = setValueFocusExit
			case setValueFocusCancel:
				m.focus = setValueFocusSave
				if m.doneDisabled() {
					m.focus = setValueFocusExit
				}
			case setValueFocusExit:
				m.focus = setValueFocusCancel
			default: // list — jump to last button
				m.focus = setValueFocusExit
			}
			return m, nil

		case key.Matches(msg, displayengine.Keys.Right) && m.focus != setValueFocusInput:
			switch m.focus {
			case setValueFocusSave:
				m.focus = setValueFocusCancel
			case setValueFocusCancel:
				m.focus = setValueFocusExit
			case setValueFocusExit:
				m.focus = setValueFocusSave
			default: // list — jump to first button
				m.focus = setValueFocusSave
			}
			if m.focus == setValueFocusSave && m.doneDisabled() {
				m.focus = setValueFocusCancel
			}
			return m, nil

		case key.Matches(msg, displayengine.Keys.Enter):
			switch m.focus {
			case setValueFocusInput:
				if m.doneDisabled() {
					return m, nil
				}
				m.focus = setValueFocusSave
				return m, m.buttons.SetProcessing("Save", m.submit())
			case setValueFocusList:
				return m, nil
			case setValueFocusSave:
				return m, m.buttons.SetProcessing("Save", m.submit())
			case setValueFocusCancel:
				return m, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm())
			case setValueFocusExit:
				return m, m.buttons.SetProcessing("Exit", m.confirmExit())
			}

		case msg.String() == "space" && m.focus == setValueFocusList:
			// Space: copy preset to input but stay on list for more browsing
			m.selectOpt(m.cursor)
			return m, nil
		}

	case displayengine.DragDoneMsg:
		if m.sbDrag.Dragging && msg.ID == "setvalue_preset_box" {
			m.sbDrag.DragPending = false
			// Catch up to any position skipped while the render was in-flight.
			if m.sbDrag.PendingDragY != m.sbDrag.LastDragY {
				lastY := m.sbDrag.PendingDragY
				if m.applySbDrag(lastY) {
					m.sbDrag.LastDragY = lastY
					m.sbDrag.DragPending = true
					return m, displayengine.DragDoneCmd("setvalue_preset_box")
				}
				m.sbDrag.LastDragY = lastY
			}
		}
		return m, nil

	case tea.MouseWheelMsg:
		// Fallback: raw wheel (e.g. keyboard-generated) scrolls the presets list.
		switch msg.Button {
		case tea.MouseWheelDown:
			m.moveCursor(+1)
		case tea.MouseWheelUp:
			m.moveCursor(-1)
		}
		return m, nil

	case displayengine.LayerWheelMsg:
		// Semantic wheel from model_mouse.go IDListPanel path — scroll without focus snap.
		switch msg.Button {
		case tea.MouseWheelDown:
			m.moveCursor(+1)
		case tea.MouseWheelUp:
			m.moveCursor(-1)
		}
		return m, nil

	case tea.MouseMotionMsg:
		// Applied unconditionally on every event -- the render itself (not
		// this state update) is what gets coalesced during a fast drag, at
		// the AppModel level.
		if m.sbDrag.Dragging {
			m.applySbDrag(msg.Y)
			return m, nil
		}
		return m, m.updateSection(msg)

	case tea.MouseReleaseMsg:
		if m.sbDrag.Dragging {
			m.sbDrag.StopDrag()
			return m, nil
		}
		return m, m.updateSection(msg)

	case sinput.PasteMsg, sinput.CutMsg, sinput.SelectAllMsg:
		return m, m.updateInput(msg)

	case displayengine.LayerHitMsg:
		if msg.Button == tea.MouseMiddle {
			return m, nil
		}
		// The value box: clicks, drags, right-click and INS/OVR.
		if strings.HasPrefix(msg.ID, setValueInputID+".") {
			if msg.Button == tea.MouseLeft {
				m.focus = setValueFocusInput
				m.input.Focus()
			}
			return m, m.updateSection(msg)
		}
		if msg.Button == tea.MouseLeft && strings.HasSuffix(msg.ID, "."+displayengine.IDTitleWidgetClose) {
			m.BlurTitleBar()
			m.focus = setValueFocusCancel
			return m, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm())
		}
		if msg.Button == tea.MouseLeft && strings.HasSuffix(msg.ID, "."+displayengine.IDTitleWidgetHelp) {
			m.BlurTitleBar()
			return m, func() tea.Msg { return displayengine.TriggerHelpMsg{ScreenLevelOnly: true} }
		}
		// Hover focus from wheel routing: switch focus to list without selecting.
		if msg.Button == displayengine.HoverButton && msg.ID == displayengine.IDListPanel {
			m.focus = setValueFocusList
			m.input.Blur()
			return m, nil
		}
		if msg.Button == tea.MouseLeft {
			if strings.HasSuffix(msg.ID, ".Save") {
				if m.doneDisabled() {
					return m, nil
				}
				m.focus = setValueFocusSave
				return m, m.buttons.SetProcessing("Save", m.submit())
			}
			if strings.HasSuffix(msg.ID, ".Cancel") {
				m.focus = setValueFocusCancel
				return m, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm())
			}
			if strings.HasSuffix(msg.ID, ".Exit") {
				m.focus = setValueFocusExit
				return m, m.buttons.SetProcessing("Exit", m.confirmExit())
			}
			if msg.ID == "setvalue_list" {
				m.focus = setValueFocusList
				m.input.Blur()
				idx := m.optIndexAt(msg.Y)
				if idx >= 0 {
					m.cursor = idx
					m.selectOpt(idx)
				}
				return m, nil
			}
			if msg.ID == "setvalue_preset_box" {
				m.focus = setValueFocusList
				m.input.Blur()
				return m, nil
			}

			// Granular scrollbar interaction:
			newOff, changed := displayengine.HandleScrollbarLayerHit("setvalue_preset_box", msg, m.offset, len(m.opts), m.maxVis)
			if changed {
				m.focus = setValueFocusList
				m.input.Blur()
				m.offset = newOff
				return m, nil
			}
			if strings.HasSuffix(msg.ID, ".sb.thumb") && strings.HasPrefix(msg.ID, "setvalue_preset_box") {
				m.focus = setValueFocusList
				m.input.Blur()
				m.sbDrag.StartDrag(msg.Y, m.sbAbsTopY, m.lastSbInfo)
				return m, nil
			}
		}
	}

	if m.focus == setValueFocusInput {
		return m, m.updateInput(msg)
	}

	return m, nil
}

// setValueInputBoxHeight is the value box's height: a bordered row.
const setValueInputBoxHeight = 3

// setValueInputID is the value box's input section ID; its hit regions'
// IDs start with it and a dot.
const setValueInputID = "setvalue_input"

// updateInput passes msg to the value field and keeps the result.
func (m *setValueDialogModel) updateInput(msg tea.Msg) tea.Cmd {
	inp, cmd := m.input.Update(msg)
	*m.input = inp
	return cmd
}

// updateSection passes msg to the value box's input section, which handles
// its clicks, drags, right-click and INS/OVR label.
func (m *setValueDialogModel) updateSection(msg tea.Msg) tea.Cmd {
	_, cmd := m.inputSection.Update(msg)
	return cmd
}

func (m *setValueDialogModel) cycleFocus(dir int) {
	order := []setValueFocus{setValueFocusInput, setValueFocusList, setValueFocusSave, setValueFocusCancel, setValueFocusExit}
	cur := 0
	for i, f := range order {
		if f == m.focus {
			cur = i
			break
		}
	}
	// Skip an empty presets list, and Done while it's disabled.
	next := cur
	for {
		next = ((next + dir) + len(order)) % len(order)
		if (order[next] != setValueFocusList || len(m.opts) > 0) &&
			(order[next] != setValueFocusSave || !m.doneDisabled()) {
			break
		}
	}
	m.focus = order[next]
	if m.focus == setValueFocusInput {
		m.input.Focus()
	} else {
		m.input.Blur()
	}
}

func (m *setValueDialogModel) moveCursor(delta int) {
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.opts) {
		m.cursor = len(m.opts) - 1
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	// Scroll down: check if cursor is beyond the visible window.
	lastVisible := m.offset + m.maxVis - 1
	if lastVisible >= len(m.opts) {
		lastVisible = len(m.opts) - 1
	}
	if m.cursor > lastVisible {
		m.offset = m.cursor - m.maxVis + 1
		if m.offset < 0 {
			m.offset = 0
		}
	}
}

func (m *setValueDialogModel) HelpText() string {
	if m.focus == setValueFocusList && m.cursor >= 0 && m.cursor < len(m.opts) {
		return m.opts[m.cursor].Help
	}
	return ""
}

func (m *setValueDialogModel) HelpContext(maxWidth int) displayengine.HelpContext {
	pageText := m.appDesc
	if m.varHelp != "" {
		if pageText != "" {
			pageText += "\n\n"
		}
		pageText += m.varHelp
	}

	h := displayengine.HelpContext{
		ScreenName:  m.setValueTitle(),
		PageTitle:   "Variable Info",
		PageText:    pageText,
		DocMarkdown: m.docMarkdown,
		DocAppName:  m.docAppName,
	}

	switch m.focus {
	case setValueFocusInput:
		h.PageTitle = "Editing"
		h.PageText = "Type to enter a custom value for " + m.varName + "."
		h.ItemText = "Press Enter to save or Esc to cancel."
	case setValueFocusList:
		h.ItemTitle = "Preset Values"
		if m.cursor >= 0 && m.cursor < len(m.opts) {
			h.ItemText = "Selected: " + m.opts[m.cursor].Display + "\n\n" + m.opts[m.cursor].Help
		}
	case setValueFocusSave:
		h.ItemTitle = "Done"
		h.ItemText = "Save the current value and return."
	case setValueFocusCancel:
		h.ItemTitle = "Cancel"
		h.ItemText = "Cancel and return to the editor."
	case setValueFocusExit:
		h.ItemTitle = "Exit"
		h.ItemText = "Close the editor and return to the main menu."
	}

	return h
}

func (m *setValueDialogModel) SetFocused(f bool) { m.focused = f }

// ClearProcessingState stops the button spinner; AppModel calls it when a
// dialog this one opened closes (e.g. Exit's prompt, answered No).
func (m *setValueDialogModel) ClearProcessingState() { m.buttons.Clear() }

// IsDragging reports a drag in progress: the presets' scrollbar
// thumb, or a text selection in the value box.
func (m *setValueDialogModel) IsDragging() bool {
	return m.sbDrag.Dragging || m.input.IsSelecting()
}

func (m *setValueDialogModel) applySbDrag(mouseY int) bool {
	total := len(m.opts)
	visible := m.maxVis
	maxOff := total - visible
	if maxOff < 0 {
		maxOff = 0
	}
	newOff, _ := m.sbDrag.ScrollOffset(mouseY, m.sbAbsTopY, maxOff, m.lastSbInfo)
	m.offset = newOff
	// Sync selection (cursor) to stay within the new visible range
	maxIdx := len(m.opts) - 1
	if m.cursor < m.offset {
		m.cursor = m.offset
	} else if m.cursor >= m.offset+m.maxVis {
		m.cursor = m.offset + m.maxVis - 1
		if m.cursor > maxIdx {
			m.cursor = maxIdx
		}
	}
	return true
}

func (m *setValueDialogModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	m.recalc()
}

func (m *setValueDialogModel) recalc() {
	ctx := displayengine.GetActiveContext()
	contentW := m.innerWidth()

	// Robust layout calculation: Render components at the current width to get their true heights.
	headingRaw := FormatMenuHeading(MenuHeadingParams{
		AppName:        m.appName,
		AppDescription: m.appDesc,
		FilePath:       m.filePath,
		VarName:        m.varName,
		OriginalValue:  m.origVal,
		CurrentValue:   m.input.Value(),
	}, contentW)
	headingStyle := ctx.Dialog.Padding(1, 2).Width(contentW).Border(lipgloss.Border{})
	headingH := lipgloss.Height(headingStyle.Render(theme.ToANSI(headingRaw, "")))

	currentValueH := setValueInputBoxHeight

	// Buttons height
	btnH := displayengine.ButtonRowHeight(contentW, 0, displayengine.ButtonSpec{Text: "Done"}, displayengine.ButtonSpec{Text: "Cancel"}, displayengine.ButtonSpec{Text: "Exit"})

	// Total overhead:
	// - outer dialog border top + bottom: 2
	// - large titlebar extra rows (when enabled): LargeTitleBarOverhead
	// - rendered heading: headingH
	// - "Current Value" input section: currentValueH
	// - "Presets" section borders: 2
	// - buttons: btnH
	titleBudget := m.height - 2 - headingH - currentValueH - 2 - btnH
	useLarge, _ := displayengine.DecideLargeTitleBar(ctx.LargeTitleBars, titleBudget, 3)
	largeTitleOverhead := 0
	if useLarge {
		largeTitleOverhead = displayengine.LargeTitleBarOverhead
	}
	overhead := 2 + largeTitleOverhead + headingH + currentValueH + 2 + btnH
	m.maxVis = m.height - overhead
	if m.maxVis < 2 {
		m.maxVis = 2
	}
	// Re-validate cursor/offset against the new row budget so the scrollbar
	// thumb is correct immediately after a terminal resize.
	if len(m.opts) > 0 {
		m.moveCursor(0)
	}
}

func (m *setValueDialogModel) IsMaximized() bool { return true }

// MinHeight returns the minimum content-area height for the Set Value dialog.
// Breakdown: outer border(2) + heading min(3) + currentValue box(3) + presets min(5: border+3 items+border) + flat buttons(1) = 14.
// Increases by LargeTitleBarOverhead when large titlebars are enabled.
func (m *setValueDialogModel) MinHeight() int {
	base := 14
	if displayengine.GetActiveContext().LargeTitleBars {
		base += displayengine.LargeTitleBarOverhead
	}
	return base
}

func (m *setValueDialogModel) innerWidth() int {
	w := m.width - 2
	if w < 20 {
		w = 20
	}
	return w
}

func (m *setValueDialogModel) optIndexAt(screenY int) int {
	// m.sbAbsTopY is set by GetHitRegions each frame to the absolute screen Y
	// of the first visible list item. Use it directly so click coordinates match.
	idx := screenY - m.sbAbsTopY
	if idx < 0 || idx >= m.maxVis {
		return -1
	}
	i := m.offset + idx
	if i >= len(m.opts) {
		return -1
	}
	return i
}

// GetInputCursor returns the hardware cursor position relative to the dialog's
// top-left corner, cursor shape, and whether to show it.
func (m *setValueDialogModel) GetInputCursor() (relX, relY int, shape tea.CursorShape, ok bool) {
	if m.focus != setValueFocusInput || !m.input.Focused() {
		return 0, 0, tea.CursorBar, false
	}
	relX = 1 + m.inputSection.InputCursorX() // inside the dialog's border
	relY = m.inputRelY
	if m.input.IsOverwrite() {
		shape = tea.CursorBlock
	} else {
		shape = tea.CursorBar
	}
	return relX, relY, shape, true
}

func (m *setValueDialogModel) ViewString() string {
	if m.width == 0 {
		return ""
	}
	ctx := displayengine.GetActiveContext()
	contentW := m.innerWidth()
	sInnerW := contentW - 2 // inner width of each section (section border adds 2)

	// Heading — CurrentValue updates live as the user types
	headingRaw := FormatMenuHeading(MenuHeadingParams{
		AppName:        m.appName,
		AppDescription: m.appDesc,
		FilePath:       m.filePath,
		VarName:        m.varName,
		OriginalValue:  m.origVal,
		CurrentValue:   m.input.Value(),
	}, contentW)
	headingText := strings.TrimRight(
		ctx.Dialog.Padding(1, 2).Width(contentW).Render(theme.ToANSI(headingRaw, "")), "\n")

	// "Current Value": an input section, focused while the focus is on it.
	m.inputSection.SetSubFocused(m.focus == setValueFocusInput)
	m.inputSection.SetSize(contentW, setValueInputBoxHeight)
	// The field changes outside the section (presets, Focus/Blur).
	m.inputSection.InvalidateCache()
	currentValueSection := strings.TrimRight(m.inputSection.ViewString(), "\n")

	// "Preset Values" section — titled bordered box, thick border when focused
	listFocused := m.focus == setValueFocusList
	// Rows are a column short of the box, a margin on each side; the
	// scrollbar is on the box's border.
	maxItemW := sInnerW - 3 // margin(1) + cursor(1) + space(1)

	// Scroll metrics — each option is always 1 row.
	totalRows := len(m.opts)
	offsetRows := m.offset

	// Compute max label width across all options for column alignment
	maxLabelW := 0
	for _, opt := range m.opts {
		if w := lipgloss.Width(opt.Display); w > maxLabelW {
			maxLabelW = w
		}
	}
	// Cap so label+gap+value fits within maxItemW
	if maxLabelW > maxItemW-4 {
		maxLabelW = maxItemW - 4
	}

	// Button row — rendered before presets so we can derive the presets height budget.
	svBtnSpecs := m.buttons.ApplySpinner([]displayengine.ButtonSpec{
		{Text: "Done", Active: m.focus == setValueFocusSave || m.buttons.IsProcessingID("Save"), ZoneID: "Save", Disabled: m.doneDisabled()},
		{Text: "Cancel", Active: m.focus == setValueFocusCancel || m.buttons.IsProcessingID("Cancel"), ZoneID: "Cancel"},
		{Text: "Exit", Active: m.focus == setValueFocusExit || m.buttons.IsProcessingID("Exit"), ZoneID: "Exit"},
	})
	buttonRow := strings.TrimRight(displayengine.RenderCenteredButtonsCtx(contentW, ctx, svBtnSpecs...), "\n")

	// Size the presets box to fill all remaining space above the buttons.
	buttonRowH := lipgloss.Height(buttonRow)
	headingH := lipgloss.Height(headingText)
	currentValueH := lipgloss.Height(currentValueSection)
	titleBudget2 := m.height - 2 - headingH - currentValueH - buttonRowH - 2
	useLarge2, _ := displayengine.DecideLargeTitleBar(ctx.LargeTitleBars, titleBudget2, 3)
	largeTitleOverhead := 0
	if useLarge2 {
		largeTitleOverhead = displayengine.LargeTitleBarOverhead
	}
	// Sync with recalc() logic:
	// presetTargetH is the total physical height of the "Preset Values" box.
	// We subtract outer borders (2), large titlebar extra rows, heading, current value box, and buttons.
	presetTargetH := m.height - 2 - largeTitleOverhead - headingH - currentValueH - buttonRowH
	if presetTargetH < 3 {
		presetTargetH = 3
	}
	// The logical item budget (m.maxVis) should always be exactly inner physical height.
	m.maxVis = presetTargetH - 2
	if m.maxVis < 1 {
		m.maxVis = 1
	}

	var listLines []string
	end := m.offset + m.maxVis
	if end > len(m.opts) {
		end = len(m.opts)
	}
	for i := m.offset; i < end; i++ {
		opt := m.opts[i]
		focused := i == m.cursor && listFocused
		listLines = append(listLines, RenderTwoColumnRow(
			opt.Display, opt.Value, focused,
			maxLabelW, maxItemW, TwoColumnRowOpts{},
		))
	}

	var sbInfo displayengine.ScrollbarInfo
	presetsSection, sbInfo := RenderListInBorderedBox(
		"Preset Values", listLines,
		totalRows, m.maxVis, offsetRows,
		sInnerW, presetTargetH, listFocused, ctx,
	)
	m.lastSbInfo = sbInfo

	title := m.setValueTitle()
	parts := []string{headingText, currentValueSection, presetsSection, buttonRow}
	return displayengine.RenderDialogWithTypeAndWidgets(title, lipgloss.JoinVertical(lipgloss.Left, parts...), m.focused || m.TitleBarFocused(), m.height, displayengine.DialogTypeInfo, m.State())
}

func (m *setValueDialogModel) View() tea.View {
	return tea.NewView(m.ViewString())
}

func (m *setValueDialogModel) Layers() []*lipgloss.Layer {
	return []*lipgloss.Layer{
		lipgloss.NewLayer(m.ViewString()).Z(displayengine.ZScreen).ID("setvalue_dialog"),
	}
}

func (m *setValueDialogModel) GetHitRegions(offsetX, offsetY int) []displayengine.HitRegion {
	ctx := displayengine.GetActiveContext()
	contentW := m.innerWidth()

	headingRaw := FormatMenuHeading(MenuHeadingParams{
		AppName: m.appName, AppDescription: m.appDesc,
		FilePath: m.filePath,
		VarName:  m.varName, OriginalValue: m.origVal, CurrentValue: m.input.Value(),
	}, contentW)
	headingH := lipgloss.Height(ctx.Dialog.Padding(1, 2).Width(contentW).Render(theme.ToANSI(headingRaw, "")))
	currentValueH := setValueInputBoxHeight
	btnH := displayengine.ButtonRowHeight(contentW, 0, displayengine.ButtonSpec{Text: "Done"}, displayengine.ButtonSpec{Text: "Cancel"}, displayengine.ButtonSpec{Text: "Exit"})

	// Matches ViewString's titleBudget2/DecideLargeTitleBar call exactly, so a
	// budget too tight to afford a large title bar downgrades identically
	// here instead of assuming the large title bar always matches the raw
	// config flag regardless of available space.
	titleBudget := m.height - 2 - headingH - currentValueH - btnH - 2
	useLarge, _ := displayengine.DecideLargeTitleBar(ctx.LargeTitleBars, titleBudget, 3)
	largeTitleOverhead := 0
	if useLarge {
		largeTitleOverhead = displayengine.LargeTitleBarOverhead
	}

	// outer border(1) + largeTitleOverhead + headingH + "Current Value" section(3)
	listTop := 1 + largeTitleOverhead + headingH + currentValueH

	// The value box (an input section) sits under the outer border, the
	// large title bar's extra rows and the heading; its text row is below
	// its top border.
	inputTop := 1 + largeTitleOverhead + headingH
	m.inputRelY = inputTop + 1
	regions := m.inputSection.ExtraHitRegions(offsetX+1, offsetY+inputTop, displayengine.ZDialog)

	// Use exactly the same layout math as ViewString()
	presetTargetH := m.height - 2 - largeTitleOverhead - headingH - currentValueH - btnH
	if presetTargetH < 3 {
		presetTargetH = 3
	}

	// Physical inner height: presetTargetH - 2 (borders)
	innerH := presetTargetH - 2
	if innerH < 1 {
		innerH = 1
	}
	m.sbAbsTopY = offsetY + listTop + 1
	// Use the physical inner height for hit regions to match RenderListInBorderedBox.
	sbInfo := displayengine.ComputeScrollbarInfo(len(m.opts), innerH, m.offset, innerH)
	m.lastSbInfo = sbInfo

	pageText := m.appDesc
	if m.varHelp != "" {
		if pageText != "" {
			pageText += "\n\n"
		}
		pageText += m.varHelp
	}

	regions = append(regions, ListBoxHitRegions(
		"setvalue_preset_box", "setvalue_list",
		offsetX+1, offsetY+listTop,
		contentW, innerH,
		displayengine.ZDialog+5,
		"Preset Values",
		sbInfo,
		&displayengine.HelpContext{
			ScreenName:  m.setValueTitle(),
			PageTitle:   "Variable Info",
			PageText:    pageText,
			DocMarkdown: m.docMarkdown,
			DocAppName:  m.docAppName,
		},
	)...)

	// Dialog background
	regions = append(regions, displayengine.HitRegion{
		ID:     "setvalue_dialog",
		X:      offsetX,
		Y:      offsetY,
		Width:  m.width,
		Height: m.height,
		ZOrder: displayengine.ZDialog,
		Label:  "Set Value",
		Help: &displayengine.HelpContext{
			ScreenName:  m.setValueTitle(),
			PageTitle:   "Variable Info",
			PageText:    pageText,
			DocMarkdown: m.docMarkdown,
			DocAppName:  m.docAppName,
		},
	})

	// buttons are at the bottom: outer border(1) + content fills to m.height-2, bottom border at m.height-1
	btnH = displayengine.ButtonRowHeight(contentW, 0, displayengine.ButtonSpec{Text: "Done"}, displayengine.ButtonSpec{Text: "Cancel"}, displayengine.ButtonSpec{Text: "Exit"})
	buttonY := m.height - 1 - btnH
	regions = append(regions, displayengine.HitRegion{
		ID:     "setvalue_buttons",
		X:      offsetX + 1,
		Y:      offsetY + buttonY,
		Width:  contentW,
		Height: btnH,
		ZOrder: displayengine.ZDialog + 5,
		Label:  "Actions",
		Help: &displayengine.HelpContext{
			ScreenName:  m.setValueTitle(),
			PageTitle:   "Variable Info",
			PageText:    pageText,
			DocMarkdown: m.docMarkdown,
			DocAppName:  m.docAppName,
		},
	})
	regions = append(regions, displayengine.GetButtonHitRegions(
		displayengine.HelpContext{
			ScreenName:  m.setValueTitle(),
			PageTitle:   "Variable Info",
			PageText:    pageText,
			DocMarkdown: m.docMarkdown,
			DocAppName:  m.docAppName,
		},
		"setvalue_dialog", offsetX+1, offsetY+buttonY, contentW, displayengine.ZDialog+20,
		displayengine.ButtonSpec{Text: "Done", ZoneID: "Save", Help: "Save the current value and return."},
		displayengine.ButtonSpec{Text: "Cancel", ZoneID: "Cancel", Help: "Cancel and return to the editor."},
		displayengine.ButtonSpec{Text: "Exit", ZoneID: "Exit", Help: "Close the editor and return to the main menu."},
	)...)

	// Title widget regions
	const widgetTotalWidth = 7
	const endPad = 1
	widgetsStartX := offsetX + m.width - 1 - endPad - widgetTotalWidth
	widgetY := displayengine.TitleBarWidgetY(offsetY, useLarge)
	regions = append(regions,
		displayengine.HitRegion{
			ID: "setvalue_dialog." + displayengine.IDTitleWidgetHelp,
			X:  widgetsStartX, Y: widgetY, Width: 3, Height: 1,
			ZOrder: displayengine.ZDialog + 25,
			Label:  "Help",
			Help:   &displayengine.HelpContext{ScreenName: m.setValueTitle(), PageTitle: "Help", PageText: "Open help for this dialog."},
		},
		displayengine.HitRegion{
			ID: "setvalue_dialog." + displayengine.IDTitleWidgetClose,
			X:  widgetsStartX + 4, Y: widgetY, Width: 3, Height: 1,
			ZOrder: displayengine.ZDialog + 25,
			Label:  "Close",
			Help:   &displayengine.HelpContext{ScreenName: m.setValueTitle(), PageTitle: "Close", PageText: "Close this dialog."},
		},
	)

	return regions
}

func (m *setValueDialogModel) closeWith(result any) tea.Cmd {
	return func() tea.Msg { return displayengine.CloseDialogMsg{Result: result} }
}

// doneDisabled reports whether Done would change nothing: the value is the
// one the dialog opened with, and the variable's line isn't staged for
// deletion (see restores).
func (m *setValueDialogModel) doneDisabled() bool {
	return m.input.Value() == m.origVal && !m.restores
}

func (m *setValueDialogModel) submit() tea.Cmd {
	val := m.input.Value()
	if m.onSave != nil {
		return m.onSave(val)
	}
	return m.closeWith(ApplyVarValueMsg{VarName: m.varName, Value: val})
}

// EscapeAction implements tui.EscapeActioner: same as clicking Cancel.
func (m *setValueDialogModel) EscapeAction() tea.Cmd {
	return m.cancelOrConfirm()
}

func (m *setValueDialogModel) cancelOrConfirm() tea.Cmd {
	closeAction := func() tea.Cmd {
		if m.onCancel != nil {
			return m.onCancel
		}
		return func() tea.Msg { return displayengine.CloseDialogMsg{} }
	}
	return func() tea.Msg {
		if !m.hasChanges() {
			return closeAction()()
		}
		return tui.ShowConfirmDialogMsg{
			Title:      "Discard Changes",
			Question:   "Discard changes to " + m.varName + "?",
			DefaultYes: false,
			OnResult: func(confirmed bool) tea.Cmd {
				if !confirmed {
					return nil
				}
				return closeAction()
			},
		}
	}
}

// confirmExit asks before quitting: the editor's question when opened
// from it (see exitAction), else the standard one.
func (m *setValueDialogModel) confirmExit() tea.Cmd {
	if m.exitAction != nil {
		return m.exitAction()
	}
	return tui.ConfirmExitAction()
}

func (m *setValueDialogModel) selectOpt(idx int) {
	if idx >= 0 && idx < len(m.opts) {
		m.input.SetValue(m.opts[idx].Value)
		m.input.CursorEnd()
	}
}

func (m *setValueDialogModel) hasChanges() bool {
	return m.input.Value() != m.origVal
}

func (m *setValueDialogModel) AdvanceSpinners(now time.Time) bool {
	return m.buttons.AdvanceSpinner(now)
}
