package classic

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// Update implements tea.Model.
func (m *ContextMenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.screenW = msg.Width
		m.screenH = msg.Height
		m.recalculate()
		if m.subMenu != nil {
			m.subMenu.screenW = msg.Width
			m.subMenu.screenH = msg.Height
			m.placeSubMenu()
		}

	case tea.KeyPressMsg:
		// Route keyboard to submenu when open
		if m.subMenu != nil {
			return m, m.routeToSub(msg)
		}
		switch {
		case key.Matches(msg, Keys.Up):
			m.moveCursor(-1)
		case key.Matches(msg, Keys.Down):
			m.moveCursor(1)
		case key.Matches(msg, Keys.Enter), key.Matches(msg, Keys.Space):
			return m, m.executeSelected()
		case key.Matches(msg, Keys.Right):
			// Right arrow opens a submenu if the focused item has one.
			m.openSubMenu()
		case key.Matches(msg, Keys.Esc), key.Matches(msg, Keys.Left):
			m.isClosed = true
			return m, func() tea.Msg { return CloseDialogMsg{} }
		case len([]rune(msg.Text)) == 1:
			m.jumpToLetter(msg.Text)
		}

	case LayerHitMsg:
		// Route prefixed hits to submenu
		if m.subMenu != nil && strings.HasPrefix(msg.ID, "ctxmenu.sub.") {
			subMsg := msg
			subMsg.ID = strings.TrimPrefix(msg.ID, "ctxmenu.sub.")
			return m, m.routeToSub(subMsg)
		}
		if msg.ID == ctxCloseHitID {
			// The close icon does what Esc does here.
			m.isClosed = true
			return m, func() tea.Msg { return CloseDialogMsg{} }
		}
		// Middle click selects the focused item (cursor), not the item under the mouse.
		if msg.Button == tea.MouseMiddle {
			if m.subMenu != nil {
				return m, m.routeToSub(msg)
			}
			if m.cursor >= 0 && m.cursor < len(m.items) && !m.items[m.cursor].IsSeparator && !m.items[m.cursor].IsHeader && !m.items[m.cursor].Disabled {
				return m, m.executeSelected()
			}
			return m, nil
		}
		if msg.ID == "ctxmenu.bg" {
			if m.subMenu != nil {
				// Click on parent area while submenu open — close submenu only
				m.subMenu = nil
				return m, nil
			}
			// Click outside — close everything
			return m, func() tea.Msg { return CloseDialogMsg{} }
		}
		// Per-item hit: "ctxmenu.item-N", or a split row's arrow:
		// "ctxmenu.arrow-N". A left- or right-click selects the item, as
		// with the menu opened by a right-click it's the button at hand;
		// on a split row a right-click, like its arrow, opens the submenu.
		arrow := strings.HasPrefix(msg.ID, "ctxmenu.arrow-")
		if arrow || strings.HasPrefix(msg.ID, "ctxmenu.item-") {
			idx := parseIntSafe(msg.ID[strings.LastIndex(msg.ID, "-")+1:])
			if idx >= 0 && idx < len(m.items) && !m.items[idx].IsSeparator && !m.items[idx].IsHeader && !m.items[idx].Disabled {
				// A click that would open the row's submenu closes it when
				// it's open, as the arrow, then pointing down, shows.
				wasOpen := m.subMenu != nil && m.cursor == idx
				m.subMenu = nil // clicking a parent item closes any open submenu
				m.cursor = idx
				item := m.items[idx]
				switch {
				case arrow, msg.Button == tea.MouseRight && item.split():
					if !wasOpen {
						m.openSubMenu()
					}
				case msg.Button == tea.MouseLeft, msg.Button == tea.MouseRight:
					if wasOpen && !item.split() {
						return m, nil
					}
					return m, m.executeSelected()
				}
			}
		}

	case LayerWheelMsg:
		if msg.Button == tea.MouseWheelDown {
			m.scrollBy(1)
		} else {
			m.scrollBy(-1)
		}

	case tea.MouseWheelMsg:
		if msg.Button == tea.MouseWheelDown {
			m.scrollBy(1)
		} else {
			m.scrollBy(-1)
		}

	case tea.MouseMotionMsg:
		// Update the highlighted item on mouse hover so HelpText() reflects the
		// item under the cursor. model_update.go calls h.HelpText() after every
		// dialog Update(), so the helpline updates automatically.
		idx := m.itemIndexAt(msg.X, msg.Y)
		if idx >= 0 && idx < len(m.items) && !m.items[idx].IsSeparator && !m.items[idx].IsHeader && !m.items[idx].Disabled {
			m.cursor = idx
		}
	}

	return m, nil
}

// routeToSub passes msg to the open submenu. When that closes, it's
// dropped, and its command runs only if a pick closed it: an Esc or Left
// that closes it closes nothing else.
func (m *ContextMenuModel) routeToSub(msg tea.Msg) tea.Cmd {
	updated, cmd := m.subMenu.Update(msg)
	sub, ok := updated.(*ContextMenuModel)
	if !ok {
		return cmd
	}
	if sub.isClosed {
		m.subMenu = nil
		if sub.picked {
			return cmd
		}
		return nil
	}
	m.subMenu = sub
	return cmd
}

// itemIndexAt returns the absolute item index at screen coordinates (x, y),
// or -1 if the coordinates are outside the menu content area.
func (m *ContextMenuModel) itemIndexAt(x, y int) int {
	// Content rows begin below the top border and any large title bar.
	rowY := m.menuY + m.topRows()
	pinned := m.pinnedCount()
	for vi, item := range m.visibleItems() {
		var absIdx int
		if vi < pinned {
			absIdx = vi
		} else {
			absIdx = pinned + m.offset + (vi - pinned)
		}
		h := m.itemHeight(item)
		if y >= rowY && y < rowY+h && x >= m.menuX+1 && x < m.menuX+m.menuW+ctxChromeW-1 {
			return absIdx
		}
		rowY += h
	}
	return -1
}
