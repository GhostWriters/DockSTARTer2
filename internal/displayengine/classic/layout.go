package classic

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// MinDialogHeight is the minimum content-area height (lines) a dialog needs to remain usable.
// Enforced by the log panel drag limit so it cannot push dialogs off-screen.
// Breakdown: top border(1) + title(1) + min content(3) + flat button(1) + bottom border(1) = 7, +1 margin.
const MinDialogHeight = 8

// DialogMode specifies how a dialog should be positioned
type DialogMode int

const (
	// DialogCentered centers the dialog in the content area
	DialogCentered DialogMode = iota
	// DialogMaximized fills the content area (1-char indent from edges)
	DialogMaximized
	// DialogVerticalMaximized fills vertical space but centers horizontally
	DialogVerticalMaximized
	// DialogAbsoluteCentered centers horizontally and vertically in the provided space
	DialogAbsoluteCentered
)

// Layout contains all the constants and calculations for TUI positioning.
// This is the single source of truth - no magic numbers elsewhere.
type Layout struct {
	// Screen chrome (always present)
	SeparatorHeight int // 1 line

	// Helpline at bottom
	HelplineHeight int // 1 line

	// Dialog chrome
	DialogBorder  int // 2 (top + bottom border)
	DialogPadding int // Padding inside dialog (0-2 typically)
	ButtonHeight  int // 3 lines for button row

	// Shadow (when enabled)
	ShadowWidth  int // 2 chars to the right
	ShadowHeight int // 1 line at the bottom

	// Halo (when enabled)
	HaloWidth  int // 4 chars (2 on each side)
	HaloHeight int // 2 lines (1 on each side)

	// Margins/indents
	EdgeIndent        int // 1 char indent from screen edge for maximized dialogs
	GapAfterSeparator int // 1 line gap after separator (mirrors GapBeforeHelpline)
	GapBeforeHelpline int // 1 line gap before helpline
	ContentSideMargin int // 1 char margin on each side of content inside dialog border

	// Gutter for side-by-side layouts
	GutterWidth int // 1 char between panels
}

// DefaultLayout returns the standard layout configuration
func DefaultLayout() Layout {
	return Layout{
		SeparatorHeight:   1,
		HelplineHeight:    1,
		DialogBorder:      2,
		DialogPadding:     0,
		ButtonHeight:      3,
		ShadowWidth:       2,
		ShadowHeight:      1,
		HaloWidth:         4,
		HaloHeight:        2,
		EdgeIndent:        1, // 1 char margin on each side of content area
		GapAfterSeparator: 1,
		GapBeforeHelpline: 1,
		ContentSideMargin: 1, // 1 char margin on each side of content inside dialog border
		GutterWidth:       1,
	}
}

// GetLayout returns the current layout configuration
// This can be extended to read from config if needed
func GetLayout() Layout {
	return DefaultLayout()
}

// activeContentStartY holds the actual content start Y for the current frame,
// set by model_view.go on each render using the real header height.
var activeContentStartY = 3 // default: 1-line header + separator + gap

// SetActiveContentStartY is called by AppModel.View() to record the frame's content Y.
func SetActiveContentStartY(y int) { activeContentStartY = y }

// GetActiveContentStartY returns the current content start Y.
func GetActiveContentStartY() int { return activeContentStartY }

// activeDialogOffset holds the screen position (lx, ly) at which the
// topmost dialog/screen (whichever AppModel currently routes keypresses to)
// was actually rendered this frame -- set by AppModel.View() alongside
// activeContentStartY. A maximized screen is always at (EdgeIndent,
// ContentStartY), but a centered dialog (e.g. Main Menu) is positioned by
// DialogPosition based on its own content size, which HandleContextMenuKey
// has no other way to know -- it needs this to translate a content
// section's local hit-region coordinates into real screen coordinates.
var activeDialogOffsetX, activeDialogOffsetY int

// SetActiveDialogOffset is called by AppModel.View() to record the current
// frame's topmost dialog/screen position.
func SetActiveDialogOffset(x, y int) { activeDialogOffsetX, activeDialogOffsetY = x, y }

// GetActiveDialogOffset returns the current frame's topmost dialog/screen position.
func GetActiveDialogOffset() (int, int) { return activeDialogOffsetX, activeDialogOffsetY }

// activeScreenSize holds the real terminal dimensions for the current frame,
// set by AppModel.View() on each render. A MenuModel embedded as a content
// section inside an outer sectioned container only knows its own (much
// smaller) section-local width/height -- ShowContextMenu needs the real
// terminal size to clamp/position a popup menu correctly regardless of
// which MenuModel (outer or a nested section) actually triggers it.
var activeScreenWidth, activeScreenHeight = 80, 24

// SetActiveScreenSize is called by AppModel.View() to record the frame's real terminal size.
func SetActiveScreenSize(w, h int) { activeScreenWidth, activeScreenHeight = w, h }

// GetActiveScreenSize returns the current real terminal size.
func GetActiveScreenSize() (int, int) { return activeScreenWidth, activeScreenHeight }

// -------------------------------------------------------------------
// Computed properties
// -------------------------------------------------------------------

// ChromeHeight returns the total height of screen chrome (header + separator)
func (l Layout) ChromeHeight(headerHeight int) int {
	return headerHeight + l.SeparatorHeight
}

// ContentStartY returns the Y coordinate where content area begins (one line below separator)
func (l Layout) ContentStartY(headerHeight int) int {
	return l.ChromeHeight(headerHeight) + l.GapAfterSeparator
}

// BottomChrome returns total height reserved at bottom (gap + helpline)
func (l Layout) BottomChrome(helplineHeight int) int {
	return l.GapBeforeHelpline + helplineHeight
}

// VisualWidth returns the total horizontal space consumed by a box's bounding box AND its shadow.
func (l Layout) VisualWidth(width int, hasShadow bool) int {
	if hasShadow {
		return width + l.ShadowWidth
	}
	return width
}

// VisualHeight returns the total vertical space consumed by a box's bounding box AND its shadow.
func (l Layout) VisualHeight(height int, hasShadow bool) int {
	if hasShadow {
		return height + l.ShadowHeight
	}
	return height
}

// VisualGutter returns the required spacing between box borders to maintain a 1-character visual "air" gap.
func (l Layout) VisualGutter(hasShadow bool) int {
	if hasShadow {
		return l.GutterWidth + l.ShadowWidth
	}
	return l.GutterWidth
}

// -------------------------------------------------------------------
// Content area calculations
// -------------------------------------------------------------------

// ContentArea returns the dimensions available for dialogs/screens
// This is the space between header/separator and helpline
func (l Layout) ContentArea(screenW, screenH int, hasShadow bool, hasHalo bool, headerHeight int, helplineHeight int) (width, height int) {
	shadowW, shadowH := 0, 0
	if hasShadow {
		shadowW, shadowH = l.ShadowWidth, l.ShadowHeight
	}

	haloW, haloH := 0, 0
	if hasHalo {
		haloW, haloH = l.HaloWidth, l.HaloHeight
	}

	// Width: screen minus edge indents, shadow, and halo.
	// We account for both though they are typically mutually exclusive.
	width = screenW - (l.EdgeIndent * 2) - shadowW - haloW

	// Height: screen minus top chrome, gap, bottom chrome, shadow, and halo.
	height = screenH - l.ChromeHeight(headerHeight) - l.GapAfterSeparator - l.BottomChrome(helplineHeight) - shadowH - haloH

	// Ensure minimums
	if width < 10 {
		width = 10
	}
	if height < 3 {
		height = 3
	}

	return width, height
}

// DialogPosition returns the X, Y coordinates for a dialog based on mode
func (l Layout) DialogPosition(mode DialogMode, dialogW, dialogH, screenW, screenH int, hasShadow bool, hasHalo bool, headerHeight int) (x, y int) {
	contentStartY := l.ContentStartY(headerHeight)
	shadowW, _ := 0, 0
	if hasShadow {
		shadowW, _ = l.ShadowWidth, l.ShadowHeight
	}

	haloW, haloHOffset := 0, 0
	if hasHalo {
		haloW = l.HaloWidth
		haloHOffset = l.HaloHeight / 2 // 1 line on top
	}

	switch mode {
	case DialogMaximized:
		// X: edge indent + halo_offset
		// Y: just under separator + halo_offset
		return l.EdgeIndent + (haloW / 2), contentStartY + haloHOffset

	case DialogVerticalMaximized:
		// X: centered horizontally (accounting for shadow and halo)
		// Y: just under separator
		x = (screenW - dialogW - shadowW - haloW) / 2
		if x < l.EdgeIndent {
			x = l.EdgeIndent
		}
		return x + (haloW / 2), contentStartY + haloHOffset

	case DialogCentered:
		// Center in content area
		// Use default HelplineHeight (1) for centering if not specified
		contentW, contentH := l.ContentArea(screenW, screenH, hasShadow, false, headerHeight, l.HelplineHeight)

		// Center horizontally in content area (accounting for halo)
		x = l.EdgeIndent + (contentW-dialogW-haloW)/2
		if x < l.EdgeIndent {
			x = l.EdgeIndent
		}

		// Center vertically in content area with an optical bias (+1)
		// Since contentH already subtracted shadowH and haloH, we don't subtract it again here.
		y = contentStartY + (contentH-dialogH+1)/2
		if y < contentStartY {
			y = contentStartY
		}
		return x + (haloW / 2), y + haloHOffset

	case DialogAbsoluteCentered:
		// Center horizontally and vertically within the provided screenW/H
		// Width: screen minus edge indents, shadow, and halo
		contentWAbsolute := screenW - (l.EdgeIndent * 2) - shadowW - haloW
		x = l.EdgeIndent + (contentWAbsolute-dialogW)/2
		if x < l.EdgeIndent {
			x = l.EdgeIndent
		}

		// Center vertically in screenH with an optical bias (+1) (accounting for halo top)
		y = (screenH - dialogH - l.HaloHeight + 1) / 2
		if y < 0 {
			y = 0
		}

		// Return the border position (lx, ly)
		return x + (haloW / 2), y + haloHOffset
	}

	return l.EdgeIndent, contentStartY
}

// MaximizedDialogSize returns the dimensions for a maximized dialog
func (l Layout) MaximizedDialogSize(screenW, screenH int, hasShadow bool, hasHalo bool, headerHeight int, helplineHeight int) (width, height int) {
	return l.ContentArea(screenW, screenH, hasShadow, hasHalo, headerHeight, helplineHeight)
}

// -------------------------------------------------------------------
// Dialog content height calculations
// -------------------------------------------------------------------

// DialogContentHeight returns the height available for content inside a dialog
// Parameters:
//   - dialogH: total dialog height (including border)
//   - headerHeight: height of any header/subtitle inside the dialog (not the screen header)
//   - hasButtons: whether the dialog has a button row
//   - hasShadow: whether shadow is enabled
func (l Layout) DialogContentHeight(dialogH int, headerHeight int, hasButtons bool, hasShadow bool) int {
	overhead := l.DialogBorder + l.DialogPadding + headerHeight
	if hasButtons {
		overhead += l.ButtonHeight
	}

	h := dialogH - overhead

	if h < 1 {
		h = 1
	}
	return h
}

// -------------------------------------------------------------------
// Side-by-side layout (for display_options.go)
// -------------------------------------------------------------------

// SideBySideLayout returns the widths and X positions for two side-by-side panels
func (l Layout) SideBySideLayout(screenW int, hasShadow bool) (leftW, rightW, leftX, rightX int) {
	gutter := l.VisualGutter(hasShadow)

	// Available width after edges and gutter
	available := screenW - (l.EdgeIndent * 2) - gutter

	// Split evenly (left panel is slightly smaller if odd)
	leftW = available / 2
	rightW = available - leftW

	// Positions
	leftX = l.EdgeIndent
	rightX = l.EdgeIndent + leftW + gutter

	return leftW, rightW, leftX, rightX
}

// -------------------------------------------------------------------
// Bordered box calculations - THE source of truth for border math
// -------------------------------------------------------------------

// BorderWidth returns the horizontal border overhead (left + right)
func (l Layout) BorderWidth() int {
	return 2 // 1 char left border + 1 char right border
}

// BorderHeight returns the vertical border overhead (top + bottom)
func (l Layout) BorderHeight() int {
	return 2 // 1 line top border + 1 line bottom border
}

// ContentMarginWidth returns the total horizontal space consumed by the 1-char margins
// on each side of content inside a dialog (left margin + right margin).
func (l Layout) ContentMarginWidth() int {
	return l.ContentSideMargin * 2
}

// -------------------------------------------------------------------
// Semantic offset helpers (to avoid magic numbers in coordinate math)
// -------------------------------------------------------------------

// SingleBorder returns the width/height of a single border line (typically 1).
func (l Layout) SingleBorder() int {
	return 1
}

// SingleMargin returns the width of a single side margin (typically 1).
func (l Layout) SingleMargin() int {
	return l.ContentSideMargin
}

// ContentInset returns the distance from a dialog's edge to its inner content area.
// (1 char outer border + ContentSideMargin)
func (l Layout) ContentInset() int {
	return l.SingleBorder() + l.SingleMargin()
}

// CheckboxWidth returns the width of a standard checkbox [x] (typically 3).
func (l Layout) CheckboxWidth() int {
	return 3
}

// SubItemOffset returns the horizontal indentation for nested/sub-items, which
// puts the instance list's left border under its app's expand arrow.
func (l Layout) SubItemOffset() int {
	return l.StatusGutterWidth() + aeAddLead + 3 + aeColumnGap + 3 + aeEnableTrail + 1
}

// StatusGutterWidth returns the standard width of the status gutter (typically 2).
func (l Layout) StatusGutterWidth() int {
	return 2
}

// LeftOffset returns the horizontal offset for content inside a dialog's margin.
// (1 char outer border + ContentSideMargin)
func (l Layout) LeftOffset() int {
	return l.ContentInset()
}

// TopOffset returns the vertical offset for content inside a dialog's top border.
// (1 line top border)
func (l Layout) TopOffset() int {
	return l.SingleBorder()
}

// NestedLeftOffset returns the horizontal offset for content nested inside both
// a dialog margin AND an inner component's border.
// (1 char outer border + ContentSideMargin + 1 char inner border)
func (l Layout) NestedLeftOffset() int {
	return l.LeftOffset() + l.SingleBorder()
}

// NestedTopOffset returns the vertical offset for content nested inside both
// a dialog border AND an inner component's border (or tabs).
// (1 line outer border + 1 line inner border/tabs)
func (l Layout) NestedTopOffset() int {
	return l.TopOffset() + l.SingleBorder()
}

// InnerContentSize returns the content size available inside a bordered box
// Use this when you have a total box size and need to know how much content fits
func (l Layout) InnerContentSize(totalW, totalH int) (contentW, contentH int) {
	contentW = totalW - l.BorderWidth()
	contentH = totalH - l.BorderHeight()
	if contentW < 0 {
		contentW = 0
	}
	if contentH < 0 {
		contentH = 0
	}
	return contentW, contentH
}

// OuterTotalSize returns the total box size given content dimensions
// Use this when you have content and need to know the final rendered size
func (l Layout) OuterTotalSize(contentW, contentH int) (totalW, totalH int) {
	return contentW + l.BorderWidth(), contentH + l.BorderHeight()
}

// -------------------------------------------------------------------
// Content clipping helpers
// -------------------------------------------------------------------

// ConstrainWidth clips each line of content to maxWidth
// This should be called BEFORE rendering to prevent overflow
func (l Layout) ConstrainWidth(content string, maxWidth int) string {
	if maxWidth <= 0 {
		return content
	}

	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if lipgloss.Width(line) > maxWidth {
			lines[i] = TruncateRight(line, maxWidth)
		}
	}
	return strings.Join(lines, "\n")
}

// -------------------------------------------------------------------
// High-level helpers (zero calculations in caller)
// -------------------------------------------------------------------

// PlaceDialog returns a LayerSpec for a dialog with computed position
func (l Layout) PlaceDialog(content string, screenW, screenH int, mode DialogMode, hasShadow bool, hasHalo bool, zIndex int, headerHeight int) LayerSpec {
	dialogW := lipgloss.Width(content)
	dialogH := lipgloss.Height(content)

	x, y := l.DialogPosition(mode, dialogW, dialogH, screenW, screenH, hasShadow, hasHalo, headerHeight)

	return LayerSpec{
		Content: content,
		X:       x,
		Y:       y,
		Z:       zIndex,
	}
}

// PlaceSideBySide returns LayerSpecs for two side-by-side panels
func (l Layout) PlaceSideBySide(left, right string, screenW, screenH int, hasShadow bool, zIndex int, headerHeight int) []LayerSpec {
	_, _, leftX, rightX := l.SideBySideLayout(screenW, hasShadow)
	y := l.ContentStartY(headerHeight)

	return []LayerSpec{
		{Content: left, X: leftX, Y: y, Z: zIndex},
		{Content: right, X: rightX, Y: y, Z: zIndex},
	}
}
