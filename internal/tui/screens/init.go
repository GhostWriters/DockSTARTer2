package screens

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

func init() {
	// Register the standalone var editor factory so tui.StartVarEditor can create
	// a Set Value screen without importing the screens package (circular import).
	tui.RegisterVarEditorFactory(func(
		varName, appName, appDesc, filePath, origVal string,
		opts []appenv.VarOption,
		helpText, docMarkdown, docAppName string,
		onSave func(string) tea.Cmd,
		onCancel tea.Cmd,
	) tui.ScreenModel {
		return newSetValueDialog(varName, appName, appDesc, filePath, origVal, opts, helpText, docMarkdown, docAppName, onSave, onCancel)
	})

	// Register the editor factory so tui.StartEditor can create editor screens
	// without importing the screens package (which would be circular).
	tui.RegisterEditorFactory(func(appName string, onClose tea.Cmd, showBack bool, connType string) tui.ScreenModel {
		if appName == "" {
			return NewEnvEditorGlobal(onClose, showBack, connType)
		}
		specs := buildAppEditorSpecs(appName)
		return NewTabbedVarsEditorScreen(onClose, "Configure "+appenv.GetNiceName(context.Background(), appName), specs, showBack, connType)
	})
	// Register each screen with its canonical page name, creator, and parent stack.
	// Parents are ordered outermost-first and define the navigation stack that is
	// pre-populated when the screen is started via "-M start-<name>".
	tui.RegisterScreen("main",
		func(isRoot bool, connType string) tui.ScreenModel { return NewMainMenuScreen(connType) },
		nil)

	tui.RegisterScreen("config",
		func(isRoot bool, connType string) tui.ScreenModel { return NewConfigMenuScreen(isRoot, connType) },
		[]string{"main"})

	tui.RegisterOptionsFromIcon(NewOptionsMenuFromIcon, func(connType string) []displayengine.MenuItem {
		return optionsMenuItems(connType, true)
	})

	tui.RegisterScreen("options",
		func(isRoot bool, connType string) tui.ScreenModel { return NewOptionsMenuScreen(isRoot, connType) },
		[]string{"main"})

	tui.RegisterScreen("appearance",
		func(isRoot bool, connType string) tui.ScreenModel { return NewDisplayOptionsScreen(isRoot, connType) },
		[]string{"main", "options"})

	tui.RegisterScreen("server",
		func(isRoot bool, connType string) tui.ScreenModel { return NewServerOptionsScreen(isRoot, connType) },
		[]string{"main", "options"})

	tui.RegisterScreen("app-select",
		func(isRoot bool, connType string) tui.ScreenModel {
			return NewAppSelectionScreen(config.LoadAppConfig(), isRoot, connType)
		},
		[]string{"main", "config"})
}
