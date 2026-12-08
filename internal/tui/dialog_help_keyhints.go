package tui

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/theme"
)

// modifierNote returns the bindings page's note on modifier keys, one entry
// per line: the glyph note on one line when it fits width, else two.
func modifierNote(hints displayengine.KeyHints, width int) []string {
	if !hints.Mods {
		return []string{"Most {{|KeyCap|}}[alt+key]{{[-]}} shortcuts also accept {{|KeyCap|}}[ctrl]{{[-]}} or {{|KeyCap|}}[ctrl+alt]{{[-]}}"}
	}
	glyphLine := "{{|KeyCap|}}[⌃]{{[-]}} is {{|KeyCap|}}[ctrl]{{[-]}}, {{|KeyCap|}}[⇧]{{[-]}} is {{|KeyCap|}}[shift]{{[-]}}."
	altLine := "Most {{|KeyCap|}}[ctrl]{{[-]}} shortcuts also accept {{|KeyCap|}}[alt]{{[-]}} or {{|KeyCap|}}[ctrl+alt]{{[-]}}."
	if one := glyphLine + " " + altLine; lipgloss.Width(theme.ToANSI(one, "")) <= width-2 {
		return []string{one}
	}
	return []string{glyphLine, altLine}
}

// hintKeyMap is a help.KeyMap with its help key labels as hints show them
// (see displayengine.KeyHints.Label).
type hintKeyMap struct {
	help.KeyMap
	hints displayengine.KeyHints
}

func (k hintKeyMap) ShortHelp() []key.Binding {
	return k.hints.Bindings([][]key.Binding{k.KeyMap.ShortHelp()})[0]
}

func (k hintKeyMap) FullHelp() [][]key.Binding {
	return k.hints.Bindings(k.KeyMap.FullHelp())
}
