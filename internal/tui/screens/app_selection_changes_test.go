package screens

import (
	"strings"
	"testing"

	"DockSTARTer2/internal/displayengine"
)

// TestAppSelectChanges checks what App Select applies: the rows that were ticked or
// unticked since the list loaded.
func TestAppSelectChanges(t *testing.T) {
	row := func(app string, added, enabled bool) displayengine.MenuItem {
		return displayengine.MenuItem{Tag: app, Checked: added, Enabled: enabled, IsCheckbox: true, Selectable: true,
			Metadata: map[string]string{"appName": app}}
	}
	plex, sonarr, radarr := row("PLEX", true, true), row("SONARR", true, false), row("RADARR", false, false)
	for _, tt := range []struct {
		name                    string
		rows                    []displayengine.MenuItem
		remove, disable, enable string
	}{
		{"as loaded", []displayengine.MenuItem{plex, sonarr, radarr}, "", "", ""},
		{"added", []displayengine.MenuItem{plex, sonarr, row("RADARR", true, true)}, "", "", "RADARR"},
		{"added but not enabled", []displayengine.MenuItem{plex, sonarr, row("RADARR", true, false)}, "", "RADARR", ""},
		{"removed", []displayengine.MenuItem{row("PLEX", false, false), sonarr, radarr}, "PLEX", "", ""},
		{"enabled", []displayengine.MenuItem{plex, row("SONARR", true, true), radarr}, "", "", "SONARR"},
		{"disabled", []displayengine.MenuItem{row("PLEX", true, false), sonarr, radarr}, "", "PLEX", ""},
		{"new instance", []displayengine.MenuItem{plex, sonarr, radarr, row("PLEX__4K", true, true)}, "", "", "PLEX__4K"},
	} {
		s := &AppSelectionScreen{MenuModel: displayengine.NewMenuModel("app_select", "", "", tt.rows)}
		s.apps = map[string]appState{"PLEX": {added: true, enabled: true}, "SONARR": {added: true}}
		names := func(apps []changedApp) string {
			var out []string
			for _, app := range apps {
				out = append(out, app.name)
			}
			return strings.Join(out, " ")
		}
		c := s.changes()
		if remove, disable, enable := names(c.remove), names(c.disable), names(c.enable); remove != tt.remove || disable != tt.disable || enable != tt.enable {
			t.Errorf("%s: removes %q, disables %q, enables %q; want %q, %q, %q", tt.name, remove, disable, enable, tt.remove, tt.disable, tt.enable)
		}
		if s.HasUnsavedChanges() != (tt.remove+tt.disable+tt.enable != "") {
			t.Errorf("%s: unsaved changes %v", tt.name, s.HasUnsavedChanges())
		}
	}
}
