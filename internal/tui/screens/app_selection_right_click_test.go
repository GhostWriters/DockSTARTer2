package screens

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/displayengine"
)

// TestAppSelectRightClickKeepsFocus checks right-clicking another row's
// checkbox opens a menu about that checkbox's action, with that toggle first,
// and that the menu and its toggle leave the selection and the active column
// where they were.
func TestAppSelectRightClickKeepsFocus(t *testing.T) {
	row := func(app string) displayengine.MenuItem {
		return displayengine.MenuItem{Tag: app, IsCheckbox: true, Checked: true, Selectable: true, BaseApp: strings.ToLower(app),
			Metadata: map[string]string{"appName": app}}
	}
	s := &AppSelectionScreen{}
	s.menu = displayengine.NewMenuModel("app-select", "", "", []displayengine.MenuItem{row("Plex"), row("Sonarr")})
	s.menu.SetCheckboxMode(true)
	s.menu.SetContextMenuFunc(s.contextMenuHandler)
	s.menu.SetItemLabelFunc(s.menuLabel)
	s.menu.SetActiveColumn(displayengine.ColAdd)

	for _, tt := range []struct{ sfx, title, first string }{
		{"-enable", "Enable/Disable Sonarr", "Enable Sonarr"},
		{"-add", "Add/Remove Sonarr", "Remove Sonarr"},
	} {
		cmd, handled := s.updateInterceptor(displayengine.LayerHitMsg{ID: "item-app-select-1" + tt.sfx, Button: tea.MouseRight}, s.menu)
		if !handled || cmd == nil {
			t.Fatalf("%s: right-click not handled", tt.sfx)
		}
		show, ok := cmd().(displayengine.ShowDialogMsg)
		if !ok {
			t.Fatalf("%s: no menu", tt.sfx)
		}
		cm := show.Dialog.(*displayengine.ContextMenuModel)
		view := ansi.Strip(cm.ViewString())
		if !strings.Contains(view, tt.title) {
			t.Errorf("%s: menu not titled %q:\n%s", tt.sfx, tt.title, view)
		}
		if at, rename := strings.Index(view, tt.first), strings.Index(view, "Rename Instance"); at < 0 || at > rename {
			t.Errorf("%s: %q not first, before Rename Instance:\n%s", tt.sfx, tt.first, view)
		}
		if s.menu.Index() != 0 || s.menu.ActiveColumn() != displayengine.ColAdd {
			t.Errorf("%s: on row %d, column %v; want row 0, column Add, as before", tt.sfx, s.menu.Index(), s.menu.ActiveColumn())
		}
	}
	if got := s.menuLabel(s.menu.GetItems()[1]); got != "Add/Remove Sonarr" {
		t.Errorf("after the menu, label %q; want the active column's, Add/Remove Sonarr", got)
	}

	ran := false
	for _, it := range s.contextMenuHandler(1) {
		if it.Label == "Enable Sonarr" {
			it.Action()
			ran = true
		}
	}
	if got := s.menu.GetItems()[1]; !ran || !got.Enabled || !got.Checked {
		t.Errorf("Enable Sonarr (ran %v): enabled %v, added %v; want both", ran, got.Enabled, got.Checked)
	}
	if s.menu.Index() != 0 || s.menu.ActiveColumn() != displayengine.ColAdd {
		t.Errorf("after Enable/Disable, on row %d, column %v; want row 0, column Add", s.menu.Index(), s.menu.ActiveColumn())
	}
}
