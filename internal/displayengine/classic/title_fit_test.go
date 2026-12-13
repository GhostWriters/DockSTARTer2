package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestSectionTitleFits checks a section box with a title too long for it
// keeps its width, cuts the title with an ellipsis, and keeps its widgets;
// a short title is left whole.
func TestSectionTitleFits(t *testing.T) {
	render := func(title string) []string {
		m := NewMenuModel("fit", title, "", []MenuItem{{Tag: "Item", Selectable: true}})
		m.SetSubMenuMode(true)
		m.SetSubmenuWidgetsEnabled(true)
		m.ConfigureWidgets(WidgetClose)
		m.SetMaximized(true)
		m.SetSize(30, 6)
		return strings.Split(ansi.Strip(m.ViewString()), "\n")
	}
	short := render("Preview")
	long := render("Preview: Tinted Theming / arroz-con-dulce-dark")
	if !strings.Contains(short[0], "Preview") {
		t.Errorf("short title cut: %q", short[0])
	}
	if got, want := ansi.StringWidth(long[0]), ansi.StringWidth(long[1]); got != want {
		t.Errorf("top border %d wide, body %d: the title widened the box\n%s", got, want, strings.Join(long, "\n"))
	}
	if ansi.StringWidth(long[0]) != ansi.StringWidth(short[0]) {
		t.Errorf("long title box %d wide, short %d", ansi.StringWidth(long[0]), ansi.StringWidth(short[0]))
	}
	ellipsis := "..."
	if GetStyles().LineCharacters {
		ellipsis = "…"
	}
	if !strings.Contains(long[0], "Preview: Tint") || !strings.Contains(long[0], ellipsis) {
		t.Errorf("top border %q; want the title's start, cut with %q", long[0], ellipsis)
	}
	if !strings.Contains(strings.ToLower(long[0]), "[x]") && !strings.Contains(long[0], "[×]") {
		t.Errorf("top border %q lost the Close widget", long[0])
	}
}
