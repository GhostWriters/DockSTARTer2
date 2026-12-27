package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestTruncateRightLinks checks that a link, whichever way it's ended, takes no columns
// and is kept whole.
func TestTruncateRightLinks(t *testing.T) {
	for name, end := range map[string]string{"BEL": "\a", "ST": "\x1b\\"} {
		link := "\x1b]8;;https://example.com/a/long/path" + end + "label" + "\x1b]8;;" + end
		got := TruncateRight(link+" and more", 7)
		if text := ansi.Strip(got); text != "label a" {
			t.Errorf("%s: %q cut to 7 columns, want %q", name, text, "label a")
		}
		if !strings.Contains(got, link) {
			t.Errorf("%s: the link isn't whole in %q", name, got)
		}
	}
}

// TestOverlay checks what a box drawn over a row with links and wide characters leaves
// of it, on both sides.
func TestOverlay(t *testing.T) {
	link := "\x1b]8;;https://example.com\x1b\\0123456789\x1b]8;;\x1b\\"
	rows := strings.Split(ansi.Strip(overlay("##\n##", link+"\n世界世界世界\nab\nzz", 3, 0)), "\n")
	want := []string{"012##56789", "世 ## 界世界"}
	for i, w := range want {
		if strings.TrimRight(rows[i], " ") != w {
			t.Errorf("row %d: %q, want %q", i, rows[i], w)
		}
	}
	if got := ansi.Strip(overlay("#", "ab", 4, 0)); got != "ab  #" {
		t.Errorf("past the row's end: %q", got)
	}
	if got := OverlayCentered("X", "...\n...\n..."); got != "...\n.X.\n..." {
		t.Errorf("centered: %q", got)
	}
}

// TestTitledWidth checks that a top border just wide enough for a title and widgets has
// room for them by titleRoom's count.
func TestTitledWidth(t *testing.T) {
	for _, align := range []string{"left", "center"} {
		for right := range 8 {
			for section := range 20 {
				w := titledWidth(section, right, align)
				if titleRoom(w, right, align) < section || (section > 0 && titleRoom(w-1, right, align) >= section) {
					t.Errorf("%s: %d columns for a title of %d beside %d", align, w, section, right)
				}
			}
		}
	}
}
