package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/displayengine"
)

// newStreamOutputSection builds a borderless, variable-height
// displayengine.Content section wrapping a ProgramBoxModel's streaming
// output viewport (box.sv), following the displayengine.NewSinputSection
// recipe (contentRenderer + extraHitRegions + SetUpdateInterceptor) but
// reporting IsVariableHeight() true so it fills whatever height
// calculateSectionLayout has left after the fixed header/command sections
// and buttons -- the same "grow to fill" mechanism Config Apps Menu's app
// list uses.
//
// The viewport owns its own self-contained inner border (with a
// scroll-percent bottom border on overflow), rendered inside this section's
// contentRenderer closure, so the section itself is borderless
// (SetBorderless) to avoid a double-nested border.
func newStreamOutputSection(id string, box *ProgramBoxModel) *displayengine.MenuModel {
	m := displayengine.NewMenuModel(id, "", "", nil)
	m.SetSubMenuMode(true)
	m.SetIsDialog(false)
	m.SetButtons([]displayengine.ButtonDef{})
	m.SetMaximized(true)
	m.SetVariableHeight(true)
	m.SetShowLockGutter(false)
	m.SetNoLeftMargin(true)
	m.SetBorderless(true)
	m.SetNonFocusable(true)
	m.SetWantsAllMessages(true)
	// This section renders its own console-styled viewport, not the
	// dialog's usual background -- see SectionBackgrounder. Still needed
	// for the viewport's blank padding rows (plain, unstyled content with
	// no ANSI of their own). ContentRenderer refreshes it on every render so
	// it follows the current tint.
	m.SetSectionOwnBackground(displayengine.OutputConsoleStyle())

	// Always maximized in practice (see newProgramBox), so calculateSectionLayout's
	// Pass 1 natural-height query (menu_sections.go's expandableNaturalTotal, used
	// only in the non-maximized shrink path) should never actually run for this
	// section -- but report a real, generous value rather than the generic
	// contentRenderer fallback (1 + BorderHeight()) in case a future caller ever
	// constructs a non-maximized ProgramBox.
	m.SectionHeightOverride = func(width int) int {
		return 20
	}

	m.ContentRenderer = func(contentWidth int) string {
		ctx := displayengine.GetActiveContext()
		// The content area uses the output tint; the border and scrollbar
		// keep the session's own. With no scrollbar shown, its empty column
		// takes the output's background so the content stays flush with
		// the border.
		output := displayengine.OutputConsoleStyle()
		m.SetSectionOwnBackground(output)
		outputBG := lipgloss.NewStyle().
			Background(output.GetBackground()).
			Foreground(output.GetForeground())
		box.sv.SetStyle(outputBG)

		scrollCtx := ctx
		sbInfo := displayengine.ComputeScrollbarInfo(box.sv.TotalLineCount(), box.sv.Height(), box.sv.YOffset(), box.sv.Height())
		if !sbInfo.Needed || !displayengine.IsScrollbarEnabled() {
			scrollCtx.ContentBackground = outputBG
		}
		viewportContent := displayengine.MaintainBackground(box.sv.View(), output)
		viewportContent = displayengine.ApplyScrollbar(&box.Scroll, viewportContent, box.sv.TotalLineCount(), box.sv.Height(), box.sv.YOffset(), ctx.LineCharacters, scrollCtx)

		viewportStyle := output.Padding(0, 0)
		viewportStyle = displayengine.ApplyInnerBorderCtx(viewportStyle, box.focused, ctx)
		viewportStyle = viewportStyle.BorderBottom(false)

		borderedViewport := displayengine.InjectBorderFlags(
			viewportStyle.Height(box.sv.Height()).Render(viewportContent),
			ctx.BorderFlags, ctx.Border2Flags, false)

		totalWidth := box.sv.Width() + displayengine.ScrollbarGutterWidth + 2
		borderedViewport = strings.TrimSuffix(borderedViewport, "\n")
		if box.Scroll.Info.Needed {
			borderedViewport = borderedViewport + "\n" + displayengine.BuildScrollPercentBottomBorder(totalWidth, box.sv.ScrollPercent(), box.focused, ctx)
		} else {
			borderedViewport = borderedViewport + "\n" + displayengine.BuildPlainBottomBorder(totalWidth, box.focused, ctx)
		}
		return borderedViewport
	}

	m.ExtraHitRegions = func(offsetX, offsetY, baseZ int) []displayengine.HitRegion {
		var regions []displayengine.HitRegion
		layout := displayengine.GetLayout()

		regions = append(regions, displayengine.HitRegion{
			ID:     id + ".viewport",
			X:      offsetX + layout.SingleBorder(),
			Y:      offsetY + layout.SingleBorder(),
			Width:  box.sv.Width(),
			Height: box.sv.Height(),
			ZOrder: baseZ + 10,
			Label:  "Output Viewport",
			Help: &displayengine.HelpContext{
				ScreenName: box.title,
				PageTitle:  "Output Viewer",
				PageText:   "Displays the live output of a running command or script.",
				ItemText:   "Scroll with the mouse wheel or use Home/End/PgUp/PgDn to review output.",
			},
		})

		if displayengine.ActiveAppearance().Scrollbar && box.Scroll.Info.Needed {
			sbX := offsetX + layout.SingleBorder() + box.sv.Width()
			sbTopY := offsetY + layout.SingleBorder()
			regions = append(regions, box.Scroll.HitRegions(sbX, sbTopY, baseZ+20, "Output")...)
		}

		return regions
	}

	m.SetUpdateInterceptor(func(msg tea.Msg, menu *displayengine.MenuModel) (tea.Cmd, bool) {
		// Centralized scrollbar processing first (throttling, clicks, dragging) --
		// same pattern the pre-migration wrapper used at the top of its own Update.
		if newOff, cmd, changed := box.Scroll.Update(msg, box.sv.YOffset(), box.sv.TotalLineCount(), box.sv.Height()); changed {
			box.sv.SetYOffset(newOff)
			return cmd, true
		}

		switch m := msg.(type) {
		case tea.KeyPressMsg:
			switch m.String() {
			case "home":
				box.sv.GotoTop()
				return nil, true
			case "end":
				box.sv.GotoBottom()
				return nil, true
			}
		case displayengine.LayerHitMsg, displayengine.LayerWheelMsg,
			tea.MouseClickMsg, tea.MouseWheelMsg, tea.MouseMotionMsg, tea.MouseReleaseMsg:
			// Mouse/hit messages are already fully handled by box.Scroll.Update
			// above; don't also forward them into sv.ViewUpdate (matches the
			// pre-migration wrapper's explicit exclusion, avoiding focus
			// side-effects from the inner bubbles/viewport's own mouse handling).
			return nil, true
		}

		return box.sv.ViewUpdate(msg), true
	})

	m.OnResize = func(width, height int) {
		innerW := width - displayengine.ScrollbarGutterWidth - displayengine.GetLayout().BorderWidth()
		innerH := height - displayengine.GetLayout().BorderHeight()
		box.sv.SetSize(innerW, innerH)
		displayengine.SetActiveOutputWidth(innerW)
		box.sv.ReRenderWith(pbRenderFn())
	}

	return m
}
