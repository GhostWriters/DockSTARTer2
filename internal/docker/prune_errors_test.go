package docker

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestPruneAllFailedKeepsItsHeading(t *testing.T) {
	r := PruneReport{ImagesError: errors.New("boom"), VolumesError: errors.New("boom")}
	lines, _ := buildPruneLines(r, nil, false, false, 160)
	got := tableText(lines)
	if !strings.Contains(got, "│× docker system prune\n") {
		t.Errorf("display =\n%s\nwant the command heading with nothing removed", got)
	}
}

func TestPruneErrorDropsControlSequences(t *testing.T) {
	r := PruneReport{VolumesError: errors.New("bad \x1b[31mred\x1b[0m \x1b]8;;http://x\x07link\x1b]8;;\x07 \x07bell\rend")}
	lines, _ := buildPruneLines(r, nil, false, false, 160)
	got := tableText(lines)
	if !strings.Contains(got, "│    bad red link bellend") || strings.ContainsAny(got, "\x1b\x07\r") {
		t.Errorf("display = %q\nwant the message without its control sequences", got)
	}
}

func TestWrapWordsKeepsSpaces(t *testing.T) {
	for _, tc := range []struct {
		s    string
		w    int
		want []string
	}{
		{"  indented  twice", 40, []string{"  indented  twice"}},
		{"aaa bbb ccc", 7, []string{"aaa bbb", "ccc"}},
		{"aaaaaaaaaa bb", 4, []string{"aaaaaaaaaa", "bb"}},
		{"  aa  bb", 5, []string{"  aa", " bb"}},
	} {
		if got := wrapWords(tc.s, tc.w); !slices.Equal(got, tc.want) {
			t.Errorf("wrapWords(%q, %d) = %q, want %q", tc.s, tc.w, got, tc.want)
		}
	}
}
