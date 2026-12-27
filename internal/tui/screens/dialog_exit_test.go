package screens

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// TestEditorDialogsExit checks Exit in Add Variable and Set Value asks before it exits,
// and stops spinning when that's answered.
func TestEditorDialogsExit(t *testing.T) {
	addVar := testAddVarDialog(true)
	setValue := newSetValueDialog("QBIT__TAG", "Qbit", "", "/tmp/.env", "'latest'", nil, "", "", "", nil, nil)
	setValue.SetSize(100, 40)
	for _, d := range []struct {
		dialog interface {
			tea.Model
			ClearProcessingState()
		}
		id      string
		buttons *displayengine.ButtonRow
	}{
		{addVar, "addvar_dialog.Exit", addVar.buttons},
		{setValue, "setvalue_dialog.Exit", setValue.buttons},
	} {
		only[tui.ConfirmQuitMsg](t, send(t, d.dialog, displayengine.LayerHitMsg{ID: d.id, Button: tea.MouseLeft}))
		if !d.buttons.IsProcessingID("Exit") {
			t.Errorf("%s doesn't spin while the question is up", d.id)
		}
		d.dialog.ClearProcessingState()
		if d.buttons.IsProcessing() {
			t.Errorf("%s still spins after it", d.id)
		}
	}
}
