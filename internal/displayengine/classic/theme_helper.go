package classic

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"

	"DockSTARTer2/internal/theme"
)

// SemanticRawStyle returns the theme's style for a tag's name.
func SemanticRawStyle(name string) lipgloss.Style {
	return theme.ThemeSemanticRawStyle(name)
}

// TextCursorColor returns the color of the text cursor.
func TextCursorColor() color.Color {
	return TextCursorStyle().GetForeground()
}

// TextCursorStyle returns the style of a drawn text cursor.
func TextCursorStyle() lipgloss.Style {
	return SemanticRawStyle("TextCursor")
}

// TextCursorFlashStyle returns the style of a drawn text cursor in the other phase of
// its blinking.
func TextCursorFlashStyle() lipgloss.Style {
	return SemanticRawStyle("TextCursorFlash")
}

// TagBracketGlyphs returns the brackets that mark a focused row.
func TagBracketGlyphs() (open, closeCh string) {
	return bracketGlyphs(GetActiveContext())
}

// disabledTag returns the name of the tag for what tag styles when it's disabled, if
// the theme has one.
func disabledTag(tag string) (name string, ok bool) {
	name = tag + "Disabled"
	return name, semstyle.GetRawTagCode(name) != ""
}

// ResolveDisabledStyle returns the style of something disabled that has tag's style
// otherwise: the theme's own one for it, else tag's dimmed.
func ResolveDisabledStyle(tag string) (style lipgloss.Style, flags semstyle.StyleFlags) {
	if name, ok := disabledTag(tag); ok {
		return SemanticRawStyle(name), semstyle.CodeToFlags(semstyle.GetRawTagCode(name))
	}
	flags = semstyle.CodeToFlags(semstyle.GetRawTagCode(tag))
	// Bold and bright text stays bright on many terminals even if it's dim.
	flags.Bold, flags.HighIntensity = false, false
	flags.Dim = true
	return flags.Apply(SemanticRawStyle(tag)), flags
}

// DisabledTagRef is ResolveDisabledStyle for use in a text: "{{|" + DisabledTagRef(tag)
// + "|}}".
func DisabledTagRef(tag string) string {
	if name, ok := disabledTag(tag); ok {
		return name
	}
	return tag + ":::bD"
}

// BorderTags returns the names of the tags that style the light and the dark part of
// borders, going by the Border Color setting: 1 is the theme's Border for both, 2 its
// Border2, and anything else each its own.
func BorderTags(borderColor int) (border, border2 string) {
	switch borderColor {
	case 1:
		return "Border", "Border"
	case 2:
		return "Border2", "Border2"
	default:
		return "Border", "Border2"
	}
}

// renderKey is what a rendered text depends on.
type renderKey struct {
	text    string
	reset   string // the codes of the style that's under it
	console bool   // its tags are the command line's
	scope   theme.Scope
}

var rendered theme.Cache[renderKey, string]

// contextOn returns the active context, with style for what's under a text if one is
// given.
func contextOn(style []lipgloss.Style) StyleContext {
	ctx := GetActiveContext()
	if len(style) > 0 {
		ctx.Dialog = style[0]
	}
	return ctx
}

// RenderThemeText renders text with the tags in it in the theme's styles. What has no
// style of its own gets defaultStyle, the dialogs' if there's none.
func RenderThemeText(text string, defaultStyle ...lipgloss.Style) string {
	return RenderThemeTextCtx(text, contextOn(defaultStyle))
}

// RenderThemeTextCtx is RenderThemeText with the styles of ctx.
func RenderThemeTextCtx(text string, ctx StyleContext) string {
	if text == "" {
		return ""
	}
	key := renderKey{text: text, reset: ctx.Dialog.String(), scope: theme.ActiveScope()}
	return rendered.Get(key, func() string {
		return semstyle.ToANSIOnBackground(text, ctx.Dialog, "")
	})
}

// RenderConsoleText is RenderThemeText with the styles that the command line has for
// the tags.
func RenderConsoleText(text string, defaultStyle ...lipgloss.Style) string {
	if text == "" {
		return ""
	}
	style := contextOn(defaultStyle).Dialog
	key := renderKey{text: text, reset: style.String(), console: true, scope: theme.ActiveScope()}
	return rendered.Get(key, func() string {
		return semstyle.ToANSIOnBackground(text, style)
	})
}

// RenderConsolePlain renders outside text as it is, never reading it for style tags:
// on defaultStyle's background, its own ANSI colors kept, the background restored
// after each of their resets. Not cached, as such text is mostly seen once.
func RenderConsolePlain(text string, defaultStyle lipgloss.Style) string {
	if text == "" {
		return ""
	}
	bgCode := strings.Split(defaultStyle.Render("_"), "_")[0]
	if bgCode == "" {
		bgCode = semstyle.CodeReset
	}
	return MaintainBackground(bgCode+text+semstyle.CodeReset, defaultStyle)
}

// MaintainBackground returns rendered text with style's background behind the parts
// that have none.
func MaintainBackground(text string, style lipgloss.Style) string {
	return semstyle.MaintainBackground(text, style)
}

// GetPlainText returns text without its style tags.
func GetPlainText(text string) string {
	return semstyle.StripTags(text)
}
