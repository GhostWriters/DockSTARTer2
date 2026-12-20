package classic

import (
	"strings"

	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// LargeTitleBarOverhead is the extra lines a large titlebar adds over a small one (title row + separator).
const LargeTitleBarOverhead = 2

// DecideLargeTitleBar returns whether a large (multi-row) title bar should
// be used, given the remaining content budget after all other overhead
// (buttons, subtitles, headings, minimum viewport rows, etc.) has already
// been subtracted, and the minimum rows that must remain after also
// reserving LargeTitleBarOverhead. Returns the decision and the adjusted
// budget (budget - LargeTitleBarOverhead if large, budget unchanged if not).
//
// enabled should be the caller's own ActiveAppearance().LargeTitleBars /
// ctx.LargeTitleBars check combined with any caller-specific precondition
// (e.g. MenuModel's "!m.subMenuMode && m.title != \"\"") — those
// preconditions stay at the call site since they're not part of the shared
// size math.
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

// titleTagFromAreaName derives the small-titlebar titleTag from a LargeTitleArea style name.
// e.g. "LargeTitleAreaQuestion" → "TitleQuestion", "LargeTitleArea" → "Title"
func titleTagFromAreaName(areaStyleName string) string {
	suffix := strings.TrimPrefix(areaStyleName, "LargeTitleArea")
	if suffix == "" {
		return "Title"
	}
	return "Title" + suffix
}

// semanticRawStyleCtx looks up a theme style, using ctx.Prefix when set so that contexts
// like the appearance-settings preview (Prefix="Preview_") resolve styles from the correct
// theme namespace rather than the currently active theme.
func semanticRawStyleCtx(name string, ctx StyleContext) lipgloss.Style {
	if ctx.Prefix != "" {
		if s := SemanticRawStyle(ctx.Prefix + name); hasExplicitBackground(s) {
			return s
		}
	}
	return SemanticRawStyle(name)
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
// a column before it; a centred one keeps room on its left to match.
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

// renderLargeTitleRow renders the title row and separator line for the large titlebar style.
// Returns two lines (no trailing newline on the second): the title row and the separator.
func renderLargeTitleRow(rawTitle string, actualWidth int, focused bool, showIndicators bool, titleTag string, titleAlign string, tbs TitleBarState, borderStyleLight, borderStyleDark lipgloss.Style, border lipgloss.Border, ctx StyleContext) string {
	p := buildLargeTitleParts(rawTitle, focused, showIndicators, titleTag, tbs, ctx)
	areaStyle, titleCtx := p.areaStyle, p.titleCtx
	renderedTitle, indL, indR := p.title, p.indL, p.indR
	titleSectionWidth := p.sectionW
	renderedWidget, rightWidgetWidth := p.widget, p.widgetW
	hasRight := renderedWidget != ""

	// Center the title in the full inner width; widget floats to the right.
	innerWidth := actualWidth
	var leftPad, rightPadMid, rightPadEnd int
	if titleAlign == "left" {
		leftPad = largeTitleLeftPad
	} else {
		leftPad = (innerWidth - titleSectionWidth) / 2
		if leftPad < 0 {
			leftPad = 0
		}
	}
	if hasRight {
		rightPadEnd = 1
		rightPadMid = innerWidth - leftPad - titleSectionWidth - rightWidgetWidth - rightPadEnd
		if rightPadMid < 0 {
			// Title is too wide to center; push it left to make room for widget.
			leftPad = innerWidth - titleSectionWidth - rightWidgetWidth - rightPadEnd
			if leftPad < 0 {
				leftPad = 0
			}
			rightPadMid = innerWidth - leftPad - titleSectionWidth - rightWidgetWidth - rightPadEnd
			if rightPadMid < 0 {
				rightPadMid = 0
			}
		}
	} else {
		rightPadMid = innerWidth - leftPad - titleSectionWidth
		if rightPadMid < 0 {
			rightPadMid = 0
		}
	}

	pad := func(n int) string {
		return strutil.Repeat(" ", n)
	}

	// Build the inner title row content (between border chars), then apply MaintainBackground
	// with LargeTitleArea as the base — same pattern as content lines use ContentBackground.
	var inner strings.Builder
	inner.WriteString(pad(leftPad))
	inner.WriteString(indL)
	inner.WriteString(renderedTitle)
	inner.WriteString(indR)
	inner.WriteString(pad(rightPadMid))
	if hasRight {
		inner.WriteString(renderedWidget)
		inner.WriteString(pad(rightPadEnd))
	}

	var row strings.Builder
	row.WriteString(borderStyleLight.Render(border.Left))
	row.WriteString(MaintainBackground(RenderThemeTextCtx(inner.String(), titleCtx), areaStyle))
	row.WriteString(borderStyleDark.Render(border.Right))
	row.WriteString("\n")

	// Separator: left connector light (left side), dashes + right connector dark (bottom-right side).
	sepL, sepR := largeTitleSepConnectors(border, ctx.LineCharacters)
	row.WriteString(borderStyleLight.Render(sepL))
	row.WriteString(borderStyleDark.Render(strutil.Repeat(border.Top, actualWidth)))
	row.WriteString(borderStyleDark.Render(sepR))

	return row.String()
}

// buildLargeTitleParts renders a large title row's title, markers and widgets.
func buildLargeTitleParts(rawTitle string, focused bool, showIndicators bool, titleTag string, tbs TitleBarState, ctx StyleContext) largeTitleParts {
	areaStyleName := "LargeTitleArea" + strings.TrimPrefix(titleTag, "Title")
	areaStyle := semanticRawStyleCtx(areaStyleName, ctx)
	if !hasExplicitBackground(areaStyle) {
		areaStyle = semanticRawStyleCtx("LargeTitleArea", ctx)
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

	// Focus indicators — plain spaces when not shown; spinner visible when running regardless of focus
	indL, indR := " ", " "
	if showIndicators {
		if tbs.SpinnerIndicator != "" {
			tag := "LargeTitleFocusIndicator"
			if !focused {
				tag = "LargeTitleUnfocusedIndicator"
			}
			indL = RenderThemeTextCtx("{{|"+tag+"|}}"+tbs.SpinnerIndicator+"{{[-]}}", titleCtx)
			indR = RenderThemeTextCtx("{{|"+tag+"|}}"+tbs.rightSpinner()+"{{[-]}}", titleCtx)
		} else if focused {
			if ctx.LineCharacters {
				indL = RenderThemeTextCtx("{{|LargeTitleFocusIndicator|}}▸{{[-]}}", titleCtx)
				indR = RenderThemeTextCtx("{{|LargeTitleFocusIndicator|}}◂{{[-]}}", titleCtx)
			} else {
				indL = RenderThemeTextCtx("{{|LargeTitleFocusIndicator|}}>{{[-]}}", titleCtx)
				indR = RenderThemeTextCtx("{{|LargeTitleFocusIndicator|}}<{{[-]}}", titleCtx)
			}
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

// RenderDialog renders a dialog with optional title embedded in the top border.
func RenderDialog(title, content string, focused bool, targetHeight int, borders ...BorderPair) string {
	return RenderDialogWithTypeCtx(title, content, focused, targetHeight, DialogTypeInfo, GetActiveContext(), borders...)
}

// RenderDialogCtx renders a dialog using a specific context
func RenderDialogCtx(title, content string, focused bool, targetHeight int, ctx StyleContext, borders ...BorderPair) string {
	return RenderDialogWithTypeCtx(title, content, focused, targetHeight, DialogTypeInfo, ctx, borders...)
}

// RenderDialogWithType renders a dialog with a specific type for title styling.
func RenderDialogWithType(title, content string, focused bool, targetHeight int, dialogType DialogType, borders ...BorderPair) string {
	return RenderDialogWithTypeCtx(title, content, focused, targetHeight, dialogType, GetActiveContext(), borders...)
}

// RenderDialogWithTypeCtx renders a dialog with a specific type using a specific context
func RenderDialogWithTypeCtx(title, content string, focused bool, targetHeight int, dialogType DialogType, ctx StyleContext, borders ...BorderPair) string {
	return renderDialogWithTypeAndWidgets(title, content, focused, targetHeight, dialogType, ctx, TitleBarState{Show: true}, borders...)
}

// RenderDialogWithTypeAndWidgets renders a dialog with explicit title bar widget state.
// Use this when the dialog embeds TitleBarFocus and manages its own widget state.
func RenderDialogWithTypeAndWidgets(title, content string, focused bool, targetHeight int, dialogType DialogType, tbs TitleBarState, borders ...BorderPair) string {
	return renderDialogWithTypeAndWidgets(title, content, focused, targetHeight, dialogType, GetActiveContext(), tbs, borders...)
}

// renderDialogWithTypeAndWidgets is the internal implementation used by both
// RenderDialogWithTypeCtx (inactive widgets) and dialogs that manage title bar focus
// (active/inactive widgets based on state).
func renderDialogWithTypeAndWidgets(title, content string, focused bool, targetHeight int, dialogType DialogType, ctx StyleContext, tbs TitleBarState, borders ...BorderPair) string {
	var border lipgloss.Border
	if len(borders) > 0 {
		if focused {
			border = borders[0].Focused
		} else {
			border = borders[0].Unfocused
		}
	} else if dialogType == DialogTypeConfirm {
		if ctx.LineCharacters {
			if focused {
				border = SlantedThickBorder
			} else {
				border = SlantedBorder
			}
		} else {
			if focused {
				border = SlantedThickAsciiBorder
			} else {
				border = SlantedAsciiBorder
			}
		}
	} else {
		if ctx.LineCharacters {
			if focused {
				border = lipgloss.ThickBorder()
			} else {
				border = lipgloss.NormalBorder()
			}
		} else {
			if focused {
				border = thickAsciiBorder
			} else {
				border = AsciiBorder
			}
		}
	}

	titleStyle := ctx.DialogTitle
	areaStyleName := "LargeTitleArea"
	switch dialogType {
	case DialogTypeSuccess:
		titleStyle = titleStyle.Foreground(ctx.StatusSuccess.GetForeground())
		areaStyleName = "LargeTitleAreaSuccess"
	case DialogTypeWarning:
		titleStyle = titleStyle.Foreground(ctx.StatusWarn.GetForeground())
		areaStyleName = "LargeTitleAreaWarn"
	case DialogTypeError:
		titleStyle = titleStyle.Foreground(SemanticRawStyle("TitleError").GetForeground())
		areaStyleName = "LargeTitleAreaError"
	case DialogTypeConfirm:
		titleStyle = SemanticRawStyle("TitleQuestion") // Semantic
		areaStyleName = "LargeTitleAreaQuestion"
	}

	return renderDialogWithBorderCtx(title, content, border, focused, targetHeight, true, true, titleStyle, ctx, tbs, areaStyleName)
}

// RenderUniformBlockDialog renders a dialog with block borders and uniform dark colors
func RenderUniformBlockDialog(title, content string) string {
	return RenderUniformBlockDialogCtx(title, content, GetActiveContext())
}

// RenderUniformBlockDialogCtx renders a uniform block dialog using specific context
func RenderUniformBlockDialogCtx(title, content string, ctx StyleContext) string {
	borders := GetBlockBorders(ctx.LineCharacters)
	return renderDialogWithBorderCtx(title, content, borders.Focused, true, 0, false, false, ctx.DialogTitleHelp, ctx, TitleBarState{}, "LargeTitleArea")
}

// RenderTitleSegmentCtx renders a single title segment with connectors and optional indicators.
// This is the "title routine" that can be called multiple times for side-by-side titles.
// spinnerIndicator, when non-empty, replaces the focus indicators with the given frame character.
// Pass a second value to use a different frame for the right indicator (counter-clockwise effect).
func RenderTitleSegmentCtx(rawTitle string, borderFocused bool, contentFocused bool, showIndicators bool, titleTag string, ctx StyleContext, spinnerIndicator ...string) string {
	return RenderMarkedTitleSegmentCtx(rawTitle, "", borderFocused, contentFocused, showIndicators, titleTag, ctx, spinnerIndicator...)
}

// RenderChangedMarker returns the changed marker drawn before a changed
// label, styled like the panel's changed indicator
// (PanelTitleChangedIndicator), for drawing in a border.
func RenderChangedMarker(ctx StyleContext) string {
	left, _ := RenderChangedMarkers(ctx)
	return left
}

// RenderChangedMarkers returns the changed markers drawn before and after a
// changed label (see ChangedIndicatorChars), styled like RenderChangedMarker.
func RenderChangedMarkers(ctx StyleContext) (left, right string) {
	style := ctx.BorderFlags.Apply(lipgloss.NewStyle()).Foreground(ctx.BorderColor).Background(ctx.Dialog.GetBackground())
	l, r := ChangedIndicatorChars(ctx.LineCharacters)
	// Each starts from a full reset, so attributes the text before it left
	// on (e.g. a dim label) don't carry into it.
	const reset = "\x1b[m"
	return reset + style.Render(theme.ToANSI("{{|PanelTitleChangedIndicator|}}"+l+"{{[-]}}", ctx.Prefix)),
		reset + style.Render(theme.ToANSI("{{|PanelTitleChangedIndicator|}}"+r+"{{[-]}}", ctx.Prefix))
}

// TitleMarkReserved, as RenderMarkedTitleSegmentCtx's marker, keeps the
// changed markers' columns blank, so marking the title moves nothing.
const TitleMarkReserved = " "

// RenderMarkedTitleSegmentCtx is RenderTitleSegmentCtx with, when marker is
// non-empty, the changed markers (see RenderChangedMarkers) on both sides of
// the title outside the indicators; blanks for TitleMarkReserved.
func RenderMarkedTitleSegmentCtx(rawTitle, marker string, borderFocused bool, contentFocused bool, showIndicators bool, titleTag string, ctx StyleContext, spinnerIndicator ...string) string {
	spinInd := ""
	spinIndR := ""
	if len(spinnerIndicator) > 0 {
		spinInd = spinnerIndicator[0]
		spinIndR = spinInd
	}
	if len(spinnerIndicator) > 1 {
		spinIndR = spinnerIndicator[1]
	}
	if titleTag != "" {
		rawTitle = semstyle.WrapSemantic(titleTag) + rawTitle
	}
	renderedTitle := RenderThemeTextCtx(rawTitle, ctx)

	var leftT, rightT string
	if !ctx.DrawBorders {
		leftT = " "
		rightT = " "
	} else if ctx.LineCharacters {
		if borderFocused {
			leftT = "┫"
			rightT = "┣"
		} else {
			leftT = "┤"
			rightT = "├"
		}
	} else {
		if borderFocused {
			leftT = "H"
			rightT = "H"
		} else {
			leftT = "|"
			rightT = "|"
		}
	}

	borderBG := ctx.Dialog.GetBackground()
	borderStyleLight := ctx.BorderFlags.Apply(lipgloss.NewStyle()).
		Foreground(ctx.BorderColor).
		Background(borderBG)

	markerL, markerR := "", ""
	switch marker {
	case "":
	case TitleMarkReserved:
		blank := borderStyleLight.Render(theme.ToANSI("{{|TitleUnfocusedIndicator|}} {{[-]}}", ctx.Prefix))
		markerL, markerR = blank, blank
	default:
		markerL, markerR = RenderChangedMarkers(ctx)
	}

	var result strings.Builder
	result.WriteString(borderStyleLight.Render(leftT))
	result.WriteString(markerL)

	if showIndicators {
		if contentFocused {
			var ind string
			if spinInd != "" {
				ind = spinInd
			} else if ctx.LineCharacters {
				ind = "▸"
			} else {
				ind = ">"
			}
			result.WriteString(borderStyleLight.Render(theme.ToANSI("{{|TitleFocusIndicator|}}"+ind+"{{[-]}}", ctx.Prefix)))
		} else if spinInd != "" {
			result.WriteString(borderStyleLight.Render(theme.ToANSI("{{|TitleUnfocusedIndicator|}}"+spinInd+"{{[-]}}", ctx.Prefix)))
		} else {
			result.WriteString(borderStyleLight.Render(theme.ToANSI("{{|TitleUnfocusedIndicator|}} {{[-]}}", ctx.Prefix)))
		}
	}

	result.WriteString(renderedTitle)

	if showIndicators {
		if contentFocused {
			var ind string
			if spinIndR != "" {
				ind = spinIndR
			} else if ctx.LineCharacters {
				ind = "◂"
			} else {
				ind = "<"
			}
			result.WriteString(borderStyleLight.Render(theme.ToANSI("{{|TitleFocusIndicator|}}"+ind+"{{[-]}}", ctx.Prefix)))
		} else if spinIndR != "" {
			result.WriteString(borderStyleLight.Render(theme.ToANSI("{{|TitleUnfocusedIndicator|}}"+spinIndR+"{{[-]}}", ctx.Prefix)))
		} else {
			result.WriteString(borderStyleLight.Render(theme.ToANSI("{{|TitleUnfocusedIndicator|}} {{[-]}}", ctx.Prefix)))
		}
	}

	result.WriteString(markerR)
	result.WriteString(borderStyleLight.Render(rightT))
	return result.String()
}

// WidthOfTitleSegment returns the visual width of a title segment including connectors and indicators.
func WidthOfTitleSegment(rawTitle string, showIndicators bool, ctx StyleContext) int {
	indicatorLen := 0
	if showIndicators {
		indicatorLen = 1
	}
	return 1 + indicatorLen + WidthWithoutZones(RenderThemeTextCtx(rawTitle, ctx)) + indicatorLen + 1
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

// fitTitle returns rawTitle cut to width columns, ending in an ellipsis,
// or as it is when it fits. A cut title drops its inner style tags.
func fitTitle(rawTitle string, width int, ctx StyleContext) string {
	plain := GetPlainText(RenderThemeTextCtx(rawTitle, ctx))
	if WidthWithoutZones(plain) <= width {
		return rawTitle
	}
	ellipsis := "..."
	if ctx.LineCharacters {
		ellipsis = "…"
	}
	if width <= WidthWithoutZones(ellipsis) {
		return console.Literal(TruncateRight(plain, max(width, 0)))
	}
	return console.Literal(TruncateRight(plain, width-WidthWithoutZones(ellipsis)) + ellipsis)
}

// MaxRawTitleWidth returns the longest raw title text (unstyled character
// count) that fits inside a "RAW"-titleTag RenderBorderedBoxCtx call of the
// given contentWidth alongside the given widgets, without triggering that
// function's fit-the-title/fit-the-widgets growth (see its titleSectionLen
// and rightWidget handling) -- computed directly from the same widget-width
// and centering math it uses internally, not by rendering and measuring.
// Pass the resulting length to strutil/displayengine.TruncateRight on the
// raw title before wrapping it (e.g. via RenderTitleSegmentCtx) and handing
// it to RenderBorderedBoxCtx as titleTag "RAW".
func MaxRawTitleWidth(contentWidth int, showIndicators bool, titleAlign string, widgets []WidgetDef, ctx StyleContext) int {
	decorationOverhead := WidthOfTitleSegment("", showIndicators, ctx)

	widgetWidth := 0
	if len(widgets) > 0 {
		widgetWidth = WidthWithoutZones(BuildDialogTitleWidgets(false, "", "", widgets, ctx))
	}
	if widgetWidth == 0 {
		return max(contentWidth-decorationOverhead, 0)
	}

	// Mirrors the exact "needed := rightWidgetWidth + 1; grow actualWidth
	// until actualWidth-titleSectionLen-leftPad >= needed" loop below, but
	// solved for the largest titleSectionLen at a *fixed* contentWidth
	// (never growing) instead: left-aligned has no pad, so the full
	// remainder must clear needed; centered splits the remainder roughly in
	// half (leftPad = remaining/2, integer division), so the widget side
	// only gets ceil(remaining/2) -- remaining must be at least 2*needed-1
	// for that ceiling to clear needed.
	needed := widgetWidth + 1
	var maxTitleSectionLen int
	if titleAlign == "left" {
		maxTitleSectionLen = contentWidth - needed
	} else {
		maxTitleSectionLen = contentWidth - (2*needed - 1)
	}
	maxTitleSectionLen = max(maxTitleSectionLen, 0)

	return max(maxTitleSectionLen-decorationOverhead, 0)
}

// RenderBorderedBoxCtx renders a dialog with title and borders using a specific context.
// Unlike renderDialogWithBorderCtx, this accepts a known contentWidth instead of measuring content.
func RenderBorderedBoxCtx(rawTitle, content string, contentWidth int, targetHeight int, focused bool, showIndicators bool, rounded bool, titleAlign string, titleTag string, ctx StyleContext, tbs ...TitleBarState) string {
	return renderBorderedBoxCtxImpl(rawTitle, content, contentWidth, targetHeight, focused, showIndicators, rounded, titleAlign, titleTag, ctx, nil, tbs...)
}

// RenderBorderedBoxLineBGCtx is RenderBorderedBoxCtx with a 0-based line-index
// -> background override for lines that carry their own background.
func RenderBorderedBoxLineBGCtx(rawTitle, content string, contentWidth int, targetHeight int, focused bool, showIndicators bool, rounded bool, titleAlign string, titleTag string, ctx StyleContext, lineBackgrounds map[int]lipgloss.Style, tbs ...TitleBarState) string {
	return renderBorderedBoxCtxImpl(rawTitle, content, contentWidth, targetHeight, focused, showIndicators, rounded, titleAlign, titleTag, ctx, lineBackgrounds, tbs...)
}

// renderBorderedBoxCtxImpl is RenderBorderedBoxCtx's shared implementation,
// with an added lineBackgrounds parameter: an optional 0-based line-index ->
// background override, consulted instead of ctx.ContentBackground for the
// per-line MaintainBackground pass below. Lets a caller that joined content
// from multiple sections (viewWithSections) preserve a specific section's
// own background (e.g. ProgramBox's console viewport, styled differently
// from the surrounding dialog) through this function's line-by-line
// reprocessing, without every one of RenderBorderedBoxCtx's ~12 call sites
// needing to know about it -- nil (via the public wrapper above) means "use
// ctx.ContentBackground for every line," unchanged from before this existed.
func renderBorderedBoxCtxImpl(rawTitle, content string, contentWidth int, targetHeight int, focused bool, showIndicators bool, rounded bool, titleAlign string, titleTag string, ctx StyleContext, lineBackgrounds map[int]lipgloss.Style, tbs ...TitleBarState) string {
	var border lipgloss.Border
	if !ctx.DrawBorders {
		border = lipgloss.HiddenBorder()
	} else if !ctx.SquareBorder && (ctx.Type == DialogTypeConfirm || ctx.AngledBorder) {
		if ctx.LineCharacters {
			if focused {
				border = SlantedThickBorder
			} else {
				border = SlantedBorder
			}
		} else {
			if focused {
				border = SlantedThickAsciiBorder
			} else {
				border = SlantedAsciiBorder
			}
		}
	} else if rounded {
		if ctx.LineCharacters {
			if focused {
				border = ThickRoundedBorder
			} else {
				border = lipgloss.RoundedBorder()
			}
		} else {
			if focused {
				border = RoundedThickAsciiBorder
			} else {
				border = RoundedAsciiBorder
			}
		}
	} else {
		if ctx.LineCharacters {
			if focused {
				border = lipgloss.ThickBorder()
			} else {
				border = lipgloss.NormalBorder()
			}
		} else {
			if focused {
				border = thickAsciiBorder
			} else {
				border = AsciiBorder
			}
		}
	}

	borderBG := ctx.Dialog.GetBackground()
	borderStyleLight := ctx.BorderFlags.Apply(lipgloss.NewStyle()).
		Foreground(ctx.BorderColor).
		Background(borderBG)
	borderStyleDark := ctx.Border2Flags.Apply(lipgloss.NewStyle()).
		Foreground(ctx.Border2Color).
		Background(borderBG)

	// Trim trailing newline so we don't treat a terminal newline as an extra blank line.
	// Standard bubbletea components (like list) usually include a trailing newline.
	content = strings.TrimSuffix(content, "\n")
	lines := strings.Split(content, "\n")
	actualWidth := contentWidth

	// Decide useLarge BEFORE padding so the line-count check uses the original content height.
	// Large requires a title, is not used for submenus (caller sets LargeTitleBars=false),
	// and falls back to small when height is constrained.
	// Extract the single optional TitleBarState (zero value = no widgets).
	var tbsState TitleBarState
	if len(tbs) > 0 {
		tbsState = tbs[0]
	}

	isSubmenu := titleTag == "TitleSubMenu" || titleTag == "TitleSubMenuFocused" || strings.HasPrefix(titleTag, "TitleSubMenu:")
	useLarge := ctx.LargeTitleBars && GetPlainText(rawTitle) != "" && titleTag != "RAW" && !isSubmenu
	if useLarge && targetHeight > 0 {
		// Fall back if there isn't room for the extra 2 lines.
		if len(lines)+LargeTitleBarOverhead+2 > targetHeight {
			useLarge = false
		}
	}

	// Pad content to fill the height budget using the correct overhead.
	overhead := 2 // top border + bottom border
	if useLarge {
		overhead += LargeTitleBarOverhead
	}
	if targetHeight > overhead {
		contentHeight := len(lines)
		neededPadding := (targetHeight - overhead) - contentHeight
		if neededPadding > 0 {
			for i := 0; i < neededPadding; i++ {
				lines = append(lines, "")
			}
		}
	}

	var result strings.Builder

	if useLarge {
		// Large titlebar: plain top border, then title row + separator.
		// renderLargeTitleRow builds large widgets internally from tbsState.
		p := buildLargeTitleParts(rawTitle, focused, showIndicators, titleTag, tbsState, ctx)
		actualWidth = max(actualWidth, p.minWidth(titleAlign))
		result.WriteString(borderStyleLight.Render(border.TopLeft))
		result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, actualWidth)))
		result.WriteString(borderStyleLight.Render(border.TopRight))
		result.WriteString("\n")
		result.WriteString(renderLargeTitleRow(rawTitle, actualWidth, focused, showIndicators, titleTag, titleAlign, tbsState, borderStyleLight, borderStyleDark, border, ctx))
		result.WriteString("\n")
	} else {
		result.WriteString(borderStyleLight.Render(border.TopLeft))
		if GetPlainText(rawTitle) == "" {
			// Untitled: any widgets sit at the right end, one line from the corner.
			rightWidget := ""
			if tbsState.Show {
				rightWidget = BuildDialogTitleWidgets(tbsState.Focused, tbsState.ActiveWidget, tbsState.PressedWidget, tbsState.activeWidgets(), ctx)
			}
			if rightWidget == "" {
				result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, actualWidth)))
			} else {
				w := WidthWithoutZones(rightWidget)
				actualWidth = max(actualWidth, w+2)
				result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, actualWidth-w-1)))
				result.WriteString(rightWidget)
				result.WriteString(borderStyleLight.Render(border.Top))
			}
		} else {
			// Small titlebar: build small-style widgets from tbsState.
			rightWidget := strings.Join(tbsState.RightSegments, borderStyleLight.Render(border.Top))
			if tbsState.Show {
				if rightWidget != "" {
					rightWidget += borderStyleLight.Render(border.Top)
				}
				rightWidget += BuildDialogTitleWidgets(tbsState.Focused, tbsState.ActiveWidget, tbsState.PressedWidget, tbsState.activeWidgets(), ctx)
			}
			rightWidgetWidth := WidthWithoutZones(rightWidget)

			var renderedSegment string
			var titleSectionLen int
			if titleTag == "RAW" {
				renderedSegment = rawTitle
				titleSectionLen = WidthWithoutZones(rawTitle)
			} else {
				marker := ""
				if tbsState.Changed {
					marker = changedIndicatorChar(ctx.LineCharacters)
				} else if tbsState.MarksChanges {
					marker = TitleMarkReserved
				}
				decoration := WidthOfTitleSegment("", showIndicators, ctx) + 2*WidthWithoutZones(marker)
				if tbsState.FixedWidth {
					rawTitle = fitTitle(rawTitle, titleRoom(actualWidth, rightWidgetWidth, titleAlign)-decoration, ctx)
				}
				renderedSegment = RenderMarkedTitleSegmentCtx(rawTitle, marker, focused, focused, showIndicators, titleTag, ctx, tbsState.SpinnerIndicator)
				titleSectionLen = WidthOfTitleSegment(rawTitle, showIndicators, ctx) + 2*WidthWithoutZones(marker)
			}
			if titleSectionLen > actualWidth {
				actualWidth = titleSectionLen
			}
			if rightWidget != "" {
				needed := rightWidgetWidth + 1
				for {
					lp := 0
					if titleAlign != "left" {
						lp = (actualWidth - titleSectionLen) / 2
					}
					if actualWidth-titleSectionLen-lp >= needed {
						break
					}
					actualWidth++
				}
			}
			var leftPad int
			if titleAlign == "left" {
				leftPad = 0
			} else {
				leftPad = (actualWidth - titleSectionLen) / 2
			}
			remaining := actualWidth - titleSectionLen - leftPad
			var rightPadMid, rightPadEnd int
			if rightWidget != "" {
				rightPadEnd = 1
				rightPadMid = remaining - rightWidgetWidth - rightPadEnd
				if rightPadMid < 0 {
					rightPadMid = 0
				}
			} else {
				rightPadMid = remaining
				if rightPadMid < 0 {
					rightPadMid = 0
				}
			}
			result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, leftPad)))
			result.WriteString(renderedSegment)
			result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, rightPadMid)))
			if rightWidget != "" {
				result.WriteString(rightWidget)
				result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, rightPadEnd)))
			}
		}
		result.WriteString(borderStyleLight.Render(border.TopRight))
		result.WriteString("\n")
	}

	maxLines := len(lines)
	if targetHeight > overhead {
		maxLines = targetHeight - overhead
	}

	for i, line := range lines {
		if i >= maxLines {
			break
		}
		result.WriteString(borderStyleLight.Render(border.Left))
		// Use WidthWithoutZones to get accurate visual width (zone markers are invisible)
		textWidth := WidthWithoutZones(line)

		lineStyle := ctx.ContentBackground
		if lineBackgrounds != nil {
			if override, ok := lineBackgrounds[i]; ok {
				lineStyle = override
			}
		}
		contentBG := lineStyle.GetBackground()
		var fullLine string
		if textWidth > actualWidth {
			// Truncate lines that are too wide to prevent bleeding
			truncated := TruncateRight(line, actualWidth)
			fullLine = MaintainBackground(truncated, lineStyle)
		} else if textWidth < actualWidth {
			// Pad lines that are too narrow
			padding := lipgloss.NewStyle().Background(contentBG).Render(strutil.Repeat(" ", actualWidth-textWidth))
			fullLine = MaintainBackground(line+padding, lineStyle)
		} else {
			fullLine = MaintainBackground(line, lineStyle)
		}

		result.WriteString(fullLine)
		result.WriteString(borderStyleDark.Render(border.Right))
		result.WriteString("\n")
	}

	result.WriteString(borderStyleDark.Render(border.BottomLeft))
	result.WriteString(borderStyleDark.Render(strutil.Repeat(border.Bottom, actualWidth)))
	result.WriteString(borderStyleDark.Render(border.BottomRight))

	return result.String()
}

// renderDialogWithBorderCtx handles internal shared rendering logic using a specific context.
func renderDialogWithBorderCtx(title, content string, border lipgloss.Border, focused bool, targetHeight int, threeD bool, useConnectors bool, _ lipgloss.Style, ctx StyleContext, tbs TitleBarState, areaStyleName string) string {
	if title != "" && !strings.HasSuffix(title, "{{[-]}}") {
		title += "{{[-]}}"
	}

	borderBG := ctx.Dialog.GetBackground()
	borderStyleLight := ctx.BorderFlags.Apply(lipgloss.NewStyle()).
		Foreground(ctx.BorderColor).
		Background(borderBG)
	borderStyleDark := ctx.Border2Flags.Apply(lipgloss.NewStyle()).
		Foreground(ctx.Border2Color).
		Background(borderBG)

	if !threeD {
		borderStyleLight = borderStyleDark
	}

	// Render content first to measure actual width (used by both large and small paths).
	content = RenderThemeText(content, ctx.ContentBackground)
	lines := strings.Split(content, "\n")
	actualWidth := 0
	for _, line := range lines {
		w := WidthWithoutZones(line)
		if w > actualWidth {
			actualWidth = w
		}
	}

	// Determine large title bar mode.
	useLargeInner := ctx.LargeTitleBars && title != ""
	if useLargeInner && targetHeight > 0 {
		if len(lines)+LargeTitleBarOverhead+2 > targetHeight {
			useLargeInner = false
		}
	}

	// Save raw title for the large path (renderLargeTitleRow handles its own styling).
	// For the small path, render using the semantic title tag derived from areaStyleName
	// (e.g. "LargeTitleAreaQuestion" → "TitleQuestion") so colors match the large path.
	rawTitle := strings.TrimSuffix(title, "{{[-]}}")
	if !useLargeInner {
		titleTag := titleTagFromAreaName(areaStyleName)
		titleCtx := ctx
		titleCtx.Dialog = titleCtx.Dialog.Background(borderBG)
		title = RenderThemeTextCtx("{{|"+titleTag+"|}}"+rawTitle+"{{[-]}}", titleCtx)
	}

	innerOverhead := 2
	if useLargeInner {
		innerOverhead += LargeTitleBarOverhead
	}

	if targetHeight > innerOverhead {
		contentHeight := len(lines)
		neededPadding := (targetHeight - innerOverhead) - contentHeight
		if neededPadding > 0 {
			for i := 0; i < neededPadding; i++ {
				lines = append(lines, "")
			}
		}
	}

	var result strings.Builder

	if useLargeInner {
		// Large titlebar: use renderLargeTitleRow with raw title and LargeTitle* styles,
		// matching the menu/RenderBorderedBoxCtx path exactly.
		p := buildLargeTitleParts(rawTitle, focused, true, titleTagFromAreaName(areaStyleName), tbs, ctx)
		actualWidth = max(actualWidth, p.minWidth(ctx.DialogTitleAlign))
		result.WriteString(borderStyleLight.Render(border.TopLeft))
		result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, actualWidth)))
		result.WriteString(borderStyleLight.Render(border.TopRight))
		result.WriteString("\n")
		result.WriteString(renderLargeTitleRow(rawTitle, actualWidth, focused, true, titleTagFromAreaName(areaStyleName), ctx.DialogTitleAlign, tbs, borderStyleLight, borderStyleDark, border, ctx))
		result.WriteString("\n")
	} else {
		// Small titlebar: build small-style widgets from tbs.
		rightWidget := ""
		if tbs.Show {
			rightWidget = BuildDialogTitleWidgets(tbs.Focused, tbs.ActiveWidget, tbs.PressedWidget, tbs.activeWidgets(), ctx)
		}
		result.WriteString(borderStyleLight.Render(border.TopLeft))
		if title == "" {
			result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, actualWidth)))
		} else {
			var leftT, rightT string
			if useConnectors {
				if ctx.LineCharacters {
					if focused {
						leftT = "┫"
						rightT = "┣"
					} else {
						leftT = "┤"
						rightT = "├"
					}
				} else {
					if focused {
						leftT = "H"
						rightT = "H"
					} else {
						leftT = "|"
						rightT = "|"
					}
				}
			} else {
				leftT = border.Top
				rightT = border.Top
			}

			titleSectionLen := 1 + 1 + lipgloss.Width(title) + 1 + 1
			if titleSectionLen > actualWidth {
				actualWidth = titleSectionLen
			}
			rightWidgetWidth := WidthWithoutZones(rightWidget)
			if rightWidget != "" {
				needed := rightWidgetWidth + 1
				for {
					lp := 0
					if ctx.DialogTitleAlign != "left" {
						lp = (actualWidth - titleSectionLen) / 2
					}
					if actualWidth-titleSectionLen-lp >= needed {
						break
					}
					actualWidth++
				}
			}

			var leftPad int
			if ctx.DialogTitleAlign == "left" {
				leftPad = 0
			} else {
				leftPad = (actualWidth - titleSectionLen) / 2
			}
			rightPad := actualWidth - titleSectionLen - leftPad
			var rightPadMid, rightPadEnd int
			if rightWidget != "" {
				rightPadEnd = 1
				rightPadMid = rightPad - rightWidgetWidth - rightPadEnd
				if rightPadMid < 0 {
					rightPadMid = 0
				}
			} else {
				rightPadMid = rightPad
				if rightPadMid < 0 {
					rightPadMid = 0
				}
			}
			result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, leftPad)))
			result.WriteString(borderStyleLight.Render(leftT))
			spinInd := tbs.SpinnerIndicator
			spinIndR := tbs.rightSpinner()
			if focused {
				var ind string
				if spinInd != "" {
					ind = spinInd
				} else if ctx.LineCharacters {
					ind = "▸"
				} else {
					ind = ">"
				}
				result.WriteString(borderStyleLight.Render(theme.ToANSI("{{|TitleFocusIndicator|}}"+ind, "")))
			} else if spinInd != "" {
				result.WriteString(borderStyleLight.Render(theme.ToANSI("{{|TitleUnfocusedIndicator|}}"+spinInd, "")))
			} else {
				result.WriteString(borderStyleLight.Render(" "))
			}
			result.WriteString(title)
			if focused {
				var ind string
				if spinIndR != "" {
					ind = spinIndR
				} else if ctx.LineCharacters {
					ind = "◂"
				} else {
					ind = "<"
				}
				result.WriteString(borderStyleLight.Render(theme.ToANSI("{{|TitleFocusIndicator|}}"+ind, "")))
			} else if spinIndR != "" {
				result.WriteString(borderStyleLight.Render(theme.ToANSI("{{|TitleUnfocusedIndicator|}}"+spinIndR, "")))
			} else {
				result.WriteString(borderStyleLight.Render(" "))
			}
			result.WriteString(borderStyleLight.Render(rightT))
			result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, rightPadMid)))
			if rightWidget != "" {
				result.WriteString(rightWidget)
				result.WriteString(borderStyleLight.Render(strutil.Repeat(border.Top, rightPadEnd)))
			}
		}
		result.WriteString(borderStyleLight.Render(border.TopRight))
		result.WriteString("\n")
	}

	maxLines := len(lines)
	if targetHeight > innerOverhead {
		maxLines = targetHeight - innerOverhead
	}

	for i, line := range lines {
		if i >= maxLines {
			break
		}
		result.WriteString(borderStyleLight.Render(border.Left))
		// Use WidthWithoutZones to get accurate visual width (zone markers are invisible)
		textWidth := WidthWithoutZones(line)
		padding := ""
		contentBG := ctx.ContentBackground.GetBackground()
		if textWidth < actualWidth {
			padding = lipgloss.NewStyle().Background(contentBG).Render(strutil.Repeat(" ", actualWidth-textWidth))
		}
		fullLine := MaintainBackground(line+padding, ctx.ContentBackground)
		result.WriteString(fullLine)
		result.WriteString(borderStyleDark.Render(border.Right))
		result.WriteString("\n")
	}

	result.WriteString(borderStyleDark.Render(border.BottomLeft))
	result.WriteString(borderStyleDark.Render(strutil.Repeat(border.Bottom, actualWidth)))
	result.WriteString(borderStyleDark.Render(border.BottomRight))

	return result.String()
}
