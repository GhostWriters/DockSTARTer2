package classic

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/strutil"
)

// RenderButton renders a button with the given label and focus state
func RenderButton(label string, focused bool) string {
	styles := GetStyles()

	style := styles.ButtonInactive
	if focused {
		style = styles.ButtonActive
	}

	renderedLabel := RenderHotkeyLabel(label, focused)
	return style.Render("<" + renderedLabel + ">")
}

// RenderHotkeyLabel styles the first letter of a label with the theme's hotkey color
func RenderHotkeyLabel(label string, focused bool) string {
	return RenderHotkeyLabelCtx(label, focused, GetActiveContext())
}

// RenderButtonRow renders a row of buttons centered
func RenderButtonRow(buttons ...string) string {
	return lipgloss.JoinHorizontal(lipgloss.Center, buttons...)
}

// ButtonSpec defines a button to render
type ButtonSpec struct {
	Text         string
	Active       bool
	Locked       bool   // When true, renders locked markers on either side of the label
	Spinning     bool   // When true, renders spinner frames on either side of the label
	SpinnerFrame int    // Current spinner frame index (used when Spinning is true)
	ZoneID       string // Optional zone ID for mouse support (empty = no zone marking)
	Help         string // Help text for right-click context
	// Disabled draws the button never active, in ButtonInactiveDisabled and
	// ButtonKeyInactiveDisabled (see ResolveDisabledStyle) with a disabled
	// section's border (see WithDisabledBorders); the caller ignores it.
	Disabled bool
}

// GetButtonHitRegions returns hit regions for a horizontal row of buttons.
// hCtx is a template for each button's HelpContext (ScreenName, PageTitle,
// PageText), so both screen-level and button-specific help can be shown.
// dialogID prefixes zone IDs to disambiguate multiple dialogs (can be
// empty). offsetX/offsetY, contentWidth, and buttons should match the
// values passed to RenderCenteredButtons; baseZ is typically ZDialog + 20.
func GetButtonHitRegions(hCtx HelpContext, dialogID string, offsetX, offsetY, contentWidth, baseZ int, buttons ...ButtonSpec) []HitRegion {
	return getButtonHitRegionsImpl(hCtx, dialogID, offsetX, offsetY, contentWidth, baseZ, buttonsFitWithBorders(contentWidth, GetActiveContext(), buttons), buttons...)
}

// GetButtonHitRegionsExplicit is the same as GetButtonHitRegions but accepts an
// explicit useBorders decision, bypassing the automatic width check. Use when the
// caller has already determined border suitability from constraints other than
// width (e.g. a pre-computed layout.ButtonHeight from calculateSectionLayout) --
// otherwise the hit region can disagree with what actually rendered, since a
// height-based downgrade to flat buttons is invisible to a width-only check.
func GetButtonHitRegionsExplicit(hCtx HelpContext, dialogID string, offsetX, offsetY, contentWidth, baseZ int, useBorders bool, buttons ...ButtonSpec) []HitRegion {
	return getButtonHitRegionsImpl(hCtx, dialogID, offsetX, offsetY, contentWidth, baseZ, useBorders, buttons...)
}

func getButtonHitRegionsImpl(hCtx HelpContext, dialogID string, offsetX, offsetY, contentWidth, baseZ int, useBorders bool, buttons ...ButtonSpec) []HitRegion {
	if len(buttons) == 0 {
		return nil
	}

	layout := computeButtonLayoutExplicit(contentWidth, useBorders, GetActiveContext(), buttons)

	var regions []HitRegion
	for i, btn := range buttons {
		if btn.ZoneID == "" {
			continue
		}
		id := btn.ZoneID
		if dialogID != "" {
			id = dialogID + "." + btn.ZoneID
		}

		// Center the button within its calculated section
		btnX := layout.Offsets[i] + (layout.Widths[i]-layout.ButtonWidth)/2

		region := HitRegion{
			ID:     id,
			X:      offsetX + btnX,
			Y:      offsetY,
			Width:  layout.ButtonWidth,
			Height: layout.ButtonHeight,
			ZOrder: baseZ,
			Label:  btn.Text,
		}
		if btn.Help != "" {
			region.Help = &HelpContext{
				ScreenName: hCtx.ScreenName,
				PageTitle:  hCtx.PageTitle,
				PageText:   hCtx.PageText,
				ItemTitle:  btn.Text + " Button",
				ItemText:   btn.Help,
			}
		}
		regions = append(regions, region)
	}

	return regions
}

// ButtonLayout holds the pre-computed geometry for a row of buttons.
// Both the render path and the hit-region path derive from this single value,
// guaranteeing they can never disagree.
type ButtonLayout struct {
	SectionWidth int // Base width (contentWidth / numButtons)
	ButtonWidth  int // visual width of each button (all buttons are the same width)
	ButtonHeight int // 1 (flat) or 3 (bordered)
	UseBorders   bool
	// Offsets[i] is the X offset of the START of section i.
	Offsets []int
	// Widths[i] is the width of section i.
	Widths []int
}

// ComputeButtonLayout calculates the shared geometry for a button row,
// auto-detecting whether borders fit within contentWidth.
// Pass the same contentWidth that will be given to RenderCenteredButtonsCtx /
// GetButtonHitRegions so that render and hit regions are derived from identical values.
func ComputeButtonLayout(contentWidth int, ctx StyleContext, buttons []ButtonSpec) ButtonLayout {
	return computeButtonLayoutExplicit(contentWidth, buttonsFitWithBorders(contentWidth, ctx, buttons), ctx, buttons)
}

// computeButtonLayoutExplicit is the same as ComputeButtonLayout but accepts an
// explicit useBorders decision, used when the caller has already determined border
// suitability from constraints other than width (e.g. available height).
func computeButtonLayoutExplicit(contentWidth int, useBorders bool, ctx StyleContext, buttons []ButtonSpec) ButtonLayout {
	if len(buttons) == 0 {
		return ButtonLayout{}
	}
	maxButtonWidth := 0
	for _, btn := range buttons {
		if w := lipgloss.Width(btn.Text); w > maxButtonWidth {
			maxButtonWidth = w
		}
	}
	var buttonWidth int
	if useBorders {
		buttonContentWidth := maxButtonWidth + 4
		sampleStyle := ctx.ButtonInactive.Width(buttonContentWidth).Align(lipgloss.Center)
		sampleStyle = ApplyInnerBorderCtx(sampleStyle, false, ctx)
		buttonWidth = lipgloss.Width(sampleStyle.Render(strutil.Repeat("x", maxButtonWidth)))
	} else {
		buttonWidth = maxButtonWidth + 2 // "< label >"
	}
	buttonHeight := 1
	if useBorders {
		buttonHeight = 3
	}
	numButtons := len(buttons)
	offsets := make([]int, numButtons)
	widths := make([]int, numButtons)
	for i := 0; i < numButtons; i++ {
		start := i * contentWidth / numButtons
		end := (i + 1) * contentWidth / numButtons
		offsets[i] = start
		widths[i] = end - start
	}

	return ButtonLayout{
		SectionWidth: contentWidth / numButtons,
		ButtonWidth:  buttonWidth,
		ButtonHeight: buttonHeight,
		UseBorders:   useBorders,
		Offsets:      offsets,
		Widths:       widths,
	}
}

// buttonsFitWithBorders returns true if bordered buttons fit within contentWidth
// and the large_buttons setting is enabled.
// It renders a sample button to get the exact bordered width, matching the real render path.
func buttonsFitWithBorders(contentWidth int, ctx StyleContext, buttons []ButtonSpec) bool {
	if !ctx.LargeButtons {
		return false
	}
	if len(buttons) == 0 {
		return true
	}
	maxButtonWidth := 0
	for _, btn := range buttons {
		if w := lipgloss.Width(btn.Text); w > maxButtonWidth {
			maxButtonWidth = w
		}
	}
	buttonContentWidth := maxButtonWidth + 4
	sampleStyle := ctx.ButtonInactive.Width(buttonContentWidth).Align(lipgloss.Center)
	sampleStyle = ApplyInnerBorderCtx(sampleStyle, false, ctx)
	buttonWidth := lipgloss.Width(sampleStyle.Render(strutil.Repeat(" ", maxButtonWidth)))
	sectionWidth := contentWidth / len(buttons)
	return buttonWidth <= sectionWidth
}

// ButtonRowHeight returns the rendered height of a button row given constraints.
//
//   - contentWidth: available horizontal space; bordered buttons are dropped when too narrow.
//   - availableHeight: vertical rows the button row is allowed to occupy (0 = unconstrained).
//     If availableHeight is positive but less than DialogButtonHeight (3), flat buttons are
//     used because there is simply not enough room for the bordered box.
//
// Returns 3 (DialogButtonHeight) when both constraints allow it, 1 otherwise.
func ButtonRowHeight(contentWidth, availableHeight int, buttons ...ButtonSpec) int {
	if availableHeight > 0 && availableHeight < DialogButtonHeight {
		return 1
	}
	if buttonsFitWithBorders(contentWidth, GetActiveContext(), buttons) {
		return 3
	}
	return 1
}

// RenderCenteredButtons renders buttons centered in sections
func RenderCenteredButtons(contentWidth int, buttons ...ButtonSpec) string {
	return RenderCenteredButtonsCtx(contentWidth, GetActiveContext(), buttons...)
}

// RenderCenteredButtonsCtx renders buttons centered using a specific context.
// Borders are automatically dropped if the buttons don't fit within contentWidth.
func RenderCenteredButtonsCtx(contentWidth int, ctx StyleContext, buttons ...ButtonSpec) string {
	useBorders := buttonsFitWithBorders(contentWidth, ctx, buttons)
	return renderCenteredButtonsImpl(contentWidth, useBorders, ctx, buttons...)
}

// RenderCenteredButtonsExplicit renders buttons with an explicit border decision,
// bypassing the automatic width check. Use when the caller pre-computes border
// suitability from both width and height constraints (e.g. DisplayOptionsScreen).
func RenderCenteredButtonsExplicit(contentWidth int, useBorders bool, ctx StyleContext, buttons ...ButtonSpec) string {
	return renderCenteredButtonsImpl(contentWidth, useBorders, ctx, buttons...)
}

// renderCenteredButtonsImpl renders buttons with an explicit border decision.
// Use this when the caller has already determined whether borders should be shown
// (e.g. from a pre-computed layout.ButtonHeight), bypassing the width re-check.
func renderCenteredButtonsImpl(contentWidth int, useBorders bool, ctx StyleContext, buttons ...ButtonSpec) string {
	if len(buttons) == 0 {
		return ""
	}

	layout := computeButtonLayoutExplicit(contentWidth, useBorders, ctx, buttons)

	maxButtonWidth := 0
	for _, btn := range buttons {
		if w := lipgloss.Width(btn.Text); w > maxButtonWidth {
			maxButtonWidth = w
		}
	}
	buttonContentWidth := maxButtonWidth + 4
	if !layout.UseBorders {
		buttonContentWidth = maxButtonWidth
	}

	var renderedButtons []string
	for _, btn := range buttons {
		active := btn.Active && !btn.Disabled
		// A disabled button's border is a disabled section's (see
		// WithDisabledBorders).
		bctx := ctx
		if btn.Disabled {
			bctx = ctx.WithDisabledBorders()
		}
		var buttonStyle lipgloss.Style
		switch {
		case btn.Disabled:
			buttonStyle, _ = ResolveDisabledStyle("ButtonInactive")
		case active:
			buttonStyle = ctx.ButtonActive
		default:
			buttonStyle = ctx.ButtonInactive
		}

		buttonStyle = buttonStyle.Width(buttonContentWidth).Align(lipgloss.Center)
		if layout.UseBorders {
			buttonStyle = ApplyInnerBorderCtx(buttonStyle, active, bctx)
		}

		markerChar := ""
		spinChar := ""
		spinCharR := ""
		if btn.Spinning && console.SpinnerEnabled() {
			spinChar, spinCharR = console.TitleSpinnerFrames(btn.SpinnerFrame, ctx.LineCharacters)
		} else if btn.Locked {
			if ctx.LineCharacters {
				markerChar = lockedMarker
			} else {
				markerChar = lockedMarkerAscii
			}
		}

		renderedLabel := RenderHotkeyLabelCtx(btn.Text, active, ctx)
		if btn.Disabled {
			renderedLabel = renderDisabledButtonLabel(btn.Text)
		}

		edgeCharL := markerChar
		edgeCharR := markerChar
		var renderedEdgeL, renderedEdgeR string
		if spinChar != "" {
			edgeCharL = spinChar
			edgeCharR = spinCharR
			var spinStyle lipgloss.Style
			if layout.UseBorders {
				spinStyle = ctx.LargeButtonSpinner
			} else {
				spinStyle = ctx.ButtonSpinner
			}
			bgStyle := lipgloss.NewStyle().Background(buttonStyle.GetBackground())
			renderedEdgeL = MaintainBackground(spinStyle.Render(spinChar), bgStyle)
			renderedEdgeR = MaintainBackground(spinStyle.Render(spinCharR), bgStyle)
		} else if markerChar != "" {
			markerTag := "ButtonLockedMarker"
			if layout.UseBorders {
				markerTag = "LargeButtonLockedMarker"
			}
			markerStyle := lipgloss.NewStyle().Background(buttonStyle.GetBackground())
			renderedEdgeL = RenderThemeText("{{|"+markerTag+"|}}"+markerChar+"{{[-]}}", markerStyle)
			renderedEdgeR = renderedEdgeL
		}

		var rendered string
		if layout.UseBorders {
			if edgeCharL == "" {
				rendered = InjectBorderFlags(buttonStyle.Render(renderedLabel), bctx.BorderFlags, bctx.Border2Flags, true)
			} else {
				rendered = replaceFirstLastCharLR(buttonStyle.Render(renderedLabel), edgeCharL, edgeCharR, renderedEdgeL, renderedEdgeR)
				rendered = InjectBorderFlags(rendered, bctx.BorderFlags, bctx.Border2Flags, true)
			}
		} else {
			bracketStyle := lipgloss.NewStyle().
				Foreground(ctx.Dialog.GetForeground()).
				Background(ctx.Dialog.GetBackground())
			pad := maxButtonWidth - lipgloss.Width(btn.Text)
			leftPad := pad / 2
			rightPad := pad - leftPad
			leftStr := buttonStyle.Width(0).Render(strutil.Repeat(" ", leftPad))
			rightStr := buttonStyle.Width(0).Render(strutil.Repeat(" ", rightPad))
			inner := leftStr + renderedLabel + rightStr
			bgStyle := lipgloss.NewStyle().Background(buttonStyle.GetBackground())
			buttonPart := MaintainBackground(buttonStyle.Width(0).UnsetAlign().Render(inner), bgStyle)
			if edgeCharL != "" {
				rendered = renderedEdgeL + buttonPart + renderedEdgeR
			} else {
				open, closeCh := buttonBracketGlyphs(ctx)
				rendered = bracketStyle.Render(open) + buttonPart + bracketStyle.Render(closeCh)
			}
		}
		renderedButtons = append(renderedButtons, rendered)
	}

	var sections []string
	for i, btn := range renderedButtons {
		centeredBtn := lipgloss.NewStyle().
			Width(layout.Widths[i]).
			Align(lipgloss.Center).
			Background(ctx.Dialog.GetBackground()).
			Render(btn)
		sections = append(sections, centeredBtn)
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, sections...)
}

// replaceFirstLastCharLR replaces the first and last visible space on the
// left and right chars and rendered strings (for asymmetric spinners).
func replaceFirstLastCharLR(rendered, _, _ string, leftRendered, rightRendered string) string {
	lines := strings.Split(rendered, "\n")
	if len(lines) < 2 {
		return rendered
	}
	line := lines[1]
	first := strings.Index(line, " ")
	last := strings.LastIndex(line, " ")
	if first < 0 || last <= first {
		return rendered
	}
	line = line[:first] + leftRendered + line[first+1:last] + rightRendered + line[last+1:]
	lines[1] = line
	return strings.Join(lines, "\n")
}

// renderDisabledButtonLabel draws a disabled button's label in the disabled
// forms of ButtonKeyInactive (first letter) and ButtonInactive.
func renderDisabledButtonLabel(label string) string {
	keyStyle, _ := ResolveDisabledStyle("ButtonKeyInactive")
	restStyle, _ := ResolveDisabledStyle("ButtonInactive")
	lead := len(label) - len(strings.TrimLeft(label, " "))
	r := []rune(label[lead:])
	if len(r) == 0 {
		return label
	}
	return label[:lead] + keyStyle.Render(string(r[0])) + restStyle.Render(string(r[1:]))
}

// RenderHotkeyLabelCtx styles the first letter of a label with the theme's hotkey color using a context
func RenderHotkeyLabelCtx(label string, focused bool, ctx StyleContext) string {
	trimmed := strings.TrimSpace(label)
	if len(trimmed) == 0 {
		return label
	}

	var charStyle, restStyle lipgloss.Style
	if focused {
		charStyle = ctx.ButtonKeyActive
		restStyle = ctx.ButtonActive
	} else {
		charStyle = ctx.ButtonKeyInactive
		restStyle = ctx.ButtonInactive
	}

	prefix := ""
	if strings.HasPrefix(label, " ") {
		prefix = strutil.Repeat(" ", len(label)-len(strings.TrimLeft(label, " ")))
	}

	firstChar := string(trimmed[0])
	rest := trimmed[1:]

	return prefix + charStyle.Render(firstChar) + restStyle.Render(rest)
}

// ButtonIDMatches reports whether a LayerHitMsg ID refers to a button with the given name.
// Handles both prefixed IDs (e.g. "confirm_dialog.Yes") and bare IDs (e.g. "Button.Yes").
func ButtonIDMatches(id, name string) bool {
	id = strings.ToLower(id)
	name = strings.ToLower(name)
	return strings.HasSuffix(id, "."+name) || id == "button."+name
}

// CheckButtonHotkeys checks if a key matches the first letter of any button.
// Returns button index and true if a match is found.
// NOTE: In Bubble Tea v2, KeyMsg is now a union type - use tea.KeyPressMsg for key press events.
func CheckButtonHotkeys(msg tea.KeyPressMsg, buttons []ButtonSpec) (int, bool) {
	// In v2, msg.Text contains the printable character(s)
	if msg.Text == "" {
		return -1, false
	}
	keyRune := strings.ToLower(msg.Text)

	for i, btn := range buttons {
		// Normalize button text (remove brackets/spaces)
		text := strings.TrimSpace(btn.Text)
		text = strings.Trim(text, "<>")
		if len(text) > 0 {
			firstChar := strings.ToLower(string(text[0]))
			if firstChar == keyRune {
				return i, true
			}
		}
	}
	return -1, false
}
