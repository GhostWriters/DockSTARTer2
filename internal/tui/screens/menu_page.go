package screens

import (
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// menuPage describes a page with a list of items to go on from.
type menuPage struct {
	id       string
	name     string // what -M calls it, if anything
	title    string
	prompt   string // the line above the list
	help     string // what Help tells about the page
	itemKind string // what Help calls an item
	items    []displayengine.MenuItem
	isRoot   bool // nothing is under it to go back to
	noExit   bool
}

// newMenuPage makes the page p, and returns the list on it too.
func newMenuPage(p menuPage, connType string) (page, list *displayengine.MenuModel) {
	list = displayengine.NewMenuModel(displayengine.IDListPanel, "", "", p.items)
	list.SetConnType(connType)
	list.SetHelpPageText(p.help)
	list.SetHelpItemPrefix(p.itemKind)
	list.SetSubMenuMode(true)
	list.SetVariableHeight(true)
	list.SetMaximized(true)
	list.SetNoLeftMargin(true) // the page has one beside its sections

	buttons := []displayengine.ButtonDef{{
		Label: "Select", ZoneID: "btn-select", Help: "Execute the selected action.",
		Action: displayengine.Do(func() tea.Cmd { return list.SelectedItem().Action }),
	}}
	if !p.isRoot {
		buttons = append(buttons, displayengine.ButtonDef{
			Label: "Back", ZoneID: displayengine.IDBackButton, Help: "Return to the previous screen.", Action: navigateBack(),
		})
	}
	if !p.noExit {
		buttons = append(buttons, displayengine.ButtonDef{
			Label: "Exit", ZoneID: displayengine.IDExitButton, Help: "Exit the application.", Action: tui.ConfirmExitAction(),
		})
	}

	page = displayengine.NewMenuModel(p.id, p.title, "", nil)
	page.SetMenuName(p.name)
	page.SetButtons(buttons)
	page.AddContentSection(displayengine.NewPlainTextSection(p.id+"_subtitle", p.prompt))
	page.AddContentSection(list)
	return page, list
}
