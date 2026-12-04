package commands

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

const (
	// usageFallbackWidth is the terminal width usage wraps to without a terminal of
	// its own: redirected output, the log, a TUI session.
	usageFallbackWidth = 80
	// usageMaxTextWidth caps a description's text, so prose stays readable on a wide
	// terminal.
	usageMaxTextWidth = 100
	// usageTabWidth is the columns a tab takes, to the next tab stop.
	usageTabWidth = 8
)

// usageTermWidth returns the width usage wraps to: this process's terminal, or
// usageFallbackWidth without one or under the TUI, whose sessions have their own sizes.
var usageTermWidth = func() int {
	if console.IsTUIEnabled() {
		return usageFallbackWidth
	}
	if w, _, _ := console.GetTerminalSize(); w > 0 {
		return w
	}
	return usageFallbackWidth
}

// indentWidth returns the columns indent takes, each tab running to the next tab stop.
func indentWidth(indent string) int {
	col := 0
	for _, r := range indent {
		if r == '\t' {
			col += usageTabWidth - col%usageTabWidth
		} else {
			col++
		}
	}
	return col
}

// usageTextWidth returns the room for text after indent on a terminal termW wide,
// capped at usageMaxTextWidth.
func usageTextWidth(indent string, termW int) int {
	return max(min(termW-indentWidth(indent), usageMaxTextWidth), 20)
}

// paragraph word-wraps text (which may contain semstyle "{{|Tag|}}...{{[-]}}"
// markup) to the room usageTextWidth gives its indent on a terminal termW wide,
// and returns each resulting line prefixed with text's own leading indent ("\t"
// for a description, more for a hand-aligned line), so long prose stays
// indented instead of soft-wrapping unindented at the terminal's edge. A short
// text that already fits returns as a single line.
//
// Unlike strutil.WordWrapToSlice, this measures each word's *visible*
// width (via semstyle.StripTags) while keeping its tags intact in the
// output -- GetUsage's other callers (cmd/usage.go's ToANSI pass,
// logger.Display, parse.go's error path) all expect raw untranslated tags
// out of this function, so pre-converting to ANSI here (tempting, since
// lipgloss/x/ansi's Wordwrap already handles ANSI-aware measurement) would
// make this the only line in the whole file that skips the usual
// tags-in/ANSI-out pipeline, and risks a garbled double conversion or
// leftover escape codes wherever GetUsage's output ends up rendered plain.
func paragraph(text string, termW int) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	indent := text[:len(text)-len(strings.TrimLeft(text, " \t"))]
	if indent == "" {
		indent = "\t"
	}
	width := usageTextWidth(indent, termW)

	var lines []string
	currentLine := words[0]
	currentWidth := utf8.RuneCountInString(semstyle.StripTags(words[0]))
	for _, word := range words[1:] {
		wordWidth := utf8.RuneCountInString(semstyle.StripTags(word))
		if currentWidth+1+wordWidth > width {
			lines = append(lines, indent+currentLine)
			currentLine = word
			currentWidth = wordWidth
		} else {
			currentLine += " " + word
			currentWidth += 1 + wordWidth
		}
	}
	lines = append(lines, indent+currentLine)
	return lines
}

// PrintHelp prints usage information.
// If target is empty, prints global usage.
// If target is specified, prints usage for that specific flag/command.
func PrintHelp(ctx context.Context, target string) {
	logger.Display(ctx, GetUsage(target, false))
}

// GetUsage returns usage information as a string.
// If target is empty, returns global usage.
// If target is specified, returns usage for that specific flag/command.
func GetUsage(target string, noHeading bool) string {
	var sb strings.Builder
	termW := usageTermWidth()
	// printStr writes one entry's lines. Each description line (one tab, then
	// text) is a whole paragraph or list item, wrapped by paragraph(); write a
	// paragraph as one string and let it wrap. A hand-aligned line (extra
	// whitespace after the tab, e.g. the -M page list) is written as it is
	// while it fits, keeping its spacing, and wrapped at its own indent when it
	// doesn't. Header lines are written as they are.
	printStr := func(lines ...string) {
		for _, s := range lines {
			description := len(s) > 1 && s[0] == '\t'
			aligned := description && (s[1] == ' ' || s[1] == '\t')
			if description && (!aligned || utf8.RuneCountInString(semstyle.StripTags(s))-1 > usageTextWidth("\t", termW)) {
				for _, wrapped := range paragraph(s, termW) {
					sb.WriteString(wrapped + "\n")
				}
				continue
			}
			sb.WriteString(s + "\n")
		}
	}

	// Helper for header info
	appName := version.ApplicationName
	appCmd := version.CommandName

	// Track if we found a match for a specific target
	found := false

	// If target is empty, print intro
	if !noHeading {
		// Mimic the header section
		printStr(
			update.GetAppVersionDisplay(),
			update.GetTmplVersionDisplay(),
			update.GetComposeSdkVersionDisplay(),
			"",
			fmt.Sprintf("Usage: {{|UsageCommand|}}%s{{[-]}} [{{|UsageCommand|}}<Flags>{{[-]}}] [{{|UsageCommand|}}<Command>{{[-]}}] ...", appCmd),
			"",
			fmt.Sprintf("This is the main {{|ApplicationName|}}%s{{[-]}} application.", appName),
			"For regular usage you can run without providing any options.",
			"",
			"You may include multiple commands on the command-line, and they will be executed in",
			"the order given, only stopping on an error. Any flags included only apply to the",
			"following command, and get reset before the next command.",
			"",
			"Any command that takes a variable name, the variable will by default be looked for",
			"in the global '{{|UsageFile|}}.env{{[-]}}' file. If the variable name used is in form of '{{|UsageVar|}}app:var{{[-]}}', it",
			"will instead refer to the variable '{{|UsageVar|}}<var>{{[-]}}' in '{{|UsageFile|}}.env.app.<app>{{[-]}}'.  Some commands",
			"that take app names can use the form '{{|UsageApp|}}app:{{[-]}}' to refer to the same file.",
			"",
		)
		if target == "" {
			printStr(
				"Flags:",
				"",
			)
		}
	}

	// Flags section and Command section.
	showAll := target == ""
	tokens := usageTokens()
	section := usageFlags
	for _, e := range commandTable {
		if len(e.Lines) == 0 {
			continue
		}
		if showAll && !noHeading && e.Section != section {
			printStr("", usageHeadings[e.Section], "")
		}
		section = e.Section
		if !showAll {
			if !e.matches(target) {
				continue
			}
			found = true
		}
		for _, l := range e.Lines {
			printStr(tokens.Replace(l))
		}
	}

	if target != "" && !found {
		printStr(
			fmt.Sprintf("Unknown option '{{|UsageCommand|}}%s{{[-]}}'.", target),
		)
	}

	return strings.TrimRight(sb.String(), "\n")
}
