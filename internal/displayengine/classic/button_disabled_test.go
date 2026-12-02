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
		{Label: "Back", ZoneID: "btn-back", Action: func() tea.Msg { return nil }},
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
