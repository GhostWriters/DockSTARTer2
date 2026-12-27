package screens

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/tui"
)

// tintedThemeName is the bundled theme that's drawn in the colors of the tint.
const tintedThemeName = "TintedTheming"

// tintThemeMismatches returns the connection types that Apply would give a tint with a
// theme that isn't made for one. Those that have such a pair already aren't among them.
func (s *DisplayOptionsScreen) tintThemeMismatches() []string {
	var connTypes []string
	for _, ct := range config.ConnTypes {
		if tintWithoutTintedTheme(s.staged.ForConnType(ct)) && !tintWithoutTintedTheme(s.saved.ForConnType(ct)) {
			connTypes = append(connTypes, ct)
		}
	}
	return connTypes
}

// tintWithoutTintedTheme reports whether a has a tint for the menus that its theme isn't
// made for. Every theme looks right with the bundled ANSI one, the standard colors.
func tintWithoutTintedTheme(a config.Appearance) bool {
	menu := a.AnsiColors.Element("menu")
	if !menu.TintEnabled || menu.Tint == "" || menu.Tint == "embedded:base24-ansi" {
		return false
	}
	tf, err := theme.GetThemeFile(a.Theme)
	if err != nil {
		return false
	}
	variant, _ := theme.Variant(tf)
	return variant != theme.VariantTinted
}

// askTintTheme returns a command that asks whether the given connection types (see
// tintThemeMismatches) should get the tinted theme before anything is saved.
func (s *DisplayOptionsScreen) askTintTheme(connTypes []string) tea.Cmd {
	tintName := func(ct string) string {
		ref := s.staged.ForConnType(ct).AnsiColors.Element("menu").Tint
		if _, name, ok := strings.Cut(ref, ":"); ok {
			ref = name
		}
		return "{{|Tint|}}" + console.Literal(ref) + "{{[-]}}"
	}
	themeName := func(setting string) string {
		name := theme.FileStemFromURI(setting)
		if tf, _ := theme.GetThemeFile(setting); tf.Metadata.Name != "" {
			name = tf.Metadata.Name
		}
		return "{{|Theme|}}" + console.Literal(name) + "{{[-]}}"
	}

	var question string
	if len(connTypes) == 1 {
		ct := connTypes[0]
		question = "The " + tintName(ct) + " tint is set for " + config.ConnTypeLabel(ct) + " connections, but the " +
			themeName(s.staged.ForConnType(ct).Theme) + " theme isn't made for tints. The colors may look wrong."
	} else {
		question = "These tints are set with themes that aren't made for tints:\n\n"
		for _, ct := range connTypes {
			question += "  " + config.ConnTypeLabel(ct) + ": " + tintName(ct) + " with " + themeName(s.staged.ForConnType(ct).Theme) + "\n"
		}
		question += "\nThe colors may look wrong."
	}
	return func() tea.Msg {
		return tui.ShowChoiceDialogMsg{
			Title:    "Theme Not Made for Tints",
			Question: question + "\n\nSwitch to the " + themeName(tintedThemeName) + " theme and check the preview before applying?",
			Choices:  []string{"Use Tinted Theming", "Apply Anyway", "Cancel"},
			Default:  2,
			OnResult: func(choice int) tea.Cmd {
				switch choice {
				case 0:
					s.useTintedTheme(connTypes)
				case 1:
					return s.save()
				}
				return nil
			},
		}
	}
}

// useTintedTheme stages the tinted theme for the given connection types, and shows the tab
// of one of them, for its preview to be checked.
func (s *DisplayOptionsScreen) useTintedTheme(connTypes []string) {
	for _, ct := range connTypes {
		s.stageTheme(ct, tintedThemeName, s.loadDefaults)
	}
	if s.unlocked && !slices.Contains(connTypes, s.editType) {
		s.showConnections = true
		s.showTab(connTypes[0])
	}
	s.sync()
	selectChecked(s.themeMenu)
}
