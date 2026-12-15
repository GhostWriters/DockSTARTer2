package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestItemLabel checks a row's label names its context menu and help in
// place of the tag and help prefix, and without one they stay.
func TestItemLabel(t *testing.T) {
	m := NewMenuModel("label", "Label", "", []MenuItem{{Tag: "Adminer", Selectable: true}})
	m.SetHelpItemPrefix("App")
	label := ""
	m.SetItemLabelFunc(func(MenuItem) string { return label })
	for _, tt := range []struct{ label, want string }{{"", "App: Adminer"}, {"Add/Remove Adminer", "Add/Remove Adminer"}} {
		label = tt.label
		if got := m.helpContextForIdx(0).ItemTitle; got != tt.want {
			t.Errorf("label %q: help titled %q; want %q", tt.label, got, tt.want)
		}
		menu, ok := m.ShowContextMenu(0, 0, 0)().(ShowDialogMsg).Dialog.(*ContextMenuModel)
		if !ok {
			t.Fatalf("label %q: no context menu", tt.label)
		}
		head := "Adminer"
		if tt.label != "" {
			head = tt.label
		}
		if view := ansi.Strip(menu.ViewString()); !strings.Contains(view, head) {
			t.Errorf("label %q: menu not titled %q:\n%s", tt.label, head, view)
		}
	}
}
