package classic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// titledSubmenu is a bordered list submenu with two title controls, one with
// a short label.
func titledSubmenu(width int) *MenuModel {
	var items []MenuItem
	for i := range 5 {
		items = append(items, MenuItem{Tag: fmt.Sprintf("Item%d", i), Desc: "Description"})
	}
	m := NewMenuModel("fit", "Theme", "", items)
	m.SetSubMenuMode(true)
	m.SetIsDialog(false)
	m.SetButtons([]ButtonDef{})
	m.SetMaximized(true)
	on := func() bool { return true }
	m.SetTitleControls([]TitleControl{
		{Label: "Find", Key: 'f', Checked: on},
		{Label: "Load Defaults", Short: "Defaults", Key: 'd', Checked: on},
	})
	m.SetSize(width, 9)
	return m
}

// TestTitleControlsShortenToFit checks a box never grows past its width for
// its title controls: they shorten, the widest first, only as far as needed.
func TestTitleControlsShortenToFit(t *testing.T) {
	for _, tc := range []struct {
		width int
		want  []string // in the title row
		not   []string
	}{
		// The test title is centered, so its controls must fit its right half.
		{100, []string{"Find", "Load Defaults"}, nil},
		{70, []string{"Find", "Defaults"}, []string{"Load"}},
		{50, []string{"Find"}, []string{"Defaults"}},
		{44, nil, []string{"Find", "Defaults"}},
	} {
		m := titledSubmenu(tc.width)
		rows := strings.Split(m.ViewString(), "\n")
		top := ansi.Strip(rows[0])
		for i, row := range rows {
			if w := WidthWithoutZones(row); w != tc.width {
				t.Errorf("width %d: row %d is %d wide: %q", tc.width, i, w, ansi.Strip(row))
			}
		}
		for _, s := range tc.want {
			if !strings.Contains(top, s) {
				t.Errorf("width %d: title %q lacks %q", tc.width, top, s)
			}
		}
		for _, s := range tc.not {
			if strings.Contains(top, s) {
				t.Errorf("width %d: title %q still has %q", tc.width, top, s)
			}
		}
	}
}
