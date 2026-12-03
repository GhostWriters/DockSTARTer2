package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
)

// TestPromptSavedLabel checks a prompt given a saved value shows it on the
// box's border, between the changed markers only while the text differs.
func TestPromptSavedLabel(t *testing.T) {
	m := newPromptDialogModel("Spinner Speed", "Enter frame speed", false, func(string, bool) tea.Msg { return nil },
		console.PromptValue{Initial: "120", Saved: "120"})
	m.SetSize(80, 30)
	l, r := displayengine.ChangedIndicatorChars(displayengine.GetActiveContext().LineCharacters)
	if got := ansi.Strip(m.savedLabel()); got != " Saved: 120 " {
		t.Errorf("label %q unchanged; want it between spaces", got)
	}
	if !strings.Contains(ansi.Strip(m.ViewString()), "Saved: 120") {
		t.Error("the saved value isn't drawn")
	}
	(*m.input).SetValue("200")
	if got := ansi.Strip(m.savedLabel()); got != l+"Saved: 120"+r {
		t.Errorf("label %q changed; want it between the markers", got)
	}
	if m.outer.ButtonDisabled(displayengine.IDResetButton) {
		t.Error("Reset disabled with a value other than the saved one")
	}
	m.Update(promptResetMsg{})
	if got := (*m.input).Value(); got != "120" || !m.outer.ButtonDisabled(displayengine.IDResetButton) {
		t.Errorf("value %q after Reset; want the saved 120, with Reset disabled", got)
	}
	if !m.outer.ButtonDisabled("btn-select") {
		t.Error("OK enabled with the value it opened with")
	}
	(*m.input).SetValue("200")
	if m.outer.ButtonDisabled("btn-select") {
		t.Error("OK disabled with a new value")
	}
	none := newPromptDialogModel("Name", "Enter a name", false, func(string, bool) tea.Msg { return nil }, console.PromptValue{Initial: "x"})
	if none.savedLabel() != "" {
		t.Error("a prompt without a saved value shows a label")
	}
	empty := newPromptDialogModel("Password", "Enter it", true, func(string, bool) tea.Msg { return nil }, console.PromptValue{})
	if empty.outer.ButtonDisabled("btn-select") {
		t.Error("OK disabled on a prompt that opened empty")
	}
}
