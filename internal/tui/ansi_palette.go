package tui

import (
	"context"
	"fmt"
	"sync"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/colorutil"
	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/theme"
)

// RegisterConnTypeTints registers the palettes of connType's elements, for
// console.BeginTint and what renders a session. It has to be done again when the
// settings change.
func RegisterConnTypeTints(ctx context.Context, connType string, colors config.AnsiColors) {
	for _, element := range []string{"menu", "programbox", "cli"} {
		RegisterTintKey(ctx, console.TintKey(connType, element), colors.Element(element))
	}
}

// RegisterTintKey registers an element's palette in semstyle with key: its overrides,
// if they're on, and for the rest the colors of its tint, if that's on. semstyle then
// gives those instead of the terminal's own colors of the same names, which works in
// every terminal, where changing the terminal's own ones doesn't.
func RegisterTintKey(ctx context.Context, key string, element config.AnsiElementColors) {
	var colors config.AnsiElementColors
	if element.OverrideEnabled {
		colors = element
	}
	variant := ""
	if element.TintEnabled && element.Tint != "" {
		data, err := commands.ReadTint(ctx, element.Tint)
		var scheme config.AnsiElementColors
		if err == nil {
			scheme, err = config.ParseBase16Scheme(data)
		}
		if err == nil {
			meta, _ := config.ParseBase16SchemeMeta(data)
			colors, variant = colors.WithDefaults(scheme), meta.Variant
		} else {
			warnOnce(ctx, "Cannot use the tint '{{|Theme|}}%s{{[-]}}': %v", console.Literal(element.Tint), err)
		}
	}
	if palette, ok := toPalette(ctx, colors); ok {
		palette.Variant = variant
		semstyle.RegisterTint(key, palette)
	} else {
		semstyle.UnregisterTint(key)
	}
	theme.StylesChanged()
}

// toPalette returns colors as semstyle's palette, and whether it has any.
func toPalette(ctx context.Context, colors config.AnsiElementColors) (palette semstyle.Palette, ok bool) {
	hex := make([]string, len(config.AnsiSlots))
	for i, color := range colors.Colors() {
		if color == "" {
			continue
		}
		if hex[i] = colorutil.Hex(color); hex[i] == "" {
			warnOnce(ctx, "There is no color '{{|Var|}}%s{{[-]}}', which '{{|Var|}}%s{{[-]}}' is set to.", console.Literal(color), config.AnsiSlots[i].Name)
			continue
		}
		ok = true
	}
	return semstyle.Palette{
		Black: hex[0], Red: hex[1], Green: hex[2], Yellow: hex[3],
		Blue: hex[4], Magenta: hex[5], Cyan: hex[6], White: hex[7],
		BrightBlack: hex[8], BrightRed: hex[9], BrightGreen: hex[10], BrightYellow: hex[11],
		BrightBlue: hex[12], BrightMagenta: hex[13], BrightCyan: hex[14], BrightWhite: hex[15],
		Base01: hex[16], Base02: hex[17], Base04: hex[18], Base06: hex[19],
		Base09: hex[20], Base0F: hex[21], Base10: hex[22], Base11: hex[23],
	}, ok
}

// warned has the warnings that warnOnce gave.
var warned sync.Map

// warnOnce warns about something in the settings, which are applied again and again,
// the first time only.
func warnOnce(ctx context.Context, format string, args ...any) {
	if _, again := warned.LoadOrStore(fmt.Sprintf(format, args...), true); !again {
		logger.Warn(ctx, format, args...)
	}
}
