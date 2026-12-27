package console

import (
	"slices"
	"strings"

	"github.com/GhostWriters/semstyle"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/strutil"
)

// tableBorder is one of a table's horizontal lines.
type tableBorder struct{ left, middle, right string }

// TableLines draws a table: a row of headers, then the cells, row by row. lineChars
// draws its borders with unicode line characters.
func TableLines(headers, cells []string, lineChars bool) []string {
	cols := len(headers)
	if cols == 0 {
		return nil
	}

	rows := [][]string{make([]string, cols)}
	for i, header := range headers {
		rows[0][i] = "{{|UsageCommand|}}" + header + "{{[-]}}"
	}
	for row := range slices.Chunk(cells, cols) {
		rows = append(rows, append(slices.Clone(row), make([]string, cols-len(row))...))
	}
	width := func(cell string) int { return ansi.StringWidth(semstyle.ToPlain(cell)) }
	widths := make([]int, cols)
	for _, row := range rows {
		for i := range row {
			row[i] = strings.ReplaceAll(row[i], "\n", " ")
			widths[i] = max(widths[i], width(row[i]))
		}
	}

	horizontal, vertical := "-", "|"
	top, separator, bottom := tableBorder{"+", "-", "+"}, tableBorder{"|", "+", "|"}, tableBorder{"+", "-", "+"}
	if lineChars {
		horizontal, vertical = "─", "│"
		top, separator, bottom = tableBorder{"┌", "┬", "┐"}, tableBorder{"├", "┼", "┤"}, tableBorder{"└", "┴", "┘"}
	}
	border := func(b tableBorder) string {
		parts := make([]string, cols)
		for i, w := range widths {
			parts[i] = strutil.Repeat(horizontal, w+2)
		}
		return b.left + strings.Join(parts, b.middle) + b.right
	}

	lines := []string{border(top)}
	for i, row := range rows {
		line := vertical
		for k, cell := range row {
			line += " " + cell + strutil.Repeat(" ", widths[k]-width(cell)) + " " + vertical
		}
		lines = append(lines, line)
		if i == 0 {
			lines = append(lines, border(separator))
		}
	}
	return append(lines, border(bottom))
}
