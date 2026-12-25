package basicterm

import "strings"

// rare are the characters in substitutes that console fonts usually don't have.
const rare = "▀▄▌▐▓▁▔❮❯✓⚠↺⇧⌃□▥▤◢◣◥◤"

// substitutes holds what to show for a character that isn't in a Linux
// console's font, the best first.
var substitutes = map[rune]string{
	'▀': "▒#", '▄': "▒#", '▌': "▒#", '▐': "▒#", '▓': "▒#", '▒': "#", '░': ":", '█': "#",
	'▁': "_", '▔': "¯-",
	'❮': "«<", '❯': "»>", '✓': "√x", '⚠': "!", '•': "*", '≡': "=", '×': "x",
	'↺': "R", '⇧': "↑^", '⌃': "^", '□': "+", '▥': "|", '▤': "-",
	'▲': "^", '▴': "^", '▼': "v", '▾': "v", '◀': "<", '◂': "<", '▶': ">", '▸': ">",
	'◢': "┌+", '◣': "┐+", '◥': "└+", '◤': "┘+",
	'━': "─-", '┃': "│|", '┏': "┌+", '┓': "┐+", '┗': "└+", '┛': "┘+", '┠': "├+", '┨': "┤+", '┣': "├+", '┫': "┤+",
	'╭': "┌+", '╮': "┐+", '╰': "└+", '╯': "┘+",
	'─': "-", '│': "|", '┌': "+", '┐': "+", '└': "+", '┘': "+", '├': "+", '┤': "+", '┬': "+", '┴': "+", '┼': "+",
}

// spinners are the characters of the spinners, in the order they turn, and
// plainSpinner those that stand in for them.
var spinners = []string{"⣷⣯⣟⡿⢿⣻⣽⣾", "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"}

const plainSpinner = `|/-\`

func isBraille(r rune) bool { return r >= 0x2800 && r <= 0x28ff }

// shows reports whether a Linux console can show r.
func (t terminal) shows(r rune) bool {
	if t.font != nil {
		return t.font[r]
	}
	return !isBraille(r) && !strings.ContainsRune(rare, r)
}

// glyph returns what a Linux console shows for r.
func (t terminal) glyph(r rune) rune {
	if t.shows(r) {
		return r
	}
	if isBraille(r) {
		for _, s := range spinners {
			for i, frame := range []rune(s) {
				if frame == r {
					return rune(plainSpinner[i%len(plainSpinner)])
				}
			}
		}
		return t.glyph('▓')
	}
	for _, c := range substitutes[r] {
		if c <= '~' || t.shows(c) {
			return c
		}
	}
	return r
}
