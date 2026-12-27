package classic

import "charm.land/lipgloss/v2"

// slantedBorder returns the border with slanted corners, for what has the focus if heavy
// is set.
func slantedBorder(lineCharacters, heavy bool) lipgloss.Border {
	switch {
	case lineCharacters && heavy:
		return SlantedThickBorder
	case lineCharacters:
		return SlantedBorder
	case heavy:
		return SlantedThickAsciiBorder
	}
	return SlantedAsciiBorder
}

// squareBorder returns the border with square corners, for what has the focus if heavy is
// set.
func squareBorder(lineCharacters, heavy bool) lipgloss.Border {
	switch {
	case lineCharacters && heavy:
		return lipgloss.ThickBorder()
	case lineCharacters:
		return lipgloss.NormalBorder()
	case heavy:
		return thickAsciiBorder
	}
	return AsciiBorder
}

// borderTees returns what ends a border's line left and right of a title or label in it.
func borderTees(lineCharacters, heavy bool) (left, right string) {
	switch {
	case lineCharacters && heavy:
		return "┫", "┣"
	case lineCharacters:
		return "┤", "├"
	case heavy:
		return "H", "H"
	}
	return "|", "|"
}

// boxBorder returns the border of a dialog, or with rounded set of a box inside it.
func (c StyleContext) boxBorder(focused, rounded bool) lipgloss.Border {
	switch {
	case c.BlockBorder:
		return lipgloss.BlockBorder()
	case !c.DrawBorders:
		return lipgloss.HiddenBorder()
	case rounded:
		return c.innerBorder(focused)
	case c.slanted():
		return slantedBorder(c.LineCharacters, focused)
	}
	return squareBorder(c.LineCharacters, focused)
}

// titleTees returns what's either side of a title in a box's top border.
func (c StyleContext) titleTees(focused bool) (left, right string) {
	switch {
	case c.BlockBorder:
		top := lipgloss.BlockBorder().Top
		return top, top
	case !c.DrawBorders:
		return " ", " "
	}
	return borderTees(c.LineCharacters, focused)
}

// slanted reports whether c's boxes have slanted corners.
func (c StyleContext) slanted() bool {
	return !c.SquareBorder && (c.Type == DialogTypeConfirm || c.AngledBorder)
}

// innerBorder returns the border of a box inside a dialog.
func (c StyleContext) innerBorder(focused bool) lipgloss.Border {
	if c.slanted() {
		return slantedBorder(c.LineCharacters, focused)
	}
	return roundedBorder(c.LineCharacters, focused)
}

// lightEdge is the style of a box's top and left edges.
func (c StyleContext) lightEdge() lipgloss.Style {
	return c.BorderFlags.Apply(lipgloss.NewStyle()).Foreground(c.BorderColor).Background(c.Dialog.GetBackground())
}

// darkEdge is the style of a box's bottom and right edges.
func (c StyleContext) darkEdge() lipgloss.Style {
	return c.Border2Flags.Apply(lipgloss.NewStyle()).Foreground(c.Border2Color).Background(c.Dialog.GetBackground())
}

// applyBorder gives style border in ctx's colors.
func applyBorder(style lipgloss.Style, border lipgloss.Border, ctx StyleContext) lipgloss.Style {
	bg := ctx.Dialog.GetBackground()
	return style.
		Border(border).
		BorderForeground(ctx.BorderColor, ctx.Border2Color, ctx.Border2Color, ctx.BorderColor).
		BorderBackground(bg)
}

// ApplyThickBorderCtx gives style a heavy border.
func ApplyThickBorderCtx(style lipgloss.Style, ctx StyleContext) lipgloss.Style {
	return applyBorder(style, squareBorder(ctx.LineCharacters, true), ctx)
}

// ApplyInnerBorder is ApplyInnerBorderCtx with the active context.
func ApplyInnerBorder(style lipgloss.Style, focused bool, useLineChars bool) lipgloss.Style {
	ctx := GetActiveContext()
	ctx.LineCharacters = useLineChars
	return ApplyInnerBorderCtx(style, focused, ctx)
}

// ApplyInnerBorderCtx gives style the border of a box inside a dialog, heavy when it has
// the focus.
func ApplyInnerBorderCtx(style lipgloss.Style, focused bool, ctx StyleContext) lipgloss.Style {
	return applyBorder(style, ctx.innerBorder(focused), ctx)
}
