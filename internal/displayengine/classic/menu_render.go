package classic

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// renderCheckboxGlyphSplit renders a 3-rune checkbox/radio glyph (e.g. "[✓]",
// "( )", " x "), applying bracketStyle to the outer two characters (the
// brackets/parens, or their blank placeholder when bare) and contentStyle to
// the inner checkmark/bullet/space character.
func renderCheckboxGlyphSplit(cb string, contentStyle, bracketStyle lipgloss.Style) string {
	runes := []rune(cb)
	if len(runes) < 3 {
		return contentStyle.Render(cb)
	}
	return bracketStyle.Render(string(runes[0])) +
		contentStyle.Render(string(runes[1:len(runes)-1])) +
		bracketStyle.Render(string(runes[len(runes)-1]))
}

// checkboxStylePair resolves the content and bracket theme styles for a
// checkbox/radio glyph, from the state-suffixed tag family a ds2theme may
// define: Checkbox|Radio + Brackets? + On|Off + Focused?, e.g. "CheckboxOn",
// "RadioBracketsOffFocused". isRadio picks Checkbox vs Radio; on picks On vs
// Off; focused appends the Focused suffix. Each tag is optional -- semstyle
// falls a Radio tag back to its Checkbox equivalent, and any Focused tag
// back further to the generic TagFocused (see the Checkboxes section of
// .FALLBACKS.ds2theme, registered once per process), so a theme need not
// define every combination itself. disabled routes both through ResolveDisabledStyle
// instead (a whole disabled section, or a single locked item) -- an
// explicit "<...>Disabled" tag if the theme defines one, else the normal
// style dimmed.
func checkboxStylePair(isRadio, on, focused, disabled bool) (content, bracket lipgloss.Style) {
	base := "Checkbox"
	if isRadio {
		base = "Radio"
	}
	state := "Off"
	if on {
		state = "On"
	}
	suffix := ""
	if focused {
		suffix = "Focused"
	}
	contentTag := base + state + suffix
	bracketTag := base + "Brackets" + state + suffix
	if disabled {
		content, _ = ResolveDisabledStyle(contentTag)
		bracket, _ = ResolveDisabledStyle(bracketTag)
		return content, bracket
	}
	content = theme.ThemeSemanticStyle("{{|" + contentTag + "|}}")
	bracket = theme.ThemeSemanticStyle("{{|" + bracketTag + "|}}")
	return content, bracket
}

// RenderCheckboxGlyph draws a list row's checkbox the way menu lists do: the
// user's checkbox brackets setting, line or ASCII glyphs, and the theme's
// Checkbox styles (dimmed when disabled). focused is the row's keyboard
// focus.
func RenderCheckboxGlyph(checked, focused, disabled bool) string {
	ctx := GetActiveContext()
	content, bracket := checkboxStylePair(false, checked, focused, disabled)
	return renderCheckbox(false, checked, ctx.LineCharacters, focused, ctx.CheckboxBrackets, content, bracket)
}

// RenderBoxBrackets returns a list row's menu brackets: the brackets when
// focused and Menu Brackets is on, else blanks of the same width.
func RenderBoxBrackets(focused bool, bg lipgloss.Style) (open, closeCh string) {
	return boxBracketSlots(focused, GetActiveContext(), bg)
}

// RenderSomeCheckedGlyph is RenderCheckboxGlyph's "some checked" form (see
// glyphs.CheckSome), for a checkbox standing for several: styled and
// bracketed as a checked one.
func RenderSomeCheckedGlyph(focused, disabled bool) string {
	ctx := GetActiveContext()
	content, bracket := checkboxStylePair(false, true, focused, disabled)
	cb := checkSomeBare
	if focused || ctx.CheckboxBrackets == "always" || ctx.CheckboxBrackets == "selected" {
		cb = checkSome
	}
	return renderCheckboxGlyphSplit(cb, content, bracket)
}

// renderCheckbox selects the correct glyph for a checkbox or radio button and renders it.
//
// focused is the row's actual keyboard-focus state; brackets/parens always
// show when true regardless of mode, otherwise the cursor position would be
// illegible in "never" mode. mode is the user's ui.checkbox_brackets or
// ui.radio_brackets setting:
//
//	"never"    -- only the focused row is bracketed.
//	"selected" -- bracketed when focused OR checked (the historical default).
//	"always"   -- every row is bracketed.
//
// When brackets are hidden, the glyph renders "bare" (no brackets/parens,
// same width, but the checkmark/bullet still shows if checked). Flow/grid
// lists don't respect the user setting -- pass mode="always" and
// focused=true to keep them bracketed unconditionally.
//
// contentStyle/bracketStyle (typically from checkboxStylePair) are separate
// so a caller can drive bracket visibility independently of glyph color --
// e.g. a flow list forces brackets on but still wants color to reflect real
// keyboard focus, not the forced bracket state.
func renderCheckbox(isRadio, checked, lineChars, focused bool, mode string, contentStyle, bracketStyle lipgloss.Style) string {
	showBrackets := focused
	if !showBrackets {
		switch mode {
		case "always":
			showBrackets = true
		case "selected":
			showBrackets = checked
		}
		// "never" (or any unrecognized value) leaves showBrackets false.
	}

	var cb string
	if lineChars {
		switch {
		case isRadio:
			cb = radioOffBare
			if checked {
				cb = radioOnBare
			}
			if showBrackets {
				cb = radioOff
				if checked {
					cb = radioOn
				}
			}
		default:
			cb = checkOffBare
			if checked {
				cb = checkOnBare
			}
			if showBrackets {
				cb = checkOff
				if checked {
					cb = checkOn
				}
			}
		}
	} else {
		switch {
		case isRadio:
			cb = radioOffBareAscii
			if checked {
				cb = radioOnBareAscii
			}
			if showBrackets {
				cb = radioOffAscii
				if checked {
					cb = radioOnAscii
				}
			}
		default:
			cb = checkOffBareAscii
			if checked {
				cb = checkOnBareAscii
			}
			if showBrackets {
				cb = checkOffAscii
				if checked {
					cb = checkOnAscii
				}
			}
		}
	}
	return renderCheckboxGlyphSplit(cb, contentStyle, bracketStyle)
}

// listScrollPercent returns the current scroll position in [0.0, 1.0] for the list.
func (m *MenuModel) listScrollPercent() float64 {
	var offset, total int
	if m.variableHeight {
		offset = m.ViewStartY
		total = m.lastScrollTotal
	} else if m.FlowColumns >= 2 && m.MaxFlowRows > 0 {
		offset = m.ViewStartY
		total = m.ScrollTotal()
	} else {
		offset = m.ViewStartY
		total = len(m.items)
	}
	maxOff := total - m.Layout.ViewportHeight
	if maxOff <= 0 {
		return 1.0
	}
	pct := float64(offset) / float64(maxOff)
	if pct > 1.0 {
		pct = 1.0
	}
	return pct
}

// ViewString renders the menu content as a string (for compositing)
func (m *MenuModel) ViewString() string {
	if m.width == 0 {
		return ""
	}

	// A changed header redraws this menu (its list keeps its own cache).
	if m.header != nil && m.subMenuMode {
		if hv := m.header.ViewString(); hv != m.lastHeaderView {
			m.lastHeaderView = hv
			m.cacheValid = false
		}
	}

	m.pendingViewStamp, _ = m.viewStamp()
	if cachedView, valid := m.CheckCache(); valid {
		if verifyViewCachePath != "" {
			return m.verifyCachedView(cachedView)
		}
		return cachedView
	}
	return m.renderView()
}

// renderView draws the menu, caching the result (see ViewString).
func (m *MenuModel) renderView() string {
	// Plain-text kind: a single borderless, theme-styled line -- e.g. a
	// dialog's subtitle expressed as its own content section. Checked before
	// subMenuMode since a plain-text section never wants viewSubMenu's border.
	// Empty text (a subtitle not yet set) renders as nothing, not viewSubMenu's
	// bordered empty-list box.
	if m.isPlainTextKind {
		if m.plainText == "" {
			return ""
		}
		return m.saveCacheable(m.viewPlainText())
	}

	// Borderless contentRenderer sections (e.g. a header or streaming
	// viewport section that renders its own fully self-contained content,
	// optionally with its own inner border) skip viewSubMenu's outer
	// bordered-box wrap entirely -- same bypass plainText uses, generalized
	// for content that isn't a single themed text line.
	if m.borderless && m.ContentRenderer != nil {
		return m.SaveCache(m.ContentRenderer(m.width))
	}

	// In Sub-menu mode, we render a simpler view without the global backdrop logic
	if m.subMenuMode {
		return m.saveCacheable(m.viewSubMenu())
	}

	// Sections-based layout: stack sub-menus inside the outer border.
	if len(m.contentSections) > 0 {
		return m.viewWithSections()
	}

	if m.flowMode {
		return m.saveCacheable(m.renderFlow())
	}

	styles := GetStyles()
	ctx := GetActiveContext()

	// 1. Render core list content with scrollbar
	listView := m.renderVerticalListBlock(ctx)

	// 2. Wrap list in its own inner border (only for non-subMenu mode)
	// Full dialogs use a nested "border-in-border" look.
	listStyle := styles.Dialog.Padding(0, 0, 0, 0)
	listStyle = ApplyInnerBorder(listStyle, m.focused, ctx.LineCharacters)
	listStyle = listStyle.BorderBottom(false)
	borderedList := InjectBorderFlags(listStyle.Render(listView), styles.BorderFlags, styles.Border2Flags, false)
	borderedList = ScrollbarOnBorder(&m.Scroll, borderedList, true, false, m.Scroll.Info.TotalItems, m.Layout.ViewportHeight, m.ViewStartY, ctx.LineCharacters, listStyle.GetBorderRightBackground())
	totalWidth := m.list.Width() + 2
	borderedList = strings.TrimSuffix(borderedList, "\n")

	// 3. Add bottom border (AE or Scroll Percent)
	showAEFocus := m.focused && m.loadingText == "" && !m.SelectedItem().IsSubItem && !m.SelectedItem().IsAddInstance && !m.SelectedItem().IsEditing
	if m.groupedMode {
		pct := -1.0
		if m.Scroll.Info.Needed {
			pct = m.listScrollPercent()
		}
		borderedList = borderedList + "\n" + BuildAEBottomBorder(totalWidth, 1+aeAddLead, showAEFocus, m.activeColumn, pct, ctx)
	} else if m.Scroll.Info.Needed {
		borderedList = borderedList + "\n" + BuildScrollPercentBottomBorder(totalWidth, m.listScrollPercent(), m.focused, ctx)
	} else {
		borderedList = borderedList + "\n" + BuildPlainBottomBorder(totalWidth, m.focused, ctx)
	}

	// 4. Add AE top border
	if m.groupedMode {
		if nl := strings.Index(borderedList, "\n"); nl >= 0 {
			borderedList = BuildAETopBorder(totalWidth, 1+aeAddLead, showAEFocus, m.activeColumn, ctx) + borderedList[nl:]
		}
	}

	// 5. Build Content Area
	layout := GetLayout()
	contentWidth := m.GetInnerContentWidth()
	innerBoxWidth := contentWidth - layout.ContentMarginWidth()

	buttonRow := m.renderSimpleButtons(innerBoxWidth)
	borderedButtonBox := m.renderButtonBox(buttonRow, innerBoxWidth)

	marginStyle := lipgloss.NewStyle().
		Background(styles.Dialog.GetBackground()).
		Padding(0, layout.ContentSideMargin)

	paddedList := marginStyle.Width(contentWidth).Render(borderedList)
	paddedButtons := marginStyle.Width(contentWidth).Render(borderedButtonBox)

	var innerParts []string
	if m.shownSubtitle() != "" {
		subtitleStyle := styles.Dialog.
			Width(contentWidth).
			Padding(0, layout.ContentSideMargin).
			Align(lipgloss.Left).
			Border(lipgloss.Border{})

		subStr := RenderThemeText("{{|Subtitle|}}"+m.shownSubtitle(), styles.Dialog)
		innerParts = append(innerParts, subtitleStyle.Render(subStr))
	}
	innerParts = append(innerParts, paddedList)
	innerParts = append(innerParts, paddedButtons)

	// Combine all parts
	content := lipgloss.JoinVertical(lipgloss.Left, innerParts...)

	// Force total content height to match the calculated budget
	// only if maximized. Otherwise it should have its intrinsic height.
	if m.maximized {
		heightBudget := m.Layout.Height - layout.BorderHeight()
		if m.Layout.LargeTitleBar {
			heightBudget -= LargeTitleBarOverhead
		}
		if heightBudget > 0 {
			content = lipgloss.NewStyle().
				Height(heightBudget).
				Background(styles.Dialog.GetBackground()).
				Render(content)
		}
	}

	// Determine target height for the outer dialog
	targetHeight := 0
	if m.maximized {
		targetHeight = m.height
	}

	// Wrap in bordered dialog with title embedded in border
	var dialog string
	if m.title != "" {
		dialog = m.renderBorderWithTitle(content, contentWidth, targetHeight, m.focused, m.borderStyle == BorderStyleRounded, "Title")
	} else {
		// No title: use focus-aware inner rounded border
		// We must ensure the style width accounts for the layout's actual visual borders
		dialogStyle := lipgloss.NewStyle().
			Background(styles.Dialog.GetBackground()).
			Width(contentWidth + layout.BorderWidth())

		dialogStyle = ApplyInnerBorder(dialogStyle, m.focused, styles.LineCharacters)
		if targetHeight > 0 {
			dialogStyle = dialogStyle.Height(targetHeight)
		}
		dialog = InjectBorderFlags(dialogStyle.Render(content), styles.BorderFlags, styles.Border2Flags, true)
	}

	// Save to cache before returning
	return m.SaveCache(dialog)
}

// Layers returns a single layer with the menu content for visual compositing
func (m *MenuModel) Layers() []*lipgloss.Layer {
	return []*lipgloss.Layer{
		lipgloss.NewLayer(m.ViewString()).Z(ZScreen).ID(m.id),
	}
}

// SetIsDialog marks the menu as a modal dialog, raising its hit-region Z priority above screen regions
func (m *MenuModel) SetIsDialog(isDialog bool) {
	m.isDialog = isDialog
}

// MinHeight returns the minimum content-area height for this menu to remain usable
// (buttons visible with the viewport at its 3-line clamp floor). Only meaningful for
// maximized menus; returns 0 for non-maximized so MinDialogHeight applies instead.
// Used by AppModel to limit log panel expansion.
//
// Derived from the inverse of calculateLayout's maxListHeight formula:
//
//	flat-button path: maxListHeight = h - 5 - subtitleH  →  h = 8 + subtitleH at floor=3
//	no-button path:   maxListHeight = h - 4 - subtitleH  →  h = 7 + subtitleH at floor=3
func (m *MenuModel) MinHeight() int {
	if !m.maximized {
		return 0
	}
	subtitleH := m.Layout.SubtitleHeight // real rendered height stored by calculateLayout
	base := 8 + subtitleH                // flat-button minimum (bordered buttons drop to flat first)
	if !m.showButtons {
		base = 7 + subtitleH
	}
	// Large titlebar is part of the overhead; use the stored decision so the
	// adaptive fallback in calculateLayout and the panel ceiling stay in sync.
	if m.Layout.LargeTitleBar {
		base += LargeTitleBarOverhead
	}
	return base
}

// renderBorderWithTitle draws content in this menu's titled box at
// contentWidth. A title too wide for that would grow the box past it, over
// whatever sits beside it: the title controls' labels are shortened, the
// widest first and a step at a time (see titleControlStep), until it fits,
// and then a section's title itself is cut short.
func (m *MenuModel) renderBorderWithTitle(content string, contentWidth int, targetHeight int, focused bool, rounded bool, titleTag string) string {
	m.titleControlStep = nil
	m.cutTitle = false
	out := m.renderTitledBox(content, contentWidth, targetHeight, focused, rounded, titleTag)
	tooWide := func() bool { return boxTopWidth(out) > contentWidth+GetLayout().BorderWidth() }
	defer func() { m.cutTitle = false }()
	cut := func() string {
		if m.subMenuMode && tooWide() {
			m.cutTitle = true
			out = m.renderTitledBox(content, contentWidth, targetHeight, focused, rounded, titleTag)
		}
		return out
	}
	if len(m.titleControls) == 0 {
		return cut()
	}
	m.titleControlStep = make([]int, len(m.titleControls))
	ctx := GetActiveContext()
	for tooWide() {
		widest, widestW := -1, 0
		for i, c := range m.titleControls {
			if nextTitleControlStep(c, m.titleControlStep[i]) < 0 {
				continue
			}
			if w := WidthWithoutZones(titleControlLabel(c, m.titleControlStep[i], ctx, false)); w > widestW {
				widest, widestW = i, w
			}
		}
		if widest < 0 {
			break // nothing left to shorten
		}
		m.titleControlStep[widest] = nextTitleControlStep(m.titleControls[widest], m.titleControlStep[widest])
		out = m.renderTitledBox(content, contentWidth, targetHeight, focused, rounded, titleTag)
	}
	return cut()
}

// titleMinWidth returns the inner width a dialog's title bar needs, measured
// by drawing it: in the border, and as a large title bar when Large Title
// Bars is on, since the height may still drop it. Submenus cut their titles
// instead, so they need none.
func (m *MenuModel) titleMinWidth() int {
	if m.title == "" || m.subMenuMode || m.frameTitle != nil {
		return 0
	}
	saveLarge, saveBG, saveStep, saveCut := m.Layout.LargeTitleBar, m.sectionLineBackgrounds, m.titleControlStep, m.cutTitle
	defer func() {
		m.Layout.LargeTitleBar, m.sectionLineBackgrounds, m.titleControlStep, m.cutTitle = saveLarge, saveBG, saveStep, saveCut
	}()
	m.titleControlStep, m.cutTitle = nil, false
	need := 0
	for _, large := range []bool{false, ActiveAppearance().LargeTitleBars} {
		m.Layout.LargeTitleBar = large
		need = max(need, boxTopWidth(m.renderTitledBox("", 1, 0, true, false, "Title"))-GetLayout().BorderWidth())
	}
	return need
}

// nextTitleControlStep returns the shortening step after step for c, or -1
// when it can't shorten further. A control without a Short label goes
// straight to its key letter.
func nextTitleControlStep(c TitleControl, step int) int {
	switch {
	case step == titleControlFull && c.Short != "":
		return titleControlShort
	case step < titleControlKey:
		return titleControlKey
	}
	return -1
}

// boxTopWidth returns the drawn width of box's first row.
func boxTopWidth(box string) int {
	if nl := strings.IndexByte(box, '\n'); nl >= 0 {
		box = box[:nl]
	}
	return WidthWithoutZones(box)
}

// renderTitledBox is renderBorderWithTitle at the current titleControlStep.
func (m *MenuModel) renderTitledBox(content string, contentWidth int, targetHeight int, focused bool, rounded bool, titleTag string) string {
	align := GetActiveContext().DialogTitleAlign
	if m.subMenuMode {
		align = GetActiveContext().SubmenuTitleAlign
		if m.disabled {
			titleTag = DisabledTagRef("TitleSubMenu")
		} else if focused {
			titleTag = "TitleSubMenuFocused"
		} else {
			titleTag = "TitleSubMenu"
		}
	}

	if !m.subMenuMode {
		switch m.dialogType {
		case DialogTypeConfirm:
			titleTag = "TitleQuestion"
		case DialogTypeWarning:
			titleTag = "TitleWarning"
		case DialogTypeError:
			titleTag = "TitleError"
		case DialogTypeSuccess:
			titleTag = "TitleSuccess"
		}
	}

	ctx := GetActiveContext()
	if m.darkBorder {
		ctx.BorderColor, ctx.BorderFlags = ctx.Border2Color, ctx.Border2Flags
	}
	ctx.Type = m.dialogType
	ctx.AngledBorder = m.borderStyle == BorderStyleAngled
	ctx.SquareBorder = m.borderStyle == BorderStyleSquare
	// Use pre-computed layout decision; submenus always use small titlebar.
	ctx.LargeTitleBars = m.Layout.LargeTitleBar
	if m.disabled {
		ctx = ctx.WithDisabledBorders()
	}
	tbs := m.State()
	tbs.Show = m.title != "" && (!m.subMenuMode || m.submenuWidgets)
	tbs.Changed = m.titleChanged != nil && m.titleChanged()
	tbs.MarksChanges = m.titleChanged != nil
	tbs.FixedWidth = m.cutTitle
	if m.titleSpinnerIndicator != nil {
		tbs.SpinnerIndicator, tbs.SpinnerIndicatorRight = m.titleSpinnerIndicator()
	} else if m.loadingText != "" {
		tbs.SpinnerIndicator, tbs.SpinnerIndicatorRight = m.titleSpinner.Indicators()
	}
	lineBackgrounds := m.sectionLineBackgrounds
	m.sectionLineBackgrounds = nil
	tbs.RightSegments = m.titleControlPieces(ctx, false)
	if len(tbs.RightSegments) > 0 {
		tbs.LargeRightSegment = m.largeTitleControlsSegment
	}
	rawTitle := m.title
	if icons := m.ownTitleIcons(); len(icons) > 0 {
		tbs.Show = true
		tbs.Widgets = icons
		tbs.Focused, tbs.ActiveWidget, tbs.PressedWidget = false, "", ""
	}
	if m.frameTitle != nil {
		// An enclosing frame's title, with its widgets after the controls.
		_, avail, widgets := m.frameTitleLayout(contentWidth, ctx)
		tbs.Show = len(widgets) > 0
		tbs.Widgets = widgets
		tbs.Focused, tbs.ActiveWidget, tbs.PressedWidget = false, "", ""
		rawTitle = m.frameTitle.Render(avail, focused || m.TitleBarFocused(), ctx)
		titleTag = "RAW"
	}
	rendered := renderBorderedBoxCtxImpl(rawTitle, content, contentWidth, targetHeight, focused || m.TitleBarFocused(), true, rounded, align, titleTag, ctx, lineBackgrounds, tbs)
	if m.bottomBorderLabel != "" || m.bottomBorderRightLabel != "" {
		lines := strings.Split(rendered, "\n")
		if n := len(lines); n > 0 {
			// BuildDualLabelBottomBorderCtx wants the box's full visual width
			// (including the two side border columns), unlike
			// RenderBorderedBoxCtx's contentWidth which is inner-only.
			totalW := contentWidth + GetLayout().BorderWidth()
			right := m.bottomBorderRightLabel
			if right != "" {
				// Room after the left label and its tees, the right label's
				// tees, and a border character at each end.
				room := totalW - 2 - 4
				if m.bottomBorderLabel != "" {
					room -= lipgloss.Width(m.bottomBorderLabel) + 2
				}
				if room < 1 {
					right = ""
				} else if lipgloss.Width(right) > room {
					right = TruncateRight(right, room)
				}
			}
			lines[n-1] = BuildDualLabelBottomBorderCtx(totalW, m.bottomBorderLabel, right, focused || m.TitleBarFocused(), ctx)
			rendered = strings.Join(lines, "\n")
		}
	}
	return rendered
}

func (m *MenuModel) viewSubMenu() string {
	styles := GetStyles()
	layout := GetLayout()
	ctx := GetActiveContext()

	// The target outer dimensions
	contentWidth := m.width - layout.BorderWidth()

	// 1. Build inner content components
	var innerParts []string
	if m.shownSubtitle() != "" {
		subtitleStyle := styles.Dialog.
			Width(contentWidth).
			Padding(0, layout.ContentSideMargin).
			Align(lipgloss.Left).
			Border(lipgloss.Border{})

		subStr := RenderThemeText("{{|Subtitle|}}"+m.shownSubtitle(), styles.Dialog)
		innerParts = append(innerParts, subtitleStyle.Render(subStr))
	}
	if m.header != nil && !m.headerBottom {
		innerParts = append(innerParts, m.header.ViewString())
	}

	// The list or flow content starts below what's already stacked; its
	// scrollbar goes on the right border beside just those rows (see below).
	scrollRow := -1
	if len(m.contentSections) == 0 && m.ContentRenderer == nil {
		scrollRow = layout.SingleBorder()
		if len(innerParts) > 0 {
			scrollRow += lipgloss.Height(lipgloss.JoinVertical(lipgloss.Left, innerParts...))
		}
	}

	// Borderless sections that hand their scrollbar to this box's border.
	type handedScrollbar struct {
		row   int
		child *MenuModel
	}
	var handed []handedScrollbar

	// Render core list (or flow layout if flowMode is set)
	if len(m.contentSections) > 0 {
		// A submenu that's itself sectioned (e.g. the Appearance Settings
		// preview, composed of header/backdrop/help/strip leaf sections) --
		// sizing already ran via SetSize -> calculateLayout ->
		// calculateSectionLayout regardless of subMenuMode, so this just
		// joins each already-sized child's own rendering, same as
		// viewWithSections does for the non-submenu dialog case.
		var parts []string
		row := layout.SingleBorder()
		if len(innerParts) > 0 {
			row += lipgloss.Height(lipgloss.JoinVertical(lipgloss.Left, innerParts...))
		}
		for _, sec := range m.contentSections {
			view := sec.ViewString()
			if child, ok := sec.(*MenuModel); ok && child.borderScroll != nil {
				handed = append(handed, handedScrollbar{row: row, child: child})
			}
			parts = append(parts, view)
			row += lipgloss.Height(view)
		}
		content := lipgloss.JoinVertical(lipgloss.Left, parts...)
		leftPad := layout.ContentSideMargin
		if m.noLeftMargin {
			leftPad = 0
		}
		paddedContent := lipgloss.NewStyle().
			Padding(0, 0, 0, leftPad).
			Width(contentWidth).
			Render(content)
		innerParts = append(innerParts, paddedContent)
	} else if m.ContentRenderer != nil {
		innerParts = append(innerParts, m.ContentRenderer(contentWidth))
	} else if m.flowMode {
		// renderFlowContent's own lineStyle adds 2 back (Padding(0,1)'s
		// compensation for its other caller, renderFlow, which pre-subtracts
		// 2); mirror that pre-subtraction here so the returned lines are
		// exactly contentWidth, not contentWidth+2.
		flowWidth := contentWidth - 2
		if flowWidth < 1 {
			flowWidth = 1
		}
		innerParts = append(innerParts, m.renderFlowContent(flowWidth))
	} else {
		content := m.renderVerticalListBlock(ctx)
		leftPad := layout.ContentSideMargin
		if m.noLeftMargin {
			leftPad = 0
		}
		paddedContent := lipgloss.NewStyle().
			Padding(0, 0, 0, leftPad).
			Width(contentWidth).
			Render(content)
		innerParts = append(innerParts, paddedContent)
	}

	// Render buttons (if any)
	buttons := m.GetButtonSpecsForState()
	if len(buttons) > 0 {
		useBorders := m.Layout.ButtonHeight == DialogButtonHeight
		buttonView := renderCenteredButtonsImpl(contentWidth, useBorders, ctx, buttons...)
		innerParts = append(innerParts, buttonView)
	}

	combined := lipgloss.JoinVertical(lipgloss.Left, innerParts...)

	// 2. Wrap in bordered dialog
	footer := ""
	maxHeight := m.height
	if m.header != nil && m.headerBottom {
		footer = m.header.ViewString()
		maxHeight -= lipgloss.Height(footer) - layout.SingleBorder()
	}
	targetHeight := lipgloss.Height(combined) + 2
	if m.maximized {
		targetHeight = maxHeight
	} else if targetHeight > maxHeight {
		targetHeight = maxHeight
	}
	result := m.renderBorderWithTitle(combined, contentWidth, targetHeight, m.focusedSub || m.frameFocused, true, "Title")
	m.lastBoxWidth = boxTopWidth(result)
	if scrollRow >= 0 && m.Scroll.Info.Needed {
		info := m.Scroll.Info
		offset := min(max(m.ViewStartY, 0), max(info.TotalItems-info.VisibleItems, 0)) // as the renderers clamp it
		result = ScrollbarOnBorderAt(&m.Scroll, result, scrollRow, info.Height, info.TotalItems, info.VisibleItems, offset, ctx.LineCharacters, ctx.Dialog.GetBackground())
	}
	for _, h := range handed {
		if info := h.child.borderScroll.Info; info.Needed {
			result = ScrollbarOnBorderAt(h.child.borderScroll, result, h.row, info.Height, info.TotalItems, info.VisibleItems, h.child.borderScrollOffset(), ctx.LineCharacters, ctx.Dialog.GetBackground())
		}
	}
	// 3. The scroll percent on the list's bottom edge: the footer's top edge
	// when there is one, else the bottom border, which also carries the
	// footer bar.
	scrolled := (!m.flowMode || m.MaxFlowRows > 0) && m.Scroll.Info.Needed
	pct := ""
	if scrolled {
		pct = fmt.Sprintf("%3d%%", int(m.listScrollPercent()*100))
	}
	if footer != "" {
		result = m.joinFooter(result, footer, pct)
		pct, scrolled = "", false
	}
	if lastNL := strings.LastIndex(result, "\n"); lastNL >= 0 {
		focused := m.focusedSub || m.frameFocused
		switch {
		case m.footerBar != nil:
			m.footerBarY = strings.Count(result, "\n")
			result = result[:lastNL+1] + m.footerBarLine(m.width, true, focused, pct, true, ctx)
		case scrolled:
			result = result[:lastNL+1] + BuildScrollPercentBottomBorder(m.width, m.listScrollPercent(), focused, ctx)
		}
	}
	return result
}

// footerJunction returns the junction joining a side edge (heavy or not)
// to a top edge drawn with horizontal, on the left or right side.
func footerJunction(left, heavySide bool, horizontal rune) string {
	switch {
	case horizontal == '═':
		return map[bool]string{true: "╠", false: "╣"}[left]
	case heavySide && horizontal == '━':
		return map[bool]string{true: "┣", false: "┫"}[left]
	case heavySide:
		return map[bool]string{true: "┠", false: "┨"}[left]
	case horizontal == '━':
		return map[bool]string{true: "┝", false: "┥"}[left]
	}
	return map[bool]string{true: "├", false: "┤"}[left]
}

// joinFooter draws footer in place of box's bottom border (see SetFooter),
// its top edge a divider joining box's side edges with the scroll percent
// pct, recording the row it starts on.
func (m *MenuModel) joinFooter(box, footer, pct string) string {
	lines := strings.Split(box, "\n")
	lines = lines[:len(lines)-1]
	m.footerY = len(lines)
	footerLines := strings.Split(footer, "\n")
	m.footerBottomY = m.footerY + len(footerLines) - 1
	footerLines[0] = m.footerBarLine(m.width, false, m.focusedSub || m.frameFocused, pct, false, GetActiveContext())
	return strings.Join(append(lines, footerLines...), "\n")
}

// viewPlainText renders a single line of theme-styled text with no border --
// the plain-text Content kind's render path. Not routed through
// viewSubMenu/renderBorderWithTitle since this kind never wants a box.
func (m *MenuModel) viewPlainText() string {
	return m.renderPlainText(m.width)
}

// renderPlainText renders the plain-text kind's content at an explicit width,
// so SectionHeight can measure it at its post-layout sectionWidth without
// depending on m.width having already been assigned via SetSize.
func (m *MenuModel) renderPlainText(width int) string {
	styles := GetStyles()
	layout := GetLayout()
	leftPad := layout.ContentSideMargin
	if m.noLeftMargin {
		leftPad = 0
	}
	textStyle := styles.Dialog.
		Width(width).
		Padding(0, leftPad).
		Align(lipgloss.Left)
	rendered := textStyle.Render(RenderThemeText(m.plainTextThemeTag+m.plainText, styles.Dialog))
	if m.plainTextVPad > 0 {
		blank := textStyle.Render("")
		lines := make([]string, 0, m.plainTextVPad*2+1)
		for i := 0; i < m.plainTextVPad; i++ {
			lines = append(lines, blank)
		}
		lines = append(lines, rendered)
		for i := 0; i < m.plainTextVPad; i++ {
			lines = append(lines, blank)
		}
		rendered = lipgloss.JoinVertical(lipgloss.Left, lines...)
	}
	return rendered
}

// renderVerticalListBlock renders the core list content and records the
// scrollbar's geometry (m.Scroll.Info); the caller draws the scrollbar on the
// list's right border (see ScrollbarOnBorder). This is the single source of
// truth for list viewport rendering.
func (m *MenuModel) renderVerticalListBlock(ctx StyleContext) string {
	if m.loadingText != "" {
		styles := GetStyles()
		h := m.Layout.ViewportHeight
		if h < 1 {
			h = 1
		}
		w := m.list.Width()
		centered := lipgloss.NewStyle().
			Background(styles.Dialog.GetBackground()).
			Foreground(styles.DialogTitle.GetForeground()).
			Width(w).
			Height(h).
			Align(lipgloss.Center, lipgloss.Center).
			Render(m.loadingText)
		m.Scroll.Info = ScrollbarInfo{Height: h}
		return centered
	}

	content := m.renderVariableHeightList()

	// Ensure content is exactly ViewportHeight lines, so the box (and the
	// scrollbar on its border) spans the full viewport.
	content = strings.TrimSuffix(content, "\n")
	h := strings.Count(content, "\n") + 1
	if h < m.Layout.ViewportHeight {
		content += strutil.Repeat("\n", m.Layout.ViewportHeight-h)
	}

	total := len(m.items)
	if m.variableHeight {
		total = m.lastScrollTotal
	}
	m.Scroll.Info = ComputeScrollbarInfo(total, m.Layout.ViewportHeight, m.ViewStartY, max(h, m.Layout.ViewportHeight))
	return content
}

// RightMarginSuppressor is implemented by a content section that wants its
// own right-side content margin dropped -- e.g. because it's using that
// column itself for a control (see appearanceLayoutRow) -- mirroring
// MenuModel's own noLeftMargin flag, but as an interface since
// viewWithSections wraps arbitrary Content values, not just MenuModels.
type RightMarginSuppressor interface {
	SuppressRightMargin() bool
}

// SectionBackgrounder is implemented by a content section that renders
// itself against a background different from the dialog's own (e.g.
// ProgramBox's console viewport section) -- viewWithSections uses this to
// keep that section's own background through the outer dialog's per-line
// reprocessing (see MenuModel.sectionLineBackgrounds) instead of every line
// uniformly getting ctx.ContentBackground regardless of what the section
// itself already rendered.
type SectionBackgrounder interface {
	SectionBackground() (lipgloss.Style, bool)
}

// viewWithSections renders an outer dialog that stacks content sections (sub-menus)
// vertically inside its border, followed by a standard button row.
// This path is taken when m.contentSections is non-empty and m.subMenuMode is false.
func (m *MenuModel) viewWithSections() string {
	layout := GetLayout()
	styles := GetStyles()
	// Content width is the space inside the outer border.
	contentWidth := m.width - layout.BorderWidth()
	if contentWidth < 1 {
		contentWidth = 1
	}

	// Sections are rendered at the inset width; the margin brings them back to contentWidth.
	marginStyle := lipgloss.NewStyle().
		Background(styles.Dialog.GetBackground()).
		Padding(0, layout.ContentSideMargin)
	noRightMarginStyle := lipgloss.NewStyle().
		Background(styles.Dialog.GetBackground()).
		PaddingLeft(layout.ContentSideMargin)
	sectionWidth := contentWidth - layout.ContentMarginWidth()

	var parts []string
	var lineBackgrounds map[int]lipgloss.Style
	lineOffset := 0

	// Stack sections with margin — each section already renders its own bordered panel.
	for _, sec := range m.contentSections {
		// Use the rendered string without trimming trailing newlines that are part of the height budget.
		v := sec.ViewString()
		if v == "" {
			continue
		}
		// marginStyle/noRightMarginStyle always use Dialog's background here,
		// even for a SectionBackgrounder section -- that margin gutter sits
		// outside the section's own border and should keep matching the
		// rest of the dialog's chrome. Only the line-index entries below
		// (consumed by the outer per-line pass in renderBorderedBoxCtxImpl)
		// get the section's own background, since v's content already
		// carries its own correct styling and just needs protecting from
		// that pass's reprocessing -- the margin itself was never at risk.
		var wrapped string
		if rms, ok := sec.(RightMarginSuppressor); ok && rms.SuppressRightMargin() {
			wrapped = noRightMarginStyle.Render(v)
		} else {
			wrapped = marginStyle.Render(v)
		}
		parts = append(parts, wrapped)

		var sectionBG lipgloss.Style
		hasSectionBG := false
		if sb, ok := sec.(SectionBackgrounder); ok {
			sectionBG, hasSectionBG = sb.SectionBackground()
		}

		numLines := strings.Count(wrapped, "\n") + 1
		if hasSectionBG {
			if lineBackgrounds == nil {
				lineBackgrounds = make(map[int]lipgloss.Style)
			}
			for i := 0; i < numLines; i++ {
				lineBackgrounds[lineOffset+i] = sectionBG
			}
		}
		lineOffset += numLines
	}
	m.sectionLineBackgrounds = lineBackgrounds

	// Button row also inset by the same margin -- omitted entirely when
	// buttons are hidden (m.showButtons false), so no empty reserved row
	// remains and the expandable section correctly reclaims that space
	// (see calculateSectionLayout's buttonHeight/buttonBudget, both 0 in
	// that case).
	if m.showButtons {
		buttonRowRaw := m.renderSimpleButtons(sectionWidth)
		if m.Layout.ButtonHeight > 1 {
			buttonRowRaw = lipgloss.NewStyle().
				Height(m.Layout.ButtonHeight).
				Align(lipgloss.Center, lipgloss.Center).
				Render(buttonRowRaw)
		}
		buttonRow := marginStyle.Render(buttonRowRaw)
		parts = append(parts, buttonRow)
	}

	content := lipgloss.JoinVertical(lipgloss.Left, parts...)

	return m.SaveCache(
		m.renderBorderWithTitle(content, contentWidth, m.height, m.focused, m.borderStyle == BorderStyleRounded, "Title"),
	)
}
