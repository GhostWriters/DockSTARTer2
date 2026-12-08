package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	glamour "charm.land/glamour/v2"
	glamouransi "charm.land/glamour/v2/ansi"
	glamourstyles "charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// docHyperlinks resolves the markdown hyperlink setting for this session:
// glamour's own two modes plus whether the OSC8 escapes are stripped after
// rendering. glamour itself only has two modes (Auto/Inline) -- "off" renders
// with Auto (link text + visible URL) and strips the resulting OSC8 escapes
// afterward, leaving plain readable text with no embedded hyperlink.
func docHyperlinks(connType string) (glamouransi.HyperlinkMode, bool) {
	if connType == "" {
		connType = console.ActiveConnType()
	}
	mode := config.LoadAppConfig().Appearance.ForConnType(connType).MarkdownHyperlinks
	hyperlinkMode := glamouransi.HyperlinkModeInline
	if mode == "off" || mode == "auto" {
		hyperlinkMode = glamouransi.HyperlinkModeAuto
	}
	return hyperlinkMode, mode == "off"
}

// renderDocMarkdown renders source via glamour at the given column width.
// With images, inline images are drawn as Kitty Unicode placeholders and the
// out-of-band transmit/placement commands come back as gfx; they must reach
// the terminal before the returned text is shown. Fetching remote images
// blocks, so callers pass images only from a background command.
func renderDocMarkdown(source, connType string, width int, images bool) (out string, gfx []string, err error) {
	hyperlinkMode, strip := docHyperlinks(connType)
	opts := []glamour.TermRendererOption{
		glamour.WithStandardStyle(glamourstyles.DarkStyle),
		glamour.WithWordWrap(width),
		glamour.WithHyperlinkMode(hyperlinkMode),
		// Inline covers tables too: no reference numbers and URL list under them.
		glamour.WithInlineTableLinks(hyperlinkMode == glamouransi.HyperlinkModeInline),
	}
	if images {
		// A drawn image needs no "Image: alt" caption, so the caption is
		// empty (nothing is written); an image that fails still shows its
		// link.
		style := glamourstyles.DarkStyleConfig
		style.ImageText.Format = `{{""}}`
		opts = append(opts,
			glamour.WithStyles(style),
			glamour.WithImageProtocol(glamouransi.ImageProtocolKittyPlaceholders),
			glamour.WithRemoteImages(),
		)
	}
	r, err := glamour.NewTermRenderer(opts...)
	if err != nil {
		return "", nil, err
	}
	out, err = r.Render(source)
	if err != nil {
		return "", nil, err
	}
	if strip {
		out = displayengine.StripHyperlinks(out)
	}
	return strings.TrimRight(out, "\n"), r.GraphicsCommands(), nil
}

// getRenderedMarkdown renders DocMarkdown via glamour at the given column width,
// caching the result so repeated ViewString calls are cheap. Images are not
// drawn here (see ensureDocImages, which swaps in an image render when ready).
func (m *HelpDialogModel) getRenderedMarkdown(width int) string {
	if m.contextInfo.DocMarkdown == "" {
		return ""
	}
	if m.renderedMarkdown != "" && m.renderedMarkdownWidth == width {
		return m.renderedMarkdown
	}

	out, _, err := renderDocMarkdown(m.contextInfo.DocMarkdown, m.connType, width, false)
	if err != nil {
		out = m.contextInfo.DocMarkdown
	}
	m.renderedMarkdown = out
	m.renderedMarkdownWidth = width
	return m.renderedMarkdown
}

// helpDocImagesMsg carries a doc page rendered with its images, for the
// column width it was rendered at.
type helpDocImagesMsg struct {
	width int
	out   string
	gfx   []string
	err   error
}

// docImagesEnabled reports whether this dialog draws the doc page's images:
// the session's terminal supports them and the markdown has any. Other
// terminals would show the placeholder characters instead of the text.
func (m *HelpDialogModel) docImagesEnabled() bool {
	if !m.images {
		return false
	}
	doc := m.contextInfo.DocMarkdown
	return strings.Contains(doc, "![") || strings.Contains(doc, "<img")
}

// ensureDocImages starts a background render of the doc page with its images
// for the current column width, once per width. The text render stays on
// screen until the image render replaces it.
func (m *HelpDialogModel) ensureDocImages() tea.Cmd {
	if !m.docImagesEnabled() {
		return nil
	}
	width := m.docTextWidth()
	if width <= 0 || m.docImagesFor == width {
		return nil
	}
	m.docImagesFor = width
	source, connType := m.contextInfo.DocMarkdown, m.connType
	return func() tea.Msg {
		out, gfx, err := renderDocMarkdown(source, connType, width, true)
		return helpDocImagesMsg{width: width, out: out, gfx: gfx, err: err}
	}
}

// applyDocImages swaps in a finished image render and returns the command that
// sends its graphics commands to the terminal. A stale render (the dialog was
// resized meanwhile) or a failed one is dropped.
func (m *HelpDialogModel) applyDocImages(msg helpDocImagesMsg) tea.Cmd {
	if msg.err != nil || msg.width != m.docTextWidth() || len(msg.gfx) == 0 {
		return nil
	}
	m.renderedMarkdown = msg.out
	m.renderedMarkdownWidth = msg.width
	return tea.Raw(strings.Join(msg.gfx, ""))
}

// getDocLines returns the rendered markdown split into individual lines.
func (m *HelpDialogModel) getDocLines(width int) []string {
	raw := m.getRenderedMarkdown(width)
	if raw == "" {
		return nil
	}
	return strings.Split(raw, "\n")
}

// getDocPageIdx returns the page index for the markdown doc page, or -1 if not present.
func (m *HelpDialogModel) getDocPageIdx() int {
	if m.contextInfo.DocMarkdown == "" {
		return -1
	}
	// Doc page is always the last page.
	return m.numPages - 1
}

// minHelpWidth is the narrowest the non-doc pages get, in columns.
const minHelpWidth = 60

// ViewString returns the dialog content as a string for compositing
func (m *HelpDialogModel) ViewString() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}

	hasDocPage := m.contextInfo.DocMarkdown != ""
	isDoc := hasDocPage && m.page == m.getDocPageIdx()

	// Calculate target width for help content: the doc page fills the screen,
	// the others fit their content (see maxLineWidth below).
	availW, availH := displayengine.GetAvailableDialogSize(m.width, m.height, true)

	// Ensure at least some minimal room
	if availW < 30 {
		availW = 30
	}
	if availH < 20 {
		availH = 20
	}

	targetWidth := availW - 8
	if isDoc {
		// Documentation page is allowed to fill the full usable width.
		targetWidth = availW
	}

	if targetWidth < 20 {
		targetWidth = 20
	}
	// For non-doc pages, keep a reasonable cap for readability.
	if !isDoc && targetWidth > 120 {
		targetWidth = 120
	}
	// pageWidth is the non-doc pages' widest. Context and key bindings are
	// measured at it on every page, the doc page included, so the page count
	// doesn't change with the page shown: the doc page's wider width could
	// otherwise fit the context beside the bindings, drop the context page,
	// and leave the doc page out of range.
	pageWidth := min(max(availW-8, 20), 120)
	m.help.SetWidth(pageWidth)

	dialogStyle := theme.ThemeSemanticStyle("{{|Dialog|}}")
	haloColor := helpHaloColor()

	// Apply theme styles to the help component
	sepStyle := dialogStyle
	dimStyle := theme.ThemeSemanticStyle("{{|HelpItem|}}")
	keyStyle := theme.ThemeSemanticStyle("{{|HelpTag|}}")

	m.help.Styles.ShortKey = keyStyle
	m.help.Styles.ShortDesc = dimStyle
	m.help.Styles.ShortSeparator = sepStyle
	m.help.Styles.FullKey = keyStyle
	m.help.Styles.FullDesc = dimStyle
	m.help.Styles.FullSeparator = sepStyle
	m.help.Styles.Ellipsis = dimStyle

	hints := displayengine.KeyHintsFor(m.connType)
	keyMap := hintKeyMap{m.keyMap, hints}
	bindingLines := strings.Split(m.help.View(keyMap), "\n")

	// The key bindings, the modifier note and the legend set the non-doc
	// pages' width; the context text wraps inside it. +1 accounts for the
	// leading space that will be prepended when building the bindings box content.
	maxLineWidth := 0
	for i, line := range bindingLines {
		trimmed := strings.TrimRight(line, " ")
		bindingLines[i] = trimmed
		if w := lipgloss.Width(trimmed) + 1; w > maxLineWidth {
			maxLineWidth = w
		}
	}
	for _, line := range modifierNote(hints, pageWidth) {
		if w := lipgloss.Width(theme.ToANSI(line, "")) + 2; w > maxLineWidth {
			maxLineWidth = w
		}
	}

	// Build the context section (variable info) if provided.
	var pageTextBox string
	var legendBox string

	hasLegend := m.contextInfo.Legend != ""
	hasPageCtx := m.contextInfo.PageText != ""
	hasItemCtx := m.contextInfo.ItemText != ""

	var pageTextLines []string // word-wrapped PageText lines
	var itemLines []string     // word-wrapped ItemText lines
	var legendLines []string   // resolved Legend lines (multi-line, each centered at bottom)

	if hasLegend {
		for _, line := range strings.Split(m.contextInfo.Legend, "\n") {
			resolved := " " + strings.TrimRight(theme.ToANSI(hints.Text(strings.TrimRight(line, " ")), ""), " ")
			legendLines = append(legendLines, resolved)
			if w := lipgloss.Width(resolved); w > maxLineWidth {
				maxLineWidth = w
			}
		}
	}

	// At least minHelpWidth, so short pages don't squeeze the context text,
	// at most pageWidth, and even.
	maxLineWidth = min(max(maxLineWidth, minHelpWidth), pageWidth)
	if maxLineWidth%2 != 0 {
		if maxLineWidth < pageWidth {
			maxLineWidth++
		} else {
			maxLineWidth--
		}
	}
	if !isDoc {
		targetWidth = maxLineWidth
	}

	wrapWidth := maxLineWidth - 2
	if wrapWidth < 10 {
		wrapWidth = 10
	}

	if hasPageCtx {
		resolved := theme.ToANSI(hints.Text(m.contextInfo.PageText), "")
		for _, line := range strings.Split(resolved, "\n") {
			wrapped := ansi.Wordwrap(line, wrapWidth, "")
			for _, wl := range strings.Split(wrapped, "\n") {
				pageTextLines = append(pageTextLines, " "+strings.TrimRight(wl, " "))
			}
		}
	}

	if hasItemCtx {
		resolved := theme.ToANSI(hints.Text(m.contextInfo.ItemText), "")
		for _, line := range strings.Split(resolved, "\n") {
			wrapped := ansi.Wordwrap(line, wrapWidth, "")
			for _, wl := range strings.Split(wrapped, "\n") {
				itemLines = append(itemLines, " "+strings.TrimRight(wl, " "))
			}
		}
	}

	// Build per-page binding column groups (greedy column packing).
	allCols := splitTallColumns(keyMap.FullHelp())
	bPages := buildBindingPages(m.help, allCols, maxLineWidth)
	m.help.SetWidth(pageWidth) // restore after measurement in buildBindingPages
	if len(bPages) == 0 {
		bPages = []subKeyMap{{cols: allCols}}
	}

	// Determine if context paging is needed: when item context + bindings together would
	// trigger a scrollbar, the context gets its own page 0.
	contextPaged := false
	if len(itemLines) > 0 {
		contextOverhead := 5 + len(modifierNote(hints, pageWidth))
		if len(pageTextLines) > 0 {
			contextOverhead += len(pageTextLines) + 2 + 1 // pageText box (border+content) + gap line
		}
		if len(legendLines) > 0 {
			contextOverhead += len(legendLines) + 2 + 1 // legend box (border+content) + gap line
		}
		visibleWithBindings := availH - contextOverhead - (len(bindingLines) + 2) - 2
		if visibleWithBindings < 1 {
			visibleWithBindings = 1
		}
		contextPaged = len(itemLines) > visibleWithBindings
	}

	numPages := len(bPages)
	if contextPaged {
		numPages++ // page 0 = context only; pages 1..N = binding pages
	}
	if hasDocPage {
		numPages++ // last page = markdown documentation
	}
	m.contextPaged = contextPaged
	m.numPages = numPages
	m.paged = numPages > 1

	// Clamp page to valid range.
	if m.page < 0 || !m.paged || m.page >= m.numPages {
		m.page = 0
	}

	// showContext: only shown when NOT on the doc page, and only on context/binding pages.
	showContext := !hasDocPage || m.page != m.getDocPageIdx()
	showContext = showContext && (!m.paged || (contextPaged && m.page == 0) || !contextPaged)
	// showBindings: not shown on the doc page or the context-only page 0.
	showBindings := !hasDocPage || m.page != m.getDocPageIdx()
	showBindings = showBindings && (!m.paged || (!contextPaged || m.page != 0))

	// Which binding page to render.
	bindingPageIdx := m.page
	if contextPaged && m.page > 0 {
		bindingPageIdx = m.page - 1
	}
	if bindingPageIdx >= len(bPages) {
		bindingPageIdx = len(bPages) - 1
	}
	if bindingPageIdx < 0 {
		bindingPageIdx = 0
	}

	ctx := displayengine.GetActiveContext()

	if showContext && (len(pageTextLines) > 0 || len(itemLines) > 0) {
		// Render Page Context box if content exists
		if len(pageTextLines) > 0 {
			pageTextBox = displayengine.RenderBorderedBoxCtx(
				m.contextInfo.PageTitle,
				strings.Join(pageTextLines, "\n"),
				targetWidth,
				len(pageTextLines)+2,
				false, // focused: false
				true,  // showIndicators: true
				true,
				ctx.SubmenuTitleAlign,
				"TitleSubMenu",
				ctx,
			)
		}
	}

	// 2. Render Context or Documentation box
	// We handle these as mutually exclusive primary content boxes.
	var scrollBox string
	var boxTitle string
	var boxContent string
	var boxTargetW int
	var boxTargetH int
	var boxTotalLines int
	var boxOffset int

	if isDoc {
		boxTitle = "Documentation"
		if m.contextInfo.DocAppName != "" {
			boxTitle = m.contextInfo.DocAppName + " Documentation"
		}
		docTextW := targetWidth
		docLines := m.getDocLines(docTextW)
		boxTotalLines = len(docLines)
		boxTargetW = targetWidth
		// Forced expansion for Docs page: Use the full available height.
		boxTargetH = availH
		if len(legendLines) > 0 {
			// Subtract space for legend: border(2) + content + gap(1)
			boxTargetH -= (len(legendLines) + 2 + 1)
		}
		if boxTargetH < 5 {
			boxTargetH = 5
		}

		var displayLines []string
		visibleRows := boxTargetH - 2
		if visibleRows < 1 {
			visibleRows = 1
		}

		// Clamp offset
		if m.contextOffset < 0 {
			m.contextOffset = 0
		}
		if boxTotalLines > 0 && m.contextOffset > boxTotalLines-visibleRows {
			m.contextOffset = boxTotalLines - visibleRows
		}
		if m.contextOffset < 0 {
			m.contextOffset = 0
		}
		boxOffset = m.contextOffset

		for i := 0; i < visibleRows && (i+boxOffset) < boxTotalLines; i++ {
			line := docLines[i+boxOffset]
			if lw := lipgloss.Width(line); lw > docTextW {
				line = displayengine.TruncateRight(line, docTextW)
			} else if lw < docTextW {
				line += strutil.Repeat(" ", docTextW-lw)
			}
			displayLines = append(displayLines, line)
		}
		boxContent = strings.Join(displayLines, "\n")
	} else if showContext && len(itemLines) > 0 {
		boxTitle = m.contextInfo.ItemTitle
		if boxTitle == "" {
			boxTitle = "Context Sensitive Help"
		}
		boxTotalLines = len(itemLines)
		boxTargetW = targetWidth

		maxCtxH := availH - 4
		if maxCtxH < 5 {
			maxCtxH = 5
		}
		boxTargetH = boxTotalLines + 2
		if boxTargetH < 3 {
			boxTargetH = 3
		}
		if boxTargetH > maxCtxH {
			boxTargetH = maxCtxH
		}

		visibleRows := boxTargetH - 2
		if visibleRows < 1 {
			visibleRows = 1
		}

		// Clamp offset
		if m.contextOffset < 0 {
			m.contextOffset = 0
		}
		if boxTotalLines > 0 && m.contextOffset > boxTotalLines-visibleRows {
			m.contextOffset = boxTotalLines - visibleRows
		}
		if m.contextOffset < 0 {
			m.contextOffset = 0
		}
		boxOffset = m.contextOffset

		var displayLines []string
		for i := 0; i < visibleRows && (i+boxOffset) < boxTotalLines; i++ {
			line := itemLines[i+boxOffset]
			// itemLines are already padded/wrapped in the loop above
			displayLines = append(displayLines, line)
		}
		boxContent = strings.Join(displayLines, "\n")
	}

	if boxContent != "" {
		// The documentation page is a viewport onto rendered text, so it looks
		// like the program box, tint included. Standard context boxes match the
		// outer dialog theme.
		scrollCtx := ctx
		if isDoc {
			scrollCtx.ContentBackground = displayengine.OutputConsoleStyle()
		}

		scrollBox = displayengine.RenderBorderedBoxCtx(
			boxTitle,
			boxContent,
			boxTargetW,
			boxTargetH,
			true,
			true,
			true,
			ctx.SubmenuTitleAlign,
			"TitleSubMenuFocused",
			scrollCtx,
		)
		scrollBox = displayengine.ScrollbarOnBorder(&m.Scroll, scrollBox, true, true,
			boxTotalLines, boxTargetH-2, boxOffset, ctx.LineCharacters, ctx.Dialog.GetBackground())

		if m.Scroll.Info.Needed {
			scrollPct := 0.0
			visibleRows := boxTargetH - 2
			if boxTotalLines > visibleRows {
				scrollPct = float64(boxOffset) / float64(boxTotalLines-visibleRows)
				if scrollPct > 1.0 {
					scrollPct = 1.0
				}
			}
			boxLines := strings.Split(scrollBox, "\n")
			if len(boxLines) > 0 {
				boxLines[len(boxLines)-1] = displayengine.BuildScrollPercentBottomBorder(boxTargetW+2, scrollPct, true, ctx)
				scrollBox = strings.Join(boxLines, "\n")
			}
		}
	}

	// Render Legend box — shown at the bottom when a legend is set.
	if len(legendLines) > 0 {
		var centeredLines []string
		for _, ll := range legendLines {
			centeredLines = append(centeredLines, displayengine.CenterText(ll, targetWidth))
		}
		legendBox = displayengine.RenderBorderedBoxCtx(
			"Legend",
			strings.Join(centeredLines, "\n"),
			targetWidth,
			len(legendLines)+2,
			false, // focused: false
			true,  // showIndicators: true
			true,
			ctx.SubmenuTitleAlign,
			"TitleSubMenu",
			ctx,
		)
	}

	// Combine sections with "\n" as separator (not suffix) to avoid trailing blank lines.
	var parts []string
	if pageTextBox != "" {
		parts = append(parts, pageTextBox)
	}
	if scrollBox != "" {
		parts = append(parts, scrollBox)
	}
	if showBindings {
		// Render only the columns for the current binding page.
		bpLines := strings.Split(m.help.View(bPages[bindingPageIdx]), "\n")
		var bindingContent []string
		for _, line := range bpLines {
			line = strings.TrimRight(line, " ")
			paddedLine := " " + line
			if w := lipgloss.Width(paddedLine); w < targetWidth {
				paddedLine += strutil.Repeat(" ", targetWidth-w)
			}
			bindingContent = append(bindingContent, paddedLine)
		}
		// Append the modifier note at the bottom of every bindings page.
		bindingContent = append(bindingContent, strutil.Repeat(" ", targetWidth))
		for _, line := range modifierNote(hints, pageWidth) {
			bindingContent = append(bindingContent, displayengine.CenterText(theme.ToANSI(line, ""), targetWidth))
		}
		bindingsBox := displayengine.RenderBorderedBoxCtx(
			"Keyboard & Mouse Controls",
			strings.Join(bindingContent, "\n"),
			targetWidth,
			len(bpLines)+3+len(modifierNote(hints, pageWidth)),
			false, // not interactive
			true,  // showIndicators: true — reserve space to match legend/context title alignment
			true,
			ctx.SubmenuTitleAlign,
			"TitleSubMenu",
			ctx,
		)
		parts = append(parts, bindingsBox)
	}
	if legendBox != "" {
		parts = append(parts, legendBox)
	}
	combinedText := strings.Join(parts, "\n")

	// Calculate relative position of the scrollBox for hit regions.
	layout := displayengine.GetLayout()
	// All dialogs start inside an outer halo(2) and outer border(1).
	// But ViewString returns the content that will be wrapped by a border and halo later.
	// We calculate relative positions INSIDE the dialog content area.
	// displayengine.Content is padded by layout.ContentSideMargin (1) inside the outer border.
	relativeX := layout.ContentSideMargin
	relativeY := 0 // Relative to the start of the joined parts
	for _, p := range parts {
		if scrollBox != "" && p == scrollBox {
			m.lastDocBoxX = relativeX
			m.lastDocBoxY = relativeY
			m.lastDocBoxW = lipgloss.Width(p)
			m.lastDocBoxH = lipgloss.Height(p)
		}
		h := lipgloss.Height(p)
		relativeY += h
	}

	content := combinedText
	// Per-line maintenance above is sufficient — no outer wrap needed

	// Ensure the title is visible on the black border bar.
	// Use the original themed Dialog background for the title text area.
	ctx = displayengine.GetActiveContext()
	ctx.DialogTitleHelp = displayengine.GetStyles().DialogTitleHelp.
		Background(displayengine.GetStyles().Dialog.GetBackground()).
		Foreground(displayengine.GetStyles().DialogTitleHelp.GetForeground())
	ctx.BorderColor = haloColor
	ctx.Border2Color = haloColor

	// We pass raw text so it uses the ctx.DialogTitleHelp base style without tag overrides
	title := "Help"
	if m.contextInfo.ScreenName != "" {
		title = "Help: " + m.contextInfo.ScreenName
	}
	if m.paged {
		title += fmt.Sprintf(" [%d/%d]", m.page+1, m.numPages)
	}
	// Add the title and outer dialog frame.
	// We no longer add the halo here; it is now managed by the central compositor
	// via the HaloProvider interface.
	// Always use small titlebar — the halo is the help dialog's visual signature
	// and the large titlebar separator conflicts with the halo border at the edges.
	ctx.LargeTitleBars = false
	return displayengine.RenderUniformBlockDialogCtx(title, content, ctx)
}

// View implements tea.Model
func (m *HelpDialogModel) View() tea.View {
	v := tea.NewView(m.ViewString())
	v.MouseMode = tea.MouseModeCellMotion
	v.AltScreen = true
	return v
}

// Layers implements LayeredView
func (m *HelpDialogModel) Layers() []*lipgloss.Layer {
	return []*lipgloss.Layer{
		lipgloss.NewLayer(m.ViewString()).Z(displayengine.ZScreen).ID("Dialog.Help"),
	}
}

// GetHitRegions implements displayengine.HitRegionProvider for mouse hit testing
func (m *HelpDialogModel) GetHitRegions(offsetX, offsetY int) []displayengine.HitRegion {
	// Make sure geometry from ViewString is fresh.
	h := lipgloss.Height(m.ViewString())

	var regions []displayengine.HitRegion

	// Background catch-all for the entire dialog (lowest Z, absorbs unmatched clicks).
	regions = append(regions, displayengine.HitRegion{
		ID:     "help_dialog",
		X:      offsetX,
		Y:      offsetY,
		Width:  m.width,
		Height: h,
		ZOrder: displayengine.ZScreen,
		Label:  "Help",
	})

	layout := displayengine.GetLayout()
	// Using offsetX (border) + 1 (border width) + SideMargin (1) = offsetX + 2.
	// This covers the interactive area where text is displayed.
	docBoxX := offsetX + layout.SingleBorder() + m.lastDocBoxX
	docBoxY := offsetY + layout.SingleBorder() + m.lastDocBoxY + layout.SingleBorder()

	// Restore X-axis trial adjustment to resolve reported horizontal drift.
	docBoxX -= 1

	regions = append(regions, displayengine.HitRegion{
		ID:     "help_doc_viewport",
		X:      docBoxX,
		Y:      docBoxY,
		Width:  m.lastDocBoxW,
		Height: m.lastDocBoxH,
		ZOrder: displayengine.ZScreen + 5, // Above dialog background, below scrollbar
		Label:  "Doc Viewport",
	})
	// 3. displayengine.Scrollbar hit regions
	if m.Scroll.Info.Needed && displayengine.IsScrollbarEnabled() {
		// The scrollbar is on the doc box's right border, its last column.
		regions = append(regions, m.Scroll.HitRegions(docBoxX+m.lastDocBoxW-1, docBoxY, displayengine.ZScreen+10, "Doc")...)
	}

	// 4. Hyperlink hit regions
	regions = append(regions, displayengine.ScanForHyperlinks(m.ViewString(), offsetX, offsetY, displayengine.ZScreen)...)

	return regions
}
