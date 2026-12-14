package classic

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestDialogTitleWidth checks a dialog whose title bar is wider than its
// content grows to fit it before laying out, so its sections keep even
// margins and the title keeps a gap before the widgets, small or large.
func TestDialogTitleWidth(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	for _, large := range []bool{false, true} {
		cfg := currentConfig
		cfg.Appearance.Local.Borders = true
		cfg.Appearance.Local.LineCharacters = true
		cfg.Appearance.Local.LargeTitleBars = large
		cfg.Appearance.Local.DialogTitleAlign = "center"
		InitStyles(cfg)

		list := NewMenuModel(IDListPanel, "", "", []MenuItem{
			{Tag: "YES", Desc: "Answer yes", IsCheckbox: true, Selectable: true},
		})
		list.SetSubMenuMode(true)
		list.SetIsDialog(false)
		list.SetButtons([]ButtonDef{})
		list.SetMaximized(true)
		list.SetNoLeftMargin(true)

		m := NewMenuModel("title_width_outer", "Application Flags Dialog", "", nil)
		m.SetMaximized(false)
		m.SetIsDialog(true)
		m.SetShowButtons(true)
		m.SetButtons([]ButtonDef{{Label: "Done", ZoneID: "btn-select"}})
		m.ConfigureWidgets(WidgetRefresh, WidgetHelp, WidgetClose)
		m.AddContentSection(NewPlainTextSection("title_width_sub", "Toggle"))
		m.AddContentSection(list)
		m.SetSize(120, 40)

		view := ansi.Strip(m.ViewString())
		lines := strings.Split(view, "\n")
		if w := lipgloss.Width(lines[0]); w != m.Width() {
			t.Errorf("large %v: box drawn %d wide, laid out %d:\n%s", large, w, m.Width(), view)
		}
		for _, line := range lines {
			if !strings.Contains(line, "YES") {
				continue
			}
			r := []rune(line)
			first, last := -1, -1
			for i := 1; i < len(r)-1; i++ {
				if r[i] == '│' || r[i] == '┃' {
					if first < 0 {
						first = i
					}
					last = i
				}
			}
			if left, right := first-1, len(r)-2-last; left != right {
				t.Errorf("large %v: section margins %d left, %d right:\n%s", large, left, right, view)
			}
		}
		if large {
			for _, line := range lines {
				if i := strings.Index(line, "Dialog"); i >= 0 {
					// The focus marker, then at least a space before the widgets.
					if after := []rune(line[i+len("Dialog"):]); len(after) < 3 || after[1] != ' ' {
						t.Errorf("no gap between the title and its widgets:\n%s", view)
					}
					break
				}
			}
		}
	}
}
