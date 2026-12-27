package tui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

// pickedLevel is what the test picker's choices send.
type pickedLevel struct{ i int }

// testPicker returns a three-choice picker, choice checked staged and saved
// saved.
func testPicker(checked, saved int) RadioPicker {
	return RadioPicker{ID: "test_picker", Title: "Test", Subtitle: "Pick one", Done: "Confirm.",
		Saved: func() int { return saved },
		Choices: func() RadioChoices {
			var c RadioChoices
			for i, tag := range []string{"Zero", "One", "Two"} {
				c.Add(displayengine.MenuItem{Tag: tag, Checked: i == checked}, func() tea.Msg { return pickedLevel{i} })
			}
			return c
		}}
}

// TestRadioPickerDialogMarksSaved checks the picker's dialog marks the saved
// choice while another is checked, as its context menu does.
func TestRadioPickerDialogMarksSaved(t *testing.T) {
	view := func(saved int) string {
		open := testPicker(1, saved).Show()().(displayengine.DoMsg)()
		show, ok := open().(displayengine.ShowDialogMsg)
		if !ok {
			t.Fatal("Show gave no dialog")
		}
		menu := show.Dialog.(*displayengine.MenuModel)
		menu.SetSize(60, 20)
		return menu.ViewString()
	}
	if view(0) == view(1) {
		t.Error("the dialog looks the same with the saved choice checked and with another checked; want the saved one marked")
	}
}

// TestRadioPickerDone checks Done closes the dialog and sends the checked choice's
// pick to the screen, and Enter with nothing changed only closes it.
func TestRadioPickerDone(t *testing.T) {
	for _, tt := range []struct {
		keys []tea.KeyPressMsg
		want []tea.Msg
	}{
		{[]tea.KeyPressMsg{{Code: tea.KeyDown}, {Code: tea.KeyDown}, {Code: tea.KeySpace, Text: " "}, {Code: tea.KeyEnter}}, []tea.Msg{pickedLevel{2}}},
		{[]tea.KeyPressMsg{{Code: tea.KeyEnter}}, nil},
	} {
		m, screen := iconModel(t)
		for _, msg := range cmdMsgs(testPicker(0, 0).Show()) {
			pumpAll(t, m, msg)
		}
		if _, ok := m.dialog.(*displayengine.MenuModel); !ok {
			t.Fatalf("dialog %T; want the picker", m.dialog)
		}
		screen.got = nil
		for _, key := range tt.keys {
			pumpAll(t, m, key)
		}
		if m.dialog != nil {
			t.Errorf("%v: dialog %T; want it closed", tt.keys, m.dialog)
		}
		var picks []tea.Msg
		for _, msg := range screen.got {
			if _, ok := msg.(pickedLevel); ok {
				picks = append(picks, msg)
			}
		}
		if !slices.Equal(picks, tt.want) {
			t.Errorf("%v: sent %v; want %v", tt.keys, picks, tt.want)
		}
	}
}
