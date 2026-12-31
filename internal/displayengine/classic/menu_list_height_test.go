package classic

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// wrappingItems are items whose descriptions wrap in a narrow menu.
func wrappingItems() []MenuItem {
	return []MenuItem{
		{Tag: "Configuration", Desc: "Setup and start applications", Selectable: true},
		{Tag: "Install Dependencies", Desc: "Install required components", Selectable: true},
		{Tag: "Update DockSTARTer2", Desc: "Get the latest version of DockSTARTer2", Selectable: true},
		{Tag: "Prune Docker System", Desc: "Remove all unused data", Selectable: true},
		{Tag: "Options", Desc: "Adjust options for DockSTARTer2", Selectable: true},
	}
}

// newListMenus returns the items' list as a menu of its own, and in a page with sections.
func newListMenus(items []MenuItem) (menu, page, pageList *MenuModel) {
	newList := func() *MenuModel {
		m := NewMenuModel("list", "Main Menu", "", items)
		m.SetVariableHeight(true)
		return m
	}
	buttons := []ButtonDef{{Label: "Select", ZoneID: "btn-select"}}

	menu = newList()
	menu.SetButtons(buttons)

	pageList = newList()
	pageList.SetSubMenuMode(true)
	pageList.SetMaximized(true)
	pageList.SetNoLeftMargin(true)
	page = NewMenuModel("page", "Main Menu", "", nil)
	page.SetButtons(buttons)
	page.AddContentSection(NewPlainTextSection("page_subtitle", "What would you like to do?"))
	page.AddContentSection(pageList)
	return menu, page, pageList
}

// TestListHeightCountsWrappedRows checks that a list is as high as its rows with the
// descriptions wrapped when there's room, and scrolls when there isn't: in a menu, and in
// a dialog with sections.
func TestListHeightCountsWrappedRows(t *testing.T) {
	menu, page, pageList := newListMenus(wrappingItems())
	for _, c := range []struct {
		name       string
		menu, list *MenuModel
	}{{"menu", menu, menu}, {"sections", page, pageList}} {
		for _, width := range []int{43, 60, 120} {
			c.menu.SetSize(width, 50)
			view := ansi.Strip(c.menu.ViewString())
			rows, items := c.list.lastScrollTotal, len(c.list.items)
			if wraps := width < 120; wraps != (rows > items) {
				t.Errorf("%s, %d wide: %d items take %d rows", c.name, width, items, rows)
			}
			if got := c.list.Layout.ViewportHeight; got != rows {
				t.Errorf("%s, %d wide: the list shows %d of its %d rows:\n%s", c.name, width, got, rows, view)
			}
			for _, it := range c.list.items {
				last := it.Desc[strings.LastIndex(it.Desc, " ")+1:]
				if !strings.Contains(view, last) {
					t.Errorf("%s, %d wide: %q isn't shown whole:\n%s", c.name, width, it.Desc, view)
				}
			}
		}

		c.menu.SetSize(43, 16)
		view := c.menu.ViewString()
		if got := c.list.Layout.ViewportHeight; got >= c.list.lastScrollTotal {
			t.Errorf("%s: %d rows don't scroll in a list of %d", c.name, c.list.lastScrollTotal, got)
		}
		if h := lipgloss.Height(view); h > 16 {
			t.Errorf("%s: %d rows high in 16:\n%s", c.name, h, ansi.Strip(view))
		}
	}
}

// TestListFitsItsBox checks that no row is wider than the list's box in a narrow menu: a
// divider would go on in the next line.
func TestListFitsItsBox(t *testing.T) {
	items := append(wrappingItems(), MenuItem{Tag: "Current Session", IsSeparator: true},
		MenuItem{Tag: "Flags", Desc: "Toggle this session's flags", Selectable: true})
	menu, page, _ := newListMenus(items)
	for name, m := range map[string]*MenuModel{"menu": menu, "sections": page} {
		for width := 36; width <= 50; width++ {
			m.SetSize(width, 60)
			view := ansi.Strip(m.ViewString())
			if w := lipgloss.Width(view); w > width+DialogShadowWidth {
				t.Errorf("%s: %d wide in %d:\n%s", name, w, width, view)
			}
			for _, want := range []string{"Current Session", "flags"} {
				if !strings.Contains(view, want) {
					t.Errorf("%s, %d wide: %q is cut:\n%s", name, width, want, view)
				}
			}
		}
	}
}
