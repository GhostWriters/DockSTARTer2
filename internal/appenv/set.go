package appenv

import (
	"context"
	"errors"
	"strings"
)

// Set sets the variable to value in file, quoted. If the file has it more than once, only
// the first of its lines stays.
func Set(ctx context.Context, name, value, file string) error {
	return SetLiteral(ctx, name, quoteValue(value), file)
}

// SetLiteral is Set for a value written as it goes into the file, with its quotes.
func SetLiteral(ctx context.Context, name, literal, file string) error {
	if strings.ContainsAny(literal, "\r\n") {
		return errors.New("a value can't have line breaks")
	}
	return editLines(ctx, file, func(lines []string) []string { return setLine(lines, name, literal) })
}

// quoteValue returns value as Compose has to find it in a .env file. In single quotes
// nothing but a \' means something else. Double quotes read better with an apostrophe in
// it, if there's nothing that would mean something in those.
func quoteValue(value string) string {
	switch {
	case strings.HasSuffix(value, `\`):
		// It would take the quote after it for part of the value, unless there's none.
		if !strings.ContainsAny(value, " \t\"'$#") {
			return value
		}
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`).Replace(value) + `"`
	case !strings.Contains(value, "'"):
		return "'" + value + "'"
	case !strings.ContainsAny(value, "\"\\$"):
		return `"` + value + `"`
	default:
		return "'" + strings.ReplaceAll(value, "'", `\'`) + "'"
	}
}
