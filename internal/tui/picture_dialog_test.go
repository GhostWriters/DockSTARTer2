package tui

import (
	"image"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestUnderDialog checks a picture is left off only where a dialog, with
// its shadow, covers one of its cells.
func TestUnderDialog(t *testing.T) {
	areas := []image.Rectangle{dialogArea(20, 10, 30, 8)}
	for _, tc := range []struct {
		name string
		pic  tea.Image
		want bool
	}{
		{"status bar, above the dialog", tea.Image{X: 2, Y: 0, Width: 3, Height: 1}, false},
		{"beside the dialog", tea.Image{X: 60, Y: 12, Width: 5, Height: 1}, false},
		{"inside the dialog", tea.Image{X: 30, Y: 12, Width: 5, Height: 1}, true},
		{"over its left edge", tea.Image{X: 17, Y: 12, Width: 5, Height: 1}, true},
		{"on its shadow row", tea.Image{X: 30, Y: 18, Width: 5, Height: 1}, true},
	} {
		if got := underDialog(tc.pic, areas); got != tc.want {
			t.Errorf("%s: under a dialog %v, want %v", tc.name, got, tc.want)
		}
	}
	if underDialog(tea.Image{X: 30, Y: 12, Width: 5, Height: 1}, nil) {
		t.Error("under a dialog with none open")
	}
}
