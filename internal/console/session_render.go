package console

import (
	"context"
	"image/color"
	"sync"

	"github.com/GhostWriters/semstyle"
	"github.com/charmbracelet/colorprofile"
)

// TintKey returns the key that the palette of one of connType's elements ("menu",
// "programbox" or "cli", see config.AnsiColors) is registered with in semstyle.
func TintKey(connType, element string) string {
	return elementTintKey("ds2-tint-"+connType, element)
}

// elementTintKey returns the key of an element's palette, given that of the menus'.
func elementTintKey(menuKey, element string) string {
	if element == "menu" {
		return menuKey
	}
	return menuKey + "-" + element
}

// ActivateTintForElement runs fn with the palette of an element other than the menus
// that are being rendered. The caller is rendering them, see ActivateTintKey.
func ActivateTintForElement(element string, fn func()) {
	key := semstyle.ActiveTintKey()
	if key != "" {
		key = elementTintKey(key, element)
	}
	ActivateTintKey(key, fn)
}

// ActivateTintKey runs fn with the palette registered with key. It's for code that
// renders a session's menus, which holds semstyle's render lock already:
// semstyle.RunWithTint would wait for that forever.
func ActivateTintKey(key string, fn func()) {
	prev := semstyle.ActiveTintKey()
	semstyle.SetActiveTint(key)
	defer semstyle.SetActiveTint(prev)
	fn()
}

// ActivateTheme runs fn with the theme that's loaded for the tags with the given prefix,
// and the palette registered with tintKey. Like ActivateTintKey it's for code that renders
// a session's menus.
func ActivateTheme(prefix, tintKey string, fn func()) {
	prev := semstyle.ActiveThemePrefix()
	semstyle.SetActiveThemePrefix(prefix)
	defer semstyle.SetActiveThemePrefix(prev)
	ActivateTintKey(tintKey, fn)
}

// connThemePrefixes has the prefix of the tags that a connection type's own theme is
// loaded for. One without an entry has Local's, which has none.
var (
	connThemePrefixesMu sync.RWMutex
	connThemePrefixes   = map[string]string{}
)

// SetThemePrefixForConnType has connType's sessions use the theme that's loaded for the
// tags with the given prefix, "" for Local's.
func SetThemePrefixForConnType(connType, prefix string) {
	connThemePrefixesMu.Lock()
	defer connThemePrefixesMu.Unlock()
	if prefix == "" {
		delete(connThemePrefixes, connType)
		return
	}
	connThemePrefixes[connType] = prefix
}

// ThemePrefixForConnType returns the prefix set with SetThemePrefixForConnType.
func ThemePrefixForConnType(connType string) string {
	connThemePrefixesMu.RLock()
	defer connThemePrefixesMu.RUnlock()
	return connThemePrefixes[connType]
}

// BeginTint has everything rendered with connType's theme and the palette of one of its
// elements, until end is called. That holds semstyle's render lock, which each frame of
// every session takes, so none may run in the meantime.
func BeginTint(connType, element string) (end func()) {
	endScope := semstyle.BeginRenderScope(TintKey(connType, element), ThemePrefixForConnType(connType))
	endConnType := SetActiveConnType(connType)
	return func() {
		endConnType()
		endScope()
	}
}

// ActivateSessionRenderContext runs fn with the theme, palette and color profile of a
// connType session. Other sessions can't render until it returns, so it has to be
// quick.
//
// The text it renders has placeholders for the palette's colors, which
// ResolveSessionTints fills in for each frame, so what a session keeps of it stays right
// when the palette changes.
func ActivateSessionRenderContext(connType string, profile colorprofile.Profile, fn func()) {
	semstyle.RunWithProfile(profile, func() {
		defer BeginTint(connType, "menu")()
		deferTints(1)
		defer deferTints(-1)
		fn()
	})
}

// ResolveSessionTints returns a frame of a connType session with its palettes' colors
// filled in.
func ResolveSessionTints(frame, connType string) string {
	return semstyle.ResolveTints(frame, TintKey(connType, "menu"))
}

// ResolveSessionColor is ResolveSessionTints for a color on its own, such as the
// cursor's.
func ResolveSessionColor(c color.Color, connType string) color.Color {
	return semstyle.ResolveColorWithDefault(c, TintKey(connType, "menu"))
}

// ResolveTerminalTints is ResolveSessionTints for text that goes straight to this
// process's terminal.
func ResolveTerminalTints(s string) string {
	return semstyle.ResolveTints(s, TintKey("local", "cli"))
}

// sessionRenderKey is the context key for WithSessionRenderContext.
type sessionRenderKey struct{}

type sessionRenderInfo struct {
	connType string
	profile  colorprofile.Profile
}

// WithSessionRenderContext attaches the connection type and color profile of the
// session that shows what ctx's work writes, for RenderWithSessionContext.
func WithSessionRenderContext(ctx context.Context, connType string, profile colorprofile.Profile) context.Context {
	return context.WithValue(ctx, sessionRenderKey{}, sessionRenderInfo{connType: connType, profile: profile})
}

// connTypeKey is the context key for WithConnType.
type connTypeKey struct{}

// WithConnType attaches the connection type of the session that ctx's work was started
// in.
func WithConnType(ctx context.Context, connType string) context.Context {
	return context.WithValue(ctx, connTypeKey{}, connType)
}

// ConnTypeFromContext returns the connection type attached to ctx, "local" for a
// command run from the shell.
func ConnTypeFromContext(ctx context.Context) string {
	if info, ok := ctx.Value(sessionRenderKey{}).(sessionRenderInfo); ok && info.connType != "" {
		return info.connType
	}
	if ct, ok := ctx.Value(connTypeKey{}).(string); ok && ct != "" {
		return ct
	}
	return "local"
}

// RenderWithSessionContext runs fn, which builds text in colors, as the session that
// ctx's work was started in renders (see ActivateSessionRenderContext). For a command
// run from the shell, BeginTint has done that already.
func RenderWithSessionContext(ctx context.Context, fn func()) {
	info, ok := ctx.Value(sessionRenderKey{}).(sessionRenderInfo)
	if !ok {
		fn()
		return
	}
	ActivateSessionRenderContext(info.connType, info.profile, fn)
}
