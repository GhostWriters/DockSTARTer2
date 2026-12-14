package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestMenuCategoryLabel checks a category line's label follows a single
// dash, a column left of the tags, with and without a left margin.
func TestMenuCategoryLabel(t *testing.T) {
	for _, noMargin := range []bool{false, true} {
		for _, checkbox := range []bool{false, true} {
			m := NewMenuModel("probe", "", "", []MenuItem{
				{Tag: "Runtime", IsSeparator: true, IsCategory: true},
				{Tag: "Flags", Desc: "Not saved", IsCheckbox: checkbox},
			})
			m.SetSubMenuMode(true)
			m.SetNoLeftMargin(noMargin)
			m.SetSize(50, 12)
			view := ansi.Strip(m.ViewString())
			col := func(text string) int {
				for _, line := range strings.Split(view, "\n") {
					if j := strings.Index(line, text); j >= 0 {
						return len([]rune(line[:j]))
					}
				}
				t.Fatalf("no %q in:\n%s", text, view)
				return 0
			}
			got, row := 0, ""
			for _, line := range strings.Split(view, "\n") {
				if j := strings.Index(line, "Runtime"); j >= 0 {
					got, row = len([]rune(line[:j])), line
				}
			}
			lineStart := len([]rune(row)) - len([]rune(strings.TrimLeft(row, " ")))
			if got != lineStart+1 {
				t.Errorf("noLeftMargin %v checkbox %v: Runtime at %d; want one dash in from %d:\n%s",
					noMargin, checkbox, got, lineStart, view)
			}
			if !checkbox && got != col("Flags")-1 {
				t.Errorf("noLeftMargin %v: Runtime at %d; want a column left of the tag at %d", noMargin, got, col("Flags"))
			}
		}
	}
}
