package enveditor

import (
	"slices"
	"strings"
)

// ParseEnv puts an .env file's content in the editor. defaultFunc returns the default
// value of a variable, and readOnlyVars are those that can't be changed.
func (m *Model) ParseEnv(content string, defaultFunc func(string) string, readOnlyVars []string) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	rawLines := strings.Split(content, "\n") // always ends with a blank line

	m.Reset()
	m.defaultFunc = defaultFunc
	m.value = make([][]rune, len(rawLines))
	m.lineMeta = make([]Line, len(rawLines))

	inUserDefined := false
	for i, raw := range rawLines {
		m.value[i] = []rune(raw)
		l := Line{InitialLine: raw, HadPrevLine: i > 0}
		if i > 0 {
			l.InitialPrevLine = rawLines[i-1]
		}

		trimmed := strings.TrimSpace(raw)
		key, _, isVariable := strings.Cut(trimmed, "=")
		key = strings.TrimSpace(key)
		switch {
		case strings.HasPrefix(trimmed, "#"), strings.HasPrefix(trimmed, "***"):
			l.ReadOnly, l.IsComment = true, true
			if strings.HasPrefix(trimmed, "###") && strings.Contains(trimmed, "(User Defined") {
				inUserDefined = true
			}
		case trimmed == "":
			l.IsUserDefined = inUserDefined
		case !isVariable:
			// Something the user has begun in their own section, else junk.
			l.IsUserDefined, l.ReadOnly = inUserDefined, !inUserDefined
		case slices.Contains(readOnlyVars, key):
			l.IsVariable, l.ReadOnly, l.IsInvalid = true, true, inUserDefined
		default:
			l.IsVariable, l.IsUserDefined = true, inUserDefined
			l.EditableStartCol = strings.Index(raw, "=") + 1
			if defaultFunc != nil {
				l.DefaultValue = strings.TrimSpace(defaultFunc(key))
			}
		}
		m.lineMeta[i] = l
	}
	m.GotoFirstEditable()
}

// ReformatEnv puts the lines in the order and with the headings that formatFunc gives
// them. Each variable keeps its markers, and lines that aren't variables yet go to the
// end.
//
// With preservePendingDeletes, lines marked for deletion stay so. Without (F5), they're
// gone, but for built-in variables, which come back with their defaults.
func (m *Model) ReformatEnv(defaultFunc func(string) string, readOnlyVars []string, preservePendingDeletes bool, formatFunc func([]string) []string) {
	// Where the cursor is: a variable's or a comment's line, else just the row.
	cursorRow, cursorCol := m.row, m.col
	cursorVar, cursorComment := m.rowVarName(m.row), ""
	if m.lineMeta[m.row].IsComment {
		cursorVar, cursorComment = "", strings.TrimSpace(string(m.value[m.row]))
	}

	// before has what's known of each variable: of the first of its lines, if it has more.
	before := make(map[string]Line)
	var lines []string
	// unfinished are the lines without a name and "=", that the formatter would drop.
	var unfinished [][]rune
	var unfinishedMeta []Line
	for i, meta := range m.lineMeta {
		name := m.rowVarName(i)
		switch {
		case meta.IsVariable && name != "":
			if _, known := before[name]; !known {
				before[name] = meta
			}
			if !meta.PendingDelete || preservePendingDeletes {
				lines = append(lines, string(m.value[i]))
			}
		case !meta.ReadOnly && strings.TrimSpace(string(m.value[i])) != "":
			unfinished = append(unfinished, m.value[i])
			unfinishedMeta = append(unfinishedMeta, meta)
		}
	}

	formatted := formatFunc(lines)
	if len(formatted) == 0 {
		return
	}
	m.ParseEnv(strings.Join(formatted, "\n"), defaultFunc, readOnlyVars)

	for i := range m.lineMeta {
		meta := &m.lineMeta[i]
		if !meta.IsVariable {
			continue
		}
		old, known := before[m.rowVarName(i)]
		if !known {
			// The template's: marked as added, but not as the user's.
			meta.InitialLine = ""
			continue
		}
		meta.InitialLine = old.InitialLine
		meta.InitialPrevLine, meta.HadPrevLine = old.InitialPrevLine, old.HadPrevLine
		meta.DirectlyMoved = old.DirectlyMoved
		if !old.PendingDelete {
			meta.IsNewLine = old.IsNewLine
		} else if preservePendingDeletes {
			meta.IsNewLine, meta.PendingDelete, meta.ReadOnly = old.IsNewLine, true, true
		}
		// Otherwise the template has put a deleted variable back: a change, not a new line.
	}
	m.value = append(m.value, unfinished...)
	m.lineMeta = append(m.lineMeta, unfinishedMeta...)

	m.row = min(cursorRow, len(m.value)-1)
	if row := m.findVar(cursorVar, nil); row >= 0 {
		m.row = row
	} else if cursorComment != "" {
		// Only a comment that's there once says where the cursor was.
		isIt := func(l []rune) bool { return strings.TrimSpace(string(l)) == cursorComment }
		if first := slices.IndexFunc(m.value, isIt); first >= 0 && !slices.ContainsFunc(m.value[first+1:], isIt) {
			m.row = first
		}
	}
	m.col = min(cursorCol, len(m.value[m.row]))
	m.InvalidateCache()
}
