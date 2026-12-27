package screens

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// press does what the button zone does, however it's pressed: by a click, a key or an
// icon in the title bar.
func (m *TabbedVarsEditorModel) press(zone string) tea.Cmd {
	if m.btnRow.IsDisabled(zone) {
		return nil
	}
	var action tea.Cmd
	switch zone {
	case displayengine.IDSaveButton:
		if m.lockedByOthers {
			return showError("Can't Save", "Another session is changing the variables.\nTry again once it's done.")
		}
		if m.hasErrors() {
			return showError("Validation Error", "Cannot save while there are invalid variable names or incomplete lines.")
		}
		action = displayengine.Do(m.save)
	case displayengine.IDRefreshButton:
		action = func() tea.Msg { return envRefreshMsg{} }
	case displayengine.IDBackButton:
		action = m.EscapeAction()
	case displayengine.IDExitButton:
		action = tui.ConfirmExitAction()
	}
	return m.btnRow.SetProcessing(zone, action)
}

// buttonHit returns the button whose region id is, if any.
func (m *TabbedVarsEditorModel) buttonHit(id string) (idx int, zone string, ok bool) {
	for i := range m.buttons {
		if zone := m.buttons[i].ZoneID; displayengine.ButtonIDMatches(id, zone) {
			return i, zone, true
		}
	}
	return 0, "", false
}

// focusEditor gives the focus to the text of tab idx.
func (m *TabbedVarsEditorModel) focusEditor(idx int) {
	m.focus = envFocusEditor
	m.paneTitleFocused = false
	if len(m.tabs) == 0 {
		return
	}
	if idx != m.activeTab {
		m.tabs[m.activeTab].editor.Blur()
		m.activeTab = idx
		// The heading's height, and so everything's place, depends on the tab.
		m.SetSize(m.width, m.height)
	}
	m.tabs[idx].editor.Focus()
}

// focusButtons gives the focus to the button at idx.
func (m *TabbedVarsEditorModel) focusButtons(idx int) {
	m.focus = envFocusButtons
	m.btnIdx = idx
	m.paneTitleFocused = false
	if len(m.tabs) > 0 {
		m.tabs[m.activeTab].editor.Blur()
	}
}

// openTab shows tab idx's pane again.
func (m *TabbedVarsEditorModel) openTab(idx int) {
	if m.tabs[idx].open {
		return
	}
	m.tabs[idx].open = true
	m.resetSharesToEqual()
	m.SetSize(m.width, m.height)
}

// setLayout shows the open tabs as mode says.
func (m *TabbedVarsEditorModel) setLayout(mode envLayoutMode) {
	m.layoutMode = mode
	m.SetSize(m.width, m.height)
}

// layoutForWidget returns the layout that the icon id switches to.
func layoutForWidget(id string) (mode envLayoutMode, ok bool) {
	switch id {
	case displayengine.IDTitleWidgetMaximize:
		return envLayoutMaximized, true
	case displayengine.IDTitleWidgetSideBySide:
		return envLayoutSideBySide, true
	case displayengine.IDTitleWidgetStacked:
		return envLayoutStacked, true
	}
	return 0, false
}

// nextPane returns the next visible pane after tab from in direction dir (±1).
func (m *TabbedVarsEditorModel) nextPane(from, dir int) (idx int, ok bool) {
	if !m.splitMode {
		return 0, false
	}
	for i := from + dir; i >= 0 && i < len(m.tabs); i += dir {
		if m.tabs[i].open {
			return i, true
		}
	}
	return 0, false
}

// tabKey moves the focus on, or back: through the visible panes, and then between those
// and the buttons.
func (m *TabbedVarsEditorModel) tabKey(back bool) {
	dir, outside := 1, -1
	if back {
		dir, outside = -1, len(m.tabs)
	}
	if m.focus == envFocusEditor {
		if next, ok := m.nextPane(m.activeTab, dir); ok {
			m.focusEditor(next)
		} else {
			m.focusButtons(m.btnIdx)
		}
		return
	}
	first, ok := m.nextPane(outside, dir)
	if !ok {
		first = m.activeTab
	}
	m.focusEditor(first)
}

// paneShown reports whether the active tab's text is on the screen. When the panes are
// tiled, a closed tab can be selected too.
func (m *TabbedVarsEditorModel) paneShown() bool {
	return len(m.tabs) > 0 && (!m.splitMode || m.tabs[m.activeTab].open)
}

// addNamed adds a variable with its default to the active tab. A name that's in the file
// already goes to its line.
func (m *TabbedVarsEditorModel) addNamed(name string) tea.Cmd {
	if name == "" || len(m.tabs) == 0 {
		return nil
	}
	tab := &m.tabs[m.activeTab]
	if tab.editor.GotoVariable(name) {
		return nil
	}
	return m.addVariable(name, tab.defaultVal(name))
}

// updateEditor gives msg to tab idx's text.
func (m *TabbedVarsEditorModel) updateEditor(idx int, msg tea.Msg) (cmd tea.Cmd) {
	m.tabs[idx].editor, cmd = m.tabs[idx].editor.Update(msg)
	return cmd
}

// resizeKey handles a key while the arrow keys move the gutter between two panes.
func (m *TabbedVarsEditorModel) resizeKey(key string) {
	less, more := "left", "right"
	if m.layoutMode == envLayoutStacked {
		less, more = "up", "down"
	}
	gutters := m.openCount() - 1
	switch key {
	case "esc":
		m.resizingGutter = false
	case less:
		m.nudgeActiveGutter(-1)
	case more:
		m.nudgeActiveGutter(1)
	case "shift+tab", "ctrl+" + less, "alt+" + less, "ctrl+alt+" + less:
		m.activeGutter = (m.activeGutter - 1 + gutters) % gutters
	case "tab", "ctrl+" + more, "alt+" + more, "ctrl+alt+" + more:
		m.activeGutter = (m.activeGutter + 1) % gutters
	case "space":
		m.resetSharesToEqual()
		m.SetSize(m.width, m.height)
	}
}

// NavArgs returns the command-line arguments that open this page again.
func (m *TabbedVarsEditorModel) NavArgs(root bool) []string {
	flag := "--start-edit-"
	if root {
		flag = "--edit-"
	}
	if len(m.tabs) == 0 || m.tabs[0].spec.App == "" {
		return []string{flag + "global"}
	}
	return []string{flag + "app", m.tabs[0].spec.App}
}

// HasUnsavedChanges reports whether leaving loses something.
func (m *TabbedVarsEditorModel) HasUnsavedChanges() bool { return m.hasChanges() }

// tabFromID returns the tab whose number follows prefix in id.
func (m *TabbedVarsEditorModel) tabFromID(id string) (idx int, ok bool) {
	idx, err := strconv.Atoi(id)
	return idx, err == nil && idx >= 0 && idx < len(m.tabs)
}
