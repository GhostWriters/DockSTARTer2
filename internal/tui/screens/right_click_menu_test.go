package screens

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/config"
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

// cmdMsgs runs cmd and returns its messages, flattening batches; a command
// that waits longer than a button press gives none.
func cmdMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case msg := <-ch:
		if batch, ok := msg.(tea.BatchMsg); ok {
			var out []tea.Msg
			for _, c := range batch {
				out = append(out, cmdMsgs(c)...)
			}
			return out
		}
		if msg == nil {
			return nil
		}
		return []tea.Msg{msg}
	case <-time.After(150 * time.Millisecond):
		return nil
	}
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
