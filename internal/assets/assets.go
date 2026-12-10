package assets

import (
	"embed"
	"strings"
)

// "all:" applies to both patterns here -- without it, go:embed silently
// excludes dot-prefixed files (e.g. themes/.TEMPLATE.ds2theme) from the
// build.
//
//go:embed all:defaults all:themes all:tint_themes images
var embeddedFS embed.FS

// GetImage returns an embedded image file from the images folder, such as
// "ds2-wordmark.png" (copied from the Docs repo's docs/assets).
func GetImage(name string) ([]byte, error) {
	return embeddedFS.ReadFile("images/" + name)
}

// GetDefaultConfig returns the content of the default dockstarter2.toml file.
func GetDefaultConfig() ([]byte, error) {
	return embeddedFS.ReadFile("defaults/dockstarter2.toml")
}

// GetTerminals returns the content of the embedded terminals.toml: terminals
// identified by their XTVERSION or DA1 reply.
func GetTerminals() ([]byte, error) {
	return embeddedFS.ReadFile("defaults/terminals.toml")
}

// GetTheme reads a theme from the embedded filesystem.
func GetTheme(name string) ([]byte, error) {
	// embed.FS always uses forward slashes regardless of OS.
	return embeddedFS.ReadFile("themes/" + name + ".ds2theme")
}

// GetTintTheme reads a bundled base16 scheme YAML file from the embedded
// tint_themes folder by name (no ".yaml" suffix), or an error if name isn't
// one of ListTintThemes. Resolved by --tint's "embedded:<name>" reference --
// if tinted-theming ever publishes an equivalent scheme upstream, removing
// the file here just makes that reference 404 for the name, with a bare
// (or "repo:") reference picking it up from the real repo instead.
func GetTintTheme(name string) ([]byte, error) {
	return embeddedFS.ReadFile("tint_themes/" + name + ".yaml")
}

// GetTintHues reads the embedded tint_themes/.HUES.toml: hue tags for
// well-known schemes (see the file's own comments).
func GetTintHues() ([]byte, error) {
	return embeddedFS.ReadFile("tint_themes/.HUES.toml")
}

// ListTintThemes returns all scheme names bundled in the embedded
// tint_themes folder.
func ListTintThemes() ([]string, error) {
	entries, err := embeddedFS.ReadDir("tint_themes")
	if err != nil {
		return nil, err
	}
	var schemes []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".yaml") {
			schemes = append(schemes, strings.TrimSuffix(e.Name(), ".yaml"))
		}
	}
	return schemes, nil
}

// ListThemes returns all themes found in the embedded filesystem. Dot-prefixed
// files (e.g. .TEMPLATE.ds2theme, a starter reference copied into the user
// themes folder at startup -- see main.go) are excluded: they're not meant
// to be selectable themes.
func ListThemes() ([]string, error) {
	entries, err := embeddedFS.ReadDir("themes")
	if err != nil {
		return nil, err
	}
	var themes []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".ds2theme") && !strings.HasPrefix(e.Name(), ".") {
			themes = append(themes, strings.TrimSuffix(e.Name(), ".ds2theme"))
		}
	}
	return themes, nil
}
