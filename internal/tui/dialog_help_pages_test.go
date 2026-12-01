package tui

import (
	"strings"
	"testing"

	"DockSTARTer2/internal/displayengine"
)

// TestHelpPageCountIsTheSameOnTheDocPage checks the page count doesn't depend
// on the page shown. An item text long enough for its own context page at the
// normal width fits beside the key bindings at the doc page's full width;
// counting pages at that width dropped the context page, so the doc page was
// out of range and showed page 1 instead.
func TestHelpPageCountIsTheSameOnTheDocPage(t *testing.T) {
	m := NewHelpDialogWithContext(displayengine.Keys, displayengine.HelpContext{
		ItemTitle:   "AMD",
		ItemText:    strings.Repeat("A long application description that wraps over many lines. ", 45),
		DocMarkdown: "# Documentation body\n\nSome text.",
	}, false)
	m.SetSize(260, 40)

	m.ViewString()
	if !m.contextPaged {
		t.Fatal("the item text didn't get its own context page; make it longer")
	}
	pages := m.numPages
	if pages != 3 {
		t.Fatalf("numPages = %d, want 3 (context, keys, docs)", pages)
	}
	for page := range pages {
		m.page = page
		view := m.ViewString()
		if m.numPages != pages {
			t.Fatalf("on page %d numPages = %d, want %d", page, m.numPages, pages)
		}
		if m.page != page {
			t.Fatalf("page %d was clamped to %d", page, m.page)
		}
		if page == pages-1 && !strings.Contains(view, "Documentation body") {
			t.Errorf("the doc page doesn't show the documentation")
		}
	}
}
