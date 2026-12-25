package tui

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/basicterm"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

func (m *AppModel) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	// A modal dialog (anything but a non-blocking ProgramBox) owns all
	// keyboard input while open -- mirrors updateComponentFocus's own
	// panelBlockedByDialog distinction.
	_, dialogIsProgramBox := m.dialog.(*ProgramBoxModel)
	panelBlockedByDialog := m.dialog != nil && !dialogIsProgramBox

	// Specialized Help Blockade
	// If help is open, ANY key closes it and we return immediately to prevent leaks.
	if m.dialog != nil {
		if _, ok := m.dialog.(*HelpDialogModel); ok {
			var cmd tea.Cmd
			m.dialog, cmd = m.dialog.Update(msg)
			return m, logger.BatchRecoverTUI(m.ctx, cmd), true
		}
	}

	// Context Menu Blockade
	// If a context menu is open, ALL keys go to it and we return immediately to
	// prevent keys (especially ESC) from leaking through to the underlying screen.
	if m.dialog != nil {
		if _, ok := m.dialog.(*displayengine.ContextMenuModel); ok {
			var cmd tea.Cmd
			m.dialog, cmd = m.dialog.Update(msg)
			return m, logger.BatchRecoverTUI(m.ctx, cmd), true
		}
	}

	// Global Priority Actions (always work, regardless of focus)
	if key.Matches(msg, displayengine.Keys.ToggleLog) {
		return m, func() tea.Msg { return displayengine.TogglePanelMsg{} }, true
	}
	if key.Matches(msg, displayengine.Keys.FocusPanelTitle) {
		// Focus the title bar of whatever currently has focus — never silently fall through.
		if m.dialog != nil {
			// A dialog is open: toggle its title bar.
			if tb, ok := m.dialog.(displayengine.TitleBarFocusable); ok {
				if tb.TitleBarFocused() {
					tb.BlurTitleBar()
				} else {
					tb.FocusTitleBar()
				}
				return m, nil, true
			}
		} else if (m.panelFocused || m.panelTitleFocused) && m.panel.PanelMode != "none" {
			// Panel is focused (or its title bar is) — toggle panel title bar.
			if m.panelTitleFocused {
				m.setPanelTitleFocus(false)
				if m.panelInputWasFocused {
					m.panelInputWasFocused = false
					return m, m.panel.FocusInput(), true
				}
				m.setPanelFocus(true)
			} else {
				m.panelInputWasFocused = m.panel.InputFocused
				m.setPanelTitleFocus(true)
			}
			return m, nil, true
		} else if m.activeScreen != nil && m.backdrop.Header.GetFocus() == displayengine.HeaderFocusNone {
			// No dialog, no focused panel, no header focus: try any nested
			// (submenu-style) border widgets first -- e.g. the tabbed vars
			// editor's per-pane Maximize/Side-by-side/Stacked icons -- before
			// falling through to the screen's own dialog-level title bar.
			if p, ok := m.activeScreen.(displayengine.PaneTitleBarFocusable); ok {
				if p.CyclePaneTitleFocus() {
					return m, nil, true
				}
			}
			// Toggle active screen title bar.
			if tb, ok := m.activeScreen.(displayengine.TitleBarFocusable); ok {
				if tb.TitleBarFocused() {
					tb.BlurTitleBar()
				} else {
					tb.FocusTitleBar()
				}
				return m, nil, true
			}
		}
		// No displayengine.TitleBarFocusable target found — ignore.
	}
	// "?" is Help's only printable-character binding (every other global
	// shortcut here is a function key or ctrl/alt combo, never something a
	// user would type as literal text) -- so it's the one case in this
	// "always works" block that must defer to a focused text input instead
	// of hijacking the keystroke. F1 has no such conflict and always opens
	// help.
	if msg.String() == "f1" || key.Matches(msg, displayengine.Keys.Help) && !m.isTextInputActive() {
		cmd := m.showHelpCmd(m.focusedPanelHelpContext(), false)
		if cmd != nil {
			m.spinFocused()
		}
		return m, cmd, true
	}
	if key.Matches(msg, displayengine.Keys.ContextMenu) {
		cmd := m.showContextMenuCmd()
		if cmd != nil {
			m.spinFocused()
		}
		return m, cmd, true
	}
	if key.Matches(msg, displayengine.Keys.ForceQuit) {
		if console.IsDaemon {
			// In server mode Ctrl-\ restarts the TUI rather than killing the daemon.
			return m, func() tea.Msg {
				var reExecArgs []string
				if console.NonInteractive {
					reExecArgs = append(reExecArgs, "--non-interactive")
				}
				reExecArgs = append(reExecArgs, "--server-daemon")
				_ = update.ReExec(m.ctx, registeredExePath, reExecArgs)
				return nil
			}, true
		}
		m.Fatal = true
		return m, tea.Quit, true
	}

	// Cycle: Screen -> panel viewport -> Input bar -> Header (one stop; Left/Right
	// navigate its internal Flags/App/Tmpl elements once focused) -> Screen
	if key.Matches(msg, displayengine.Keys.Tab) {
		if m.panelFocused {
			// If panel is expanded and input not yet focused, Tab → input bar.
			if m.panel.Expanded && !m.panel.InputFocused && !m.panel.SessionActive() {
				return m, m.panel.FocusInput(), true
			}
			// Viewport focused (inputFocused already handled above): Tab → exit panel to header / dialog.
			if m.dialog != nil {
				m.setPanelFocus(false)
				return m, nil, true
			}
			m.setHeaderFocus(m.headerEntryFocus())
			return m, nil, true
		} else if m.dialog != nil {
			// Dialog open: pass Tab through to the dialog (not handled here).
			return m, nil, false
		} else if m.backdrop.Header.GetFocus() != displayengine.HeaderFocusNone {
			m.setHeaderFocus(displayengine.HeaderFocusNone)
			return m, nil, true
		} else if m.panel.PanelMode != "none" {
			// From screen to panel viewport
			m.setPanelFocus(true)
			return m, nil, true
		} else {
			// Panel disabled: skip straight to the header.
			m.setHeaderFocus(m.headerEntryFocus())
			return m, nil, true
		}
	}

	if key.Matches(msg, displayengine.Keys.ShiftTab) {
		if m.panelFocused {
			m.setPanelFocus(false)
			return m, nil, true
		} else if m.backdrop.Header.GetFocus() != displayengine.HeaderFocusNone {
			if m.panel.PanelMode != "none" {
				m.setPanelFocus(true)
			} else {
				// Panel disabled: skip straight back to the screen.
				m.setHeaderFocus(displayengine.HeaderFocusNone)
			}
			return m, nil, true
		} else {
			// From screen to header -- same entry point as Tab.
			if m.dialog != nil {
				// Dialog open: pass ShiftTab through to the dialog (not handled here).
				return m, nil, false
			}
			m.setHeaderFocus(m.headerEntryFocus())
			return m, nil, true
		}
	}

	// Arrow Key Navigation within Header
	// We handle this regardless of m.dialog != nil because the header should trap its keys if focused
	if m.backdrop.Header.GetFocus() != displayengine.HeaderFocusNone {
		// Left and Right move along the stops (see NextHeaderFocus).
		if key.Matches(msg, displayengine.Keys.Right) {
			m.setHeaderFocus(displayengine.NextHeaderFocus(m.backdrop.Header.GetFocus(), 1))
			return m, nil, true
		}
		if key.Matches(msg, displayengine.Keys.Left) {
			m.setHeaderFocus(displayengine.NextHeaderFocus(m.backdrop.Header.GetFocus(), -1))
			return m, nil, true
		}
		// Trap Up/Down keys so they don't leak to underlying screens/dialogs
		if key.Matches(msg, displayengine.Keys.Up) || key.Matches(msg, displayengine.Keys.Down) {
			return m, nil, true
		}
		// Escape to return to screen
		if key.Matches(msg, displayengine.Keys.Esc) {
			m.setHeaderFocus(displayengine.HeaderFocusNone)
			return m, nil, true
		}
	}

	// Handle Enter/Space on focused header items
	if (key.Matches(msg, displayengine.Keys.Enter) || key.Matches(msg, displayengine.Keys.Space)) && m.backdrop.Header.GetFocus() != displayengine.HeaderFocusNone {
		if m.awaitingAnswer() {
			return m, nil, true // see awaitingAnswer
		}
		cmd := headerActivate(m.backdrop.Header, m.backdrop.Header.GetFocus())
		m.backdrop.InvalidateBackdropCache()
		return m, cmd, true
	}

	// Panel Title Bar Focus: keyboard resize actions.
	if m.panelTitleFocused && !panelBlockedByDialog {
		if key.Matches(msg, displayengine.Keys.Esc) {
			m.setPanelTitleFocus(false)
			return m, nil, true
		}
		if key.Matches(msg, displayengine.Keys.Left) {
			m.panel.SetWidget(displayengine.PanelWidgetUp)
			return m, nil, true
		}
		if key.Matches(msg, displayengine.Keys.Right) {
			m.panel.SetWidget(displayengine.PanelWidgetDn)
			return m, nil, true
		}
		if key.Matches(msg, displayengine.Keys.Enter) || msg.String() == " " {
			if m.panel.ActiveWidget() == displayengine.PanelWidgetDn {
				m.panel.ResizeBy(-1)
			} else {
				m.panel.ResizeBy(1)
			}
			m.applyPanelMax()
			m.refreshPanelLayout()
			return m, nil, true
		}
		const coarseDelta = 5
		switch {
		case key.Matches(msg, displayengine.Keys.EnvReorderU):
			m.panel.ResizeBy(coarseDelta)
			m.applyPanelMax()
			m.refreshPanelLayout()
			return m, nil, true
		case key.Matches(msg, displayengine.Keys.EnvReorderD):
			m.panel.ResizeBy(-coarseDelta)
			m.applyPanelMax()
			m.refreshPanelLayout()
			return m, nil, true
		case key.Matches(msg, displayengine.Keys.Up):
			m.panel.ResizeBy(1)
			m.applyPanelMax()
			m.refreshPanelLayout()
			return m, nil, true
		case key.Matches(msg, displayengine.Keys.Down):
			m.panel.ResizeBy(-1)
			m.applyPanelMax()
			m.refreshPanelLayout()
			return m, nil, true
		case key.Matches(msg, displayengine.Keys.PageUp):
			m.panel.ResizeBy(coarseDelta)
			m.applyPanelMax()
			m.refreshPanelLayout()
			return m, nil, true
		case key.Matches(msg, displayengine.Keys.PageDown):
			m.panel.ResizeBy(-coarseDelta)
			m.applyPanelMax()
			m.refreshPanelLayout()
			return m, nil, true
		}
		return m, nil, true
	}

	// Focused Log Panel Actions
	// When log panel is focused, it gets all scroll/navigation keys exclusively.
	// We handle this AFTER global cycling (Tab/ShiftTab) so we don't trap those keys.
	if m.panelFocused && !panelBlockedByDialog {
		if m.panel.InputFocused {
			// Physical Tab/Shift+Tab only (not "."/","): cycle back to viewport.
			if kp, ok := msg.(tea.KeyPressMsg); ok && (kp.String() == "tab" || kp.String() == "shift+tab") {
				m.panel.Input.Blur()
				m.panel.InputFocused = false
				return m, nil, true
			}
			// Input bar has focus: forward all keys (Esc handled inside the panel).
			updated, cmd := m.panel.Update(msg)
			m.panel = updated.(displayengine.PanelModel)
			return m, logger.BatchRecoverTUI(m.ctx, cmd), true
		}
		// Viewport-focused: Esc unfocuses the panel.
		if key.Matches(msg, displayengine.Keys.Esc) {
			m.setPanelFocus(false)
			return m, nil, true
		}
		// Tab/Shift+Tab: cycle to input bar (two-section dialog cycle).
		if key.Matches(msg, displayengine.Keys.CycleTab) || key.Matches(msg, displayengine.Keys.CycleShiftTab) {
			if m.panel.Expanded && !m.panel.SessionActive() {
				return m, m.panel.FocusInput(), true
			}
		}
		// Enter focuses the input bar (if panel is expanded and not session-locked).
		if key.Matches(msg, displayengine.Keys.Enter) {
			if m.panel.Expanded && !m.panel.SessionActive() {
				return m, m.panel.FocusInput(), true
			}
			return m, func() tea.Msg { return displayengine.TogglePanelMsg{} }, true
		}
		// Space toggles the panel open/closed.
		if msg.String() == " " {
			return m, func() tea.Msg { return displayengine.TogglePanelMsg{} }, true
		}
		// All other keys go to the panel viewport.
		updated, cmd := m.panel.Update(msg)
		m.panel = updated.(displayengine.PanelModel)
		return m, logger.BatchRecoverTUI(m.ctx, cmd), true
	}

	// Modal Dialog Support
	// Key events only go to the dialog if it is focused; non-key messages always pass through.
	if m.dialog != nil {
		_, isKey := msg.(tea.KeyPressMsg)
		dialogFocused := true
		if focusable, ok := m.dialog.(interface{ IsFocused() bool }); ok {
			dialogFocused = focusable.IsFocused()
		}
		if !isKey || dialogFocused {
			var cmd tea.Cmd
			m.dialog, cmd = m.dialog.Update(msg)
			// Ensure helpline reflects current state after update
			if h, ok := m.dialog.(interface{ HelpText() string }); ok {
				m.backdrop.SetHelpText(h.HelpText())
			}
			return m, logger.BatchRecoverTUI(m.ctx, cmd), true
		}
	}

	// Active Screen Support (fallback)
	if m.activeScreen != nil {
		updated, cmd := m.activeScreen.Update(msg)
		if screen, ok := updated.(ScreenModel); ok {
			m.activeScreen = screen
		}
		// Ensure helpline reflects current state after update
		m.backdrop.SetHelpText(m.activeScreen.HelpText())
		return m, logger.BatchRecoverTUI(m.ctx, cmd), true
	}

	return m, nil, false
}

// shouldForwardResult reports whether a displayengine.CloseDialogMsg.Result needs to be
// forwarded to the active screen rather than silently dropped.
// Bool and promptResultMsg are consumed internally by pending channel listeners;
// everything else (e.g. ApplyVarValueMsg from a context menu) must reach the screen.
func shouldForwardResult(result any) bool {
	if result == nil {
		return false
	}
	if _, ok := result.(bool); ok {
		return false
	}
	if _, ok := result.(promptResultMsg); ok {
		return false
	}
	return true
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

// isTextInputActive reports whether a text field has focus anywhere -- the
// dialog, the active screen (e.g. the env editor), or the console panel's
// own input, checked in the same priority order View() uses to place the
// hardware cursor (see model_view.go).
func (m *AppModel) isTextInputActive() bool {
	if m.dialog != nil && textInputFocused(m.dialog) {
		return true
	}
	if m.activeScreen != nil && textInputFocused(m.activeScreen) {
		return true
	}
	return textInputFocused(m.panel)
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

// showHelpCmd returns a command that builds and shows the context-sensitive help dialog.
func (m *AppModel) showHelpCmd(capturedCtx *displayengine.HelpContext, screenLevelOnly bool) tea.Cmd {
	var km help.KeyMap = displayengine.Keys
	var contextInfo displayengine.HelpContext
	availW, availH := displayengine.GetAvailableDialogSize(m.width, m.height, true)
	if availW < 40 || availH < 10 {
		// Terminal too small for help dialog
		return nil
	}
	helpContentWidth := displayengine.HelpContextWidth(m.width, m.height)

	if capturedCtx != nil {
		contextInfo = *capturedCtx
		// Try to find a keymap from focus anyway, as context captured might not include km
		if m.dialog != nil {
			if h, ok := m.dialog.(help.KeyMap); ok {
				km = h
			}
		} else if m.activeScreen != nil {
			if h, ok := m.activeScreen.(help.KeyMap); ok {
				km = h
			}
		}
	} else if m.dialog != nil {
		if h, ok := m.dialog.(help.KeyMap); ok {
			km = h
		}
		if cp, ok := m.dialog.(displayengine.HelpContextProvider); ok {
			contextInfo = cp.HelpContext(helpContentWidth)
		}
	} else if m.activeScreen != nil {
		if h, ok := m.activeScreen.(help.KeyMap); ok {
			km = h
		}
		if cp, ok := m.activeScreen.(displayengine.HelpContextProvider); ok {
			contextInfo = cp.HelpContext(helpContentWidth)
		}
	}

	if screenLevelOnly {
		contextInfo.ItemTitle = ""
		contextInfo.ItemText = ""
		contextInfo.DocMarkdown = ""
		contextInfo.DocAppName = ""
	}

	graphicsSupported := m.connType == "web" || m.graphicsSupported
	connType := m.connType
	images := m.connType == "web" || m.kittyImages
	return func() tea.Msg {
		d := NewHelpDialogWithContext(km, contextInfo, graphicsSupported)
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

	// Active screen — let it handle via HandleContextMenuKey if it can
	if m.activeScreen != nil {
		if ckh, ok := m.activeScreen.(interface {
			HandleContextMenuKey() (tea.Model, tea.Cmd, bool)
		}); ok {
			if updated, cmd, handled := ckh.HandleContextMenuKey(); handled {
				m.activeScreen = updated.(ScreenModel)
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
	top := m.dialog
	if _, ok := top.(*displayengine.ContextMenuModel); ok {
		top = nil
		if n := len(m.dialogStack); n > 0 {
			top = m.dialogStack[n-1]
		}
	}
	pb, taskBox := top.(*ProgramBoxModel)
	return top != nil && (!taskBox || pb.subDialog != nil)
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
	if m.backdrop != nil {
		if border := m.backdrop.Header.Height(); y < border {
			y = border
		}
	}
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
	if m.backdrop != nil {
		m.backdrop.InvalidateBackdropCache()
	}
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
		if update.RestartPending {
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
	// A dialog the status bar opens would be taken as a waiting prompt's
	// answer, as a click would (see the status bar hits in model_mouse.go).
	// The site opens no dialog.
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
