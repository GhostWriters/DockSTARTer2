package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/displayengine"
)

// TestRightClickOpensMenu checks a right-click on a region that doesn't
// handle its own (the status bar title, a dialog's button and its close
// icon) opens the context menu and leaves the region's left-click action
// undone: the dialog under it stays open.
func TestRightClickOpensMenu(t *testing.T) {
	// The status bar's click handler, as the program installs it.
	displayengine.SetHeaderUpdateHook(headerUpdate)
	for _, id := range []string{displayengine.IDHeaderTitle, "btn-cancel", displayengine.IDTitleWidgetClose} {
		m, _ := iconModel(t)
		pumpAll(t, m, ShowGlobalFlagsMsg{})
		flags, ok := m.dialog.(*FlagsToggleDialog)
		if !ok {
			t.Fatalf("dialog %T; want the flags dialog", m.dialog)
		}
		r := region(t, m, id)
		if r.RightClick {
			t.Errorf("%s: region handles its own right-click", id)
		}
		click(t, m, r.X+1, r.Y, tea.MouseRight)
		if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
			t.Errorf("%s: dialog %T after a right-click; want the context menu", id, m.dialog)
			continue
		}
		if len(m.dialogStack) != 1 || m.dialogStack[0] != flags {
			t.Errorf("%s: %d dialogs under the menu; want the flags dialog, still open", id, len(m.dialogStack))
		}
	}
}

// TestRightClickReachesRows checks a menu row still gets its right-click: its
// region says so, and the click opens a menu over the dialog without acting
// on the row.
func TestRightClickReachesRows(t *testing.T) {
	m, _ := iconModel(t)
	pumpAll(t, m, ShowGlobalFlagsMsg{})
	flags, ok := m.dialog.(*FlagsToggleDialog)
	if !ok {
		t.Fatalf("dialog %T; want the flags dialog", m.dialog)
	}
	r := region(t, m, "item-")
	if !r.RightClick {
		t.Fatalf("%s: a menu row's region doesn't take its right-click", r.ID)
	}
	click(t, m, r.X+1, r.Y, tea.MouseRight)
	if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok || len(m.dialogStack) != 1 || m.dialogStack[0] != flags {
		t.Errorf("dialog %T over %d after right-clicking a row; want its menu over the flags dialog", m.dialog, len(m.dialogStack))
	}
}

// TestRightClickConsoleInput checks a right-click on the console's command
// input opens the input's own menu, titled as the box is, with its
// clipboard items, as other inputs' do.
func TestRightClickConsoleInput(t *testing.T) {
	m, _ := iconModel(t)
	m.panel.PanelMode = "console"
	pumpAll(t, m, displayengine.TogglePanelMsg{})
	r := region(t, m, displayengine.IDConsoleInput)
	if !r.RightClick {
		t.Fatal("the console input's region doesn't take its right-click")
	}
	click(t, m, r.X+2, r.Y+1, tea.MouseRight)
	menu, ok := m.dialog.(*displayengine.ContextMenuModel)
	if !ok {
		t.Fatalf("dialog %T after right-clicking the console input; want its menu", m.dialog)
	}
	if view := ansi.Strip(menu.ViewString()); !strings.Contains(view, "Command") || !strings.Contains(view, "Clipboard") {
		t.Errorf("want the input's menu, titled Command, with its Clipboard items:\n%s", view)
	}
}
