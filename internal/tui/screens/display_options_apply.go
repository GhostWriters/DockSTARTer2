package screens

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/tui"
)

// HasUnsavedChanges reports whether a tab has unapplied changes.
func (s *DisplayOptionsScreen) HasUnsavedChanges() bool { return s.staged != s.saved }

// optionsChanged reports whether one of the shown tab's settings in the options list has an
// unapplied change.
func (s *DisplayOptionsScreen) optionsChanged() bool {
	staged, saved := *s.tab(), s.savedTab()
	saved.Theme, saved.AnsiColors = staged.Theme, staged.AnsiColors
	return staged != saved
}

// apply saves the changes of all tabs. For tints that don't go with their theme it asks
// what to do first.
func (s *DisplayOptionsScreen) apply() tea.Cmd {
	if connTypes := s.tintThemeMismatches(); len(connTypes) > 0 {
		return s.askTintTheme(connTypes)
	}
	return s.save()
}

// save saves the changes of all tabs.
func (s *DisplayOptionsScreen) save() tea.Cmd {
	staged, saved := s.staged, s.saved
	for _, ct := range config.ConnTypes {
		setting := staged.ForConnType(ct).Theme
		if setting == saved.ForConnType(ct).Theme {
			continue
		}
		if _, err := theme.GetThemeFile(setting); err != nil {
			return showError("Theme Not Usable", "Nothing was saved, because the "+config.ConnTypeLabel(ct)+" tab has a theme that can't be used:\n\n"+
				console.Literal(err.Error()))
		}
	}
	return func() tea.Msg {
		fresh, err := config.UpdateAppConfig(func(c *config.AppConfig) {
			for _, ct := range config.ConnTypes {
				applyChanges(c.Appearance.Ptr(ct), staged.ForConnType(ct), saved.ForConnType(ct))
			}
		})
		return displayengine.DoMsg(func() tea.Cmd {
			if err != nil {
				return showError("Save Failed", "Could not save the appearance settings:\n\n"+console.Literal(err.Error()))
			}
			s.takeOver(fresh.Appearance, staged)
			s.sync()
			return s.afterSave(fresh, saved)
		})
	}
}

// afterSave returns a command that has the program use the settings in conf, which were
// the ones in before until now.
func (s *DisplayOptionsScreen) afterSave(conf config.AppConfig, before config.AppearanceConfig) tea.Cmd {
	cmds := []tea.Cmd{func() tea.Msg { return displayengine.ConfigChangedMsg{Config: conf} }}
	if show := conf.Appearance.ForConnType(s.connType).ShowPreview; show != before.ForConnType(s.connType).ShowPreview {
		cmds = append(cmds, s.layoutRow.SetPreviewHidden(!show))
	}

	// A program's refresh rate is set when it starts.
	var notices []string
	for _, ct := range config.ConnTypes {
		if conf.Appearance.ForConnType(ct).RefreshRate == before.ForConnType(ct).RefreshRate {
			continue
		}
		if ct == "local" && s.connType == "local" {
			return tea.Batch(append(cmds, func() tea.Msg { return tui.RestartMsg{} })...)
		}
		notices = append(notices, refreshRateNotice(ct))
	}
	if len(notices) > 0 {
		cmds = append(cmds, func() tea.Msg {
			return tui.ShowMessageDialogMsg{Title: "Refresh Rate Saved", Message: strings.Join(notices, "\n\n"), Type: tui.MessageInfo}
		})
	}
	return tea.Batch(cmds...)
}

// refreshRateNotice tells when a connection type's sessions have a new refresh rate.
func refreshRateNotice(connType string) string {
	switch connType {
	case "web":
		return "The Web Server refresh rate applies to web sessions started from now on. To use it in an open browser session, use the gear menu's Apply/Restart, or reload the page."
	case "ssh":
		return "The SSH Server refresh rate applies the next time you connect through the SSH server."
	default:
		return "The Local refresh rate applies the next time DS2 is started in a terminal."
	}
}

// applyChanges makes the changes from saved to staged in a, leaving its other settings.
func applyChanges(a *config.Appearance, staged, saved config.Appearance) {
	for _, setting := range config.AppearanceSettings {
		if value := staged.Get(setting.Key); value != saved.Get(setting.Key) {
			_ = a.Set(setting.Key, value)
		}
	}
	for _, element := range []string{"menu", "programbox", "cli"} {
		if colors := staged.AnsiColors.Element(element); colors != saved.AnsiColors.Element(element) {
			*a.AnsiColors.ElementPtr(element) = colors
		}
	}
}

// takeOver makes now the saved settings. What was staged since base stays staged.
func (s *DisplayOptionsScreen) takeOver(now, base config.AppearanceConfig) {
	before := s.tab().Theme
	for _, ct := range config.ConnTypes {
		a := now.ForConnType(ct)
		applyChanges(&a, s.staged.ForConnType(ct), base.ForConnType(ct))
		*s.staged.Ptr(ct) = a
	}
	s.saved = now
	if s.tab().Theme != before {
		s.loadPreview()
	}
}
