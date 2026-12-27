package classic

import (
	"fmt"

	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/strutil"
)

// aeLabelsWidth is the width of both column labels and the dash between them.
const aeLabelsWidth = (len(ColAddLabel) + 2) + 1 + (len(ColEnableLabel) + 2)

// aeColumnLabel renders a column header label, with focus indicators when its
// column has focus.
func aeColumnLabel(label string, targetCol, activeCol CheckboxColumn, focused bool, ctx StyleContext, borderStyle lipgloss.Style) string {
	if !focused || activeCol != targetCol {
		return RenderThemeText(" {{|TitleCheckbox|}}"+label+"{{[-]}} ", borderStyle)
	}
	l, r := ">", "<"
	if ctx.LineCharacters {
		l, r = "▸", "◂"
	}
	return RenderThemeText("{{|TitleFocusIndicator|}}"+l+"{{[-]}}{{|TitleCheckboxFocused|}}"+label+"{{[-]}}{{|TitleFocusIndicator|}}"+r+"{{[-]}}", borderStyle)
}

// aeColumnLabels renders both labels, each centered over its checkbox, with line between
// them.
func aeColumnLabels(activeCol CheckboxColumn, focused bool, line string, ctx StyleContext, borderStyle lipgloss.Style) string {
	return aeColumnLabel(ColAddLabel, ColAdd, activeCol, focused, ctx, borderStyle) +
		borderStyle.Render(line) +
		aeColumnLabel(ColEnableLabel, ColEnable, activeCol, focused, ctx, borderStyle)
}

// BuildAETopBorder returns the top border of App Select's list or of an instance list,
// with the column labels. prefixDashes is the number of dashes between the left corner and
// the first label.
//
//	│ g0 g1 [add 3] [aeColumnGap] [enable 3] [aeEnableTrail] [expand 3] [1] AppName
//	╭─▸Add◂─ Enable ────────────────────────╮
func BuildAETopBorder(totalWidth int, prefixDashes int, focused bool, activeCol CheckboxColumn, ctx StyleContext) string {
	border := roundedBorder(ctx.LineCharacters, focused)
	style := ctx.lightEdge()
	rest := max(totalWidth-(2+prefixDashes+aeLabelsWidth), 0)
	return style.Render(border.TopLeft+strutil.Repeat(border.Top, prefixDashes)) +
		aeColumnLabels(activeCol, focused, border.Top, ctx, style) +
		style.Render(strutil.Repeat(border.Top, rest)+border.TopRight)
}

// BuildAEBottomBorder returns the bottom border that goes with BuildAETopBorder, with the
// scroll percent at its right unless scrollPct is negative.
func BuildAEBottomBorder(totalWidth int, prefixDashes int, focused bool, activeCol CheckboxColumn, scrollPct float64, ctx StyleContext) string {
	border := roundedBorder(ctx.LineCharacters, focused)
	style := ctx.darkEdge()
	tail := style.Render(border.BottomRight)
	if scrollPct >= 0 {
		tail = bottomBorderTail(border, style, focused, scrollPercentLabel(scrollPct), 1, ctx)
	}
	rest := max(totalWidth-(1+prefixDashes+aeLabelsWidth)-lipgloss.Width(tail), 0)
	return style.Render(border.BottomLeft+strutil.Repeat(border.Bottom, prefixDashes)) +
		aeColumnLabels(activeCol, focused, border.Bottom, ctx, style) +
		style.Render(strutil.Repeat(border.Bottom, rest)) + tail
}

// scrollPercentLabel returns how a bottom border shows the scroll position pct, 0 to 1.
func scrollPercentLabel(pct float64) string {
	return fmt.Sprintf("%3d%%", int(pct*100))
}

// bottomBorderTail returns the right end of a bottom border: label between tees, dashes
// more of the border's line and the corner.
func bottomBorderTail(border lipgloss.Border, style lipgloss.Style, focused bool, label string, dashes int, ctx StyleContext) string {
	left, right := borderTees(ctx.LineCharacters, focused)
	return style.Render(left) + ctx.PositionIndicator.Render(label) +
		style.Render(right+strutil.Repeat(border.Bottom, dashes)+border.BottomRight)
}

// BuildPlainBottomBorder returns the bottom border of a box inside a dialog.
func BuildPlainBottomBorder(totalWidth int, focused bool, ctx StyleContext) string {
	border := roundedBorder(ctx.LineCharacters, focused)
	return ctx.darkEdge().Render(border.BottomLeft + strutil.Repeat(border.Bottom, max(totalWidth-2, 0)) + border.BottomRight)
}

// BuildScrollPercentBottomBorder is BuildPlainBottomBorder with the scroll position
// scrollPct, 0 to 1, at its right, for a box that has a scrollbar. totalWidth includes the
// side borders.
func BuildScrollPercentBottomBorder(totalWidth int, scrollPct float64, focused bool, ctx StyleContext) string {
	border := roundedBorder(ctx.LineCharacters, focused)
	style := ctx.darkEdge()
	label := scrollPercentLabel(scrollPct)
	// The corners, the tees and the label come first in a narrow box.
	room := max(totalWidth-lipgloss.Width(label)-4, 0)
	dashes := min(2, room)
	return style.Render(border.BottomLeft+strutil.Repeat(border.Bottom, room-dashes)) +
		bottomBorderTail(border, style, focused, label, dashes, ctx)
}

// LabeledBottomBorderSpan returns the columns, from the box's left edge, of
// the left label BuildDualLabelBottomBorderCtx draws with its tees: after the
// corner and one border character, the label's width plus a tee on each side.
func LabeledBottomBorderSpan(label string) (x, width int) {
	return 2, lipgloss.Width(label) + 2
}

// BuildDualLabelBottomBorderCtx returns the bottom border of a box with a label at its left
// (such as INS or OVR, see LabeledBottomBorderSpan) and one at its right (such as the scroll
// percent), each left out when empty. totalWidth includes the side borders.
func BuildDualLabelBottomBorderCtx(totalWidth int, leftLabel, rightLabel string, focused bool, ctx StyleContext) string {
	border := ctx.innerBorder(focused)
	style := ctx.darkEdge()

	head := style.Render(border.BottomLeft + border.Bottom)
	if leftLabel != "" {
		left, right := borderTees(ctx.LineCharacters, focused)
		head += style.Render(left) + ctx.TagKey.Bold(true).Render(leftLabel) + style.Render(right)
	}
	tail := style.Render(border.BottomRight)
	if rightLabel != "" {
		tail = bottomBorderTail(border, style, focused, rightLabel, 1, ctx)
	}
	rest := max(totalWidth-lipgloss.Width(head)-lipgloss.Width(tail), 0)
	return head + style.Render(strutil.Repeat(border.Bottom, rest)) + tail
}
