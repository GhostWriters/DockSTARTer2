package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

// RadioChoices is a picker's radio list: its rows, and the message picking
// each sends, closing nothing. The picker's dialog and its row's context
// menu share it.
type RadioChoices struct {
	Items []displayengine.MenuItem
	Picks []func() tea.Msg
}

// Add appends a row and the message picking it sends.
func (c *RadioChoices) Add(item displayengine.MenuItem, pick func() tea.Msg) {
	item.IsRadioButton, item.Selectable = true, true
	c.Items = append(c.Items, item)
	c.Picks = append(c.Picks, pick)
}

// checked returns the index of the current choice, or -1.
func (c RadioChoices) checked() int {
	return slices.IndexFunc(c.Items, func(it displayengine.MenuItem) bool { return it.Checked })
}

// RadioPicker is a picker row's radio list, which builds both its dialog and
// the choices its context menu lists.
type RadioPicker struct {
	ID, Title, Subtitle string
	Done                string     // Done's help
	CancelHelp          string     // Cancel's help; "Cancel and close." when empty
	Saved               func() int // the saved choice, for the reset mark; -1 for none
	Choices             func() RadioChoices
}

// WithRadioPicker returns item opening p's dialog, its context menu listing
// p's choices.
func WithRadioPicker(item displayengine.MenuItem, p RadioPicker) displayengine.MenuItem {
	item.SpaceOnly = true
	item.Action = p.Show()
	item.Choices = p.pickerChoices
	return item
}

// Show returns the command showing p's dialog: its choices, the current one
// marked, with Done and Cancel.
func (p RadioPicker) Show() tea.Cmd {
	return func() tea.Msg {
		c := p.Choices()
		menu := displayengine.NewMenuModel(p.ID, p.Title, p.Subtitle, c.Items)
		menu.SetSavedRadio(p.Saved())
		menu.SetUpdateInterceptor(RadioGroupInterceptor(p.ID))
		done := func() tea.Msg {
			if pick := checkedPick(menu.GetItems(), c.Picks); pick != nil {
				return CloseDialogThen(pick)()
			}
			return displayengine.CloseDialogMsg{}
		}
		cancelHelp := p.CancelHelp
		if cancelHelp == "" {
			cancelHelp = "Cancel and close."
		}
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: done, Disabled: menu.ChecksUnchanged(), Help: p.Done},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: cancelHelp},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()
		menu.Select(max(c.checked(), 0))
		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

// checkedPick returns the pick of the checked row, or nil.
func checkedPick(items []displayengine.MenuItem, picks []func() tea.Msg) func() tea.Msg {
	for i, it := range items {
		if it.Checked && i < len(picks) {
			return picks[i]
		}
	}
	return nil
}

// pickerChoices is p's row's Choices hook.
func (p RadioPicker) pickerChoices() *displayengine.PickerChoices {
	c := p.Choices()
	return &displayengine.PickerChoices{Items: c.Items, Pick: func(i int) tea.Msg { return c.Picks[i]() }, Saved: p.Saved}
}
