package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

// menuScreen is a fakeScreen holding a menu.
type menuScreen struct {
	fakeScreen
	menu *displayengine.MenuModel
}

func (s *menuScreen) Update(tea.Msg) (tea.Model, tea.Cmd) { return s, nil }

// TestBackKeepsCursor checks going back shows the dialog kept in the stack,
// on the item it was left on.
func TestBackKeepsCursor(t *testing.T) {
	m, _ := iconModel(t)
	items := []displayengine.MenuItem{{Tag: "One"}, {Tag: "Two"}, {Tag: "Three"}}
	options := &menuScreen{fakeScreen: fakeScreen{id: "options"}, menu: displayengine.NewMenuModel("back-cursor", "", "", items)}
	options.menu.Select(1)
	pump(t, m, NavigateMsg{Screen: options})
	pump(t, m, NavigateMsg{Screen: &fakeScreen{id: "appearance"}})
	pump(t, m, NavigateBackMsg{})
	if m.activeScreen != ScreenModel(options) {
		t.Fatalf("active %v; want the kept Options", m.activeScreen)
	}
	if got := options.menu.Index(); got != 1 {
		t.Errorf("cursor %d; want 1, where it was left", got)
	}
}
