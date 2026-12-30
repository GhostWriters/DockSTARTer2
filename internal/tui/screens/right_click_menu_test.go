package screens

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// pumpApp sends msg to m, then feeds back every message its commands give,
// skipping commands that wait, until none are left.
func pumpApp(m tea.Model, msg tea.Msg) tea.Model {
	queue := []tea.Msg{msg}
	for steps := 0; len(queue) > 0 && steps < 200; steps++ {
		var cmd tea.Cmd
		m, cmd = m.Update(queue[0])
		queue = append(queue[1:], cmdMsgs(cmd)...)
	}
	return m
}

// findText returns the cell where text starts on m's screen, or -1s.
func findText(m tea.Model, text string) (x, y int) {
	for y, line := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		if i := strings.Index(line, text); i >= 0 {
			return len([]rune(line[:i])), y
		}
	}
	return -1, -1
}

// clickAt presses and releases button at (x, y).
func clickAt(m tea.Model, x, y int, button tea.MouseButton) tea.Model {
	m = pumpApp(m, tea.MouseClickMsg{X: x, Y: y, Button: button})
	return pumpApp(m, tea.MouseReleaseMsg{X: x, Y: y, Button: button})
}

// TestRowMenuHelpAndFocus checks right-clicking a Config menu row, Prune,
// opens its own menu, whose Help gives the row's help as F1 does, and
// leaves the selection on the first row, where it was.
func TestRowMenuHelpAndFocus(t *testing.T) {
	screen := NewConfigMenuScreen(true, "local")
	var m tea.Model = tui.NewAppModel(context.Background(), config.AppConfig{}, "", "local", "", nil, screen)
	m = pumpApp(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if got := selectedTag(screen); got != "Full Setup" {
		t.Fatalf("selection starts on %q; want Full Setup", got)
	}
	x, y := findText(m, "Prune Docker System")
	if x < 0 {
		t.Fatal("no Prune row")
	}
	m = clickAt(m, x+2, y, tea.MouseRight)
	if hx, _ := findText(m, "Clipboard"); hx < 0 {
		t.Fatalf("not the row's own menu:\n%s", ansi.Strip(m.View().Content))
	}
	hx, hy := findText(m, "Help")
	if hx < 0 {
		t.Fatal("no Help item")
	}
	m = clickAt(m, hx+1, hy, tea.MouseLeft)
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Remove unused images, containers, and volumes") {
		t.Errorf("help lacks Prune's own:\n%s", view)
	}
	if got := selectedTag(screen); got != "Full Setup" {
		t.Errorf("selection on %q after the right-click; want Full Setup, where it was", got)
	}
}

// TestMenuKeyInBoxes checks the context menu key opens the menu of the box that's typed
// in, with its clipboard, as a right-click on it does.
func TestMenuKeyInBoxes(t *testing.T) {
	for title, d := range map[string]tea.Model{
		"Current Value": newSetValueDialog("QBIT__TAG", "Qbit", "", "/tmp/.env", "'latest'", nil, "", "", "", nil, nil),
		"Variable Name": newAddVarDialog("QBIT", "Qbit", "", nil, []addVarItem{{name: "QBIT__TAG"}}, nil),
	} {
		var m tea.Model = tui.NewAppModel(context.Background(), config.AppConfig{}, "", "local", "", nil, NewConfigMenuScreen(true, "local"))
		m = pumpApp(m, tea.WindowSizeMsg{Width: 120, Height: 40})
		m = pumpApp(m, displayengine.ShowDialogMsg{Dialog: d})
		if x, _ := findText(m, title); x < 0 { // draws the frame the key is pressed on
			t.Fatalf("%s: no such box:\n%s", title, ansi.Strip(m.View().Content))
		}
		m = pumpApp(m, tea.KeyPressMsg{Code: tea.KeyF3})
		if x, _ := findText(m, "Clipboard"); x < 0 {
			t.Errorf("%s: not the box's own menu:\n%s", title, ansi.Strip(m.View().Content))
		}
	}
}

// TestKeysOnFocus checks F1 and the context menu key act on what has the focus: a title
// bar's or a pane's icon, not the row or line under it, and Add Variable's row.
func TestKeysOnFocus(t *testing.T) {
	server := func() tui.ScreenModel { return newServerOptionsScreen(false, false) }
	for _, tt := range []struct {
		name   string
		screen func() tui.ScreenModel
		dialog func() tea.Model // over the screen
		key    rune             // moves the focus there
		help   string
		menu   string // the menu's title
	}{
		{"page's title bar", server, nil, tea.KeyF9, "Close this dialog.", "Close"},
		{"program box's title bar", server, func() tea.Model { return tui.NewProgramBoxModel("Task", "", "") }, tea.KeyF9, "Close this dialog.", "Close"},
		{"editor pane's icon", func() tui.ScreenModel { return testEditor(t, envLayoutSideBySide) }, nil, tea.KeyF9, "Show only this tab", "Maximize"},
		{"Add Variable's row", server, func() tea.Model {
			return newAddVarDialog("QBIT", "Qbit", "", []struct{ prefix, label, tag, help string }{{"QBIT__", "QBIT__", "Generic", "Any name."}}, nil, nil)
		}, tea.KeyTab, "Any name.", "Generic"},
	} {
		for key, want := range map[rune]string{tea.KeyF1: tt.help, tea.KeyF3: ">" + tt.menu + "<"} {
			var m tea.Model = tui.NewAppModel(context.Background(), config.AppConfig{}, "", "local", "", nil, tt.screen())
			m = pumpApp(m, tea.WindowSizeMsg{Width: 120, Height: 40})
			if tt.dialog != nil {
				m = pumpApp(m, displayengine.ShowDialogMsg{Dialog: tt.dialog()})
			}
			m = pumpApp(m, tea.KeyPressMsg{Code: tt.key})
			_ = m.View() // the frame the key is pressed on
			m = pumpApp(m, tea.KeyPressMsg{Code: key})
			if view := ansi.Strip(m.View().Content); !strings.Contains(view, want) {
				t.Errorf("%s: %v doesn't show %q:\n%s", tt.name, key, want, view)
			}
		}
	}
}
