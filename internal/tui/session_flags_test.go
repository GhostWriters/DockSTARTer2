package tui

import (
	"context"
	"strings"
	"testing"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
)

// TestSessionFlagsAreOwn checks Done in one session's flags dialog changes
// that session's flags and status bar only, and a task box it shows runs
// with them, its command line filled in from them.
func TestSessionFlagsAreOwn(t *testing.T) {
	// The status bar's update, as DS2 installs it on start.
	displayengine.SetHeaderUpdateHook(headerUpdate)
	a, _ := iconModel(t)
	b := NewAppModel(context.Background(), config.AppConfig{}, "", "ssh", "", nil, &fakeScreen{id: "editor"})

	pumpAll(t, a, ShowGlobalFlagsMsg{})
	d, ok := a.dialog.(*FlagsToggleDialog)
	if !ok {
		t.Fatalf("dialog %T; want the flags dialog", a.dialog)
	}
	items := d.list.GetItems()
	for i, it := range items {
		if it.Tag == "FORCE" {
			it.Selected, it.Checked = true, true
			d.list.SetItem(i, it)
		}
	}
	pumpAll(t, a, TriggerApplyFlagsMsg{})
	if !a.flags.Force() || b.flags.Force() || console.GlobalForce {
		t.Fatalf("FORCE: this session %v, another %v, the process %v; want this session only",
			a.flags.Force(), b.flags.Force(), console.GlobalForce)
	}
	if !strings.Contains(a.backdrop.Header.ViewString(), "FORCE") || strings.Contains(b.backdrop.Header.ViewString(), "FORCE") {
		t.Error("FORCE isn't shown in this session's status bar only")
	}

	box := NewProgramBoxModel("Task", "", CmdLine("--prune"))
	pumpAll(t, a, displayengine.ShowDialogMsg{Dialog: box})
	if !console.ForceFor(box.ctx) {
		t.Error("the task box doesn't run with its session's flags")
	}
	if !strings.Contains(box.command, "--force --prune") {
		t.Errorf("command line %q; want the session's --force", box.command)
	}
}
