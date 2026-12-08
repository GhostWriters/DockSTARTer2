package classic

import (
	"slices"
	"testing"

	"charm.land/bubbles/v2/key"
)

var (
	glyphHints = KeyHints{Mods: true, Arrows: true}
	webHints   = KeyHints{Arrows: true}
	asciiHints = KeyHints{}
)

func TestKeyHintsLabel(t *testing.T) {
	triple := func(k string) []string { return []string{"ctrl+" + k, "alt+" + k, "ctrl+alt+" + k} }
	tests := []struct {
		name              string
		keys              []string
		label             string
		glyph, web, ascii string
	}{
		{"group letter", triple("a"), "alt+a", "⌃a", "alt+a", "alt+a"},
		{"function key and group", append([]string{"f2"}, triple("e")...), "F2/alt+e", "F2/⌃e", "F2/alt+e", "F2/alt+e"},
		{"group arrow pair", triple("up"), "alt+↑/↓", "⌃↑/↓", "alt+↑/↓", "alt+up/down"},
		{"group with a second key", triple("n"), "alt+n/p ]/[", "⌃n/p ]/[", "alt+n/p ]/[", "alt+n/p ]/["},
		{"named key", triple("backspace"), "alt+bksp", "⌃bksp", "alt+bksp", "alt+bksp"},
		{"alt only keeps alt", []string{"alt+c", "ctrl+alt+c"}, "alt+c", "alt+c", "alt+c", "alt+c"},
		{"ctrl only", []string{`ctrl+\`}, `ctrl+\`, `⌃\`, `ctrl+\`, `ctrl+\`},
		{"shift", []string{"shift+tab"}, "shift+tab", "⇧tab", "shift+tab", "shift+tab"},
		{"shift with arrow words", []string{"shift+left"}, "shift+left", "⇧←", "shift+←", "shift+left"},
		{"shift with a list", []string{"shift+left"}, "shift+←/→/home/end", "⇧←/→/home/end", "shift+←/→/home/end", "shift+left/right/home/end"},
		{"group with shift", []string{"ctrl+shift+right", "alt+shift+right", "ctrl+alt+shift+right"}, "alt+shift+right", "⌃⇧→", "alt+shift+→", "alt+shift+right"},
		{"alt with shift, no ctrl form", []string{"alt+shift+f"}, "alt+shift+f", "alt+⇧f", "alt+shift+f", "alt+shift+f"},
		{"plain arrows", []string{"up"}, "↑/↓/scroll", "↑/↓/scroll", "↑/↓/scroll", "up/down/scroll"},
		{"mouse buttons stay", []string{"enter"}, "enter/left click", "enter/left click", "enter/left click", "enter/left click"},
		{"right click stays", []string{"right"}, "right click", "right click", "right click", "right click"},
		{"page keys stay", []string{"pgup"}, "pgup/pgdn", "pgup/pgdn", "pgup/pgdn", "pgup/pgdn"},
		{"no modifier", []string{"enter"}, "enter", "enter", "enter", "enter"},
	}
	for _, tt := range tests {
		b := key.NewBinding(key.WithKeys(tt.keys...), key.WithHelp(tt.label, "desc"))
		for _, c := range []struct {
			mode  string
			hints KeyHints
			want  string
		}{{"glyphs", glyphHints, tt.glyph}, {"web", webHints, tt.web}, {"ascii", asciiHints, tt.ascii}} {
			if got := c.hints.Label(b); got != c.want {
				t.Errorf("%s, %s: Label(%q) = %q, want %q", tt.name, c.mode, tt.label, got, c.want)
			}
		}
	}
}

func TestKeyHintsForFollowsEachSessionsLineCharacters(t *testing.T) {
	prev := currentConfig
	cfg := currentConfig
	cfg.Appearance.Local.LineCharacters = true
	cfg.Appearance.Web.LineCharacters = true
	cfg.Appearance.SSH.LineCharacters = false
	InitStyles(cfg)
	t.Cleanup(func() { InitStyles(prev) })

	for _, tt := range []struct {
		connType string
		want     KeyHints
	}{
		{"local", glyphHints},
		{"web", webHints}, // the browser takes ctrl keys: modifier words, arrows kept
		{"ssh", asciiHints},
	} {
		if got := KeyHintsFor(tt.connType); got != tt.want {
			t.Errorf("KeyHintsFor(%q) = %+v, want %+v", tt.connType, got, tt.want)
		}
	}
}

func TestKeyHintsBindingsKeepKeysAndDescriptions(t *testing.T) {
	b := key.NewBinding(key.WithKeys("ctrl+a", "alt+a", "ctrl+alt+a"), key.WithHelp("alt+a", "add var"))
	cols := [][]key.Binding{{b}}
	got := glyphHints.Bindings(cols)[0][0]
	if got.Help().Key != "⌃a" || got.Help().Desc != "add var" || !slices.Equal(got.Keys(), b.Keys()) {
		t.Errorf("relabelled binding = %q %q %v", got.Help().Key, got.Help().Desc, got.Keys())
	}
	if cols[0][0].Help().Key != "alt+a" {
		t.Error("Bindings changed the caller's binding")
	}
}

func TestKeyHintsText(t *testing.T) {
	in := "Use [up]/[down] and [space]; [alt+left/right] moves, alt+→ opens. Set up the list; alt+r resets, shift+tab goes back, ctrl+q closes. Alt+R stays."
	// An arrow outside a key is prose, kept in every mode.
	for _, hints := range []KeyHints{glyphHints, webHints, asciiHints} {
		if got := hints.Text("API key from Settings → General."); got != "API key from Settings → General." {
			t.Errorf("%+v: prose arrow became %q", hints, got)
		}
	}
	tests := []struct {
		mode  string
		hints KeyHints
		want  string
	}{
		{"glyphs", glyphHints, "Use [↑]/[↓] and [space]; [⌃←/→] moves, ⌃→ opens. Set up the list; ⌃r resets, ⇧tab goes back, ⌃q closes. Alt+R stays."},
		{"web", webHints, "Use [↑]/[↓] and [space]; [alt+←/→] moves, alt+→ opens. Set up the list; alt+r resets, shift+tab goes back, ctrl+q closes. Alt+R stays."},
		{"ascii", asciiHints, "Use [up]/[down] and [space]; [alt+left/right] moves, alt+right opens. Set up the list; alt+r resets, shift+tab goes back, ctrl+q closes. Alt+R stays."},
	}
	for _, tt := range tests {
		if got := tt.hints.Text(in); got != tt.want {
			t.Errorf("%s: Text =\n%q\nwant\n%q", tt.mode, got, tt.want)
		}
	}
}
