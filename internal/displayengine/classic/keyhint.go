package classic

import (
	"regexp"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
)

// Key hint glyphs: ⌃ names the ctrl/alt/ctrl+alt group, ⇧ names shift.
const (
	ctrlGlyph  = "⌃"
	shiftGlyph = "⇧"
)

// KeyHints is how key hints are written: Mods shows ⌃ and ⇧ for the
// modifiers, Arrows shows ↑↓←→ for the arrow keys; otherwise they're words.
type KeyHints struct {
	Mods   bool
	Arrows bool
}

// KeyHintsFor returns the key hints for a session: glyphs with its line
// characters on, but modifier words in web sessions, where the browser takes
// ctrl keys before DS2 sees them. It reads connType's own setting, so it's
// right outside that session's render scope too.
func KeyHintsFor(connType string) KeyHints {
	stylesMu.Lock()
	lineChars := currentConfig.Appearance.ForConnType(connType).LineCharacters
	stylesMu.Unlock()
	return KeyHints{Mods: lineChars && connType != "web", Arrows: lineChars}
}

var (
	// hintToken is one modifier+key: its modifiers and the key up to the
	// next separator.
	hintToken = regexp.MustCompile(`\b((?:(?:ctrl|alt|shift)\+)+)([^/ ,\]\[]+|[\]\[,/.<>])`)
	// arrowWord is an arrow key's name as a whole word.
	arrowWord = regexp.MustCompile(`\b(up|down|left|right)\b`)
	// proseKey is a key name in prose: a bracketed key, or a modifier+key
	// with any /-separated keys after it.
	proseKey = regexp.MustCompile(`\[[^\]\s]+\]|\b(?:(?:ctrl|alt|shift)\+)+[^\s,;:)]+`)
)

var (
	arrowGlyphs = map[string]string{"up": "↑", "down": "↓", "left": "←", "right": "→"}
	arrowNames  = strings.NewReplacer("↑", "up", "↓", "down", "←", "left", "→", "right")
	// hintKeyNames maps the names hint labels use to key names.
	hintKeyNames = map[string]string{
		"←": "left", "→": "right", "↑": "up", "↓": "down",
		"bksp": "backspace", "del": "delete", "pgdn": "pgdown",
	}
)

// arrows returns s with its arrow keys as glyphs or as words; s is only key
// names, so whole words are safe to change, except a mouse button's (left
// click).
func (h KeyHints) arrows(s string) string {
	if !h.Arrows {
		return arrowNames.Replace(s)
	}
	var out strings.Builder
	last := 0
	for _, m := range arrowWord.FindAllStringIndex(s, -1) {
		if strings.HasPrefix(s[m[1]:], " click") {
			continue
		}
		out.WriteString(s[last:m[0]])
		out.WriteString(arrowGlyphs[s[m[0]:m[1]]])
		last = m[1]
	}
	out.WriteString(s[last:])
	return out.String()
}

// mods returns s with its modifier+key names as glyphs. An alt+ key becomes
// ⌃ only when hasCtrl reports its ctrl form is bound.
func (h KeyHints) mods(s string, hasCtrl func(ctrlKey string) bool) string {
	if !h.Mods {
		return s
	}
	return hintToken.ReplaceAllStringFunc(s, func(tok string) string {
		m := hintToken.FindStringSubmatch(tok)
		mods, k := strings.Split(strings.TrimSuffix(m[1], "+"), "+"), m[2]
		shift := slices.Contains(mods, "shift")
		ctrl := slices.Contains(mods, "ctrl")
		var out strings.Builder
		if slices.Contains(mods, "alt") && !ctrl {
			name := strings.ToLower(k)
			if n, ok := hintKeyNames[k]; ok {
				name = n
			}
			want := "ctrl+" + name
			if shift {
				want = "ctrl+shift+" + name
			}
			if ctrl = hasCtrl(want); !ctrl {
				out.WriteString("alt+")
			}
		}
		if ctrl {
			out.WriteString(ctrlGlyph)
		}
		if shift {
			out.WriteString(shiftGlyph)
		}
		out.WriteString(k)
		return out.String()
	})
}

// Label returns b's help key label as hints show it. An alt+ key gets ⌃
// only where b also binds the ctrl form; an alt-only key keeps alt+.
func (h KeyHints) Label(b key.Binding) string {
	keys := b.Keys()
	return h.mods(h.arrows(b.Help().Key), func(k string) bool { return slices.Contains(keys, k) })
}

// Bindings returns cols with each binding's help key label as hints show it
// (see Label); keys and descriptions are unchanged.
func (h KeyHints) Bindings(cols [][]key.Binding) [][]key.Binding {
	out := make([][]key.Binding, len(cols))
	for i, col := range cols {
		out[i] = make([]key.Binding, len(col))
		for j, b := range col {
			b.SetHelp(h.Label(b), b.Help().Desc)
			out[i][j] = b
		}
	}
	return out
}

// Text returns prose with its key names as hints show them. Arrows change
// only in a bracketed key ([up]) or a modifier+key (alt+left/right), so a
// plain "up" stays a word and "Settings → General" keeps its arrow. Every
// alt+ key it names must be a ctrl/alt/ctrl+alt group key, since prose has
// no binding to check.
func (h KeyHints) Text(s string) string {
	return h.mods(proseKey.ReplaceAllStringFunc(s, h.arrows), func(string) bool { return true })
}
