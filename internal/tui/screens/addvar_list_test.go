package screens

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/displayengine"
)

// testStock is testAddVarDialog's stock variables and their defaults.
var testStock = [][2]string{{"QBIT__CONTAINER_NAME", "'qbit'"}, {"QBIT__RESTART", "'unless-stopped'"}, {"QBIT__TAG", "'latest'"}}

// testAddVarDialog returns an Add Variable dialog 100x40 with two templates
// and, when withStock, the three testStock variables (an All row first).
func testAddVarDialog(withStock bool) *addVarDialogModel {
	tpls := []struct{ prefix, label, tag, help string }{
		{"QBIT__", "QBIT__", "Generic", ""},
		{"QBIT__PORT_", "QBIT__PORT_", "Port", ""},
	}
	var items []addVarItem
	var all []string
	if withStock {
		for _, s := range testStock {
			items = append(items, addVarItem{kind: addVarKindStock, name: s[0], label: s[0], subLabel: s[1]})
			all = append(all, s[0])
		}
	}
	m := newAddVarDialog("QBIT", "Qbit", "A test app", tpls, items, all)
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

// stockIndex returns the stock list index of the variable named name.
func stockIndex(t *testing.T, m *addVarDialogModel, name string) int {
	t.Helper()
	for i, it := range m.stock.items {
		if it.name == name {
			return i
		}
	}
	t.Fatalf("no stock row %s", name)
	return -1
}

func TestAddVarStockValueBesideName(t *testing.T) {
	m := testAddVarDialog(true)
	rows := viewRows(m)
	for _, s := range testStock {
		i := rowWith(rows, s[0])
		if i < 0 {
			t.Fatalf("%s not drawn", s[0])
		}
		if !strings.Contains(rows[i], s[1]) {
			t.Errorf("%s row %q lacks its value %s", s[0], rows[i], s[1])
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
	m := newAddVarDialog("QBIT", "Qbit", "A test app", nil, []addVarItem{
		{kind: addVarKindStock, name: "QBIT__HOSTNAME", label: "QBIT__HOSTNAME", subLabel: "'qbit'", note: "(deleted, was 'Old')"},
	}, []string{"QBIT__HOSTNAME"})
	m.SetSize(100, 40)
	rows := viewRows(m)
	i := rowWith(rows, "QBIT__HOSTNAME")
	if i < 0 || !strings.Contains(rows[i], "'qbit'  (deleted, was 'Old')") {
		t.Errorf("row %q lacks the value and its note", rows[max(i, 0)])
	}
}

func TestAddVarAllRowAndManagementBox(t *testing.T) {
	// HOSTNAME is in the app's template; TAG isn't.
	host := addVarItem{kind: addVarKindStock, name: "QBIT__HOSTNAME", label: "QBIT__HOSTNAME", subLabel: "'qbit'", note: "(deleted)", inTemplate: true}
	tag := addVarItem{kind: addVarKindStock, name: "QBIT__TAG", label: "QBIT__TAG", subLabel: "'latest'"}
	enabled := addVarItem{kind: addVarKindStock, name: "QBIT__ENABLED", label: "QBIT__ENABLED", subLabel: "'true'", note: "(makes DS2 manage this app)"}

	m := newAddVarDialog("QBIT", "Qbit", "", nil, []addVarItem{host, tag, enabled}, []string{"QBIT__HOSTNAME", "QBIT__TAG"})
	m.SetSize(120, 40)
	// ENABLED is in the Management box, not the stock list.
	if len(m.manage.items) != 1 || m.manage.items[0].name != "QBIT__ENABLED" {
		t.Fatalf("Management items %+v; want ENABLED", m.manage.items)
	}
	all := &m.stock.items[0]
	if all.kind != addVarKindAll || all.label != "All (0 of 2)" || all.checked || all.some {
		t.Fatalf("first stock row %+v; want an unchecked All (0 of 2)", *all)
	}
	m.toggle(&m.stock, 0)
	if vars, _ := m.checkedVars(); strings.Join(vars, ",") != "QBIT__HOSTNAME,QBIT__TAG" {
		t.Errorf("All checked %v; want HOSTNAME and TAG", vars)
	}
	if !all.checked || all.some || all.label != "All (2 of 2)" {
		t.Errorf("All row %+v; want checked, All (2 of 2)", *all)
	}
	m.toggle(&m.stock, stockIndex(t, m, "QBIT__TAG"))
	if all.checked || !all.some || all.label != "All (1 of 2)" {
		t.Errorf("All row %+v; want some checked, All (1 of 2)", *all)
	}
	if rows := viewRows(m); rowWith(rows, "[-] All (1 of 2)") < 0 && rowWith(rows, " - All (1 of 2)") < 0 {
		t.Error("the All row doesn't show the some-checked mark")
	}
	m.toggle(&m.stock, 0) // checks the rest again
	m.toggle(&m.stock, 0) // and unchecks them all
	if m.checkedCount() != 0 {
		t.Errorf("%d checked after unchecking All", m.checkedCount())
	}

	// Checking ENABLED also checks the stock variables the template has
	// (HOSTNAME, not TAG), and disables the name box; unchecking it leaves
	// them checked.
	m.toggle(&m.manage, 0)
	if vars, _ := m.checkedVars(); strings.Join(vars, ",") != "QBIT__ENABLED,QBIT__HOSTNAME" {
		t.Errorf("checking ENABLED checked %v; want ENABLED and HOSTNAME", vars)
	}
	if got := m.createLabel(); got != "Add 2 Variables" || !m.templates.disabled {
		t.Errorf("after checking ENABLED: label %q, templates disabled %v", got, m.templates.disabled)
	}
	rows := viewRows(m)
	if man, stk := rowWith(rows, "Management"), rowWith(rows, "Stock Variables"); man < 0 || man > stk {
		t.Errorf("Management at row %d, Stock Variables at %d; want Management above", man, stk)
	}
	m.toggle(&m.manage, 0)
	if vars, _ := m.checkedVars(); strings.Join(vars, ",") != "QBIT__HOSTNAME" {
		t.Errorf("unchecking ENABLED left %v; want HOSTNAME still checked", vars)
	}
	m.toggle(&m.stock, stockIndex(t, m, "QBIT__HOSTNAME"))

	// Down from the Management box steps into the stock list, and Up steps
	// back.
	m.focus, m.manage.cursor = addVarFocusManage, 0
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.focus != addVarFocusStock || m.stock.cursor != 0 {
		t.Fatalf("Down from Management: focus %d cursor %d; want the first stock row", m.focus, m.stock.cursor)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.focus != addVarFocusManage {
		t.Errorf("Up from the first stock row went to %d; want Management", m.focus)
	}

	// No All row for a single variable it would check, and no Management
	// box without ENABLED.
	m = newAddVarDialog("QBIT", "Qbit", "", nil, []addVarItem{tag}, []string{"QBIT__TAG"})
	if len(m.stock.items) != 1 || m.stock.items[0].kind != addVarKindStock || len(m.manage.items) != 0 {
		t.Errorf("stock %+v, Management %+v; want TAG alone, no Management", m.stock.items, m.manage.items)
	}
	m.SetSize(100, 30)
	if rowWith(viewRows(m), "Management") >= 0 {
		t.Error("an empty Management box is drawn")
	}
}

func TestAddVarCheckingDisablesNameAndTemplates(t *testing.T) {
	m := testAddVarDialog(true)
	rows := viewRows(m)
	m.GetHitRegions(0, 0)
	m.Update(displayengine.LayerHitMsg{ID: m.stock.id, Button: tea.MouseLeft, X: 10, Y: rowWith(rows, "QBIT__RESTART")})

	if vars, defaults := m.checkedVars(); strings.Join(vars, ",") != "QBIT__RESTART" || defaults["QBIT__RESTART"] != "'unless-stopped'" {
		t.Fatalf("checked %v %v; want RESTART with its default", vars, defaults)
	}
	if got := m.input.Value(); got != "QBIT__" {
		t.Errorf("checking changed the name to %q", got)
	}
	if !m.templates.disabled || m.focus != addVarFocusStock {
		t.Errorf("templates disabled %v, focus %d; want disabled, the stock box", m.templates.disabled, m.focus)
	}
	if rows = viewRows(m); rowWith(rows, "uncheck the stock variables") < 0 || rowWith(rows, "Add 1 Variable") < 0 {
		t.Error("the name box's note or the Add 1 Variable button isn't drawn")
	}

	// Tab, Up and clicks pass over the name box and templates.
	for _, dir := range []int{+1, -1} {
		m.focus = addVarFocusStock
		m.cycleFocus(dir)
		if m.focus == addVarFocusInput || m.focus == addVarFocusTemplates {
			t.Errorf("Tab %+d went to %d", dir, m.focus)
		}
	}
	m.focus, m.stock.cursor = addVarFocusStock, 0
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.focus != addVarFocusStock {
		t.Errorf("Up from the first stock row went to %d", m.focus)
	}
	m.Update(displayengine.LayerHitMsg{ID: addVarInputID + ".sinput", Button: tea.MouseLeft, X: 10, Y: 1})
	if m.focus != addVarFocusStock {
		t.Errorf("a click on the disabled name box moved the focus to %d", m.focus)
	}

	// Create adds the checked variables.
	cmd := m.submit()
	if cmd == nil {
		t.Fatal("submit returned no command")
	}
	msg, _ := cmd().(displayengine.CloseDialogMsg)
	if res, ok := msg.Result.(envAddStockVarsMsg); !ok || strings.Join(res.vars, ",") != "QBIT__RESTART" {
		t.Errorf("submit result %+v; want RESTART added", msg.Result)
	}

	// Unchecking brings the name box and templates back.
	m.toggle(&m.stock, stockIndex(t, m, "QBIT__RESTART"))
	if m.templates.disabled || m.createLabel() != "Create" || rowWith(viewRows(m), "uncheck the stock variables") >= 0 {
		t.Error("unchecking the last variable didn't bring the name box and templates back")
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
	l := addVarList{items: []addVarItem{{kind: addVarKindTemplate, tag: "N", label: "aaaa bbbb cccc dddd eeee ffff"}}}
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
	l.setWidth(34) // value column 34-3-4-20-2 = 5 (after the checkbox), under MinDescBesideWidth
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
	// Tab passes over the empty box (with a name typed, so Create is on).
	m.input.SetValue("QBIT__FOO")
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

func TestAddVarTemplateClickFillsTheName(t *testing.T) {
	m := testAddVarDialog(true)
	rows := viewRows(m)
	m.GetHitRegions(0, 0)
	m.Update(displayengine.LayerHitMsg{ID: m.templates.id, Button: tea.MouseLeft, X: 10, Y: rowWith(rows, "QBIT__PORT_")})
	if got := m.input.Value(); got != "QBIT__PORT_" {
		t.Errorf("click on the Port template set the name to %q", got)
	}
	if m.focus != addVarFocusInput {
		t.Errorf("focus %d after picking; want the name box", m.focus)
	}
}

// TestDialogHeadingWraps checks a long description in a dialog's heading wraps in its
// column, with nothing to the left of it.
func TestDialogHeadingWraps(t *testing.T) {
	desc := strings.TrimSpace(strings.Repeat("word ", 60))
	for width := 60; width < 72; width++ {
		add := newAddVarDialog("QBIT", "Qbit", desc, nil, nil, nil)
		set := newSetValueDialog("QBIT__TAG", "Qbit", desc, "", "'latest'", nil, "", "", "", nil, nil)
		add.SetSize(width, 40)
		set.SetSize(width, 40)
		for name, view := range map[string]string{"Add Variable": add.ViewString(), "Set Value": set.ViewString()} {
			for _, row := range strings.Split(ansi.Strip(view), "\n") {
				if i := strings.Index(row, "word"); i >= 0 && ansi.StringWidth(row[:i]) < menuLabelW {
					t.Errorf("%s, %d wide: %q isn't in the description's column", name, width, row)
				}
			}
		}
	}
}
