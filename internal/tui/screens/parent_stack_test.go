package screens

import (
	"slices"
	"testing"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// selectedTag returns the tag of the row a menu screen's list is on.
func selectedTag(s tui.ScreenModel) string {
	outer, ok := s.(*displayengine.MenuModel)
	if !ok {
		return ""
	}
	for _, sec := range outer.GetContentSections() {
		if list, ok := sec.(*displayengine.MenuModel); ok && len(list.GetItems()) > 0 {
			return list.SelectedItem().Tag
		}
	}
	return ""
}

// TestParentStackRows checks the screens built under a page each open on
// the row leading to the next screen, so Back retraces the way there.
func TestParentStackRows(t *testing.T) {
	for page, want := range map[string][]string{
		"config":     {"Configuration"},
		"options":    {"Options"},
		"appearance": {"Options", "Appearance"},
		"server":     {"Options", "Server"},
		"app-select": {"Configuration", "Select Applications"},
	} {
		var got []string
		for _, s := range tui.ParentStack(page, "local") {
			got = append(got, selectedTag(s))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: parents on %q; want %q", page, got, want)
		}
	}
}

// TestParentStackNames checks the menu screens report their page names, so
// a restart resumes on them rather than the Main Menu.
func TestParentStackNames(t *testing.T) {
	for page, want := range map[string][]string{
		"appearance": {"main", "options"},
		"app-select": {"main", "config"},
	} {
		var got []string
		for _, s := range tui.ParentStack(page, "local") {
			got = append(got, s.MenuName())
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: parents named %q; want %q", page, got, want)
		}
	}
}

// TestRegisteredPagesParse checks -M accepts every registered page, as is
// and with start-, so a restart can resume on any of them.
func TestRegisteredPagesParse(t *testing.T) {
	for _, page := range tui.RegisteredPages() {
		for _, arg := range []string{page, "start-" + page} {
			if !commands.IsMenuPage(arg) {
				t.Errorf("-M %s is rejected", arg)
			}
		}
	}
}
