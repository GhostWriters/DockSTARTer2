package classic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// flowMenu is a wrap-mode flow submenu of n checkboxes, sized so they wrap
// over more rows than fit and it scrolls.
func flowMenu(n int) *MenuModel {
	var items []MenuItem
	for i := range n {
		items = append(items, MenuItem{Tag: fmt.Sprintf("Option%02d", i), IsCheckbox: true, Selectable: true})
	}
	m := NewMenuModel("flow", "Flow", "", items)
	m.SetSubMenuMode(true)
	m.SetIsDialog(false)
	m.SetButtons([]ButtonDef{})
	m.SetFlowMode(true)
	m.SetSize(40, 6)
	return m
}

// TestFlowHitRegionsFollowTheScroll checks that a scrolled wrap-mode flow
// menu gives each drawn item a hit region on the row that shows it, and none
// to items scrolled out of view, which would otherwise sit over other rows.
func TestFlowHitRegionsFollowTheScroll(t *testing.T) {
	for _, scroll := range []int{0, 1, 2} {
		m := flowMenu(24)
		m.ViewString()
		if m.MaxFlowRows <= 0 {
			t.Fatal("the menu doesn't scroll; make it shorter")
		}
		m.ViewStartY = scroll
		m.InvalidateCache()
		rows := strings.Split(ansi.Strip(m.ViewString()), "\n")

		shown := 0
		for _, r := range m.GetHitRegions(0, 0) {
			if _, ok := ParseMenuItemIndex(r.ID, "flow"); !ok {
				continue
			}
			shown++
			if r.Y < 0 || r.Y >= len(rows) {
				t.Errorf("scroll %d: %s region at row %d, outside the %d rows drawn", scroll, r.Label, r.Y, len(rows))
				continue
			}
			row := []rune(rows[r.Y])
			end := min(r.X+r.Width, len(row))
			if got := string(row[min(r.X, end):end]); !strings.Contains(got, r.Label) {
				t.Errorf("scroll %d: %s region at row %d x %d shows %q", scroll, r.Label, r.Y, r.X, got)
			}
		}
		if shown == 0 || shown >= 24 {
			t.Errorf("scroll %d: %d item regions, want only the drawn rows' items", scroll, shown)
		}
	}
}
