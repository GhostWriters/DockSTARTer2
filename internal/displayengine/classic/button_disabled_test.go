package classic

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestDisabledButton checks ButtonDef.Disabled: drawn disabled, not
// started however pressed, skipped by focus, and following its func.
func TestDisabledButton(t *testing.T) {
	off := true
	m := NewMenuModel("test", "Test", "", nil)
	m.SetButtons([]ButtonDef{
		{Label: "Apply", ZoneID: "btn-apply", Action: func() tea.Msg { return nil }, Disabled: func() bool { return off }},
		{Label: "Reset", ZoneID: "btn-reset", Action: func() tea.Msg { return nil }, Disabled: func() bool { return off }},
		{Label: "Back", ZoneID: IDBackButton, Action: func() tea.Msg { return nil }},
	})
	specs := m.btnRow.Specs(false, 0)
	if !specs[0].Disabled || !specs[1].Disabled || specs[2].Disabled {
		t.Errorf("specs Disabled %v %v %v; want true true false", specs[0].Disabled, specs[1].Disabled, specs[2].Disabled)
	}
	if cmd := m.SetProcessingBtnDeferred("btn-apply", func() tea.Msg { return nil }); cmd != nil || m.btnRow.IsProcessing() {
		t.Error("a disabled button started")
	}
	m.focusedItem = FocusList
	m.focusedItem = m.nextButtonFocus()
	if m.focusedBtnIndex != 2 {
		t.Errorf("focus went to button %d; want Back (2), past the disabled ones", m.focusedBtnIndex)
	}
	off = false
	if m.btnRow.IsDisabled("btn-apply") || m.SetProcessingBtnDeferred("btn-apply", func() tea.Msg { return nil }) == nil {
		t.Error("Apply stays disabled after its func turns false")
	}
}

// TestChecksUnchanged checks a picker's Done condition follows the marks.
func TestChecksUnchanged(t *testing.T) {
	m := NewMenuModel("pick", "Pick", "", []MenuItem{
		{Tag: "A", IsRadioButton: true, Selectable: true, Checked: true},
		{Tag: "B", IsRadioButton: true, Selectable: true},
	})
	unchanged := m.ChecksUnchanged()
	if !unchanged() {
		t.Fatal("ChecksUnchanged = false before any change")
	}
	m.Select(1)
	m.handleSpace()
	if unchanged() {
		t.Error("ChecksUnchanged = true after marking B")
	}
	m.Select(0)
	m.handleSpace()
	if !unchanged() {
		t.Error("ChecksUnchanged = false after marking A again")
	}
}

// TestTitleWidgetDisabledWhen checks WidgetDef.DisabledWhen: read each
// time, presses ignored while disabled, and skipped by Left/Right.
func TestTitleWidgetDisabledWhen(t *testing.T) {
	off, ran := true, false
	reset := WidgetRefresh
	reset.ID = IDTitleWidgetReset
	reset.DisabledWhen = func() bool { return off }
	reset.Action = func() tea.Cmd { ran = true; return nil }
	var tb TitleBarFocus
	tb.ConfigureWidgets(reset, WidgetHelp, WidgetClose)
	if !tb.ActiveWidgets()[0].Disabled {
		t.Fatal("reset isn't disabled")
	}
	if handled, _ := tb.HandleTitleBarHit(LayerHitMsg{ID: "x." + IDTitleWidgetReset, Button: tea.MouseLeft}, nil); !handled || ran {
		t.Errorf("a click on the disabled reset: handled %v, ran %v", handled, ran)
	}
	tb.FocusTitleBar() // on Close, the last
	tb.CycleWidget(+1)
	if tb.ActiveWidget() == IDTitleWidgetReset {
		t.Error("Right landed on the disabled reset")
	}
	off = false
	if tb.ActiveWidgets()[0].Disabled {
		t.Error("reset stays disabled after its func turns false")
	}
	tb.HandleTitleBarHit(LayerHitMsg{ID: "x." + IDTitleWidgetReset, Button: tea.MouseLeft}, nil)
	if !ran {
		t.Error("a click on the enabled reset didn't run it")
	}
}

// TestSavedReset checks a picker's Reset marks the saved row, and is
// disabled while that row is checked.
func TestSavedReset(t *testing.T) {
	m := NewMenuModel("pick", "Pick", "", []MenuItem{
		{Tag: "A", IsRadioButton: true, Selectable: true},
		{Tag: "B", IsRadioButton: true, Selectable: true, Checked: true},
		{Tag: "C", IsRadioButton: true, Selectable: true},
	})
	m.SetSavedRadio(0)
	m.SetButtons([]ButtonDef{{Label: "Done", ZoneID: "btn-select"}, {Label: "Cancel", ZoneID: "btn-cancel"}})
	m.AddSavedReset()
	if got := m.buttons[1].Label; got != "Reset" {
		t.Fatalf("second button %q; want Reset", got)
	}
	if m.ButtonDisabled(IDResetButton) {
		t.Fatal("Reset disabled while another row than the saved one is checked")
	}
	m.Update(savedRadioResetMsg{id: m.instanceID})
	if items := m.GetItems(); !items[0].Checked || items[1].Checked || m.Index() != 0 {
		t.Errorf("after Reset: A %v, B %v, cursor %d; want A checked and focused", items[0].Checked, items[1].Checked, m.Index())
	}
	if !m.ButtonDisabled(IDResetButton) {
		t.Error("Reset enabled with the saved row checked")
	}
}

// TestDisabledEnterFallback checks Enter presses the fallback button, drawn
// as the default, while Select is disabled, and does nothing without one.
func TestDisabledEnterFallback(t *testing.T) {
	newPicker := func() *MenuModel {
		m := NewMenuModel("pick", "Pick", "", []MenuItem{
			{Tag: "A", IsRadioButton: true, Selectable: true, Checked: true},
			{Tag: "B", IsRadioButton: true, Selectable: true},
		})
		m.SetButtons([]ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: func() tea.Msg { return nil }, Disabled: m.ChecksUnchanged()},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return nil }},
		})
		m.SetShowButtons(true)
		m.SetFocusedItem(FocusList)
		return m
	}
	m := newPicker()
	m.SetDisabledEnterFallback("btn-cancel")
	if specs := m.GetButtonSpecsForState(); !specs[1].Active || specs[0].Active {
		t.Error("Cancel isn't drawn as the default while Done is disabled")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.btnRow.IsProcessingID("btn-cancel") {
		t.Error("Enter didn't press Cancel with Done disabled")
	}

	none := newPicker()
	none.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if none.btnRow.IsProcessing() {
		t.Error("Enter pressed a button with no fallback set")
	}
}

// TestSpaceOnlyRow checks a value row's action runs on Space, not Enter.
func TestSpaceOnlyRow(t *testing.T) {
	m := NewMenuModel("opts", "Opts", "", []MenuItem{
		{Tag: "Level", SpaceOnly: true, Action: func() tea.Msg { return nil }},
	})
	m.SetFocusedItem(FocusList)
	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil || m.processingItemIdx >= 0 {
		t.Error("Enter ran a value row's action")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if m.processingItemIdx != 0 {
		t.Error("Space didn't run the value row's action")
	}
}

// TestButtonFocusSwap checks button focus swaps between Select and the Enter
// fallback as Select disables and enables, lands on the default when another
// focused button disables, and that Left skips a disabled Select.
func TestButtonFocusSwap(t *testing.T) {
	doneOff, resetOff := false, false
	m := NewMenuModel("pick", "Pick", "", []MenuItem{{Tag: "A"}})
	m.SetButtons([]ButtonDef{
		{Label: "Done", ZoneID: "btn-select", Action: func() tea.Msg { return nil }, Disabled: func() bool { return doneOff }},
		{Label: "Reset", ZoneID: "btn-reset", Action: func() tea.Msg { return nil }, Disabled: func() bool { return resetOff }},
		{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return nil }},
	})
	m.SetShowButtons(true)
	m.SetDisabledEnterFallback("btn-cancel")
	m.SetFocusedItem(FocusBtn)

	doneOff = true
	m.GetButtonSpecsForState()
	if m.focusedBtnIndex != 2 {
		t.Fatalf("Done disabled: focus on %d; want Cancel (2)", m.focusedBtnIndex)
	}
	doneOff = false
	m.GetButtonSpecsForState()
	if m.focusedBtnIndex != 0 {
		t.Fatalf("Done enabled again: focus on %d; want Done (0)", m.focusedBtnIndex)
	}

	// Reset disabling lands on the default: Done when enabled, else Cancel.
	m.SetFocusedBtnIndex(1)
	resetOff = true
	m.GetButtonSpecsForState()
	if m.focusedBtnIndex != 0 {
		t.Errorf("Reset disabled, Done enabled: focus on %d; want Done (0)", m.focusedBtnIndex)
	}
	resetOff, doneOff = false, false
	m.SetFocusedBtnIndex(1)
	resetOff, doneOff = true, true
	m.GetButtonSpecsForState()
	if m.focusedBtnIndex != 2 {
		t.Errorf("Reset and Done disabled: focus on %d; want Cancel (2)", m.focusedBtnIndex)
	}
	// Done couldn't have been chosen instead, so it takes focus once enabled.
	doneOff = false
	m.GetButtonSpecsForState()
	if m.focusedBtnIndex != 0 {
		t.Errorf("Done enabled with focus on Cancel since it was disabled: focus on %d; want Done (0)", m.focusedBtnIndex)
	}
	// Cancel chosen over an enabled Done stays.
	m.SetFocusedBtnIndex(2)
	m.GetButtonSpecsForState()
	doneOff = true
	m.GetButtonSpecsForState()
	doneOff = false
	m.GetButtonSpecsForState()
	if m.focusedBtnIndex != 0 {
		t.Errorf("Done disabled then enabled under Cancel: focus on %d; want Done (0)", m.focusedBtnIndex)
	}
	m.SetFocusedBtnIndex(2)
	m.GetButtonSpecsForState()
	if m.focusedBtnIndex != 2 {
		t.Errorf("Cancel chosen with Done enabled: focus moved to %d", m.focusedBtnIndex)
	}
	resetOff, doneOff = true, true
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.focusedBtnIndex != 2 {
		t.Errorf("Left with Reset and Done disabled moved focus to %d; want Cancel (2)", m.focusedBtnIndex)
	}
}

// TestEscKeepsFocus checks Esc presses Cancel without moving focus, the
// list's and the button row's halves both.
func TestEscKeepsFocus(t *testing.T) {
	m := NewMenuModel("pick", "Pick", "", []MenuItem{{Tag: "A"}, {Tag: "B"}})
	m.SetButtons([]ButtonDef{
		{Label: "Done", ZoneID: "btn-select", Action: func() tea.Msg { return nil }},
		{Label: "Reset", ZoneID: "btn-reset", Action: func() tea.Msg { return nil }},
		{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return nil }},
	})
	m.SetShowButtons(true)
	m.SetFocusedItem(FocusBtn)
	m.SetFocusedBtnIndex(1)
	m.Select(1)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if !m.btnRow.IsProcessingID("btn-cancel") {
		t.Fatal("Esc didn't press Cancel")
	}
	if m.focusedItem != FocusBtn || m.focusedBtnIndex != 1 || m.Index() != 1 {
		t.Errorf("Esc moved focus: item %v, button %d, row %d; want Reset (1) on row 1", m.focusedItem, m.focusedBtnIndex, m.Index())
	}
	// While Cancel spins, it alone is drawn focused; after, Reset again.
	if specs := m.GetButtonSpecsForState(); specs[1].Active || !specs[2].Active {
		t.Errorf("while Cancel spins: Reset drawn %v, Cancel drawn %v; want Cancel only", specs[1].Active, specs[2].Active)
	}
	m.ClearProcessingState()
	if specs := m.GetButtonSpecsForState(); !specs[1].Active || specs[2].Active {
		t.Errorf("after: Reset drawn %v, Cancel drawn %v; want Reset only", specs[1].Active, specs[2].Active)
	}
}

// TestRefocusKeepsFocus checks a menu getting focus back (a dialog over it
// closed) keeps its focus, list and button halves both.
func TestRefocusKeepsFocus(t *testing.T) {
	m := NewMenuModel("pick", "Pick", "", []MenuItem{{Tag: "A"}, {Tag: "B"}})
	m.SetButtons([]ButtonDef{
		{Label: "Apply", ZoneID: "btn-select", Action: func() tea.Msg { return nil }},
		{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return nil }},
	})
	m.SetShowButtons(true)
	m.SetFocused(true)
	m.SetFocusedItem(FocusBtn)
	m.SetFocusedBtnIndex(1)
	m.Select(1)
	m.SetFocused(false)
	m.SetFocused(true)
	if m.focusedItem != FocusBtn || m.focusedBtnIndex != 1 || m.Index() != 1 {
		t.Errorf("after refocus: item %v, button %d, row %d; want Cancel (1) on row 1", m.focusedItem, m.focusedBtnIndex, m.Index())
	}
}
