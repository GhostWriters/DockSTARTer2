package console

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestCLIViewportWrapsLogLines(t *testing.T) {
	const long = "Running: docker compose up -d --no-deps amd audiobookshelf azuracast backrest"
	m := newCLIViewportModel([]string{long})
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 10})
	m.Update(cliAppendMsg{lines: []string{long}})
	m.Update(cliSetHeaderMsg{line: long})
	m.Update(cliSetLinesMsg{lines: []string{long}})

	check := func(width int) {
		t.Helper()
		for _, wrapped := range append(append([]string(nil), m.historyWrapped...), m.header) {
			if strings.Join(strings.Fields(wrapped), " ") != long {
				t.Errorf("width %d: wrapped line %q doesn't hold the whole line", width, wrapped)
			}
			for row := range strings.SplitSeq(wrapped, "\n") {
				if ansi.StringWidth(row) > width {
					t.Errorf("width %d: row %q is wider", width, row)
				}
			}
		}
		if got := ansi.StringWidth(m.composeRendered[0]); got != width {
			t.Errorf("width %d: compose line is %d wide, want it cut to the width", width, got)
		}
	}
	check(30)

	// A new width rewraps the lines as written.
	m.Update(tea.WindowSizeMsg{Width: 50, Height: 10})
	m.Update(cliSetLinesMsg{lines: []string{long}})
	check(50)
}
