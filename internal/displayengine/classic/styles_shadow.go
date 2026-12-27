package classic

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/strutil"
)

// GetSolidBoxCtx returns a solid block of characters with the provided background color.
func GetSolidBoxCtx(width, height int, bgColor color.Color) string {
	if width <= 0 || height <= 0 || bgColor == nil {
		return ""
	}
	style := lipgloss.NewStyle().Background(bgColor)
	line := style.Render(strutil.Repeat(" ", width))
	var sb strings.Builder
	for i := 0; i < height; i++ {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(line)
	}
	return sb.String()
}

// GetShadowBoxCtx returns a solid block of shadow characters the same size as the provided content.
// It uses the style and character set from the provided context.
func GetShadowBoxCtx(content string, ctx StyleContext) string {
	contentWidth := CellWidth(content)
	contentHeight := lipgloss.Height(content)
	if contentWidth <= 0 || contentHeight <= 0 {
		return ""
	}

	// Ensure the base shadow style has NO background to maintain transparency
	shadowStyle := ctx.Shadow.UnsetBackground()
	var shadeChar string

	if ctx.LineCharacters {
		switch ctx.ShadowLevel {
		case 1:
			shadeChar = "░"
		case 2:
			shadeChar = "▒"
		case 3:
			shadeChar = "▓"
		case 4:
			shadeChar = "█"
		default:
			shadeChar = "▒" // Default to medium
		}
	} else {
		// ASCII mode uses character density
		switch ctx.ShadowLevel {
		case 1:
			shadeChar = "."
		case 2:
			shadeChar = ":"
		case 3:
			shadeChar = "#"
		case 4:
			shadeChar = "█"
		default:
			shadeChar = " "
		}
	}

	// Set the background to match the screen so dither characters blend correctly.
	shadowStyle = shadowStyle.Background(ctx.Screen.GetBackground())

	// Create the shadow line
	shadowLine := shadowStyle.Render(strutil.Repeat(shadeChar, contentWidth))

	var sb strings.Builder
	for i := 0; i < contentHeight; i++ {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(shadowLine)
	}

	return sb.String()
}

// AddShadowCtx applies a drop shadow effect to the content by compositing it
// over a solid shadow box with an offset. Note: This creates a single string
// which may have "blank" padding in corners. For full transparency, use
// the compositor and draw the shadow and content as separate layers.
func AddShadowCtx(content string, ctx StyleContext) string {
	if !ctx.DrawShadow {
		return content
	}

	shadowBox := GetShadowBoxCtx(content, ctx)
	if shadowBox == "" {
		return content
	}

	// Create a base layer that covers the entire area (content + shadow offset)
	// and is filled with the screen background to prevent "transparent" leaks.
	contentW := CellWidth(content)
	contentH := lipgloss.Height(content)

	// Standard shadow offset is 2 right, 1 down
	totalW := contentW + 2
	totalH := contentH + 1

	// Use screen background; fall back to dialog background if screen has no explicit color
	// (avoids 2-cell "black" artifact at corners of the shadow composite when Screen bg is nil).
	baseBG := ctx.Screen.GetBackground()
	if baseBG == (lipgloss.NoColor{}) {
		baseBG = ctx.Dialog.GetBackground()
	}
	base := lipgloss.NewStyle().
		Width(totalW).
		Height(totalH).
		Background(baseBG).
		Render("")

	return overlay(content, overlay(shadowBox, base, 2, 1), 0, 0)
}
