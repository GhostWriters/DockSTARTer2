package tui

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

// closeWith returns a command that closes the dialog with result.
func closeWith(result any) tea.Cmd {
	return func() tea.Msg { return displayengine.CloseDialogMsg{Result: result} }
}

// newQuestionDialog makes a dialog that asks question, a menu with it as its text
// and buttons to answer it, the one at focused having the focus.
func newQuestionDialog(id, title, question string, buttons []displayengine.ButtonDef, focused int) *displayengine.MenuModel {
	d := displayengine.NewMenuModel(id, title, "", nil)
	d.SetMaximized(false)
	d.SetIsDialog(true)
	d.SetDialogType(displayengine.DialogTypeConfirm)
	d.SetHelpPageText(question)
	text := displayengine.NewPlainTextSection(id+"_text", question)
	text.SetPlainTextStyle("", 1)
	d.AddContentSection(text)
	d.SetButtons(buttons)
	d.SetFocusedBtnIndex(focused)
	return d
}

// newConfirmDialog asks a yes or no question. It closes with the answer, a bool.
func newConfirmDialog(title, question string, defaultYes bool) *displayengine.MenuModel {
	focused := 1
	if defaultYes {
		focused = 0
	}
	return newQuestionDialog("confirm_dialog", title, question, []displayengine.ButtonDef{
		{Label: "Yes", ZoneID: "btn-yes", Action: closeWith(true), Help: "Confirm."},
		{Label: "No", ZoneID: "btn-cancel", Action: closeWith(false), Help: "Cancel."},
	}, focused)
}

// newChoiceDialog asks for one of choices, a button each, the one at focused having
// the focus. It closes with the index of the one chosen. The last is the one that Esc
// and the title bar's [x] choose.
func newChoiceDialog(title, question string, choices []string, focused int) *displayengine.MenuModel {
	buttons := make([]displayengine.ButtonDef, len(choices))
	for i, c := range choices {
		buttons[i] = displayengine.ButtonDef{Label: c, ZoneID: "btn-choice" + strconv.Itoa(i), Action: closeWith(i), Help: "Choose " + c + "."}
	}
	buttons[len(buttons)-1].ZoneID = "btn-cancel"
	return newQuestionDialog("choice_dialog", title, question, buttons, focused)
}
