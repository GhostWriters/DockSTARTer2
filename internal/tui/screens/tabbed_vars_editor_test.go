package screens

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

var (
	keyTab      = tea.KeyPressMsg{Code: tea.KeyTab}
	keyShiftTab = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	keyEsc      = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyEnter    = tea.KeyPressMsg{Code: tea.KeyEnter}
	keySpace    = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	keyLeft     = tea.KeyPressMsg{Code: tea.KeyLeft}
	keyRight    = tea.KeyPressMsg{Code: tea.KeyRight}
)

func altKey(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModAlt} }

// testEditor returns the variable editor for an app with a tab for .env and two for files
// of its own, which layout shows, with the files read.
func testEditor(t *testing.T, layout envLayoutMode) *TabbedVarsEditorModel {
	t.Helper()
	folder := testConfig().ComposeDir
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		".env":               "HOME='/home/x'\nMYAPP__ENABLED='true'\nMYAPP__TAG='latest'\n",
		".env.app.myapp":     "FIRST='1'\n",
		".env.app.myapp-two": "SECOND='2'\n",
	} {
		file := filepath.Join(folder, name)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Remove(file) })
	}
	m := NewTabbedVarsEditorScreen(func() tea.Msg { return tui.NavigateBackMsg{} }, "MyApp", []EnvTabSpec{
		{Title: ".env", App: "MYAPP", IsGlobal: true},
		{Title: ".env.app.myapp", App: "MYAPP", FileApp: "myapp"},
		{Title: ".env.app.myapp-two", App: "MYAPP", FileApp: "myapp-two"},
	}, true, "local")
	m.layoutMode = layout
	m.SetFocused(true)
	m.SetSize(160, 50)
	m.showLoaded(readForTest(t, m))
	m.GetHitRegions(0, 0) // has it know where it is
	return m
}

// readForTest reads m's files as its command does, which takes longer than do waits.
func readForTest(t *testing.T, m *TabbedVarsEditorModel) envLoadedMsg {
	t.Helper()
	msg := m.load()().(tui.ScreenMsg).Msg.(envLoadedMsg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	return msg
}

// value returns what the text of tab idx has for name.
func value(m *TabbedVarsEditorModel, idx int, name string) string {
	return strings.Trim(m.tabs[idx].editor.GetVariableValue(name), "'\"")
}

func TestEditorTabKey(t *testing.T) {
	m := testEditor(t, envLayoutSideBySide)
	if !m.splitMode {
		t.Fatal("the tabs aren't side by side")
	}
	m.closePane(1)
	// The second one is closed, so the keys go past it.
	type place struct {
		area envFocusArea
		tab  int
	}
	for i, step := range []struct {
		key  tea.KeyPressMsg
		want place
	}{
		{keyTab, place{envFocusEditor, 2}},
		{keyTab, place{envFocusButtons, 2}},
		{keyTab, place{envFocusEditor, 0}},
		{keyShiftTab, place{envFocusButtons, 0}},
		{keyShiftTab, place{envFocusEditor, 2}},
		{keyShiftTab, place{envFocusEditor, 0}},
	} {
		send(t, m, step.key)
		if got := (place{m.focus, m.activeTab}); got != step.want {
			t.Fatalf("step %d: %+v; want %+v", i, got, step.want)
		}
	}
}

// A closed tab can be selected, but nothing gets typed into it.
func TestEditorClosedTab(t *testing.T) {
	m := testEditor(t, envLayoutSideBySide)
	m.closePane(1)
	send(t, m, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModCtrl})
	if m.activeTab != 1 || m.paneShown() {
		t.Fatalf("tab %d, shown: %v; want the closed one, 1", m.activeTab, m.paneShown())
	}
	before := m.tabs[1].editor.GetContent()
	send(t, m, tea.KeyPressMsg{Code: 'x', Text: "x"}, altKey('d'))
	if got := m.tabs[1].editor.GetContent(); got != before {
		t.Errorf("the closed tab's text changed to %q", got)
	}
	send(t, m, keySpace)
	if !m.paneShown() {
		t.Error("Space doesn't show it again")
	}
}

func TestEditorPaneSizes(t *testing.T) {
	border := displayengine.GetLayout().BorderHeight()
	for _, layout := range []envLayoutMode{envLayoutSideBySide, envLayoutStacked} {
		m := testEditor(t, layout)
		if !m.splitMode {
			t.Fatalf("layout %d isn't tiled", layout)
		}
		check := func(what string) {
			t.Helper()
			sum, whole := splitGutter*(m.openCount()-1), m.fullContentWidth-displayengine.GetLayout().BorderWidth()
			for slot := range m.openCount() {
				size, smallest := m.paneContentWidth[slot], minPaneContentWidth
				if layout == envLayoutStacked {
					size, smallest = m.paneEditorHeight[slot]+border, minPaneEditorHeight+border
				}
				if size < smallest {
					t.Errorf("%s, layout %d: pane %d is %d; want at least %d", what, layout, slot, size, smallest)
				}
				sum += size
			}
			if layout == envLayoutSideBySide && sum != whole {
				t.Errorf("%s: the panes are %d wide together; want %d", what, sum, whole)
			}
			if h := len(strings.Split(m.ViewString(), "\n")); h != 50 {
				t.Errorf("%s, layout %d: the page has %d rows; want 50", what, layout, h)
			}
		}
		check("equal")
		send(t, m, altKey('s'))
		less, more := keyLeft, keyRight
		if layout == envLayoutStacked {
			less, more = tea.KeyPressMsg{Code: tea.KeyUp}, tea.KeyPressMsg{Code: tea.KeyDown}
		}
		send(t, m, slices.Repeat([]tea.Msg{less}, 100)...)
		check("first at its smallest")
		send(t, m, slices.Repeat([]tea.Msg{more}, 150)...)
		check("first at its largest")
		send(t, m, keyEsc)
		if m.resizingGutter {
			t.Error("Esc doesn't end resizing")
		}
	}
}

// Grabbing the gutter doesn't move it, moving the mouse does by as much.
func TestEditorGutterDrag(t *testing.T) {
	m := testEditor(t, envLayoutSideBySide)
	before := m.paneContentWidth[0]
	x := m.paneBoxLeft(0) + before
	m.Update(displayengine.LayerHitMsg{ID: "tabbed_vars.gutter-0", X: x, Y: 20, Button: tea.MouseLeft})
	for _, by := range []int{0, 5, -7} {
		m.Update(tea.MouseMotionMsg{X: x + by, Y: 20, Button: tea.MouseLeft})
		if got := m.paneContentWidth[0]; got != before+by {
			t.Errorf("moved by %d: the first pane is %d wide; want %d", by, got, before+by)
		}
	}
	m.Update(tea.MouseReleaseMsg{X: x, Y: 20})
	if m.gutterDrag.Dragging {
		t.Error("it's still dragged after the release")
	}
}

func TestEditorDoubleClickMaximizes(t *testing.T) {
	m := testEditor(t, envLayoutSideBySide)
	click := displayengine.LayerHitMsg{ID: "tabbed_vars.tab-1", Button: tea.MouseLeft}
	m.Update(click)
	if m.activeTab != 1 || m.layoutMode != envLayoutSideBySide {
		t.Fatalf("one click: tab %d, layout %d", m.activeTab, m.layoutMode)
	}
	m.Update(click)
	if m.layoutMode != envLayoutMaximized {
		t.Error("a double-click doesn't maximize")
	}
}

// F9 goes to the icons over the panes, then to the ones of the page.
func TestEditorPaneIcons(t *testing.T) {
	m := testEditor(t, envLayoutSideBySide)
	if !m.CyclePaneTitleFocus() || !m.paneTitleFocused {
		t.Fatal("F9 doesn't get to the icons over the panes")
	}
	send(t, m, keySpace) // Maximize
	if m.layoutMode != envLayoutMaximized || m.paneTitleFocused || m.focus != envFocusEditor {
		t.Errorf("Space: layout %d, still on the icons: %v", m.layoutMode, m.paneTitleFocused)
	}
	m.CyclePaneTitleFocus()
	m.CyclePaneTitleFocus()
	if m.paneTitleFocused || !m.TitleBarFocused() {
		t.Error("the second F9 doesn't get to the page's icons")
	}
}

func TestEditorSave(t *testing.T) {
	m := testEditor(t, envLayoutMaximized)
	if !m.btnRow.IsDisabled(displayengine.IDSaveButton) || m.HasUnsavedChanges() {
		t.Error("Save is on with nothing changed")
	}
	m.tabs[1].editor.SetVariableValue("FIRST", "'one'")
	if m.btnRow.IsDisabled(displayengine.IDSaveButton) || !m.HasUnsavedChanges() {
		t.Fatal("Save is off with a change")
	}

	m.Update(displayengine.LockStateChangedMsg{LockedByOthers: true})
	if msg := only[tui.ShowMessageDialogMsg](t, do(t, m, m.press(displayengine.IDSaveButton))); msg.Type != tui.MessageError {
		t.Errorf("locked by others: %+v", msg)
	}
	m.Update(displayengine.LockStateChangedMsg{})
	only[displayengine.ShowDialogMsg](t, do(t, m, m.press(displayengine.IDSaveButton)))

	// With files that can't be read, there's no telling what saving would change.
	failed := readForTest(t, m)
	failed.err = os.ErrPermission
	only[tui.ShowMessageDialogMsg](t, do(t, m, m.showLoaded(failed)))
	m.tabs[1].editor.SetVariableValue("FIRST", "'one'")
	if !m.btnRow.IsDisabled(displayengine.IDSaveButton) {
		t.Error("Save is on after the files couldn't be read")
	}
}

func TestEditorClose(t *testing.T) {
	m := testEditor(t, envLayoutMaximized)
	send(t, m, keyEsc)
	if !m.editorIdle {
		t.Error("the first Esc doesn't stop editing")
	}
	only[tui.NavigateBackMsg](t, send(t, m, keyEsc))

	m.tabs[1].editor.SetVariableValue("FIRST", "'one'")
	question := only[tui.ShowConfirmDialogMsg](t, send(t, m, keyEsc))
	if question.DefaultYes {
		t.Error("discarding is the default")
	}
	only[tui.NavigateBackMsg](t, do(t, m, question.OnResult(true)))
}

func TestEditorAddVariable(t *testing.T) {
	m := testEditor(t, envLayoutMaximized)
	m.focusEditor(1)
	send(t, m, envAddVarMsg{key: "NEW"}, ApplyVarValueMsg{VarName: "NEW", Value: "'x'"})
	if got := value(m, 1, "NEW"); got != "x" {
		t.Errorf("NEW is %q; want x", got)
	}
	send(t, m, deleteVarMsg{VarName: "FIRST"})
	if m.tabs[1].editor.HasKeptVariable("FIRST") {
		t.Error("FIRST isn't marked for deletion")
	}
	send(t, m, envAddStockVarsMsg{vars: []string{"FIRST"}, defaults: map[string]string{"FIRST": "'2'"}})
	if got := value(m, 1, "FIRST"); got != "2" || !m.tabs[1].editor.HasKeptVariable("FIRST") {
		t.Errorf("adding it again: %q; want 2", got)
	}
}

func TestEditorNavArgs(t *testing.T) {
	m := testEditor(t, envLayoutMaximized)
	global := NewEnvEditorGlobal(nil, true, "local")
	for _, tt := range []struct {
		m    *TabbedVarsEditorModel
		root bool
		want string
	}{
		{m, true, "--edit-app MYAPP"},
		{m, false, "--start-edit-app MYAPP"},
		{global, true, "--edit-global"},
		{global, false, "--start-edit-global"},
	} {
		if got := strings.Join(tt.m.NavArgs(tt.root), " "); got != tt.want {
			t.Errorf("NavArgs(%v) = %q; want %q", tt.root, got, tt.want)
		}
	}
}

func TestEditorEnterPressesButton(t *testing.T) {
	m := testEditor(t, envLayoutMaximized)
	m.focusButtons(0)
	send(t, m, keyRight, keyRight, keyRight)
	if m.btnRow.DisabledAt(m.btnIdx) {
		t.Fatal("the focus is on a disabled button")
	}
	m.btnIdx = len(m.buttons) - 1
	only[tui.ConfirmQuitMsg](t, send(t, m, keyEnter))
}

func TestEditorHelpKnowsATypedVariable(t *testing.T) {
	m := testEditor(t, envLayoutMaximized)
	editor := &m.tabs[0].editor
	editor.AddVariable("PUID", "'1000'")
	row := editor.Line()
	if name := editor.VariableNameAt(row); name != "PUID" {
		t.Fatalf("the variable on row %d is %q", row, name)
	}
	if m.HelpText() == "" {
		t.Error("the help line says nothing")
	}
	if help := m.HelpContext(80); !strings.Contains(help.ItemTitle, "PUID") || !strings.Contains(help.ItemText, "1000") {
		t.Errorf("the help is %+v", help)
	}
}
