package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/console"
)

// TestSpinnerUsesMenuBracketSlots checks a spinning row spins where its menu
// brackets go when focused, and nowhere else: around a checkbox or radio row
// whole, a dropdown's label and value, a flow cell, and a grid's box.
func TestSpinnerUsesMenuBracketSlots(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	ct := console.ActiveConnType()
	prevDisplay := console.DisplayFor(ct)
	console.SetConnTypeDisplay(ct, console.ConnTypeDisplay{Spinner: true, SpinnerSpeed: 100, RefreshRate: 100})
	defer console.SetConnTypeDisplay(ct, prevDisplay)

	items := []MenuItem{
		{Tag: "Alpha", Desc: "Plain row", Selectable: true},
		{Tag: "Bravo", IsCheckbox: true, Checked: true, Selectable: true},
		{Tag: "Charlie", IsRadioButton: true, Selectable: true},
		{Tag: "Delta", Desc: dropdownValuePrefix + "Off){{[-]}}▾", Selectable: true},
	}
	for _, lineChars := range []bool{false, true} {
		cfg := currentConfig
		cfg.Appearance.Local.MenuBrackets = true
		cfg.Appearance.Local.LineCharacters = lineChars
		InitStyles(cfg)
		open, closeCh := bracketGlyphs(GetActiveContext())
		for _, mode := range []string{"list", "marks", "flow", "grid"} {
			render := func(cursor, spinning int) []string {
				its := make([]MenuItem, len(items))
				copy(its, items)
				m := NewMenuModel("slots", "", "", its)
				m.SetSize(100, 12)
				switch mode {
				case "marks":
					m.SetChangeMarks(true)
				case "flow":
					m.SetFlowMode(true)
				case "grid":
					m.SetFlowMode(true)
					m.FlowColumns = 2
				}
				m.focused = true
				m.cursor = cursor
				m.list.Select(cursor)
				if spinning >= 0 {
					m.processingItemIdx = spinning
					m.titleSpinner.Start()
				}
				var out string
				switch mode {
				case "flow", "grid":
					out = m.renderFlowContent(90)
				default:
					out = m.renderVariableHeightList()
				}
				return strings.Split(ansi.Strip(out), "\n")
			}
			for i, it := range items {
				if mode == "grid" && !it.IsCheckbox && !it.IsRadioButton {
					continue // a grid brackets boxes only
				}
				still, focused, spun := render(-1, -1), render(i, -1), render(-1, i)
				row := labelCol(focused, it.Tag)[0]
				if row < 0 || row >= len(spun) || row >= len(still) {
					t.Fatalf("%s lineChars=%v: no %s row", mode, lineChars, it.Tag)
				}
				p, f, s := cells(still[row]), cells(focused[row]), cells(spun[row])
				if len(p) != len(s) || len(f) != len(s) {
					t.Errorf("%s lineChars=%v %s: widths %d spinning, %d still, %d focused\n%s\n%s", mode, lineChars, it.Tag, len(s), len(p), len(f), spun[row], still[row])
					continue
				}
				// Every cell the spinner changes is a menu bracket's on the
				// focused row; a wide bracket's second cell may change too.
				spins := 0
				for c := range s {
					if s[c] == p[c] || f[c] == "" {
						continue
					}
					if (f[c] != open && f[c] != closeCh) || strings.TrimSpace(s[c]) == "" {
						t.Errorf("%s lineChars=%v %s: cell %d is %q spinning, %q focused; want a spinner in a menu bracket's place\n%s\n%s", mode, lineChars, it.Tag, c, s[c], f[c], spun[row], focused[row])
						break
					}
					spins++
				}
				if spins != 2 {
					t.Errorf("%s lineChars=%v %s: %d spinner glyphs, want 2\n%s\n%s", mode, lineChars, it.Tag, spins, spun[row], focused[row])
				}
			}
		}
	}
}

// cells splits a plain line into its display cells: a wide character's
// second cell is "".
func cells(line string) []string {
	var out []string
	for _, r := range line {
		out = append(out, string(r))
		for w := ansi.StringWidth(string(r)); w > 1; w-- {
			out = append(out, "")
		}
	}
	return out
}
