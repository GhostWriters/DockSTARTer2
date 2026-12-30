package screens

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/tui"
)

// navigateToConfigMenu opens the Configuration menu.
func navigateToConfigMenu(connType string) tea.Cmd {
	return func() tea.Msg {
		return tui.NavigateMsg{Screen: NewConfigMenuScreen(false, connType)}
	}
}

// navigateToGlobalVarsEditor opens the editor for the global variables.
func navigateToGlobalVarsEditor(connType string) tea.Cmd {
	return func() tea.Msg {
		return tui.NavigateMsg{Screen: NewEnvEditorGlobal(navigateBack(), true, connType)}
	}
}

// navigateToConfigApps opens the list of apps to configure.
func navigateToConfigApps(connType string) tea.Cmd {
	return func() tea.Msg {
		return tui.NavigateMsg{Screen: NewConfigAppsMenuScreen(connType)}
	}
}

// navigateToAppConfigEditorWithRefresh opens the editor for the variables of an app,
// which has the list of apps refreshed when it's left.
func navigateToAppConfigEditorWithRefresh(appName string, connType string) tea.Cmd {
	return func() tea.Msg {
		return tui.NavigateMsg{Screen: newAppEditor(appName, navigateBackWithRefresh(), true, connType)}
	}
}

// newAppEditor creates the editor for the variables of an app.
func newAppEditor(appName string, onClose tea.Cmd, showBack bool, connType string) tui.ScreenModel {
	title := "Configure " + appenv.GetDisplayName(context.Background(), appName)
	return NewTabbedVarsEditorScreen(onClose, title, buildAppEditorSpecs(appName), showBack, connType)
}

// navigateToOptionsMenu opens the Options menu.
func navigateToOptionsMenu(connType string) tea.Cmd {
	return func() tea.Msg {
		return tui.NavigateMsg{Screen: NewOptionsMenuScreen(false, connType)}
	}
}

// navigateToAppSelection opens the app selection.
func navigateToAppSelection(connType string) tea.Cmd {
	return func() tea.Msg {
		return tui.NavigateMsg{Screen: NewAppSelectionScreen(config.LoadAppConfig(), false, connType)}
	}
}

// navigateToFullSetup starts the guided setup: Edit Global Variables, then
// Select Applications, then Configure Applications, each under the one
// before it, so that leaving a step shows the next.
func navigateToFullSetup(connType string) tea.Cmd {
	return func() tea.Msg {
		return tui.NavigateMsg{
			Screen: NewEnvEditorGlobal(navigateBack(), true, connType),
			PushStack: []tui.ScreenModel{
				NewConfigAppsMenuScreen(connType),
				NewAppSelectionScreen(config.LoadAppConfig(), false, connType),
			},
		}
	}
}

// navigateBack goes back to the previous screen.
func navigateBack() tea.Cmd {
	return func() tea.Msg { return tui.NavigateBackMsg{} }
}

// navigateBackWithRefresh goes back to the previous screen, and has the lists of apps
// made anew.
func navigateBackWithRefresh() tea.Cmd {
	return func() tea.Msg { return tui.NavigateBackMsg{Refresh: true} }
}
