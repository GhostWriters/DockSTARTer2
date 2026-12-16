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

// TestAppSelectHeaderMenuEnters checks a group header's menu starts with
// entering its instance list, which moves to the first instance, and offers
// no Enable/Disable, which a header can't do.
func TestAppSelectHeaderMenuEnters(t *testing.T) {
	s := &AppSelectionScreen{}
	s.menu = displayengine.NewMenuModel("app-select", "", "", []displayengine.MenuItem{
		{Tag: "Radarr", IsGroupHeader: true, Selectable: true, Enabled: true, BaseApp: "radarr"},
		{Tag: "Radarr", IsCheckbox: true, IsSubItem: true, Checked: true, Selectable: true, BaseApp: "radarr",
			Metadata: map[string]string{"appName": "RADARR"}},
	})
	s.menu.SetCheckboxMode(true)
	items := s.contextMenuHandler(0)
	if len(items) == 0 || items[0].Label != "Enter Instance List" {
		t.Fatalf("first item %+v; want Enter Instance List", items)
	}
	for _, it := range items {
		if strings.HasPrefix(it.Label, "Enable ") || strings.HasPrefix(it.Label, "Disable ") {
			t.Errorf("header menu offers %q", it.Label)
		}
	}
	if _, ok := items[0].Action().(displayengine.CloseDialogMsg); !ok {
		t.Errorf("Enter Instance List doesn't close the menu")
	}
	if s.menu.Index() != 1 {
		t.Errorf("after Enter Instance List, on row %d; want 1, the first instance", s.menu.Index())
	}
}

// TestAppSelectToggleAndCloseKeepsCmd checks a menu toggle runs the command
// its toggle returns after closing the menu, not only the close.
func TestAppSelectToggleAndCloseKeepsCmd(t *testing.T) {
	s := &AppSelectionScreen{}
	s.menu = displayengine.NewMenuModel("app-select", "", "", []displayengine.MenuItem{
		{Tag: "Plex", IsCheckbox: true, Selectable: true, BaseApp: "plex",
			Metadata: map[string]string{"appName": "PLEX", "docsURL": "https://example.com/plex"}},
	})
	if msg := s.toggleAndClose(0, displayengine.ColName)(); msg == nil {
		t.Fatal("no message")
	} else if _, closeOnly := msg.(displayengine.CloseDialogMsg); closeOnly {
		t.Errorf("toggle's command dropped; got only %T", msg)
	}
}
