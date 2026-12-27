package screens

import (
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/version"
)

// NewMainMenuScreen creates the Main Menu.
func NewMainMenuScreen(connType string) tui.ScreenModel {
	page, _ := newMenuPage(menuPage{
		id:       "main_menu_outer",
		name:     "main",
		title:    "Main Menu",
		prompt:   "What would you like to do?",
		help:     "The main navigation menu for " + version.ApplicationName + ". Select an action to configure your Docker application stack, apply updates, or adjust settings.",
		itemKind: "Action",
		isRoot:   true,
		items: []displayengine.MenuItem{
			{
				Tag:           "Configuration",
				ActivateLabel: "Enter Configuration Menu",
				Desc:          "Setup and start applications",
				Help:          "Configure applications and services",
				Action:        navigateToConfigMenu(connType),
			},
			{
				Tag:           "Update",
				Desc:          "Update " + version.ApplicationName,
				Help:          "Check for and install updates",
				Action:        tui.TriggerUpdate(),
				IsDestructive: true,
			},
			{
				Tag:           "Options",
				ActivateLabel: "Enter Options Menu",
				Desc:          tui.OptionsMenuDesc,
				Help:          "Theme, display options, and more",
				Action:        navigateToOptionsMenu(connType),
			},
		},
	}, connType)
	return page
}
