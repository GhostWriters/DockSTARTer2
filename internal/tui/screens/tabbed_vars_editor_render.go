package screens

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/tui/components/enveditor"
)

func (m *TabbedVarsEditorModel) ViewString() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}

	if len(m.tabs) == 0 {
		return "No tabs loaded"
	}

	ctx := displayengine.GetActiveContext()

	var body string
	if m.splitMode {
		openIdx := m.openTabIndices()
		panes := make([]string, len(openIdx))
		for slot, i := range openIdx {
			panes[slot] = m.renderPane(i, i == m.activeTab && m.focus == envFocusEditor)
		}
		if m.layoutMode == envLayoutSideBySide {
			parts := make([]string, 0, len(panes)*2-1)
			height := lipgloss.Height(panes[0])
			for i, p := range panes {
				if i > 0 {
					parts = append(parts, m.gutterFill(ctx, true, height, i-1))
				}
				parts = append(parts, p)
			}
			body = lipgloss.JoinHorizontal(lipgloss.Top, parts...)
		} else {
			parts := make([]string, 0, len(panes)*2-1)
			for i, p := range panes {
				if i > 0 {
					parts = append(parts, m.gutterFill(ctx, false, m.fullContentWidth, i-1))
				}
				parts = append(parts, p)
			}
			body = lipgloss.JoinVertical(lipgloss.Left, parts...)
		}
	} else {
		body = m.renderPane(m.activeTab, m.focus == envFocusEditor)
	}

	layout := displayengine.GetLayout()

	// When tiled, wrap the joined panes (each already bordered on their
	// own, see renderPane) in a second, middle border -- the "tab list"
	// box -- titled with the shared tab strip, nested between the outer
	// dialog border and every individual pane's border. Clicking a tab in
	// its title jumps focus to that pane (see GetHitRegions/Update's
	// "tabbed_vars.tab-" case).
	if m.splitMode {
		middleContentWidth := m.fullContentWidth - layout.BorderWidth()
		if middleContentWidth < 1 {
			middleContentWidth = 1
		}
		widgets := m.paneLayoutWidgets()
		title := m.renderTabs(m.tabStripAvailWidth())
		body = displayengine.RenderBorderedBoxCtx(
			title,
			body,
			middleContentWidth,
			lipgloss.Height(body)+layout.BorderHeight(),
			m.focus == envFocusEditor,
			false,
			true,
			ctx.SubmenuTitleAlign,
			"RAW", // m.renderTabs() is already fully rendered per-segment
			ctx,
			displayengine.TitleBarState{Show: len(widgets) > 0, Widgets: widgets},
		)

		// Global INS/OVR for the currently focused pane, once on the tab-list
		// box's own bottom border rather than repeated on every pane (see
		// renderPane).
		modeLabel := ""
		if !m.editorIdle {
			modeLabel = "INS"
			if m.tabs[m.activeTab].editor.IsOverwrite() {
				modeLabel = "OVR"
			}
		}
		lines := strings.Split(body, "\n")
		if len(lines) > 0 {
			lines[len(lines)-1] = displayengine.BuildDualLabelBottomBorderCtx(middleContentWidth+layout.BorderWidth(), modeLabel, "", m.focus == envFocusEditor, ctx)
			body = strings.Join(lines, "\n")
		}
	}

	// Render buttons (shared row below all panes, spans the full width)
	buttons := m.renderButtons(m.fullContentWidth)

	// One shared heading above all panes instead of each pane repeating its
	// own (redundant when, as usual, every tab belongs to the same app).
	parts := []string{}
	if subtitle := m.renderSubtitleForTab(&m.tabs[m.activeTab], m.fullContentWidth, m.subtitleHeight); subtitle != "" {
		parts = append(parts, strings.TrimRight(subtitle, "\n"))
	}
	parts = append(parts, strings.TrimRight(body, "\n"), strings.TrimRight(buttons, "\n"))
	innerContent := lipgloss.JoinVertical(lipgloss.Left, parts...)

	// Apply 1-char side margin so inner components are inset from the outer border (matching menu dialogs).
	outerContentWidth := m.fullContentWidth + layout.ContentMarginWidth()
	fullContent := lipgloss.NewStyle().
		Background(ctx.Dialog.GetBackground()).
		Padding(0, layout.ContentSideMargin).
		Render(innerContent)

	// Wrap in the outer dialog border
	// outerContentWidth = m.fullContentWidth + margin = m.width - BorderWidth, so total = m.width.
	return displayengine.RenderBorderedBoxCtx(
		m.title,
		fullContent,
		outerContentWidth,
		m.height,
		m.focused,
		true, // Show indicators in the main title
		false,
		ctx.DialogTitleAlign,
		"Title",
		ctx,
		func() displayengine.TitleBarState {
			tbs := m.State()
			tbs.SpinnerIndicator, tbs.SpinnerIndicatorRight = m.currentSpinnerIndicators()
			return tbs
		}(),
	)
}

// gutterFill renders the split gutter's content: the normal blank strip, or
// (while an active drag or keyboard resize mode is in progress) a line with
// an arrow at each end, styled with the ResizeLine tag (falls back to
// ItemFocused's reverse-video block in themes that don't set it), so
// "actively resizing" reads differently from the idle divider. Unicode
// double-arrows
// (↔/↕) were considered and dropped: both are East-Asian-Width "Ambiguous",
// so a terminal can legitimately render them as 1 or 2 columns, which would
// misalign the gutter's exact column math. Instead this reuses the small-
// triangle glyphs (▸/◂/▾, Geometric Shapes block -- unambiguous width)
// already used elsewhere for expand/focus indicators (dialog_border_box.go,
// dialog_render.go), gated behind ctx.LineCharacters like every other
// Unicode/ASCII glyph pair in this codebase, with a plain-ASCII fallback.
// vertical is true for the side-by-side layout's column gutter (length =
// its height in rows -- only 1 column wide, so the line runs top-to-bottom
// with a ▴/▲ or ▾/▼-style cap at each end); false for the stacked layout's
// row gutter (length = its width in columns, line runs left-to-right with
// ◂/▸ caps).
func (m *TabbedVarsEditorModel) gutterFill(ctx displayengine.StyleContext, vertical bool, length, gutterIdx int) string {
	active := (m.gutterDrag.Dragging && m.gutterDrag.GutterIndex == gutterIdx) ||
		(m.resizingGutter && m.activeGutter == gutterIdx)
	if !active {
		bgStyle := lipgloss.NewStyle().Background(ctx.Dialog.GetBackground())
		if vertical {
			return bgStyle.Width(1).Height(length).Render("")
		}
		return bgStyle.Width(length).Height(1).Render("")
	}
	var start, end, fill string
	if vertical {
		if ctx.LineCharacters {
			start, end, fill = "▴", "▾", "│"
		} else {
			start, end, fill = "^", "v", "|"
		}
		// Styled per row, then joined by "\n": the ANSI codes RenderThemeText
		// emits only open/close once per call, but lipgloss.JoinHorizontal
		// (ViewString) splits multi-line content by "\n" before rejoining it
		// with the panes -- a single style wrapped around the whole block
		// would leave every row but the first with no active SGR code.
		rows := endCappedLine(length, start, end, fill)
		for i, r := range rows {
			rows[i] = displayengine.RenderThemeText("{{|ResizeLine|}}"+r+"{{[-]}}", ctx.Dialog)
		}
		return strings.Join(rows, "\n")
	}
	if ctx.LineCharacters {
		start, end, fill = "◂", "▸", "─"
	} else {
		start, end, fill = "<", ">", "-"
	}
	content := strings.Join(endCappedLine(length, start, end, fill), "")
	return displayengine.RenderThemeText("{{|ResizeLine|}}"+content+"{{[-]}}", ctx.Dialog)
}

// endCappedLine returns length characters: start at the first, end at the
// last, fill in between. Falls back to a single repeated fill character
// when length is too short to fit both end caps.
func endCappedLine(length int, start, end, fill string) []string {
	if length <= 0 {
		return nil
	}
	if length == 1 {
		return []string{fill}
	}
	line := make([]string, length)
	line[0] = start
	line[length-1] = end
	for i := 1; i < length-1; i++ {
		line[i] = fill
	}
	return line
}

// renderPane renders one tab's tab-row/title + bordered editor box, at pane
// idx's own paneContentWidth x paneEditorHeight (see SetSize). The bottom
// border carries the scroll % (right) always, and INS/OVR (left) only in
// Maximized mode -- when tiled, INS/OVR is global and shown once on the
// middle "tab list" box's own bottom border instead (see ViewString), since
// only one pane is ever actually being typed into. The shared subtitle
// heading is rendered in ViewString, not here. In split mode there's no
// multi-tab strip within a pane -- just this pane's own title segment;
// clicking the OTHER pane's background switches which tab is active.
func (m *TabbedVarsEditorModel) renderPane(idx int, focused bool) string {
	tab := m.tabs[idx]
	editor := tab.editor
	// The line being edited, every row it wraps to, in the input field's
	// colors (see enveditor.RemapStyles).
	if focused && m.focus == envFocusEditor && !m.editorIdle {
		dialog, field := displayengine.GetStyles().Dialog, displayengine.InputFieldStyle(true)
		row := enveditor.RemapStyles(editor.Styles().Focused, dialog.GetForeground(), dialog.GetBackground(),
			field.GetForeground(), field.GetBackground())
		editor.SetCursorRowStyles(&row)
	} else {
		editor.SetCursorRowStyles(nil)
	}
	// Sync this render-local copy's focus to what's actually being
	// rendered, rather than trusting m.tabs[idx].editor's own focus flag --
	// several focus-transition sites (Save/Refresh/Cancel/Exit buttons,
	// title-widget clicks) move the screen's own focus to envFocusButtons
	// without also calling editor.Blur(), which the native/hardware cursor
	// path tolerates (GetInputCursor checks the screen-level focus state
	// directly) but the virtual cursor doesn't -- it only renders based on
	// this Model's own internal focus, so a stale true here would show a
	// cursor in every open pane regardless of which one, if any, is
	// actually focused.
	if focused {
		editor.Focus()
	} else {
		editor.Blur()
	}
	if l, r := m.lineSpinner.Indicators(); idx == m.spinTab && l != "" {
		editor.SetLineSpinner(m.spinLine, l, r)
	}
	editorView := editor.View()
	ctx := displayengine.GetActiveContext()
	slot, _ := m.paneSlotFor(idx) // renderPane is only ever called with a rendered idx (active tab in Maximized, or one of openTabIndices() when tiled), so this always resolves when it matters below.

	// Maximized mode's single pane carries the layout-control widgets on
	// its own border, via the same TitleBarState/rightWidget mechanism the
	// outer dialog's [?]/[x] use (see paneLayoutWidgets). When tiled, those
	// widgets live on the middle "tab list" box instead (see ViewString);
	// each pane instead gets just its own Close, when there's more than
	// one open pane to close down to.
	var widgets []displayengine.WidgetDef
	if !m.splitMode {
		widgets = m.paneLayoutWidgets()
	} else if m.openCount() > 1 {
		widgets = []displayengine.WidgetDef{closeWidget()}
	}
	paneTBS := displayengine.TitleBarState{Show: len(widgets) > 0, Widgets: widgets}
	if focused && m.paneTitleFocused {
		paneTBS.Focused = true
		paneTBS.ActiveWidget = m.paneActiveWidget
	}

	var tabRow string
	if m.splitMode {
		styleTag := "TitleSubMenu"
		if focused {
			styleTag = "TitleSubMenuFocused"
		}
		// RenderBorderedBoxCtx's "RAW" title path *grows* the box to fit a
		// title (plus room for paneTBS's widgets alongside it) wider than
		// the width it was given, rather than truncating -- with several
		// narrow tiled panes, a long filename like
		// ".env.app.immich___postgres" can easily exceed its own pane's
		// share, ballooning that pane's top border wider than its bottom
		// border (rebuilt separately, below, at the un-grown width) and
		// wider than SetSize allocated. MaxRawTitleWidth computes the exact
		// budget directly (same math RenderBorderedBoxCtx uses internally
		// to decide whether it needs to grow), so truncating to it here
		// guarantees growth never triggers.
		target := m.paneContentWidth[slot] - 2
		maxTitle := displayengine.MaxRawTitleWidth(target, true, ctx.SubmenuTitleAlign, widgets, ctx)
		title := displayengine.TruncateRight(tab.spec.Title, maxTitle)
		tabRow = displayengine.RenderTitleSegmentCtx(title, focused, focused, true, styleTag, ctx)
	} else {
		tabRow = m.renderTabs(m.tabStripAvailWidth())
	}

	innerBox := displayengine.RenderBorderedBoxCtx(
		tabRow,
		editorView,
		m.paneContentWidth[slot]-2,
		m.paneEditorHeight[slot]+2,
		focused,
		false, // No focus indicators here
		true,  // Rounded corners to match submenu style
		ctx.SubmenuTitleAlign,
		"RAW", // Use the pre-rendered tabRow exactly
		ctx,
		paneTBS,
	)

	// Replace the bottom border with INS/OVR label (left) and scroll % (right, if scrolling).
	// When tiled, INS/OVR is global -- shown once on the tab-list box's own
	// bottom border (see ViewString) instead of repeated on every pane,
	// since only one pane is ever actually being typed into. Maximized mode
	// has no separate tab-list box (its top border doubles as the editor's
	// own), so there it stays on this pane's own border as always.
	modeLabel := ""
	if !m.splitMode && !m.editorIdle {
		modeLabel = "INS"
		if editor.IsOverwrite() {
			modeLabel = "OVR"
		}
	}
	scrollLabel := ""
	if editor.TotalDisplayLines() > editor.Height() {
		scrollLabel = fmt.Sprintf("%3d%%", int(editor.ScrollPercent()*100))
	}
	lines := strings.Split(innerBox, "\n")
	if len(lines) > 0 {
		lines[len(lines)-1] = displayengine.BuildDualLabelBottomBorderCtx(m.paneContentWidth[slot], modeLabel, scrollLabel, focused, ctx)
		innerBox = strings.Join(lines, "\n")
	}
	innerBox = displayengine.ScrollbarOnBorder(nil, innerBox, true, true,
		editor.TotalDisplayLines(), editor.Height(), editor.YOffset(), ctx.LineCharacters, ctx.Dialog.GetBackground())

	return strings.TrimRight(innerBox, "\n")
}

func (m *TabbedVarsEditorModel) View() tea.View {
	v := tea.View{Content: m.ViewString()}

	if m.focus == envFocusEditor && len(m.tabs) > 0 {
		c := m.tabs[m.activeTab].editor.Cursor()
		if c != nil {
			layout := displayengine.GetLayout()
			c.X += m.lastOffsetX + layout.NestedLeftOffset()
			c.Y += m.lastOffsetY + layout.NestedTopOffset() + m.largeTitleOverhead + m.subtitleHeight
			v.Cursor = c
		}
	}

	return v
}

func (m *TabbedVarsEditorModel) getButtonSpecs() []displayengine.ButtonSpec {
	zoneByName := map[string]string{
		"Save":    displayengine.IDSaveButton,
		"Refresh": displayengine.IDRefreshButton,
		"Cancel":  displayengine.IDBackButton,
		"Exit":    displayengine.IDExitButton,
	}
	helpByName := map[string]string{
		"Save":    "Save all changes in all tabs to the environment file.",
		"Refresh": "Reformat and re-stage all tabs (same as pressing F5).",
		"Cancel":  "Close (prompts to discard first if unsaved changes exist).",
		"Exit":    "Discard all changes and exit the application.",
	}
	var specs []displayengine.ButtonSpec
	for i, btn := range m.buttons {
		zoneID := zoneByName[btn]
		specs = append(specs, displayengine.ButtonSpec{
			Text:     envButtonLabel(btn),
			Active:   m.btnRow.ActiveFor(zoneID, m.focus == envFocusButtons && m.btnIdx == i),
			ZoneID:   zoneID,
			Help:     helpByName[btn],
			Disabled: m.btnRow.IsDisabled(zoneID),
		})
	}
	return specs
}

func (m *TabbedVarsEditorModel) renderButtons(width int) string {
	specs := m.btnRow.ApplySpinner(m.getButtonSpecs())
	return displayengine.RenderCenteredButtonsExplicit(width, m.buttonHeight == displayengine.DialogButtonHeight, displayengine.GetActiveContext(), specs...)
}

// renderTabs renders the shared tab strip's currently-visible window (per
// tabStripFit, at availWidth) -- an arrow segment prepended/appended when
// tabStripFit reports more tabs scrolled out of view on that side.
func (m *TabbedVarsEditorModel) renderTabs(availWidth int) string {
	ctx := displayengine.GetActiveContext()
	editorFocused := m.focus == envFocusEditor
	fit := m.tabStripFit(availWidth)

	leftArrow, rightArrow := "<", ">"
	if ctx.LineCharacters {
		leftArrow, rightArrow = "◂", "▸"
	}

	var tabSegments []string
	if fit.showLeftArrow {
		tabSegments = append(tabSegments, leftArrow)
	}
	for i := fit.first; i <= fit.last; i++ {
		tab := m.tabs[i]
		title := tab.spec.Title
		isActive := i == m.activeTab
		styleTag := "TitleSubMenu"
		if isActive {
			styleTag = "TitleSubMenuFocused"
		}
		// Pass editorFocused as borderFocused so the tab bar border dims when
		// buttons have focus, but always mark the active tab as contentFocused
		// so it remains visually distinguished regardless of which panel is active.
		seg := displayengine.RenderTitleSegmentCtx(title, editorFocused, isActive, true, styleTag, ctx)
		tabSegments = append(tabSegments, seg)
	}
	if fit.showRightArrow {
		tabSegments = append(tabSegments, rightArrow)
	}
	return strings.Join(tabSegments, "")
}

func (m *TabbedVarsEditorModel) ShortHelp() []key.Binding {
	if m.focus == envFocusEditor {
		b := []key.Binding{displayengine.Keys.EnvRefresh, displayengine.Keys.EnvAddVar, displayengine.Keys.EnvDelete, displayengine.Keys.Esc, displayengine.Keys.Help}
		if len(m.tabs) > 1 {
			b = append(b, displayengine.Keys.EnvNextTab)
		}
		return b
	}
	return []key.Binding{displayengine.Keys.Left, displayengine.Keys.Right, displayengine.Keys.Enter, displayengine.Keys.CycleTab, displayengine.Keys.Esc}
}

func (m *TabbedVarsEditorModel) FullHelp() [][]key.Binding {
	editorActions := []key.Binding{
		displayengine.Keys.EnvRefresh,
		displayengine.Keys.EnvAddVar,
		displayengine.Keys.EnvInsert,
		displayengine.Keys.EnvSplitLine,
		displayengine.Keys.EnvDelete,
		key.NewBinding(key.WithKeys("ctrl+up", "alt+up", "ctrl+alt+up"), key.WithHelp("alt+↑/↓", "reorder row")),
		displayengine.Keys.EnvEditValue,
		displayengine.Keys.StopEditing,
		key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "type again (after esc)")),
	}
	if len(m.tabs) > 1 {
		editorActions = append(editorActions, displayengine.Keys.EnvNextTab, displayengine.Keys.EnvPrevTab)
	}
	if len(m.tabs) >= 2 {
		editorActions = append(editorActions, displayengine.Keys.EnvCycleLayout)
		if m.splitMode {
			editorActions = append(editorActions, displayengine.Keys.EnvResizeSplit)
		}
	}

	return [][]key.Binding{
		{
			displayengine.Keys.Help,
			displayengine.Keys.Esc,
			displayengine.Keys.Tab,
			displayengine.Keys.Enter,
			displayengine.Keys.MouseRight,
			displayengine.Keys.ContextMenu,
			key.NewBinding(key.WithKeys("up"), key.WithHelp("↑/↓/←/→", "move cursor")),
			key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup/pgdn", "page up/down")),
			key.NewBinding(key.WithKeys("home"), key.WithHelp("home/end", "top/bottom")),
		},
		editorActions,
		{
			key.NewBinding(key.WithKeys("ctrl+z", "alt+z", "ctrl+alt+z"), key.WithHelp("alt+z/y", "undo/redo")),
			key.NewBinding(key.WithKeys("ctrl+c", "alt+c", "ctrl+alt+c"), key.WithHelp("alt+c", "copy value/selection")),
			key.NewBinding(key.WithKeys("shift+left"), key.WithHelp("shift+←/→/home/end", "select text")),
			displayengine.Keys.ToggleLog,
			displayengine.Keys.FocusPanelTitle,
			displayengine.Keys.ForceQuit,
		},
	}
}

func (m *TabbedVarsEditorModel) HelpText() string {
	if m.focus != envFocusEditor || len(m.tabs) == 0 {
		return ""
	}
	tab := m.tabs[m.activeTab]
	meta, ok := tab.editor.CurrentLineMeta()
	if !ok || !meta.IsVariable {
		return ""
	}
	varName := meta.Text
	if idx := strings.Index(varName, "="); idx > 0 {
		varName = strings.TrimSpace(varName[:idx])
	}
	// meta.toml takes precedence — allows semantic styles and app-specific overrides.
	if vm, ok := tab.appMeta.GetVarMeta(varName, tab.spec.App); ok && vm.HelpLine != "" {
		return vm.HelpLine
	}
	if line := appenv.GetVarHelpLine(varName); line != "" {
		return line
	}
	return ""
}

// splitGutter is the blank space between the two panes when split -- 1
// column (side by side) or 1 row (stacked).
const splitGutter = 1

// distributePaneSizes splits budget into len(shares) panes proportional to
// shares (each 0-1, ~summing to 1.0), each at least floor, with a
// gutter-sized gap between adjacent panes already accounted for. Returns nil
// if budget can't fit len(shares) panes at floor -- the caller's signal to
// collapse to Maximized rendering, same as the original 2-pane code's single
// `budget >= 2*floor` check.
func distributePaneSizes(budget int, shares []float64, floor, gutter int) []int {
	n := len(shares)
	if n == 0 {
		return nil
	}
	effective := budget - (n-1)*gutter
	if effective < n*floor {
		return nil
	}
	sizes := make([]int, n)
	total := 0
	for i, s := range shares {
		sizes[i] = int(float64(effective) * s)
		if sizes[i] < floor {
			sizes[i] = floor
		}
		total += sizes[i]
	}
	// Give/take the rounding remainder from whichever pane is currently
	// largest, so it absorbs float truncation without going below floor.
	if diff := effective - total; diff != 0 {
		largest := 0
		for i := 1; i < n; i++ {
			if sizes[i] > sizes[largest] {
				largest = i
			}
		}
		sizes[largest] += diff
		if sizes[largest] < floor {
			sizes[largest] = floor
		}
	}
	return sizes
}

// offsetsFromBoxSizes returns each pane's cumulative offset from pane 0,
// given every pane's own full box size (content + border) along the split
// axis and the gutter gap between them.
func offsetsFromBoxSizes(boxSizes []int, gutter int) []int {
	offs := make([]int, len(boxSizes))
	acc := 0
	for i, s := range boxSizes {
		offs[i] = acc
		acc += s + gutter
	}
	return offs
}

func (m *TabbedVarsEditorModel) SetSize(width, height int) {
	m.width = width
	m.height = height

	// width and height are the already-computed content area dimensions passed by AppModel.
	// Use them directly as dialog bounds, just like MenuModel does.
	// fullContentWidth is shared by both panes when split -- only
	// side-by-side reduces contentWidth, the per-pane width, below it.
	layout := displayengine.GetLayout()
	m.fullContentWidth = m.width - layout.BorderWidth() - layout.ContentMarginWidth()
	if m.fullContentWidth < 1 {
		m.fullContentWidth = 1
	}

	// Geometry arrays are sized to the *open* tab count, indexed by
	// position within openTabIndices() ("pane slot"), not raw tab index --
	// see paneSlotFor. Exactly one open tab falls straight into the
	// existing !splitMode (Maximized-style) rendering path below with no
	// extra logic needed, satisfying "one open pane never gets a middle
	// box" -- wantTiled is already gated on openN, not total tab count.
	openN := m.openCount()
	if len(m.paneContentWidth) != openN {
		m.paneContentWidth = make([]int, openN)
		m.paneEditorHeight = make([]int, openN)
	}
	if len(m.sideBySideShares) != openN {
		m.resetSharesToEqual()
	}

	wantTiled := openN >= 2 && m.layoutMode != envLayoutMaximized
	m.splitMode = false
	for i := range m.paneContentWidth {
		m.paneContentWidth[i] = m.fullContentWidth
	}
	m.paneOffsetXs = make([]int, openN)
	m.paneOffsetYs = make([]int, openN)

	// When tiled, the panes render inside a second, middle border -- the
	// "tab list" box, titled with the shared tab strip -- nested between
	// the outer dialog border and each individual pane's own border. Its
	// own left/right border columns and top/bottom border rows (the title
	// row doubling as the top one) come out of what's left for the panes.
	// Reserved provisionally whenever tiling is wanted at all, mirroring
	// how buttonHeight/subtitleHeight below are already committed before
	// the stacked floor check runs -- if stacked ends up collapsing to
	// Maximized anyway, m.tiledTabStripHeight/m.splitMode (below) still
	// zero out for that render, just via a very slightly conservative
	// paneBudget/paneRegionWidth.
	provisionalTabStrip := 0
	tiledRowOverhead := 0
	paneRegionWidth := m.fullContentWidth
	if wantTiled {
		provisionalTabStrip = 1
		tiledRowOverhead = layout.BorderHeight()
		paneRegionWidth = m.fullContentWidth - layout.BorderWidth()
		if paneRegionWidth < 1 {
			paneRegionWidth = 1
		}
	}
	for i := range m.paneContentWidth {
		m.paneContentWidth[i] = paneRegionWidth
	}

	// Stacked's height fit is checked later, once subtitleHeight/buttonHeight/
	// largeTitleOverhead are known. Auto-collapses to maximized rendering
	// without touching m.layoutMode, so it springs back once there's room.
	if wantTiled && m.layoutMode == envLayoutSideBySide {
		if sizes := distributePaneSizes(paneRegionWidth, m.sideBySideShares, minPaneContentWidth, splitGutter); sizes != nil {
			m.splitMode = true
			m.paneContentWidth = sizes
			m.paneOffsetXs = offsetsFromBoxSizes(sizes, splitGutter)
		}
	}

	specs := m.getButtonSpecs()
	// Determine button height based on width availability (bordered=3, flat=1)
	m.buttonHeight = displayengine.ButtonRowHeight(m.fullContentWidth, 0, specs...)

	// One shared heading above all panes (see ViewString), at the active
	// tab's content and the full dialog width.
	m.subtitleHeight = calcSubtitleHeightForTab(&m.tabs[m.activeTab], m.fullContentWidth)

	ctx := displayengine.GetActiveContext()
	titleBudget := m.height - layout.BorderHeight() - m.buttonHeight - m.subtitleHeight - layout.BorderHeight()
	useLarge, _ := displayengine.DecideLargeTitleBar(ctx.LargeTitleBars, titleBudget, 3)
	largeTitleOverhead := 0
	if useLarge {
		largeTitleOverhead = displayengine.LargeTitleBarOverhead
	}
	m.largeTitleOverhead = largeTitleOverhead

	// Height available to all panes combined -- button row, large titlebar,
	// the shared subtitle, and (provisionally) the tab-list box's own
	// top+bottom border rows are all consumed once, not per-pane.
	paneBudget := m.height - layout.BorderHeight() - largeTitleOverhead - m.buttonHeight - m.subtitleHeight - tiledRowOverhead

	if wantTiled && m.layoutMode == envLayoutStacked {
		minPerPane := minPaneEditorHeight + layout.BorderHeight()
		if sizes := distributePaneSizes(paneBudget, m.stackedShares, minPerPane, splitGutter); sizes != nil {
			m.splitMode = true
			m.paneOffsetYs = offsetsFromBoxSizes(sizes, splitGutter)
			for i, boxSize := range sizes {
				m.paneEditorHeight[i] = boxSize - layout.BorderHeight()
			}
		}
	}
	if !m.splitMode || m.layoutMode != envLayoutStacked {
		// Maximized or side-by-side: one pane's worth of height, using the
		// full budget (side-by-side shares height across all panes).
		h := paneBudget - layout.BorderHeight()
		for i := range m.paneEditorHeight {
			m.paneEditorHeight[i] = h
		}
	}
	for i := range m.paneEditorHeight {
		if m.paneEditorHeight[i] < 1 {
			m.paneEditorHeight[i] = 1
		}
	}
	m.tiledTabStripHeight = 0
	if m.splitMode {
		m.tiledTabStripHeight = provisionalTabStrip
	}
	if len(m.paneEditorHeight) > 0 && m.paneEditorHeight[0] < 3 && m.buttonHeight == 3 && !m.splitMode {
		// All entries are equal here (not split -- single-pane/Maximized-
		// style height applied uniformly above), so slot 0 stands in for
		// whichever tab is actually active.
		// Fallback: force buttons flat to save 2 lines if editor would be too small
		m.buttonHeight = 1
		overhead := layout.BorderHeight() + largeTitleOverhead + 1 + m.subtitleHeight + layout.BorderHeight()
		h := m.height - overhead
		if h < 1 {
			h = 1
		}
		for i := range m.paneEditorHeight {
			m.paneEditorHeight[i] = h
		}
	}

	m.activePaneOffsetX, m.activePaneOffsetY = m.paneOffsetFor(m.activeTab)
	if m.splitMode {
		// paneOffsetFor only returns each pane's offset relative to its
		// sibling panes (pane 0 sits at 0,0) -- it has no notion of the
		// middle "tab list" box's own border/title row wrapping all of
		// them. Every click/cursor formula elsewhere combines
		// activePaneOffsetX/Y with layout.NestedLeftOffset()/
		// NestedTopOffset(), a fixed constant sized for exactly two
		// border layers (dialog -> pane), which is correct in Maximized
		// mode but is missing the middle box's own left border column
		// and top border/title row when tiled -- add them here, once,
		// rather than patching every one of those call sites.
		layout := displayengine.GetLayout()
		m.activePaneOffsetX += layout.BorderWidth() / 2
		m.activePaneOffsetY += m.tiledTabStripHeight
	}
	if !m.splitMode {
		// No gutter to resize once collapsed (window shrunk below the
		// split floor) -- exit both resize states so they don't get stuck
		// active with nothing visible to act on.
		m.resizingGutter = false
		m.gutterDrag.StopDrag()
	}
	if m.activeGutter > openN-2 {
		m.activeGutter = 0
	}

	for slot, i := range m.openTabIndices() {
		// Editor content width accounts for inner box borders.
		editorWidth := m.paneContentWidth[slot] - layout.BorderWidth()
		if editorWidth < 10 {
			editorWidth = 10
		}
		m.tabs[i].editor.SetWidth(editorWidth)
		m.tabs[i].editor.SetHeight(m.paneEditorHeight[slot])
	}

	m.scrollTabIntoView()
}

// effectiveTiledBudget returns the total space actually available to panes
// along the active layout's split axis, after subtracting every gutter --
// the same "effective" value distributePaneSizes computes internally, kept
// here too so drag/nudge can convert between absolute pixel deltas and
// shares without re-running SetSize's full layout first.
func (m *TabbedVarsEditorModel) effectiveTiledBudget() int {
	gutters := (len(m.tabs) - 1) * splitGutter
	if m.layoutMode == envLayoutStacked {
		layout := displayengine.GetLayout()
		paneBudget := m.height - layout.BorderHeight() - m.largeTitleOverhead - m.buttonHeight - m.subtitleHeight - m.tiledTabStripHeight
		return paneBudget - gutters
	}
	return m.fullContentWidth - gutters
}

// pairBoxSizes returns the current absolute box sizes (content+border) of
// the two panes adjacent to gutter boundary g, along the active layout's
// split axis.
func (m *TabbedVarsEditorModel) pairBoxSizes(g int) (a, b int) {
	if g < 0 || g+1 >= len(m.tabs) {
		return 0, 0
	}
	if m.layoutMode == envLayoutStacked {
		layout := displayengine.GetLayout()
		return m.paneEditorHeight[g] + layout.BorderHeight(), m.paneEditorHeight[g+1] + layout.BorderHeight()
	}
	return m.paneContentWidth[g], m.paneContentWidth[g+1]
}

// pairFloor returns the minimum absolute box size either pane in a dragged/
// nudged pair may shrink to, along the active layout's split axis.
func (m *TabbedVarsEditorModel) pairFloor() int {
	if m.layoutMode == envLayoutStacked {
		return minPaneEditorHeight + displayengine.GetLayout().BorderHeight()
	}
	return minPaneContentWidth
}

// applyPairSizes sets gutter g's left/above pane to newSizeA (absolute box
// size along the active split axis), clamped so neither it nor its partner
// pane drops below the floor, holding the pair's combined size (and every
// other pane's share) constant, then re-lays-out via SetSize.
func (m *TabbedVarsEditorModel) applyPairSizes(g, newSizeA int) {
	shares := m.activeSplitShares()
	if g < 0 || g+1 >= len(shares) {
		return
	}
	effective := m.effectiveTiledBudget()
	if effective < 1 {
		return
	}
	sizeA, sizeB := m.pairBoxSizes(g)
	combined := sizeA + sizeB
	floor := m.pairFloor()
	if newSizeA < floor {
		newSizeA = floor
	} else if newSizeA > combined-floor {
		newSizeA = combined - floor
	}
	pairShare := shares[g] + shares[g+1]
	shareA := pairShare * float64(newSizeA) / float64(combined)
	shares[g] = shareA
	shares[g+1] = pairShare - shareA
	m.SetSize(m.width, m.height)
}

// applyGutterDrag updates gutter boundary g's adjacent panes from the
// current absolute mouse position during an active drag (mouse is msg.X for
// side-by-side, msg.Y for stacked), then re-lays-out via SetSize.
func (m *TabbedVarsEditorModel) applyGutterDrag(mouse int) {
	if !m.gutterDrag.Dragging {
		return
	}
	effective := m.effectiveTiledBudget()
	startSizeA := int(m.gutterDrag.StartShareA * float64(effective))
	delta := mouse - m.gutterDrag.StartMouse
	m.applyPairSizes(m.gutterDrag.GutterIndex, startSizeA+delta)
}

// nudgeActiveGutter adjusts m.activeGutter's boundary by a fixed step (2
// columns/rows worth) in the given direction (-1 or +1), then re-lays-out
// via SetSize. Used by the keyboard resize mode (EnvResizeSplit + arrow
// keys).
func (m *TabbedVarsEditorModel) nudgeActiveGutter(dir int) {
	const stepUnits = 2
	sizeA, _ := m.pairBoxSizes(m.activeGutter)
	m.applyPairSizes(m.activeGutter, sizeA+dir*stepUnits)
}

// calcSubtitleHeightForTab returns the number of subtitle lines for one tab
// at the given width. Global tabs: 1 line (file path). App tabs: 1 line (app
// name) + wrapped description lines.
//
// TODO(refactor): this predicts renderSubtitleForTab's word-wrap ahead of
// render time only because the tabbed vars editor is hand-rolled rather than
// built on the Content/ContentColumn section system, which auto-measures via
// SectionHeight. Rebuilding this screen on that system (subtitle as its own
// Content section) would let this go away entirely.
func calcSubtitleHeightForTab(tab *envTab, width int) int {
	if width < 4 {
		return 0
	}
	if tab.niceName == "" {
		// Global tab: just the file path, 1 line
		return 1
	}
	// App tab: "Application: AppName" (1 line) + word-wrapped description.
	// Must measure the same plain text renderSubtitleForTab actually wraps
	// (theme markup stripped) -- counting raw markup as text overestimates
	// word lengths, wrapping to more lines than are actually rendered.
	h := 1
	if tab.description != "" {
		valueW := width - headingLabelW
		if valueW < 10 {
			valueW = 10
		}
		h += subtitleWrapLines(displayengine.GetPlainText(tab.description), valueW)
	}
	return h
}

// subtitleWrapLines returns how many lines the text occupies when word-wrapped to maxWidth.
func subtitleWrapLines(text string, maxWidth int) int {
	if maxWidth <= 0 || text == "" {
		return 0
	}
	words := strings.Fields(text)
	lines, lineLen := 1, 0
	for _, w := range words {
		wl := len(w)
		if lineLen == 0 {
			lineLen = wl
		} else if lineLen+1+wl > maxWidth {
			lines++
			lineLen = wl
		} else {
			lineLen += 1 + wl
		}
	}
	return lines
}

// renderSubtitleForTab renders the heading subtitle for one tab, padded to
// width. height == 0 means no subtitle to render (see calcSubtitleHeightForTab).
// Delegates the actual heading content (labels, tags, word-wrap) to
// FormatMenuHeading, the same helper the F1 help panel uses, so a tag like
// (User Template) only needs adding in one place, not duplicated per screen.
func (m *TabbedVarsEditorModel) renderSubtitleForTab(tab *envTab, width, height int) string {
	if height == 0 {
		return ""
	}
	dCtx := displayengine.GetActiveContext()
	bgStyle := dCtx.Dialog

	renderLine := func(raw string) string {
		processed := theme.ToANSI(raw, "")
		w := lipgloss.Width(processed)
		padded := processed + strutil.Repeat(" ", width-w)
		return displayengine.MaintainBackground(bgStyle.Render(padded), bgStyle)
	}

	params := MenuHeadingParams{
		AppName:        tab.niceName,
		AppDescription: tab.description,
		FilePath:       tab.envFilePath, // only shown by FormatMenuHeading when AppName == "" (global tab)
	}
	if tab.niceName != "" {
		if tab.spec.App != "" {
			ctx := context.Background()
			appUpper := strings.ToUpper(tab.spec.App)
			// Read state from the live editor buffer (same source as
			// checkEnabledChanged), not disk, so the tags reflect an
			// unsaved __ENABLED add/edit/delete immediately after a refresh.
			// "absent" (no __ENABLED key) means User Defined, matching
			// IsAppUserDefinedFromLines; only "disabled" means Disabled.
			state := m.enabledStateForApp(appUpper)
			params.AppIsUserDefined = state == "absent"
			params.AppIsUserTemplate = appenv.IsUserTemplate(tab.spec.App)
			params.AppIsDeprecated = appenv.IsAppDeprecated(ctx, appenv.AppNameToBaseAppName(tab.spec.App))
			params.AppIsDisabled = state == "disabled"
		}
		params.FilePath = "" // app tabs show "Application:", not "File:"
	}

	var lines []string
	for _, l := range strings.Split(FormatMenuHeading(params, width), "\n") {
		lines = append(lines, renderLine(l))
	}
	return strings.Join(lines, "\n")
}

// HelpContext implements displayengine.HelpContextProvider.
// Returns heading-style info about the variable under the cursor shown at the top of the help dialog.
// contentWidth is the available display width (used to word-wrap descriptions).
func (m *TabbedVarsEditorModel) HelpContext(contentWidth int) displayengine.HelpContext {
	if m.focus != envFocusEditor || len(m.tabs) == 0 {
		return displayengine.HelpContext{}
	}

	tab := m.tabs[m.activeTab]
	legend := "| " +
		"{{|MarkerAdded|}}+{{[-]}} Added | " +
		"{{|MarkerDeleted|}}-{{[-]}} Deleted | " +
		"{{|MarkerModified|}}~{{[-]}} Changed | " +
		"{{|MarkerModified|}}M{{[-]}} Moved | " +
		"{{|MarkerInvalid|}}!{{[-]}} Invalid |"

	meta, ok := tab.editor.CurrentLineMeta()
	if !ok || !meta.IsVariable {
		hctx := displayengine.HelpContext{
			ScreenName: m.title,
			Legend:     legend,
		}
		if tab.spec.App != "" {
			base := appenv.AppNameToBaseAppName(tab.spec.App)
			var parts []string
			if tab.description != "" {
				parts = append(parts, tab.description)
			}
			if tab.appMeta != nil && tab.appMeta.App.Website != "" {
				parts = append(parts, "Website: {{|URL|}}"+tab.appMeta.App.Website+"{{[-]}}")
			}
			if appenv.IsAppDeprecated(context.Background(), base) {
				parts = append(parts, "{{|TitleError|}}⚠ This app is deprecated.{{[-]}}")
			}
			if len(parts) > 0 {
				hctx.ItemTitle = tab.niceName
				hctx.ItemText = strings.Join(parts, "\n\n")
			}
			if tab.spec.App != "" {
				doc, err := appenv.GetAppMarkdown(context.Background(), tab.spec.App)
				if err == nil {
					hctx.DocMarkdown = doc
					hctx.DocAppName = tab.niceName
				}
			}
			return hctx
		}
		return hctx
	}

	varName := meta.Text
	if idx := strings.Index(varName, "="); idx > 0 {
		varName = strings.TrimSpace(varName[:idx])
	}
	if varName == "" {
		return displayengine.HelpContext{
			ScreenName: m.title,
			Legend:     legend,
		}
	}

	return *m.getVariableHelpContext(varName, &tab, contentWidth)
}

// getVariableHelpContext builds a help context for a specific variable in a tab.
func (m *TabbedVarsEditorModel) getVariableHelpContext(varName string, tab *envTab, contentWidth int) *displayengine.HelpContext {
	ctx := context.Background()
	legend := "| " +
		"{{|MarkerAdded|}}+{{[-]}} Added | " +
		"{{|MarkerDeleted|}}-{{[-]}} Deleted | " +
		"{{|MarkerModified|}}~{{[-]}} Changed | " +
		"{{|MarkerModified|}}M{{[-]}} Moved | " +
		"{{|MarkerInvalid|}}!{{[-]}} Invalid |"

	meta, ok := tab.editor.GetVariableMeta(varName)

	currentValue := tab.editor.GetVariableValue(varName)
	originalValue := tab.editor.GetVariableInitialValue(varName)
	// VarIsUserDefined: for app vars the IsUserDefined flag covers the var level;
	// for global vars it means the var itself is user-defined (not in defaults).
	varIsUserDefined := false
	if ok && meta.IsVariable {
		varIsUserDefined = meta.IsUserDefined && tab.niceName == ""
	}

	// Read state from the live editor buffer, same as renderSubtitleForTab:
	// "absent" (no __ENABLED key) means User Defined, matching
	// IsAppUserDefinedFromLines; only "disabled" means Disabled.
	appEnabledState := ""
	if tab.spec.App != "" {
		appEnabledState = m.enabledStateForApp(strings.ToUpper(tab.spec.App))
	}

	params := MenuHeadingParams{
		AppName:           tab.niceName,
		AppDescription:    tab.description,
		AppIsUserDefined:  (ok && meta.IsUserDefined && tab.niceName != "") || appEnabledState == "absent",
		AppIsUserTemplate: tab.spec.App != "" && appenv.IsUserTemplate(tab.spec.App),
		AppIsDeprecated:   tab.spec.App != "" && appenv.IsAppDeprecated(ctx, appenv.AppNameToBaseAppName(tab.spec.App)),
		AppIsDisabled:     appEnabledState == "disabled",
		FilePath:          tab.envFilePath,
		VarName:           varName,
		VarIsUserDefined:  varIsUserDefined,
		OriginalValue:     originalValue,
		CurrentValue:      currentValue,
	}

	itemText := FormatMenuHeading(params, contentWidth)

	if desc := appenv.GetVarHelpText(varName); desc != "" {
		itemText += "\n\n" + desc
	} else if vm, ok := tab.appMeta.GetVarMeta(varName, tab.spec.App); ok && vm.HelpText != "" {
		itemText += "\n\n" + vm.HelpText
	}

	h := displayengine.HelpContext{
		ScreenName: m.title,
		Legend:     legend,
		ItemTitle: "Variable: " + func() string {
			if tab.niceName != "" {
				return tab.niceName + ":" + varName
			}
			return varName
		}(),
		ItemText: itemText,
	}

	if tab.spec.App != "" {
		ctx := context.Background()
		if !appenv.IsAppUserDefined(ctx, tab.spec.App, tab.composeEnvPath) {
			doc, err := appenv.GetAppMarkdown(ctx, tab.spec.App)
			if err == nil {
				h.DocMarkdown = doc
				h.DocAppName = tab.niceName
			}
		}
	}

	return &h
}
