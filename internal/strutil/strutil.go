// Package strutil has helpers for text.
package strutil

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Repeat is strings.Repeat, which panics for a negative count, giving "" for that.
func Repeat(s string, count int) string {
	return strings.Repeat(s, max(count, 0))
}

// Plural returns one if n is 1, and otherwise many.
func Plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Count returns a number of things: "1 file", "2 files".
func Count(n int, noun string) string {
	return fmt.Sprintf("%d %s", n, Plural(n, noun, noun+"s"))
}

// Wrap returns text in lines of at most width columns, broken at spaces. A longer word
// gets a line of its own. It breaks where DockSTARTer's `fold -s` does, so that both
// write the same comments to the env files.
func Wrap(text string, width int) []string {
	var lines []string
	for _, word := range strings.Fields(text) {
		if last := len(lines) - 1; last >= 0 && ansi.StringWidth(lines[last]+" "+word) <= width {
			lines[last] += " " + word
		} else {
			lines = append(lines, word)
		}
	}
	return lines
}
