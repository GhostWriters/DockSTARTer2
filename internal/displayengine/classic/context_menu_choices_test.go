package classic

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// pickedMsg is what a test choice's pick returns.
type pickedMsg struct{ i int }

// choicesRow returns a picker row offering items.
func choicesRow(items []MenuItem) MenuItem {
	return MenuItem{Tag: "Mode", SpaceOnly: true, Action: func() tea.Msg { return ranMsg{} },
		Choices: func() *PickerChoices {
			return &PickerChoices{Items: items, Pick: func(i int) tea.Msg { return pickedMsg{i} }}
		}}
}

func radioChoiceItems(n int) []MenuItem {
	var out []MenuItem
	for i := range n {
		out = append(out, MenuItem{Tag: fmt.Sprintf("Opt%d", i), Desc: "{{|Theme_Desc|}}d", IsRadioButton: true, Checked: i == 1})
	}
	return out
}

// TestChoiceMenuItems checks a picker row's context menu lists its choices
// inline after the activate item, and a pick wraps the choice's message.
func TestChoiceMenuItems(t *testing.T) {
	m := NewMenuModel("c", "C", "", []MenuItem{choicesRow(radioChoiceItems(3))})
	items := m.contextMenuItems(0)
	// header, separator, activate, separator, 3 choices, separator
	if len(items) < 8 {
		t.Fatalf("%d items; want the choices listed", len(items))
	}
	if items[2].Label != "Change Mode…" {
		t.Errorf("first item %q; want the activate item", items[2].Label)
	}
	for i, it := range items[4:7] {
		if it.Label != fmt.Sprintf("Opt%d", i) || it.SubLabel != "d" || !it.IsRadioButton || it.Indent != 2 || it.Checked != (i == 1) {
			t.Errorf("choice %d: %+v", i, it)
		}
	}
	if !items[7].IsSeparator {
		t.Errorf("item after the choices %+v; want a separator", items[7])
	}
	got, ok := items[6].Action().(PickChoiceMsg)
	if !ok || got.Msg != (pickedMsg{2}) {
		t.Errorf("pick gave %#v; want PickChoiceMsg{pickedMsg{2}}", got)
	}
}

// TestChoiceMenuItemsLeftOut checks the rows whose choices aren't listed.
func TestChoiceMenuItemsLeftOut(t *testing.T) {
	mixed := radioChoiceItems(2)
	mixed[1].IsRadioButton = false
	locked := choicesRow(radioChoiceItems(2))
	locked.Locked = true
	for name, row := range map[string]MenuItem{
		"too many":    choicesRow(radioChoiceItems(MaxInlineChoices + 1)),
		"not a radio": choicesRow(mixed),
		"locked":      locked,
		"none":        choicesRow(nil),
	} {
		m := NewMenuModel("c", "C", "", []MenuItem{row})
		if got := m.choiceMenuItems(0); got != nil {
			t.Errorf("%s: %d choices listed; want none", name, len(got))
		}
	}
	if got := NewMenuModel("c", "C", "", []MenuItem{choicesRow(radioChoiceItems(MaxInlineChoices))}).choiceMenuItems(0); len(got) != MaxInlineChoices {
		t.Errorf("%d choices at the limit; want %d", len(got), MaxInlineChoices)
	}
}

// TestChoicesFollowOwnActivateItem checks a menu supplying its own activate
// item lists no choices either.
func TestChoicesFollowOwnActivateItem(t *testing.T) {
	m := NewMenuModel("c", "C", "", []MenuItem{choicesRow(radioChoiceItems(2))})
	m.SetOwnActivateItem(true)
	for _, it := range m.contextMenuItems(0) {
		if it.IsRadioButton || it.Label == "Change Mode…" {
			t.Errorf("item %q listed; want neither the activate item nor the choices", it.Label)
		}
	}
}
