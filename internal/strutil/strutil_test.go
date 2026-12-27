package strutil

import (
	"slices"
	"testing"
)

func TestRepeat(t *testing.T) {
	for count, want := range map[int]string{-1: "", 0: "", 1: "ab", 3: "ababab"} {
		if got := Repeat("ab", count); got != want {
			t.Errorf("Repeat(ab, %d) = %q, want %q", count, got, want)
		}
	}
}

func TestCount(t *testing.T) {
	for n, want := range map[int]string{0: "0 files", 1: "1 file", 2: "2 files"} {
		if got := Count(n, "file"); got != want {
			t.Errorf("Count(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestWrap(t *testing.T) {
	for _, tt := range []struct {
		text  string
		width int
		want  []string
	}{
		{"", 10, nil},
		{"one two  three", 7, []string{"one two", "three"}},
		{"one two three", 6, []string{"one", "two", "three"}},
		{"a longestword b", 5, []string{"a", "longestword", "b"}},
		{"eBooks—you name", 15, []string{"eBooks—you name"}},
	} {
		if got := Wrap(tt.text, tt.width); !slices.Equal(got, tt.want) {
			t.Errorf("Wrap(%q, %d) = %q, want %q", tt.text, tt.width, got, tt.want)
		}
	}
}
