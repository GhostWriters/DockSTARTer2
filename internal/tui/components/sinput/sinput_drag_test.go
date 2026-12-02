package sinput

import (
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// TestDragSelectsThroughUpdate checks that motion passed to Update after a
// click extends the selection, and release ends the drag.
func TestDragSelectsThroughUpdate(t *testing.T) {
	ti := textinput.New()
	ti.SetValue("hello world")
	m := New(ti)
	m.SetScreenTextX(10)

	m.HandleClick(10) // the "h"
	if !m.IsSelecting() {
		t.Fatal("a click didn't start a drag")
	}
	m, _ = m.Update(tea.MouseMotionMsg{X: 15})
	if got := m.SelectedText(); got != "hello" {
		t.Errorf("selected %q after dragging to the space; want %q", got, "hello")
	}
	m, _ = m.Update(tea.MouseReleaseMsg{X: 15})
	if m.IsSelecting() {
		t.Error("still dragging after release")
	}
	m, _ = m.Update(tea.MouseMotionMsg{X: 20})
	if got := m.SelectedText(); got != "hello" {
		t.Errorf("motion after release changed the selection to %q", got)
	}
}
