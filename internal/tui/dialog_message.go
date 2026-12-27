package tui

import (
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

// MessageType represents the type of message dialog
type MessageType int

const (
	MessageInfo MessageType = iota
	MessageSuccess
	MessageWarning
	MessageError
)

// messageDialogModel shows a message with an OK button. The colors of the border
// and title tell its type. It closes with true.
type messageDialogModel struct {
	*displayengine.MenuModel
}

func dialogTypeForMessage(msgType MessageType) displayengine.DialogType {
	switch msgType {
	case MessageSuccess:
		return displayengine.DialogTypeSuccess
	case MessageWarning:
		return displayengine.DialogTypeWarning
	case MessageError:
		return displayengine.DialogTypeError
	default:
		return displayengine.DialogTypeInfo
	}
}

func newMessageDialog(title, message string, msgType MessageType) *messageDialogModel {
	d := newQuestionDialog("message_dialog", title, message, []displayengine.ButtonDef{
		{Label: " OK ", ZoneID: "btn-select", Action: closeWith(true), Help: "Dismiss this message."},
	}, 0)
	d.SetDialogType(dialogTypeForMessage(msgType))
	d.SetBorderStyle(displayengine.BorderStyleRounded)
	return &messageDialogModel{MenuModel: d}
}

// Update implements tea.Model. Any key closes it, except in the title bar, whose [?]
// and [x] have keys of their own.
func (m *messageDialogModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.KeyPressMsg); ok && !m.TitleBarFocused() {
		return m, m.SetProcessingBtnDeferred("btn-select", closeWith(true))
	}
	_, cmd := m.MenuModel.Update(msg)
	return m, cmd
}

// SetSize keeps the message narrow enough to read easily.
func (m *messageDialogModel) SetSize(width, height int) {
	m.MenuModel.SetSize(min(width, 60), height)
}
