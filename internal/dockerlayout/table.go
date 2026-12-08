package dockerlayout

import (
	"strings"
	"unicode/utf8"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/strutil"
)

const (
	// TableStatusW is a table's status cell width: a line's marker and status, without
	// its indent or the gutter after the status.
	TableStatusW = SectionHeaderIndent - GlobalIndentW - SectionStatusGutterW
	// TableFrameW is a row's columns besides its detail and timer: the status cell,
	// the borders and the timer's padding.
	TableFrameW = TableStatusW + 6
)

// TableChars is the box-drawing characters of the line characters setting.
type TableChars struct {
	H, V, TopLeft, TopRight, BottomLeft, BottomRight, TopJoin, BottomJoin, LeftJoin, RightJoin, Cross string
}

// TableCharsFor returns the box-drawing characters, or ASCII ones when ascii is set.
func TableCharsFor(ascii bool) TableChars {
	if ascii {
		return TableChars{"-", "|", "+", "+", "+", "+", "+", "+", "+", "+", "+"}
	}
	return TableChars{"─", "│", "┌", "┐", "└", "┘", "┬", "┴", "├", "┤", "┼"}
}

// TableRow is a row's status, detail and timer cells, as tag strings. Rule follows the
// detail with a rule to the cell's edge; Timer is styled and right-aligned already.
type TableRow struct {
	Status, Detail, Timer string
	Rule                  bool
}

// Table is a Docker display's table: heading rows spanning the status and detail cells,
// the rows, and footer rows spanning those cells. DetailW and TimerW are the cells'
// widths; Rule returns a ruled row's fill, a space then a rule w wide in all.
type Table struct {
	Chars        TableChars
	Heading      []string
	HeadingTimer string // the first heading row's timer
	Rows         []TableRow
	Footer       []string
	DetailW      int
	TimerW       int
	Rule         func(w int) string
}

// TableTextW returns s's visible width, its tags, ANSI codes and word joiners
// (console.Literal's, zero width) left out.
func TableTextW(s string) int {
	plain := semstyle.ToPlain(s)
	return utf8.RuneCountInString(plain) - strings.Count(plain, string(rune(0x2060)))
}

// Lines returns the table's lines, as tag strings. The status and detail cells have no
// padding beside their borders.
func (t Table) Lines() []string {
	c := t.Chars
	border := func(s string) string { return "{{|DockerBorder|}}" + s + "{{[-]}}" }
	rule := func(n int) string { return strutil.Repeat(c.H, n) }
	pad := func(s string, w int) string { return s + strutil.Repeat(" ", max(w-TableTextW(s), 0)) }
	blankTimer := strutil.Repeat(" ", t.TimerW)
	spanW := TableStatusW + 1 + t.DetailW
	timerRule := rule(t.TimerW + 2)
	spanRow := func(s, timer string) string {
		return border(c.V) + pad(s, spanW) + border(c.V) + " " + timer + " " + border(c.V)
	}

	var out []string
	if len(t.Heading) > 0 {
		out = append(out, border(c.TopLeft+rule(spanW)+c.TopJoin+timerRule+c.TopRight))
		for i, h := range t.Heading {
			timer := blankTimer
			if i == 0 && t.HeadingTimer != "" {
				timer = t.HeadingTimer
			}
			out = append(out, spanRow(h, timer))
		}
		if len(t.Rows) == 0 {
			if len(t.Footer) > 0 {
				out = append(out, border(c.LeftJoin+rule(spanW)+c.Cross+timerRule+c.RightJoin))
				for _, f := range t.Footer {
					out = append(out, spanRow(f, blankTimer))
				}
			}
			return append(out, border(c.BottomLeft+rule(spanW)+c.BottomJoin+timerRule+c.BottomRight))
		}
		out = append(out, border(c.LeftJoin+rule(TableStatusW)+c.TopJoin+rule(t.DetailW)+c.Cross+timerRule+c.RightJoin))
	} else {
		out = append(out, border(c.TopLeft+rule(TableStatusW)+c.TopJoin+rule(t.DetailW)+c.TopJoin+timerRule+c.TopRight))
	}
	for _, r := range t.Rows {
		detail := r.Detail
		if r.Rule && t.Rule != nil {
			detail += t.Rule(t.DetailW - TableTextW(detail))
		}
		timer := r.Timer
		if timer == "" {
			timer = blankTimer
		}
		out = append(out, border(c.V)+pad(r.Status, TableStatusW)+border(c.V)+pad(detail, t.DetailW)+border(c.V)+" "+timer+" "+border(c.V))
	}
	if len(t.Footer) > 0 {
		out = append(out, border(c.LeftJoin+rule(TableStatusW)+c.BottomJoin+rule(t.DetailW)+c.Cross+timerRule+c.RightJoin))
		for _, f := range t.Footer {
			out = append(out, spanRow(f, blankTimer))
		}
		return append(out, border(c.BottomLeft+rule(spanW)+c.BottomJoin+timerRule+c.BottomRight))
	}
	return append(out, border(c.BottomLeft+rule(TableStatusW)+c.BottomJoin+rule(t.DetailW)+c.BottomJoin+timerRule+c.BottomRight))
}

// WrapTableHeading wraps a heading into rows of at most width columns, breaking after
// the commas between its counts (never inside brackets), each later row starting
// under the first count. A count wider than a row stays whole.
func WrapTableHeading(s string, width int) []string {
	if TableTextW(s) <= width {
		return []string{s}
	}
	// The pieces end after each top-level ", "; indent is the column after ": ".
	var pieces []string
	indent, col, depth, start := -1, 0, 0, 0
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "{{") {
			if j := strings.Index(s[i+2:], "}}"); j >= 0 {
				i += j + 4
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ' ' && i > 0 && depth == 0:
			if prev := semstyle.ToPlain(s[:i]); strings.HasSuffix(prev, ",") {
				pieces = append(pieces, s[start:i])
				start = i + size
			} else if indent < 0 && strings.HasSuffix(prev, ":") {
				indent = col + 1
			}
		}
		i += size
		col++
	}
	pieces = append(pieces, s[start:])
	indent = max(indent, 0)

	var rows []string
	row := pieces[0]
	for _, piece := range pieces[1:] {
		if TableTextW(row)+1+TableTextW(piece) <= width {
			row += " " + piece
			continue
		}
		rows = append(rows, row)
		row = strutil.Repeat(" ", indent) + piece
	}
	return append(rows, row)
}
