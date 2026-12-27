package enveditor

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

const testEnv = `###
### Plex
###
PLEX__ENABLED='true'
PLEX__PORT_32400='32400'

###
### Plex (User Defined Variables)
###
PLEX__ONE='1'
PLEX__TWO='2'
PLEX__THREE='3'`

// editing returns a focused editor with testEnv in it.
func editing(t *testing.T) *Model {
	t.Helper()
	m := New()
	m.ShowLineNumbers = true
	m.ValidationType = "_GLOBAL_"
	m.ValidateFunc = func(name, _ string) bool { return name != "" }
	m.SetWidth(60)
	m.SetHeight(20)
	m.Focus()
	m.ParseEnv(testEnv, func(string) string { return "" }, nil)
	return &m
}

func send(m *Model, msgs ...tea.Msg) {
	for _, msg := range msgs {
		*m, _ = m.Update(msg)
	}
}

func alt(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModAlt} }

func typed(text string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: []rune(text)[0], Text: text}
}

func names(m *Model) string {
	var found []string
	for row, meta := range m.lineMeta {
		if meta.IsVariable {
			found = append(found, strings.TrimPrefix(m.rowVarName(row), "PLEX__"))
		}
	}
	return strings.Join(found, " ")
}

func TestEnterOnlyMovesDown(t *testing.T) {
	m := editing(t)
	m.GotoVariable("PLEX__ENABLED")
	send(m, typed("x"))
	m.Undo()
	row := m.row
	send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.row != row+1 || !m.Redo() {
		t.Errorf("row %d after %d, and there's nothing to redo", m.row, row)
	}
}

func TestEnterAddsLinesPastTheHundredth(t *testing.T) {
	m := editing(t)
	m.MoveToEnd()
	for range 150 {
		send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	}
	if n := len(m.value); n < 150 || len(m.lineMeta) != n {
		t.Errorf("%d lines and %d metas", n, len(m.lineMeta))
	}
}

func TestDragMovesALine(t *testing.T) {
	m := editing(t)
	m.GotoVariable("PLEX__ONE")
	top := m.row
	send(m, tea.MouseClickMsg{X: 1, Y: top, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 1, Y: top + 2}, tea.MouseReleaseMsg{})
	if got := names(m); got != "ENABLED PORT_32400 TWO THREE ONE" || !m.HasMovedLines() {
		t.Errorf("the lines are %q, moved %v", got, m.HasMovedLines())
	}
	send(m, tea.MouseClickMsg{X: 1, Y: top + 2, Button: tea.MouseLeft}, tea.MouseMotionMsg{X: 1, Y: 1}, tea.MouseReleaseMsg{})
	if got := names(m); got != "ENABLED PORT_32400 ONE TWO THREE" || m.HasMovedLines() {
		t.Errorf("moved back, the lines are %q, moved %v", got, m.HasMovedLines())
	}
	m.Undo()
	if got := names(m); got != "ENABLED PORT_32400 TWO THREE ONE" {
		t.Errorf("one undo of a drag gives %q", got)
	}
}

func TestMovingALineCanBeUndone(t *testing.T) {
	m := editing(t)
	m.GotoVariable("PLEX__TWO")
	m.MoveVariableUp()
	m.MoveVariableUp() // the blank lines and headings above don't move
	if got := names(m); got != "ENABLED PORT_32400 TWO ONE THREE" {
		t.Errorf("the lines are %q", got)
	}
	m.Undo()
	if got := names(m); got != "ENABLED PORT_32400 ONE TWO THREE" || m.HasMovedLines() {
		t.Errorf("after an undo the lines are %q, moved %v", got, m.HasMovedLines())
	}
}

func TestALockedNameStaysWhole(t *testing.T) {
	m := editing(t)
	m.GotoVariable("PLEX__ENABLED")
	row := m.row
	for _, act := range []tea.Msg{alt('x'), typed("y"), tea.KeyPressMsg{Code: tea.KeyDelete}} {
		m.selectFrom(Position{Row: row}, Position{Row: row, Col: len(m.value[row])})
		send(m, act)
		if line := string(m.value[row]); !strings.HasPrefix(line, "PLEX__ENABLED=") || strings.Contains(line, "true") {
			t.Errorf("after %v the line is %q", act, line)
		}
		m.Undo()
	}
}

func TestDeletingToTheEndDoesNotJoinLines(t *testing.T) {
	m := editing(t)
	m.GotoVariable("PLEX__ENABLED")
	lines := len(m.value)
	m.CursorEnd()
	send(m, alt('k'))
	if len(m.value) != lines || string(m.value[m.row]) != "PLEX__ENABLED='true'" {
		t.Errorf("%d of %d lines, this one %q", len(m.value), lines, string(m.value[m.row]))
	}
}

func TestAKeyWithoutTextKeepsTheSelection(t *testing.T) {
	m := editing(t)
	m.GotoVariable("PLEX__ONE")
	m.selectFrom(Position{Row: m.row, Col: m.col}, Position{Row: m.row, Col: len(m.value[m.row])})
	send(m, tea.KeyPressMsg{Code: tea.KeyF7})
	if got := m.SelectedText(); got != "'1'" {
		t.Errorf("selected is %q", got)
	}
}

func TestUndoDropsTheSelection(t *testing.T) {
	m := editing(t)
	m.MoveToEnd()
	for range 5 {
		send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	}
	m.SelectAll()
	for m.Undo() {
		_ = m.SelectedText()
	}
	m.SelectAll()
	m.ParseEnv("A=1", nil, nil)
	if text := m.SelectedText(); text != "" {
		t.Errorf("still selected: %q", text)
	}
}

func TestSplitLine(t *testing.T) {
	m := editing(t)
	m.GotoVariable("PLEX__ONE")
	row := m.row
	m.col = len("PLEX__ONE='1'")
	send(m, alt('j'), typed("A"))
	if string(m.value[row]) != "PLEX__ONE='1'" || string(m.value[row+1]) != "A" {
		t.Fatalf("lines %q, %q", string(m.value[row]), string(m.value[row+1]))
	}
	upper, lower := m.lineMeta[row], m.lineMeta[row+1]
	if !upper.IsVariable || upper.InitialLine != "PLEX__ONE='1'" || lower.IsVariable || !lower.IsNewLine || lower.InitialLine != "" {
		t.Errorf("the metas are %+v and %+v", upper, lower)
	}
}

func TestReformatKeepsWhatIsUnfinishedAndTheCursor(t *testing.T) {
	m := editing(t)
	m.GotoVariable("PLEX__TWO")
	send(m, alt('o'), typed("N"), typed("E"), typed("W"))
	m.row = 4 // PORT_32400
	m.col = 3
	m.ReformatEnv(nil, nil, true, func(lines []string) []string {
		return slices.Concat([]string{"###", "### More", "### lines", "###"}, lines)
	})
	if name := m.rowVarName(m.row); name != "PLEX__PORT_32400" || m.col != 3 {
		t.Errorf("the cursor is at %q, column %d", name, m.col)
	}
	if last := string(m.value[len(m.value)-1]); last != "NEW" {
		t.Errorf("the last line is %q", last)
	}
	m.row = 8
	m.ReformatEnv(nil, nil, true, func(lines []string) []string { return lines })
	if m.row != 4 { // THREE's
		t.Errorf("the cursor is on row %d", m.row)
	}
}

func TestReformatAndDeletedLines(t *testing.T) {
	for _, keep := range []bool{true, false} {
		m := editing(t)
		m.DeleteVariableByName("PLEX__ENABLED")
		m.DeleteVariableByName("PLEX__ONE")
		m.ReformatEnv(nil, nil, keep, func(lines []string) []string {
			if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "PLEX__ENABLED=") }) {
				lines = append([]string{"PLEX__ENABLED='false'"}, lines...) // from the template
			}
			return lines
		})
		enabled, _ := m.GetVariableMeta("PLEX__ENABLED")
		if enabled.PendingDelete != keep || enabled.ReadOnly != keep || enabled.InitialLine != "PLEX__ENABLED='true'" {
			t.Errorf("keep %v: ENABLED is %+v", keep, enabled)
		}
		if one, ok := m.GetVariableMeta("PLEX__ONE"); ok != keep || one.PendingDelete != keep {
			t.Errorf("keep %v: ONE is there %v, %+v", keep, ok, one)
		}
	}
}

func TestScrollbarClicksAndDrag(t *testing.T) {
	m := editing(t)
	var lines strings.Builder
	for i := range 200 {
		fmt.Fprintf(&lines, "V%d=1\n", i)
	}
	m.ParseEnv(lines.String(), nil, nil)
	m.SetHeight(10)
	_ = m.View()
	x := m.width + m.gutterWidth()
	click := func(y int) tea.Msg { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft} }

	send(m, click(9))
	if m.YOffset() != 1 {
		t.Errorf("the down arrow scrolls to %d", m.YOffset())
	}
	send(m, click(0))
	if m.YOffset() != 0 {
		t.Errorf("the up arrow scrolls to %d", m.YOffset())
	}
	send(m, click(8))
	if last := m.TotalDisplayLines() - 10; m.YOffset() != last {
		t.Errorf("a click on the track's end scrolls to %d; want %d", m.YOffset(), last)
	}
	send(m, click(8), tea.MouseMotionMsg{X: x, Y: -5})
	if m.YOffset() != 0 || !m.IsDragging() {
		t.Errorf("dragged to the top: at %d, dragging %v", m.YOffset(), m.IsDragging())
	}
	send(m, tea.MouseReleaseMsg{})
	if m.IsDragging() {
		t.Error("still dragging")
	}
}

func TestClicksSelect(t *testing.T) {
	m := editing(t)
	m.GotoVariable("PLEX__ONE")
	m.value[m.row] = []rune("PLEX__ONE='日本 go'")
	at := tea.MouseClickMsg{X: m.gutterWidth() + len("PLEX__ONE='") + 3, Y: m.row, Button: tea.MouseLeft} // the 本
	for i, want := range []string{"", "'日本", "'日本 go'", "PLEX__ONE='日本 go'"} {
		send(m, at, tea.MouseReleaseMsg{})
		if got := m.SelectedText(); got != want {
			t.Errorf("click %d selects %q; want %q", i+1, got, want)
		}
	}
	if m.col != len("PLEX__ONE='")+1 {
		t.Errorf("the cursor is at column %d", m.col)
	}
}

func TestADeletedLineIsNoDuplicate(t *testing.T) {
	m := editing(t)
	m.DeleteVariableByName("PLEX__ONE")
	m.AddVariable("PLEX__ONE", "'new'")
	_ = m.view()
	if n := m.duplicateKeys["PLEX__ONE"]; n != 1 {
		t.Errorf("counted %d times", n)
	}
	if got := m.GetVariableValue("PLEX__ONE"); got != "'new'" {
		t.Errorf("its value is %q", got)
	}
}

func BenchmarkView(b *testing.B) {
	m := New()
	m.SetWidth(100)
	m.SetHeight(40)
	m.ParseEnv(strings.Repeat("PLEX__SOMETHING='some value or other'\n", 300), func(string) string { return "'some value'" }, nil)
	for b.Loop() {
		_ = m.View()
	}
}
