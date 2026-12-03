package classic

import (
	"slices"

	"charm.land/lipgloss/v2"
)

// nextButtonFocus moves focus right through buttons, clamping at the last button (no wrap).
// Disabled buttons (ButtonDef.Disabled) are skipped.
func (m *MenuModel) nextButtonFocus() FocusItem {
	if m.focusedItem == FocusList {
		start := 0
		// Select already renders as active while the list has focus (see
		// GetButtonSpecsForState), so landing on it here would look like the
		// keypress did nothing -- skip straight to the next button instead.
		if len(m.buttons) > 1 && m.buttons[0].ZoneID == "btn-select" {
			start = 1
		}
		for start < len(m.buttons)-1 && m.btnRow.DisabledAt(start) {
			start++
		}
		m.focusedBtnIndex = start
		return FocusBtn
	}
	// FocusBtn / FocusSelectBtn: advance to the next enabled button, or stay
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
	}
	m.focusedBtnIndex = 0
	return FocusSelectBtn
}

// GetButtonSpecsForState returns the current button configuration based on state.
// While the list has focus, the "btn-select" button (if present) also renders
// as active -- Enter already activates the selected item in this state, and
// for a Select button with no explicit Action, that IS its behavior (see
// handleEnter's list-item fallback), so this is a purely visual reinforcement
// that Select/Enter are the same action, not a change to what Enter does.
func (m *MenuModel) GetButtonSpecsForState() []ButtonSpec {
	if !m.showButtons {
		return nil
	}
	if m.focusedItem == FocusList {
		for i, btn := range m.buttons {
			if btn.ZoneID == "btn-select" {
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
