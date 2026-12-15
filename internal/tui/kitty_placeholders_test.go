package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"

	"DockSTARTer2/internal/config"
)

// TestKittyImagesNeedPlaceholders checks a terminal whose XTVERSION entry
// says it can't place images by Unicode placeholders (WezTerm) never turns
// Kitty images on, whichever reply comes first, and one that can does.
func TestKittyImagesNeedPlaceholders(t *testing.T) {
	probe := uv.KittyGraphicsEvent{Options: kitty.Options{ID: 31}, Payload: []byte("OK")}
	for _, tc := range []struct {
		name    string
		version string
		first   bool // the version reply before the probe's
		want    bool
	}{
		{"WezTerm, version first", "WezTerm 20240203-110809-5046fc22", true, false},
		{"WezTerm, probe first", "WezTerm 20240203-110809-5046fc22", false, false},
		{"kitty", "kitty(0.35.2)", false, true},
		{"no version reply", "", false, true},
	} {
		m := NewAppModel(context.Background(), config.AppConfig{}, "", "ssh", "", nil, &fakeScreen{id: "editor"})
		version := tea.TerminalVersionMsg{Name: tc.version}
		if tc.first {
			pump(t, m, version)
		}
		pump(t, m, probe)
		if !tc.first && tc.version != "" {
			pump(t, m, version)
		}
		if m.kittyImages != tc.want {
			t.Errorf("%s: kittyImages %v; want %v", tc.name, m.kittyImages, tc.want)
		}
	}
}
