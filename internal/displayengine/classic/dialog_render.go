package classic

import (
	"cmp"
	"strings"

	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// LargeTitleBarOverhead is the extra lines a large titlebar adds over a small one (title row + separator).
const LargeTitleBarOverhead = 2

// DecideLargeTitleBar returns whether a dialog gets a large title, and its budget of rows
// less that title's. enabled is the setting with what else the caller needs for one, and
// minRemaining the rows that must be left.
func DecideLargeTitleBar(enabled bool, budget, minRemaining int) (useLarge bool, adjustedBudget int) {
	if !enabled {
		return false, budget
	}
	if budget-LargeTitleBarOverhead < minRemaining {
		return false, budget
	}
	return true, budget - LargeTitleBarOverhead
}

// TitleBarState carries the state needed to render title bar widgets ([?]/[×]).
// The zero value means "no widgets shown".
type TitleBarState struct {
	Show                  bool        // Whether to render the title bar widgets
	Focused               bool        // Whether the title bar has keyboard focus
	ActiveWidget          string      // Which widget has focus (widget ID, "" = none)
	PressedWidget         string      // Which widget is currently pressed (widget ID, "" = none)
	Widgets               []WidgetDef // Ordered widget set; nil means defaultWidgets
	SpinnerIndicator      string      // When non-empty, replaces left focus indicator with this spinner frame
	SpinnerIndicatorRight string      // When non-empty, replaces right focus indicator (defaults to SpinnerIndicator)
	Changed               bool        // When true, the title carries the changed marker (see RenderMarkedTitleSegmentCtx)
	MarksChanges          bool        // The title keeps its changed markers' columns, blank while unchanged
	// FixedWidth keeps the box its given width: a title too long for it is
	// cut short with an ellipsis instead of widening the box.
	FixedWidth bool
	// RightSegments are pre-rendered controls drawn at the right end of the
	// top border, before any widgets, each separated from the next, and from
	// the widgets, by a stretch of the border line.
	RightSegments []string
	// LargeRightSegment renders RightSegments for the large title row, given
	// that row's context (its area style as the dialog); nil joins them.
	LargeRightSegment func(StyleContext) string
}

func (s TitleBarState) rightSpinner() string {
	if s.SpinnerIndicatorRight != "" {
		return s.SpinnerIndicatorRight
	}
	return s.SpinnerIndicator
}

func (s TitleBarState) activeWidgets() []WidgetDef {
	if len(s.Widgets) > 0 {
		return s.Widgets
	}
	return defaultWidgets
}

// largeTitleSepConnectors returns the left/right T-junction characters for the separator line
// that sits between the large titlebar row and the dialog content.
func largeTitleSepConnectors(border lipgloss.Border, lineChars bool) (left, right string) {
	if !lineChars {
		return "+", "+"
	}
	// Normal borders use ├/┤; thick borders use ┠/┨
	if border.TopLeft == "┏" { // thick
		return "┠", "┨"
	}
	return "├", "┤"
}

// largeTitleParts are a large title row's rendered pieces.
type largeTitleParts struct {
	areaStyle         lipgloss.Style
	titleCtx          StyleContext
	title, indL, indR string
	widget            string
	sectionW, widgetW int
}

// largeTitleLeftPad is the column before a left-aligned large title, as
// the widgets keep one after them, so a focus marker never meets the border.
const largeTitleLeftPad = 1

// minWidth returns the inner width the row needs: the title with its
// markers, a gap, then the widgets and a space. A left-aligned title keeps
// a column before it; a centered one keeps room on its left to match.
func (p largeTitleParts) minWidth(titleAlign string) int {
	if p.widget == "" {
		if titleAlign == "left" {
			return largeTitleLeftPad + p.sectionW
		}
		return p.sectionW
	}
	side := 1 + p.widgetW + 1
	if titleAlign == "left" {
		return largeTitleLeftPad + p.sectionW + side
	}
	return p.sectionW + 2*side
}

// renderLargeTitleRow renders a large title's row and the line under it, for a box width
// columns wide inside its borders.
func renderLargeTitleRow(p largeTitleParts, width int, titleAlign string, light, dark lipgloss.Style, border lipgloss.Border, ctx StyleContext) string {
	leftPad := largeTitleLeftPad
	if titleAlign != "left" {
		leftPad = max((width-p.sectionW)/2, 0)
	}
	fill := width - leftPad - p.sectionW
	widget := p.widget
	if widget != "" {
		widget += " "
		fill -= p.widgetW + 1
	}
	if fill < 0 {
		leftPad = max(leftPad+fill, 0) // makes room for the widgets
		fill = 0
	}
	row := strutil.Repeat(" ", leftPad) + p.indL + p.title + p.indR + strutil.Repeat(" ", fill) + widget

	sepL, sepR := largeTitleSepConnectors(border, ctx.LineCharacters)
	return light.Render(border.Left) + MaintainBackground(RenderThemeTextCtx(row, p.titleCtx), p.areaStyle) + dark.Render(border.Right) + "\n" +
		light.Render(sepL) + dark.Render(strutil.Repeat(border.Top, width)+sepR)
}

// buildLargeTitleParts renders a large title row's title, markers and widgets.
func buildLargeTitleParts(rawTitle string, focused bool, showIndicators bool, titleTag string, tbs TitleBarState, ctx StyleContext) largeTitleParts {
	areaStyleName := "LargeTitleArea" + strings.TrimPrefix(titleTag, "Title")
	areaStyle := SemanticRawStyle(areaStyleName)
	if !hasExplicitBackground(areaStyle) {
		areaStyle = SemanticRawStyle("LargeTitleArea")
		if !hasExplicitBackground(areaStyle) {
			areaStyle = areaStyle.Background(ctx.Dialog.GetBackground())
		}
	}
	// Build title segment with LargeTitleArea as the reset base
	titleCtx := ctx
	titleCtx.Dialog = areaStyle
	largeTitleTag := "Large" + titleTag
	renderedTitle := RenderThemeTextCtx("{{|"+largeTitleTag+"|}}"+rawTitle+"{{[-]}}", titleCtx)
	titleWidth := lipgloss.Width(renderedTitle)

	// Without indicators their columns are blank, but left out of the width.
	indL, indR := "", ""
	if showIndicators {
		indL, indR = titleIndicators(focused, tbs.SpinnerIndicator, tbs.SpinnerIndicatorRight, ctx.LineCharacters)
	}
	tag := "{{|LargeTitleUnfocusedIndicator|}}"
	if focused {
		tag = "{{|LargeTitleFocusIndicator|}}"
	}
	for _, ind := range []*string{&indL, &indR} {
		if *ind == "" {
			*ind = " "
		} else {
			*ind = RenderThemeTextCtx(tag+*ind+"{{[-]}}", titleCtx)
		}
	}

	// Total title section width (indicator + title + indicator)
	indWidth := 0
	if showIndicators {
		indWidth = 1
	}
	titleSectionWidth := indWidth + titleWidth + indWidth
	// The changed markers, or blanks keeping their columns, go outside the
	// indicators, as on a small title.
	if tbs.Changed || tbs.MarksChanges {
		markL, markR := " ", " "
		if tbs.Changed {
			markL, markR = RenderChangedMarkers(titleCtx)
		}
		indL, indR = markL+indL, indR+markR
		titleSectionWidth += lipgloss.Width(markL) + lipgloss.Width(markR)
	}

	// Right widget — built from TitleBarState so large styles are always used in this path.
	renderedWidget := strings.Join(tbs.RightSegments, "")
	if tbs.LargeRightSegment != nil {
		renderedWidget = tbs.LargeRightSegment(titleCtx)
	}
	if tbs.Show {
		rawWidget := buildLargeTitleBarWidgets(tbs.Focused, tbs.ActiveWidget, tbs.PressedWidget, tbs.activeWidgets(), ctx)
		renderedWidget += RenderThemeTextCtx(rawWidget, titleCtx)
	}
	return largeTitleParts{
		areaStyle: areaStyle,
		titleCtx:  titleCtx,
		title:     renderedTitle,
		indL:      indL,
		indR:      indR,
		widget:    renderedWidget,
		sectionW:  titleSectionWidth,
		widgetW:   lipgloss.Width(renderedWidget),
	}
}

// titleIndicators returns what a title has either side: the spinner's frames while it
// turns, else the focus markers, and nothing when it has neither.
func titleIndicators(focused bool, spinL, spinR string, lineCharacters bool) (left, right string) {
	switch {
	case spinL != "":
		return spinL, cmp.Or(spinR, spinL)
	case !focused:
		return "", ""
	case lineCharacters:
		return "▸", "◂"
	}
	return ">", "<"
}

// RenderDialog renders a dialog around content, its text with style tags, and as wide as
// it. For dialogs that draw their own content and have a title bar's focus in tbs.
func RenderDialog(title, content string, focused bool, targetHeight int, tbs TitleBarState) string {
	ctx := GetActiveContext()
	content = RenderThemeText(content, ctx.ContentBackground)
	return renderBox(title, content, lipgloss.Width(content), targetHeight, focused, true, false, ctx.DialogTitleAlign, "Title", ctx, nil, tbs)
}

// RenderBlockDialog renders a dialog with a border of solid blocks around content, its
// text with style tags, and as wide as it.
func RenderBlockDialog(title, content, titleTag string, ctx StyleContext) string {
	ctx.BlockBorder = true
	content = RenderThemeText(content, ctx.ContentBackground)
	return renderBox(title, content, lipgloss.Width(content), 0, true, true, false, ctx.DialogTitleAlign, titleTag, ctx, nil)
}

// RenderTitleSegmentCtx renders a single title segment with connectors and optional indicators.
// This is the "title routine" that can be called multiple times for side-by-side titles.
// spinnerIndicator, when non-empty, replaces the focus indicators with the given frame character.
// Pass a second value to use a different frame for the right indicator (counter-clockwise effect).
func RenderTitleSegmentCtx(rawTitle string, borderFocused bool, contentFocused bool, showIndicators bool, titleTag string, ctx StyleContext, spinnerIndicator ...string) string {
	return RenderMarkedTitleSegmentCtx(rawTitle, "", borderFocused, contentFocused, showIndicators, titleTag, ctx, spinnerIndicator...)
}

// RenderChangedMarkers returns the changed markers drawn before and after a
// changed label (see ChangedIndicatorChars), styled like RenderChangedMarker.
func RenderChangedMarkers(ctx StyleContext) (left, right string) {
	style := ctx.lightEdge()
	l, r := ChangedIndicatorChars(ctx.LineCharacters)
	// Each starts from a full reset, so attributes the text before it left
	// on (e.g. a dim label) don't carry into it.
	const reset = "\x1b[m"
	return reset + style.Render(theme.ToANSI("{{|PanelTitleChangedIndicator|}}"+l+"{{[-]}}", "")),
		reset + style.Render(theme.ToANSI("{{|PanelTitleChangedIndicator|}}"+r+"{{[-]}}", ""))
}

// TitleMarkReserved, as RenderMarkedTitleSegmentCtx's marker, keeps the
// changed markers' columns blank, so marking the title moves nothing.
const TitleMarkReserved = " "

// RenderMarkedTitleSegmentCtx is RenderTitleSegmentCtx with, when marker is
// non-empty, the changed markers (see RenderChangedMarkers) on both sides of
// the title outside the indicators; blanks for TitleMarkReserved.
func RenderMarkedTitleSegmentCtx(rawTitle, marker string, borderFocused bool, contentFocused bool, showIndicators bool, titleTag string, ctx StyleContext, spinnerIndicator ...string) string {
	spinL, spinR := "", ""
	if len(spinnerIndicator) > 0 {
		spinL = spinnerIndicator[0]
	}
	if len(spinnerIndicator) > 1 {
		spinR = spinnerIndicator[1]
	}
	if titleTag != "" {
		rawTitle = semstyle.WrapSemantic(titleTag) + rawTitle
	}
	renderedTitle := RenderThemeTextCtx(rawTitle, ctx)

	leftT, rightT := ctx.titleTees(borderFocused)
	borderStyleLight := ctx.lightEdge()

	markerL, markerR := "", ""
	switch marker {
	case "":
	case TitleMarkReserved:
		blank := borderStyleLight.Render(theme.ToANSI("{{|TitleUnfocusedIndicator|}} {{[-]}}", ""))
		markerL, markerR = blank, blank
	default:
		markerL, markerR = RenderChangedMarkers(ctx)
	}

	indL, indR := "", ""
	if showIndicators {
		indL, indR = titleIndicators(contentFocused, spinL, spinR, ctx.LineCharacters)
		tag := "{{|TitleUnfocusedIndicator|}}"
		if contentFocused {
			tag = "{{|TitleFocusIndicator|}}"
		}
		indL = borderStyleLight.Render(theme.ToANSI(tag+cmp.Or(indL, " ")+"{{[-]}}", ""))
		indR = borderStyleLight.Render(theme.ToANSI(tag+cmp.Or(indR, " ")+"{{[-]}}", ""))
	}
	return borderStyleLight.Render(leftT) + markerL + indL + renderedTitle + indR + markerR + borderStyleLight.Render(rightT)
}

// WidthOfTitleSegment returns the visual width of a title segment including connectors and indicators.
func WidthOfTitleSegment(rawTitle string, showIndicators bool, ctx StyleContext) int {
	indicatorLen := 0
	if showIndicators {
		indicatorLen = 1
	}
	return 1 + indicatorLen + CellWidth(RenderThemeTextCtx(rawTitle, ctx)) + indicatorLen + 1
}

// titleRoom returns the widest title section a top border width wide has
// room for beside right widgets rightWidth wide, which keep a column of
// border before them; centered titles leave the same room on their left.
func titleRoom(width, rightWidth int, align string) int {
	if rightWidth == 0 {
		return width
	}
	needed := rightWidth + 1
	if align == "left" {
		return max(width-needed, 0)
	}
	return max(width-(2*needed-1), 0)
}

// titledWidth returns the least width of a top border with a title section sectionW wide
// beside right widgets rightWidth wide: titleRoom the other way around.
func titledWidth(sectionW, rightWidth int, align string) int {
	switch {
	case rightWidth == 0:
		return sectionW
	case align == "left":
		return sectionW + rightWidth + 1
	}
	return sectionW + 2*rightWidth + 1
}

// fitTitle returns rawTitle cut to width columns, ending in an ellipsis,
// or as it is when it fits. A cut title drops its inner style tags.
func fitTitle(rawTitle string, width int, ctx StyleContext) string {
	plain := GetPlainText(RenderThemeTextCtx(rawTitle, ctx))
	if CellWidth(plain) <= width {
		return rawTitle
	}
	ellipsis := "..."
	if ctx.LineCharacters {
		ellipsis = "…"
	}
	if width <= CellWidth(ellipsis) {
		return console.Literal(TruncateRight(plain, max(width, 0)))
	}
	return console.Literal(TruncateRight(plain, width-CellWidth(ellipsis)) + ellipsis)
}

// MaxRawTitleWidth returns the widest title that fits in a box contentWidth wide beside
// widgets, for a caller that renders the title itself (RenderTitleSegmentCtx) and passes
// it on as titleTag "RAW".
func MaxRawTitleWidth(contentWidth int, showIndicators bool, titleAlign string, widgets []WidgetDef, ctx StyleContext) int {
	widgetWidth := 0
	if len(widgets) > 0 {
		widgetWidth = CellWidth(BuildDialogTitleWidgets(false, "", "", widgets, ctx))
	}
	return max(titleRoom(contentWidth, widgetWidth, titleAlign)-WidthOfTitleSegment("", showIndicators, ctx), 0)
}

// RenderBorderedBoxCtx renders content in a box with a title in its top border, or in a
// row of its own with Large Title Bars on. contentWidth is the width inside the borders,
// more if the title needs it, and targetHeight the whole box's, 0 for content's. titleTag
// is the title's style, or "RAW" for one that's rendered already.
func RenderBorderedBoxCtx(rawTitle, content string, contentWidth int, targetHeight int, focused bool, showIndicators bool, rounded bool, titleAlign string, titleTag string, ctx StyleContext, tbs ...TitleBarState) string {
	return renderBox(rawTitle, content, contentWidth, targetHeight, focused, showIndicators, rounded, titleAlign, titleTag, ctx, nil, tbs...)
}

// RenderBorderedBoxLineBGCtx is RenderBorderedBoxCtx with other backgrounds than the
// dialog's for the lines of content in lineBackgrounds.
func RenderBorderedBoxLineBGCtx(rawTitle, content string, contentWidth int, targetHeight int, focused bool, showIndicators bool, rounded bool, titleAlign string, titleTag string, ctx StyleContext, lineBackgrounds map[int]lipgloss.Style, tbs ...TitleBarState) string {
	return renderBox(rawTitle, content, contentWidth, targetHeight, focused, showIndicators, rounded, titleAlign, titleTag, ctx, lineBackgrounds, tbs...)
}

func renderBox(rawTitle, content string, width int, targetHeight int, focused bool, showIndicators bool, rounded bool, titleAlign string, titleTag string, ctx StyleContext, lineBackgrounds map[int]lipgloss.Style, tbs ...TitleBarState) string {
	var bar TitleBarState
	if len(tbs) > 0 {
		bar = tbs[0]
	}
	border := ctx.boxBorder(focused, rounded)
	light, dark := ctx.lightEdge(), ctx.darkEdge()
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")

	// A large title needs a title, isn't for submenus, and gives way to a small one when
	// content has no room beside it.
	titled := GetPlainText(rawTitle) != ""
	large := ctx.LargeTitleBars && titled && titleTag != "RAW" && !strings.HasPrefix(titleTag, "TitleSubMenu") &&
		(targetHeight <= 0 || len(lines)+LargeTitleBarOverhead+2 <= targetHeight)
	overhead := 2 // the top and bottom borders
	if large {
		overhead += LargeTitleBarOverhead
	}
	if rows := targetHeight - overhead; rows > 0 {
		lines = lines[:min(len(lines), rows)]
		for len(lines) < rows {
			lines = append(lines, "")
		}
	}

	var result strings.Builder
	if large {
		parts := buildLargeTitleParts(rawTitle, focused, showIndicators, titleTag, bar, ctx)
		width = max(width, parts.minWidth(titleAlign))
		result.WriteString(light.Render(border.TopLeft + strutil.Repeat(border.Top, width) + border.TopRight))
		result.WriteString("\n")
		result.WriteString(renderLargeTitleRow(parts, width, titleAlign, light, dark, border, ctx))
	} else {
		// The widgets sit at the right end, one line from the corner.
		widgets := ""
		if titled {
			widgets = strings.Join(bar.RightSegments, light.Render(border.Top))
		}
		if bar.Show {
			if widgets != "" {
				widgets += light.Render(border.Top)
			}
			widgets += BuildDialogTitleWidgets(bar.Focused, bar.ActiveWidget, bar.PressedWidget, bar.activeWidgets(), ctx)
		}
		widgetsW := CellWidth(widgets)

		section, sectionW, leftPad := "", 0, 0
		switch {
		case !titled:
			if widgets != "" {
				width = max(width, widgetsW+2)
			}
		case titleTag == "RAW":
			section, sectionW = rawTitle, CellWidth(rawTitle)
		default:
			marker := ""
			if bar.Changed {
				marker = changedIndicatorChar(ctx.LineCharacters)
			} else if bar.MarksChanges {
				marker = TitleMarkReserved
			}
			if bar.FixedWidth {
				decoration := WidthOfTitleSegment("", showIndicators, ctx) + 2*CellWidth(marker)
				rawTitle = fitTitle(rawTitle, titleRoom(width, widgetsW, titleAlign)-decoration, ctx)
			}
			section = RenderMarkedTitleSegmentCtx(rawTitle, marker, focused, focused, showIndicators, titleTag, ctx, bar.SpinnerIndicator, bar.rightSpinner())
			sectionW = WidthOfTitleSegment(rawTitle, showIndicators, ctx) + 2*CellWidth(marker)
		}
		if titled {
			width = max(width, titledWidth(sectionW, widgetsW, titleAlign))
			if titleAlign != "left" {
				leftPad = (width - sectionW) / 2
			}
		}
		fill := width - leftPad - sectionW - widgetsW
		if widgets != "" {
			fill--
			widgets += light.Render(border.Top)
		}
		result.WriteString(light.Render(border.TopLeft + strutil.Repeat(border.Top, leftPad)))
		result.WriteString(section)
		result.WriteString(light.Render(strutil.Repeat(border.Top, max(fill, 0))))
		result.WriteString(widgets)
		result.WriteString(light.Render(border.TopRight))
	}
	result.WriteString("\n")

	left, right := light.Render(border.Left), dark.Render(border.Right)
	for i, line := range lines {
		style, ok := lineBackgrounds[i]
		if !ok {
			style = ctx.ContentBackground
		}
		switch w := CellWidth(line); {
		case w > width:
			line = TruncateRight(line, width)
		case w < width:
			line += lipgloss.NewStyle().Background(style.GetBackground()).Render(strutil.Repeat(" ", width-w))
		}
		result.WriteString(left + MaintainBackground(line, style) + right + "\n")
	}
	result.WriteString(dark.Render(border.BottomLeft + strutil.Repeat(border.Bottom, width) + border.BottomRight))
	return result.String()
}
