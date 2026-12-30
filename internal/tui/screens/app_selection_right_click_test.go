package screens

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/paths"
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

// TestAppSelectDisplayName checks an app's display name is shown for the app itself and its
// group's header, and the name for commands in the group.
func TestAppSelectDisplayName(t *testing.T) {
	state, templates := paths.StateHomeOverride, paths.TemplatesDirOverride
	paths.StateHomeOverride, paths.TemplatesDirOverride = t.TempDir(), t.TempDir()
	appenv.InvalidateAppMetaCache()
	t.Cleanup(func() {
		paths.StateHomeOverride, paths.TemplatesDirOverride = state, templates
		appenv.InvalidateAppMetaCache()
	})
	folder := filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, "myapp")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "myapp.meta.toml"), []byte("[app]\ndisplayname = \"My App+\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	added := appState{added: true}
	for _, tt := range []struct {
		apps map[string]appState
		want [][2]string // each row's name and help
	}{
		{map[string]appState{"MYAPP": added}, [][2]string{{"My App+", ""}}},
		{map[string]appState{"MYAPP": added, "MYAPP__4K": added}, [][2]string{
			{"My App+", "Press alt+→ to manage My App+ instances."},
			{"Myapp", ""}, {"Myapp__4K", ""}, {"+ Add instance…", ""},
		}},
	} {
		var got [][2]string
		for _, row := range appRows(t.Context(), tt.apps, []string{"MYAPP"}) {
			got = append(got, [2]string{row.Tag, row.Help})
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("rows %q, want %q", got, tt.want)
		}
	}
	s := testAppSelect(t, map[string]appState{"MYAPP": added}, "MYAPP")
	if got := displayengine.GetPlainText(s.HelpText()); got != "Add or remove My App+" {
		t.Errorf("the hint is %q, want it with the display name", got)
	}
	if _, help := s.itemHelp(s.SelectedItem()); !strings.Contains(help, "Its name in commands is Myapp.") {
		t.Errorf("help is %q, want it with the name for commands", help)
	}
	for file, want := range map[string]string{
		".env":                      "Set Value: TZ",
		".env.app.myapp":            "Set Value: Myapp:TZ",
		".env.app.myapp__4k":        "Set Value: Myapp__4K:TZ",
		".env.app.myapp-database":   "Set Value: Myapp:TZ",
		".env.app.myapp__4k___main": "Set Value: Myapp__4K:TZ",
	} {
		set := newSetValueDialog("TZ", "My App+", "", filepath.Join("compose", file), "''", nil, "", "", "", nil, nil)
		if got := set.Title(); got != want {
			t.Errorf("title for %s: %q, want %q", file, got, want)
		}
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
