package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/tui"
)

// TestConfigAppsMenuSize checks that the page is big enough for the apps it lists: when
// it's shown, and when there are more of them.
func TestConfigAppsMenuSize(t *testing.T) {
	envFile := filepath.Join(testConfig().ComposeDir, constants.EnvFileName)
	apps := func(names ...string) {
		t.Helper()
		var content strings.Builder
		for _, name := range names {
			content.WriteString(strings.ToUpper(name) + "__ENABLED='true'\n")
		}
		if err := os.WriteFile(envFile, []byte(content.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(envFile), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(envFile) })

	s := NewConfigAppsMenuScreen("local").(*configAppsMenuModel)
	s.SetSize(110, 30)
	shows := func(names ...string) {
		t.Helper()
		view := ansi.Strip(s.ViewString())
		for _, name := range names {
			if !strings.Contains(view, name) {
				t.Errorf("no %s in\n%s", name, view)
			}
		}
	}
	apps("Dozzle")
	do(t, s, s.Init())
	shows("Dozzle")
	apps("Dozzle", "Plex", "Radarr", "Sonarr")
	send(t, s, tui.ScreenMsg{Msg: tui.RefreshAppsListMsg{}})
	shows("Dozzle", "Plex", "Radarr", "Sonarr")
}
