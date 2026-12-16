package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

// choiceMsg is the test choice's message.
type choiceMsg struct{}

// openChoiceMenu opens a context menu whose builder counts its builds.
func openChoiceMenu(t *testing.T, m *AppModel, builds *int) *displayengine.ContextMenuModel {
	t.Helper()
	menu := displayengine.NewContextMenuModel(0, 0, 120, 40, []displayengine.ContextMenuItem{{Label: "Choice"}})
	menu.SetBuilder(func() []displayengine.ContextMenuItem {
		*builds++
		return []displayengine.ContextMenuItem{{Label: "Choice"}}
	})
	pumpAll(t, m, displayengine.ShowDialogMsg{Dialog: menu})
	if m.dialog != menu {
		t.Fatalf("dialog %T; want the context menu", m.dialog)
	}
	return menu
}

// received reports whether s got a choiceMsg.
func received(s *fakeScreen) bool {
	for _, msg := range s.got {
		if _, ok := msg.(choiceMsg); ok {
			return true
		}
	}
	return false
}

// TestPickChoiceGoesToScreen checks a pick from a context menu over the
// screen reaches the screen, and the menu stays open, rebuilt.
func TestPickChoiceGoesToScreen(t *testing.T) {
	m, editor := iconModel(t)
	builds := 0
	menu := openChoiceMenu(t, m, &builds)
	pumpAll(t, m, displayengine.PickChoiceMsg{Msg: choiceMsg{}})
	if !received(editor) {
		t.Error("the screen didn't get the choice")
	}
	if m.dialog != menu || builds != 1 {
		t.Errorf("dialog %T, %d rebuilds; want the menu open, rebuilt once", m.dialog, builds)
	}
}

// TestPickChoiceGoesToDialog checks a pick from a context menu over a
// dialog reaches that dialog, not the screen.
func TestPickChoiceGoesToDialog(t *testing.T) {
	m, editor := iconModel(t)
	under := &fakeScreen{id: "under"}
	pumpAll(t, m, displayengine.ShowDialogMsg{Dialog: tea.Model(under)})
	builds := 0
	openChoiceMenu(t, m, &builds)
	pumpAll(t, m, displayengine.PickChoiceMsg{Msg: choiceMsg{}})
	if !received(under) || received(editor) {
		t.Errorf("dialog got it %v, screen got it %v; want the dialog only", received(under), received(editor))
	}
	if builds != 1 {
		t.Errorf("%d rebuilds; want 1", builds)
	}
}

// TestPickChoiceAfterMenuClosed checks a pick arriving after its menu has
// closed goes to the dialog now on top, not the one under it.
func TestPickChoiceAfterMenuClosed(t *testing.T) {
	m, _ := iconModel(t)
	under, top := &fakeScreen{id: "under"}, &fakeScreen{id: "top"}
	pumpAll(t, m, displayengine.ShowDialogMsg{Dialog: tea.Model(under)})
	pumpAll(t, m, displayengine.ShowDialogMsg{Dialog: tea.Model(top)})
	pumpAll(t, m, displayengine.PickChoiceMsg{Msg: choiceMsg{}})
	if !received(top) || received(under) {
		t.Errorf("top got it %v, under got it %v; want the top dialog only", received(top), received(under))
	}
}

// TestPickChoiceKeepsOriginSpinning checks a pick spins the row the menu
// came from again, as the pick's handler may stop it, and that once a
// dialog closes a later pick doesn't.
func TestPickChoiceKeepsOriginSpinning(t *testing.T) {
	m, _ := iconModel(t)
	spins := 0
	m.spinOrigin(&displayengine.HitRegion{ID: "row", Spin: func() { spins++ }})
	builds := 0
	openChoiceMenu(t, m, &builds)
	pumpAll(t, m, displayengine.PickChoiceMsg{Msg: choiceMsg{}})
	if spins != 2 {
		t.Errorf("%d spins; want 2, the open and the pick", spins)
	}
	pumpAll(t, m, displayengine.CloseDialogMsg{})
	openChoiceMenu(t, m, &builds)
	pumpAll(t, m, displayengine.PickChoiceMsg{Msg: choiceMsg{}})
	if spins != 2 {
		t.Errorf("%d spins after the menu closed; want still 2", spins)
	}
}
