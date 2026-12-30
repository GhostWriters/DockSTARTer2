package screens

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui/components/sinput"
)

// nameDialog returns an Add Variable dialog for app QBIT checking names as
// the editor does for that app's variables in the global .env.
func nameDialog() *addVarDialogModel {
	m := testAddVarDialog(false)
	m.validName = func(name string) bool { return appenv.VarNameIsValid(name, "QBIT") }
	m.focus = addVarFocusInput
	m.input.Focus()
	return m
}

func TestAddVarKeepsThePrefix(t *testing.T) {
	m := nameDialog()
	m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if got := m.input.Value(); got != "QBIT__" {
		t.Errorf("Backspace into the prefix left %q", got)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if got := m.input.Value(); got != "QBIT__x" {
		t.Errorf("typing after Home gave %q; want the text after the prefix", got)
	}
	m.input.SetValue("QBIT__")
	m.input.CursorEnd()
	m.Update(sinput.PasteMsg{Text: "QBIT__FOO"})
	if got := m.input.Value(); got != "QBIT__FOO" {
		t.Errorf("pasting a full name gave %q; want one prefix", got)
	}
}

func TestAddVarNameProblems(t *testing.T) {
	m := nameDialog()
	for _, tt := range []struct{ name, want string }{
		{"QBIT__", ""}, // nothing typed yet
		{"QBIT__FOO", ""},
		{"QBIT__a-b", "not a valid name"},
		{"QBIT__4K__PORT", "would belong to qbit__4k"},
	} {
		m.input.SetValue(tt.name)
		if got := m.nameProblem(); got != tt.want {
			t.Errorf("%s: problem %q; want %q", tt.name, got, tt.want)
		}
		if tt.want != "" && m.submit() != nil {
			t.Errorf("%s: Create went ahead with an invalid name", tt.name)
		}
	}
	m.input.SetValue("QBIT__")
	if m.submit() != nil {
		t.Error("Create went ahead with only the prefix")
	}
	m.input.SetValue("QBIT__a-b")
	if rowWith(viewRows(m), "not a valid name") < 0 {
		t.Error("the reason isn't drawn in the name box's border")
	}
}

func TestAddVarCreateDisabledWhileInvalid(t *testing.T) {
	m := nameDialog()
	m.input.SetValue("QBIT__a-b")
	if !m.createDisabled() {
		t.Fatal("Create isn't disabled for an invalid name")
	}
	// Enter in the name box presses Cancel, drawn as the default; a click
	// on Create does nothing, with no spinner; Tab skips it.
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.buttons.IsProcessingID("Cancel") {
		t.Error("Enter on an invalid name didn't press Cancel")
	}
	m.buttons.Clear()
	m.GetHitRegions(0, 0)
	m.Update(displayengine.LayerHitMsg{ID: "addvar_dialog.Create", Button: tea.MouseLeft})
	if m.buttons.IsProcessing() {
		t.Error("a click on the disabled Create started its spinner")
	}
	m.focus = addVarFocusStock
	m.cycleFocus(+1)
	if m.focus == addVarFocusCreate {
		t.Error("Tab landed on the disabled Create")
	}
	m.input.SetValue("QBIT__FOO")
	if m.createDisabled() {
		t.Error("Create stays disabled for a valid name")
	}
}

// TestAddVarReset checks Reset: disabled with nothing entered, and clearing
// the name to the prefix and every check; and the drawn default.
func TestAddVarReset(t *testing.T) {
	m := newAddVarDialog("QBIT", "qBit+", "", nil, []addVarItem{
		{kind: addVarKindStock, name: "QBIT__TAG", label: "QBIT__TAG"},
	}, []string{"QBIT__TAG"})
	cancelDrawn := func() bool { return m.buttonSpecs()[2].Active }
	if m.pressReset() != nil {
		t.Error("Reset pressed with nothing entered")
	}
	if !cancelDrawn() {
		t.Error("Cancel isn't drawn as the default with nothing to create")
	}
	m.input.SetValue("QBIT__FOO")
	if cancelDrawn() || !m.buttonSpecs()[0].Active {
		t.Error("Create isn't drawn as the default with a name to create")
	}
	m.toggle(&m.stock, 0)
	m.Update(resetAddVarMsg{})
	if m.input.Value() != "QBIT__" || m.checkedCount() != 0 || m.hasEntries() {
		t.Errorf("after Reset: name %q, %d checked; want the prefix and none", m.input.Value(), m.checkedCount())
	}
	if m.focus != addVarFocusStock {
		t.Errorf("after a reset not from the button: focus %d; want it left on the stock list", m.focus)
	}
	m.input.SetValue("QBIT__FOO")
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m.focus = addVarFocusReset
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(resetAddVarMsg{})
	if m.focus != addVarFocusInput {
		t.Errorf("after the Reset button: focus %d; want the name box", m.focus)
	}
}
