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
