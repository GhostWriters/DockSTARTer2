package classic

// MinDialogHeight is the least height a dialog is usable in, borders and a button row
// included. The log panel can't grow past it.
const MinDialogHeight = 8

// DialogMode is how a dialog is placed.
type DialogMode int

const (
	// DialogMaximized fills the content area.
	DialogMaximized DialogMode = iota
	// DialogAbsoluteCentered is in the middle of the space given.
	DialogAbsoluteCentered
)

// Layout has the sizes of what's around the screens, dialogs and their content.
type Layout struct {
	SeparatorHeight int // the status bar's bottom border
	HelplineHeight  int

	DialogBorder int // the top and bottom one together
	ButtonHeight int

	ShadowWidth, ShadowHeight int // right of and below a dialog
	HaloWidth, HaloHeight     int // on both sides of one together

	EdgeIndent        int // between the screen's edge and a maximized dialog
	GapAfterSeparator int
	GapBeforeHelpline int
	ContentSideMargin int // each side of the content, inside a dialog's border
	GutterWidth       int // between panes side by side
}

// GetLayout returns the layout, the same for every session.
func GetLayout() Layout {
	return Layout{
		SeparatorHeight:   1,
		HelplineHeight:    1,
		DialogBorder:      2,
		ButtonHeight:      3,
		ShadowWidth:       2,
		ShadowHeight:      1,
		HaloWidth:         4,
		HaloHeight:        2,
		EdgeIndent:        1,
		GapAfterSeparator: 1,
		GapBeforeHelpline: 1,
		ContentSideMargin: 1,
		GutterWidth:       1,
	}
}

// What AppModel.View records about the frame being drawn, for what has to know its place
// on the screen: context menus, and sections inside other containers.
var (
	activeContentStartY                      = 3
	activeDialogOffsetX, activeDialogOffsetY int
	activeScreenWidth, activeScreenHeight    = 80, 24
)

// SetActiveContentStartY records the row that the content area starts in.
func SetActiveContentStartY(y int) { activeContentStartY = y }

// GetActiveContentStartY returns the row that the content area starts in.
func GetActiveContentStartY() int { return activeContentStartY }

// SetActiveDialogOffset records where the topmost dialog, or the screen without one, is.
func SetActiveDialogOffset(x, y int) { activeDialogOffsetX, activeDialogOffsetY = x, y }

// GetActiveDialogOffset returns where the topmost dialog, or the screen without one, is.
func GetActiveDialogOffset() (int, int) { return activeDialogOffsetX, activeDialogOffsetY }

// SetActiveScreenSize records the terminal's size.
func SetActiveScreenSize(w, h int) { activeScreenWidth, activeScreenHeight = w, h }

// GetActiveScreenSize returns the terminal's size.
func GetActiveScreenSize() (int, int) { return activeScreenWidth, activeScreenHeight }

// ChromeHeight returns the height of the status bar with its bottom border.
func (l Layout) ChromeHeight(headerHeight int) int { return headerHeight + l.SeparatorHeight }

// ContentStartY returns the row that the content area starts in.
func (l Layout) ContentStartY(headerHeight int) int {
	return l.ChromeHeight(headerHeight) + l.GapAfterSeparator
}

// BottomChrome returns the height kept at the bottom for the help line.
func (l Layout) BottomChrome(helplineHeight int) int { return l.GapBeforeHelpline + helplineHeight }

// ContentArea returns the size there is for a dialog or a screen, its shadow and halo
// taken off.
func (l Layout) ContentArea(screenW, screenH int, hasShadow bool, hasHalo bool, headerHeight int, helplineHeight int) (width, height int) {
	width = screenW - 2*l.EdgeIndent
	height = screenH - l.ContentStartY(headerHeight) - l.BottomChrome(helplineHeight)
	if hasShadow {
		width -= l.ShadowWidth
		height -= l.ShadowHeight
	}
	if hasHalo {
		width -= l.HaloWidth
		height -= l.HaloHeight
	}
	return max(width, 10), max(height, 3)
}

// DialogPosition returns where a dialog's top left corner goes, inside its halo.
func (l Layout) DialogPosition(mode DialogMode, dialogW, dialogH, screenW, screenH int, hasShadow bool, hasHalo bool, headerHeight int) (x, y int) {
	shadowW, haloW, haloTop := 0, 0, 0
	if hasShadow {
		shadowW = l.ShadowWidth
	}
	if hasHalo {
		haloW, haloTop = l.HaloWidth, l.HaloHeight/2
	}
	x, y = l.EdgeIndent, l.ContentStartY(headerHeight)
	if mode == DialogAbsoluteCentered {
		x = max(l.EdgeIndent+(screenW-2*l.EdgeIndent-shadowW-haloW-dialogW)/2, l.EdgeIndent)
		y = max((screenH-dialogH-l.HaloHeight+1)/2, 0) // the spare row goes above
	}
	return x + haloW/2, y + haloTop
}

// DialogContentHeight returns the height for the content of a dialog dialogH high, with
// headerHeight rows above it inside the dialog.
func (l Layout) DialogContentHeight(dialogH int, headerHeight int, hasButtons bool) int {
	h := dialogH - l.DialogBorder - headerHeight
	if hasButtons {
		h -= l.ButtonHeight
	}
	return max(h, 1)
}

// BorderWidth returns the width of a box's left and right borders.
func (l Layout) BorderWidth() int { return 2 }

// BorderHeight returns the height of a box's top and bottom borders.
func (l Layout) BorderHeight() int { return 2 }

// SingleBorder returns the width or height of one of a box's borders.
func (l Layout) SingleBorder() int { return 1 }

// ContentMarginWidth returns the width of the margins either side of a dialog's content.
func (l Layout) ContentMarginWidth() int { return l.ContentSideMargin * 2 }

// ContentInset returns the columns from a dialog's edge to its content.
func (l Layout) ContentInset() int { return l.SingleBorder() + l.ContentSideMargin }

// CheckboxWidth returns the width of a checkbox: [x].
func (l Layout) CheckboxWidth() int { return 3 }

// SubItemOffset returns the horizontal indentation for nested/sub-items, which
// puts the instance list's left border under its app's expand arrow.
func (l Layout) SubItemOffset() int {
	return l.StatusGutterWidth() + aeAddLead + 3 + aeColumnGap + 3 + aeEnableTrail + 1
}

// StatusGutterWidth returns the width of a list's marker columns.
func (l Layout) StatusGutterWidth() int { return 2 }

// InnerContentSize returns the size inside the borders of a box.
func (l Layout) InnerContentSize(totalW, totalH int) (contentW, contentH int) {
	return max(totalW-l.BorderWidth(), 0), max(totalH-l.BorderHeight(), 0)
}
