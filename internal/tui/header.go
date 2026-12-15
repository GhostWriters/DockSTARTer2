package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

// ShowWebDisplaySettingsMsg requests the web display settings dialog
type ShowWebDisplaySettingsMsg struct{}

// ShowGlobalFlagsMsg requests the flags toggle dialog
type ShowGlobalFlagsMsg struct{}

// ShowPendingRestartMsg requests the pending restart confirmation dialog
type ShowPendingRestartMsg struct{}

// ShowOptionsMsg opens the Options menu, or goes Back out of it and any
// screen it opened.
type ShowOptionsMsg struct{}

// openFromIconMsg opens Screen from the status bar icon's right-click menu,
// treated like the Options menu the icon opens.
type openFromIconMsg struct{ Screen ScreenModel }

// flagsFromIconMsg opens the flags dialog from the status bar icon's
// right-click menu, so the icon spins while it is open.
type flagsFromIconMsg struct{}

// OptionsScreenID is the Options menu screen's ID.
const OptionsScreenID = "options_menu_outer"

// headerUpdate handles header interaction messages, dispatching app-level
// actions (navigation, updates) in response to clicks/hits on displayengine.HeaderModel's
// rendered regions. displayengine.HeaderModel itself (rendering, hit regions, focus state)
// lives in classic; this is the app-wiring half that reacts to those hits.
func headerUpdate(h *displayengine.HeaderModel, msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case displayengine.LayerHitMsg:
		if msg.ID == displayengine.IDStatusBar {
			// A click on the bar's empty space enters it as Tab does: the first stop.
			if h.GetFocus() == displayengine.HeaderFocusNone {
				h.SetFocus(displayengine.FirstHeaderFocus())
			}
			return h, nil
		}
		if msg.Button == displayengine.HoverButton {
			// Focus-only hit (e.g. click blocked by open dialog) — update focus without triggering action.
			if f, ok := headerHitFocus[msg.ID]; ok {
				h.SetFocus(f)
			}
			return h, nil
		}
		_, cmd := headerHandleHit(h, msg.ID)
		return h, cmd

	case displayengine.LayerWheelMsg:
		if msg.ID == displayengine.IDStatusBar {
			// The scroll wheel moves along the stops (see NextHeaderFocus).
			switch msg.Button {
			case tea.MouseWheelUp:
				h.SetFocus(displayengine.NextHeaderFocus(h.GetFocus(), -1))
			case tea.MouseWheelDown:
				h.SetFocus(displayengine.NextHeaderFocus(h.GetFocus(), 1))
			}
			return h, nil
		}
	}

	if _, ok := msg.(displayengine.RefreshHeaderMsg); ok {
		h.SyncFlags()
		return h, nil
	}

	// Middle-click (displayengine.ToggleFocusedMsg) activates the currently focused item.
	if _, ok := msg.(displayengine.ToggleFocusedMsg); ok {
		return h, headerActivate(h, h.GetFocus())
	}

	return h, nil
}

// headerHitFocus is the focus stop of each status bar click area.
var headerHitFocus = map[string]displayengine.HeaderFocus{
	displayengine.IDHeaderSettings:   displayengine.HeaderFocusSettings,
	displayengine.IDHeaderFlags:      displayengine.HeaderFocusFlags,
	displayengine.IDHeaderTitle:      displayengine.HeaderFocusTitle,
	displayengine.IDAppVersion:       displayengine.HeaderFocusApp,
	displayengine.IDTmplVersion:      displayengine.HeaderFocusTmpl,
	displayengine.IDHeaderWebDisplay: displayengine.HeaderFocusWebDisplay,
}

// headerHandleHit handles a hit result from the compositor: it focuses
// the item clicked and activates it.
func headerHandleHit(h *displayengine.HeaderModel, id string) (bool, tea.Cmd) {
	f, ok := headerHitFocus[id]
	if !ok {
		return false, nil
	}
	h.SetFocus(f)
	return true, headerActivate(h, f)
}

// headerActivate runs a status bar item's action, as Enter, a click or a
// middle-click does. An item opening a dialog spins while it is up.
func headerActivate(h *displayengine.HeaderModel, f displayengine.HeaderFocus) tea.Cmd {
	switch f {
	case displayengine.HeaderFocusSettings:
		// Options is a screen, not a dialog: the keys go to it.
		h.SetFocus(displayengine.HeaderFocusNone)
		return func() tea.Msg { return ShowOptionsMsg{} }
	case displayengine.HeaderFocusTitle:
		return OpenAppLink(context.Background(), displayengine.ProjectURL, version.ApplicationName+" Site")
	case displayengine.HeaderFocusFlags:
		h.StartProcessing(f)
		return func() tea.Msg { return ShowGlobalFlagsMsg{} }
	case displayengine.HeaderFocusWebDisplay:
		h.StartProcessing(f)
		return func() tea.Msg { return ShowWebDisplaySettingsMsg{} }
	case displayengine.HeaderFocusApp:
		h.StartProcessing(f)
		if update.RestartPending {
			return func() tea.Msg { return ShowPendingRestartMsg{} }
		}
		return TriggerAppUpdate()
	case displayengine.HeaderFocusTmpl:
		h.StartProcessing(f)
		return TriggerTemplateUpdate()
	}
	return nil
}
