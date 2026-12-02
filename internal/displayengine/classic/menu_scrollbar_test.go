package classic

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// withScrollbar sets the local appearance's scrollbar setting for one test.
func withScrollbar(t *testing.T, on bool) {
	t.Helper()
	prev := currentConfig
	cfg := currentConfig
	cfg.Appearance.Local.Scrollbar = on
	InitStyles(cfg)
	t.Cleanup(func() { InitStyles(prev) })
}

// lastCells returns each row's last cell, escapes removed.
func lastCells(box string) []string {
	var out []string
	for _, row := range strings.Split(box, "\n") {
		plain := []rune(ansi.Strip(row))
		out = append(out, string(plain[len(plain)-1]))
	}
	return out
}

// box is a 3-wide content box with a top and bottom border and height rows.
func box(height int) string {
	rows := []string{"┌───┐"}
	for range height {
		rows = append(rows, "│abc│")
	}
	return strings.Join(append(rows, "└───┘"), "\n")
}

func TestScrollbarOnBorderDrawsOnTheRightBorder(t *testing.T) {
	withScrollbar(t, true)
	var sb Scrollbar
	// 6 rows showing 6 of 60 lines at the top: up arrow, thumb, track, down arrow.
	got := ScrollbarOnBorder(&sb, box(6), true, true, 60, 6, 0, true, lipgloss.Color("0"))
	want := []string{"┐", "▴", "▓", "│", "│", "│", "▾", "┘"}
	if cells := lastCells(got); strings.Join(cells, "") != strings.Join(want, "") {
		t.Fatalf("right column = %q, want %q", cells, want)
	}
	if !sb.Info.Needed || sb.Info.Height != 6 {
		t.Errorf("info = %+v, want needed with height 6", sb.Info)
	}
	for i, row := range strings.Split(got, "\n") {
		if w := lipgloss.Width(row); w != 5 {
			t.Errorf("row %d is %d wide, want 5", i, w)
		}
		if !strings.Contains(ansi.Strip(row), "abc") && i > 0 && i < 7 {
			t.Errorf("row %d lost its content: %q", i, ansi.Strip(row))
		}
	}
}

func TestScrollbarOnBorderASCIIAndNoBottom(t *testing.T) {
	withScrollbar(t, true)
	rows := strings.Split(box(4), "\n")
	noBottom := strings.Join(rows[:len(rows)-1], "\n")
	got := ScrollbarOnBorder(nil, noBottom, true, false, 40, 4, 36, false, lipgloss.Color("0"))
	// Scrolled to the end: the thumb sits just above the down arrow.
	want := []string{"┐", "^", "│", "#", "v"}
	if cells := lastCells(got); strings.Join(cells, "") != strings.Join(want, "") {
		t.Fatalf("right column = %q, want %q", cells, want)
	}
}

func TestScrollbarOnBorderTwoRowsShowJustTheArrows(t *testing.T) {
	withScrollbar(t, true)
	var sb Scrollbar
	got := ScrollbarOnBorder(&sb, box(2), true, true, 10, 2, 0, true, lipgloss.Color("0"))
	want := []string{"┐", "▴", "▾", "┘"}
	if cells := lastCells(got); strings.Join(cells, "") != strings.Join(want, "") {
		t.Fatalf("right column = %q, want %q", cells, want)
	}
	if !sb.Info.Needed || sb.Info.ThumbEnd != sb.Info.ThumbStart {
		t.Errorf("info = %+v, want needed with no thumb", sb.Info)
	}
	if regions := ScrollbarHitRegions("x", 0, 0, sb.Info, 0, ""); len(regions) != 2 {
		t.Errorf("%d hit regions, want just the two arrows", len(regions))
	}
	if one := ComputeScrollbarInfo(10, 1, 0, 1); one.Needed {
		t.Error("a 1-row scrollbar was needed; there's no room for both arrows")
	}
}

// TestScrollbarOnBorderKeepsHyperlinks checks rows holding OSC 8 links (ST
// terminated, as DS2 writes them) keep their text and links, and that no link
// reaches the scrollbar cell, which a link scan would otherwise make
// clickable.
func TestScrollbarOnBorderKeepsHyperlinks(t *testing.T) {
	withScrollbar(t, true)
	link := "\x1b]8;;https://example.test/a-long/path/to/a.yaml\x1b\\abc\x1b]8;;\x1b\\"
	rows := []string{"┌───┐"}
	for range 4 {
		rows = append(rows, "│"+link+"│")
	}
	rows = append(rows, "└───┘")
	got := ScrollbarOnBorder(nil, strings.Join(rows, "\n"), true, true, 40, 4, 0, true, lipgloss.Color("0"))
	for i, row := range strings.Split(got, "\n")[1:5] {
		if plain := ansi.Strip(row); !strings.HasPrefix(plain, "│abc") {
			t.Errorf("row %d = %q, lost its text", i+1, plain)
		}
	}
	regions := ScanForHyperlinks(got, 0, 0, 0)
	if len(regions) != 4 {
		t.Fatalf("%d link regions, want one per row", len(regions))
	}
	for _, r := range regions {
		if r.X != 1 || r.Width != 3 {
			t.Errorf("link region x %d width %d, want x 1 width 3 (not reaching the border)", r.X, r.Width)
		}
	}
}

func TestScrollbarOnBorderLeavesTheBorderAlone(t *testing.T) {
	for _, tc := range []struct {
		name         string
		enabled      bool
		total, shown int
	}{
		{"nothing to scroll", true, 6, 6},
		{"scrollbars off", false, 60, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withScrollbar(t, tc.enabled)
			in := box(6)
			if got := ScrollbarOnBorder(nil, in, true, true, tc.total, tc.shown, 0, true, lipgloss.Color("0")); got != in {
				t.Errorf("box changed:\n%s", got)
			}
		})
	}
}
