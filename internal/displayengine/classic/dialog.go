package classic

import (
	"charm.land/lipgloss/v2"
)

// hasExplicitBackground returns true if the style has a meaningful background color set.
// One that a theme resets with "-" is a NoColor, whose RGBA is opaque.
func hasExplicitBackground(s lipgloss.Style) bool {
	_, isNoColor := s.GetBackground().(lipgloss.NoColor)
	return !isNoColor
}

// DialogType represents the type of dialog for styling
type DialogType int

const (
	DialogTypeInfo DialogType = iota
	DialogTypeSuccess
	DialogTypeWarning
	DialogTypeError
	DialogTypeConfirm
)

// BorderStyle is the kind of border a section or dialog has. The zero value,
// BorderStyleAuto, is a DialogTypeConfirm's angled one and a square one for others.
type BorderStyle int

const (
	BorderStyleAuto BorderStyle = iota
	BorderStyleSquare
	BorderStyleRounded
	BorderStyleAngled
)

const (
	DialogShadowHeight = 1 // below a dialog
	DialogShadowWidth  = 2 // right of it
	DialogButtonHeight = 3 // of buttons with borders
)

// DialogLayout stores pre-calculated vertical budgeting for a dialog.
// This implements the "calculate once, use everywhere" pattern.
type DialogLayout struct {
	Width            int
	Height           int
	HeaderHeight     int
	ViewportHeight   int
	ButtonHeight     int
	ShadowHeight     int
	Overhead         int
	SubtitleHeight   int // actual rendered subtitle height at layout time
	ListHeaderHeight int // height of the section drawn above a submenu's list (see SetHeader)

	LargeTitleBar bool // whether large titlebar is active (pre-computed at layout time)

	ButtonY int // the button row's first row, known once it's drawn
}
