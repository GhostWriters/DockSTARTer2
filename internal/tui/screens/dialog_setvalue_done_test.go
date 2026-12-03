package screens

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestSetValueDoneDisabledWhenUnchanged checks Set Value's Done is disabled
// while it would change nothing, but not for a struck variable it would
// bring back.
func TestSetValueDoneDisabledWhenUnchanged(t *testing.T) {
	m := newSetValueDialog("QBIT__TAG", "Qbit", "", "/tmp/.env", "'latest'", nil, "", "", "", nil, nil)
	if !m.doneDisabled() {
		t.Fatal("Done isn't disabled with the value unchanged")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.buttons.IsProcessingID("Save") {
		t.Error("Enter pressed a disabled Done")
	}
	m.focus = setValueFocusList
	m.cycleFocus(+1)
	if m.focus == setValueFocusSave {
		t.Error("Tab landed on a disabled Done")
	}
	m.input.SetValue("'develop'")
	if m.doneDisabled() {
		t.Error("Done stays disabled with a new value")
	}
	m.input.SetValue("'latest'")
	m.restores = true
	if m.doneDisabled() {
		t.Error("Done is disabled for a struck variable it would bring back")
	}
}
