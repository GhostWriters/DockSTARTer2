package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/console"
)

// TestEnterFallbackInSectionDialogs checks Enter in Global Flags and in a
// prefilled prompt cancels while there's nothing to apply.
func TestEnterFallbackInSectionDialogs(t *testing.T) {
	d := NewFlagsToggleDialog(console.NewSessionFlags())
	d.SetSize(60, 30)
	d.SetFocused(true)
	_ = d.ViewString()
	// On VERBOSE, a value row: Enter goes to the buttons, not its list.
	d.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !d.outer.ButtonProcessing("btn-cancel") {
		t.Error("Enter in Global Flags didn't press Cancel with no changes")
	}

	p := newPromptDialogModel("Refresh Rate", "Enter it", false, func(string, bool) tea.Msg { return nil },
		console.PromptValue{Initial: "60", Saved: "60"})
	p.SetSize(80, 30)
	p.SetFocused(true)
	_ = p.ViewString()
	p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !p.outer.ButtonProcessing("btn-cancel") {
		t.Error("Enter in an unchanged prompt didn't press Cancel")
	}
}
