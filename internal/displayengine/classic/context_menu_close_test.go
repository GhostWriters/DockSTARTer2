package classic

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ctxCloseMenus returns a titled menu with its submenu open, and an
// untitled menu.
func ctxCloseMenus() (root, sub, untitled *ContextMenuModel) {
	root = NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{
		{Label: "DockSTARTer2", IsHeader: true},
		{IsSeparator: true},
		{Label: "Flags", SubItems: []ContextMenuItem{{Label: "VERBOSE"}, {Label: "YES"}}},
		{Label: "Help"},
	})
	root.openSubMenu()
	untitled = NewContextMenuModel(0, 0, 80, 24, []ContextMenuItem{{Label: "Help"}})
	return root, root.subMenu, untitled
}

// TestContextMenuCloseIcon checks every menu level draws a close icon where
// its hit region is, without widening the box past its width.
func TestContextMenuCloseIcon(t *testing.T) {
	for _, lineChars := range []bool{true, false} {
		for _, large := range []bool{false, true} {
			for _, align := range []string{"left", "center"} {
				withStyles(t, func(s *Styles) {
					s.DrawBorders, s.LineCharacters, s.LargeTitleBars, s.SubmenuTitleAlign = true, lineChars, large, align
				}, func() {
					glyph := closeWidget
					if !lineChars {
						glyph = closeWidgetAscii
					}
					root, sub, untitled := ctxCloseMenus()
					for name, m := range map[string]*ContextMenuModel{"menu": root, "submenu": sub, "untitled": untitled} {
						tc := fmt.Sprintf("%s lineChars=%v large=%v align=%s", name, lineChars, large, align)
						lines := strings.Split(ansi.Strip(m.ViewString()), "\n")
						for i, line := range lines {
							if w := lipgloss.Width(line); w != m.menuW+ctxChromeW {
								t.Errorf("%s: row %d is %d wide; want %d:\n%s", tc, i, w, m.menuW+ctxChromeW, strings.Join(lines, "\n"))
								break
							}
						}
						var hit *HitRegion
						for _, r := range m.GetHitRegions(0, 0) {
							if r.ID == ctxCloseHitID {
								hit = &r
							}
						}
						if hit == nil {
							t.Errorf("%s: no close icon region", tc)
							continue
						}
						row := []rune(lines[hit.Y-m.menuY])
						col := hit.X - m.menuX
						if got := string(row[col : col+hit.Width]); got != "["+glyph+"]" {
							t.Errorf("%s: %q under the close region; want [%s]:\n%s", tc, got, glyph, strings.Join(lines, "\n"))
						}
					}
				})
			}
		}
	}
}

// TestContextMenuCloseIconCloses checks a submenu's close icon closes just
// that submenu, and the menu's closes the menu, as Esc does.
func TestContextMenuCloseIconCloses(t *testing.T) {
	root, _, _ := ctxCloseMenus()
	_, cmd := root.Update(LayerHitMsg{ID: "ctxmenu.sub." + ctxCloseHitID, Button: tea.MouseLeft})
	if root.subMenu != nil || cmd != nil {
		t.Fatalf("submenu's close: submenu open %v, cmd %v; want it closed and the menu left open", root.subMenu != nil, cmd != nil)
	}
	_, cmd = root.Update(LayerHitMsg{ID: ctxCloseHitID, Button: tea.MouseLeft})
	if cmd == nil {
		t.Fatal("menu's close: no command; want CloseDialogMsg")
	}
	if _, ok := cmd().(CloseDialogMsg); !ok {
		t.Fatalf("menu's close: %T; want CloseDialogMsg", cmd())
	}
}

// TestContextMenuBackgroundClick checks a click on a menu's box outside its
// items, a line say, keeps it open; on the parent of an open submenu, it
// closes just the submenu.
func TestContextMenuBackgroundClick(t *testing.T) {
	root, _, _ := ctxCloseMenus()
	_, cmd := root.Update(LayerHitMsg{ID: "ctxmenu.sub.ctxmenu.bg", Button: tea.MouseLeft})
	if root.subMenu == nil || cmd != nil {
		t.Fatalf("submenu's box: submenu open %v, cmd %v; want it left open", root.subMenu != nil, cmd != nil)
	}
	_, cmd = root.Update(LayerHitMsg{ID: "ctxmenu.bg", Button: tea.MouseLeft})
	if root.subMenu != nil || cmd != nil {
		t.Fatalf("menu's box with a submenu open: submenu open %v, cmd %v; want just the submenu closed", root.subMenu != nil, cmd != nil)
	}
	_, cmd = root.Update(LayerHitMsg{ID: "ctxmenu.bg", Button: tea.MouseLeft})
	if cmd != nil {
		t.Fatalf("menu's box: cmd %v; want the menu left open", cmd())
	}
}
