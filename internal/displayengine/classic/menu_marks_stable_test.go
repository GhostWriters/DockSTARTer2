package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestMarkingListsKeepColumns checks that in lists that mark changes, focus
// and the changed state only fill reserved columns: each item's label stays
// in the same column, and no row changes width.
func TestMarkingListsKeepColumns(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	for _, lineChars := range []bool{true, false} {
		cfg := currentConfig
		cfg.Appearance.Local.MenuBrackets = true
		cfg.Appearance.Local.LineCharacters = lineChars
		InitStyles(cfg)
		for _, flow := range []bool{false, true} {
			items := []MenuItem{
				{Tag: "Alpha", IsCheckbox: true, Checked: true, Selectable: true},
				{Tag: "Bravo", IsRadioButton: true, Selectable: true},
				{Tag: "Charlie", Desc: InputValueMarkup("42"), Selectable: true},
				{Tag: "Delta", Desc: "(Off)" + "▾", Selectable: true},
			}
			render := func(cursor int, changed int) []string {
				its := make([]MenuItem, len(items))
				copy(its, items)
				if changed >= 0 {
					its[changed].Changed = true
				}
				m := NewMenuModel("marks", "", "", its)
				m.SetChangeMarks(true)
				m.SetFlowMode(flow)
				m.SetSize(100, 12)
				m.focused = true
				m.cursor = cursor
				m.list.Select(cursor)
				var out string
				if flow {
					out = m.renderFlowContent(90)
				} else {
					out = m.renderVariableHeightList()
				}
				return strings.Split(ansi.Strip(out), "\n")
			}
			base := render(-1, -1)
			for cursor := 0; cursor < len(items); cursor++ {
				for changed := -1; changed < len(items); changed++ {
					got := render(cursor, changed)
					if len(got) != len(base) {
						t.Fatalf("lineChars=%v flow=%v cursor=%d changed=%d: %d rows, want %d", lineChars, flow, cursor, changed, len(got), len(base))
					}
					for i := range got {
						if w, bw := ansi.StringWidth(got[i]), ansi.StringWidth(base[i]); w != bw {
							t.Errorf("lineChars=%v flow=%v cursor=%d changed=%d: row %d width %d, want %d", lineChars, flow, cursor, changed, i, w, bw)
						}
					}
					for _, it := range items {
						if a, b := labelCol(got, it.Tag), labelCol(base, it.Tag); a != b {
							t.Errorf("lineChars=%v flow=%v cursor=%d changed=%d: %s at %v, want %v\n%s", lineChars, flow, cursor, changed, it.Tag, a, b, strings.Join(got, "\n"))
						}
					}
				}
			}
		}
	}
}

// labelCol returns the row and display column of label in rows, or -1s.
func labelCol(rows []string, label string) [2]int {
	for r, row := range rows {
		if i := strings.Index(row, label); i >= 0 {
			return [2]int{r, ansi.StringWidth(row[:i])}
		}
	}
	return [2]int{-1, -1}
}
