package tui

import (
	"testing"

	"DockSTARTer2/internal/console"
)

// TestFlagsChangedAndReset checks Global Flags marks a flag whose box
// differs from the live setting, and Reset puts the live flags back.
func TestFlagsChangedAndReset(t *testing.T) {
	was := console.AssumeYes()
	d := NewFlagsToggleDialog()
	items := d.list.GetItems()
	i := 0
	for ; items[i].Tag != "YES"; i++ {
	}
	items[i].Selected, items[i].Checked = !was, !was
	d.list.SetItem(i, items[i])
	d.markChanged()
	if !d.list.GetItems()[i].Changed || !d.flagsChanged() {
		t.Fatal("YES isn't marked after toggling it")
	}
	d.Update(resetFlagsMsg{})
	if got := d.list.GetItems()[i]; got.Changed || got.Selected != was || d.flagsChanged() {
		t.Errorf("YES after Reset: changed %v, selected %v; want the live %v unmarked", got.Changed, got.Selected, was)
	}
	d.verbosity = console.VerboseLevel() + 1
	if !d.verbosityItem().Changed {
		t.Error("VERBOSE isn't marked at another level")
	}
}
