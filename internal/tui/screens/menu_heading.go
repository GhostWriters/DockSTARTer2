package screens

import (
	"fmt"
	"strings"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// MenuHeadingParams holds data for FormatMenuHeading.
// Mirrors the bash menu_heading.sh argument semantics, but with typed fields
// instead of the bash :AppName / AppName: string conventions.
type MenuHeadingParams struct {
	// Application block (omitted when AppName is empty)
	AppName           string
	AppDescription    string // Word-wrapped to contentWidth - labelW
	AppIsDeprecated   bool
	AppIsDisabled     bool
	AppIsUserDefined  bool
	AppIsUserTemplate bool

	// File line (omitted when FilePath is empty)
	FilePath string

	// Variable line (omitted when VarName is empty)
	VarName          string
	VarIsUserDefined bool

	// Value lines (omitted when empty)
	OriginalValue string
	CurrentValue  string
}

// menuLabelW is the fixed label column width — the maximum across ALL possible
// labels ("Original Value: " = 16). Using a constant keeps values aligned at the
// same column regardless of which fields are shown, so headings remain visually
// stable when navigating between screens (matches bash menu_heading.sh behavior).
const menuLabelW = 16

// FormatMenuHeading returns the heading of the help and of dialogs about a variable, with
// style tags, its description wrapped to contentWidth. The last of its lines about the
// app, file, variable, original and current value gets HeadingValue, the others Heading,
// as in DS1's menu_heading.sh.
func FormatMenuHeading(p MenuHeadingParams, contentWidth int) string {
	labelW := menuLabelW

	label := func(s string) string { return fmt.Sprintf("%*s", labelW, s) }
	indent := strutil.Repeat(" ", labelW)

	// Determine which field is "primary" (HeadingValue).
	// Priority order matches bash: CurrentValue first, AppName last.
	primaryField := ""
	switch {
	case p.CurrentValue != "":
		primaryField = "CurrentValue"
	case p.OriginalValue != "":
		primaryField = "OriginalValue"
	case p.VarName != "":
		primaryField = "VarName"
	case p.FilePath != "":
		primaryField = "FilePath"
	default:
		primaryField = "AppName"
	}

	colorFor := func(field string) string {
		if field == primaryField {
			return "{{|HeadingValue|}}"
		}
		return "{{|Heading|}}"
	}

	var sb strings.Builder

	// Application block
	if p.AppName != "" {
		sb.WriteString(label("Application: "))
		sb.WriteString(colorFor("AppName"))
		sb.WriteString(p.AppName)
		sb.WriteString("{{[-]}}")
		// Mutually exclusive, same order as appenv/format.go's file-comment
		// heading: User Defined (no template at all) wins outright; only
		// once that's ruled out do User Template/Deprecated/Disabled apply.
		if p.AppIsUserDefined {
			sb.WriteString(" {{|HeadingTag|}}(User Defined){{[-]}}")
		} else {
			if p.AppIsUserTemplate {
				sb.WriteString(" {{|HeadingTag|}}(User Template){{[-]}}")
			}
			if p.AppIsDeprecated {
				sb.WriteString(" {{|HeadingTag|}}[*DEPRECATED*]{{[-]}}")
			}
			if p.AppIsDisabled {
				sb.WriteString(" {{|HeadingTag|}}(Disabled){{[-]}}")
			}
		}
		sb.WriteString("\n")

		if p.AppDescription != "" {
			valueW := contentWidth - labelW
			if valueW < 10 {
				valueW = 10
			}
			for _, dl := range strutil.Wrap(p.AppDescription, valueW) {
				sb.WriteString(indent)
				sb.WriteString("{{|HeadingAppDescription|}}")
				sb.WriteString(dl)
				sb.WriteString("{{[-]}}\n")
			}
		}
		sb.WriteString("\n")
	}

	// File line
	if p.FilePath != "" {
		sb.WriteString(label("File: "))
		sb.WriteString(colorFor("FilePath"))
		sb.WriteString(console.Literal(p.FilePath))
		sb.WriteString("{{[-]}}\n")
	}

	// Variable line
	if p.VarName != "" {
		sb.WriteString(label("Variable: "))
		sb.WriteString(colorFor("VarName"))
		sb.WriteString(p.VarName)
		sb.WriteString("{{[-]}}")
		if p.VarIsUserDefined {
			sb.WriteString(" {{|HeadingTag|}}(User Defined){{[-]}}")
		}
		sb.WriteString("\n")
	}

	// Original Value
	if p.OriginalValue != "" {
		sb.WriteString("\n")
		sb.WriteString(label("Original Value: "))
		sb.WriteString(colorFor("OriginalValue"))
		sb.WriteString(console.Literal(p.OriginalValue))
		sb.WriteString("{{[-]}}\n")
	}

	// Current Value
	if p.CurrentValue != "" {
		sb.WriteString(label("Current Value: "))
		sb.WriteString(colorFor("CurrentValue"))
		sb.WriteString(console.Literal(p.CurrentValue))
		sb.WriteString("{{[-]}}\n")
	}

	return strings.TrimRight(sb.String(), "\n")
}

// renderMenuHeading returns the heading as a dialog draws it, width wide.
func renderMenuHeading(p MenuHeadingParams, width int, ctx displayengine.StyleContext) string {
	const padX = 2
	return ctx.Dialog.Padding(1, padX).Width(width).Render(theme.ToANSI(FormatMenuHeading(p, width-2*padX), ""))
}
