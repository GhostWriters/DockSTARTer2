package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/version"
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

// rowsModel returns an app on a page with rows in a section, as the main menu has, and
// that section.
func rowsModel(t *testing.T) (*AppModel, *displayengine.MenuModel) {
	t.Helper()
	displayengine.SetHeaderUpdateHook(headerUpdate)
	m, _ := iconModel(t)
	optionsIconItems = func(string) []displayengine.MenuItem { return SessionFlagsItems() }
	rows := displayengine.NewMenuModel("rows", "Rows", "", []displayengine.MenuItem{{Tag: "Row One"}, {Tag: "Row Two"}})
	rows.SetSubMenuMode(true)
	rows.SetButtons([]displayengine.ButtonDef{})
	page := displayengine.NewMenuModel("page", "Page", "", nil)
	page.SetButtons([]displayengine.ButtonDef{{Label: "OK", ZoneID: "btn-ok"}})
	page.AddContentSection(rows)
	pumpAll(t, m, NavigateMsg{Screen: page})
	return m, rows
}

// TestMenuKeyMatchesRightClick checks the menu key opens the menu that a right-click on
// what has the focus does, on the status bar, in the log panel and in a dialog, but beside
// that instead of over it.
func TestMenuKeyMatchesRightClick(t *testing.T) {
	bar := func(f displayengine.HeaderFocus) func(*AppModel) {
		return func(m *AppModel) { m.setHeaderFocus(f) }
	}
	openPanel := func(m *AppModel) {
		m.panel.PanelMode = "console"
		pumpAll(t, m, displayengine.TogglePanelMsg{})
		m.setPanelFocus(true)
	}
	for _, tt := range []struct {
		name  string
		focus func(*AppModel)
		id    string // the region that has the focus then
		want  string // what its menu has
	}{
		{"icon", bar(displayengine.HeaderFocusSettings), displayengine.IDHeaderSettings, "Options"},
		{"hostname", bar(displayengine.HeaderFocusHostname), displayengine.IDHeaderHostname, "Hostname"},
		{"flags", bar(displayengine.HeaderFocusFlags), displayengine.IDHeaderFlags, "VERBOSE"},
		{"title", bar(displayengine.HeaderFocusTitle), displayengine.IDHeaderTitle, "Site"},
		{"app version", bar(displayengine.HeaderFocusApp), displayengine.IDAppVersion, "Update " + version.ApplicationName},
		{"template version", bar(displayengine.HeaderFocusTmpl), displayengine.IDTmplVersion, "Update Templates"},
		{"closed panel", func(m *AppModel) { m.setPanelFocus(true) }, displayengine.IDPanelToggle, "Expand Log Panel"},
		{"open panel", openPanel, displayengine.IDPanelToggle, "Collapse Log Panel"},
		{"panel's title bar", func(m *AppModel) { openPanel(m); m.setPanelTitleFocus(true) }, displayengine.IDPanelResizeUp, "Console Panel"},
		{"Command box", func(m *AppModel) { openPanel(m); m.panel.FocusInput() }, displayengine.IDConsoleInput, "Clipboard"},
		{"page's row", func(*AppModel) {}, "item-rows-0", "Row One"},
		{"flags dialog's first box", func(m *AppModel) { pumpAll(t, m, ShowGlobalFlagsMsg{}) }, "item-" + flagsLevelsID + "-0", "VERBOSE"},
		{"flags dialog's second box", func(m *AppModel) {
			pumpAll(t, m, ShowGlobalFlagsMsg{})
			pumpAll(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
		}, "item-list_panel-0", "Turn On YES"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := rowsModel(t)
			tt.focus(m)
			menu := func(how string) string {
				t.Helper()
				d, ok := m.dialog.(*displayengine.ContextMenuModel)
				if !ok {
					t.Fatalf("%s: dialog %T; want a context menu", how, m.dialog)
				}
				return ansi.Strip(d.ViewString())
			}
			r := region(t, m, tt.id) // draws the frame the key is pressed on
			pumpAll(t, m, tea.KeyPressMsg{Code: tea.KeyF3})
			byKey := menu("F3")
			bottom := r.Y + r.Height
			if onStatusBar(r.ID) {
				bottom = min(bottom, m.backdrop.ChromeHeight()-1) // the bar's border may be covered
			}
			if box := region(t, m, "ctxmenu.bg"); box.Y < bottom && r.Y < box.Y+box.Height {
				t.Errorf("F3's menu, %d rows from row %d, covers its item from row %d to %d", box.Height, box.Y, r.Y, bottom-1)
			}
			pumpAll(t, m, displayengine.CloseDialogMsg{})
			click(t, m, r.X, r.Y, tea.MouseRight)
			if byMouse := menu("right-click"); byKey != byMouse || !strings.Contains(byKey, tt.want) {
				t.Errorf("F3 opens:\n%s\na right-click:\n%s\nwant the same, with %q", byKey, byMouse, tt.want)
			}
		})
	}
}

// TestHelpKeySpinsFocusOnly checks help spins the item that has the focus: the page's row,
// or the status bar's item without it, and nothing under a question.
func TestHelpKeySpinsFocusOnly(t *testing.T) {
	for _, tt := range []struct {
		name      string
		focus     func(*AppModel)
		row, icon bool // which spins
	}{
		{"row", func(*AppModel) {}, true, false},
		{"icon", func(m *AppModel) { m.setHeaderFocus(displayengine.HeaderFocusSettings) }, false, true},
		{"question", func(m *AppModel) { pumpAll(t, m, ConfirmQuitMsg{}) }, false, false},
	} {
		m, rows := rowsModel(t)
		tt.focus(m)
		_ = m.View() // the frame the key is pressed on
		pumpAll(t, m, tea.KeyPressMsg{Code: tea.KeyF1})
		if _, ok := m.dialog.(*HelpDialogModel); !ok {
			t.Fatalf("%s: dialog %T; want help", tt.name, m.dialog)
		}
		if row, icon := rows.IsProcessing(), m.backdrop.Header.Spinning(displayengine.HeaderFocusSettings); row != tt.row || icon != tt.icon {
			t.Errorf("%s: row spinning %v, icon %v; want %v, %v", tt.name, row, icon, tt.row, tt.icon)
		}
	}
}
