package screens

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/version"
)

// previewID is the ID of the Preview box, of the section in it and of its scrollbar: what
// the mouse does on one of them concerns the others.
const previewID = "appearance_preview_mockup"

// The preview's width, and that of the dialog in it between its borders.
const (
	previewContentWidth = 44
	previewDialogWidth  = 38
)

// previewContent is the preview as drawn for one set of settings. The backdrop, with the
// dialog on it, fills the height there is.
type previewContent struct {
	invalid             bool // the theme has an error, so there's nothing to show
	header, footer      string
	backdrop            func(height int) string
	height, fixedHeight int // what it takes at least, and how much of that isn't the backdrop

	icon, logo *previewCell // where the status bar's pictures go
}

// previewCell is a column and a row of the preview.
type previewCell struct{ x, y int }

// previewKey is all that the preview depends on.
type previewKey struct {
	element, editType string
	settings          config.Appearance
	invalid, missing  bool
	pictures          headerPictures
	styles            displayengine.StylesKey
	layout            displayengine.Layout
}

// inPreview has draw use the staged theme and tint.
func (s *DisplayOptionsScreen) inPreview(draw func()) {
	console.ActivateTheme(s.previewPrefix, s.previewTintKey, draw)
}

// preview returns the preview of the staged settings. It's drawn again when something it
// depends on has changed.
func (s *DisplayOptionsScreen) preview() previewContent {
	key := previewKey{
		element: s.element, editType: s.editType, settings: *s.tab(),
		invalid: s.previewInvalid, missing: s.previewMissing, pictures: s.headerPics,
		styles: displayengine.ActiveStylesKey(), layout: displayengine.GetLayout(),
	}
	if key == s.previewKey {
		return s.previewContent
	}
	s.previewKey = key
	s.previewBox.SetTitle(s.previewTitle())
	switch {
	case s.element == "cli": // which has no theme
		s.inPreview(func() { s.previewContent = previewCLI() })
	case s.previewInvalid:
		s.previewContent = previewContent{invalid: true, height: 3}
	default:
		s.inPreview(func() { s.previewContent = s.previewScreen() })
	}
	return s.previewContent
}

// previewScreen draws a screen in small: the status bar, a dialog, the help line and the
// panel.
func (s *DisplayOptionsScreen) previewScreen() previewContent {
	a := *s.tab()
	ctx := displayengine.AppearanceContext(a)

	header, icon, logo := s.previewStatusBar(ctx)
	footer := displayengine.RenderHelpline(ctx.Styles, "Help: [Tab] Cycle | [Esc] Back", previewContentWidth)
	if a.Panel != "none" {
		footer += "\n" + strings.TrimSuffix(displayengine.RenderTopBorderBoxCtx(displayengine.PanelTitle(a.Panel, false), "", "", "",
			previewContentWidth, false, displayengine.SemanticRawStyle("PanelTitle"), displayengine.SemanticRawStyle("PanelBorder"), ctx), "\n")
	}

	dialog := ""
	if s.element == "programbox" {
		dialog = previewProgramBox(ctx)
	} else {
		dialog = previewMenu(ctx)
	}
	lines := strings.Split(displayengine.AddShadowCtx(dialog, ctx), "\n")
	blank := func(width int) string { return ctx.Screen.Render(strutil.Repeat(" ", width)) }
	left := (previewContentWidth - lipgloss.Width(lines[0])) / 2
	for i, line := range lines {
		lines[i] = blank(left) + line + blank(previewContentWidth-left-lipgloss.Width(line))
	}

	fixed := lipgloss.Height(header) + lipgloss.Height(footer)
	return previewContent{
		header: header, footer: footer,
		backdrop: func(height int) string {
			above := max(height-len(lines), 0) / 2
			return fillRows(lines, above, height, blank(previewContentWidth))
		},
		height: fixed + len(lines), fixedHeight: fixed,
		icon: icon, logo: logo,
	}
}

// fillRows returns lines in a block of the given height, or as high as they are if that's
// more, with above rows of filler before them and the rest after them.
func fillRows(lines []string, above, height int, filler string) string {
	rows := make([]string, max(height, above+len(lines)))
	for i := range rows {
		rows[i] = filler
	}
	copy(rows[above:], lines)
	return strings.Join(rows, "\n")
}

// previewStatusBar draws the status bar. For its pictures there are blanks, and it tells
// where.
func (s *DisplayOptionsScreen) previewStatusBar(ctx displayengine.StyleContext) (bar string, icon, logo *previewCell) {
	const width = previewContentWidth - 2 // inside the frame
	iconText, name := displayengine.SettingsIconText(ctx.LineCharacters), "{{|StatusName|}}"+version.ApplicationName+"{{[-]}}"
	showIcon, showLogo := s.headerPics.shown(s.tab().Logo)
	if showIcon {
		iconText = strutil.Repeat(" ", displayengine.SettingsIconWidth)
	}
	if showLogo {
		name = strutil.Repeat(" ", s.headerPics.logoCols)
	}

	text := func(markup string) string { return displayengine.RenderThemeText(markup, ctx.StatusBar) }
	left, divider := text(" "+iconText+" "), -1
	if displayengine.SettingsDividerShown {
		divider = lipgloss.Width(left)
		line, _ := displayengine.SettingsDividerChars(ctx.LineCharacters, false)
		left += ctx.StatusBarBorder.Background(ctx.StatusBar.GetBackground()).Render(line)
	}
	left += text("{{|StatusHostname|}}HOST{{[-]}}")
	title := text(name)
	right := text("{{|StatusVersion|}}A:[2.1]{{[-]}} ")

	leftW, titleW, rightW := lipgloss.Width(left), lipgloss.Width(title), lipgloss.Width(right)
	titleX := max((width-titleW)/2, 0)
	gap := func(from, to int) string { return strutil.Repeat(" ", to-from) }
	row := 0 // of the icon
	var content string
	if leftW < titleX && titleX+titleW < width-rightW {
		content = left + gap(leftW, titleX) + title + gap(titleX+titleW, width-rightW) + right
	} else {
		row = 1
		content = gap(0, titleX) + title + gap(titleX+titleW, width) + "\n" + left + gap(leftW, width-rightW) + right
	}
	if showIcon {
		icon = &previewCell{x: 2, y: row} // after the frame and a blank
	}
	if showLogo {
		logo = &previewCell{x: 1 + titleX}
	}
	return displayengine.RenderStatusBar(ctx.Styles, content, divider, false), icon, logo
}

// previewMenu draws a sample of a menu.
func previewMenu(ctx displayengine.StyleContext) string {
	lines := []string{
		" {{|Subtitle|}}A Subtitle Line{{[-]}}",
		"   {{|CommandLine|}}ds2 --theme{{[-]}}",
		"",
		" Heading: {{|HeadingValue|}}Value{{[-]}} {{|HeadingTag|}}[*Tag*]{{[-]}}",
		"",
		"    Caps: {{|KeyCap|}}[up]{{[-]}} {{|KeyCap|}}[down]{{[-]}} {{|KeyCap|}}[left]{{[-]}} {{|KeyCap|}}[right]{{[-]}}",
		"",
		" Normal text",
		" {{|Highlight|}}Highlighted text{{[-]}}",
		"",
		" {{|Item|}}Item 1      Item Description{{[-]}}",
		" {{|Item|}}Item 2      {{|ItemListUserDefined|}}User Description{{[-]}}",
		"",
		" {{|LineComment|}}### Sample comment{{[-]}}",
		" Var='Default'",
		" {{|ModifiedText|}}Var='Modified'{{[-]}}",
		" {{|EnvReadOnly|}}Var='ReadOnly'{{[-]}}",
	}
	for i, line := range lines {
		lines[i] = displayengine.RenderThemeText(line, ctx.Dialog)
	}
	lines = append(lines, displayengine.RenderCenteredButtonsCtx(previewDialogWidth, ctx,
		displayengine.ButtonSpec{Text: "OK", Active: true, Spinning: true}, displayengine.ButtonSpec{Text: "Cancel"}))
	return previewDialog(ctx, "{{|Title|}}Title{{[-]}} {{|TitleSuccess|}}S{{[-]}} {{|TitleWarning|}}W{{[-]}} "+
		"{{|TitleError|}}E{{[-]}} {{|TitleQuestion|}}Q{{[-]}}", lines, nil)
}

// previewProgramBox draws a sample of a program box, whose output has colors of its own.
func previewProgramBox(ctx displayengine.StyleContext) string {
	lines, style := previewOutput("programbox", previewDialogWidth)
	backgrounds := map[int]lipgloss.Style{}
	for i := range lines {
		backgrounds[i] = style
	}
	lines = append(lines, "", displayengine.RenderCenteredButtonsCtx(previewDialogWidth, ctx, displayengine.ButtonSpec{Text: "OK", Active: true}))
	return previewDialog(ctx, "{{|Title|}}Running Command{{[-]}}", lines, backgrounds)
}

// previewDialog draws a dialog. backgrounds has the style behind each line that has one of
// its own.
func previewDialog(ctx displayengine.StyleContext, title string, lines []string, backgrounds map[int]lipgloss.Style) string {
	return displayengine.RenderBorderedBoxLineBGCtx(displayengine.RenderThemeText(title, ctx.Dialog), strings.Join(lines, "\n"),
		previewDialogWidth, 0, true, true, false, ctx.DialogTitleAlign, "Title", ctx, backgrounds, displayengine.TitleBarState{Show: true})
}

// previewCLI draws a sample of the command line.
func previewCLI() previewContent {
	lines, style := previewOutput("cli", previewContentWidth)
	return previewContent{
		backdrop: func(height int) string {
			return fillRows(lines, 0, height, style.Render(strutil.Repeat(" ", previewContentWidth)))
		},
		height: len(lines),
	}
}

// previewOutput returns sample output in the colors of an element, and the style behind it.
// The two rows of blocks show the colors that a tint gives the terminal's 16.
func previewOutput(element string, width int) (lines []string, style lipgloss.Style) {
	first := "{{|RunningCommand|}}docker compose up -d{{[-]}}"
	if element == "cli" {
		first = "{{|User|}}user{{[-]}}@{{|Program|}}host{{[-]}}:~$ {{|RunningCommand|}}ds2 --up{{[-]}}"
	}
	normal, bright := "", ""
	for _, c := range semstyle.BasicColors {
		normal += "{{[:" + c + "]}}  "
		bright += "{{[:bright-" + c + "]}}  "
	}
	console.ActivateTintForElement(element, func() {
		style = displayengine.GetStyles().Console
		for _, markup := range []string{
			first,
			"{{|Info|}}[INFO]{{[-]}}   Pulling image",
			"{{|Notice|}}[NOTICE]{{[-]}} Container created",
			"{{|Warn|}}[WARN]{{[-]}}   Port already in use",
			"{{|Error|}}[ERROR]{{[-]}}  Failed to start",
			"Normal output text",
			"",
			normal + "{{[-]}}",
			bright + "{{[-]}}",
		} {
			line := displayengine.RenderConsoleText(markup, style)
			lines = append(lines, line+style.Render(strutil.Repeat(" ", width-lipgloss.Width(line))))
		}
	})
	return lines, style
}

// newPreview creates the Preview box, which shows the preview in a section that scrolls.
func (s *DisplayOptionsScreen) newPreview() *displayengine.MenuModel {
	section := displayengine.NewMenuModel(previewID, "", "", nil)
	section.SetSubMenuMode(true)
	section.SetBorderless(true)
	section.SetButtons(nil)
	section.SetMaximized(true)
	section.SetVariableHeight(true)
	section.SetWantsAllMessages(true)
	section.SectionHelp = "Shows how the staged settings look. The arrow and page keys scroll it."
	section.SectionHeightOverride = func(int) int { return s.preview().height }
	section.ContentRenderer = func(width int) string { return s.drawPreview(width, max(section.Height(), 1)) }
	section.SetParentBorderScrollbar(&s.previewScroll, func() int { return s.previewViewport.YOffset() })
	section.ExtraHitRegions = func(offsetX, offsetY, baseZ int) []displayengine.HitRegion {
		s.previewAt = &previewCell{offsetX, offsetY}
		if !s.previewScroll.Info.Needed {
			return nil
		}
		// The scrollbar is on the box's right border.
		return s.previewScroll.HitRegions(offsetX+section.Width()+1, offsetY, baseZ+20, "Preview")
	}
	section.SetUpdateInterceptor(func(msg tea.Msg, _ *displayengine.MenuModel) (tea.Cmd, bool) { return s.scrollPreview(msg) })

	box := displayengine.NewMenuModel(previewID, "Preview", "", nil)
	box.SetButtons(nil)
	box.AddContentSection(section)
	box.SetSubMenuMode(true)
	box.SetIsDialog(false)
	box.SetMaximized(true)
	box.SetSubmenuWidgetsEnabled(true)
	hide := displayengine.WidgetClose
	hide.HelpText = "Hide the preview panel."
	hide.Action = func() tea.Cmd { return func() tea.Msg { return appearancePreviewHideMsg{} } }
	box.ConfigureWidgets(hide)
	return box
}

// drawPreview draws what shows of the preview.
func (s *DisplayOptionsScreen) drawPreview(width, height int) string {
	p := s.preview()
	if p.invalid {
		s.previewScroll.Info = displayengine.ScrollbarInfo{Height: height}
		return lipgloss.Place(previewContentWidth, height, lipgloss.Center, lipgloss.Center, "Invalid theme")
	}
	var parts []string
	for _, part := range []string{p.header, p.backdrop(height - p.fixedHeight), p.footer} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	s.previewViewport.SetWidth(width)
	s.previewViewport.SetHeight(height)
	s.previewViewport.SetContent(strings.Join(parts, "\n"))
	s.previewScroll.Info = displayengine.ComputeScrollbarInfo(s.previewViewport.TotalLineCount(),
		s.previewViewport.VisibleLineCount(), s.previewViewport.YOffset(), height)
	return s.previewViewport.View()
}

// scrollPreview scrolls the preview with the keys or the scrollbar. The section has no use
// for the mouse otherwise.
func (s *DisplayOptionsScreen) scrollPreview(msg tea.Msg) (cmd tea.Cmd, handled bool) {
	view := &s.previewViewport
	if offset, cmd, moved := s.previewScroll.Update(msg, view.YOffset(), view.TotalLineCount(), view.VisibleLineCount()); moved {
		view.SetYOffset(offset)
		return cmd, true
	}
	switch msg := msg.(type) {
	case displayengine.LayerHitMsg, displayengine.LayerWheelMsg, tea.MouseMsg:
		return nil, true
	case tea.KeyPressMsg:
		keys := displayengine.Keys
		switch {
		case key.Matches(msg, keys.Up):
			view.ScrollUp(1)
		case key.Matches(msg, keys.Down):
			view.ScrollDown(1)
		case key.Matches(msg, keys.PageUp):
			view.PageUp()
		case key.Matches(msg, keys.PageDown):
			view.PageDown()
		case key.Matches(msg, keys.Home):
			view.GotoTop()
		case key.Matches(msg, keys.End):
			view.GotoBottom()
		default:
			return nil, false
		}
		return nil, true
	}
	return nil, false
}

// previewSectionWidth returns the width of the Preview box: the preview with a margin on
// its left, and the box's borders.
func previewSectionWidth() int {
	layout := displayengine.GetLayout()
	return layout.BorderWidth() + layout.ContentSideMargin + previewContentWidth
}

// previewNaturalHeight returns the height at which the Preview box shows all of the
// preview. It leaves the box with another size than it had.
func previewNaturalHeight(box *displayengine.MenuModel) int {
	box.SetMaximized(false)
	defer box.SetMaximized(true)
	box.SetSize(previewSectionWidth(), 200)
	return box.Height()
}
