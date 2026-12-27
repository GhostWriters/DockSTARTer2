package classic

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"

	"DockSTARTer2/internal/clip"
	"DockSTARTer2/internal/tui/components/sinput"
)

// ShowInputContextMenuWithTitle is like ShowInputContextMenu but overrides
// the header label and gives the Help item help, the input's own as F1
// shows it; nil opens the general help.
func ShowInputContextMenuWithTitle(input sinput.Model, titleOverride string, help *HelpContext, x, y, screenW, screenH int) tea.Cmd {
	items := buildInputContextMenuItems(input, titleOverride, help)
	return func() tea.Msg {
		return ShowDialogMsg{Dialog: NewContextMenuModel(x, y, screenW, screenH, items)}
	}
}

func buildInputContextMenuItems(input sinput.Model, titleOverride string, help *HelpContext) []ContextMenuItem {
	copyText := input.CopyText()
	hasValue := input.Value() != ""
	pasteText, err := clipboard.ReadAll()
	hasClip := err == nil && pasteText != ""

	// Copy label reflects whether there is a selection.
	copyLabel := "Copy"
	copyHelp := "Copy all text to clipboard."
	if input.SelectedText() != "" {
		copyLabel = "Copy Selection"
		copyHelp = "Copy selected text to clipboard."
	}

	header := titleOverride
	if header == "" {
		header = strings.TrimSpace(input.Prompt)
	}
	if header == "" || header == ">" || header == ":" {
		header = strings.TrimSpace(input.Placeholder)
	}
	if header == "" {
		header = "Input"
	}

	items := []ContextMenuItem{
		{IsHeader: true, Label: header},
		{IsSeparator: true},
	}

	clipItems := []ContextMenuItem{
		{
			Label:    copyLabel,
			Help:     copyHelp,
			Disabled: copyText == "",
			Action: func() tea.Msg {
				return CloseDialogMsg{Result: clip.Copy(copyText), ForwardToParent: true}
			},
		},
		{
			Label:    "Cut",
			Help:     "Copy text to clipboard and delete it.",
			Disabled: copyText == "",
			Action: func() tea.Msg {
				return CloseDialogMsg{Result: sinput.CutMsg{}, ForwardToParent: true}
			},
		},
		{IsSeparator: true},
		{
			Label:    "Paste",
			Help:     "Insert clipboard text at the cursor.",
			Disabled: !hasClip,
			Action: func() tea.Msg {
				text, _ := clipboard.ReadAll()
				return CloseDialogMsg{Result: sinput.PasteMsg{Text: text}, ForwardToParent: true}
			},
		},
		{IsSeparator: true},
		{
			Label:    "Select All",
			Help:     "Select all text in the field.",
			Disabled: !hasValue,
			Action: func() tea.Msg {
				return CloseDialogMsg{Result: sinput.SelectAllMsg{}, ForwardToParent: true}
			},
		},
	}

	return AppendContextMenuTail(items, clipItems, help)
}
