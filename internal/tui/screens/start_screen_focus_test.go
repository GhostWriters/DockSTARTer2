package screens

import (
	"context"
	"testing"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/tui"
)

// TestStartScreenEditorFocused checks the editor DS2 starts on takes keys
// without a mouse event first.
func TestStartScreenEditorFocused(t *testing.T) {
	screen := NewEnvEditorGlobal(nil, false, "local")
	tui.NewAppModel(context.Background(), config.AppConfig{}, "", "local", "", nil, screen)
	if !screen.focused {
		t.Error("start screen not focused")
	}
	if !screen.tabs[0].editor.Focused() {
		t.Error("start screen's editor not focused")
	}
}
