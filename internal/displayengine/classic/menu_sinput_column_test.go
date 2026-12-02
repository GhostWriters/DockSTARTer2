package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// textColumnOf renders an input section holding "abc" with prompt, and
// returns the column "abc" starts at on its content row.
func textColumnOf(t *testing.T, prompt string, textCol int) (int, *MenuModel) {
	t.Helper()
	m, _ := NewSinputSection("col", "Command", "abc")
	m.SetInputPromptMarkup(prompt)
	m.SetInputTextColumn(textCol)
	m.SetSize(30, 3)
	rows := strings.Split(m.ViewString(), "\n")
	if len(rows) < 2 {
		t.Fatalf("rendered %d rows", len(rows))
	}
	row := []rune(ansi.Strip(rows[1]))
	for i := 0; i+3 <= len(row); i++ {
		if string(row[i:i+3]) == "abc" {
			return i, m
		}
	}
	t.Fatalf("no text in %q", string(row))
	return -1, m
}

// TestInputTextColumnHoldsForAnyPrompt checks that with a text column set the
// text starts there whatever the prompt's length, the prompt ending before
// it, and that without one the prompt follows the padding as before.
func TestInputTextColumnHoldsForAnyPrompt(t *testing.T) {
	for _, prompt := range []string{"{{|Prompt|}}>{{[-]}}", "{{|Prompt|}}!>{{[-]}}", "{{|Prompt|}}!!>{{[-]}}"} {
		col, m := textColumnOf(t, prompt, 4)
		// The left border, then column 4 inside the box.
		if col != 1+4 {
			t.Errorf("prompt %q: text at column %d, want 5", ansi.Strip(RenderThemeText(prompt, GetStyles().Dialog)), col)
		}
		if want := 4 - (len([]rune(GetPlainText(prompt))) + 1); m.InputPromptColumn() != want {
			t.Errorf("prompt %q: prompt column %d, want %d", GetPlainText(prompt), m.InputPromptColumn(), want)
		}
	}
	// Default: border, padding, ">", a space, then the text.
	if col, m := textColumnOf(t, "{{|Prompt|}}>{{[-]}}", 0); col != 1+1+1+1 || m.InputPromptColumn() != 1 {
		t.Errorf("default: text at column %d, prompt column %d; want 4 and 1", col, m.InputPromptColumn())
	}
}

// TestInputPromptsSetTheColumnFromTheWidest checks SetInputPrompts: several
// prompts start the text after the widest and a space; one keeps the
// standard layout.
func TestInputPromptsSetTheColumnFromTheWidest(t *testing.T) {
	m, _ := NewSinputSection("col", "Command", "")
	m.SetInputPrompts("{{|Prompt|}}>{{[-]}}", "{{|Prompt|}}!>{{[-]}}", "{{|Prompt|}}!!>{{[-]}}")
	if m.inputTextColumn != 4 {
		t.Errorf("three prompts: text column %d, want 4 (!!> and a space)", m.inputTextColumn)
	}
	m.SetInputPrompts("{{|Prompt|}}Password:{{[-]}}", "{{|Prompt|}}>{{[-]}}")
	if m.inputTextColumn != 10 {
		t.Errorf("Password: and >: text column %d, want 10", m.inputTextColumn)
	}
	m.SetInputPrompts("{{|Prompt|}}>{{[-]}}")
	if m.inputTextColumn != 0 {
		t.Errorf("one prompt: text column %d, want 0 (standard layout)", m.inputTextColumn)
	}
}
