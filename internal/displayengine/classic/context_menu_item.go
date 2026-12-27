package classic

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ContextMenuItem is a single entry in a ContextMenuModel.
type ContextMenuItem struct {
	Label       string  // Displayed text; on a separator, a heading set in the line
	SubLabel    string  // Optional second line shown below Label (e.g. the actual value)
	Help        string  // Optional help text (shown in helpline when item is focused)
	IsSeparator bool    // When true, renders as a horizontal divider and is not selectable
	IsHeader    bool    // When true, renders Label as a non-selectable title row
	Disabled    bool    // When true, renders dimmed and is not selectable or executable
	Action      tea.Cmd // Executed when the item is selected; should close the dialog itself, but a checkbox's or radio button's
	// SubItems, when non-empty, open a submenu: by selecting the item, its
	// arrow, a right-click or the right arrow key. With an Action too the row
	// is split: selecting the label runs Action, and the rest open the submenu.
	SubItems []ContextMenuItem
	Indent   int // Columns Label and SubLabel are indented, for items under the one above
	// IsCheckbox and IsRadioButton draw a checkbox or radio button before the
	// label, checked when Checked, as menu lists do. Their Action must not
	// close the menu: a checkbox leaves it open, and a radio button closes
	// only the submenu it's in, so more can be changed. The menu's builder
	// (SetBuilder) redraws the marks once the change is made.
	IsCheckbox    bool
	IsRadioButton bool
	Checked       bool
	// Changed draws the changed markers around the label, and MarksChanges
	// keeps their columns, blank while unchanged, as a list marking changes
	// does; any row doing either gives every row the columns. On a leading
	// header they mark the title.
	Changed      bool
	MarksChanges bool
}

// split reports whether the row runs an action from its label and opens its
// submenu from the rest.
func (i ContextMenuItem) split() bool { return len(i.SubItems) > 0 && i.Action != nil }

// selectable reports whether the item can be highlighted and run.
func (i ContextMenuItem) selectable() bool { return !i.IsSeparator && !i.IsHeader && !i.Disabled }

// marked reports whether the row draws a checkbox or radio button.
func (i ContextMenuItem) marked() bool { return i.IsCheckbox || i.IsRadioButton }

// choiceW returns the widest label of the row's submenu when that is a list
// of radio buttons, whose pick the row's description shows; else 0.
func (i ContextMenuItem) choiceW() int {
	w := 0
	for _, sub := range i.SubItems {
		if !sub.IsRadioButton {
			return 0
		}
		w = max(w, lipgloss.Width(sub.Label))
	}
	return w
}
