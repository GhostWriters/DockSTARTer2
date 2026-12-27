package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
)

// TestPromptSavedLabel checks a prompt given a saved value shows it on the
// box's border, between the changed markers only while the text differs.
func TestPromptSavedLabel(t *testing.T) {
	m := newPromptDialog("Spinner Speed", "Enter frame speed", false, console.PromptValue{Initial: "120", Saved: "120"})
	m.SetSize(80, 30)
	l, r := displayengine.ChangedIndicatorChars(displayengine.GetActiveContext().LineCharacters)
	if got := ansi.Strip(m.savedLabel()); got != " Saved: 120 " {
		t.Errorf("label %q unchanged; want it between spaces", got)
	}
	if !strings.Contains(ansi.Strip(m.ViewString()), "Saved: 120") {
		t.Error("the saved value isn't drawn")
	}
	m.input.SetValue("200")
	if got := ansi.Strip(m.savedLabel()); got != l+"Saved: 120"+r {
		t.Errorf("label %q changed; want it between the markers", got)
	}
	if m.ButtonDisabled(displayengine.IDResetButton) {
		t.Error("Reset disabled with a value other than the saved one")
	}
	m.reset()
	if got := m.input.Value(); got != "120" || !m.ButtonDisabled(displayengine.IDResetButton) {
		t.Errorf("value %q after Reset; want the saved 120, with Reset disabled", got)
	}
	if !m.ButtonDisabled("btn-select") {
		t.Error("OK enabled with the value it opened with")
	}
	m.input.SetValue("200")
	if m.ButtonDisabled("btn-select") {
		t.Error("OK disabled with a new value")
	}
	none := newPromptDialog("Name", "Enter a name", false, console.PromptValue{Initial: "x"})
	if none.savedLabel() != "" {
		t.Error("a prompt without a saved value shows a label")
	}
	empty := newPromptDialog("Password", "Enter it", true, console.PromptValue{})
	if empty.ButtonDisabled("btn-select") {
		t.Error("OK disabled on a prompt that opened empty")
	}
}
