package screens

import (
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// NewOptionsMenuScreen creates the options menu as a standalone screen.
// isRoot suppresses the Back button when this screen is the entry point.
// Built as an outer container MenuModel (title, buttons) with the item list
// as a single submenu-mode content section, matching the pattern used by
// Main Menu and other multi-section screens.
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
				return tui.NavigateMsg{Screen: newServerOptionsScreen(false, connType, noExit)}
			},
			IsDestructive: true,
		},
	}, tui.SessionFlagsItems()...)
}

func newOptionsMenu(isRoot bool, connType string, noExit bool) tui.ScreenModel {
	items := optionsMenuItems(connType, noExit)

	list := displayengine.NewMenuModel(displayengine.IDListPanel, "", "", items)
	list.SetConnType(connType)
	list.SetHelpPageText("Application settings and preferences. Configure the visual theme, UI display options, and other tool behaviors.")
	list.SetHelpItemPrefix("Action")
	list.SetSubMenuMode(true)
	list.SetVariableHeight(true)
	list.SetIsDialog(false)
	list.SetButtons([]displayengine.ButtonDef{})
	list.SetMaximized(true)
	// viewWithSections already wraps every content section in its own
	// ContentSideMargin padding; suppress the section's own internal left
	// margin to avoid doubling up (matches themeMenu/optionsMenu's identical
	// convention for sections nested inside an outer sectioned dialog).
	list.SetNoLeftMargin(true)

	outer := displayengine.NewMenuModel(tui.OptionsScreenID, "Options", "", nil)
	outer.SetMenuName("options")
	selectAction := func() tea.Msg {
		item := list.SelectedItem()
		if item.Action != nil {
			return item.Action()
		}
		return nil
	}
	if !isRoot {
		outer.SetShowButtons(true)
		buttons := []displayengine.ButtonDef{
			{Label: "Select", ZoneID: "btn-select", Action: selectAction, Help: "Confirm and execute the selected action."},
			{Label: "Back", ZoneID: "btn-back", Action: navigateBack(), Help: "Return to the previous screen."},
		}
		if !noExit {
			buttons = append(buttons, displayengine.ButtonDef{Label: "Exit", ZoneID: "btn-exit", Action: tui.ConfirmExitAction(), Help: "Exit the application."})
		}
		outer.SetButtons(buttons)
	}
	outer.AddContentSection(displayengine.NewPlainTextSection("options_menu_subtitle", tui.OptionsMenuDesc))
	outer.AddContentSection(list)

	return outer
}
