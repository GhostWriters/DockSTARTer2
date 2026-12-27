package tui

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/basicterm"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

// handleKeyMsg does what a key does anywhere in the program, and gives any other to
// what has the focus. It reports false for one that the dialog, or the screen when
// none is open, still has to get.
func (m *AppModel) handleKeyMsg(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	switch m.dialog.(type) {
	case *HelpDialogModel, *displayengine.ContextMenuModel:
		// They take every key, so none does something under them.
		return m.updateDialog(msg), true
	}

	switch {
	case key.Matches(msg, displayengine.Keys.ToggleLog):
		return func() tea.Msg { return displayengine.TogglePanelMsg{} }, true

	case key.Matches(msg, displayengine.Keys.FocusPanelTitle):
		if cmd, found := m.toggleTitleFocus(); found {
			return cmd, true
		}

	// "?" is the only one of these keys that can be typed as text.
	case msg.String() == "f1" || key.Matches(msg, displayengine.Keys.Help) && !m.isTextInputActive():
		cmd := m.showHelpCmd(m.focusedPanelHelpContext(), false)
		if cmd != nil {
			m.spinFocused()
		}
		return cmd, true

	case key.Matches(msg, displayengine.Keys.ContextMenu):
		cmd := m.showContextMenuCmd()
		if cmd != nil {
			m.spinFocused()
		}
		return cmd, true

	case key.Matches(msg, displayengine.Keys.ForceQuit):
		if console.IsDaemon {
			// Ending a server would end it for everyone: it restarts.
			return func() tea.Msg {
				return restartFailed(update.ReExec(m.ctx, sessionlocks.ResolvedExePath(), reExecArgs()))
			}, true
		}
		m.Fatal = true
		return tea.Quit, true

	case key.Matches(msg, displayengine.Keys.Tab):
		return m.focusNext()

	case key.Matches(msg, displayengine.Keys.ShiftTab):
		return m.focusPrevious()
	}

	if m.backdrop.Header.GetFocus() != displayengine.HeaderFocusNone {
		if cmd, handled := m.headerKey(msg); handled {
			return cmd, true
		}
	}
	if m.panelTitleFocused && !m.dialogOverPanel() {
		m.panelTitleKey(msg)
		return nil, true
	}
	if m.panelHasKeys() {
		return m.panelKey(msg), true
	}
	return m.updateTop(msg), true
}

// toggleTitleFocus moves the focus to the title bar of what has it, or back from
// there. It reports false when that has no title bar for it.
func (m *AppModel) toggleTitleFocus() (cmd tea.Cmd, found bool) {
	switch {
	case m.dialog != nil:
		return nil, toggleTitleBar(m.dialog)
	case m.panelTitleFocused:
		m.setPanelFocus(true)
		if m.panelInputWasFocused {
			m.panelInputWasFocused = false
			return m.panel.FocusInput(), true
		}
		return nil, true
	case m.panelFocused && m.panel.PanelMode != "none":
		m.panelInputWasFocused = m.panel.InputFocused
		m.setPanelTitleFocus(true)
		return nil, true
	case m.activeScreen != nil && m.backdrop.Header.GetFocus() == displayengine.HeaderFocusNone:
		// The title bars inside the screen first, such as the editor's panes'.
		if p, ok := m.activeScreen.(displayengine.PaneTitleBarFocusable); ok && p.CyclePaneTitleFocus() {
			return nil, true
		}
		return nil, toggleTitleBar(m.activeScreen)
	}
	return nil, false
}

// toggleTitleBar gives model's title bar the focus, or takes it away. It reports
// false when model has none.
func toggleTitleBar(model any) bool {
	tb, ok := model.(displayengine.TitleBarFocusable)
	if !ok {
		return false
	}
	if tb.TitleBarFocused() {
		tb.BlurTitleBar()
	} else {
		tb.FocusTitleBar()
	}
	return true
}

// focusNext moves the focus on: from the screen to the log panel, its Command box,
// the status bar, and the screen again. A dialog has stops of its own, between
// which it moves itself; only a program box shares the focus with the panel.
func (m *AppModel) focusNext() (cmd tea.Cmd, handled bool) {
	switch {
	case m.panelHasKeys():
		if !m.panel.InputFocused && m.panel.CanFocusInput() {
			return m.panel.FocusInput(), true
		}
		if m.dialog != nil {
			m.setPanelFocus(false)
		} else {
			m.setHeaderFocus(displayengine.FirstHeaderFocus())
		}
	case m.backdrop.Header.GetFocus() != displayengine.HeaderFocusNone:
		m.setHeaderFocus(displayengine.HeaderFocusNone)
	case m.dialog != nil:
		return nil, false
	case m.panel.PanelMode != "none":
		m.setPanelFocus(true)
	default:
		m.setHeaderFocus(displayengine.FirstHeaderFocus())
	}
	return nil, true
}

// focusPrevious moves the focus back: from the screen to the status bar, the log
// panel, and the screen again (see focusNext).
func (m *AppModel) focusPrevious() (cmd tea.Cmd, handled bool) {
	switch {
	case m.panelHasKeys():
		m.setPanelFocus(false)
	case m.backdrop.Header.GetFocus() != displayengine.HeaderFocusNone:
		if m.dialog == nil && m.panel.PanelMode != "none" {
			m.setPanelFocus(true)
		} else {
			m.setHeaderFocus(displayengine.HeaderFocusNone)
		}
	case m.dialog != nil:
		return nil, false
	default:
		m.setHeaderFocus(displayengine.FirstHeaderFocus())
	}
	return nil, true
}

// headerKey does what a key does while a status bar item has the focus.
func (m *AppModel) headerKey(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	focus := m.backdrop.Header.GetFocus()
	switch {
	case key.Matches(msg, displayengine.Keys.Right):
		m.setHeaderFocus(displayengine.NextHeaderFocus(focus, 1))
	case key.Matches(msg, displayengine.Keys.Left):
		m.setHeaderFocus(displayengine.NextHeaderFocus(focus, -1))
	case key.Matches(msg, displayengine.Keys.Up, displayengine.Keys.Down):
		// Not for what's under it.
	case key.Matches(msg, displayengine.Keys.Esc):
		m.setHeaderFocus(displayengine.HeaderFocusNone)
	case key.Matches(msg, displayengine.Keys.Enter, displayengine.Keys.Space):
		if !m.awaitingAnswer() {
			cmd = headerActivate(m.backdrop.Header, focus)
			m.backdrop.InvalidateBackdropCache()
		}
	default:
		return nil, false
	}
	return cmd, true
}

// panelTitleKey does what a key does while the log panel's title bar has the focus:
// most make the panel higher or lower.
func (m *AppModel) panelTitleKey(msg tea.KeyPressMsg) {
	const page = 5
	switch {
	case key.Matches(msg, displayengine.Keys.Esc):
		m.setPanelTitleFocus(false)
	case key.Matches(msg, displayengine.Keys.Left):
		m.panel.SetWidget(displayengine.PanelWidgetUp)
	case key.Matches(msg, displayengine.Keys.Right):
		m.panel.SetWidget(displayengine.PanelWidgetDn)
	case key.Matches(msg, displayengine.Keys.Enter, displayengine.Keys.Space):
		if m.panel.ActiveWidget() == displayengine.PanelWidgetDn {
			m.resizePanel(-1)
		} else {
			m.resizePanel(1)
		}
	case key.Matches(msg, displayengine.Keys.Up):
		m.resizePanel(1)
	case key.Matches(msg, displayengine.Keys.Down):
		m.resizePanel(-1)
	case key.Matches(msg, displayengine.Keys.PageUp, displayengine.Keys.EnvReorderU):
		m.resizePanel(page)
	case key.Matches(msg, displayengine.Keys.PageDown, displayengine.Keys.EnvReorderD):
		m.resizePanel(-page)
	}
}

// panelKey does what a key does while the log panel has the focus.
func (m *AppModel) panelKey(msg tea.KeyPressMsg) tea.Cmd {
	cycle := key.Matches(msg, displayengine.Keys.CycleTab, displayengine.Keys.CycleShiftTab)
	if m.panel.InputFocused {
		if cycle {
			m.panel.Input.Blur()
			m.panel.InputFocused = false
			return nil
		}
		return m.updatePanel(msg)
	}
	switch enter := key.Matches(msg, displayengine.Keys.Enter); {
	case (cycle || enter) && m.panel.CanFocusInput():
		return m.panel.FocusInput()
	case enter, key.Matches(msg, displayengine.Keys.Space):
		return func() tea.Msg { return displayengine.TogglePanelMsg{} }
	case key.Matches(msg, displayengine.Keys.Esc):
		m.setPanelFocus(false)
		return nil
	}
	return m.updatePanel(msg)
}

// keyAliases are plain keys that stand in for a shortcut while no text
// field has focus: [ and ] for the previous and next screen element, , and .
// for the previous and next tab, < and > for the previous and next inner
// (second-level) tab.
var keyAliases = map[string]tea.KeyPressMsg{
	"[": {Code: 'p', Mod: tea.ModCtrl},
	"]": {Code: 'n', Mod: tea.ModCtrl},
	",": {Code: tea.KeyLeft, Mod: tea.ModCtrl},
	".": {Code: tea.KeyRight, Mod: tea.ModCtrl},
	"<": {Code: tea.KeyLeft, Mod: tea.ModCtrl | tea.ModShift},
	">": {Code: tea.KeyRight, Mod: tea.ModCtrl | tea.ModShift},
}

// keyAlias returns msg as the shortcut it stands in for (see keyAliases),
// unless a text field has focus, where it types. Where the focused dialog
// or screen has only one tier of tabs (it doesn't report HasInnerTabs), <
// and > move along it like , and . On vncterm, Backspace arrives as ctrl+h.
func (m *AppModel) keyAlias(msg tea.Msg) tea.Msg {
	kp, ok := msg.(tea.KeyPressMsg)
	if ok && kp.Code == 'h' && kp.Mod == tea.ModCtrl && m.connType == "local" && basicterm.Own() == basicterm.Vncterm {
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	}
	if !ok || kp.Mod&^tea.ModShift != 0 {
		return msg
	}
	text := kp.Text
	if !m.hasInnerTabs() {
		switch text {
		case "<":
			text = ","
		case ">":
			text = "."
		}
	}
	alias, ok := keyAliases[text]
	if !ok || m.isTextInputActive() {
		return msg
	}
	return alias
}

// hasInnerTabs reports whether the dialog, or the screen when none is open,
// handles the inner-tab keys itself.
func (m *AppModel) hasInnerTabs() bool {
	var target any = m.activeScreen
	if m.dialog != nil {
		target = m.dialog
	}
	t, ok := target.(interface{ HasInnerTabs() bool })
	return ok && t.HasInnerTabs()
}

// isTextInputActive reports whether a text field has the keys: the dialog's, the
// screen's (e.g. the env editor) when none is open, or the console panel's own.
func (m *AppModel) isTextInputActive() bool {
	if d := m.focusedDialog(); d != nil {
		if textInputFocused(d) {
			return true
		}
	} else if textInputFocused(m.activeScreen) {
		return true
	}
	return !m.dialogOverPanel() && textInputFocused(m.panel)
}

// textInputFocused reports whether model has a focused text field: its
// TextInputFocuser answer when it draws its own cursor, otherwise whether it
// shows a hardware cursor.
func textInputFocused(model any) bool {
	if f, ok := model.(TextInputFocuser); ok {
		return f.TextInputFocused()
	}
	if cp, ok := model.(InputCursorProvider); ok {
		_, _, _, show := cp.GetInputCursor()
		return show
	}
	return false
}

// focusedPanelHelpContext returns the displayengine.HelpContext for a focused non-screen panel
// (log panel or header element), or nil so showHelpCmd falls through to the screen/dialog.
func (m *AppModel) focusedPanelHelpContext() *displayengine.HelpContext {
	// Check title bar widget focus on active dialog or screen first.
	// Find the matching displayengine.HitRegion by ID suffix so we get the screen-specific help text.
	widgetHelpFromHits := func(model interface{}) *displayengine.HelpContext {
		wh, ok := model.(displayengine.TitleBarWidgetHelper)
		if !ok {
			return nil
		}
		suffix := wh.FocusedWidgetID()
		if suffix == "" {
			return nil
		}
		hrp, ok := model.(displayengine.HitRegionProvider)
		if !ok {
			return nil
		}
		for _, r := range hrp.GetHitRegions(0, 0) {
			if strings.HasSuffix(r.ID, "."+suffix) && r.Help != nil {
				return r.Help
			}
		}
		return nil
	}
	if m.dialog != nil {
		if h := widgetHelpFromHits(m.dialog); h != nil {
			return h
		}
	} else if m.activeScreen != nil {
		if h := widgetHelpFromHits(m.activeScreen); h != nil {
			return h
		}
	}

	if m.panelFocused {
		for _, r := range m.panel.GetHitRegions(0, 0) {
			if r.Help != nil {
				return r.Help
			}
		}
	}
	focus := m.backdrop.Header.GetFocus()
	if focus == displayengine.HeaderFocusNone {
		return nil
	}
	for _, r := range m.backdrop.Header.GetHitRegions(0, 0) {
		if headerHitFocus[r.ID] == focus && r.Help != nil {
			return r.Help
		}
	}
	return nil
}

// showHelpCmd returns a command that opens Help on what has the focus, or on
// captured, the help of something else that was clicked. screenLevelOnly leaves out
// the item that's selected. It's nil when the terminal is too small.
func (m *AppModel) showHelpCmd(captured *displayengine.HelpContext, screenLevelOnly bool) tea.Cmd {
	if w, h := displayengine.GetAvailableDialogSize(m.width, m.height, true); w < 40 || h < 10 {
		return nil
	}
	var top any = m.activeScreen
	if m.dialog != nil {
		top = m.dialog
	}
	var keys help.KeyMap = displayengine.Keys
	if h, ok := top.(help.KeyMap); ok {
		keys = h
	}
	var info displayengine.HelpContext
	if captured != nil {
		info = *captured
	} else if h, ok := top.(displayengine.HelpContextProvider); ok {
		info = h.HelpContext(displayengine.HelpContextWidth(m.width, m.height))
	}
	if screenLevelOnly {
		info.ItemTitle = ""
		info.ItemText = ""
		info.DocMarkdown = ""
		info.DocAppName = ""
	}

	connType := m.connType
	graphicsSupported := connType == "web" || m.graphicsSupported
	images := connType == "web" || m.kittyImages
	return func() tea.Msg {
		d := NewHelpDialogWithContext(keys, info, graphicsSupported)
		d.SetConnType(connType)
		d.SetImages(images)
		return displayengine.ShowDialogMsg{Dialog: d}
	}
}

// showContextMenuCmd builds a context menu for the currently focused element,
// using the same focus detection as showHelpCmd so both F1 and the context menu
// key always reflect the same focused item.
func (m *AppModel) showContextMenuCmd() tea.Cmd {
	x, y := m.width/2, m.height/2
	helpContentWidth := displayengine.HelpContextWidth(m.width, m.height)

	// Panel/header element has focus — use its displayengine.HelpContext, position near the element
	if panelCtx := m.focusedPanelHelpContext(); panelCtx != nil {
		r := displayengine.HitRegion{Help: panelCtx, Label: panelCtx.ScreenName}
		// Try to find the hit region to get its screen position
		for _, hr := range m.hitRegions {
			if hr.Help != nil && hr.Help.ScreenName == panelCtx.ScreenName && hr.Help.PageTitle == panelCtx.PageTitle {
				rx, ry := hr.X, hr.Y+hr.Height
				return m.showGlobalContextMenu(rx, ry, &r)
			}
		}
		return m.showGlobalContextMenu(x, y, &r)
	}

	// Dialog is open — use dialog's displayengine.HelpContext
	if m.dialog != nil {
		if cp, ok := m.dialog.(displayengine.HelpContextProvider); ok {
			ctx := cp.HelpContext(helpContentWidth)
			r := displayengine.HitRegion{Help: &ctx, Label: ctx.ScreenName}
			return m.showGlobalContextMenu(x, y, &r)
		}
		return m.showGlobalContextMenu(x, y, nil)
	}

	// The screen's own menu for what has the focus on it, if it has one
	if m.activeScreen != nil {
		if s, ok := m.activeScreen.(interface {
			HandleContextMenuKey() (cmd tea.Cmd, handled bool)
		}); ok {
			if cmd, handled := s.HandleContextMenuKey(); handled {
				return cmd
			}
		}
		// Fallback: use screen's displayengine.HelpContext for the global menu header
		if cp, ok := m.activeScreen.(displayengine.HelpContextProvider); ok {
			ctx := cp.HelpContext(helpContentWidth)
			r := displayengine.HitRegion{Help: &ctx, Label: ctx.ScreenName}
			return m.showGlobalContextMenu(x, y, &r)
		}
	}

	return m.showGlobalContextMenu(x, y, nil)
}

// OptionsMenuDesc describes Options in the main menu, the System Menu and
// the Options screen's subtitle.
const OptionsMenuDesc = "Customize settings"

// optionsIconMenuItems returns the status bar icon's right-click items:
// Options, as a left-click opens it, then its own items indented under it,
// opening their screens as the icon's Options would. While that Options or
// a screen from it is up, or a dialog is open, which a screen would open
// behind, they are disabled, except Flags, a dialog itself: see flagsLocked.
func (m *AppModel) optionsIconMenuItems() []displayengine.ContextMenuItem {
	if optionsIconItems == nil {
		return nil
	}
	// Inside the icon's chain every item is off, so it stays one level deep,
	// and under a dialog too; elsewhere only the page already showing is.
	busy := m.iconOptions != nil || m.dialogOpen()
	page := ""
	if m.activeScreen != nil {
		page = m.activeScreen.MenuName()
	}
	items := []displayengine.ContextMenuItem{{
		Label:    "Options",
		SubLabel: OptionsMenuDesc,
		Help:     "Open the Options menu, as clicking the icon does.",
		Disabled: busy || m.onOptions(),
		Action: tea.Sequence(
			func() tea.Msg { return displayengine.CloseDialogMsg{} },
			func() tea.Msg { return ShowOptionsMsg{} },
		),
	}}
	for _, it := range optionsIconItems(m.connType) {
		if it.IsSeparator {
			// A category heading keeps its label on the line, as the menu
			// draws it.
			items = append(items, displayengine.ContextMenuItem{IsSeparator: true, Label: it.Tag})
			continue
		}
		action := it.Action
		// Flags opens a dialog, not a screen, so it stays on in the chain.
		off := busy && it.Tag != FlagsItemTag
		item := displayengine.ContextMenuItem{
			Label:    it.Tag,
			SubLabel: it.Desc,
			Help:     it.Help,
			Disabled: off || action == nil || page != "" && page == pageForItem(it.Tag),
			Indent:   2,
			Action: tea.Sequence(
				func() tea.Msg { return displayengine.CloseDialogMsg{} },
				func() tea.Msg {
					msg := action()
					if nav, ok := msg.(NavigateMsg); ok {
						return openFromIconMsg{Screen: nav.Screen}
					}
					if _, ok := msg.(ShowGlobalFlagsMsg); ok {
						return flagsFromIconMsg{}
					}
					return msg
				},
			),
		}
		if it.Tag == FlagsItemTag {
			// A split row: the label opens the flags dialog, the arrow the
			// flags themselves. Those stay on under other dialogs, so the
			// row is off only with the flags dialog open; when the dialog
			// can't open, the row only opens the flags.
			item.SubItems = m.flagsMenuItems(0)
			item.Disabled = m.flagsOpen()
			if m.flagsLocked() {
				item.Action = nil
			}
		}
		items = append(items, item)
	}
	return append(items, displayengine.ContextMenuItem{IsSeparator: true})
}

// dialogOpen reports whether a dialog other than a context menu is open.
func (m *AppModel) dialogOpen() bool {
	if len(m.dialogStack) > 0 {
		return true
	}
	_, ctxMenu := m.dialog.(*displayengine.ContextMenuModel)
	return m.dialog != nil && !ctxMenu
}

// flagsOpen reports whether the flags dialog is showing or under another
// dialog.
func (m *AppModel) flagsOpen() bool {
	for _, d := range append([]tea.Model{m.dialog}, m.dialogStack...) {
		if _, ok := d.(*FlagsToggleDialog); ok {
			return true
		}
	}
	return false
}

// flagsLocked reports whether the flags dialog can't open: it's open
// already, or another dialog is, except a task's output box with no prompt
// of its own up, over which the flags can still change mid-run.
func (m *AppModel) flagsLocked() bool {
	if m.flagsOpen() {
		return true
	}
	top := m.focusedDialog()
	box, isBox := top.(*ProgramBoxModel)
	return top != nil && (!isBox || box.asking())
}

// onOptions reports whether an Options menu is the active screen.
func (m *AppModel) onOptions() bool {
	s, ok := m.activeScreen.(interface{ ID() string })
	return ok && s.ID() == OptionsScreenID
}

// showGlobalContextMenu shows a context menu with global actions like Help.
// It rebuilds its items when a flag in it changes (refreshFlagsMenu).
func (m *AppModel) showGlobalContextMenu(x, y int, hit *displayengine.HitRegion) tea.Cmd {
	build := func() []displayengine.ContextMenuItem { return m.globalContextMenuItems(hit) }
	// A menu from the status bar opens on its bottom border, not over its
	// rows below the item.
	y = max(y, m.backdrop.ChromeHeight()-1)
	menu := displayengine.NewContextMenuModel(x, y, m.width, m.height, build())
	menu.SetBuilder(build)
	m.spinOrigin(hit)
	return func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: menu} }
}

// spinOrigin makes the item of region hit, if it can spin, spin while the
// context menu or help opened from it is up, as a menu bar's title stays
// lit while its menu is open. Its owner stops it once they close.
func (m *AppModel) spinOrigin(hit *displayengine.HitRegion) {
	m.originSpin = nil
	if hit == nil || hit.Spin == nil {
		return
	}
	m.originSpin = hit.Spin
	hit.Spin()
	m.backdrop.InvalidateBackdropCache()
}

// spinFocused spins the item holding the keyboard focus, as spinOrigin
// does for a clicked one, for F1 and the context menu key: the topmost
// region of the last frame marked Focused.
func (m *AppModel) spinFocused() {
	for i := len(m.hitRegions) - 1; i >= 0; i-- {
		if r := m.hitRegions[i]; r.Focused && r.Spin != nil {
			m.spinOrigin(&r)
			return
		}
	}
}

// regionActivateMsg activates the status bar item or panel toggle of region
// ID, as a click on it does.
type regionActivateMsg struct{ ID string }

// regionOpensNoDialog reports whether the status bar item of region ID acts
// without opening a dialog, so it acts while a prompt waits for its answer.
func regionOpensNoDialog(id string) bool { return id == displayengine.IDHeaderTitle }

// regionActivateItem returns the item doing what a click on hit does, for the
// status bar's title and versions and the log panel's toggle. The icon and
// the flags lay out their own.
func (m *AppModel) regionActivateItem(hit *displayengine.HitRegion) (displayengine.ContextMenuItem, bool) {
	if hit == nil {
		return displayengine.ContextMenuItem{}, false
	}
	act := displayengine.ContextMenuItem{
		Action: CloseDialogThen(func() tea.Msg { return regionActivateMsg{ID: hit.ID} }),
	}
	switch hit.ID {
	case displayengine.IDHeaderTitle:
		act.Label = "Open " + version.ApplicationName + " Site"
		act.Help = "Open the project's website, as clicking the title does."
	case displayengine.IDAppVersion:
		act.Label = "Update " + version.ApplicationName
		act.Help = "Check for and apply an update, as clicking the version does."
		if update.PendingRestart() != "" {
			act.Label = "Restart " + version.ApplicationName
			act.Help = "Restart to finish the update, as clicking the version does."
		}
	case displayengine.IDTmplVersion:
		act.Label = "Update Templates"
		act.Help = "Check for and apply a template update, as clicking the version does."
	case displayengine.IDPanelToggle:
		act.Label = "Expand Log Panel"
		if m.panel.Expanded {
			act.Label = "Collapse Log Panel"
		}
		act.Help = "Show or hide the log, as clicking the panel's toggle does."
		act.Action = CloseDialogThen(func() tea.Msg { return displayengine.TogglePanelMsg{} })
		return act, true
	default:
		return displayengine.ContextMenuItem{}, false
	}
	// As clicks on them are, while a question waits for its answer.
	act.Disabled = m.awaitingAnswer() && !regionOpensNoDialog(hit.ID)
	return act, true
}

// globalContextMenuItems returns the global context menu's items for a
// right-click on hit.
func (m *AppModel) globalContextMenuItems(hit *displayengine.HitRegion) []displayengine.ContextMenuItem {
	var items []displayengine.ContextMenuItem

	header := "Main Menu"
	if hit != nil {
		if hit.ID == displayengine.IDHeaderSettings {
			// The app's name (the icon's Label), as a macOS app menu is titled.
			header = hit.Label
		} else if hit.Help != nil && hit.Help.ItemTitle != "" {
			header = hit.Help.ItemTitle
		} else if hit.Help != nil && hit.Help.ScreenName != "" {
			header = hit.Help.ScreenName
		} else if hit.Label != "" {
			header = hit.Label
		} else {
			// Fallback to ID-based labels for regions not yet fully converted to metadata
			switch hit.ID {
			case displayengine.IDAppVersion:
				header = "App Version"
			case displayengine.IDTmplVersion:
				header = "Template Version"
			case displayengine.IDHeaderFlags:
				header = "Session Flags"
			case displayengine.IDStatusBar:
				header = "Status Bar"
			case displayengine.IDPanel, displayengine.IDPanelViewport, displayengine.IDPanelToggle, displayengine.IDPanelResize:
				header = "Log Panel"
			}
		}
	}

	// For now, global menu is primarily for Help.
	items = append(items, displayengine.ContextMenuItem{IsHeader: true, Label: header})
	items = append(items, displayengine.ContextMenuItem{IsSeparator: true})
	if hit != nil && hit.ID == displayengine.IDHeaderSettings {
		items = append(items, m.optionsIconMenuItems()...)
	}
	if hit != nil && hit.ID == displayengine.IDHeaderFlags {
		// Laid out as the System Menu is: Flags, opening the dialog, a
		// line, and the flags under it.
		row := flagsRow()
		items = append(items, displayengine.ContextMenuItem{
			Label:    row.Tag,
			SubLabel: row.Desc,
			Help:     "Open the flags dialog, as clicking the flags does.",
			Disabled: m.flagsLocked(),
			Action:   CloseDialogThen(func() tea.Msg { return flagsFromMenuMsg{} }),
		}, displayengine.ContextMenuItem{IsSeparator: true})
		items = append(items, m.flagsMenuItems(2)...)
	}
	if act, ok := m.regionActivateItem(hit); ok {
		items = append(items, act, displayengine.ContextMenuItem{IsSeparator: true})
	}

	// Use the tail helper to add Clipboard and Help
	// (clipItems nil for now as global clipboard actions like Paste need a target)
	var hCtx *displayengine.HelpContext
	if hit != nil {
		hCtx = hit.HelpFor()
	}
	return displayengine.AppendContextMenuTail(items, nil, hCtx)
}
