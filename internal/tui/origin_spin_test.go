package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
)

// spinMenu shows a three-row menu dialog and returns it.
func spinMenu(t *testing.T, m *AppModel) *displayengine.MenuModel {
	t.Helper()
	items := []displayengine.MenuItem{{Tag: "One", Help: "Help for one"}, {Tag: "Two", Help: "Help for two"}, {Tag: "Three", Help: "Help for three"}}
	menu := displayengine.NewMenuModel("spin", "Spin", "", items)
	menu.SetButtons([]displayengine.ButtonDef{{Label: "OK", ZoneID: "btn-ok"}})
	pumpAll(t, m, displayengine.ShowDialogMsg{Dialog: menu})
	if m.dialog != menu {
		t.Fatalf("dialog %T; want the menu", m.dialog)
	}
	return menu
}

// TestRightClickSpinsMenuRow checks a menu row spins while its own context
// menu is up, on into the help that menu's Help opens, the row's, as F1
// gives, and stops once help closes.
func TestRightClickSpinsMenuRow(t *testing.T) {
	m, _ := iconModel(t)
	menu := spinMenu(t, m)
	row := region(t, m, "item-spin-1")
	click(t, m, row.X+1, row.Y, tea.MouseRight)
	if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok || !menu.IsProcessing() {
		t.Fatalf("dialog %T, row spinning %v; want its menu up and the row spinning", m.dialog, menu.IsProcessing())
	}
	var helpRow displayengine.HitRegion
	_ = m.View()
	for _, r := range m.hitRegions {
		if strings.HasPrefix(r.ID, "ctxmenu.item-") && r.Label == "Help" {
			helpRow = r
		}
	}
	if helpRow.ID == "" {
		t.Fatal("no Help in the row's menu")
	}
	click(t, m, helpRow.X+1, helpRow.Y, tea.MouseLeft)
	help, ok := m.dialog.(*HelpDialogModel)
	if !ok || !menu.IsProcessing() {
		t.Fatalf("dialog %T, row spinning %v; want help up and the row spinning", m.dialog, menu.IsProcessing())
	}
	if view := ansi.Strip(help.ViewString()); !strings.Contains(view, "Help for two") {
		t.Errorf("help lacks the row's own text:\n%s", view)
	}
	pumpAll(t, m, displayengine.CloseDialogMsg{})
	if m.dialog != menu || menu.IsProcessing() {
		t.Errorf("dialog %T, row spinning %v; want the menu back, still", m.dialog, menu.IsProcessing())
	}
}

// TestRightClickSpinsMenuButton checks a menu's button spins while its
// context menu is up and stops on a click outside it.
func TestRightClickSpinsMenuButton(t *testing.T) {
	m, _ := iconModel(t)
	menu := spinMenu(t, m)
	var btn displayengine.HitRegion
	_ = m.View()
	for _, r := range m.hitRegions {
		if strings.HasPrefix(r.ID, "spin.") && r.Spin != nil {
			btn = r
		}
	}
	if btn.ID == "" {
		t.Fatal("no button region that spins")
	}
	click(t, m, btn.X+1, btn.Y, tea.MouseRight)
	if !menu.IsProcessing() {
		t.Fatalf("button %s doesn't spin with its menu up", btn.ID)
	}
	click(t, m, m.width-2, m.height-6, tea.MouseLeft)
	if m.dialog != menu || menu.IsProcessing() {
		t.Errorf("dialog %T, spinning %v after clicking outside; want the menu back, still", m.dialog, menu.IsProcessing())
	}
}

// TestHelpKeySpinsFocusedRow checks F1 spins the row with the focus while
// its help is up.
func TestHelpKeySpinsFocusedRow(t *testing.T) {
	m, _ := iconModel(t)
	menu := spinMenu(t, m)
	_ = m.View() // the frame the key is pressed on
	pumpAll(t, m, tea.KeyPressMsg{Code: tea.KeyF1})
	if _, ok := m.dialog.(*HelpDialogModel); !ok || !menu.IsProcessing() {
		t.Fatalf("dialog %T, row spinning %v; want help up and the row spinning", m.dialog, menu.IsProcessing())
	}
	pumpAll(t, m, displayengine.CloseDialogMsg{})
	if menu.IsProcessing() {
		t.Error("the row still spins after help closed")
	}
}

// TestRightClickSpinsStatusBarItems checks the status bar's title and
// versions spin while their context menu is up.
func TestRightClickSpinsStatusBarItems(t *testing.T) {
	for id, item := range map[string]displayengine.HeaderFocus{
		displayengine.IDHeaderTitle:    displayengine.HeaderFocusTitle,
		displayengine.IDAppVersion:     displayengine.HeaderFocusApp,
		displayengine.IDTmplVersion:    displayengine.HeaderFocusTmpl,
		displayengine.IDHeaderHostname: displayengine.HeaderFocusHostname,
	} {
		m, _ := iconModel(t)
		h := m.backdrop.Header
		r := region(t, m, id)
		click(t, m, r.X+1, r.Y, tea.MouseRight)
		if !h.Spinning(item) {
			t.Errorf("%s doesn't spin with its menu up", id)
		}
		pumpAll(t, m, displayengine.CloseDialogMsg{})
		if h.Spinning(item) {
			t.Errorf("%s still spins after its menu closed", id)
		}
	}
}

// spinnersOn turns spinners on for the test; they're off by default.
func spinnersOn(t *testing.T) {
	t.Helper()
	was := displayengine.CurrentConfig()
	apply := func(conf config.AppConfig) {
		conf.Appearance.ApplyToConsole()
		displayengine.InitStyles(conf)
	}
	t.Cleanup(func() { apply(was) })
	conf := was
	on := conf.Appearance.Ptr("local")
	on.Spinner, on.SpinnerSpeed, on.RefreshRate = true, 100, 100
	apply(conf)
}

// TestDialogSpinnersDraw checks a right-clicked row and button of a dialog
// built from sections, the flags dialog, draw their spinner, animate it,
// and draw as before once the menu closes.
func TestDialogSpinnersDraw(t *testing.T) {
	spinnersOn(t)
	for _, id := range []string{"item-flags_level_panel-0", "btn-cancel"} {
		m, _ := iconModel(t)
		pumpAll(t, m, ShowGlobalFlagsMsg{})
		flags, ok := m.dialog.(*FlagsToggleDialog)
		if !ok {
			t.Fatalf("dialog %T; want the flags dialog", m.dialog)
		}
		draw := func() string { _ = m.View(); return ansi.Strip(flags.ViewString()) }
		before := draw()
		r := region(t, m, id)
		click(t, m, r.X+1, r.Y, tea.MouseRight)
		spun := draw()
		if spun == before {
			t.Errorf("%s: no spinner drawn with its menu up", id)
		}
		m.Update(globalTickMsg{time: time.Now().Add(time.Second)})
		if draw() == spun {
			t.Errorf("%s: the spinner doesn't animate", id)
		}
		pumpAll(t, m, displayengine.CloseDialogMsg{})
		if after := draw(); after != before {
			t.Errorf("%s: still drawn spinning after its menu closed:\n%s", id, after)
		}
	}
}

// TestRightClickMovesStatusBarSpin checks right-clicking one status bar
// item while another's menu is up moves the spin to it.
func TestRightClickMovesStatusBarSpin(t *testing.T) {
	displayengine.SetHeaderUpdateHook(headerUpdate)
	m, _ := iconModel(t)
	h := m.backdrop.Header
	app := region(t, m, displayengine.IDAppVersion)
	tmpl := region(t, m, displayengine.IDTmplVersion)
	click(t, m, app.X+1, app.Y, tea.MouseRight)
	click(t, m, tmpl.X+1, tmpl.Y, tea.MouseRight)
	if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
		t.Fatalf("dialog %T; want the second menu", m.dialog)
	}
	if h.Spinning(displayengine.HeaderFocusApp) || !h.Spinning(displayengine.HeaderFocusTmpl) {
		t.Errorf("app spinning %v, templates %v; want only the templates", h.Spinning(displayengine.HeaderFocusApp), h.Spinning(displayengine.HeaderFocusTmpl))
	}
}

// TestStatusBarSpinStopsOnClose checks a status bar item stops spinning as
// what it opened closes, by every way of closing it, with no tick between.
func TestStatusBarSpinStopsOnClose(t *testing.T) {
	displayengine.SetHeaderUpdateHook(headerUpdate)
	for name, closeIt := range map[string]func(m *AppModel){
		"Esc": func(m *AppModel) { pumpAll(t, m, tea.KeyPressMsg{Code: tea.KeyEscape}) },
		"click outside": func(m *AppModel) {
			click(t, m, m.width-2, m.height-6, tea.MouseLeft)
		},
		"help from the menu": func(m *AppModel) {
			pumpAll(t, m, displayengine.TriggerHelpMsg{})
			if _, ok := m.dialog.(*HelpDialogModel); !ok || !m.backdrop.Header.Spinning(displayengine.HeaderFocusApp) {
				t.Errorf("dialog %T; want help up, the version spinning", m.dialog)
			}
			pumpAll(t, m, displayengine.CloseDialogMsg{})
		},
	} {
		m, _ := iconModel(t)
		app := region(t, m, displayengine.IDAppVersion)
		click(t, m, app.X+1, app.Y, tea.MouseRight)
		if !m.backdrop.Header.Spinning(displayengine.HeaderFocusApp) {
			t.Fatalf("%s: the version doesn't spin with its menu up", name)
		}
		closeIt(m)
		if m.dialog != nil || m.backdrop.Header.Spinning(displayengine.HeaderFocusApp) {
			t.Errorf("%s: dialog %T, version spinning %v; want both gone", name, m.dialog, m.backdrop.Header.Spinning(displayengine.HeaderFocusApp))
		}
	}

	// A dialog an item opens: its button closes it.
	m, _ := iconModel(t)
	flags := region(t, m, displayengine.IDHeaderFlags)
	click(t, m, flags.X, flags.Y, tea.MouseLeft)
	if _, ok := m.dialog.(*FlagsToggleDialog); !ok || !m.backdrop.Header.Spinning(displayengine.HeaderFocusFlags) {
		t.Fatalf("dialog %T; want the flags dialog, the flags spinning", m.dialog)
	}
	cancel := region(t, m, "btn-cancel")
	click(t, m, cancel.X+1, cancel.Y, tea.MouseLeft)
	if m.dialog != nil || m.backdrop.Header.Spinning(displayengine.HeaderFocusFlags) {
		t.Errorf("Cancel: dialog %T, flags spinning %v; want both gone", m.dialog, m.backdrop.Header.Spinning(displayengine.HeaderFocusFlags))
	}
}

// TestSpinningItemKeepsSpin checks an item already spinning for the dialog
// it opened, the flags for theirs, keeps spinning once a context menu or
// help opened over that dialog closes.
func TestSpinningItemKeepsSpin(t *testing.T) {
	displayengine.SetHeaderUpdateHook(headerUpdate)
	m, _ := iconModel(t)
	h := m.backdrop.Header
	flags := region(t, m, displayengine.IDHeaderFlags)
	click(t, m, flags.X, flags.Y, tea.MouseLeft)
	dialog, ok := m.dialog.(*FlagsToggleDialog)
	if !ok || !h.Spinning(displayengine.HeaderFocusFlags) {
		t.Fatalf("dialog %T; want the flags dialog, the flags spinning", m.dialog)
	}
	click(t, m, flags.X, flags.Y, tea.MouseRight)
	if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
		t.Fatalf("dialog %T; want the flags' menu over their dialog", m.dialog)
	}
	pumpAll(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.dialog != dialog || !h.Spinning(displayengine.HeaderFocusFlags) {
		t.Errorf("menu closed: dialog %T, flags spinning %v; want the flags dialog, the flags spinning", m.dialog, h.Spinning(displayengine.HeaderFocusFlags))
	}
	_ = m.View()
	pumpAll(t, m, tea.KeyPressMsg{Code: tea.KeyF1})
	if _, ok := m.dialog.(*HelpDialogModel); !ok {
		t.Fatalf("dialog %T; want help", m.dialog)
	}
	pumpAll(t, m, displayengine.CloseDialogMsg{})
	if m.dialog != dialog || !h.Spinning(displayengine.HeaderFocusFlags) {
		t.Errorf("help closed: dialog %T, flags spinning %v; want the flags dialog, the flags spinning", m.dialog, h.Spinning(displayengine.HeaderFocusFlags))
	}
}

// TestGlobalMenuHelpIsAutomatic checks the global menu's Help, for a part
// of a menu with no help of its own, a button without any, gives the
// menu's page help, and leaves the focus where it was.
func TestGlobalMenuHelpIsAutomatic(t *testing.T) {
	m, _ := iconModel(t)
	menu := spinMenu(t, m)
	menu.SetHelpPageText("Page help for spin")
	menu.Select(2)
	btn := region(t, m, "spin.btn-ok")
	if btn.Help != nil {
		t.Fatal("the button has help set by hand")
	}
	click(t, m, btn.X+1, btn.Y, tea.MouseRight)
	if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
		t.Fatalf("dialog %T; want the global menu", m.dialog)
	}
	var helpRow displayengine.HitRegion
	_ = m.View()
	for _, r := range m.hitRegions {
		if strings.HasPrefix(r.ID, "ctxmenu.item-") && r.Label == "Help" {
			helpRow = r
		}
	}
	click(t, m, helpRow.X+1, helpRow.Y, tea.MouseLeft)
	help, ok := m.dialog.(*HelpDialogModel)
	if !ok {
		t.Fatalf("dialog %T; want help", m.dialog)
	}
	if view := ansi.Strip(help.ViewString()); !strings.Contains(view, "Page help for spin") {
		t.Errorf("help lacks the menu's page help:\n%s", view)
	}
	if menu.Index() != 2 {
		t.Errorf("cursor on %d; want 2, where it was", menu.Index())
	}
}

// TestRightClickKeepsFocus checks right-clicking a row other than the
// selected one leaves the selection where it was once its menu closes, in a
// plain menu and in the flags dialog's unfocused section.
func TestRightClickKeepsFocus(t *testing.T) {
	plain := displayengine.NewMenuModel("keep", "Keep", "", []displayengine.MenuItem{{Tag: "One", Help: "Help for one"}, {Tag: "Two", Help: "Help for two"}})
	m, _ := iconModel(t)
	pumpAll(t, m, displayengine.ShowDialogMsg{Dialog: plain})
	focused := plain.GetFocusedItem()
	row := region(t, m, "item-keep-1")
	click(t, m, row.X+1, row.Y, tea.MouseRight)
	if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
		t.Fatalf("plain: dialog %T; want the row's menu", m.dialog)
	}
	click(t, m, m.width-2, m.height-6, tea.MouseLeft)
	if plain.Index() != 0 || plain.GetFocusedItem() != focused {
		t.Errorf("plain: on row %d, focus %v; want row 0, focus %v, as before", plain.Index(), plain.GetFocusedItem(), focused)
	}

	m, _ = iconModel(t)
	pumpAll(t, m, ShowGlobalFlagsMsg{})
	d := m.dialog.(*FlagsToggleDialog)
	section := d.outer.GetFocusedSection()
	target := "item-list_panel-1"
	if d.outer.GetContentSections()[section] == displayengine.Content(d.list) {
		target = "item-" + flagsLevelsID + "-0"
	}
	listRow := d.list.Index()
	row = region(t, m, target)
	click(t, m, row.X+1, row.Y, tea.MouseRight)
	if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
		t.Fatalf("sections: dialog %T; want the row's menu", m.dialog)
	}
	click(t, m, m.width-2, m.height-6, tea.MouseLeft)
	if d.outer.GetFocusedSection() != section || d.list.Index() != listRow {
		t.Errorf("sections: section %d, row %d; want section %d, row %d, as before", d.outer.GetFocusedSection(), d.list.Index(), section, listRow)
	}
}

// TestHostnameKeyboardHelp checks the keyboard reaches the hostname, the
// stop after the System Menu, where F1 gives its help and Enter does
// nothing.
func TestHostnameKeyboardHelp(t *testing.T) {
	m, _ := iconModel(t)
	h := m.backdrop.Header
	h.SetFocus(displayengine.FirstHeaderFocus())
	pumpAll(t, m, tea.KeyPressMsg{Code: tea.KeyRight})
	if h.GetFocus() != displayengine.HeaderFocusHostname {
		t.Fatalf("focus %v after the System Menu; want the hostname", h.GetFocus())
	}
	pumpAll(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.dialog != nil || h.GetFocus() != displayengine.HeaderFocusHostname {
		t.Errorf("Enter opened %T, focus %v; want nothing, focus kept", m.dialog, h.GetFocus())
	}
	_ = m.View() // the frame the key is pressed on
	pumpAll(t, m, tea.KeyPressMsg{Code: tea.KeyF1})
	help, ok := m.dialog.(*HelpDialogModel)
	if !ok {
		t.Fatalf("dialog %T; want help", m.dialog)
	}
	if view := ansi.Strip(help.ViewString()); !strings.Contains(view, "tell windows on different machines apart") {
		t.Errorf("help lacks the hostname's own text:\n%s", view)
	}
	if !h.Spinning(displayengine.HeaderFocusHostname) {
		t.Error("the hostname doesn't spin with its help up")
	}
}
