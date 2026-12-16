package classic

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// ranMsg is what the test rows' actions return.
type ranMsg struct{}

func activateTestMenu() *MenuModel {
	return NewMenuModel("act", "Act", "", []MenuItem{
		{Tag: "Picked", IsRadioButton: true, Selectable: true, Checked: true},
		{Tag: "Other", IsRadioButton: true, Selectable: true},
		{Tag: "Borders", IsCheckbox: true, Selectable: true, Checked: true},
		{Tag: "Shadows", IsCheckbox: true, Selectable: true},
		{Tag: "Logo", SpaceOnly: true, Action: func() tea.Msg { return ranMsg{} }},
		{Tag: "Config", Desc: "Setup", Help: "Open the config menu.", Action: func() tea.Msg { return ranMsg{} }},
		{Tag: "Inert"},
		{IsSeparator: true},
		{Tag: "Held", Action: func() tea.Msg { return ranMsg{} }, Locked: true},
		{Tag: "Options", Desc: "More", ActivateLabel: "Enter Options Menu", Action: func() tea.Msg { return ranMsg{} }},
		{Tag: "Tick", IsCheckbox: true, Selectable: true, ActivateLabel: "Tick It"},
	})
}

// TestActivateMenuItemWording checks each kind of row's first context menu
// item: its label, without the row's description, ActivateLabel replacing
// it, and that a row a click does nothing on has none.
func TestActivateMenuItemWording(t *testing.T) {
	m := activateTestMenu()
	for _, tt := range []struct {
		idx      int
		label    string
		sub      string
		disabled bool
		none     bool
	}{
		{idx: 0, label: "Select Picked", disabled: true},
		{idx: 1, label: "Select Other"},
		{idx: 2, label: "Turn Off Borders"},
		{idx: 3, label: "Turn On Shadows"},
		{idx: 4, label: "Change Logo…"},
		{idx: 5, label: "Config"},
		{idx: 6, none: true},
		{idx: 7, none: true},
		{idx: 8, label: "Held", disabled: true},
		{idx: 9, label: "Enter Options Menu"},
		{idx: 10, label: "Tick It"},
	} {
		name := GetPlainText(m.items[tt.idx].Tag)
		act, ok := m.activateMenuItem(tt.idx, name)
		if ok == tt.none {
			t.Errorf("row %d: item given = %v; want %v", tt.idx, ok, !tt.none)
			continue
		}
		if tt.none {
			continue
		}
		if act.Label != tt.label || act.SubLabel != tt.sub || act.Disabled != tt.disabled {
			t.Errorf("row %d: got %q/%q disabled %v; want %q/%q disabled %v",
				tt.idx, act.Label, act.SubLabel, act.Disabled, tt.label, tt.sub, tt.disabled)
		}
	}
}

// TestContextMenuStartsWithActivate checks a row's context menu has its
// activate item first under the header, and none when the screen supplies it.
func TestContextMenuStartsWithActivate(t *testing.T) {
	m := activateTestMenu()
	for _, own := range []bool{false, true} {
		m.SetOwnActivateItem(own)
		menu := m.ShowContextMenu(3, 0, 0)().(ShowDialogMsg).Dialog.(*ContextMenuModel)
		got := menu.items[0].Label // under the title, split off
		if own && got == "Turn On Shadows" || !own && got != "Turn On Shadows" {
			t.Errorf("own %v: first item %q", own, got)
		}
	}
}

// TestActivateRowActsAsClick checks the activate item does what a click on
// its row does: it toggles a checkbox, through Update and AbsorbMessage, and
// runs an action row's action.
func TestActivateRowActsAsClick(t *testing.T) {
	m := activateTestMenu()

	m.Update(m.activateRowCmd(3)())
	if !m.items[3].Checked {
		t.Error("Update: checkbox not turned on")
	}
	if cmd := m.AbsorbMessage(m.activateRowCmd(3)()); cmd == nil {
		t.Error("AbsorbMessage: activation not taken")
	}
	if m.items[3].Checked {
		t.Error("AbsorbMessage: checkbox not turned off")
	}

	other := activateTestMenu()
	if cmd := other.AbsorbMessage(m.activateRowCmd(3)()); cmd != nil {
		t.Error("another menu took the activation")
	}

	_, cmd := m.Update(m.activateRowCmd(5)())
	deferred, ok := cmd().(MenuDeferredActionMsg)
	if !ok {
		t.Fatalf("action row: got no deferred action")
	}
	_, cmd = m.Update(deferred)
	if _, ok := cmd().(ranMsg); !ok {
		t.Error("action row: its action didn't run")
	}
	if m.cursor != 5 {
		t.Errorf("action row: cursor %d; want 5", m.cursor)
	}
}

// TestActivateRowFocusesSection checks a row activated from its context menu
// in a section that doesn't hold the focus takes it, as a click does.
func TestActivateRowFocusesSection(t *testing.T) {
	first := NewMenuModel("first", "", "", []MenuItem{{Tag: "A", IsCheckbox: true, Selectable: true}})
	second := NewMenuModel("second", "", "", []MenuItem{{Tag: "B", IsCheckbox: true, Selectable: true}})
	outer := NewMenuModel("outer", "", "", nil)
	outer.AddContentSection(first)
	outer.AddContentSection(second)
	outer.focusedSection, outer.focusedItem = 0, FocusSelectBtn
	outer.Update(second.activateRowCmd(0)())
	if !second.items[0].Checked {
		t.Fatal("row not activated")
	}
	if outer.focusedSection != 1 || outer.focusedItem != FocusList {
		t.Errorf("focus on section %d, item %v; want section 1, the list", outer.focusedSection, outer.focusedItem)
	}
}
