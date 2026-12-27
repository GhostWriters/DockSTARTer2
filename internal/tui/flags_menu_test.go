package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/version"
)

// flagsMenuItem returns the flags menu's row labeled label.
func flagsMenuItem(t *testing.T, m *AppModel, label string) displayengine.ContextMenuItem {
	t.Helper()
	for _, it := range m.flagsMenuItems(0) {
		if it.Label == label {
			return it
		}
	}
	t.Fatalf("no %s row in the flags menu", label)
	return displayengine.ContextMenuItem{}
}

// TestFlagsMenu checks the flags menu shows the session's flags, a pick
// changes that session's only, and it's all off with the flags dialog open.
func TestFlagsMenu(t *testing.T) {
	a, _ := iconModel(t)
	b := NewAppModel(context.Background(), config.AppConfig{}, "", "ssh", "", nil, &fakeScreen{id: "editor"})

	pumpAll(t, a, toggleSessionFlagMsg{"FORCE"})
	pumpAll(t, a, setSessionVerbosityMsg{2})
	if !a.flags.Force() || a.flags.VerboseLevel() != 2 || b.flags.Force() || b.flags.VerboseLevel() != 0 {
		t.Fatalf("FORCE %v/%v, VERBOSE %d/%d (this session/another); want set in this session only",
			a.flags.Force(), b.flags.Force(), a.flags.VerboseLevel(), b.flags.VerboseLevel())
	}
	if it := flagsMenuItem(t, a, "FORCE"); !it.IsCheckbox || !it.Checked || it.Disabled {
		t.Errorf("FORCE row %+v; want a checked checkbox", it)
	}
	verbose := flagsMenuItem(t, a, "VERBOSE")
	if verbose.SubLabel != verbosityName(2) || len(verbose.SubItems) != len(verbosityLevels) || !verbose.SubItems[2].Checked || !verbose.SubItems[2].IsRadioButton {
		t.Errorf("VERBOSE row %+v; want its levels as radio buttons, level 2 picked", verbose)
	}

	pumpAll(t, a, ShowGlobalFlagsMsg{})
	for _, it := range a.flagsMenuItems(0) {
		if !it.Disabled {
			t.Errorf("%s is on with the flags dialog open", it.Label)
		}
	}
	pumpAll(t, a, toggleSessionFlagMsg{"FORCE"})
	if !a.flags.Force() {
		t.Error("a toggle applied under the flags dialog")
	}
}

// TestSystemMenuFlagsRow checks the System Menu's Flags row is split: its
// label opens the dialog and its arrow the flags. Under another dialog only
// the flags open; with the flags dialog open the row is off.
func TestSystemMenuFlagsRow(t *testing.T) {
	m, _ := iconModel(t)
	optionsIconItems = func(string) []displayengine.MenuItem { return SessionFlagsItems() }
	row := func() displayengine.ContextMenuItem {
		for _, it := range m.optionsIconMenuItems() {
			if it.Label == FlagsItemTag {
				return it
			}
		}
		t.Fatal("no Flags row in the System Menu")
		return displayengine.ContextMenuItem{}
	}
	if it := row(); it.Action == nil || len(it.SubItems) == 0 || it.Disabled {
		t.Errorf("Flags row %+v; want an action and the flags as a submenu", it)
	}
	m.dialog = &fakeScreen{id: "dialog"}
	if it := row(); it.Action != nil || len(it.SubItems) == 0 || it.Disabled {
		t.Errorf("Flags row under a dialog %+v; want only the flags", it)
	}
	m.dialog = nil
	pumpAll(t, m, ShowGlobalFlagsMsg{})
	if it := row(); !it.Disabled {
		t.Error("Flags row is on with the flags dialog open")
	}
}

// TestStatusBarFlagsMenu checks right-clicking the status-bar flags opens
// the Session Flags menu: Flags, for the dialog, and the flags under it.
func TestStatusBarFlagsMenu(t *testing.T) {
	m, _ := iconModel(t)
	cmd := m.showGlobalContextMenu(10, 1, &displayengine.HitRegion{ID: displayengine.IDHeaderFlags})
	show, ok := cmd().(displayengine.ShowDialogMsg)
	if !ok {
		t.Fatal("no menu shown")
	}
	menu, ok := show.Dialog.(interface{ ViewString() string })
	if !ok {
		t.Fatalf("dialog %T; want a context menu", show.Dialog)
	}
	view := ansi.Strip(menu.ViewString())
	for _, want := range []string{"Session Flags", "Flags", "Toggle this session's flags", "YES", "FORCE", "DEBUG", "VERBOSE"} {
		if !strings.Contains(view, want) {
			t.Errorf("menu lacks %q:\n%s", want, view)
		}
	}
}

// TestStatusBarFlagsMenuStaysOpen checks a flag changed from the status-bar
// menu leaves the menu open, redrawn with the change.
func TestStatusBarFlagsMenuStaysOpen(t *testing.T) {
	m, _ := iconModel(t)
	pumpAll(t, m, m.showGlobalContextMenu(10, 1, &displayengine.HitRegion{ID: displayengine.IDHeaderFlags})())
	menu, ok := m.dialog.(*displayengine.ContextMenuModel)
	if !ok {
		t.Fatalf("dialog %T; want the flags menu", m.dialog)
	}
	before := menu.ViewString()
	pumpAll(t, m, toggleSessionFlagMsg{"FORCE"})
	if m.dialog != menu {
		t.Fatal("the menu closed")
	}
	if menu.ViewString() == before {
		t.Error("the menu wasn't redrawn with FORCE on")
	}
}

// TestSystemMenuFlagsRightClick checks right-clicking the System Menu's
// Flags row opens its submenu in that menu, not another menu over it.
func TestSystemMenuFlagsRightClick(t *testing.T) {
	m, _ := iconModel(t)
	optionsIconItems = func(string) []displayengine.MenuItem { return SessionFlagsItems() }
	icon := region(t, m, displayengine.IDHeaderSettings)
	click(t, m, icon.X, icon.Y, tea.MouseRight)
	menu, ok := m.dialog.(*displayengine.ContextMenuModel)
	if !ok {
		t.Fatalf("dialog %T; want the System Menu", m.dialog)
	}
	var row displayengine.HitRegion
	_ = m.View()
	for _, r := range m.hitRegions {
		if strings.HasPrefix(r.ID, "ctxmenu.item-") && r.Label == FlagsItemTag {
			row = r
		}
	}
	if row.ID == "" {
		t.Fatal("no Flags row in the System Menu")
	}
	click(t, m, row.X+1, row.Y, tea.MouseRight)
	if m.dialog != menu {
		t.Fatalf("dialog %T after right-clicking Flags; want the System Menu still", m.dialog)
	}
	region(t, m, "ctxmenu.sub.")
}

// TestStatusBarMenusSpin checks a status-bar item spins while its
// right-click menu is up, stopping when it closes, and the flags spin on
// into the dialog their menu opens.
func TestStatusBarMenusSpin(t *testing.T) {
	m, _ := iconModel(t)
	h := m.backdrop.Header

	icon := region(t, m, displayengine.IDHeaderSettings)
	click(t, m, icon.X, icon.Y, tea.MouseRight)
	if !h.Spinning(displayengine.HeaderFocusSettings) {
		t.Error("the icon doesn't spin with the System Menu up")
	}
	pumpAll(t, m, displayengine.CloseDialogMsg{})
	if h.Spinning(displayengine.HeaderFocusSettings) {
		t.Error("the icon still spins after the System Menu closed")
	}

	flags := region(t, m, displayengine.IDHeaderFlags)
	click(t, m, flags.X, flags.Y, tea.MouseRight)
	if !h.ProcessingBound() {
		t.Error("the flags don't spin with their menu up")
	}
	pumpAll(t, m, displayengine.CloseDialogMsg{})
	if h.ProcessingBound() {
		t.Error("the flags still spin after their menu closed")
	}

	click(t, m, flags.X, flags.Y, tea.MouseRight)
	pumpAll(t, m, displayengine.CloseDialogMsg{})
	pumpAll(t, m, flagsFromMenuMsg{})
	if _, ok := m.dialog.(*FlagsToggleDialog); !ok || !h.ProcessingBound() {
		t.Errorf("dialog %T, flags spinning %v; want the flags dialog, the flags spinning", m.dialog, h.ProcessingBound())
	}
}

// TestStatusBarActivateItems checks a status-bar item's right-click menu
// starts with what a click on it does, and that running it does the click.
func TestStatusBarActivateItems(t *testing.T) {
	m, _ := iconModel(t)
	for _, tt := range []struct{ id, label string }{
		{displayengine.IDHeaderTitle, "Open " + version.ApplicationName + " Site"},
		{displayengine.IDAppVersion, "Update " + version.ApplicationName},
		{displayengine.IDTmplVersion, "Update Templates"},
		{displayengine.IDPanelToggle, "Expand Log Panel"},
	} {
		items := m.globalContextMenuItems(&displayengine.HitRegion{ID: tt.id})
		if got := items[2].Label; got != tt.label {
			t.Errorf("%s: first item %q; want %q", tt.id, got, tt.label)
		}
	}
	if items := m.globalContextMenuItems(&displayengine.HitRegion{ID: displayengine.IDHeaderHostname}); len(items) > 2 && !items[2].IsSeparator && items[2].Label != "Help" {
		t.Errorf("hostname: first item %q; want none, a click does nothing", items[2].Label)
	}
	m.panel.Expanded = true
	if got := m.globalContextMenuItems(&displayengine.HitRegion{ID: displayengine.IDPanelToggle})[2].Label; got != "Collapse Log Panel" {
		t.Errorf("expanded panel: first item %q; want Collapse Log Panel", got)
	}
	m.panel.Expanded = false

	displayengine.SetHeaderUpdateHook(headerUpdate)
	pumpAll(t, m, regionActivateMsg{ID: displayengine.IDHeaderFlags})
	if _, ok := m.dialog.(*FlagsToggleDialog); !ok {
		t.Errorf("activating the flags opened %T; want the flags dialog, as a click does", m.dialog)
	}
}

// TestStatusBarItemsWhileAwaiting checks that while a confirm waits for its
// answer, the site item stays on, as clicking the title does, and the
// version items, whose dialogs would answer it, are off.
func TestStatusBarItemsWhileAwaiting(t *testing.T) {
	m, _ := iconModel(t)
	pumpAll(t, m, ShowConfirmDialogMsg{Title: "Sure?", Question: "Sure?"})
	for _, tt := range []struct {
		id  string
		off bool
	}{
		{displayengine.IDHeaderTitle, false},
		{displayengine.IDAppVersion, true},
		{displayengine.IDTmplVersion, true},
	} {
		if got := m.globalContextMenuItems(&displayengine.HitRegion{ID: tt.id})[2].Disabled; got != tt.off {
			t.Errorf("%s: disabled %v; want %v", tt.id, got, tt.off)
		}
	}
}
