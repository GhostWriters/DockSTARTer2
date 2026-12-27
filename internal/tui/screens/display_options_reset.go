package screens

import (
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

// setResetIcon gives menu, one of the lists, an icon that discards its unapplied changes,
// disabled while changed reports that it has none.
func setResetIcon(menu *displayengine.MenuModel, changed func() bool) {
	menu.SetTitleIcons(func() []displayengine.WidgetDef {
		icon := displayengine.WidgetRefresh
		icon.ID = displayengine.IDTitleWidgetReset
		icon.Label = "Reset"
		icon.HelpText = "Discard this list's unapplied changes on the shown tab (alt+r)."
		icon.Disabled = !changed()
		return []displayengine.WidgetDef{icon}
	})
}

// lists returns the lists of settings.
func (s *DisplayOptionsScreen) lists() []*displayengine.MenuModel {
	return []*displayengine.MenuModel{s.themeMenu, s.tintMenu, s.overrideMenu, s.optionsMenu}
}

// resetList discards the unapplied changes of menu, one of the lists, on the shown tab and
// for the shown element.
func (s *DisplayOptionsScreen) resetList(menu *displayengine.MenuModel) {
	staged, saved := s.tab(), s.savedTab()
	colors, savedColors := s.colors(), s.savedColors()
	switch menu {
	case s.themeMenu:
		s.stageTheme(s.editType, saved.Theme, false)
	case s.tintMenu:
		colors.Tint, colors.TintEnabled = savedColors.Tint, savedColors.TintEnabled
	case s.overrideMenu:
		savedColors.Tint, savedColors.TintEnabled = colors.Tint, colors.TintEnabled
		*colors = savedColors
	case s.optionsMenu:
		s.suggested = nil
		saved.Theme, saved.AnsiColors = staged.Theme, staged.AnsiColors
		*staged = saved
	}
	s.sync()
	if menu == s.themeMenu || menu == s.tintMenu {
		selectChecked(menu)
	}
}

// resetFocused discards the unapplied changes of the list with the focus. A Find box counts
// as the list it's for.
func (s *DisplayOptionsScreen) resetFocused() {
	if f := s.focusedFind(); f != nil {
		s.resetList(f.menu)
	} else if menu, ok := s.focusedStop().(*displayengine.MenuModel); ok {
		s.resetList(menu)
	}
}

// resetTab discards all unapplied changes on the shown tab.
func (s *DisplayOptionsScreen) resetTab() tea.Cmd {
	s.stageTheme(s.editType, s.savedTab().Theme, false)
	*s.tab() = s.savedTab()
	s.suggested = nil
	s.sync()
	selectChecked(s.themeMenu)
	selectChecked(s.tintMenu)
	return nil
}
