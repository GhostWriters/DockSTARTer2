package screens

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// sectionPage is a page that's a menu with sections in it. A screen that is one embeds it,
// and has from it what the session does with every page.
type sectionPage struct {
	outerMenu     *displayengine.MenuModel
	about         string // the page's help, for the sections without one of their own
	width, height int
}

func (p *sectionPage) Title() string    { return p.outerMenu.Title() }
func (p *sectionPage) HelpText() string { return p.outerMenu.HelpText() }

func (p *sectionPage) SetSize(width, height int) {
	p.width, p.height = width, height
	p.outerMenu.SetSize(width, height)
}

// ViewString draws the page. It divides the room among the sections each time, as what's
// in them changes how high they are.
func (p *sectionPage) ViewString() string {
	p.outerMenu.SetSize(p.width, p.height)
	return p.outerMenu.ViewString()
}

func (p *sectionPage) View() tea.View { return tea.NewView(p.ViewString()) }

func (p *sectionPage) GetHitRegions(offsetX, offsetY int) []displayengine.HitRegion {
	return p.outerMenu.GetHitRegions(offsetX, offsetY)
}

func (p *sectionPage) SetFocused(focused bool)     { p.outerMenu.SetFocused(focused) }
func (p *sectionPage) SetListFocusOverride(v bool) { p.outerMenu.SetListFocusOverride(v) }
func (p *sectionPage) FocusTitleBar()              { p.outerMenu.FocusTitleBar() }
func (p *sectionPage) BlurTitleBar()               { p.outerMenu.BlurTitleBar() }
func (p *sectionPage) TitleBarFocused() bool       { return p.outerMenu.TitleBarFocused() }
func (p *sectionPage) IsDragging() bool            { return p.outerMenu.IsDragging() }

func (p *sectionPage) SetCommandLocked(locked bool) { p.outerMenu.SetCommandLocked(locked) }
func (p *sectionPage) ClearProcessingState()        { p.outerMenu.ClearProcessingState() }
func (p *sectionPage) AdvanceSpinners(now time.Time) bool {
	return p.outerMenu.AdvanceSpinners(now)
}

// EscapeAction returns what Esc does, for the status bar's icon.
func (p *sectionPage) EscapeAction() tea.Cmd { return p.outerMenu.EscapeAction() }

// HandleContextMenuKey opens the context menu of the row with the focus.
func (p *sectionPage) HandleContextMenuKey() (cmd tea.Cmd, handled bool) {
	return p.outerMenu.HandleContextMenuKey()
}

// HelpContext returns the help of what has the focus.
func (p *sectionPage) HelpContext(maxWidth int) displayengine.HelpContext {
	help := p.outerMenu.HelpContext(maxWidth)
	help.ScreenName, help.PageTitle = p.Title(), "Description"
	if help.PageText == "" {
		help.PageText = p.about
	}
	return help
}

// newSection returns a list to put in a page, without its rows. helpPrefix goes before a
// row's name in its help.
func newSection(id, title, helpPrefix string) *displayengine.MenuModel {
	menu := displayengine.NewMenuModel(id, title, "", nil)
	menu.SetHelpItemPrefix(helpPrefix)
	menu.SetSubMenuMode(true)
	menu.SetIsDialog(false)
	menu.SetButtons([]displayengine.ButtonDef{})
	menu.SetMaximized(true)
	return menu
}

// stagedPage is what the buttons of a page do whose changes are staged until they're applied.
type stagedPage struct {
	id, title      string
	isRoot, noExit bool   // without a page to go back to; without an Exit button
	what           string // the settings, for "Apply and save … settings."
	resetHelp      string
	apply, reset   func() tea.Cmd // called in the session's Update
	changed        func() bool    // whether there are changes to apply, or to lose
	resettable     func() bool    // whether Reset has some to discard
}

// newMenu returns the menu around the page's sections, with its title and buttons.
func (p stagedPage) newMenu() *displayengine.MenuModel {
	menu := displayengine.NewMenuModel(p.id, p.title, "", nil)
	buttons := []displayengine.ButtonDef{
		{Label: "Apply", ZoneID: "btn-select", Action: displayengine.Do(p.apply), Help: "Apply and save " + p.what + " settings.",
			Disabled: func() bool { return !p.changed() }},
		{Label: "Reset", ZoneID: displayengine.IDResetButton, Action: displayengine.Do(p.reset), Help: p.resetHelp,
			Disabled: func() bool { return !p.resettable() }},
	}
	if !p.isRoot {
		buttons = append(buttons, displayengine.ButtonDef{Label: "Back", ZoneID: displayengine.IDBackButton, Help: "Return to the previous screen.",
			Action: leavePage(p.changed, "Discard the unapplied "+p.what+" changes?")})
		menu.SetDisabledEnterFallback(displayengine.IDBackButton)
	}
	if !p.noExit {
		buttons = append(buttons, displayengine.ButtonDef{Label: "Exit", ZoneID: displayengine.IDExitButton, Help: "Exit the application.",
			Action: tui.ConfirmExitAction()})
	}
	menu.SetButtons(buttons)
	menu.ConfigureWidgets(displayengine.ResetIconPressing(menu, displayengine.IDResetButton, displayengine.Do(p.reset)),
		displayengine.WidgetHelp, displayengine.WidgetClose)
	menu.SetSuppressChildProcessingMark(true) // a row that opens a dialog doesn't press Apply
	return menu
}

// pressReset presses the page's Reset button.
func (p *sectionPage) pressReset(reset func() tea.Cmd) tea.Cmd {
	return p.outerMenu.SetProcessingBtnDeferred(displayengine.IDResetButton, displayengine.Do(reset))
}

// leavePage returns the command for a page's Back button. While changed reports that there
// are changes to lose, it asks question before it goes back.
func leavePage(changed func() bool, question string) tea.Cmd {
	return displayengine.Do(func() tea.Cmd {
		if !changed() {
			return navigateBack()
		}
		return func() tea.Msg {
			return tui.ShowConfirmDialogMsg{
				Title:    "Unapplied Changes",
				Question: question,
				OnResult: func(yes bool) tea.Cmd {
					if !yes {
						return nil
					}
					return navigateBack()
				},
			}
		}
	})
}
