package classic

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// nextButtonFocus moves focus right through buttons, clamping at the last button (no wrap).
// Disabled buttons (ButtonDef.Disabled) are skipped.
func (m *MenuModel) nextButtonFocus() FocusItem {
	if m.focusedItem == FocusList {
		start := 0
		// The default button already renders as active while the list has
		// focus (see GetButtonSpecsForState), so landing on it here would look
		// like the keypress did nothing -- skip straight past it instead.
		if len(m.buttons) > 1 && m.buttons[0].ZoneID == "btn-select" {
			start = 1
		}
		if m.enterFallsBack() {
			for i, btn := range m.buttons {
				if btn.ZoneID == m.disabledEnterFallback && i+1 < len(m.buttons) {
					start = i + 1
				}
			}
		}
		for start < len(m.buttons)-1 && m.btnRow.DisabledAt(start) {
			start++
		}
		m.focusedBtnIndex = start
		return FocusBtn
	}
	// FocusBtn: advance to the next enabled button, or stay
	for i := m.focusedBtnIndex + 1; i < len(m.buttons); i++ {
		if !m.btnRow.DisabledAt(i) {
			m.focusedBtnIndex = i
			break
		}
	}
	return FocusBtn
}

// prevButtonFocus moves focus left through buttons, clamping at Select (no wrap).
// Disabled buttons (ButtonDef.Disabled) are skipped.
func (m *MenuModel) prevButtonFocus() FocusItem {
	if m.focusedItem == FocusBtn {
		for i := m.focusedBtnIndex - 1; i > 0; i-- {
			if !m.btnRow.DisabledAt(i) {
				m.focusedBtnIndex = i
				return FocusBtn
			}
		}
		if m.btnRow.DisabledAt(0) {
			return FocusBtn
		}
	}
	m.focusedBtnIndex = 0
	return FocusBtn
}

// cycleButtonFocus moves the focus to the next enabled button, or with a step of -1
// to the previous one, going around at the end.
func (m *MenuModel) cycleButtonFocus(step int) {
	n := len(m.buttons)
	for range n {
		m.focusedBtnIndex = (m.focusedBtnIndex + step + n) % n
		if !m.btnRow.DisabledAt(m.focusedBtnIndex) {
			break
		}
	}
	m.focusedItem = FocusBtn
}

// closeButton returns the ID of the button that leaves the menu: Back or Cancel,
// else Exit, else the only one it has. It's "" without one.
func (m *MenuModel) closeButton() string {
	var exit string
	for _, btn := range m.buttons {
		if btn.Action == nil {
			continue
		}
		switch btn.ZoneID {
		case IDBackButton, "btn-cancel":
			return btn.ZoneID
		case IDExitButton:
			exit = btn.ZoneID
		}
	}
	if exit == "" && len(m.buttons) == 1 && m.buttons[0].Action != nil {
		return m.buttons[0].ZoneID
	}
	return exit
}

// pressCloseButton returns a command that presses the button that leaves the menu
// (see closeButton), if it has one.
func (m *MenuModel) pressCloseButton() tea.Cmd {
	return Do(func() tea.Cmd { return m.pressButton(m.closeButton()) })
}

// GetButtonSpecsForState returns the buttons as they're drawn now. While the list has the
// focus, Select is drawn as active too, as Enter does the same. None is while the title
// bar has it.
func (m *MenuModel) GetButtonSpecsForState() []ButtonSpec {
	if !m.showButtons {
		return nil
	}
	m.settleButtonFocus()
	if m.TitleBarFocused() {
		return m.btnRow.Specs(false, 0)
	}
	if m.focusedItem == FocusList {
		def := "btn-select"
		if m.enterFallsBack() {
			def = m.disabledEnterFallback
		}
		for i, btn := range m.buttons {
			if btn.ZoneID == def {
				return m.btnRow.Specs(true, i)
			}
		}
	}
	return m.btnRow.Specs(m.focusedItem == FocusBtn, m.focusedBtnIndex)
}

// renderSimpleButtons creates a button row with evenly spaced sections.
// Uses the border decision already stored in m.Layout.ButtonHeight to avoid
// re-evaluating width (which would ignore height constraints).
func (m *MenuModel) renderSimpleButtons(contentWidth int) string {
	specs := m.GetButtonSpecsForState()
	useBorders := m.Layout.ButtonHeight == DialogButtonHeight
	return renderCenteredButtonsImpl(contentWidth, useBorders, GetActiveContext(), specs...)
}

func (m *MenuModel) renderButtonBox(buttons string, contentWidth int) string {
	styles := GetStyles()

	// Center buttons in content width
	centeredButtons := lipgloss.NewStyle().
		Width(contentWidth).
		Align(lipgloss.Center).
		Background(styles.Dialog.GetBackground()).
		Render(buttons)

	// Add padding for spacing (no border since buttons have their own)
	boxStyle := lipgloss.NewStyle().
		Background(styles.Dialog.GetBackground()).
		Padding(0, 1)

	return boxStyle.Render(centeredButtons)
}

// ChecksUnchanged takes a snapshot of the items' checked marks and returns
// a func reporting whether they still match: a picker's Done uses it as
// ButtonDef.Disabled, since with nothing changed Done would do nothing.
func (m *MenuModel) ChecksUnchanged() func() bool {
	start := m.checkedMarks()
	return func() bool { return slices.Equal(start, m.checkedMarks()) }
}

// checkedMarks returns each item's Checked mark.
func (m *MenuModel) checkedMarks() []bool {
	marks := make([]bool, len(m.items))
	for i, it := range m.items {
		marks[i] = it.Checked
	}
	return marks
}

// ButtonDisabled reports whether the button with zoneID is disabled (see
// ButtonDef.Disabled), e.g. for a title bar icon mirroring that button (see
// ResetIconFor).
func (m *MenuModel) ButtonDisabled(zoneID string) bool { return m.btnRow.IsDisabled(zoneID) }

// ResetIconFor returns the title bar's reset icon (WidgetRefresh) mirroring
// menu's Reset button (zone resetZoneID): dim exactly while the button is
// disabled. Pressing it is left to the caller's TitleBarRefreshMsg handling.
func ResetIconFor(menu *MenuModel, resetZoneID string) WidgetDef {
	icon := WidgetRefresh
	icon.Label = "Reset"
	icon.HelpText = "Discard the unapplied changes (same as Reset)."
	icon.DisabledWhen = func() bool { return menu.ButtonDisabled(resetZoneID) }
	return icon
}

// SetDisabledEnterFallback names the button Enter presses, and that's drawn
// as the default, while the Select button is disabled: the one leaving the
// way Select would (e.g. Cancel, when Select closes), so Enter still leaves
// with nothing to apply. "" (the default) for none: Enter does nothing.
func (m *MenuModel) SetDisabledEnterFallback(zoneID string) {
	m.disabledEnterFallback = zoneID
}

// settleButtonFocus keeps button focus off a disabled button on menus with
// an Enter fallback (see SetDisabledEnterFallback), swapping only between
// the Select button and the fallback: focus on Select moves to the fallback
// while Select is disabled, and focus on the fallback moves to Select once
// it's enabled, as long as Select was disabled when focus got there (it
// couldn't have been chosen instead). Any other focused button disabling
// (Reset, once pressed) moves focus to whichever of the two is the default.
func (m *MenuModel) settleButtonFocus() {
	if m.disabledEnterFallback == "" || m.focusedItem != FocusBtn {
		m.onFallbackForSelect = false
		return
	}
	cur := m.btnRow.ZoneIDAt(m.focusedBtnIndex)
	selectOff := m.btnRow.IsDisabled("btn-select")
	if cur != m.disabledEnterFallback {
		m.onFallbackForSelect = false
	}
	switch {
	case cur == m.disabledEnterFallback:
		if selectOff {
			m.onFallbackForSelect = true
		} else if m.onFallbackForSelect {
			m.onFallbackForSelect = false
			m.focusButton("btn-select")
		}
	case !m.btnRow.DisabledAt(m.focusedBtnIndex):
	case cur == "btn-select" || selectOff:
		m.onFallbackForSelect = m.focusButton(m.disabledEnterFallback)
	default:
		m.focusButton("btn-select")
	}
}

// focusButton moves button focus to zoneID if it's present and enabled.
func (m *MenuModel) focusButton(zoneID string) bool {
	for i, btn := range m.buttons {
		if btn.ZoneID == zoneID && !m.btnRow.DisabledAt(i) {
			m.focusedBtnIndex = i
			return true
		}
	}
	return false
}

// enterFallsBack reports whether Enter presses the fallback button: one is
// set, and the Select button is disabled.
func (m *MenuModel) enterFallsBack() bool {
	return m.disabledEnterFallback != "" && m.btnRow.IsDisabled("btn-select")
}

// ButtonProcessing reports whether the button zoneID shows its spinner.
func (m *MenuModel) ButtonProcessing(zoneID string) bool { return m.btnRow.IsProcessingID(zoneID) }

// pressButton presses the button zoneID, as a click would; nothing when
// it's missing, disabled, or has no action.
func (m *MenuModel) pressButton(zoneID string) tea.Cmd {
	for _, btn := range m.buttons {
		if btn.ZoneID == zoneID && btn.Action != nil {
			action := btn.Action
			return m.SetProcessingBtnDeferred(zoneID, func() tea.Msg { return action() })
		}
	}
	return nil
}

// savedRadioResetMsg checks the saved radio row of the menu with this
// instance ID (see AddSavedReset).
type savedRadioResetMsg struct{ id string }

// AddSavedReset gives a picker a way back to its saved row (see
// SetSavedRadio): a Reset button after its first button, a title reset
// icon, and Alt+R, each checking that row without closing the picker. All
// are disabled while the saved row is checked. Call after SetButtons.
func (m *MenuModel) AddSavedReset() {
	m.savedReset = true
	btn := ButtonDef{Label: "Reset", ZoneID: IDResetButton, Action: m.savedResetAction(),
		Disabled: func() bool { return m.savedRadioTag() == "" }, Help: "Mark the saved choice."}
	buttons := slices.Clone(m.buttons)
	at := min(1, len(buttons))
	m.SetButtons(slices.Insert(buttons, at, btn))
	m.ConfigureWidgets(ResetIconPressing(m, IDResetButton, m.savedResetAction()), WidgetHelp, WidgetClose)
}

// savedResetAction returns the command checking the saved row.
func (m *MenuModel) savedResetAction() tea.Cmd {
	id := m.instanceID
	return func() tea.Msg { return savedRadioResetMsg{id: id} }
}

// checkSavedRadio checks the saved radio row, unchecks the others, and
// moves the cursor to it.
func (m *MenuModel) checkSavedRadio() {
	saved := m.savedRadio - 1
	if saved < 0 || saved >= len(m.items) {
		return
	}
	for i, it := range m.items {
		if it.IsRadioButton {
			it.Checked = i == saved
			it.Selected = it.Checked
			m.SetItem(i, it)
		}
	}
	m.Select(saved)
}

// ResetIconPressing returns ResetIconFor's icon that presses the Reset
// button itself: action runs with the button's spinner, as a click on it
// would.
func ResetIconPressing(menu *MenuModel, resetZoneID string, action tea.Cmd) WidgetDef {
	icon := ResetIconFor(menu, resetZoneID)
	icon.Action = func() tea.Cmd { return menu.SetProcessingBtnDeferred(resetZoneID, action) }
	return icon
}
