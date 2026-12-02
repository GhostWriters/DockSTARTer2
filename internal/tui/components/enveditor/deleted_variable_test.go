package enveditor

import "testing"

// TestGotoVariable checks GotoVariable lands on a variable's value, skips a
// line staged for deletion, and reports a name that isn't there.
func TestGotoVariable(t *testing.T) {
	m := New()
	m.ParseEnv("APP__HOSTNAME='Old'\nAPP__TAG='latest'\n", func(string) string { return "" }, nil)

	if !m.GotoVariable("APP__TAG") {
		t.Fatal("GotoVariable(APP__TAG) = false")
	}
	if got := m.rowVarName(m.row); got != "APP__TAG" || m.col != len("APP__TAG=") {
		t.Errorf("cursor on %q col %d; want APP__TAG col %d", got, m.col, len("APP__TAG="))
	}
	m.DeleteVariableByName("APP__HOSTNAME")
	if m.GotoVariable("APP__HOSTNAME") {
		t.Error("GotoVariable went to a line staged for deletion")
	}
	if m.GotoVariable("APP__MISSING") {
		t.Error("GotoVariable found a missing name")
	}
}

// TestDeletedVariableQueries checks HasKeptVariable and DeletedVariableValue
// before and after a variable is staged for deletion, and after it's
// restored.
func TestDeletedVariableQueries(t *testing.T) {
	m := New()
	m.ParseEnv("APP__HOSTNAME='Old'\nAPP__TAG='latest'\n", func(string) string { return "" }, nil)

	if !m.HasKeptVariable("APP__HOSTNAME") {
		t.Fatal("HOSTNAME not kept before deleting")
	}
	if _, ok := m.DeletedVariableValue("APP__HOSTNAME"); ok {
		t.Fatal("HOSTNAME reported deleted before deleting")
	}

	if !m.DeleteVariableByName("APP__HOSTNAME") {
		t.Fatal("DeleteVariableByName failed")
	}
	if m.HasKeptVariable("APP__HOSTNAME") {
		t.Error("HOSTNAME kept after deleting")
	}
	if !m.HasVariable("APP__HOSTNAME") {
		t.Error("HasVariable lost the struck line")
	}
	if v, ok := m.DeletedVariableValue("APP__HOSTNAME"); !ok || v != "'Old'" {
		t.Errorf("DeletedVariableValue = %q, %v; want 'Old', true", v, ok)
	}
	if !m.HasKeptVariable("APP__TAG") {
		t.Error("TAG not kept")
	}

	if !m.UndeleteVariableByName("APP__HOSTNAME") {
		t.Fatal("UndeleteVariableByName failed")
	}
	if !m.HasKeptVariable("APP__HOSTNAME") {
		t.Error("HOSTNAME not kept after restoring")
	}
	// Restoring with a new value (Add Variable's restore) changes the one
	// line rather than adding a second.
	m.SetVariableValue("APP__HOSTNAME", "'app'")
	n := 0
	for row := range m.value {
		if m.rowVarName(row) == "APP__HOSTNAME" {
			n++
		}
	}
	if n != 1 || m.GetVariableValue("APP__HOSTNAME") != "'app'" {
		t.Errorf("%d HOSTNAME lines, value %q; want 1 line, 'app'", n, m.GetVariableValue("APP__HOSTNAME"))
	}
}
