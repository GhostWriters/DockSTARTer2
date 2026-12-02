package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// labelSpanIn returns the column of label's left tee in rendered row y of
// view, and the column of its right tee.
func labelSpanIn(t *testing.T, view string, y int, label string) (int, int) {
	t.Helper()
	rows := strings.Split(view, "\n")
	if y < 0 || y >= len(rows) {
		t.Fatalf("row %d of %d", y, len(rows))
	}
	row := []rune(ansi.Strip(rows[y]))
	for i := 0; i+len(label) <= len(row); i++ {
		if string(row[i:i+len(label)]) == label {
			return i - 1, i + len(label)
		}
	}
	t.Fatalf("no %q in row %d: %q", label, y, string(row))
	return -1, -1
}

// TestPanelInsOvrRegionCoversTheLabel checks the console panel's INS/OVR
// region covers the label and its tees where they're drawn.
func TestPanelInsOvrRegionCoversTheLabel(t *testing.T) {
	m := NewPanelModel("system", "local", "", "")
	m.Expanded = true
	m.PanelHeight = 10
	m.SetSize(60, 40)
	m.FocusInput()
	m.SyncInputPrompt()
	view := m.ViewString()
	for _, r := range m.GetHitRegions(0, 0) {
		if r.ID != IDPanel+"."+IDInsOvr {
			continue
		}
		l, rt := labelSpanIn(t, view, r.Y, "INS")
		if r.X != l || r.X+r.Width-1 != rt {
			t.Errorf("region columns %d-%d, label drawn at %d-%d", r.X, r.X+r.Width-1, l, rt)
		}
		return
	}
	t.Fatal("no INS/OVR region")
}

// TestSectionInsOvrRegionCoversTheLabel checks an input section's INS/OVR
// region covers the label and its tees where they're drawn.
func TestSectionInsOvrRegionCoversTheLabel(t *testing.T) {
	m, _ := NewSinputSection("sec", "Value", "abc")
	m.SetInsOvrLabel(true)
	m.SetInputEditing(true)
	m.SetSize(30, 3)
	view := m.ViewString()
	for _, r := range m.ExtraHitRegions(0, 0, 0) {
		if r.ID != "sec."+IDInsOvr {
			continue
		}
		l, rt := labelSpanIn(t, view, r.Y, "INS")
		if r.X != l || r.X+r.Width-1 != rt {
			t.Errorf("region columns %d-%d, label drawn at %d-%d", r.X, r.X+r.Width-1, l, rt)
		}
		return
	}
	t.Fatal("no INS/OVR region")
}

// TestPanelInsOvrToggleShowsAtOnce checks the label follows a toggle on the
// next frame.
func TestPanelInsOvrToggleShowsAtOnce(t *testing.T) {
	m := NewPanelModel("system", "local", "", "")
	m.Expanded = true
	m.PanelHeight = 10
	m.SetSize(60, 40)
	m.FocusInput()
	m.SyncInputPrompt()
	_ = m.ViewString()
	m.Input.ToggleOverwrite()
	m.SyncInputPrompt()
	if !strings.Contains(ansi.Strip(m.ViewString()), "OVR") {
		t.Error("label still INS after the toggle")
	}
}
