package appenv

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Get returns the value of the variable from the file.
// Logic mirrors env_get.sh:
// 1. Reads the file.
// 2. Finds the line definition.
// 3. Parses the value respecting quotes and comments.
func Get(key, file string) (string, error) {
	literal, err := GetLiteral(key, file)
	if err != nil {
		return "", err
	}
	return ParseValue(literal), nil
}

// ParseValue returns the value in a .env line's literal (everything after its
// first =), ending where Compose ends it: a quoted value at its closing quote,
// or an unquoted one at an inline comment, with whitespace trimmed (including
// a CRLF line's carriage return). Backslashes are kept as written.
func ParseValue(literal string) string {
	val := strings.TrimLeftFunc(literal, unicode.IsSpace)

	// 1. Quoted string, up to its closing quote
	if len(val) >= 2 {
		quote := val[0]
		if quote == '"' || quote == '\'' {
			if end := closingQuote(val, quote); end > 0 {
				return val[1:end]
			}
		}
	}

	// 2. Unquoted value: matches until " #" (space + hash) or end of string.
	// "#Value" is returned as-is (not treated as a comment); "Value #Comment"
	// becomes "Value"; "Value#NotAComment" is unchanged (no preceding space).

	if idx := strings.Index(val, " #"); idx != -1 {
		return strings.TrimRightFunc(val[:idx], unicode.IsSpace)
	}

	// No comment found, return trimmed space from right
	return strings.TrimRightFunc(val, unicode.IsSpace)
}

// GetLine returns the first line of file that sets the variable, "" if none does.
// It mirrors env_get_line.sh.
func GetLine(name, file string) (string, error) {
	lines, err := ReadLines(file)
	for _, line := range lines {
		if key, _, _ := lineVar(line); key == name {
			return line, nil
		}
	}
	return "", err
}

// FindMatchingKeys returns the names of the variables in file that the regular
// expression pattern matches as a whole, as "OLD_A|OLD_B".
func FindMatchingKeys(pattern, file string) ([]string, error) {
	re, err := regexp.Compile(`^(?:` + pattern + `)$`)
	if err != nil {
		return nil, err
	}
	lines, err := ReadLines(file)
	var names []string
	for _, line := range lines {
		if name, _, ok := lineVar(line); ok && re.MatchString(name) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, err
}

// GetLiteral returns the raw value part (RHS) of the variable definition.
// Mirrors env_get_literal.sh: returns line content after first '='.
func GetLiteral(key, file string) (string, error) {
	line, err := GetLine(key, file)
	_, literal, _ := lineVar(line)
	return literal, err
}

// closingQuote returns the index of the quote that closes the quoted value val
// starts with, or -1: the next matching quote a backslash doesn't escape, as
// Compose's .env parser finds it. A backslash escapes the character after it,
// so in 'C:\\' the last quote closes the value. A quote in a comment after the
// value, as in "'hotio' # it's", isn't the closing one.
func closingQuote(val string, quote byte) int {
	escaped := false
	for i := 1; i < len(val); i++ {
		switch {
		case escaped:
			escaped = false
		case val[i] == '\\':
			escaped = true
		case val[i] == quote:
			return i
		}
	}
	return -1
}
