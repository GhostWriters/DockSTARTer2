package classic

import "testing"

// TestNewMenuOpensAtTop checks a menu built again opens at the top, not
// where an earlier copy of it was left.
func TestNewMenuOpensAtTop(t *testing.T) {
	items := []MenuItem{{Tag: "One"}, {Tag: "Two"}, {Tag: "Three"}}
	NewMenuModel("reenter", "", "", items).Select(2)
	if m := NewMenuModel("reenter", "", "", items); m.cursor != 0 {
		t.Errorf("cursor %d; want 0, the top", m.cursor)
	}
}

// TestPickOneOpensOnChecked checks a list of radio buttons opens on its
// checked item.
func TestPickOneOpensOnChecked(t *testing.T) {
	items := []MenuItem{
		{Tag: "Group", IsSeparator: true},
		{Tag: "One", IsRadioButton: true, Selectable: true},
		{Tag: "Two", IsRadioButton: true, Selectable: true, Checked: true},
		{Tag: "Three", IsRadioButton: true, Selectable: true},
	}
	if m := NewMenuModel("pick-one", "", "", items); m.cursor != 2 {
		t.Errorf("cursor %d; want 2, the checked item", m.cursor)
	}
}

// TestMixedListOpensAtTop checks a list with rows other than radio buttons
// opens at the top even when a radio button is checked.
func TestMixedListOpensAtTop(t *testing.T) {
	items := []MenuItem{
		{Tag: "Option", IsCheckbox: true, Selectable: true},
		{Tag: "Mode", IsRadioButton: true, Selectable: true, Checked: true},
		{Tag: "Action", Selectable: true},
	}
	if m := NewMenuModel("mixed-list", "", "", items); m.cursor != 0 {
		t.Errorf("cursor %d; want 0, the top", m.cursor)
	}
}
