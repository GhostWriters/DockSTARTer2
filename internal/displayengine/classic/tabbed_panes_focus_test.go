package classic

import "testing"

// tiledPanes is three side-by-side panes, each holding one list, sized wide
// enough to stay tiled.
func tiledPanes() *TabbedPanes {
	var cols []*ContentColumn
	for _, id := range []string{"one", "two", "three"} {
		cols = append(cols, NewContentColumn(NewMenuModel(id, "", "", []MenuItem{{Tag: id}})))
	}
	t := NewTabbedPanes("p", []string{"One", "Two", "Three"}, cols, PaneLayoutSideBySide)
	t.SetSize(150, 20)
	return t
}

// marked reports whether strip marks its active tab, as Render decides it.
func marked(strip *TabStrip) bool {
	return strip.ActiveFocus == nil || strip.ActiveFocus()
}

// TestTiledPaneTitlesFollowFocus checks that, tiled, only the focused pane's
// title is marked and styled focused, while the strip marks its active tab
// (the focused pane's) whenever focus is in the panes.
func TestTiledPaneTitlesFollowFocus(t *testing.T) {
	p := tiledPanes()
	if !p.tiled() {
		t.Fatal("panes aren't tiled; make them wider")
	}
	p.SetSubFocusIndex(p.base(1))
	p.SetSubFocused(true)

	for pane := range 3 {
		strip := p.paneStrip(pane)
		want := pane == 1
		if got := marked(strip); got != want {
			t.Errorf("pane %d title marked = %v, want %v", pane, got, want)
		}
		if got := strip.styleTag(0) == "TitleSubMenuFocused"; got != want {
			t.Errorf("pane %d title styled focused = %v, want %v", pane, got, want)
		}
	}
	if p.Strip.Active != 1 || !marked(p.Strip) {
		t.Errorf("strip active %d marked %v, want 1 marked", p.Strip.Active, marked(p.Strip))
	}

	// Focus on the strip itself: it's marked, no pane title is marked or styled.
	p.SetSubFocusIndex(0)
	p.SetSubFocused(true)
	for pane := range 3 {
		if marked(p.paneStrip(pane)) || p.paneStrip(pane).styleTag(0) == "TitleSubMenuFocused" {
			t.Errorf("pane %d title marked or styled while the strip has focus", pane)
		}
	}
	if !marked(p.Strip) {
		t.Error("strip unmarked while it has focus")
	}

	// Focus elsewhere: nothing marked, the strip's active tab still styled.
	p.SetSubFocused(false)
	for pane := range 3 {
		if marked(p.paneStrip(pane)) || p.paneStrip(pane).styleTag(0) == "TitleSubMenuFocused" {
			t.Errorf("pane %d title marked or styled with focus outside the panes", pane)
		}
	}
	if marked(p.Strip) {
		t.Error("strip marked with focus outside the panes")
	}
	if p.Strip.styleTag(p.Strip.Active) != "TitleSubMenuFocused" {
		t.Error("strip's active tab lost its style; it shows the selected tab")
	}
}
