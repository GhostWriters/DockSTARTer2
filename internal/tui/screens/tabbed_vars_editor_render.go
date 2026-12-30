package screens

import (
	"context"
	"fmt"
	"math"
	"slices"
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
		title := m.renderTabs()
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
			displayengine.TitleBarState{Show: len(widgets) > 0, Widgets: widgets, Focused: m.paneTitleFocused, ActiveWidget: m.paneActiveWidget},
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
	if heading := m.renderHeading(&m.tabs[m.activeTab], m.fullContentWidth); heading != "" {
		parts = append(parts, heading)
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

// gutterFill renders the strip between two panes, length long: blank, or while it's being
// moved a line with an arrow at each end, as the ResizeLine style. vertical is for panes
// side by side. The arrows are triangles, as ↔ and ↕ take two columns in some terminals.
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

// renderPane renders a tab's title and text in a box of the size SetSize gave the pane
// idx. Its bottom border shows how far it's scrolled, and INS or OVR while it's maximized;
// with several panes that's on the box around them.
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
	// The buttons can have the focus without the editor knowing, and it would draw its
	// cursor.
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
	if focused && m.paneTitleFocused && !m.splitMode {
		paneTBS.Focused = true
		paneTBS.ActiveWidget = m.paneActiveWidget
	}

	var tabRow string
	if m.splitMode {
		styleTag := "TitleSubMenu"
		if focused {
			styleTag = "TitleSubMenuFocused"
		}
		// The box would grow to fit a long file name.
		target := m.paneContentWidth[slot] - 2
		maxTitle := displayengine.MaxRawTitleWidth(target, true, ctx.SubmenuTitleAlign, widgets, ctx)
		title := displayengine.TruncateRight(tab.spec.Title, maxTitle)
		tabRow = displayengine.RenderTitleSegmentCtx(title, focused, focused, true, styleTag, ctx)
	} else {
		tabRow = m.renderTabs()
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

func (m *TabbedVarsEditorModel) View() tea.View { return tea.NewView(m.ViewString()) }

func (m *TabbedVarsEditorModel) getButtonSpecs() []displayengine.ButtonSpec {
	return m.btnRow.Specs(m.focus == envFocusButtons, m.btnIdx)
}

func (m *TabbedVarsEditorModel) renderButtons(width int) string {
	return displayengine.RenderCenteredButtonsExplicit(width, m.buttonHeight == displayengine.DialogButtonHeight, displayengine.GetActiveContext(), m.getButtonSpecs()...)
}

// renderTabs draws the strip of tabs as the title of the box that has it.
func (m *TabbedVarsEditorModel) renderTabs() string {
	_, avail := m.tabStripPlace()
	return m.tabStrip().Render(avail, m.focus == envFocusEditor, displayengine.GetActiveContext())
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
		editorActions = append(editorActions, displayengine.Keys.EnvNextTab, displayengine.Keys.EnvPrevTab, displayengine.Keys.EnvCycleLayout)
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
	varName := tab.editor.CurrentVariableName()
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

// distributePaneSizes splits budget, less a gutter between each two, into a size for each
// of shares, which add up to 1. None is under floor; it returns nil if that doesn't fit.
func distributePaneSizes(budget int, shares []float64, floor, gutter int) []int {
	n := len(shares)
	room := budget - (n-1)*gutter
	if n == 0 || room < n*floor {
		return nil
	}
	sizes := make([]int, n)
	left := room
	for i, share := range shares {
		sizes[i] = max(int(math.Round(float64(room)*share)), floor)
		left -= sizes[i]
	}
	// The largest one gets what's left over, and gives what the others took too much.
	for ; left != 0; left -= sign(left) {
		sizes[slices.Index(sizes, slices.Max(sizes))] += sign(left)
	}
	return sizes
}

// sign returns 1 for a positive n, and -1 for a negative one.
func sign(n int) int {
	if n < 0 {
		return -1
	}
	return 1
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

// SetSize lays the page out in width x height. The panes are tiled if the open tabs fit
// that way; else the active one has all the room, until there's more again.
func (m *TabbedVarsEditorModel) SetSize(width, height int) {
	m.width, m.height = width, height
	layout := displayengine.GetLayout()
	ctx := displayengine.GetActiveContext()
	m.fullContentWidth = max(width-layout.BorderWidth()-layout.ContentMarginWidth(), 1)

	open := m.openCount()
	if len(m.sideBySideShares) != open {
		m.resetSharesToEqual()
	}
	m.paneContentWidth = make([]int, open)
	m.paneEditorHeight = make([]int, open)
	m.paneOffsetXs = make([]int, open)
	m.paneOffsetYs = make([]int, open)

	// What's shared by all panes comes off the height first.
	m.buttonHeight = displayengine.ButtonRowHeight(m.fullContentWidth, 0, m.getButtonSpecs()...)
	m.subtitleHeight = 0
	if len(m.tabs) > 0 {
		m.subtitleHeight = len(m.headingLines(&m.tabs[m.activeTab], m.fullContentWidth))
	}
	room := height - layout.BorderHeight() - m.buttonHeight - m.subtitleHeight
	m.largeTitleOverhead = 0
	if large, _ := displayengine.DecideLargeTitleBar(ctx.LargeTitleBars, room-layout.BorderHeight(), 3); large {
		m.largeTitleOverhead = displayengine.LargeTitleBarOverhead
		room -= m.largeTitleOverhead
	}

	// Tiled panes are in a box of their own, which has the tabs as its title.
	m.splitMode = false
	tiledWidth, tiledHeight := m.fullContentWidth-layout.BorderWidth(), room-layout.BorderHeight()
	if open >= 2 {
		switch m.layoutMode {
		case envLayoutSideBySide:
			if widths := distributePaneSizes(tiledWidth, m.sideBySideShares, minPaneContentWidth, splitGutter); widths != nil {
				m.splitMode = true
				m.paneContentWidth = widths
				m.paneOffsetXs = offsetsFromBoxSizes(widths, splitGutter)
				for i := range m.paneEditorHeight {
					m.paneEditorHeight[i] = tiledHeight - layout.BorderHeight()
				}
			}
		case envLayoutStacked:
			if heights := distributePaneSizes(tiledHeight, m.stackedShares, m.pairFloor(), splitGutter); heights != nil {
				m.splitMode = true
				m.paneOffsetYs = offsetsFromBoxSizes(heights, splitGutter)
				for i := range heights {
					m.paneContentWidth[i] = tiledWidth
					m.paneEditorHeight[i] = heights[i] - layout.BorderHeight()
				}
			}
		}
	}
	m.tiledTabStripHeight = 0
	if m.splitMode {
		m.tiledTabStripHeight = 1
	} else {
		if room-layout.BorderHeight() < 3 && m.buttonHeight == displayengine.DialogButtonHeight {
			// Buttons without borders leave the text two more rows.
			m.buttonHeight = 1
			room += displayengine.DialogButtonHeight - 1
		}
		for i := range m.paneEditorHeight {
			m.paneContentWidth[i] = m.fullContentWidth
			m.paneEditorHeight[i] = room - layout.BorderHeight()
		}
		m.resizingGutter = false
		m.gutterDrag.StopDrag()
	}
	for i := range m.paneEditorHeight {
		m.paneEditorHeight[i] = max(m.paneEditorHeight[i], 1)
	}
	if m.activeGutter > open-2 {
		m.activeGutter = 0
	}

	for i := range m.tabs {
		slot, isOpen := m.paneSlotFor(i)
		if !isOpen && m.splitMode {
			continue
		}
		m.tabs[i].editor.SetWidth(max(m.paneContentWidth[slot]-layout.BorderWidth(), 10))
		m.tabs[i].editor.SetHeight(m.paneEditorHeight[slot])
	}

	_, avail := m.tabStripPlace()
	m.tabStrip().ScrollIntoView(avail, ctx)
}

// pairBoxSizes returns the current absolute box sizes (content+border) of
// the two panes adjacent to gutter boundary g, along the active layout's
// split axis.
func (m *TabbedVarsEditorModel) pairBoxSizes(g int) (a, b int) {
	if g < 0 || g+1 >= len(m.paneContentWidth) {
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
	sizeA, sizeB := m.pairBoxSizes(g)
	combined, floor := sizeA+sizeB, m.pairFloor()
	if combined < 2*floor {
		return
	}
	newSizeA = min(max(newSizeA, floor), combined-floor)
	pairShare := shares[g] + shares[g+1]
	shares[g] = pairShare * float64(newSizeA) / float64(combined)
	shares[g+1] = pairShare - shares[g]
	m.SetSize(m.width, m.height)
}

// applyGutterDrag moves the dragged gutter to mouse, its column, or its row when stacked.
func (m *TabbedVarsEditorModel) applyGutterDrag(mouse int) {
	if d := m.gutterDrag; d.Dragging {
		m.applyPairSizes(d.GutterIndex, d.startSize+mouse-d.startMouse)
	}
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

// headingLines returns the lines of the heading above the panes, for tab.
func (m *TabbedVarsEditorModel) headingLines(tab *envTab, width int) []string {
	if width < 4 {
		return nil
	}
	params := MenuHeadingParams{AppName: tab.displayName, AppDescription: tab.description}
	if tab.displayName == "" {
		params.FilePath = tab.envFilePath
		if params.FilePath == "" {
			params.FilePath = " " // keeps the line while the file is being read
		}
	} else {
		m.setAppTags(&params, tab)
	}
	return strings.Split(FormatMenuHeading(params, width), "\n")
}

// setAppTags sets what params say about tab's app. It's from the text, not the file, so
// that a line that's been changed counts.
func (m *TabbedVarsEditorModel) setAppTags(params *MenuHeadingParams, tab *envTab) {
	if tab.spec.App == "" {
		return
	}
	state := m.enabledStateForApp(strings.ToUpper(tab.spec.App))
	params.AppIsUserDefined = state == "absent"
	params.AppIsDisabled = state == "disabled"
	params.AppIsUserTemplate = appenv.IsUserTemplate(tab.spec.App)
	params.AppIsDeprecated = appenv.IsAppDeprecated(context.Background(), appenv.AppNameToBaseAppName(tab.spec.App))
}

// renderHeading draws the heading above the panes, width wide.
func (m *TabbedVarsEditorModel) renderHeading(tab *envTab, width int) string {
	style := displayengine.GetActiveContext().Dialog
	lines := m.headingLines(tab, width)
	for i, line := range lines {
		line = theme.ToANSI(line, "")
		line += strutil.Repeat(" ", width-lipgloss.Width(line))
		lines[i] = displayengine.MaintainBackground(style.Render(line), style)
	}
	return strings.Join(lines, "\n")
}

// gutterLegend explains the gutter's markers in the help.
const gutterLegend = "| " +
	"{{|MarkerAdded|}}+{{[-]}} Added | " +
	"{{|MarkerDeleted|}}-{{[-]}} Deleted | " +
	"{{|MarkerModified|}}~{{[-]}} Changed | " +
	"{{|MarkerModified|}}M{{[-]}} Moved | " +
	"{{|MarkerInvalid|}}!{{[-]}} Invalid |"

// HelpContext returns what the help says about the variable with the cursor, or about the
// tab's app when the cursor isn't on one, wrapped to contentWidth.
func (m *TabbedVarsEditorModel) HelpContext(contentWidth int) displayengine.HelpContext {
	if m.focus != envFocusEditor || len(m.tabs) == 0 {
		return displayengine.HelpContext{}
	}
	tab := &m.tabs[m.activeTab]
	if name := tab.editor.CurrentVariableName(); name != "" {
		return *m.getVariableHelpContext(name, tab, contentWidth)
	}

	help := displayengine.HelpContext{ScreenName: m.title, Legend: gutterLegend}
	if tab.spec.App == "" {
		return help
	}
	var parts []string
	if tab.description != "" {
		parts = append(parts, tab.description)
	}
	if tab.appMeta != nil && tab.appMeta.App.Website != "" {
		parts = append(parts, "Website: {{|URL|}}"+tab.appMeta.App.Website+"{{[-]}}")
	}
	if appenv.IsAppDeprecated(context.Background(), appenv.AppNameToBaseAppName(tab.spec.App)) {
		parts = append(parts, "{{|TitleError|}}⚠ This app is deprecated.{{[-]}}")
	}
	if len(parts) > 0 {
		help.ItemTitle = tab.displayName
		help.ItemText = strings.Join(parts, "\n\n")
	}
	addAppDoc(&help, tab)
	return help
}

// getVariableHelpContext returns what the help says about a variable in tab.
func (m *TabbedVarsEditorModel) getVariableHelpContext(varName string, tab *envTab, contentWidth int) *displayengine.HelpContext {
	meta, _ := tab.editor.GetVariableMeta(varName)
	params := MenuHeadingParams{
		AppName:        tab.displayName,
		AppDescription: tab.description,
		FilePath:       tab.envFilePath,
		VarName:        varName,
		OriginalValue:  tab.editor.GetVariableInitialValue(varName),
		CurrentValue:   tab.editor.GetVariableValue(varName),
	}
	m.setAppTags(&params, tab)
	params.VarIsUserDefined = meta.IsUserDefined && !params.AppIsUserDefined

	text := FormatMenuHeading(params, contentWidth)
	if desc := appenv.GetVarHelpText(varName); desc != "" {
		text += "\n\n" + desc
	} else if vm, ok := tab.appMeta.GetVarMeta(varName, tab.spec.App); ok && vm.HelpText != "" {
		text += "\n\n" + vm.HelpText
	}

	title := varName
	if tab.spec.App != "" {
		title = appenv.GetNiceName(context.Background(), tab.spec.App) + ":" + varName
	}
	help := &displayengine.HelpContext{
		ScreenName: m.title,
		Legend:     gutterLegend,
		ItemTitle:  "Variable: " + title,
		ItemText:   text,
	}
	if !params.AppIsUserDefined {
		addAppDoc(help, tab)
	}
	return help
}

// addAppDoc adds the page of tab's app to help, if it has one.
func addAppDoc(help *displayengine.HelpContext, tab *envTab) {
	if tab.spec.App == "" {
		return
	}
	if doc, err := appenv.GetAppMarkdown(context.Background(), tab.spec.App); err == nil {
		help.DocMarkdown = doc
		help.DocAppName = tab.displayName
	}
}
