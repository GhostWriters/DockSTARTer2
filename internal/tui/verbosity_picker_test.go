package tui

import (
	"testing"

	"DockSTARTer2/internal/console"
)

// TestVerbosityPickerChoices checks the VERBOSE row offers its levels in its
// context menu, the staged one checked and the live one saved, and a pick
// stages that level in the dialog.
func TestVerbosityPickerChoices(t *testing.T) {
	d := NewFlagsToggleDialog(console.NewSessionFlags())
	row := d.verbosityItem()
	if !row.SpaceOnly || row.Action == nil || row.Choices == nil {
		t.Fatalf("VERBOSE row: SpaceOnly %v, Action set %v, Choices set %v; want all", row.SpaceOnly, row.Action != nil, row.Choices != nil)
	}
	pc := row.Choices()
	if len(pc.Items) != len(verbosityLevels) || !pc.Items[d.verbosity].Checked || pc.Saved() != d.flags.VerboseLevel() {
		t.Fatalf("choices %d, level %d checked %v, saved %d; want %d levels, the staged one checked, the live one saved",
			len(pc.Items), d.verbosity, pc.Items[d.verbosity].Checked, pc.Saved(), len(verbosityLevels))
	}
	last := len(verbosityLevels) - 1
	d.Update(pc.Pick(last))
	if d.verbosity != last {
		t.Errorf("staged level %d after picking %d", d.verbosity, last)
	}
	if got := d.levels.GetItems()[0].Choices(); !got.Items[last].Checked {
		t.Error("the dialog's VERBOSE row doesn't show the pick")
	}
	if d.flags.VerboseLevel() == last {
		t.Error("the pick changed the live level; want it staged")
	}
}
