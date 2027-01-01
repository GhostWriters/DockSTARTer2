package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestHoldQuit(t *testing.T) {
	isQuit := func(msg tea.Msg) bool { _, ok := msg.(tea.QuitMsg); return ok }

	m := &AppModel{}
	if !isQuit(m.holdQuit(m, tea.QuitMsg{})) {
		t.Error("quitting without a button held was held back")
	}
	m.holdQuit(m, tea.MouseClickMsg{})
	m.quitHeld = true // without the timer, which needs a program
	if msg := m.holdQuit(m, tea.QuitMsg{}); msg != nil {
		t.Errorf("quitting with a button held: %T; want it held back", msg)
	}
	if !isQuit(m.holdQuit(m, tea.MouseReleaseMsg{})) {
		t.Error("the release didn't end the program")
	}
	if !isQuit(m.holdQuit(m, quitHoldEndedMsg{})) {
		t.Error("the timeout didn't end the program")
	}
}
