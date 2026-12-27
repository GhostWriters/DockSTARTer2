// Package clip copies text to the user's clipboard.
package clip

import (
	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
)

// Copy returns a command that copies text to the clipboard of the machine this runs on
// and, through the terminal, to that of the user, who may be on another one. A terminal
// that doesn't support that ignores it.
func Copy(text string) tea.Cmd {
	return tea.Batch(
		func() tea.Msg { _ = clipboard.WriteAll(text); return nil },
		tea.SetClipboard(text),
	)
}
