package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/displayengine"
)

// questionView returns what the open question looks like and where it is over
// the box, "" without one.
func (m *ProgramBoxModel) questionView() (view string, x, y int) {
	if !m.asking() {
		return "", 0, 0
	}
	view = m.questions[0].dialog.ViewString()
	box := m.outer.ViewString()
	return view, (lipgloss.Width(box) - lipgloss.Width(view)) / 2, (lipgloss.Height(box) - lipgloss.Height(view)) / 2
}

// ViewString returns the box with an open question over it.
func (m *ProgramBoxModel) ViewString() string {
	view, _, _ := m.questionView()
	return displayengine.OverlayCentered(view, m.outer.ViewString())
}

// View implements tea.Model
func (m *ProgramBoxModel) View() tea.View {
	v := tea.NewView(m.ViewString())
	v.MouseMode = tea.MouseModeCellMotion
	v.AltScreen = true
	return v
}

// Layers implements LayeredView. An open question's layers are next to the box's
// and not inside them: the caller moves and lifts each layer it gets, but not
// what's inside.
func (m *ProgramBoxModel) Layers() []*lipgloss.Layer {
	layers := m.outer.Layers()
	if !m.asking() {
		return layers
	}
	const overBox = 1000 // more than what the box itself uses
	_, x, y := m.questionView()
	layers = slices.Clone(layers)
	for _, l := range m.questions[0].dialog.Layers() {
		layers = append(layers, lipgloss.NewLayer(l.GetContent()).X(l.GetX()+x).Y(l.GetY()+y).Z(l.GetZ()+overBox))
	}
	return layers
}

// GetHitRegions implements displayengine.HitRegionProvider for mouse hit testing
func (m *ProgramBoxModel) GetHitRegions(offsetX, offsetY int) []displayengine.HitRegion {
	regions := m.outer.GetHitRegions(offsetX, offsetY)
	if m.asking() {
		_, x, y := m.questionView()
		regions = append(regions, m.questions[0].dialog.GetHitRegions(offsetX+x, offsetY+y)...)
	}
	return regions
}

// GetInputCursor implements InputCursorProvider for an open question.
func (m *ProgramBoxModel) GetInputCursor() (relX, relY int, shape tea.CursorShape, ok bool) {
	if !m.asking() {
		return 0, 0, tea.CursorBar, false
	}
	cp, ok := m.questions[0].dialog.(InputCursorProvider)
	if !ok {
		return 0, 0, tea.CursorBar, false
	}
	relX, relY, shape, ok = cp.GetInputCursor()
	_, x, y := m.questionView()
	return x + relX, y + relY, shape, ok
}
