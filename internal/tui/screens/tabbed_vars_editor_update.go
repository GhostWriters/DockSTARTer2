package screens

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

func (m *TabbedVarsEditorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.focus != envFocusEditor {
		m.editorIdle = false
	}
	if cmd, ok := m.btnRow.Update(msg); ok {
		return m, cmd
	}
	if m.HandleWidgetClearPress(msg) {
		return m, nil
	}

	switch msg := msg.(type) {
	case displayengine.LockStateChangedMsg:
		m.lockedByOthers = msg.LockedByOthers
		return m, nil
	case displayengine.ConfigChangedMsg:
		for i := range m.tabs {
			applyEditorTheme(&m.tabs[i].editor)
		}
		return m, nil
	case displayengine.TitleBarRefreshMsg:
		return m, m.press(displayengine.IDRefreshButton)

	case displayengine.LayerHitMsg:
		return m, m.hit(msg)
	case tea.MouseClickMsg:
		return m, m.rawClick(msg)
	case displayengine.LayerWheelMsg:
		target := m.activeTab
		if id, found := strings.CutPrefix(msg.ID, "tabbed_vars.pane-"); found {
			if idx, ok := m.tabFromID(id); ok {
				target = idx
			}
		}
		return m, m.wheel(target, msg.Button)
	case tea.MouseWheelMsg:
		target, _ := m.paneBoxAt(msg.X, msg.Y)
		return m, m.wheel(target, msg.Button)
	case tea.MouseMotionMsg:
		switch {
		case m.gutterDrag.Dragging && m.layoutMode == envLayoutSideBySide:
			m.applyGutterDrag(msg.X)
		case m.gutterDrag.Dragging:
			m.applyGutterDrag(msg.Y)
		case m.IsDragging():
			msg.X, msg.Y = m.editorRelCoords(m.activeTab, msg.X, msg.Y)
			return m, m.updateEditor(m.activeTab, msg)
		}
		return m, nil
	case tea.MouseReleaseMsg:
		if m.gutterDrag.Dragging {
			m.gutterDrag.StopDrag()
		} else if m.paneShown() {
			msg.X, msg.Y = m.editorRelCoords(m.activeTab, msg.X, msg.Y)
			return m, m.updateEditor(m.activeTab, msg)
		}
		return m, nil

	case tea.KeyPressMsg:
		if cmd, handled := m.handleKey(msg); handled {
			return m, cmd
		}

	case envSetLayoutMsg:
		m.setLayout(msg.mode)
		return m, nil
	case envLoadedMsg:
		return m, m.showLoaded(msg)
	case envRefreshMsg:
		m.refresh(msg.preservePendingDeletes)
		// Nothing opens that would clear the button's spinner when it closes.
		m.btnRow.Clear()
		return m, nil
	case envSaveSuccessMsg:
		// Shows the files as they are now. The apps list may have other apps too.
		return m, tea.Batch(func() tea.Msg { return tui.RefreshAppsListMsg{} }, m.load())
	case envAddVarMsg:
		return m, m.addNamed(msg.key)
	case envAddStockVarsMsg:
		var cmds []tea.Cmd
		if len(m.tabs) > 0 {
			for _, name := range msg.vars {
				cmds = append(cmds, m.addVariable(name, msg.defaults[name]))
			}
		}
		return m, tea.Batch(cmds...)
	case ApplyVarValueMsg:
		if len(m.tabs) > 0 {
			// One marked for deletion is kept after all.
			m.tabs[m.activeTab].editor.UndeleteVariableByName(msg.VarName)
			m.tabs[m.activeTab].editor.SetVariableValue(msg.VarName, msg.Value)
		}
		return m, m.checkEnabledChangedForKey(msg.VarName)
	case deleteVarMsg:
		if len(m.tabs) > 0 {
			m.tabs[m.activeTab].editor.DeleteVariableByName(msg.VarName)
		}
		return m, m.checkEnabledChangedForKey(msg.VarName)
	case cutSelectionMsg:
		if len(m.tabs) > 0 {
			m.tabs[m.activeTab].editor.DeleteSelection()
		}
		return m, nil
	case restoreVarMsg:
		if len(m.tabs) > 0 {
			m.tabs[m.activeTab].editor.UndeleteVariableByName(msg.VarName)
		}
		return m, m.checkEnabledChangedForKey(msg.VarName)
	}

	if m.focus != envFocusEditor || m.editorIdle || !m.paneShown() {
		return m, nil
	}
	return m, m.edit(msg)
}

// edit gives msg to the active tab's text. Leaving the line that enables the app shows
// what its new value changes in the other lines.
func (m *TabbedVarsEditorModel) edit(msg tea.Msg) tea.Cmd {
	tab := &m.tabs[m.activeTab]
	row := tab.editor.Line()
	name := tab.editor.CurrentVariableName()
	cmd := m.updateEditor(m.activeTab, msg)
	if name == "" || tab.editor.Line() == row {
		return cmd
	}
	return tea.Batch(cmd, m.checkEnabledChangedForKey(name))
}

// hit handles a click in region msg.ID.
func (m *TabbedVarsEditorModel) hit(msg displayengine.LayerHitMsg) tea.Cmd {
	// While the arrow keys resize, a click doesn't switch panes under them.
	if m.resizingGutter {
		return nil
	}
	if msg.ID == "tabbed_vars.editor" && msg.Button == tea.MouseRight {
		// The menu is for the line under the mouse; the cursor stays.
		return m.showContextMenuForClick(msg.X, msg.Y)
	}
	id, ok := strings.CutPrefix(msg.ID, "tabbed_vars.")
	if ok && msg.Button != tea.MouseRight {
		switch id {
		case "tabscroll-left":
			m.strip.ScrollBy(-1)
			return nil
		case "tabscroll-right":
			m.strip.ScrollBy(1)
			return nil
		case "editor":
			return m.clickText(m.activeTab, msg.X, msg.Y, msg.Button)
		}
		if n, found := strings.CutPrefix(id, "tab-"); found {
			if idx, ok := m.tabFromID(n); ok {
				m.clickTab(idx)
			}
			return nil
		}
	}
	if msg.Button != tea.MouseLeft {
		return nil
	}

	if idx, zone, ok := m.buttonHit(msg.ID); ok {
		if m.btnRow.IsDisabled(zone) {
			return nil
		}
		m.focusButtons(idx)
		return m.press(zone)
	}
	if id == displayengine.IDInsOvr {
		if m.paneShown() {
			m.tabs[m.activeTab].editor.ToggleOverwrite()
		}
		return nil
	}
	if g, found := strings.CutPrefix(id, "gutter-"); found {
		if gutter, err := strconv.Atoi(g); err == nil && gutter >= 0 && gutter < m.openCount()-1 {
			mouse := msg.X
			if m.layoutMode == envLayoutStacked {
				mouse = msg.Y
			}
			size, _ := m.pairBoxSizes(gutter)
			m.gutterDrag.StartDrag(gutter, mouse, size)
		}
		return nil
	}
	if n, found := strings.CutPrefix(id, "pane-"); found {
		if idx, ok := m.tabFromID(n); ok {
			return m.clickPane(idx, msg.X, msg.Y)
		}
		return nil
	}
	// The icons of the box around the panes, and of each pane.
	if box, widget, found := strings.Cut(id, "."); found {
		press := m.PressWidgetID(widget, msg.ID)
		n, isPane := strings.CutPrefix(box, "pane")
		if idx, ok := m.tabFromID(n); isPane && ok {
			if widget == displayengine.IDTitleWidgetClose {
				m.closePane(idx)
				return press
			}
			m.focusEditor(idx)
		}
		if mode, ok := layoutForWidget(widget); ok {
			m.setLayout(mode)
		}
		return press
	}
	_, cmd := m.HandleTitleBarHit(msg, m.pressClose())
	return cmd
}

// pressClose returns a command that presses Close.
func (m *TabbedVarsEditorModel) pressClose() tea.Cmd {
	return displayengine.Do(func() tea.Cmd { return m.press(displayengine.IDBackButton) })
}

// clickTab switches to tab idx, showing its pane again if that's closed. A double-click
// maximizes it.
func (m *TabbedVarsEditorModel) clickTab(idx int) {
	m.openTab(idx)
	m.focusEditor(idx)
	if m.tabClick.isDouble(idx) {
		m.setLayout(envLayoutMaximized)
	}
}

// clickPane gives the focus to the pane of tab idx, and a click in its text or on its
// scrollbar to the text. A double-click on its border maximizes it.
func (m *TabbedVarsEditorModel) clickPane(idx, x, y int) tea.Cmd {
	m.focusEditor(idx)
	if m.overText(idx, x, y) {
		return m.clickText(idx, x, y, tea.MouseLeft)
	}
	if m.borderClick.isDouble(idx) {
		m.setLayout(envLayoutMaximized)
	}
	return nil
}

// clickText gives a click at the screen's x and y to tab idx's text.
func (m *TabbedVarsEditorModel) clickText(idx, x, y int, button tea.MouseButton) tea.Cmd {
	if len(m.tabs) == 0 {
		return nil
	}
	m.focusEditor(idx)
	m.editorIdle = false
	x, y = m.editorRelCoords(idx, x, y)
	return m.updateEditor(idx, tea.MouseClickMsg{X: x, Y: y, Button: button})
}

// rawClick handles a click that comes with no region, which starts dragging a scrollbar.
func (m *TabbedVarsEditorModel) rawClick(msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft || !m.paneShown() {
		return nil
	}
	idx, _ := m.paneBoxAt(msg.X, msg.Y)
	if !m.overText(idx, msg.X, msg.Y) {
		return nil
	}
	return m.clickText(idx, msg.X, msg.Y, msg.Button)
}

// wheel moves the cursor of tab idx's text, which gets the focus, up or down a line.
func (m *TabbedVarsEditorModel) wheel(idx int, button tea.MouseButton) tea.Cmd {
	key := tea.KeyPressMsg{Code: tea.KeyDown}
	switch button {
	case tea.MouseWheelUp:
		key.Code = tea.KeyUp
	case tea.MouseWheelDown:
	default:
		return nil
	}
	if !m.paneShown() && idx == m.activeTab {
		return nil
	}
	m.focusEditor(idx)
	return m.updateEditor(idx, key)
}

// handleKey handles a key that isn't for the text.
func (m *TabbedVarsEditorModel) handleKey(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	keys := displayengine.Keys
	if key.Matches(msg, keys.EnvResizeSplit) {
		m.resizingGutter = m.splitMode && !m.resizingGutter
		return nil, true
	}
	if m.resizingGutter {
		m.resizeKey(msg.String())
		return nil, true
	}
	if m.paneTitleFocused {
		switch msg.String() {
		case "left":
			m.cyclePaneWidget(-1)
		case "right":
			m.cyclePaneWidget(+1)
		case "enter", "space":
			cmd = m.PressWidgetID(m.paneActiveWidget, "key")
			m.focusEditor(m.activeTab)
			if mode, ok := layoutForWidget(m.paneActiveWidget); ok {
				m.setLayout(mode)
			}
		case "esc":
			m.focusEditor(m.activeTab)
		}
		return cmd, true
	}
	if handled, cmd := m.HandleTitleBarKey(msg, m.pressClose()); handled {
		return cmd, true
	}

	inText := m.focus == envFocusEditor && len(m.tabs) > 0
	switch {
	case msg.String() == "esc":
		// The first one stops editing, and Space starts it again.
		if inText && !m.editorIdle && m.paneShown() {
			m.editorIdle = true
			return nil, true
		}
		return m.press(displayengine.IDBackButton), true
	case msg.String() == "tab", msg.String() == "shift+tab":
		m.tabKey(msg.String() == "shift+tab")
		return nil, true
	case key.Matches(msg, keys.EnvRefresh):
		return m.press(displayengine.IDRefreshButton), true
	case key.Matches(msg, keys.EnvCycleLayout):
		if len(m.tabs) >= 2 {
			m.setLayout((m.layoutMode + 1) % (envLayoutStacked + 1))
		}
		return nil, true
	}

	if !inText {
		switch msg.String() {
		case "left":
			m.stepButton(-1)
		case "right":
			m.stepButton(+1)
		case "enter":
			return m.press(m.btnRow.ZoneIDAt(m.btnIdx)), true
		}
		return nil, true
	}

	switch {
	case key.Matches(msg, keys.EnvNextTab) && len(m.tabs) > 1:
		m.focusEditor(min(m.activeTab+1, len(m.tabs)-1))
		return nil, true
	case key.Matches(msg, keys.EnvPrevTab) && len(m.tabs) > 1:
		m.focusEditor(max(m.activeTab-1, 0))
		return nil, true
	case !m.paneShown():
		// A closed tab's text isn't there to change. Space shows it.
		if key.Matches(msg, keys.Space) {
			m.openTab(m.activeTab)
			m.focusEditor(m.activeTab)
		}
		return nil, true
	case m.editorIdle && key.Matches(msg, keys.Space):
		m.editorIdle = false
		return nil, true
	case key.Matches(msg, keys.EnvClosePane):
		if m.splitMode {
			m.closePane(m.activeTab)
		}
		return nil, true
	case key.Matches(msg, keys.EnvDelete):
		return m.toggleDelete(msg), true
	case key.Matches(msg, keys.EnvAddVar):
		return m.showAddVarDialog(), true
	case key.Matches(msg, keys.EnvEditValue):
		return m.showSetValueDialog(), true
	case key.Matches(msg, keys.EnvReorderU):
		m.tabs[m.activeTab].editor.MoveVariableUp()
		return nil, true
	case key.Matches(msg, keys.EnvReorderD):
		m.tabs[m.activeTab].editor.MoveVariableDown()
		return nil, true
	}
	return nil, false
}

// stepButton moves the focus to the next enabled button in direction dir (±1), wrapping.
func (m *TabbedVarsEditorModel) stepButton(dir int) {
	for range m.buttons {
		m.btnIdx = (m.btnIdx + dir + len(m.buttons)) % len(m.buttons)
		if !m.btnRow.DisabledAt(m.btnIdx) {
			return
		}
	}
}

// toggleDelete marks the variable with the cursor for deletion, or keeps it after all. A
// held key's repeats do nothing.
func (m *TabbedVarsEditorModel) toggleDelete(msg tea.KeyPressMsg) tea.Cmd {
	if m.deleteKeys == nil {
		m.deleteKeys = &displayengine.KeyRepeatGuard{}
	}
	ed := &m.tabs[m.activeTab].editor
	name := ed.CurrentVariableName()
	// Another line's press is a new one: a held key stays on its line.
	if !m.deleteKeys.FreshPress(strconv.Itoa(m.activeTab)+":"+name, msg) {
		return nil
	}
	if !ed.UndeleteCurrentVariable() {
		ed.DeleteCurrentVariable()
	}
	return m.checkEnabledChangedForKey(name)
}

// refresh formats every tab's lines again, by what's in the tabs now and not in the
// files. An automatic refresh keeps the lines that are marked for deletion, as if they
// were still there. The one that the user asks for drops them, so that an app whose
// ENABLED line is gone doesn't get its template's variables back.
func (m *TabbedVarsEditorModel) refresh(keepDeleted bool) {
	ctx := context.Background()
	globalLines := make(map[string][]string)
	for i := range m.tabs {
		if tab := &m.tabs[i]; tab.spec.IsGlobal {
			lines := tab.editor.ActiveLines()
			if keepDeleted {
				lines = tab.editor.AllLines()
			}
			globalLines[strings.ToUpper(tab.spec.App)] = lines
		}
	}
	for i := range m.tabs {
		tab := &m.tabs[i]
		envLines, ok := globalLines[strings.ToUpper(tab.spec.App)]
		if !ok {
			envLines = globalLines[""]
		}

		// An app that isn't in the user's own hands gets its template's lines.
		template := varFileSuffix(tab.spec)
		defaults := tab.defaultLines
		if tab.spec.App != "" {
			defaults = nil
			if !appenv.IsAppUserDefinedFromLines(ctx, tab.spec.App, envLines) {
				if file, err := appenv.AppInstanceFile(ctx, tab.spec.fileApp(), template); err == nil {
					defaults = appenv.ReadDefaultLines(file)
				}
			}
		}
		var lastWritten time.Time
		if !tab.spec.IsGlobal {
			if info, err := os.Stat(tab.envFilePath); err == nil {
				lastWritten = info.ModTime()
			}
		}

		before := appenv.ListLiterals(tab.editor.GetContent())
		tab.editor.ReformatEnv(tab.editor.DefaultValueFunc, tab.readOnlyVars, keepDeleted, func(lines []string) []string {
			return appenv.FormatLinesCore(ctx, lines, defaults, envLines, tab.spec.App, tab.composeEnvPath, tab.envFilePath, lastWritten, template)
		})

		// What the formatting itself changed or added isn't the user's change. A variable
		// that the user added stays one, and one that's gone stays in initialVars, so that
		// saving removes it.
		after := appenv.ListLiterals(tab.editor.GetContent())
		for name, value := range after {
			old, hadBefore := before[name]
			initial, known := tab.initialVars[name]
			if known && old == initial || !known && (!hadBefore || !tab.editor.IsNewLineKey(name)) {
				tab.initialVars[name] = value
			}
		}
	}
	m.SetSize(m.width, m.height)
}

// HandleContextMenuKey opens the context menu of the line with the cursor.
func (m *TabbedVarsEditorModel) HandleContextMenuKey() (cmd tea.Cmd, handled bool) {
	if m.focus != envFocusEditor || !m.paneShown() {
		return nil, false
	}
	editor := m.tabs[m.activeTab].editor
	x, y := m.editorOrigin(m.activeTab)
	cmd = m.showContextMenuForClick(x+editor.CursorVisualCol()+1, y+editor.CursorVisualRow()-editor.YOffset())
	return cmd, cmd != nil
}
