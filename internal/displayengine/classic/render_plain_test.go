package classic

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestRenderConsolePlainKeepsTags checks plain text keeps tag-shaped text and its
// own colours, on the console background after each reset.
func TestRenderConsolePlainKeepsTags(t *testing.T) {
	style := lipgloss.NewStyle().Background(lipgloss.Color("#102030"))
	bg := strings.Split(style.Render("_"), "_")[0]
	text := "x={{|Var|}} {{[red]}}y \x1b[31mred\x1b[0m z"
	got := RenderConsolePlain(text, style)
	if plain := ansi.Strip(got); plain != "x={{|Var|}} {{[red]}}y red z" {
		t.Errorf("text = %q, want the tags kept", plain)
	}
	if !strings.HasPrefix(got, bg) {
		t.Errorf("%q doesn't start on the background %q", got, bg)
	}
	if !strings.Contains(got, "red\x1b[0m"+bg+" z") {
		t.Errorf("%q doesn't restore the background after the text's reset", got)
	}
	if RenderConsolePlain("", style) != "" {
		t.Error("empty text renders as something")
	}
}
