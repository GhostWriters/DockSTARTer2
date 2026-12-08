package compose

import (
	"strings"
	"unicode/utf8"

	"DockSTARTer2/internal/dockerlayout"
	"DockSTARTer2/internal/strutil"
)

const (
	tableStatusW = dockerlayout.TableStatusW
	// tableExtraW is the columns buildLines takes off the width its lines fit: -1, as
	// the lines' rooms leave out the summary indent, margin and gutter (6), which the
	// table doesn't use, and its borders and timer padding add 5.
	tableExtraW = -1
)

// tableLines returns the summary and lines in a table: the summary as heading rows
// spanning the status and detail cells (dockerlayout.WrapTableHeading), then each
// line's status, detail and timer cells, closed by a bottom border. The detail cell
// only widens during a run, so the borders don't move as lines come and go, unless
// the output narrows past it.
func (p *consoleEventProcessor) tableLines(summary string, lines []string, timers []timerEntry) []string {
	plainW := dockerlayout.TableTextW
	unindent := func(s string) string { _, rest := splitAtColumn(s, globalIndentW); return rest }

	timerStrs, timerW := p.timerStrings(timers)
	rows := make([]dockerlayout.TableRow, len(lines))
	detailW := 0
	for i, line := range lines {
		var status, rest string
		status, rest = splitAtColumn(unindent(line), tableStatusW)
		// Drop the gutter, keeping any tag beside it.
		gutter, detail := splitAtColumn(rest, sectionStatusGutterW)
		// Trailing spaces, padding a line out to a column it has nothing in, would
		// widen the cell.
		rows[i] = dockerlayout.TableRow{Status: status, Detail: trimTrailingSpaces(strings.Replace(gutter, " ", "", 1) + detail), Rule: timers[i].rule}
		w := plainW(rows[i].Detail)
		if timers[i].rule {
			w += 1 + minRuleW
		}
		detailW = max(detailW, w)
		if timers[i].task != nil {
			s := timerStrs[i]
			rows[i].Timer = timerStyleTag(timers[i].style) + strutil.Repeat(" ", timerW-len(s)) + s + "{{[-]}}"
		}
	}
	room := p.buildW - timerW - dockerlayout.TableFrameW
	// The heading spans both cells and the border between, wrapping to the wider of
	// the room and the lines.
	var heading []string
	if summary != "" {
		heading = dockerlayout.WrapTableHeading(unindent(summary), max(detailW, room)+tableStatusW+1)
	}
	for _, h := range heading {
		detailW = max(detailW, plainW(h)-tableStatusW-1)
	}
	detailW = max(detailW, min(p.tableLineW, room))
	p.tableLineW = detailW
	p.maxLineWidth = tableStatusW + detailW

	t := dockerlayout.Table{
		Chars:   dockerlayout.TableCharsFor(p.asciiMode),
		Heading: heading,
		Rows:    rows,
		DetailW: detailW,
		TimerW:  timerW,
		Rule:    p.headingRule,
	}
	if !p.startTime.IsZero() {
		t.HeadingTimer = p.summaryTimer()
	}
	return t.Lines()
}

// trimTrailingSpaces returns a tag string without its trailing spaces, keeping the
// tags among them.
func trimTrailingSpaces(s string) string {
	tags := ""
	for {
		if t := strings.TrimRight(s, " "); t != s {
			s = t
			continue
		}
		if strings.HasSuffix(s, "}}") {
			if i := strings.LastIndex(s, "{{"); i >= 0 {
				s, tags = s[:i], s[i:]+tags
				continue
			}
		}
		return s + tags
	}
}

// splitAtColumn splits a tag string at visible column col, a tag at the split going
// to the second part.
func splitAtColumn(s string, col int) (string, string) {
	n := 0
	for i := 0; i < len(s); {
		if n == col {
			return s[:i], s[i:]
		}
		if strings.HasPrefix(s[i:], "{{") {
			if j := strings.Index(s[i+2:], "}}"); j >= 0 {
				i += j + 4
				continue
			}
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
		n++
	}
	return s, ""
}
