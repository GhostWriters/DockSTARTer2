package sinput

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func field(value string) Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.SetWidth(20)
	m := New(ti)
	m.Focus()
	m.SetValue(value)
	m.SetCursor(len([]rune(value)))
	return m
}

func update(m Model, msg tea.Msg) Model {
	m, _ = m.Update(msg)
	return m
}

func TestPasteGoesInAtTheCursor(t *testing.T) {
	m := field("héé!")
	m.SetCursor(3)
	if m = update(m, PasteMsg{Text: "ñx"}); m.Value() != "hééñx!" || m.Position() != 5 {
		t.Errorf("value %q, cursor at %d", m.Value(), m.Position())
	}
	m = update(update(m, SelectAllMsg{}), PasteMsg{Text: "new"})
	if m.Value() != "new" || m.SelectedText() != "" {
		t.Errorf("value %q, selection %q", m.Value(), m.SelectedText())
	}
}

func TestSelectingInAPasswordFieldKeepsItHidden(t *testing.T) {
	m := field("secret word")
	m.EchoMode = textinput.EchoPassword
	m = update(m, SelectAllMsg{})
	if view := ansi.Strip(m.View()); strings.ContainsAny(view, "secrtwod") || !strings.Contains(view, "***********") {
		t.Errorf("drawn as %q", view)
	}
	if text := m.CopyText(); text != "" {
		t.Errorf("copies %q", text)
	}
	if m, cmd := m.Update(CutMsg{}); cmd != nil || m.Value() != "secret word" {
		t.Errorf("cut left %q", m.Value())
	}
}

func TestClickFindsTheCharacterDrawnThere(t *testing.T) {
	m := field("日本 go")
	m.SetScreenTextX(10)
	for x, want := range map[int]int{8: 0, 10: 0, 11: 0, 12: 1, 14: 2, 15: 3, 16: 4, 40: 5} {
		m.clickTracker.Reset()
		m.HandleClick(x)
		m.EndDrag()
		if m.Position() != want {
			t.Errorf("a click at %d puts the cursor at %d; want %d", x, m.Position(), want)
		}
	}
}

func TestOverwriteReplacesTheCharacterUnderTheCursor(t *testing.T) {
	m := field("héllo")
	m.ToggleOverwrite()
	m.SetCursor(1)
	if m = update(m, tea.KeyPressMsg{Code: 'e', Text: "e"}); m.Value() != "hello" || m.Position() != 2 {
		t.Errorf("value %q, cursor at %d", m.Value(), m.Position())
	}
}
