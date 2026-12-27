package screens

import (
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/version"
)

// NewConfigMenuScreen creates the Configuration menu.
func NewConfigMenuScreen(isRoot bool, connType string) tui.ScreenModel {
	page, _ := newMenuPage(menuPage{
		id:       "config_menu_outer",
		name:     "config",
		title:    "Configuration",
		prompt:   "Select a configuration task",
		help:     "Docker and " + version.ApplicationName + " configuration tasks. Run the full setup wizard, edit environment variables, enable or disable applications, and manage your running containers.",
		itemKind: "Action",
		isRoot:   isRoot,
		items: []displayengine.MenuItem{
			{
				Tag:           "Full Setup",
				Desc:          "Run complete setup wizard",
				Help:          "Guided setup for all applications",
				Action:        navigateToFullSetup(connType),
				IsDestructive: true,
			},
			{
				Tag:           "Edit Global Variables",
				Desc:          "Configure global settings",
				Help:          "Edit PUID, PGID, TZ, and other global variables",
				Action:        navigateToGlobalVarsEditor(connType),
				IsDestructive: true,
			},
			{
				Tag:           "Select Applications",
				Desc:          "Choose which apps to enable",
				Help:          "Enable or disable applications",
				Action:        navigateToAppSelection(connType),
				IsDestructive: true,
			},
			{
				Tag:    "Configure Applications",
				Desc:   "Edit application settings",
				Help:   "Configure ports, volumes, and environment variables",
				Action: navigateToConfigApps(connType),
			},
			{
				Tag:           "Start All Applications",
				Desc:          "Start enabled applications",
				Help:          "Run docker compose up for all enabled apps",
				Action:        tui.TriggerComposeUpdate(),
				IsDestructive: true,
			},
			{
				Tag:           "Stop All Applications",
				Desc:          "Stop all running applications",
				Help:          "Run docker compose stop or down",
				Action:        tui.TriggerComposeStop(),
				IsDestructive: true,
			},
			{
				Tag:           "Prune Docker System",
				Desc:          "Clean up unused Docker resources",
				Help:          "Remove unused images, containers, and volumes",
				Action:        tui.TriggerDockerPrune(),
				IsDestructive: true,
			},
		},
	}, connType)
	return page
}
