package tui

import (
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
		show, ok := testPicker(1, saved).Show()().(displayengine.ShowDialogMsg)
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

// TestCheckedPick checks Done sends the checked choice's pick, and nothing
// with none checked.
func TestCheckedPick(t *testing.T) {
	c := testPicker(2, 0).Choices()
	if pick := checkedPick(c.Items, c.Picks); pick == nil || pick() != (pickedLevel{2}) {
		t.Error("Done doesn't send the checked choice's pick")
	}
	c.Items[2].Checked = false
	if checkedPick(c.Items, c.Picks) != nil {
		t.Error("Done sends a pick with nothing checked")
	}
}
