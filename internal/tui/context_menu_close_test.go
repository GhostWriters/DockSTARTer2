package tui

import (
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
)

// pumpAll sends msg to m, then feeds back every message its commands give,
// skipping commands that wait, until none are left.
func pumpAll(t *testing.T, m *AppModel, msg tea.Msg) {
	t.Helper()
	queue := []tea.Msg{msg}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 200 {
			t.Fatal("messages never settled")
		}
		next := queue[0]
		queue = queue[1:]
		_, cmd := m.Update(next)
		queue = append(queue, cmdMsgs(cmd)...)
	}
}

// cmdMsgs runs cmd and returns its messages, flattening batches; a command
// that waits longer than a button press (a tick) gives none.
func cmdMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-ch:
	case <-time.After(150 * time.Millisecond):
		return nil
	}
	switch msg := msg.(type) {
	case nil:
		return nil
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			out = append(out, cmdMsgs(c)...)
		}
		return out
	}
	// A sequence's message is an unexported list of commands, run in turn.
	if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeOf(tea.Cmd(nil)) {
		var out []tea.Msg
		for i := range v.Len() {
			out = append(out, cmdMsgs(v.Index(i).Interface().(tea.Cmd))...)
		}
		return out
	}
	return []tea.Msg{msg}
}

// click presses and releases button at (x, y).
func click(t *testing.T, m *AppModel, x, y int, button tea.MouseButton) {
	t.Helper()
	_ = m.View()
	pumpAll(t, m, tea.MouseClickMsg{X: x, Y: y, Button: button})
	pumpAll(t, m, tea.MouseReleaseMsg{X: x, Y: y, Button: button})
}

// region returns the hit region whose ID contains id.
func region(t *testing.T, m *AppModel, id string) displayengine.HitRegion {
	t.Helper()
	_ = m.View()
	for _, r := range m.hitRegions {
		if strings.Contains(r.ID, id) {
			return r
		}
	}
	t.Fatalf("no %s region", id)
	return displayengine.HitRegion{}
}

// TestContextMenuClickOutsideRestoresDialog checks a click outside a context
// menu opened over a dialog gives that dialog the focus back, as Esc does,
// so its buttons still work.
func TestContextMenuClickOutsideRestoresDialog(t *testing.T) {
	m, _ := iconModel(t)
	pumpAll(t, m, ShowGlobalFlagsMsg{})
	flags, ok := m.dialog.(*FlagsToggleDialog)
	if !ok {
		t.Fatalf("dialog %T; want the flags dialog", m.dialog)
	}
	icon := region(t, m, displayengine.IDHeaderSettings)
	click(t, m, icon.X, icon.Y, tea.MouseRight)
	if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
		t.Fatalf("dialog %T after right-clicking the icon; want the System Menu", m.dialog)
	}
	click(t, m, m.width-2, m.height-6, tea.MouseLeft)
	if m.dialog != flags || len(m.dialogStack) != 0 {
		t.Fatalf("dialog %T, %d stacked after clicking outside; want the flags dialog back", m.dialog, len(m.dialogStack))
	}
	cancel := region(t, m, "btn-cancel")
	click(t, m, cancel.X+1, cancel.Y, tea.MouseLeft)
	if m.dialog != nil {
		t.Errorf("dialog %T after Cancel; want it closed", m.dialog)
	}
}

// TestContextMenuClickOutsidePressesNothing checks a left-click outside a
// context menu only closes it: the button under it isn't pressed.
func TestContextMenuClickOutsidePressesNothing(t *testing.T) {
	m, _ := iconModel(t)
	pumpAll(t, m, ShowGlobalFlagsMsg{})
	flags, ok := m.dialog.(*FlagsToggleDialog)
	if !ok {
		t.Fatalf("dialog %T; want the flags dialog", m.dialog)
	}
	cancel := region(t, m, "btn-cancel")
	icon := region(t, m, displayengine.IDHeaderSettings)
	click(t, m, icon.X, icon.Y, tea.MouseRight)
	if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
		t.Fatalf("dialog %T after right-clicking the icon; want the System Menu", m.dialog)
	}
	click(t, m, cancel.X+1, cancel.Y, tea.MouseLeft)
	if m.dialog != flags {
		t.Fatalf("dialog %T after clicking Cancel outside the menu; want the menu closed and the flags dialog still open", m.dialog)
	}
	click(t, m, cancel.X+1, cancel.Y, tea.MouseLeft)
	if m.dialog != nil {
		t.Errorf("dialog %T after clicking Cancel again; want it closed", m.dialog)
	}
}

// TestFlagsFromIconSpinsIcon checks Flags picked from the icon's right-click
// menu spins the icon while its dialog is open, not the status bar flags,
// and Flags from the Options menu spins neither.
func TestFlagsFromIconSpinsIcon(t *testing.T) {
	m, _ := iconModel(t)
	optionsIconItems = func(string) []displayengine.MenuItem { return SessionFlagsItems() }
	var row displayengine.ContextMenuItem
	for _, it := range m.optionsIconMenuItems() {
		if it.Label == FlagsItemTag {
			row = it
		}
	}
	for _, msg := range cmdMsgs(row.Action) {
		pumpAll(t, m, msg)
	}
	if _, ok := m.dialog.(*FlagsToggleDialog); !ok {
		t.Fatalf("dialog %T; want the flags dialog", m.dialog)
	}
	h := m.backdrop.Header
	if !h.OptionsOpen() || h.ProcessingBound() {
		t.Errorf("icon spinning %v, flags spinning %v; want only the icon", h.OptionsOpen(), h.ProcessingBound())
	}
	pumpAll(t, m, displayengine.CloseDialogMsg{})
	if h.OptionsOpen() || m.iconFlags != nil {
		t.Error("the icon still spins after the flags dialog closed")
	}

	pumpAll(t, m, ShowGlobalFlagsMsg{})
	if h.OptionsOpen() || h.ProcessingBound() {
		t.Errorf("icon spinning %v, flags spinning %v from the Options menu; want neither", h.OptionsOpen(), h.ProcessingBound())
	}
}

// TestIconUnderDialog checks the icon and the status bar flags open nothing
// over a dialog, Options since it would open behind it, but the flags still
// open over a task's output box.
func TestIconUnderDialog(t *testing.T) {
	m, _ := iconModel(t)
	pumpAll(t, m, ShowMessageDialogMsg{Title: "Note", Message: "Hi"})
	note := m.dialog
	if note == nil {
		t.Fatal("no message dialog")
	}
	pumpAll(t, m, ShowOptionsMsg{})
	pumpAll(t, m, ShowGlobalFlagsMsg{})
	if m.onOptions() || m.dialog != note {
		t.Errorf("on Options %v, dialog %T over a dialog; want nothing opened", m.onOptions(), m.dialog)
	}

	box := NewProgramBoxModel("Task", "", "")
	m.dialog, m.dialogStack = box, nil
	pumpAll(t, m, ShowGlobalFlagsMsg{})
	if _, ok := m.dialog.(*FlagsToggleDialog); !ok {
		t.Errorf("dialog %T over a task's output box; want the flags dialog", m.dialog)
	}

	// A prompt the task box shows locks them, as any dialog does.
	box.subDialog = NewFlagsToggleDialog(console.NewSessionFlags()).outer
	m.dialog, m.dialogStack = box, nil
	if !m.flagsLocked() {
		t.Error("flags open over a task's prompt")
	}
}

// TestHelpClickOutsideOnlyCloses checks a left- or right-click outside Help,
// on the status bar's icon say, closes Help and opens nothing.
func TestHelpClickOutsideOnlyCloses(t *testing.T) {
	for _, button := range []tea.MouseButton{tea.MouseLeft, tea.MouseRight} {
		m, _ := iconModel(t)
		pumpAll(t, m, displayengine.TriggerHelpMsg{})
		if _, ok := m.dialog.(*HelpDialogModel); !ok {
			t.Fatalf("dialog %T; want Help", m.dialog)
		}
		icon := region(t, m, displayengine.IDHeaderSettings)
		click(t, m, icon.X, icon.Y, button)
		if m.dialog != nil {
			t.Errorf("button %v: dialog %T after clicking the icon; want Help closed and nothing open", button, m.dialog)
		}
	}
}
