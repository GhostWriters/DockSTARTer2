package enveditor

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestLineSpinner checks the spinning line shows the frame in its line
// number's bracket slots, and only that line.
func TestLineSpinner(t *testing.T) {
	m := New()
	m.SetWidth(40)
	m.ParseEnv("A=1\nB=2\nC=3\n", func(string) string { return "" }, nil)
	m.SetLineSpinner(1, "<", ">")
	out := ansi.Strip(m.View())
	if !strings.Contains(out, "<  2>") {
		t.Errorf("line 2's number isn't in the spinner's slots:\n%s", out)
	}
	if strings.Count(out, "<") != 1 {
		t.Errorf("want only line 2 spinning:\n%s", out)
	}
}
