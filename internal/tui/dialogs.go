package tui

import (
	"encoding/json"
	"slices"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/version"
)

// Messages that open a dialog over the screen and the dialogs already open.
type (
	// ShowConfirmDialogMsg asks a yes or no question. OnResult, if set, gets the
	// answer and returns what to do about it; closing the dialog is a no.
	ShowConfirmDialogMsg struct {
		Title      string
		Question   string
		DefaultYes bool
		OnResult   func(yes bool) tea.Cmd
	}

	// ShowPromptDialogMsg asks for a line of text. OnResult gets it and returns
	// what to do about it; confirmed is false when the dialog was canceled.
	ShowPromptDialogMsg struct {
		Title     string
		Question  string
		Sensitive bool
		Value     console.PromptValue
		OnResult  func(value string, confirmed bool) tea.Cmd
	}

	// ShowChoiceDialogMsg asks for one of Choices, a button each, the one at Default
	// having the focus. OnResult gets the index of the one chosen, and returns what
	// to do about it; closing the dialog chooses the last.
	ShowChoiceDialogMsg struct {
		Title    string
		Question string
		Choices  []string
		Default  int
		OnResult func(choice int) tea.Cmd
	}

	// ShowMessageDialogMsg tells something (info/success/warning/error).
	ShowMessageDialogMsg struct {
		Title   string
		Message string
		Type    MessageType
	}

	// ConfirmQuitMsg asks whether to exit, and does on yes.
	ConfirmQuitMsg struct{}

	// askMsg shows the dialog that dialog makes, over the output of the running
	// program box if one is on top, and gives its result to answer: nil if it
	// never had one. See AppModel.ask.
	askMsg struct {
		dialog func() questionDialog
		answer func(result any)
	}

	// openLinkMsg opens url, title naming it where it has to be shown instead
	// (see AppModel.openLink).
	openLinkMsg struct{ url, title string }
)

// ConfirmExitAction returns a command that asks whether to exit.
func ConfirmExitAction() tea.Cmd {
	return func() tea.Msg { return ConfirmQuitMsg{} }
}

// openDialog puts d on top of the open dialogs. A context menu that was on top
// closes. answer, if set, gets d's result and returns what to do about it: the
// result d closes with, or nil when it goes away without one.
func (m *AppModel) openDialog(d tea.Model, answer func(result any) tea.Cmd) tea.Cmd {
	m.bindHeaderOrigin()
	if _, menu := m.dialog.(*displayengine.ContextMenuModel); m.dialog != nil && !menu {
		m.dialogStack = append(m.dialogStack, m.dialog)
	}
	m.dialog = d
	if answer != nil {
		m.answers[d] = answer
	}
	switch d := d.(type) {
	case *ProgramBoxModel:
		d.useSession(m)
	case *displayengine.MenuModel:
		d.SetIsDialog(true) // draws a shadow
	}
	if _, menu := d.(*displayengine.ContextMenuModel); !menu {
		// The keys go to the dialog.
		m.backdrop.Header.SetFocus(displayengine.HeaderFocusNone)
		m.backdrop.InvalidateBackdropCache()
	}
	if m.ready {
		m.sizeDialog(d)
	}
	m.updateComponentFocus()
	m.describeEdit()
	return d.Init()
}

// sizeDialog gives d the room there is for it.
func (m *AppModel) sizeDialog(d tea.Model) {
	if d, ok := d.(interface{ SetSize(int, int) }); ok {
		d.SetSize(m.getDialogArea(d.(tea.Model)))
	}
}

// openDialogs returns the open dialogs, the top one last.
func (m *AppModel) openDialogs() []tea.Model {
	if m.dialog == nil {
		return slices.Clone(m.dialogStack)
	}
	return append(slices.Clone(m.dialogStack), m.dialog)
}

// answerClosed gives each dialog that's gone its answer: closing the result it
// closed with, and nil to those that went with it.
func (m *AppModel) answerClosed(closing tea.Model, result any) tea.Cmd {
	if len(m.answers) == 0 {
		return nil
	}
	var cmds []tea.Cmd
	open := m.openDialogs()
	for d, answer := range m.answers {
		if slices.Contains(open, d) {
			continue
		}
		delete(m.answers, d)
		if d == closing {
			cmds = append(cmds, answer(result))
		} else {
			cmds = append(cmds, answer(nil))
		}
	}
	return tea.Batch(cmds...)
}

// awaitingAnswer reports whether a dialog waits for an answer. The status bar
// opens no dialog over it.
func (m *AppModel) awaitingAnswer() bool {
	if box, ok := m.dialog.(*ProgramBoxModel); ok && box.asking() {
		return true
	}
	return len(m.answers) > 0
}

// editScreen returns the topmost screen that edits the configuration, nil when
// none does. Its session holds the edit lock.
func (m *AppModel) editScreen() ScreenModel {
	if m.activeScreen != nil && m.activeScreen.IsDestructive() {
		return m.activeScreen
	}
	for _, s := range slices.Backward(m.screenStack) {
		if s.IsDestructive() {
			return s
		}
	}
	return nil
}

// describeEdit updates what the edit lock tells other sessions that this one is
// doing: the screen it edits in, and the dialog over it.
func (m *AppModel) describeEdit() {
	screen := m.editScreen()
	if screen == nil {
		return
	}
	text := screen.Title()
	if titled, ok := m.dialog.(interface{ Title() string }); ok && screen == m.activeScreen {
		if title := titled.Title(); title != "" {
			text += "|" + title
		}
	}
	sessionlocks.Sessions.UpdateEditLockConnType(m.sessionKey, text)
}

// OpenAppLink returns a command that opens url for the user, title naming it
// where it has to be shown instead (see AppModel.openLink).
func OpenAppLink(url, title string) tea.Cmd {
	if url == "" {
		return nil
	}
	return func() tea.Msg { return openLinkMsg{url: url, title: title} }
}

// openLink opens url on the machine the user is at: in the browser that a web
// session runs in, or this machine's when the terminal is here. Over SSH there's
// no way to: the link goes to the terminal's clipboard, which not every terminal
// lets a program set, and is shown.
func (m *AppModel) openLink(url, title string) tea.Cmd {
	if m.webOutbound != nil {
		m.sendWeb(map[string]any{"type": "open-url", "url": url})
		return nil
	}
	if m.connType == "local" && !localShellIsRemote() {
		return func() tea.Msg {
			_ = console.OpenURL(url)
			return nil
		}
	}
	return tea.Batch(
		tea.SetClipboard(url),
		m.openDialog(newMessageDialog(title, "Copied to clipboard (if your terminal supports it):\n{{|URL::::|}}"+url+"{{[-]}}", MessageInfo), nil),
	)
}

// sendWeb sends msg to the browser of a web session. A browser that doesn't take
// its messages misses it.
func (m *AppModel) sendWeb(msg map[string]any) {
	if m.webOutbound == nil {
		return
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	select {
	case m.webOutbound <- data:
	default:
	}
}

// confirmQuit asks whether to exit, warning about changes that would be lost. A console
// command that's still running has to finish first.
func (m *AppModel) confirmQuit() tea.Cmd {
	if m.panel.CommandInProgress() {
		return m.openDialog(newMessageDialog("Cannot Exit", "A command is currently running.\nPlease wait for it to finish before exiting.", MessageInfo), nil)
	}
	question := "Do you want to exit " + version.ApplicationName + "?"
	unsaved := m.hasUnsavedChanges()
	if unsaved {
		question = "You have unsaved changes. Discard changes and exit " + version.ApplicationName + "?"
	}
	dialog := newConfirmDialog("Exit "+version.ApplicationName, question, !unsaved)
	return m.openDialog(dialog, func(result any) tea.Cmd {
		if yes, _ := result.(bool); yes {
			return tea.Quit
		}
		return nil
	})
}

// hasUnsavedChanges reports whether a page or dialog has changes that leaving loses.
func (m *AppModel) hasUnsavedChanges() bool {
	open := m.openDialogs()
	for _, s := range append(slices.Clone(m.screenStack), m.activeScreen) {
		open = append(open, s)
	}
	return slices.ContainsFunc(open, func(s tea.Model) bool {
		c, ok := s.(interface{ HasUnsavedChanges() bool })
		return ok && c.HasUnsavedChanges()
	})
}
