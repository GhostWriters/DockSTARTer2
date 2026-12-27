package classic

import (
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// TopBorderBoxBorder returns the border RenderTopBorderBoxCtx draws its top
// line with, so a caller can draw matching sides.
func TopBorderBoxBorder(focused bool, ctx StyleContext) lipgloss.Border {
	switch {
	case !ctx.DrawBorders:
		return lipgloss.HiddenBorder()
	case ctx.LineCharacters && focused:
		return lipgloss.ThickBorder()
	case ctx.LineCharacters:
		return lipgloss.NormalBorder()
	}
	b := lipgloss.Border{
		Top: "-", Bottom: "-", Left: "|", Right: "|",
		TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+",
	}
	if focused {
		b.Top, b.Bottom = "=", "="
	}
	return b
}

// RenderTopBorderBoxCtx renders a top border with a title, and content under it without
// side borders, as the panel has them. rightTitle is a second title at the right, and
// rightSuffix text that's rendered already, after it. indicators are a
// spinner's frame left of the title, "1" when that's the changed marker, and the frame
// right of it.
func RenderTopBorderBoxCtx(title, rightTitle, rightSuffix, content string, contentWidth int, focused bool, titleStyle, borderStyle lipgloss.Style, ctx StyleContext, indicators ...string) string {
	indicators = append(indicators, "", "", "")[:3]
	indL, indR := titleIndicators(focused, indicators[0], indicators[2], ctx.LineCharacters)
	switch {
	case indL == "":
		indL, indR = " ", " "
	case focused:
		indL, indR = theme.ToANSI("{{|TitleFocusIndicator|}}"+indL, ""), theme.ToANSI("{{|TitleFocusIndicator|}}"+indR, "")
	case indicators[1] == "1":
		indL, indR = theme.ToANSI("{{|PanelTitleChangedIndicator|}}"+indL, ""), theme.ToANSI("{{|PanelTitleChangedIndicator|}}"+indR, "")
	default:
		indL, indR = theme.ToANSI("{{|TitleUnfocusedIndicator|}}"+indL, ""), theme.ToANSI("{{|TitleUnfocusedIndicator|}}"+indR, "")
	}

	line := ctx.BorderFlags.Apply(borderStyle)
	border := TopBorderBoxBorder(focused, ctx)
	leftT, rightT := ctx.titleTees(focused)
	title = RenderThemeText(title, titleStyle)
	layout := ComputeTitleBarLayout(CellWidth(title), contentWidth, ctx.PanelTitleAlign)

	right := rightSuffix
	if rightTitle != "" {
		right = line.Render(leftT) + RenderThemeText(rightTitle, titleStyle) + line.Render(rightT) + right
	}
	if right != "" {
		right += line.Render(border.Top)
	}
	fill := contentWidth - 2 - layout.LeftPad - layout.TitleSectionLen - CellWidth(right)
	return line.Render(border.TopLeft+strutil.Repeat(border.Top, layout.LeftPad)+leftT) +
		line.Render(indL) + title + line.Render(indR) +
		line.Render(rightT+strutil.Repeat(border.Top, max(fill, 0))) + right + line.Render(border.TopRight) + "\n" + content
}
