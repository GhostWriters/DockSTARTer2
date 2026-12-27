package config

import (
	"slices"
	"strings"
)

// AnsiElementColors is one element's palette (see AnsiColors): the 16 standard ANSI
// colors, and the 8 slots that base16 and base24 schemes have besides those. A color
// is anything semstyle.ToColor understands: a hex value ("#ffffff"), an ANSI name, or
// another color's name ("grey"). An empty one leaves the terminal's own.
type AnsiElementColors struct {
	// TintEnabled applies Tint (--theme-tint, --theme-no-tint).
	TintEnabled bool `toml:"tint_enabled" yaml:"-"`

	// OverrideEnabled applies the colors below (--theme-ansi-override,
	// --theme-no-ansi-override).
	OverrideEnabled bool `toml:"override_enabled" yaml:"-"`

	// Tint is a reference to a tinted-theming base16 or base24 scheme, "" for none.
	// It has the colors that aren't set below. --tint sets it, to one of:
	//   - "file:<path>"     a scheme file
	//   - "user:<name>"     a scheme file in paths.GetTintsDir()
	//   - "embedded:<name>" a scheme that comes with DS2
	//   - "repo:<name>"     a scheme of github.com/tinted-theming/schemes, from a
	//     clone made when it's first needed. "base16-" or "base24-" before its name
	//     picks one of the repo's two folders, instead of base24, then base16.
	Tint string `toml:"tint" yaml:"-"`

	// The colors are named after the base16/base24 slot they have in a scheme file (see
	// tinted-theming/base24's styling.md), to copy between that and the config file.
	Base00 string `toml:"base00" yaml:"base00"`
	Base08 string `toml:"base08" yaml:"base08"`
	Base0B string `toml:"base0b" yaml:"base0B"`
	Base0A string `toml:"base0a" yaml:"base0A"`
	Base0D string `toml:"base0d" yaml:"base0D"`
	Base0E string `toml:"base0e" yaml:"base0E"`
	Base0C string `toml:"base0c" yaml:"base0C"`
	Base05 string `toml:"base05" yaml:"base05"`
	Base03 string `toml:"base03" yaml:"base03"`
	Base12 string `toml:"base12" yaml:"base12"`
	Base14 string `toml:"base14" yaml:"base14"`
	Base13 string `toml:"base13" yaml:"base13"`
	Base16 string `toml:"base16" yaml:"base16"`
	Base17 string `toml:"base17" yaml:"base17"`
	Base15 string `toml:"base15" yaml:"base15"`
	Base07 string `toml:"base07" yaml:"base07"`
	Base01 string `toml:"base01" yaml:"base01"`
	Base02 string `toml:"base02" yaml:"base02"`
	Base04 string `toml:"base04" yaml:"base04"`
	Base06 string `toml:"base06" yaml:"base06"`
	Base09 string `toml:"base09" yaml:"base09"`
	Base0F string `toml:"base0f" yaml:"base0F"`
	Base10 string `toml:"base10" yaml:"base10"`
	Base11 string `toml:"base11" yaml:"base11"`
}

// AnsiSlot is one of a palette's colors.
type AnsiSlot struct {
	Name string // its base16/base24 slot: "base08"
	ANSI string // its ANSI name: "red"; "" for the slots without an ANSI color

	field func(*AnsiElementColors) *string
}

// AnsiSlots are a palette's colors: the 16 ANSI ones in their order, then the 8
// others. An empty one of those gets a stand-in made from the 16 (see
// semstyle.Palette).
var AnsiSlots = []AnsiSlot{
	{"base00", "black", func(c *AnsiElementColors) *string { return &c.Base00 }},
	{"base08", "red", func(c *AnsiElementColors) *string { return &c.Base08 }},
	{"base0b", "green", func(c *AnsiElementColors) *string { return &c.Base0B }},
	{"base0a", "yellow", func(c *AnsiElementColors) *string { return &c.Base0A }},
	{"base0d", "blue", func(c *AnsiElementColors) *string { return &c.Base0D }},
	{"base0e", "magenta", func(c *AnsiElementColors) *string { return &c.Base0E }},
	{"base0c", "cyan", func(c *AnsiElementColors) *string { return &c.Base0C }},
	{"base05", "white", func(c *AnsiElementColors) *string { return &c.Base05 }},
	{"base03", "bright-black", func(c *AnsiElementColors) *string { return &c.Base03 }},
	{"base12", "bright-red", func(c *AnsiElementColors) *string { return &c.Base12 }},
	{"base14", "bright-green", func(c *AnsiElementColors) *string { return &c.Base14 }},
	{"base13", "bright-yellow", func(c *AnsiElementColors) *string { return &c.Base13 }},
	{"base16", "bright-blue", func(c *AnsiElementColors) *string { return &c.Base16 }},
	{"base17", "bright-magenta", func(c *AnsiElementColors) *string { return &c.Base17 }},
	{"base15", "bright-cyan", func(c *AnsiElementColors) *string { return &c.Base15 }},
	{"base07", "bright-white", func(c *AnsiElementColors) *string { return &c.Base07 }},
	{"base01", "", func(c *AnsiElementColors) *string { return &c.Base01 }},
	{"base02", "", func(c *AnsiElementColors) *string { return &c.Base02 }},
	{"base04", "", func(c *AnsiElementColors) *string { return &c.Base04 }},
	{"base06", "", func(c *AnsiElementColors) *string { return &c.Base06 }},
	{"base09", "", func(c *AnsiElementColors) *string { return &c.Base09 }},
	{"base0f", "", func(c *AnsiElementColors) *string { return &c.Base0F }},
	{"base10", "", func(c *AnsiElementColors) *string { return &c.Base10 }},
	{"base11", "", func(c *AnsiElementColors) *string { return &c.Base11 }},
}

// FindAnsiSlot returns the slot with the base16/base24 or ANSI name given, in upper
// or lower case.
func FindAnsiSlot(name string) (slot AnsiSlot, ok bool) {
	name = strings.ToLower(name)
	i := slices.IndexFunc(AnsiSlots, func(s AnsiSlot) bool { return name != "" && (name == s.Name || name == s.ANSI) })
	if i < 0 {
		return AnsiSlot{}, false
	}
	return AnsiSlots[i], true
}

// In returns c's color in the slot, to read or set.
func (s AnsiSlot) In(c *AnsiElementColors) *string { return s.field(c) }

// Colors returns c's colors, in the order of AnsiSlots.
func (c AnsiElementColors) Colors() []string {
	colors := make([]string, len(AnsiSlots))
	for i, slot := range AnsiSlots {
		colors[i] = *slot.In(&c)
	}
	return colors
}

// WithDefaults returns c's colors, with those of fallback (e.g. a tint's scheme) for
// the empty ones.
func (c AnsiElementColors) WithDefaults(fallback AnsiElementColors) AnsiElementColors {
	var filled AnsiElementColors
	for _, slot := range AnsiSlots {
		color := *slot.In(&c)
		if color == "" {
			color = *slot.In(&fallback)
		}
		*slot.In(&filled) = color
	}
	return filled
}

// AnsiColors are one connection type's palettes, one for each of its elements:
// "menu" for menus, dialogs and panels, "programbox" for a command's output in a
// dialog, and "cli" for a command run from the shell. None takes anything from
// another. --tint and --ansi-override set them.
type AnsiColors struct {
	AnsiElementColors `toml:"menu"`

	ProgramBox AnsiElementColors `toml:"programbox"`

	// CLI only applies to "local": SSH and web sessions have no command line.
	CLI AnsiElementColors `toml:"cli"`
}

// Element returns the palette of element, "menu", "programbox" or "cli". Any other
// name gets that of the menus.
func (c AnsiColors) Element(element string) AnsiElementColors {
	return *c.ElementPtr(element)
}

// ElementPtr is Element, to change the palette.
func (c *AnsiColors) ElementPtr(element string) *AnsiElementColors {
	switch element {
	case "programbox":
		return &c.ProgramBox
	case "cli":
		return &c.CLI
	default:
		return &c.AnsiElementColors
	}
}
