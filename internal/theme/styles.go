package theme

import (
	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"
)

// styleKey is what a style depends on.
type styleKey struct {
	name    string // a tag, a direct style, or a tag's name on its own if raw
	raw     bool
	console bool // the command line's tag of that name
	scope   Scope
}

var styles Cache[styleKey, lipgloss.Style]

// cachedStyle returns the style for key, from resolve unless it's known.
func cachedStyle(key styleKey, resolve func() lipgloss.Style) lipgloss.Style {
	key.scope = ActiveScope()
	return styles.Get(key, resolve)
}

// ThemeSemanticStyle returns the style of a tag ("{{|Name|}}") in the theme, or of a
// direct one ("{{[red]}}").
func ThemeSemanticStyle(tag string) lipgloss.Style {
	return cachedStyle(styleKey{name: tag}, func() lipgloss.Style {
		return semstyle.ToStyle(semstyle.Default, tag, lipgloss.NewStyle(), lipgloss.NewStyle())
	})
}

// ThemeSemanticRawStyle is ThemeSemanticStyle for a tag's name on its own.
func ThemeSemanticRawStyle(name string) lipgloss.Style {
	return cachedStyle(styleKey{name: name, raw: true}, func() lipgloss.Style {
		return semstyle.ToStyle(semstyle.Default, semstyle.WrapSemantic(name), lipgloss.NewStyle(), lipgloss.NewStyle())
	})
}

// ConsoleSemanticStyle returns the style of a tag on the command line, which no theme
// changes, or of a direct one.
func ConsoleSemanticStyle(tag string) lipgloss.Style {
	return cachedStyle(styleKey{name: tag, console: true}, func() lipgloss.Style {
		return semstyle.ToConsoleStyle(semstyle.Default, tag, lipgloss.NewStyle(), lipgloss.NewStyle())
	})
}

// ConsoleSemanticRawStyle is ConsoleSemanticStyle for a tag's name on its own.
func ConsoleSemanticRawStyle(name string) lipgloss.Style {
	return cachedStyle(styleKey{name: name, raw: true, console: true}, func() lipgloss.Style {
		return semstyle.ToConsoleStyle(semstyle.Default, semstyle.WrapSemantic(name), lipgloss.NewStyle(), lipgloss.NewStyle())
	})
}

// ToANSI converts semantic and direct tags to ANSI. Without a prefix uses the console
// map; with "" uses the theme map (theme-first, console fallback); with a named prefix
// qualifies theme map lookups. Delegates to semstyle.ToANSI.
func ToANSI(text string, prefix ...string) string {
	return semstyle.ToANSI(text, prefix...)
}
