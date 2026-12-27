package screens

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	dsexec "DockSTARTer2/internal/exec"
	"DockSTARTer2/internal/tui"
)

// showError returns a command that shows an error message.
func showError(title, message string) tea.Cmd {
	return func() tea.Msg {
		return tui.ShowMessageDialogMsg{Title: title, Message: message, Type: tui.MessageError}
	}
}

// askSudo returns a command that asks for the sudo password with question, and does what
// passed says if it's right.
func askSudo(question string, passed func() tea.Cmd) tea.Cmd {
	prompt := tui.ShowPromptDialogMsg{
		Title: "Sudo Authentication", Question: question, Sensitive: true,
		OnResult: func(password string, confirmed bool) tea.Cmd {
			if !confirmed {
				return nil
			}
			return func() tea.Msg {
				if err := dsexec.CheckPassword(context.Background(), password); err != nil {
					return showError("Authentication Failed", console.Literal(err.Error()))()
				}
				return displayengine.DoMsg(passed)
			}
		},
	}
	return func() tea.Msg { return prompt }
}
