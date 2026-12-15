package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

// interactionWindow is how recently a wheel event must have landed on a
// component for panelInteractionActive/dialogInteractionActive to still
// consider it active. Mirrors the frame budget below.
func (m *AppModel) interactionWindow() time.Duration {
	interval := time.Duration(m.config.Appearance.ForConnType(m.connType).RefreshRate) * time.Millisecond
	if interval <= 0 {
		interval = 100 * time.Millisecond
	}
	return interval
}

// panelInteractionActive reports whether the log panel is being dragged or
// was just wheel-scrolled. Streamed output should only coalesce its render
// against the log panel specifically when this is true -- mouse activity
// elsewhere on screen must not affect it.
func (m *AppModel) panelInteractionActive() bool {
	if m.panel.ResizeDrag.Dragging || m.panelSbDrag.Dragging {
		return true
	}
	return time.Since(m.lastPanelInteraction) < m.interactionWindow()
}

// dialogInteractionActive reports whether the modal dialog (e.g. a
// ProgramBox) is being scrollbar-dragged or was just wheel-scrolled.
// Streamed output should only coalesce its render against the dialog
// specifically when this is true -- mouse activity elsewhere must not
// affect it.
func (m *AppModel) dialogInteractionActive() bool {
	type dragger interface{ IsDragging() bool }
	if d, ok := m.dialog.(dragger); ok && d.IsDragging() {
		return true
	}
	return time.Since(m.lastDialogInteraction) < m.interactionWindow()
}

// interactionRenderDue reports whether enough time has passed since the last
// coalesced render to allow another one, and if so records now as the new
// baseline. Mirrors the frame budget already driving the FPS ticker
// (the session's appearance refresh rate), so a coalesced drag or scroll never renders
// more often than the ticker would flush to the terminal anyway.
func (m *AppModel) interactionRenderDue() bool {
	now := time.Now()
	if now.Sub(m.lastInteractionRender) < m.interactionWindow() {
		return false
	}
	m.lastInteractionRender = now
	return true
}

// isButtonHitID returns true if the hit ID belongs to a button region.
// Button IDs from menus use the "btn-" prefix; button IDs from screens/dialogs
// use the "_button" suffix (e.g. "apply_button", "back_button", "exit_button").
func isButtonHitID(id string) bool {
	return strings.HasPrefix(id, "btn-") ||
		strings.HasSuffix(id, "_button") ||
		strings.Contains(id, ".") // Standard pattern for dialog buttons (dialogID.ZoneID)
}

// awaitingAnswer reports whether a confirm or prompt is waiting for its
// answer (see pendingConfirm, pendingPrompt): the header's flags and version
// items don't open their dialogs then, since closing one would be taken as
// that answer.
func (m *AppModel) awaitingAnswer() bool {
	return m.pendingConfirm != nil || m.pendingConfirmOnResult != nil || m.pendingPrompt != nil
}

// hitIDToPanelID converts a hit ID to its parent panel ID for hover-based interactions.
func hitIDToPanelID(hitID string) string {
	// 1. Map menu item IDs ("item-<panelID>-<index>") to their parent panel IDs.
	if strings.HasPrefix(hitID, "item-") {
		parts := strings.Split(hitID, "-")
		if len(parts) >= 3 {
			return strings.Join(parts[1:len(parts)-1], "-")
		}
		return displayengine.IDListPanel
	}

	// 2. Normalize prefixed IDs (e.g. "menuID.list_panel" -> "menuID")
	// For multi-panel focus, we need the parent component ID (e.g. "options_panel")
	// rather than the generic internal zone ID ("list_panel").
	effectiveID := hitID
	if strings.Contains(hitID, ".") {
		parts := strings.Split(hitID, ".")
		effectiveID = parts[0]
	}

	// 3. Map button IDs to the button panel ONLY IF they are panel-level buttons in a sub-menu.
	// We want global buttons like Apply/Back/Exit to fall through to normal `MouseLeft` routing,
	// so they don't get caught in the panel-hover -> displayengine.ToggleFocusedMsg auto-activation branch.
	if strings.HasPrefix(effectiveID, "btn-") || effectiveID == displayengine.IDApplyButton || effectiveID == displayengine.IDBackButton || effectiveID == displayengine.IDExitButton {
		return displayengine.IDButtonPanel
	}

	// 4. Panel IDs themselves
	if effectiveID == displayengine.IDThemePanel || effectiveID == displayengine.IDOptionsPanel || effectiveID == displayengine.IDListPanel ||
		effectiveID == displayengine.IDOverridePanel || effectiveID == displayengine.IDTintPanel ||
		effectiveID == displayengine.IDPanelViewport || effectiveID == displayengine.IDButtonPanel {
		return effectiveID
	}

	// 4b. Scrollable list regions in dialogs: map to displayengine.IDListPanel so wheel uses
	// hover+displayengine.LayerWheelMsg routing instead of the focus-snap generic path.
	if effectiveID == "setvalue_list" || effectiveID == "addvar_templates" || effectiveID == "addvar_stock" || effectiveID == "addvar_manage" {
		return displayengine.IDListPanel
	}

	// 5. Base Menu IDs (the background region of a displayengine.MenuModel).
	// If the user hovers the background of a menu, we still want the wheel to scroll the list.
	// Common screen IDs are "main_menu", "config_menu", "options_menu", "app_selection", "global_flags"
	// Rather than hardcoding every ID, if it's not a known panel/button but has a hit, it's likely a menu background.
	if hitID != "" && hitID != displayengine.IDStatusBar && hitID != displayengine.IDAppVersion && hitID != displayengine.IDTmplVersion && hitID != displayengine.IDHeaderFlags && hitID != displayengine.IDPanel && hitID != displayengine.IDPanelToggle && hitID != displayengine.IDPanelResize && hitID != displayengine.IDPanelResizeUp && hitID != displayengine.IDPanelResizeDn {
		return effectiveID
	}

	return ""
}

// handleMouseMsg processes mouse input.
// Returns (model, cmd, handled) where handled indicates if the event was consumed.
func (m *AppModel) handleMouseMsg(msg tea.MouseMsg) (tea.Model, tea.Cmd, bool) {
	// 1. RESIZE DRAG PRIORITY: If log panel is dragging, it intercepts EVERYTHING
	if m.panel.ResizeDrag.Dragging {
		prevHeight := m.panel.PanelHeight
		updated, cmd := m.panel.Update(msg)
		m.panel = updated.(displayengine.PanelModel)

		// Only resize downstream components when the panel height actually changed.
		// Mouse motion events fire at pixel resolution but terminal rows span many
		// pixels, so many consecutive events map to the same row — skipping the
		// resize avoids invalidating the menu render cache and recomputing shadows
		// on those no-op frames.
		if m.panel.PanelHeight != prevHeight {
			m.backdrop.SetSize(m.width, m.backdropHeight())

			caW, caH := m.getContentArea()
			if m.activeScreen != nil {
				m.activeScreen.SetSize(caW, caH)
			}
			if m.dialog != nil {
				if sizable, ok := m.dialog.(interface{ SetSize(int, int) }); ok {
					sizable.SetSize(caW, caH)
				}
			}
		}
		return m, cmd, true
	}

	// 1b. LOG PANEL SCROLLBAR DRAG PRIORITY: If the log-panel scrollbar thumb is being dragged,
	// intercept all mouse events for proportional scrolling.
	if m.panelSbDrag.Dragging {
		if _, ok := msg.(tea.MouseReleaseMsg); ok {
			m.panelSbDrag.StopDrag()
			return m, nil, true
		}
		if motion, ok := msg.(tea.MouseMotionMsg); ok {
			updated, changed := m.panel.DragScrollbar(motion.Y, &m.panelSbDrag, m.panelSbAbsTopY, m.panelSbInfo)
			if changed {
				m.panel = updated
			}
			return m, nil, true
		}
		return m, nil, true
	}

	// 1c. CONSOLE INPUT TEXT DRAG: while a drag selects the Command box's
	// text, its motion and release go to the panel, wherever the mouse is.
	if m.panel.Input.IsSelecting() {
		switch msg.(type) {
		case tea.MouseMotionMsg, tea.MouseReleaseMsg:
			updated, cmd := m.panel.Update(msg)
			m.panel = updated.(displayengine.PanelModel)
			return m, cmd, true
		}
	}

	// 2. DRAG PRIORITY: If the active screen or dialog is dragging (a scrollbar
	// thumb, a text selection, an editor line or gutter) it intercepts all
	// mouse events (motion, release) until the drag ends.
	type dragger interface{ IsDragging() bool }
	if m.activeScreen != nil {
		if d, ok := m.activeScreen.(dragger); ok && d.IsDragging() {
			updated, cmd := m.activeScreen.Update(msg)
			if s, ok := updated.(ScreenModel); ok {
				m.activeScreen = s
			}
			return m, cmd, true
		}
	}
	if m.dialog != nil {
		if d, ok := m.dialog.(dragger); ok && d.IsDragging() {
			updated, cmd := m.dialog.Update(msg)
			m.dialog = updated
			return m, cmd, true
		}
	}

	// 3. FOCUS PRIORITY: If log panel has keyboard focus, it owns the scroll wheel and middle click.
	// We do this BEFORE dialog checks so that if a user tabs to logs and a dialog is behind it,
	// the wheel still scrolls the logs.
	if m.panelFocused {
		if _, ok := msg.(tea.MouseWheelMsg); ok {
			updated, cmd := m.panel.Update(msg)
			m.panel = updated.(displayengine.PanelModel)
			return m, cmd, true
		}
		if click, ok := msg.(tea.MouseClickMsg); ok && click.Button == tea.MouseMiddle {
			updated, cmd := m.panel.Update(msg)
			m.panel = updated.(displayengine.PanelModel)
			return m, cmd, true
		}
	}

	// 4a. CONTEXT MENU OUTSIDE CLICK: left- or right-click outside an open context menu closes it.
	if click, ok := msg.(tea.MouseClickMsg); ok {
		if _, ok := m.dialog.(*displayengine.ContextMenuModel); ok && (click.Button == tea.MouseLeft || click.Button == tea.MouseRight) {
			hit := m.hitRegions.FindHit(click.X, click.Y)
			hitID := ""
			if hit != nil {
				hitID = hit.ID
			}
			if !strings.HasPrefix(hitID, "ctxmenu.") {
				// Close the context menu. A dialog it opened over takes the
				// focus back, as Esc gives it. A left-click only closes, as
				// desktop menus do, so it never presses what's under it; a
				// right-click falls through to 4b, opening a menu there.
				m.dialog = nil
				if len(m.dialogStack) > 0 {
					m.restoreParentDialog()
				}
				m.updateComponentFocus()
				if click.Button == tea.MouseLeft {
					return m, nil, true
				}
			}
		}
	}

	// 4a'. HELP OUTSIDE CLICK: a left- or right-click outside Help only
	// closes it, so nothing opens over it.
	if click, ok := msg.(tea.MouseClickMsg); ok && (click.Button == tea.MouseLeft || click.Button == tea.MouseRight) {
		if _, ok := m.dialog.(*HelpDialogModel); ok && !m.insideRegion("help_dialog", click.X, click.Y) {
			return m, func() tea.Msg { return displayengine.CloseDialogMsg{} }, true
		}
	}

	// 4b. GLOBAL RIGHT-CLICK: Intercept right-click on background or anywhere
	// if it wasn't intercepted by a modal blockade above.
	if click, ok := msg.(tea.MouseClickMsg); ok && click.Button == tea.MouseRight {
		hit := m.hitRegions.FindHitUnderLinks(click.X, click.Y)
		hitID := ""
		if hit != nil {
			hitID = hit.ID
		}

		// 1. If hitting a context menu already open, let the hit region dispatch it.
		// Stale ctxmenu regions (no dialog open) are treated as a miss → show global menu.
		if strings.HasPrefix(hitID, "ctxmenu.") && m.dialog != nil {
			// Fall through to normal hit dispatch
		} else if hit == nil || strings.HasPrefix(hitID, "ctxmenu.") || hitID == displayengine.IDStatusBar || hitID == displayengine.IDPanel || hitID == displayengine.IDPanelViewport || hitID == displayengine.IDPanelToggle || hitID == displayengine.IDPanelResize || hitID == displayengine.IDPanelResizeUp || hitID == displayengine.IDPanelResizeDn || hitID == displayengine.IDConsoleInput ||
			hitID == displayengine.IDAppVersion || hitID == displayengine.IDTmplVersion || hitID == displayengine.IDHeaderFlags || hitID == displayengine.IDHeaderSettings {
			// 2. If hitting background or a global element that doesn't usually have a context menu,
			// show the global context menu.
			return m, m.showGlobalContextMenu(click.X, click.Y, hit), true
		}
		// 3. Otherwise, fall through to hit region dispatch (to allow sinput/vars-editor right-click menus)
	}

	// 4. HOVER-AWARE WHEEL AND MIDDLE-CLICK
	// When wheel scrolling or middle-clicking, first focus the panel under the mouse,
	// then perform the action. This allows hover+scroll/click without needing to click first.
	// If not hovering over a scrollable area, do nothing.
	if wheelMsg, isWheel := msg.(tea.MouseWheelMsg); isWheel {
		// Hit test to find what's under the mouse
		hit := m.hitRegions.FindHit(wheelMsg.X, wheelMsg.Y)
		hitID := ""
		if hit != nil {
			hitID = hit.ID
		}

		// No hit = not over a scrollable area, ignore the wheel
		if hit == nil {
			return m, nil, true
		}

		// Status bar: route wheel to the header for version cycling
		if hitID == displayengine.IDStatusBar || hitID == displayengine.IDAppVersion || hitID == displayengine.IDTmplVersion {
			if m.awaitingAnswer() {
				return m, nil, true // a confirm or prompt is waiting
			}
			var cmd tea.Cmd
			if m.backdrop != nil {
				updated, bCmd := m.backdrop.Update(displayengine.LayerWheelMsg{ID: displayengine.IDStatusBar, Button: wheelMsg.Button, Hit: hit})
				if backdrop, ok := updated.(*displayengine.BackdropModel); ok {
					m.backdrop = backdrop
				}
				cmd = bCmd
			}
			return m, cmd, true
		}

		// Check if hovering over log panel - if so, focus and scroll it
		if hitID == displayengine.IDPanel || hitID == displayengine.IDPanelViewport {
			m.setPanelFocus(true)
			m.lastPanelInteraction = time.Now()
			updated, cmd := m.panel.Update(msg)
			m.panel = updated.(displayengine.PanelModel)
			return m, cmd, true
		}

		// Unfocus log panel since we're over something else
		m.setPanelFocus(false)

		// Clear header focus — wheel moved away from the status bar
		m.setHeaderFocus(displayengine.HeaderFocusNone)

		panelID := hitIDToPanelID(hitID)

		// List panel: send a semantic displayengine.LayerWheelMsg so screens can scroll the list
		// without changing button focus — mirrors keyboard up/down arrow behaviour.
		if panelID == displayengine.IDListPanel {
			// Trigger focus shift FIRST so the border changes visually
			focusMsg := displayengine.LayerHitMsg{ID: displayengine.IDListPanel, Button: displayengine.HoverButton, X: wheelMsg.X, Y: wheelMsg.Y, Hit: hit} // Use custom displayengine.HoverButton
			if m.dialog != nil {
				m.dialog, _ = m.dialog.Update(focusMsg)
			} else if m.activeScreen != nil {
				updated, _ := m.activeScreen.Update(focusMsg)
				if s, ok := updated.(ScreenModel); ok {
					m.activeScreen = s
				}
			}

			listWheel := displayengine.LayerWheelMsg{ID: displayengine.IDListPanel, Button: wheelMsg.Button, Hit: hit}
			var listCmd tea.Cmd
			if m.dialog != nil {
				m.dialog, listCmd = m.dialog.Update(listWheel)
			} else if m.activeScreen != nil {
				updated, sCmd := m.activeScreen.Update(listWheel)
				if s, ok := updated.(ScreenModel); ok {
					m.activeScreen = s
				}
				listCmd = sCmd
			}

			return m, listCmd, true
		}

		// For other panels (submenus, button row), switch focus to the hovered panel first
		if panelID != "" {
			focusMsg := displayengine.LayerHitMsg{ID: panelID, Button: tea.MouseLeft, X: wheelMsg.X, Y: wheelMsg.Y, Hit: hit}
			if m.dialog != nil {
				m.dialog, _ = m.dialog.Update(focusMsg)
			} else if m.activeScreen != nil {
				updated, _ := m.activeScreen.Update(focusMsg)
				if s, ok := updated.(ScreenModel); ok {
					m.activeScreen = s
				}
			}
		}

		// Forward the wheel event to scroll
		var cmd tea.Cmd
		if m.dialog != nil {
			m.lastDialogInteraction = time.Now()
			m.dialog, cmd = m.dialog.Update(msg)
		} else if m.activeScreen != nil {
			updated, sCmd := m.activeScreen.Update(msg)
			if s, ok := updated.(ScreenModel); ok {
				m.activeScreen = s
			}
			cmd = sCmd
		}
		return m, cmd, true
	}

	if click, ok := msg.(tea.MouseClickMsg); ok && click.Button == tea.MouseMiddle {
		// Hit test to find what's under the mouse
		hit := m.hitRegions.FindHit(click.X, click.Y)
		hitID := ""
		if hit != nil {
			hitID = hit.ID
		}

		// Status bar: middle-click activates the currently focused version item
		if hitID == displayengine.IDStatusBar || hitID == displayengine.IDAppVersion || hitID == displayengine.IDTmplVersion || hitID == displayengine.IDHeaderFlags {
			if m.awaitingAnswer() {
				return m, nil, true // a confirm or prompt is waiting
			}
			var cmd tea.Cmd
			if m.backdrop != nil {
				updated, bCmd := m.backdrop.Update(displayengine.ToggleFocusedMsg{})
				if backdrop, ok := updated.(*displayengine.BackdropModel); ok {
					m.backdrop = backdrop
				}
				cmd = bCmd
			}
			return m, cmd, true
		}

		// Check if hovering over log panel - focus it and send toggle
		if hitID == displayengine.IDPanel || hitID == displayengine.IDPanelViewport {
			m.setPanelFocus(true)
			updated, cmd := m.panel.Update(displayengine.ToggleFocusedMsg{})
			m.panel = updated.(displayengine.PanelModel)
			return m, cmd, true
		}

		// Unfocus log panel
		m.setPanelFocus(false)

		// Clear header focus — middle-click landed away from the status bar
		m.setHeaderFocus(displayengine.HeaderFocusNone)

		// Check if the hit ID maps to a panel (submenu or button row).
		// Panel-mapped IDs use the hover model: focus the panel, then activate the
		// currently focused item in that panel via displayengine.ToggleFocusedMsg.
		// This covers display_options submenus (theme/options) and button row.
		panelID := hitIDToPanelID(hitID)
		if panelID != "" {
			focusMsg := displayengine.LayerHitMsg{ID: panelID, Button: tea.MouseLeft, X: click.X, Y: click.Y, Hit: hit}
			if m.dialog != nil {
				m.dialog, _ = m.dialog.Update(focusMsg)
			} else if m.activeScreen != nil {
				updated, _ := m.activeScreen.Update(focusMsg)
				if s, ok := updated.(ScreenModel); ok {
					m.activeScreen = s
				}
			}
			var toggleCmd tea.Cmd
			if m.dialog != nil {
				m.dialog, toggleCmd = m.dialog.Update(displayengine.ToggleFocusedMsg{})
			} else if m.activeScreen != nil {
				updated, sCmd := m.activeScreen.Update(displayengine.ToggleFocusedMsg{})
				if s, ok := updated.(ScreenModel); ok {
					m.activeScreen = s
				}
				toggleCmd = sCmd
			}
			return m, toggleCmd, true
		}

		// For context menus, forward middle click as a displayengine.LayerHitMsg so the menu can
		// select the focused item regardless of where the mouse cursor is.
		if _, ok := m.dialog.(*displayengine.ContextMenuModel); ok {
			layerMsg := displayengine.LayerHitMsg{Button: tea.MouseMiddle, X: click.X, Y: click.Y, Hit: hit}
			if hit != nil {
				layerMsg.ID = hit.ID
			}
			var ctxCmd tea.Cmd
			m.dialog, ctxCmd = m.dialog.Update(layerMsg)
			return m, ctxCmd, true
		}

		// For buttons not mapped to a panel (regular menu/dialog buttons like btn-select,
		// Yes/No confirm buttons, OK dismiss buttons), dispatch as a left click so the
		// button action fires normally.
		if isButtonHitID(hitID) {
			layerMsg := displayengine.LayerHitMsg{ID: hitID, Button: tea.MouseLeft, X: click.X, Y: click.Y, Hit: hit}
			var btnCmd tea.Cmd
			if m.dialog != nil {
				m.dialog, btnCmd = m.dialog.Update(layerMsg)
				return m, btnCmd, true
			} else if m.activeScreen != nil {
				updated, sCmd := m.activeScreen.Update(layerMsg)
				if s, ok := updated.(ScreenModel); ok {
					m.activeScreen = s
				}
				btnCmd = sCmd
				return m, btnCmd, true
			}
		}

		// For anything else with no panel and no button mapping, send displayengine.ToggleFocusedMsg
		// generically (e.g., middle-clicking empty screen space).
		var mainCmd tea.Cmd
		if m.dialog != nil {
			m.dialog, mainCmd = m.dialog.Update(displayengine.ToggleFocusedMsg{})
		} else if m.activeScreen != nil {
			updated, sCmd := m.activeScreen.Update(displayengine.ToggleFocusedMsg{})
			if s, ok := updated.(ScreenModel); ok {
				m.activeScreen = s
			}
			mainCmd = sCmd
		}
		return m, mainCmd, true
	}

	// 5. HIT TESTING & SEMANTIC DISPATCH (for other buttons/wheel)
	var hitID string
	var hitButton tea.MouseButton
	var hitX, hitY int

	var hit *displayengine.HitRegion
	switch me := msg.(type) {
	case tea.MouseClickMsg:
		if me.Button == tea.MouseRight {
			// A link inside a row is part of the row for its context menu.
			hit = m.hitRegions.FindHitUnderLinks(me.X, me.Y)
		} else {
			hit = m.hitRegions.FindHit(me.X, me.Y)
		}
		hitButton = me.Button
		hitX, hitY = me.X, me.Y
	case tea.MouseWheelMsg:
		hit = m.hitRegions.FindHit(me.X, me.Y)
		hitButton = me.Button
		hitX, hitY = me.X, me.Y
	}

	if hit != nil {
		hitID = hit.ID
	}

	if hitID != "" {
		// Create semantic message with button info
		var semanticMsg tea.Msg
		if _, ok := msg.(tea.MouseWheelMsg); ok {
			semanticMsg = displayengine.LayerWheelMsg{ID: hitID, Button: hitButton, Hit: hit}
		} else {
			semanticMsg = displayengine.LayerHitMsg{ID: hitID, Button: hitButton, X: hitX, Y: hitY, Hit: hit}
		}

		// A. AppModel Internal IDs (handled globally)
		switch hitID {
		case displayengine.IDPanelToggle:
			if me, ok := msg.(tea.MouseClickMsg); ok && me.Button == tea.MouseLeft {
				return m, func() tea.Msg { return displayengine.TogglePanelMsg{} }, true
			}
		case displayengine.IDPanelResize:
			if me, ok := msg.(tea.MouseClickMsg); ok && me.Button == tea.MouseLeft {
				// Correctly deliver raw msg to start dragging
				updated, cmd := m.panel.Update(msg)
				m.panel = updated.(displayengine.PanelModel)
				m.setPanelFocus(true)
				return m, cmd, true
			}
		case displayengine.IDPanel + "." + displayengine.IDInsOvr:
			if _, ok := msg.(tea.MouseClickMsg); ok {
				m.panel.Input.ToggleOverwrite()
			}
			return m, nil, true
		case displayengine.IDConsoleInput:
			if me, ok := msg.(tea.MouseClickMsg); ok {
				m.setPanelFocus(true)
				if me.Button == tea.MouseLeft {
					blinkCmd := m.panel.FocusInput()
					m.panel.Input.HandleClick(me.X)
					return m, blinkCmd, true
				}
				if me.Button == tea.MouseRight {
					updated, cmd := m.panel.Update(displayengine.LayerHitMsg{ID: displayengine.IDConsoleInput, Button: tea.MouseRight, X: me.X, Y: me.Y, Hit: hit})
					m.panel = updated.(displayengine.PanelModel)
					return m, cmd, true
				}
			}
		case displayengine.IDPanelResizeUp:
			if _, ok := msg.(tea.MouseClickMsg); ok {
				if m.panel.Expanded {
					pressCmd := m.panel.PressWidgetID(displayengine.PanelWidgetUp, displayengine.IDPanelResizeUp)
					m.panel.ResizeBy(1)
					m.applyPanelMax()
					m.refreshPanelLayout()
					return m, pressCmd, true
				}
			}
			return m, nil, true
		case displayengine.IDPanelResizeDn:
			if _, ok := msg.(tea.MouseClickMsg); ok {
				if m.panel.Expanded {
					pressCmd := m.panel.PressWidgetID(displayengine.PanelWidgetDn, displayengine.IDPanelResizeDn)
					m.panel.ResizeBy(-1)
					m.applyPanelMax()
					m.refreshPanelLayout()
					return m, pressCmd, true
				}
			}
			return m, nil, true
		case displayengine.IDPanel, displayengine.IDPanelViewport:
			m.setPanelFocus(true)
			if m.panel.InputFocused {
				m.panel.Input.Blur()
				m.panel.InputFocused = false
			}
			if _, ok := msg.(tea.MouseWheelMsg); ok {
				updated, cmd := m.panel.Update(msg)
				m.panel = updated.(displayengine.PanelModel)
				return m, cmd, true
			}
			return m, nil, true
		default:
			// Title bar widget clicks: IDs are "menuID.title_widget_help" / "menuID.title_widget_close"
			if _, ok := msg.(tea.MouseClickMsg); ok && hitButton == tea.MouseLeft {
				if displayengine.IsTitleWidgetID(hitID) {
					// Route the displayengine.LayerHitMsg (with the ID) through the active dialog/screen
					// so sub-dialogs (e.g. confirm inside a programbox) receive and handle
					// the click in their own Update().
					if m.dialog != nil {
						updated, cmd := m.dialog.Update(semanticMsg)
						m.dialog = updated
						return m, cmd, true
					}
					if m.activeScreen != nil {
						updated, cmd := m.activeScreen.Update(semanticMsg)
						if sm, ok := updated.(ScreenModel); ok {
							m.activeScreen = sm
						}
						return m, cmd, true
					}
				}
			}
			// Hyperlinks (IDs are "link:<URL>"). OSC8-aware terminals (e.g.
			// WezTerm) intercept a modifier-click on hyperlink text client-side
			// before it reaches us, so this only fires for terminals without
			// that support (e.g. MobaXterm). Routed through the same
			// connType-aware helper Space uses on App Selection's Name column.
			//
			// Guarded on no modal dialog: hit regions from the screen underneath
			// a dialog (e.g. app-name links behind an open "Docs Page" message
			// box) are still present in m.hitRegions, so without this a click
			// outside the dialog's bounds would open more dialogs instead of
			// being ignored/dismissed.
			if m.dialog == nil && strings.HasPrefix(hitID, displayengine.LinkHitPrefix) {
				if me, ok := msg.(tea.MouseClickMsg); ok && me.Button == tea.MouseLeft {
					url := strings.TrimPrefix(hitID, displayengine.LinkHitPrefix)
					return m, OpenAppLink(m.ctx, url, "Docs Page"), true
				}
			}

			// Log panel scrollbar hits (IDs are "panel.sb.*")
			if strings.HasPrefix(hitID, displayengine.IDPanel+".sb.") {
				m.setPanelFocus(true)
				if !strings.HasSuffix(hitID, ".sb.thumb") {
					// Arrow/track clicks: route displayengine.LayerHitMsg to log panel and return
					updated, cmd := m.panel.Update(displayengine.LayerHitMsg{ID: hitID, Button: hitButton, Hit: hit})
					m.panel = updated.(displayengine.PanelModel)
					return m, cmd, true
				}
				// .sb.thumb: fall through to B0 to start the drag
			} else if _, isClick := msg.(tea.MouseClickMsg); isClick {
				// On an explicit click elsewhere, clear panel and header focus.
				// Do not clear on motion or release — those must not override a focus
				// that was intentionally set by a preceding click.
				m.setPanelFocus(false)
				m.setHeaderFocus(displayengine.HeaderFocusNone)
			}
		}

		// B0. displayengine.Scrollbar thumb drag start — route raw click so the drag-target gets the Y coordinate.
		// Other .sb.* IDs (up/down/above/below) are handled normally via displayengine.LayerHitMsg.
		if strings.HasSuffix(hitID, ".sb.thumb") {
			if me, ok := msg.(tea.MouseClickMsg); ok && me.Button == tea.MouseLeft {
				// Log panel scrollbar thumb
				if strings.HasPrefix(hitID, displayengine.IDPanel+".sb.") {
					m.setPanelFocus(true)
					sbAbsTopY := m.height - m.panel.Height() + 1
					m.panelSbAbsTopY = sbAbsTopY
					vpH := m.panel.ViewportHeight()
					total := m.panel.Sv.TotalLineCount()
					visible := m.panel.Sv.Height()
					m.panelSbInfo = displayengine.ComputeScrollbarInfo(total, visible, m.panel.Sv.YOffset(), vpH)
					m.panelSbDrag.StartDrag(me.Y, sbAbsTopY, m.panelSbInfo)
					return m, nil, true
				}
				// Dialog scrollbar thumb
				if m.dialog != nil {
					updated, cmd := m.dialog.Update(semanticMsg)
					m.dialog = updated
					return m, cmd, true
				}
				// Active screen scrollbar thumb
				if m.activeScreen != nil {
					updated, cmd := m.activeScreen.Update(semanticMsg)
					if s, ok := updated.(ScreenModel); ok {
						m.activeScreen = s
					}
					return m, cmd, true
				}
			}
		}

		// B. Component-specific Dispatch (Semantic Pre-pass)
		var semanticCmd tea.Cmd
		if m.dialog != nil {
			m.dialog, semanticCmd = m.dialog.Update(semanticMsg)
		} else if m.activeScreen != nil {
			updated, sCmd := m.activeScreen.Update(semanticMsg)
			if screen, ok := updated.(ScreenModel); ok {
				m.activeScreen = screen
			}
			semanticCmd = sCmd
		}

		// C. Global Backdrop (Header etc)
		isStatusBarHit := hitID == displayengine.IDStatusBar || hitID == displayengine.IDAppVersion || hitID == displayengine.IDTmplVersion || hitID == displayengine.IDHeaderFlags
		var backdropCmd tea.Cmd
		if m.backdrop != nil {
			if isStatusBarHit && m.awaitingAnswer() {
				// While a confirm or prompt waits for its answer, status bar
				// hits only focus: a dialog opened from them would close
				// first and be taken as that answer. Over any other dialog
				// they act, their dialog stacking on top.
				hoverMsg := displayengine.LayerHitMsg{ID: hitID, Button: displayengine.HoverButton, X: hitX, Y: hitY, Hit: hit}
				updated, _ := m.backdrop.Update(hoverMsg)
				if backdrop, ok := updated.(*displayengine.BackdropModel); ok {
					m.backdrop = backdrop
				}
			} else {
				updated, bCmd := m.backdrop.Update(semanticMsg)
				if backdrop, ok := updated.(*displayengine.BackdropModel); ok {
					m.backdrop = backdrop
				}
				backdropCmd = bCmd
			}
		}

		// Return handled=true if semantic messages were dispatched to stop raw click fall-through
		m.updateComponentFocus()

		// Final Fallback for unhandled right-clicks: trigger global context menu
		if click, ok := msg.(tea.MouseClickMsg); ok && click.Button == tea.MouseRight {
			// If we didn't show a context menu or handle the click semantically, show global menu.
			// A context menu's own rows handle theirs, opening a submenu with no command.
			if semanticCmd == nil && backdropCmd == nil && !strings.HasPrefix(hitID, "ctxmenu.") {
				return m, m.showGlobalContextMenu(click.X, click.Y, hit), true
			}
		}

		return m, tea.Batch(semanticCmd, backdropCmd), true
	}

	// 6. MODAL FALLBACK (No hit, but dialog is open)
	if m.dialog != nil {
		// Only clear header focus on explicit clicks — not motion/release events.
		// Motion fires continuously and would immediately cancel a focus set by a preceding click.
		if _, isClick := msg.(tea.MouseClickMsg); isClick {
			m.setHeaderFocus(displayengine.HeaderFocusNone)
		}
		return m, nil, false // Let raw msg fall through to dialog in standard loop
	}

	// 7. DROP UNHANDLED HOVER: Stop unhandled MouseMotion events from falling
	// through and triggering full-frame UI redrawing up to 120 times a second.
	// However, if we're in a drag (or might be), we need these events.
	// We've already let them fall through to dialogs/screens above if they are open.
	if _, ok := msg.(tea.MouseMotionMsg); ok {
		return m, nil, true
	}

	// 8. DEFAULT: No hits, no modal.
	m.updateComponentFocus()
	return m, nil, false
}

// insideRegion reports whether (x, y) lies in the hit region id, whatever
// regions sit above it.
func (m *AppModel) insideRegion(id string, x, y int) bool {
	for _, r := range m.hitRegions {
		if r.ID == id && x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height {
			return true
		}
	}
	return false
}
