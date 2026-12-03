package screens

import (
	"testing"

	"DockSTARTer2/internal/displayengine"
)

// TestAppSelectHasChanges checks App Select's change check, which enables
// Apply and Reset: added, removed, enabled or disabled rows, and an added
// row gone from the list.
func TestAppSelectHasChanges(t *testing.T) {
	row := func(app string, added, enabled bool) displayengine.MenuItem {
		return displayengine.MenuItem{Tag: app, Checked: added, Enabled: enabled, IsCheckbox: true, Selectable: true,
			Metadata: map[string]string{"appName": app}}
	}
	loaded := []displayengine.MenuItem{row("PLEX", true, true), row("SONARR", true, false), row("RADARR", false, false)}
	newScreen := func(items []displayengine.MenuItem) *AppSelectionScreen {
		s := &AppSelectionScreen{menu: displayengine.NewMenuModel("app_select", "", "", items)}
		s.loaded = map[string]appRowState{"PLEX": {true, true}, "SONARR": {true, false}, "RADARR": {false, false}}
		return s
	}
	for _, tt := range []struct {
		name  string
		items []displayengine.MenuItem
		want  bool
	}{
		{"as loaded", loaded, false},
		{"added", []displayengine.MenuItem{loaded[0], loaded[1], row("RADARR", true, false)}, true},
		{"removed", []displayengine.MenuItem{row("PLEX", false, true), loaded[1], loaded[2]}, true},
		{"enabled", []displayengine.MenuItem{loaded[0], row("SONARR", true, true), loaded[2]}, true},
		{"enabled while not added", []displayengine.MenuItem{loaded[0], loaded[1], row("RADARR", false, true)}, false},
		{"new instance added", append(append([]displayengine.MenuItem{}, loaded...), row("PLEX__4K", true, false)), true},
		{"added row gone", []displayengine.MenuItem{loaded[1], loaded[2]}, true},
	} {
		if got := newScreen(tt.items).hasChanges(); got != tt.want {
			t.Errorf("%s: hasChanges = %v; want %v", tt.name, got, tt.want)
		}
	}
}
