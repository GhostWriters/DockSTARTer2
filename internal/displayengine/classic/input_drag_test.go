package classic

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestPanelCommandBoxDragSelects checks that the console panel passes a
// text drag's motion and release to its Command box.
func TestPanelCommandBoxDragSelects(t *testing.T) {
	m := NewPanelModel("system", "local", "", "")
	m.Expanded = true
	m.PanelHeight = 10
	m.SetSize(60, 40)
	m.FocusInput()
	m.SyncInputPrompt()
	m.Input.SetValue("hello world")
	m.GetHitRegions(0, 0) // sets the text's screen column
	x := m.inputSection.InputTextX(panelSideWidth / 2)

	m.Input.HandleClick(x)
	updated, _ := m.Update(tea.MouseMotionMsg{X: x + 5})
	m = updated.(PanelModel)
	if got := m.Input.SelectedText(); got != "hello" {
		t.Errorf("selected %q; want %q", got, "hello")
	}
	updated, _ = m.Update(tea.MouseReleaseMsg{X: x + 5})
	m = updated.(PanelModel)
	if m.Input.IsSelecting() {
		t.Error("still dragging after release")
	}
}

// TestSectionReportsTextDrag checks an input section reports a text drag as
// a drag in progress, so AppModel gives it the mouse until release.
func TestSectionReportsTextDrag(t *testing.T) {
	sec, inp := NewSinputSection("drag_test", "Name", "hello world")
	outer := NewMenuModel("outer", "", "", nil)
	outer.AddContentSection(sec)
	if outer.IsDragging() {
		t.Fatal("drag reported before a click")
	}
	inp.HandleClick(0)
	if !sec.IsDragging() || !outer.IsDragging() {
		t.Errorf("text drag not reported: section %v, outer %v", sec.IsDragging(), outer.IsDragging())
	}
	inp.EndDrag()
	if outer.IsDragging() {
		t.Error("drag still reported after it ended")
	}
}
