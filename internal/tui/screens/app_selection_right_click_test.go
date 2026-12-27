package screens

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/displayengine"
)

// testAppSelect returns App Select with a list of the apps in bases, which the files have
// as in apps.
func testAppSelect(t *testing.T, apps map[string]appState, bases ...string) *AppSelectionScreen {
	t.Helper()
	s := NewAppSelectionScreen(testConfig(), false, "local")
	s.SetSize(120, 40)
	s.SetFocused(true)
	send(t, s, appSelectLoadedMsg{apps: apps, rows: appRows(t.Context(), apps, bases)})
	s.SetFocusedItem(displayengine.FocusList)
	return s
}

// rowOf returns the index of app's row.
func rowOf(t *testing.T, s *AppSelectionScreen, app string) int {
	t.Helper()
	for i, it := range s.GetItems() {
		if it.IsCheckbox && it.Metadata["appName"] == app {
			return i
		}
	}
	t.Fatalf("no row for %s", app)
	return -1
}

// TestAppSelectRightClickKeepsFocus checks right-clicking another row's checkbox opens a
// menu about that checkbox, its toggle first, and that the menu and its toggle leave the
// selection and the active column where they were.
func TestAppSelectRightClickKeepsFocus(t *testing.T) {
	s := testAppSelect(t, map[string]appState{"PLEX": {added: true}, "SONARR": {added: true}}, "PLEX", "SONARR")
	s.Select(0)
	s.SetActiveColumn(displayengine.ColAdd)
	row := rowOf(t, s, "SONARR")
	check := func(when string) {
		t.Helper()
		if s.Index() != 0 || s.ActiveColumn() != displayengine.ColAdd {
			t.Errorf("%s: on row %d, column %v; want row 0, column Add", when, s.Index(), s.ActiveColumn())
		}
	}
	for _, tt := range []struct{ sfx, title, first string }{
		{"-enable", "Enable/Disable Sonarr", "Enable Sonarr"},
		{"-add", "Add/Remove Sonarr", "Remove Sonarr"},
	} {
		show := only[displayengine.ShowDialogMsg](t, send(t, s, displayengine.LayerHitMsg{
			ID: "item-app-select-" + string(rune('0'+row)) + tt.sfx, Button: tea.MouseRight}))
		view := ansi.Strip(show.Dialog.(*displayengine.ContextMenuModel).ViewString())
		if !strings.Contains(view, tt.title) {
			t.Errorf("%s: menu not titled %q:\n%s", tt.sfx, tt.title, view)
		}
		if at, rename := strings.Index(view, tt.first), strings.Index(view, "Rename Instance"); at < 0 || at > rename {
			t.Errorf("%s: %q not first, before Rename Instance:\n%s", tt.sfx, tt.first, view)
		}
		check(tt.sfx)
	}
	if got := s.menuLabel(s.GetItems()[row]); got != "Add/Remove Sonarr" {
		t.Errorf("after the menu, label %q; want the active column's, Add/Remove Sonarr", got)
	}

	for _, it := range s.contextMenu(row) {
		if it.Label == "Enable Sonarr" {
			only[displayengine.CloseDialogMsg](t, do(t, s, it.Action))
		}
	}
	if got := s.GetItems()[row]; !got.Enabled || !got.Checked {
		t.Errorf("Enable Sonarr: enabled %v, added %v; want both", got.Enabled, got.Checked)
	}
	check("after Enable")
}

// TestAppSelectHeaderMenu checks a group header's menu starts with entering its instances,
// and offers no Enable or Disable, which a header can't do.
func TestAppSelectHeaderMenu(t *testing.T) {
	s := testAppSelect(t, map[string]appState{"RADARR": {added: true}, "RADARR__4K": {added: true}}, "RADARR")
	items := s.contextMenu(0)
	if len(items) == 0 || items[0].Label != "Enter Instance List" {
		t.Fatalf("items %+v; want Enter Instance List first", items)
	}
	for _, it := range items {
		if strings.HasPrefix(it.Label, "Enable ") || strings.HasPrefix(it.Label, "Disable ") {
			t.Errorf("header menu offers %q", it.Label)
		}
	}
	s.toggle(0, displayengine.ColExpand)
	if s.Index() != 1 {
		t.Errorf("on row %d after entering the list; want 1, the first instance", s.Index())
	}
}

// TestAppSelectInstances checks unticking an app and adding a named instance of it both
// apply, the app's own row staying in the group, and that the group goes away once the
// instance is unticked again.
func TestAppSelectInstances(t *testing.T) {
	s := testAppSelect(t, map[string]appState{"RADARR": {added: true, enabled: true}}, "PLEX", "RADARR")
	s.toggle(rowOf(t, s, "RADARR"), displayengine.ColAdd)
	s.toggle(rowOf(t, s, "RADARR"), displayengine.ColExpand)
	s.addInstance("RADARR")
	if !s.HasUnsavedChanges() {
		t.Error("a name being typed doesn't count as a change")
	}
	for _, key := range []tea.KeyPressMsg{{Code: '4', Text: "4"}, {Code: 'k', Text: "k"}, {Code: tea.KeyEnter}} {
		send(t, s, key)
	}
	c := s.changes()
	if len(c.remove) != 1 || c.remove[0].name != "RADARR" || len(c.enable) != 1 || c.enable[0].name != "RADARR__4K" {
		t.Errorf("changes %+v; want RADARR removed and RADARR__4K enabled", c)
	}
	s.toggle(rowOf(t, s, "RADARR__4K"), displayengine.ColAdd)
	s.tidy("")
	if row := s.GetItems()[rowOf(t, s, "RADARR")]; row.IsSubItem || row.Checked {
		t.Errorf("row %+v; want RADARR's own, still unticked, without a group", row)
	}
}

// TestAppSelectEmpty checks keys on an empty list do nothing.
func TestAppSelectEmpty(t *testing.T) {
	s := testAppSelect(t, nil)
	for _, code := range []rune{tea.KeyDown, tea.KeyUp, tea.KeyPgDown, tea.KeyHome, tea.KeyEnd, tea.KeySpace, tea.KeyF2} {
		send(t, s, tea.KeyPressMsg{Code: code})
	}
	_ = s.ViewString()
}
