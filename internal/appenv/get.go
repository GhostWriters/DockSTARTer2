package appenv

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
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

// GetLine returns the full line containing the variable definition.
// Mirrors env_get_line.sh.
func GetLine(key, file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	defer f.Close()

	// Regex to match variable definition: ^\s*KEY\s*=
	re := regexp.MustCompile(fmt.Sprintf(`^\s*%s\s*=`, regexp.QuoteMeta(key)))

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if re.MatchString(line) {
			return line, nil
		}
	}
	return "", scanner.Err()
}

// GetLineRegex returns all lines matching the variable key regex.
// Mirrors env_get_line_regex.sh.
func GetLineRegex(keyRegex, file string) ([]string, error) {
	var lines []string
	f, err := os.Open(file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	re := regexp.MustCompile(fmt.Sprintf(`^\s*(%s)\s*=`, keyRegex))

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if re.MatchString(line) {
			lines = append(lines, line)
		}
	}
	return lines, scanner.Err()
}

// FindMatchingKeys returns the actual variable names in file whose key matches
// keyRegex. Mirrors env_migrate.sh's `grep -o -P "^\s*\K${FromVar}(?=\s*=)"` --
// keyRegex can be a real regex (e.g. an alternation like "OLD_A|OLD_B") and
// every distinct matching key found is returned, not just the first.
func FindMatchingKeys(keyRegex, file string) ([]string, error) {
	var keys []string
	f, err := os.Open(file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	re, err := regexp.Compile(fmt.Sprintf(`^\s*(%s)\s*=`, keyRegex))
	if err != nil {
		return nil, err
	}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if m := re.FindStringSubmatch(scanner.Text()); m != nil {
			keys = append(keys, m[1])
		}
	}
	return keys, scanner.Err()
}

// GetLiteral returns the raw value part (RHS) of the variable definition.
// Mirrors env_get_literal.sh: returns line content after first '='.
func GetLiteral(key, file string) (string, error) {
	line, err := GetLine(key, file)
	if err != nil || line == "" {
		return "", err
	}
	parts := strings.SplitN(line, "=", 2)
	if len(parts) == 2 {
		return parts[1], nil
	}
	return "", nil
}

// GetLineNumber returns the line number of the variable definition.
func GetLineNumber(key, file string) (int, error) {
	f, err := os.Open(file)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	defer f.Close()

	// Regex to match variable definition: ^\s*KEY\s*=
	re := regexp.MustCompile(fmt.Sprintf(`^\s*%s\s*=`, regexp.QuoteMeta(key)))

	lineNum := 0
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		lineNum++
		if re.MatchString(scanner.Text()) {
			return lineNum, nil
		}
	}
	return 0, scanner.Err()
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
