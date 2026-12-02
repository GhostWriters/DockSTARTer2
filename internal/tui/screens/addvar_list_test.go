package screens

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/displayengine"
)

// testAddVarDialog returns an Add Variable dialog 100x40 with two templates
// and, when withStock, three stock variables.
func testAddVarDialog(withStock bool) *addVarDialogModel {
	tpls := []struct{ prefix, label, tag, help string }{
		{"QBIT__", "QBIT__", "Generic", ""},
		{"QBIT__PORT_", "QBIT__PORT_", "Port", ""},
	}
	var items []addVarItem
	var all []string
	defs := map[string]string{}
	if withStock {
		for _, s := range [][2]string{{"QBIT__CONTAINER_NAME", "'qbit'"}, {"QBIT__RESTART", "'unless-stopped'"}, {"QBIT__TAG", "'latest'"}} {
			items = append(items, addVarItem{kind: addVarKindStock, name: s[0], label: s[0], subLabel: s[1]})
			all = append(all, s[0])
			defs[s[0]] = s[1]
		}
	}
	m := newAddVarDialog("Qbit", "A test app", tpls, items, all, defs)
	m.SetSize(100, 40)
	m.SetFocused(true)
	return m
}

// viewRows returns the dialog's rows without styling.
func viewRows(m *addVarDialogModel) []string {
	return strings.Split(ansi.Strip(m.ViewString()), "\n")
}

// rowWith returns the index of the first row containing s, or -1.
func rowWith(rows []string, s string) int {
	for i, r := range rows {
		if strings.Contains(r, s) {
			return i
		}
	}
	return -1
}

func TestAddVarStockValueBesideName(t *testing.T) {
	m := testAddVarDialog(true)
	rows := viewRows(m)
	for _, name := range []string{"QBIT__CONTAINER_NAME", "QBIT__RESTART", "QBIT__TAG"} {
		i := rowWith(rows, name)
		if i < 0 {
			t.Fatalf("%s not drawn", name)
		}
		if !strings.Contains(rows[i], m.addAllDefaults[name]) {
			t.Errorf("%s row %q lacks its value %s", name, rows[i], m.addAllDefaults[name])
		}
	}
	// The values line up after the widest name.
	a := strings.Index(rows[rowWith(rows, "QBIT__TAG")], "'latest'")
	b := strings.Index(rows[rowWith(rows, "QBIT__RESTART")], "'unless-stopped'")
	if a != b {
		t.Errorf("value columns differ: %d and %d", a, b)
	}
}

func TestAddVarDeletedNote(t *testing.T) {
	m := newAddVarDialog("Qbit", "A test app", nil, []addVarItem{
		{kind: addVarKindStock, name: "QBIT__HOSTNAME", label: "QBIT__HOSTNAME", subLabel: "'qbit'", note: "(deleted, was 'Old')"},
	}, []string{"QBIT__HOSTNAME"}, map[string]string{"QBIT__HOSTNAME": "'qbit'"})
	m.SetSize(100, 40)
	rows := viewRows(m)
	i := rowWith(rows, "QBIT__HOSTNAME")
	if i < 0 || !strings.Contains(rows[i], "'qbit'  (deleted, was 'Old')") {
		t.Errorf("row %q lacks the value and its note", rows[max(i, 0)])
	}
	// Add All still adds the default, not the note.
	if got := m.addAllDefaults["QBIT__HOSTNAME"]; got != "'qbit'" {
		t.Errorf("Add All default %q", got)
	}
}

func TestAddVarEnabledAddAllRows(t *testing.T) {
	enabled := addVarItem{kind: addVarKindStock, name: "QBIT__ENABLED", label: "QBIT__ENABLED", subLabel: "'true'", note: "(makes DS2 manage this app)"}
	tag := addVarItem{kind: addVarKindStock, name: "QBIT__TAG", label: "QBIT__TAG", subLabel: "'latest'"}

	m := newAddVarDialog("Qbit", "", nil, []addVarItem{tag, enabled}, []string{"QBIT__TAG"}, map[string]string{"QBIT__TAG": "'latest'"})
	// Add All, Add All + ENABLED, then TAG; no ENABLED row of its own.
	if len(m.stock.items) != 3 || m.stock.items[1].kind != addVarKindAddAll || m.stock.items[2].name != "QBIT__TAG" {
		t.Fatalf("stock items %+v; want Add All, Add All + ENABLED, TAG", m.stock.items)
	}
	added := func(idx int) []string {
		cmd := m.selectItem(&m.stock, idx)
		if cmd == nil {
			t.Fatalf("row %d returned no command", idx)
		}
		msg, _ := cmd().(displayengine.CloseDialogMsg)
		res, _ := msg.Result.(envAddAllStockMsg)
		for _, v := range res.vars {
			if _, ok := res.defaults[v]; !ok {
				t.Errorf("no default for %s", v)
			}
		}
		return res.vars
	}
	if got := added(0); strings.Join(got, ",") != "QBIT__TAG" {
		t.Errorf("Add All added %v; want only QBIT__TAG", got)
	}
	if got := added(1); strings.Join(got, ",") != "QBIT__TAG,QBIT__ENABLED" {
		t.Errorf("Add All + ENABLED added %v", got)
	}
	m.SetSize(100, 40)
	if i := rowWith(viewRows(m), "Add All Stock Variables + QBIT__ENABLED"); i < 0 || !strings.Contains(viewRows(m)[i], enabled.note) {
		t.Error("the Add All + ENABLED row lacks its note")
	}

	// The notes start in one column: the Add All row's and a deleted
	// variable's.
	m = newAddVarDialog("Qbit", "", nil, []addVarItem{
		{kind: addVarKindStock, name: "QBIT__HOSTNAME", label: "QBIT__HOSTNAME", subLabel: "'qbit'", note: "(deleted)"},
		tag, enabled,
	}, []string{"QBIT__HOSTNAME", "QBIT__TAG"}, map[string]string{"QBIT__HOSTNAME": "'qbit'", "QBIT__TAG": "'latest'"})
	m.SetSize(120, 40)
	rows := viewRows(m)
	a := strings.Index(rows[rowWith(rows, "+ QBIT__ENABLED")], "(")
	b := strings.Index(rows[rowWith(rows, "QBIT__HOSTNAME")], "(")
	if a < 0 || a != b {
		t.Errorf("notes start at columns %d and %d; want one column", a, b)
	}

	// With only ENABLED missing, there's no Add All row.
	m = newAddVarDialog("Qbit", "", nil, []addVarItem{enabled}, []string{}, map[string]string{})
	if len(m.stock.items) != 1 || m.stock.items[0].kind != addVarKindStock {
		t.Errorf("stock items %+v; want just the ENABLED row", m.stock.items)
	}
}

func TestAddVarCreateReadsGoToForExistingName(t *testing.T) {
	m := testAddVarDialog(true)
	m.exists = func(name string) bool { return name == "QBIT__PORT_8080" }

	m.input.SetValue("QBIT__NEW")
	if got := m.createLabel(); got != "Create" {
		t.Errorf("label %q for a new name; want Create", got)
	}
	m.input.SetValue(" QBIT__PORT_8080 ")
	if got := m.createLabel(); got != "Go To" {
		t.Errorf("label %q for a name in the file; want Go To", got)
	}
	rows := viewRows(m)
	if rowWith(rows, "Go To") < 0 || rowWith(rows, "Create") >= 0 {
		t.Error("the button row doesn't show Go To in place of Create")
	}
	found := false
	for _, r := range m.GetHitRegions(0, 0) {
		if strings.HasSuffix(r.ID, ".Create") {
			found = true
			if r.Help == nil || !strings.Contains(r.Help.ItemText+r.Help.PageText, "go to its line") {
				t.Errorf("Go To button help %+v", r.Help)
			}
		}
	}
	if !found {
		t.Error("no Create/Go To button region")
	}
}

func TestAddVarTwoBoxes(t *testing.T) {
	m := testAddVarDialog(true)
	rows := viewRows(m)
	tpl, stock := rowWith(rows, "Variable Templates"), rowWith(rows, "Stock Variables")
	if tpl < 0 || stock < 0 || stock < tpl {
		t.Fatalf("box titles at rows %d and %d", tpl, stock)
	}
	// The templates box is its two rows high; the stock box fills the rest.
	lay := m.layout()
	if lay.tplH != 4 {
		t.Errorf("templates box %d high; want 4", lay.tplH)
	}
	if got, want := lay.stockTop+lay.stockH, m.height-1-lay.btnH; got != want {
		t.Errorf("stock box ends at row %d; want %d (above the buttons)", got, want)
	}
	if h := lipgloss.Height(m.ViewString()); h != m.height {
		t.Errorf("dialog %d rows high; want %d", h, m.height)
	}
}

func TestAddVarValueWrapsInItsColumn(t *testing.T) {
	l := addVarList{items: []addVarItem{{kind: addVarKindStock, label: "N", subLabel: "aaaa bbbb cccc dddd eeee ffff"}}}
	l.setWidth(22) // value column 22-3-1-2 = 16
	lines, below := l.valueLines(l.items[0])
	if below || len(lines) != 2 {
		t.Fatalf("value lines %q below=%v; want 2 beside", lines, below)
	}
	if l.rowsOf(0) != 2 {
		t.Errorf("rowsOf = %d; want 2", l.rowsOf(0))
	}
}

func TestAddVarValueBelowWhenNarrow(t *testing.T) {
	l := addVarList{items: []addVarItem{{kind: addVarKindStock, label: "QBIT__CONTAINER_NAME", subLabel: "'qbit'"}}}
	l.setWidth(30) // value column 30-3-20-2 = 5, under MinDescBesideWidth
	lines, below := l.valueLines(l.items[0])
	if !below || len(lines) != 1 {
		t.Fatalf("value lines %q below=%v; want 1 below", lines, below)
	}
	if l.rowsOf(0) != 2 {
		t.Errorf("rowsOf = %d; want 2 (name, then value)", l.rowsOf(0))
	}
}

func TestAddVarEmptyStockBox(t *testing.T) {
	m := testAddVarDialog(false)
	if rowWith(viewRows(m), m.stock.empty) < 0 {
		t.Errorf("empty stock box lacks its note %q", m.stock.empty)
	}
	// Tab passes over the empty box.
	m.focus = addVarFocusTemplates
	m.cycleFocus(+1)
	if m.focus != addVarFocusCreate {
		t.Errorf("Tab from the templates went to %d; want Create", m.focus)
	}
	// Down from the last template stays put.
	m.focus = addVarFocusTemplates
	m.templates.cursor = len(m.templates.items) - 1
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.focus != addVarFocusTemplates {
		t.Errorf("Down into an empty stock box moved the focus to %d", m.focus)
	}
}

func TestAddVarArrowsCrossBoxes(t *testing.T) {
	m := testAddVarDialog(true)
	m.focus = addVarFocusTemplates
	m.templates.cursor = len(m.templates.items) - 1
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.focus != addVarFocusStock || m.stock.cursor != 0 {
		t.Fatalf("Down from the last template: focus %d cursor %d; want the stock box's first row", m.focus, m.stock.cursor)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.focus != addVarFocusTemplates || m.templates.cursor != len(m.templates.items)-1 {
		t.Errorf("Up from the first stock row: focus %d cursor %d; want the last template", m.focus, m.templates.cursor)
	}
}

func TestAddVarRowClickPicksItsItem(t *testing.T) {
	m := testAddVarDialog(true)
	rows := viewRows(m)
	m.GetHitRegions(0, 0)
	y := rowWith(rows, "QBIT__RESTART")
	m.Update(displayengine.LayerHitMsg{ID: m.stock.id, Button: tea.MouseLeft, X: 10, Y: y})
	if got := m.input.Value(); got != "QBIT__RESTART" {
		t.Errorf("click on the RESTART row set the name to %q", got)
	}
	if m.focus != addVarFocusInput {
		t.Errorf("focus %d after picking; want the name box", m.focus)
	}
}
