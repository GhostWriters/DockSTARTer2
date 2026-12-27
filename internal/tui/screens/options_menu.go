package screens

import (
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// NewOptionsMenuScreen creates the Options menu.
func NewOptionsMenuScreen(isRoot bool, connType string) tui.ScreenModel {
	return newOptionsMenu(isRoot, connType, false)
}

// NewOptionsMenuFromIcon creates the options menu opened from the status bar
// icon over another screen. It and the screens it opens have no Exit, so
// leaving goes Back through the screen underneath and its own
// unsaved-changes prompt.
func NewOptionsMenuFromIcon(connType string) tui.ScreenModel {
	return newOptionsMenu(false, connType, true)
}

// optionsMenuItems is the Options menu's item list, also the status bar
// icon's right-click menu. noExit leaves Exit off the screens they open.
func optionsMenuItems(connType string, noExit bool) []displayengine.MenuItem {
	return append([]displayengine.MenuItem{
		{
			Tag:           "Appearance",
			ActivateLabel: "Enter Appearance Menu",
			Desc:          "Themes and Display Options",
			Help:          "Configure color scheme, borders, and effects",
			Action: func() tea.Msg {
				return tui.NavigateMsg{Screen: newDisplayOptionsScreen(false, connType, noExit)}
			},
		},
		{
			Tag:           "Server",
			ActivateLabel: "Enter Server Menu",
			Desc:          "SSH and Web Server Settings",
			Help:          "Configure remote access to the DS2 TUI via SSH or browser",
			Action: func() tea.Msg {
				return tui.NavigateMsg{Screen: newServerOptionsScreen(false, noExit)}
			},
			IsDestructive: true,
		},
	}, tui.SessionFlagsItems()...)
}

func newOptionsMenu(isRoot bool, connType string, noExit bool) tui.ScreenModel {
	page, _ := newMenuPage(menuPage{
		id:       tui.OptionsScreenID,
		name:     "options",
		title:    "Options",
		prompt:   tui.OptionsMenuDesc,
		help:     "Application settings and preferences. Configure the visual theme, UI display options, and other tool behaviors.",
		itemKind: "Action",
		items:    optionsMenuItems(connType, noExit),
		isRoot:   isRoot,
		noExit:   noExit,
	}, connType)
	return page
}
