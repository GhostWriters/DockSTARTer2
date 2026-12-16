package screens

import (
	"testing"

	"DockSTARTer2/internal/displayengine"
)

// TestAuthModePickerChoices checks the Auth Mode row offers its modes in its
// context menu, the staged one checked and the saved one saved, and a pick
// stages that mode.
func TestAuthModePickerChoices(t *testing.T) {
	s := newServerOptionsScreen(false, "local", false)
	row := func() displayengine.MenuItem {
		for _, it := range s.settingsMenu.GetItems() {
			if it.Tag == "Auth Mode" {
				return it
			}
		}
		t.Fatal("no Auth Mode row")
		return displayengine.MenuItem{}
	}
	r := row()
	if !r.SpaceOnly || r.Action == nil || r.Choices == nil {
		t.Fatalf("Auth Mode row: SpaceOnly %v, Action set %v, Choices set %v; want all", r.SpaceOnly, r.Action != nil, r.Choices != nil)
	}
	pc := r.Choices()
	if len(pc.Items) != len(authModes) {
		t.Fatalf("%d choices; want %d", len(pc.Items), len(authModes))
	}
	saved := pc.Saved()
	if saved < 0 || authModes[saved].value != authModeValue(s.saved.Auth.Mode) {
		t.Errorf("saved choice %d; want the saved mode %q", saved, authModeValue(s.saved.Auth.Mode))
	}
	pick := -1
	for i, it := range pc.Items {
		if !it.Checked {
			pick = i
		}
	}
	s.Update(pc.Pick(pick))
	if got := s.config.Server.Auth.Mode; got != authModes[pick].value {
		t.Errorf("mode %q after picking %q", got, authModes[pick].value)
	}
	if !row().Choices().Items[pick].Checked {
		t.Error("the row's choices don't show the pick")
	}
}
