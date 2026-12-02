package screens

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/tui"
)

// TestEditorDialogsExitAsks checks Add Variable's and Set Value's Exit ask
// before quitting: the editor's question when it passes one, else the
// standard one; never a bare quit.
func TestEditorDialogsExitAsks(t *testing.T) {
	type editorExitMsg struct{}
	editorExit := func() tea.Cmd { return func() tea.Msg { return editorExitMsg{} } }

	addVar := testAddVarDialog(true)
	setValue := newSetValueDialog("QBIT__TAG", "Qbit", "", "/tmp/.env", "'latest'", nil, "", "", "", nil, nil)
	for _, d := range []struct {
		name    string
		exit    func() tea.Cmd
		setExit func(func() tea.Cmd)
	}{
		{"Add Variable", addVar.confirmExit, func(f func() tea.Cmd) { addVar.exitAction = f }},
		{"Set Value", setValue.confirmExit, func(f func() tea.Cmd) { setValue.exitAction = f }},
	} {
		if _, ok := d.exit()().(tui.ConfirmQuitMsg); !ok {
			t.Errorf("%s: Exit without the editor doesn't ask the standard question", d.name)
		}
		d.setExit(editorExit)
		if _, ok := d.exit()().(editorExitMsg); !ok {
			t.Errorf("%s: Exit doesn't ask the editor's question", d.name)
		}
	}

	// The Exit spinner stops when its prompt closes (AppModel calls
	// ClearProcessingState on the dialog it uncovers).
	addVar.buttons.SetProcessing("Exit", addVar.confirmExit())
	setValue.buttons.SetProcessing("Exit", setValue.confirmExit())
	addVar.ClearProcessingState()
	setValue.ClearProcessingState()
	if addVar.buttons.IsProcessing() || setValue.buttons.IsProcessing() {
		t.Error("ClearProcessingState left an Exit spinner running")
	}
}
