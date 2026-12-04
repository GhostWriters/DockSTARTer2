package console

import (
	"strings"
	"testing"

	"github.com/GhostWriters/semstyle"
)

// TestLiteralSurvivesRendering checks tag-shaped text comes through rendering, more
// than once, and Unliteral gives back what was written.
func TestLiteralSurvivesRendering(t *testing.T) {
	const typed = "!echo '{{|Notice|}}hi {{[red]}}x' {{ .Name }}"
	got := semstyle.ToPlain(semstyle.ToPlain("'{{|UserCommand|}}" + Literal(typed) + "{{[-]}}'"))
	if shown := strings.ReplaceAll(got, wordJoiner, ""); shown != "'"+typed+"'" {
		t.Errorf("shown = %q, want %q", shown, "'"+typed+"'")
	}
	if got = Unliteral(got); got != "'"+typed+"'" {
		t.Errorf("rendered = %q, want %q", got, "'"+typed+"'")
	}
	if got := ForTerminal(Literal(typed)); strings.Contains(got, wordJoiner) {
		t.Errorf("ForTerminal kept a word joiner: %q", got)
	}
	if Literal("plain text") != "plain text" {
		t.Error("Literal changed text without tags")
	}
}
