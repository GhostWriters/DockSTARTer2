package streamvp

import (
	"strings"
	"testing"
)

// TestReRenderKeepsPlainFlag checks each line is rendered again with the plain
// flag it was added with.
func TestReRenderKeepsPlainFlag(t *testing.T) {
	render := func(raw string, plain bool) string {
		if plain {
			return "P:" + raw
		}
		return "S:" + raw
	}
	m := New()
	m.SetSize(40, 10)
	m.AppendLines([]string{"a"}, false, render)
	m.AppendLines([]string{"b", "c"}, true, render)
	m.AppendLines([]string{"d"}, false, render)
	m.ReRenderWith(func(raw string, plain bool) string { return strings.ToUpper(render(raw, plain)) })
	if got, want := strings.Join(m.lines, "|"), "S:A|P:B|P:C|S:D"; got != want {
		t.Errorf("lines = %q, want %q", got, want)
	}
}
