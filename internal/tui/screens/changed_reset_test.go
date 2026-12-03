package screens

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
)

// TestSetValueReset checks Set Value's Reset: disabled and skipped while
// the value is the original, and putting the original back.
func TestSetValueReset(t *testing.T) {
	m := newSetValueDialog("QBIT__TAG", "Qbit", "", "/tmp/.env", "'latest'", nil, "", "", "", nil, nil)
	if m.pressReset() != nil {
		t.Error("Reset pressed with the value unchanged")
	}
	m.focus = setValueFocusExit
	m.stepButtonFocus(+1)
	if m.focus != setValueFocusCancel {
		t.Errorf("focus %v from Exit; want Cancel, past disabled Done and Reset", m.focus)
	}
	m.input.SetValue("'develop'")
	if !m.hasChanges() {
		t.Fatal("no change after a new value")
	}
	m.focus = setValueFocusSave
	m.stepButtonFocus(+1)
	if m.focus != setValueFocusReset {
		t.Errorf("focus %v from Done; want Reset", m.focus)
	}
	m.Update(resetSetValueMsg{})
	if m.input.Value() != "'latest'" || m.hasChanges() {
		t.Errorf("value %q after Reset; want the original", m.input.Value())
	}
}

// TestServerOptionsChangedAndReset checks Server Options marks a changed
// setting and Reset puts the saved settings back.
func TestServerOptionsChangedAndReset(t *testing.T) {
	s := NewServerOptionsScreen(false, "local")
	if !s.outerMenu.ButtonDisabled("btn-select") {
		t.Error("Apply enabled with nothing changed")
	}
	s.Update(updateServerOptionMsg{func(cfg *config.AppConfig) { cfg.Server.SSH.Port = s.saved.SSH.Port + 1 }})
	if items := s.settingsMenu.GetItems(); !items[0].Changed || items[1].Changed {
		t.Errorf("SSH Port changed %v, Web Port changed %v; want only SSH Port marked", items[0].Changed, items[1].Changed)
	}
	if s.unchanged() {
		t.Fatal("unchanged after a new SSH port")
	}
	s.Update(resetServerOptionsMsg{})
	if !s.unchanged() || s.settingsMenu.GetItems()[0].Changed {
		t.Error("Reset left a change")
	}
}

// TestSetValueEnterCancelsUnchanged checks Enter in Set Value's box presses
// Cancel while there's nothing to save, leaving focus in the box.
func TestSetValueEnterCancelsUnchanged(t *testing.T) {
	m := newSetValueDialog("QBIT__TAG", "Qbit", "", "/tmp/.env", "'latest'", nil, "", "", "", nil, nil)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.buttons.IsProcessingID("Cancel") {
		t.Error("Enter with nothing to save didn't press Cancel")
	}
	if m.focus != setValueFocusInput || !m.input.Focused() {
		t.Errorf("focus %v after Enter; want it left in the box", m.focus)
	}
}

// TestPressesKeepFocus checks the title icon, Alt+R and Esc press their
// buttons without moving focus, while the Reset button itself takes it.
func TestPressesKeepFocus(t *testing.T) {
	m := newSetValueDialog("QBIT__TAG", "Qbit", "", "/tmp/.env", "'latest'", nil, "", "", "", nil, nil)
	m.input.SetValue("'develop'")
	m.focus = setValueFocusList
	m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModAlt})
	if !m.buttons.IsProcessingID("Reset") || m.focus != setValueFocusList {
		t.Errorf("Alt+R: Reset spinning %v, focus %v; want Reset spinning, focus on the list", m.buttons.IsProcessingID("Reset"), m.focus)
	}
	m.Update(resetSetValueMsg{})
	if m.focus != setValueFocusList {
		t.Errorf("after an Alt+R reset: focus %v; want the list", m.focus)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if !m.buttons.IsProcessingID("Cancel") || m.focus != setValueFocusList {
		t.Errorf("Esc: Cancel spinning %v, focus %v; want Cancel spinning, focus on the list", m.buttons.IsProcessingID("Cancel"), m.focus)
	}
	m.buttons.Clear()
	m.input.SetValue("'develop'")
	m.Update(displayengine.LayerHitMsg{ID: "setvalue_dialog.Reset", Button: tea.MouseLeft})
	if m.focus != setValueFocusReset {
		t.Errorf("Reset button click: focus %v; want Reset", m.focus)
	}
	m.Update(resetSetValueMsg{})
	if m.focus != setValueFocusInput {
		t.Errorf("after the Reset button: focus %v; want the box", m.focus)
	}
}

// TestSetValueFocusSwap checks Set Value's focus swaps between Done and
// Cancel as Done disables and enables.
func TestSetValueFocusSwap(t *testing.T) {
	m := newSetValueDialog("QBIT__TAG", "Qbit", "", "/tmp/.env", "'latest'", nil, "", "", "", nil, nil)
	m.input.SetValue("'develop'")
	m.focus = setValueFocusSave
	m.input.SetValue("'latest'")
	m.buttonSpecs()
	if m.focus != setValueFocusCancel {
		t.Fatalf("Done disabled: focus %v; want Cancel", m.focus)
	}
	m.input.SetValue("'develop'")
	m.buttonSpecs()
	if m.focus != setValueFocusSave {
		t.Errorf("Done enabled again: focus %v; want Done", m.focus)
	}
}

// TestSetValueDrawnDefault checks the input draws Enter's button as the
// default (Cancel unchanged, Done changed), and Enter in the list presses it.
func TestSetValueDrawnDefault(t *testing.T) {
	m := newSetValueDialog("QBIT__TAG", "Qbit", "", "/tmp/.env", "'latest'", nil, "", "", "", nil, nil)
	active := func() (done, cancel bool) {
		specs := m.buttonSpecs()
		return specs[0].Active, specs[2].Active
	}
	if done, cancel := active(); done || !cancel {
		t.Errorf("unchanged: Done %v, Cancel %v drawn; want Cancel", done, cancel)
	}
	m.input.SetValue("'develop'")
	if done, cancel := active(); !done || cancel {
		t.Errorf("changed: Done %v, Cancel %v drawn; want Done", done, cancel)
	}
	m.input.SetValue("'latest'")
	m.focus = setValueFocusList
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.buttons.IsProcessingID("Cancel") {
		t.Error("Enter in the list didn't press Cancel with nothing to save")
	}
}

// TestSecondEnterIgnored checks a second Enter while Done spins doesn't
// press it again, and that Set Value takes keys again once it stops.
func TestSecondEnterIgnored(t *testing.T) {
	m := newSetValueDialog("QBIT__TAG", "Qbit", "", "/tmp/.env", "'latest'", nil, "", "", "", nil, nil)
	m.input.SetValue("'develop'")
	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd == nil {
		t.Fatal("Enter didn't press Done")
	}
	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		t.Error("a second Enter while Done spins pressed it again")
	}
	m.ClearProcessingState()
	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd == nil {
		t.Error("Enter ignored after the spinner stopped")
	}
}
