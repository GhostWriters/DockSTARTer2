package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/console"
)

// TestAppSelectSpinsInPlace checks an App Select row spins in the clicked
// column's bracket slots, a checkbox's or the name's, and the description
// stays where it was.
func TestAppSelectSpinsInPlace(t *testing.T) {
	ct := console.ActiveConnType()
	prev := console.DisplayFor(ct)
	console.SetConnTypeDisplay(ct, console.ConnTypeDisplay{Spinner: true, SpinnerSpeed: 100, RefreshRate: 100})
	defer console.SetConnTypeDisplay(ct, prev)

	for _, sfx := range []string{"-add", "-enable", "-border"} {
		items := []MenuItem{
			{Tag: "Adminer", Desc: "Database tool", IsCheckbox: true, Selectable: true, BaseApp: "adminer"},
			{Tag: "Bazarr", Desc: "Subtitles", IsCheckbox: true, Selectable: true, BaseApp: "bazarr"},
		}
		m := NewMenuModel("app-select", "Select Applications", "", items)
		m.SetCheckboxMode(true)
		m.SetGroupedMode(true)
		m.SetVariableHeight(true)
		m.SetMaximized(true)
		m.SetSize(100, 20)
		row := func() string {
			for _, l := range strings.Split(ansi.Strip(m.ViewString()), "\n") {
				if strings.Contains(l, "Adminer") {
					return l
				}
			}
			t.Fatalf("no Adminer row")
			return ""
		}
		before := row()
		var spun bool
		for _, r := range m.GetHitRegions(0, 0) {
			if r.ID == "item-app-select-0"+sfx && r.Spin != nil {
				r.Spin()
				spun = true
			}
		}
		if !spun {
			t.Fatalf("%q: no region that spins", sfx)
		}
		after := row()
		if after == before {
			t.Errorf("%q: no spinner drawn:\n%s", sfx, after)
		}
		if strings.Index(after, "Database tool") != strings.Index(before, "Database tool") {
			t.Errorf("%q: the description moved:\n%s\n%s", sfx, before, after)
		}
		name := strings.Index(before, "Adminer")
		if strings.Index(after, "Adminer") != name {
			t.Errorf("%q: the name moved:\n%s\n%s", sfx, before, after)
			continue
		}
		// Only the clicked column's slots change: a checkbox's leave the
		// name's alone, the name's leave the checkboxes alone.
		if sfx == "-border" && after[:name-1] != before[:name-1] || sfx != "-border" && after[name-1:] != before[name-1:] {
			t.Errorf("%q: spins in the wrong column:\n%s\n%s", sfx, before, after)
		}
	}
}
