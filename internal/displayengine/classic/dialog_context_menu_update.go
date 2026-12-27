package classic

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// Update implements tea.Model.
func (m *ContextMenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if m.subMenu != nil {
			return m, m.routeToSub(msg)
		}
		return m, m.handleKey(msg)

	case LayerHitMsg:
		return m, m.handleHit(msg)

	case LayerWheelMsg:
		m.scrollBy(wheelDelta(msg.Button))
	case tea.MouseWheelMsg:
		m.scrollBy(wheelDelta(msg.Button))

	case tea.MouseMotionMsg:
		// Highlights what's under the mouse, in the innermost menu.
		if m.subMenu != nil {
			return m, m.routeToSub(msg)
		}
		if i := m.itemIndexAt(msg.X, msg.Y); m.selectable(i) {
			m.cursor = i
		}
	}
	return m, nil
}

func wheelDelta(button tea.MouseButton) int {
	if button == tea.MouseWheelDown {
		return 1
	}
	return -1
}

func (m *ContextMenuModel) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, Keys.Up):
		m.moveCursor(-1)
	case key.Matches(msg, Keys.Down):
		m.moveCursor(1)
	case key.Matches(msg, Keys.Home):
		m.moveToEnd(1)
	case key.Matches(msg, Keys.End):
		m.moveToEnd(-1)
	case key.Matches(msg, Keys.PageUp):
		m.scrollBy(m.offset - m.shownEnd())
	case key.Matches(msg, Keys.PageDown):
		m.scrollBy(m.shownEnd() - m.offset)
	case key.Matches(msg, Keys.Enter), key.Matches(msg, Keys.Space):
		return m.executeSelected()
	case key.Matches(msg, Keys.Right):
		m.openSubMenu()
	case key.Matches(msg, Keys.Esc), key.Matches(msg, Keys.Left):
		return m.close()
	case len([]rune(msg.Text)) == 1:
		m.jumpToLetter(msg.Text)
	}
	return nil
}

// close closes the menu, or just the submenu that it is.
func (m *ContextMenuModel) close() tea.Cmd {
	m.isClosed = true
	return closeContextMenu
}

func (m *ContextMenuModel) handleHit(msg LayerHitMsg) tea.Cmd {
	if id, ok := strings.CutPrefix(msg.ID, "ctxmenu.sub."); ok && m.subMenu != nil {
		msg.ID = id
		return m.routeToSub(msg)
	}
	switch {
	case msg.ID == ctxCloseHitID:
		return m.close()
	case msg.Button == tea.MouseMiddle:
		// Runs what's highlighted, wherever the mouse is.
		if m.subMenu != nil {
			return m.routeToSub(msg)
		}
		return m.executeSelected()
	case msg.ID == "ctxmenu.bg":
		// The box outside its items: a line, a header or the border. It closes an open
		// submenu, and nothing else.
		m.subMenu = nil
		return nil
	}

	// A row, "ctxmenu.item-N", or the arrow of a split one, "ctxmenu.arrow-N". A right-click
	// selects as a left-click does, being the button at hand in a menu that a right-click
	// opened, but on a split row it opens the submenu, like its arrow.
	number, arrow := strings.CutPrefix(msg.ID, "ctxmenu.arrow-")
	if !arrow {
		var item bool
		if number, item = strings.CutPrefix(msg.ID, "ctxmenu.item-"); !item {
			return nil
		}
	}
	i, err := strconv.Atoi(number)
	if err != nil || !m.selectable(i) {
		return nil
	}
	// A click that would open the row's submenu closes it when it's open, as the arrow,
	// then pointing down, shows.
	wasOpen := m.subMenu != nil && m.cursor == i
	m.subMenu = nil
	m.cursor = i
	split := m.items[i].split()
	switch {
	case arrow, msg.Button == tea.MouseRight && split:
		if !wasOpen {
			m.openSubMenu()
		}
	case msg.Button == tea.MouseLeft, msg.Button == tea.MouseRight:
		if !wasOpen || split {
			return m.executeSelected()
		}
	}
	return nil
}

// routeToSub passes msg to the open submenu. When that closes, it's
// dropped, and its command runs only if a pick closed it: an Esc or Left
// that closes it closes nothing else.
func (m *ContextMenuModel) routeToSub(msg tea.Msg) tea.Cmd {
	sub := m.subMenu
	_, cmd := sub.Update(msg)
	if sub.isClosed {
		m.subMenu = nil
		if !sub.picked {
			return nil
		}
	}
	return cmd
}

// itemIndexAt returns the item at screen coordinates (x, y), or -1 if there's none.
func (m *ContextMenuModel) itemIndexAt(x, y int) int {
	if x <= m.menuX || x >= m.menuX+m.menuW+ctxChromeW-1 {
		return -1
	}
	rowY := m.menuY + m.topRows()
	for i := m.offset; i < m.shownEnd(); i++ {
		next := rowY + m.itemHeight(m.items[i])
		if y >= rowY && y < next {
			return i
		}
		rowY = next
	}
	return -1
}
