package config

import (
	"errors"
	"regexp"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"
	"golang.org/x/text/unicode/norm"
)

// base16File is a base16 or base24 scheme file, in the current format (spec 0.11,
// https://github.com/tinted-theming/home/blob/main/styling.md) or the original one,
// which has the colors at the top level, without a "#", and the name in "scheme".
type base16File struct {
	System      string            `yaml:"system"`
	Name        string            `yaml:"name"`
	Scheme      string            `yaml:"scheme"`
	Slug        string            `yaml:"slug"`
	Author      string            `yaml:"author"`
	Description string            `yaml:"description"`
	Variant     string            `yaml:"variant"`
	Palette     AnsiElementColors `yaml:"palette"`
	Colors      AnsiElementColors `yaml:",inline"`
}

// hexNoHash matches a hex color without its "#".
var hexNoHash = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)

// ParseBase16Scheme returns the colors of a tinted-theming base16 or base24 scheme
// file. A base16 scheme has no bright colors of its own besides black and white, so
// those are the same as the normal ones
// (https://github.com/tinted-theming/base24/blob/main/styling.md#base24-fallbacks).
func ParseBase16Scheme(data []byte) (AnsiElementColors, error) {
	var file base16File
	if err := yaml.Unmarshal(data, &file); err != nil {
		return AnsiElementColors{}, err
	}
	colors := file.Palette
	if colors == (AnsiElementColors{}) {
		colors = file.Colors
	}
	if colors == (AnsiElementColors{}) {
		return AnsiElementColors{}, errors.New("no base16 or base24 colors found")
	}
	for _, slot := range AnsiSlots {
		if color := slot.In(&colors); hexNoHash.MatchString(*color) {
			*color = "#" + *color
		}
	}
	return colors.WithDefaults(AnsiElementColors{
		Base12: colors.Base08, Base13: colors.Base0A, Base14: colors.Base0B,
		Base15: colors.Base0C, Base16: colors.Base0D, Base17: colors.Base0E,
	}), nil
}

// Base16SchemeMeta is what a scheme file says about itself.
type Base16SchemeMeta struct {
	Name        string // free text ("Default Dark"), not always the file's name
	Slug        string // made from the name for a file without one (see Slugify)
	System      string // "base16", also for a file that doesn't say, or "base24"
	Author      string
	Description string
	Variant     string // "dark", "light" or "" if it doesn't say
}

// ParseBase16SchemeMeta returns what a scheme file says about itself. Its system and
// slug make tinty's name for it, "base16-mocha", which "repo:" references also use.
func ParseBase16SchemeMeta(data []byte) (Base16SchemeMeta, error) {
	var file base16File
	if err := yaml.Unmarshal(data, &file); err != nil {
		return Base16SchemeMeta{}, err
	}
	name := firstNonEmpty(file.Name, file.Scheme, file.Slug)
	return Base16SchemeMeta{
		Name:        name,
		Slug:        firstNonEmpty(file.Slug, Slugify(name)),
		System:      firstNonEmpty(file.System, "base16"),
		Author:      file.Author,
		Description: file.Description,
		Variant:     file.Variant,
	}, nil
}

// firstNonEmpty returns the first of texts that isn't empty, "" if all are.
func firstNonEmpty(texts ...string) string {
	for _, text := range texts {
		if text != "" {
			return text
		}
	}
	return ""
}

// Slugify makes a scheme's slug from its name the way tinted-theming does
// (https://github.com/tinted-theming/home/blob/main/builder.md#slugify): without
// accents, in lower case, with "-" for spaces, and nothing else but letters and
// digits. "Default (Dark)" gives "default-dark".
func Slugify(name string) string {
	return strings.Map(func(r rune) rune {
		switch r = unicode.ToLower(r); {
		case r == ' ':
			return '-'
		case r == '-', r >= '0' && r <= '9', r >= 'a' && r <= 'z':
			return r
		}
		return -1
	}, norm.NFD.String(name))
}
