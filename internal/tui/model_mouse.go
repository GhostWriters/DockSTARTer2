package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

// contextMenuRegion starts the IDs of a context menu's regions.
const contextMenuRegion = "ctxmenu."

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

// onStatusBar reports whether region id is the status bar, or an item in it.
func onStatusBar(id string) bool {
	_, item := headerHitFocus[id]
	return item || id == displayengine.IDStatusBar
}

// onPanel reports whether region id is in the log panel.
func onPanel(id string) bool {
	return id == displayengine.IDPanel || id == displayengine.IDConsoleInput ||
		strings.HasPrefix(id, displayengine.IDPanel+"_") || strings.HasPrefix(id, displayengine.IDPanel+".")
}

// hitIDToPanelID returns the ID of the part of a screen or dialog that region hitID
// is in, which the wheel and a middle-click give the focus.
func hitIDToPanelID(hitID string) string {
	if item, ok := strings.CutPrefix(hitID, "item-"); ok {
		// "item-<part>-<index>"
		if i := strings.LastIndex(item, "-"); i >= 0 {
			return item[:i]
		}
		return displayengine.IDListPanel
	}
	id, _, _ := strings.Cut(hitID, ".")
	switch id {
	case displayengine.IDApplyButton, displayengine.IDBackButton, displayengine.IDExitButton:
		return displayengine.IDButtonPanel
	case "setvalue_list", "addvar_templates", "addvar_stock", "addvar_manage":
		return displayengine.IDListPanel
	}
	if strings.HasPrefix(id, "btn-") {
		return displayengine.IDButtonPanel
	}
	return id
}

// handleMouseMsg does what a mouse event does anywhere in the program, and gives any
// other to what's under the mouse. It reports false for one that the dialog, or the
// screen when none is open, still has to get as it is.
func (m *AppModel) handleMouseMsg(msg tea.MouseMsg) (cmd tea.Cmd, handled bool) {
	if cmd, dragged := m.mouseDrag(msg); dragged {
		return cmd, true
	}
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		return m.mouseWheel(msg), true
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseMiddle {
			return m.middleClick(msg), true
		}
		return m.mouseClick(msg)
	case tea.MouseMotionMsg:
		// Without a dialog nothing minds the mouse moving, which comes up to 120
		// times a second.
		return nil, m.dialog == nil
	}
	return nil, false
}

// mouseDrag gives msg to what's being dragged, wherever the mouse is. It reports
// false when nothing is.
func (m *AppModel) mouseDrag(msg tea.MouseMsg) (cmd tea.Cmd, dragged bool) {
	dragging := func(model any) bool {
		// A scrollbar, a text selection, or an editor's line or gutter.
		d, ok := model.(interface{ IsDragging() bool })
		return ok && d.IsDragging()
	}
	switch {
	case m.panel.ResizeDrag.Dragging:
		height := m.panel.PanelHeight
		cmd := m.updatePanel(msg)
		if m.panel.PanelHeight != height {
			m.layOut()
		}
		return cmd, true

	case m.panelSbDrag.Dragging:
		switch msg := msg.(type) {
		case tea.MouseReleaseMsg:
			m.panelSbDrag.StopDrag()
		case tea.MouseMotionMsg:
			if panel, changed := m.panel.DragScrollbar(msg.Y, &m.panelSbDrag, m.panelSbAbsTopY, m.panelSbInfo); changed {
				m.panel = panel
			}
		}
		return nil, true

	case m.panel.Input.IsSelecting():
		switch msg.(type) {
		case tea.MouseMotionMsg, tea.MouseReleaseMsg:
			return m.updatePanel(msg), true
		}
		return nil, false

	case dragging(m.activeScreen):
		return m.updateScreen(msg), true
	case dragging(m.dialog):
		return m.updateDialog(msg), true
	}
	return nil, false
}

// mouseWheel scrolls the log panel when that has the focus, and otherwise what's
// under the mouse, which gets the focus first.
func (m *AppModel) mouseWheel(msg tea.MouseWheelMsg) tea.Cmd {
	hit := m.hitRegions.FindHit(msg.X, msg.Y)
	switch {
	case m.panelHasKeys(), hit != nil && onPanel(hit.ID):
		if !m.panelFocused {
			m.setPanelFocus(true)
		}
		m.lastPanelInteraction = time.Now()
		return m.updatePanel(msg)
	case hit == nil:
		return nil
	case onStatusBar(hit.ID):
		if m.awaitingAnswer() {
			return nil
		}
		return m.updateBackdrop(displayengine.LayerWheelMsg{ID: displayengine.IDStatusBar, Button: msg.Button, Hit: hit})
	}

	m.setPanelFocus(false)
	m.setHeaderFocus(displayengine.HeaderFocusNone)
	m.lastDialogInteraction = time.Now()
	part := hitIDToPanelID(hit.ID)
	if part == displayengine.IDListPanel {
		// A list scrolls by itself: the button that has the focus keeps it.
		m.updateTop(displayengine.LayerHitMsg{ID: part, Button: displayengine.HoverButton, X: msg.X, Y: msg.Y, Hit: hit})
		return m.updateTop(displayengine.LayerWheelMsg{ID: part, Button: msg.Button, Hit: hit})
	}
	m.updateTop(displayengine.LayerHitMsg{ID: part, Button: tea.MouseLeft, X: msg.X, Y: msg.Y, Hit: hit})
	return m.updateTop(msg)
}

// middleClick activates the item that's selected in what's under the mouse, which
// gets the focus first.
func (m *AppModel) middleClick(msg tea.MouseClickMsg) tea.Cmd {
	hit := m.hitRegions.FindHit(msg.X, msg.Y)
	hitMsg := displayengine.LayerHitMsg{Button: tea.MouseLeft, X: msg.X, Y: msg.Y, Hit: hit}
	if hit != nil {
		hitMsg.ID = hit.ID
	}
	switch {
	case m.panelHasKeys():
		return m.updatePanel(msg)
	case onStatusBar(hitMsg.ID):
		if m.awaitingAnswer() {
			return nil
		}
		return m.updateBackdrop(displayengine.ToggleFocusedMsg{})
	case onPanel(hitMsg.ID):
		m.setPanelFocus(true)
		return m.updatePanel(displayengine.ToggleFocusedMsg{})
	}

	if _, menu := m.dialog.(*displayengine.ContextMenuModel); menu {
		hitMsg.Button = tea.MouseMiddle
		return m.updateDialog(hitMsg)
	}
	m.setPanelFocus(false)
	m.setHeaderFocus(displayengine.HeaderFocusNone)
	if hit != nil {
		hitMsg.ID = hitIDToPanelID(hit.ID)
		m.updateTop(hitMsg)
	}
	return m.updateTop(displayengine.ToggleFocusedMsg{})
}

// mouseClick does what a click does on what's under the mouse, or outside a menu or
// Help. It reports false for one that hit nothing.
func (m *AppModel) mouseClick(msg tea.MouseClickMsg) (cmd tea.Cmd, handled bool) {
	left, right := msg.Button == tea.MouseLeft, msg.Button == tea.MouseRight
	hit := m.hitRegions.FindHit(msg.X, msg.Y)
	if left || right {
		switch m.dialog.(type) {
		case *displayengine.ContextMenuModel:
			if hit != nil && strings.HasPrefix(hit.ID, contextMenuRegion) {
				break
			}
			// Outside it, a click closes the menu. A left-click does only that, as
			// in desktop menus, and a right-click opens one where it is.
			m.originSpin = nil
			cmd := m.closeDialog(displayengine.CloseDialogMsg{})
			if left {
				return cmd, true
			}
		case *HelpDialogModel:
			if !m.insideRegion("help_dialog", msg.X, msg.Y) {
				return CloseDialog(), true
			}
		}
	}

	if right {
		// A link in a row is part of the row for its menu.
		hit = m.hitRegions.FindHitUnderLinks(msg.X, msg.Y)
		_, menu := m.dialog.(*displayengine.ContextMenuModel)
		// The regions can be those of a menu that just closed.
		if hit == nil || !hit.RightClick || strings.HasPrefix(hit.ID, contextMenuRegion) && !menu {
			return m.showGlobalContextMenu(msg.X, msg.Y, hit), true
		}
	}
	if hit == nil || hit.ID == "" {
		m.setHeaderFocus(displayengine.HeaderFocusNone)
		return nil, false
	}

	hitMsg := displayengine.LayerHitMsg{ID: hit.ID, Button: msg.Button, X: msg.X, Y: msg.Y, Hit: hit}
	if onPanel(hit.ID) {
		return m.panelClick(msg, hitMsg), true
	}
	m.setPanelFocus(false)
	m.setHeaderFocus(displayengine.HeaderFocusNone)
	// The links of a screen under a dialog aren't covered by it, and can be next to
	// it.
	if url, link := strings.CutPrefix(hit.ID, displayengine.LinkHitPrefix); link && left && m.dialog == nil {
		return OpenAppLink(url, "Docs Page"), true
	}

	cmd = m.updateTop(hitMsg)
	barMsg := hitMsg
	if onStatusBar(hit.ID) && m.awaitingAnswer() && !regionOpensNoDialog(hit.ID) {
		barMsg.Button = displayengine.HoverButton // only gives it the focus
	}
	barCmd := m.updateBackdrop(barMsg)
	m.updateComponentFocus()
	if right {
		if cmd == nil && barCmd == nil && !strings.HasPrefix(hit.ID, contextMenuRegion) {
			return m.showGlobalContextMenu(msg.X, msg.Y, hit), true
		}
		// What opened its own menu spins while that is up. Not before it got the
		// click: spinning, it ignores input.
		m.spinOrigin(hit)
	}
	return tea.Batch(cmd, barCmd), true
}

// panelClick does what a click in the log panel does.
func (m *AppModel) panelClick(msg tea.MouseClickMsg, hitMsg displayengine.LayerHitMsg) tea.Cmd {
	left := msg.Button == tea.MouseLeft
	switch hitMsg.ID {
	case displayengine.IDPanelToggle:
		if !left {
			return nil
		}
		return func() tea.Msg { return displayengine.TogglePanelMsg{} }

	case displayengine.IDPanelResize:
		if !left {
			return nil
		}
		cmd := m.updatePanel(msg) // starts the drag
		m.setPanelFocus(true)
		return cmd

	case displayengine.IDPanelResizeUp, displayengine.IDPanelResizeDn:
		if !m.panel.Expanded {
			return nil
		}
		widget, rows := displayengine.PanelWidgetUp, 1
		if hitMsg.ID == displayengine.IDPanelResizeDn {
			widget, rows = displayengine.PanelWidgetDn, -1
		}
		m.resizePanel(rows)
		return m.panel.PressWidgetID(widget, hitMsg.ID)

	case displayengine.IDPanel + "." + displayengine.IDInsOvr:
		m.panel.Input.ToggleOverwrite()
		return nil

	case displayengine.IDConsoleInput:
		m.setPanelFocus(true)
		switch {
		case !m.panelHasKeys():
			return nil
		case left:
			cmd := m.panel.FocusInput()
			m.panel.Input.HandleClick(msg.X)
			return cmd
		}
		return m.updatePanel(hitMsg)
	}

	m.setPanelFocus(true)
	if !strings.HasPrefix(hitMsg.ID, displayengine.IDPanel+".sb.") {
		m.panel.Input.Blur()
		m.panel.InputFocused = false
		return nil
	}
	if left && strings.HasSuffix(hitMsg.ID, ".sb.thumb") {
		sv := m.panel.Sv
		m.panelSbAbsTopY = m.height - m.panel.Height() + 1
		m.panelSbInfo = displayengine.ComputeScrollbarInfo(sv.TotalLineCount(), sv.Height(), sv.YOffset(), m.panel.ViewportHeight())
		m.panelSbDrag.StartDrag(msg.Y, m.panelSbAbsTopY, m.panelSbInfo)
		return nil
	}
	return m.updatePanel(hitMsg)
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
