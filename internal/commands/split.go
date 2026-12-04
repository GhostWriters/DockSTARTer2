package commands

import (
	"errors"
	"strings"
	"unicode"
)

// ErrUnclosedQuote is SplitLine's error for a quote with no closing one.
var ErrUnclosedQuote = errors.New("unclosed quote")

// SplitLine splits a typed command line into words as a shell would, without
// expanding anything: whitespace separates words; '...' keeps everything as it is;
// "..." keeps everything but \" and \\, which give " and \; outside quotes a
// backslash keeps the next character as it is. Quotes join with what touches them,
// so --env-set=A,"x y" is one word, and "" is an empty word.
func SplitLine(s string) ([]string, error) {
	var words []string
	var word strings.Builder
	inWord := false
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case unicode.IsSpace(r):
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		case r == '\'':
			inWord = true
			end := i + 1
			for end < len(runes) && runes[end] != '\'' {
				end++
			}
			if end == len(runes) {
				return nil, ErrUnclosedQuote
			}
			word.WriteString(string(runes[i+1 : end]))
			i = end
		case r == '"':
			inWord = true
			i++
			for ; i < len(runes) && runes[i] != '"'; i++ {
				if runes[i] == '\\' && i+1 < len(runes) && (runes[i+1] == '"' || runes[i+1] == '\\') {
					i++
				}
				word.WriteRune(runes[i])
			}
			if i == len(runes) {
				return nil, ErrUnclosedQuote
			}
		case r == '\\' && i+1 < len(runes):
			inWord = true
			i++
			word.WriteRune(runes[i])
		default:
			inWord = true
			word.WriteRune(r)
		}
	}
	if inWord {
		words = append(words, word.String())
	}
	return words, nil
}

// QuoteWord returns word as a command echo shows it: in double quotes, with " and \
// escaped, if it's empty or has whitespace, a quote or a backslash, so SplitLine
// reads it back as the same word.
func QuoteWord(word string) string {
	if word != "" && !strings.ContainsAny(word, " \t\n\"'\\") {
		return word
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(word) + `"`
}
