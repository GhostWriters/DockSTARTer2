package classic

import (
	"testing"

	"charm.land/bubbles/v2/textinput"

	"DockSTARTer2/internal/tui/components/sinput"
)

// TestInputMenuHelp checks an input menu's Help item opens the input's own
// help, the help F1 shows over it.
func TestInputMenuHelp(t *testing.T) {
	help := &HelpContext{ItemTitle: "Command"}
	items := buildInputContextMenuItems(sinput.New(textinput.New()), "Command", help)
	last := items[len(items)-1]
	if last.Label != "Help" || last.Action == nil {
		t.Fatalf("last item %q; want Help", last.Label)
	}
	got, ok := last.Action().(TriggerHelpMsg)
	if !ok || got.CapturedContext != help {
		t.Errorf("Help sends %#v; want TriggerHelpMsg with the input's help", last.Action())
	}
}
