package console

import "strings"

// wordJoiner is U+2060, invisible and zero width.
const wordJoiner = "\u2060"

var (
	// literalReplacer puts a word joiner between the braces of each tag opener,
	// which semstyle then never reads as a tag.
	literalReplacer = strings.NewReplacer("{{[", "{"+wordJoiner+"{[", "{{|", "{"+wordJoiner+"{|")
	// unliteralReplacer takes the word joiners back out.
	unliteralReplacer = strings.NewReplacer("{"+wordJoiner+"{[", "{{[", "{"+wordJoiner+"{|", "{{|")
)

// Literal returns s to put inside styled text, shown as it is however many times
// it's rendered: tag-shaped text in it isn't read as a tag.
func Literal(s string) string { return literalReplacer.Replace(s) }

// Unliteral undoes Literal, for text past its last rendering (the log file,
// terminal and redirected output), so it holds what was written.
func Unliteral(s string) string { return unliteralReplacer.Replace(s) }
