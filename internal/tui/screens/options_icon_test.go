package screens

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/displayengine"
)

// TestOptionsFromIconNoExit checks Options, Appearance and Server opened
// from the status bar icon have Back but no Exit, and do from the main menu.
func TestOptionsFromIconNoExit(t *testing.T) {
	menus := func(noExit bool) map[string]*displayengine.MenuModel {
		options := newOptionsMenu(false, "local", noExit).(*displayengine.MenuModel)
		return map[string]*displayengine.MenuModel{
			"Options":    options,
			"Appearance": newDisplayOptionsScreen(false, "local", noExit).outerMenu,
			"Server":     newServerOptionsScreen(false, "local", noExit).outerMenu,
		}
	}
	for _, noExit := range []bool{false, true} {
		for name, m := range menus(noExit) {
			m.SetSize(120, 40)
			view := ansi.Strip(m.ViewString())
			if !strings.Contains(view, "Back") {
				t.Errorf("%s (from icon %v): no Back button", name, noExit)
			}
			if strings.Contains(view, "Exit") == noExit {
				t.Errorf("%s (from icon %v): Exit shown %v", name, noExit, !noExit)
			}
		}
	}
}

// TestAppearanceOpensOnCurrentTheme checks the theme list opens on the
// theme in use, wherever its cursor was left.
func TestAppearanceOpensOnCurrentTheme(t *testing.T) {
	first := newDisplayOptionsScreen(false, "local", false)
	items := first.themeMenu.GetItems()
	checked := -1
	for i, it := range items {
		if it.Checked && !it.IsSeparator {
			checked = i
			break
		}
	}
	if checked < 0 {
		t.Skip("no theme is checked")
	}
	other := (checked + 1) % len(items)
	first.themeMenu.Select(other)
	if got := newDisplayOptionsScreen(false, "local", false).themeMenu.Index(); got != checked {
		t.Errorf("theme list opens on %d; want the theme in use at %d", got, checked)
	}
}
