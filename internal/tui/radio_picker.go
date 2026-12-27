package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

// RadioChoices has the rows of a picker, and for each the command that picks it, which
// doesn't close anything. The picker's dialog and the context menu of its row share it.
type RadioChoices struct {
	Items []displayengine.MenuItem
	Picks []tea.Cmd
}

// Add appends a row and the command that picks it.
func (c *RadioChoices) Add(item displayengine.MenuItem, pick tea.Cmd) {
	item.IsRadioButton, item.Selectable = true, true
	c.Items = append(c.Items, item)
	c.Picks = append(c.Picks, pick)
}

// RadioPicker is a list to pick one of a few choices from.
type RadioPicker struct {
	ID, Title, Subtitle string
	Done                string              // the help of its Done button
	Saved               func() int          // the saved choice, for the changed mark, or -1; nil for a picker without the mark
	Choices             func() RadioChoices // called in the session's Update
}

// WithRadioPicker returns item as a row that opens p's dialog, and whose context menu
// lists p's choices.
func WithRadioPicker(item displayengine.MenuItem, p RadioPicker) displayengine.MenuItem {
	item.SpaceOnly = true
	item.Action = p.Show()
	item.Choices = func() *displayengine.PickerChoices {
		c := p.Choices()
		return &displayengine.PickerChoices{Items: c.Items, Pick: func(i int) tea.Msg { return c.Picks[i]() }, Saved: p.Saved}
	}
	return item
}

// Show returns a command that opens p's dialog, with the current choice marked.
func (p RadioPicker) Show() tea.Cmd {
	return displayengine.Do(func() tea.Cmd {
		c := p.Choices()
		menu := displayengine.NewMenuModel(p.ID, p.Title, p.Subtitle, c.Items)
		menu.SetUpdateInterceptor(RadioGroupInterceptor(p.ID))
		done := displayengine.Do(func() tea.Cmd {
			if i := checkedRow(menu.GetItems()); i >= 0 {
				return CloseDialogThen(c.Picks[i])
			}
			return CloseDialog()
		})
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: done, Disabled: menu.ChecksUnchanged(), Help: p.Done},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: CloseDialog(), Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		if p.Saved != nil {
			menu.SetSavedRadio(p.Saved())
			menu.AddSavedReset()
		}
		menu.Select(max(checkedRow(c.Items), 0))
		return func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: menu} }
	})
}

// checkedRow returns the index of the row that's checked, or -1.
func checkedRow(items []displayengine.MenuItem) int {
	return slices.IndexFunc(items, func(it displayengine.MenuItem) bool { return it.Checked })
}
