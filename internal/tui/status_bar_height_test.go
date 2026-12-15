package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/displayengine/classic"
)

// TestStatusBarStepsDownWithTerminal checks a resize gives the status bar
// the terminal's whole height, so a short terminal takes it a size down.
func TestStatusBarStepsDownWithTerminal(t *testing.T) {
	var cfg config.AppConfig
	cfg.Appearance.Local.StatusBarSize = classic.StatusBarLarge
	displayengine.InitStyles(cfg)
	t.Cleanup(func() { displayengine.InitStyles(config.AppConfig{}) })
	m := NewAppModel(context.Background(), cfg, "", "local", "", nil, &fakeScreen{id: "s"})
	for _, c := range []struct{ height, rows int }{{40, 3}, {classic.LargeStatusBarMinRows - 1, 2}, {classic.MediumStatusBarMinRows - 1, 1}, {40, 3}} {
		pump(t, m, tea.WindowSizeMsg{Width: 160, Height: c.height})
		_ = m.View()
		if got := m.backdrop.Header.Height(); got != c.rows {
			t.Errorf("%d rows tall: bar %d rows; want %d", c.height, got, c.rows)
		}
	}
}
