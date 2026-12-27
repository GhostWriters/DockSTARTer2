package theme

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	semstyle "github.com/GhostWriters/semstyle/lg"
	semtheme "github.com/GhostWriters/semstyle/theme"
	"github.com/pelletier/go-toml/v2"

	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/atomicfile"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
)

// DefaultName is the theme that's used where another can't be.
const DefaultName = "DockSTARTer"

// Ext is the extension of theme files.
const Ext = ".ds2theme"

// ThemeFile is the parsed content of a theme file.
type ThemeFile = semtheme.ThemeFile

// FileStemFromURI returns a theme's name without "user:" or "file:", the folder of
// the latter, and the extension:
//
//	"user:Mine/GreenScreen"             "Mine/GreenScreen"
//	"file:/path/to/GreenScreen.ds2theme" "GreenScreen"
//	"DockSTARTer"                       "DockSTARTer"
func FileStemFromURI(nameOrURI string) string {
	name := strings.TrimPrefix(nameOrURI, "user:")
	if path, ok := strings.CutPrefix(nameOrURI, "file:"); ok {
		name = filepath.Base(path)
	}
	return strings.TrimSuffix(name, Ext)
}

// sourcePath returns the file of a "user:" or "file:" theme, "" for a built-in one.
func sourcePath(nameOrURI string) string {
	if path, ok := strings.CutPrefix(nameOrURI, "file:"); ok {
		return path
	}
	if name, ok := strings.CutPrefix(nameOrURI, "user:"); ok {
		return filepath.Join(paths.GetThemesDir(), strings.TrimSuffix(name, Ext)+Ext)
	}
	return ""
}

// ResolveThemeData returns the content of a theme's file.
func ResolveThemeData(nameOrURI string) ([]byte, error) {
	if path := sourcePath(nameOrURI); path != "" {
		return os.ReadFile(path)
	}
	data, err := assets.GetTheme(nameOrURI)
	if err != nil {
		return nil, errors.New("there's no built-in theme with that name")
	}
	return data, nil
}

// GetThemeFile reads a theme without using it. The error is about a file that can't be
// read or that has something wrong in it.
func GetThemeFile(nameOrURI string) (ThemeFile, error) {
	data, err := ResolveThemeData(nameOrURI)
	if err != nil {
		return ThemeFile{}, err
	}
	tf, _, err := parse(data)
	return tf, err
}

// defaultPalette has the $palette names a theme can use without defining them: a
// light and a dark color for text and what's behind it.
var defaultPalette = map[string]string{
	"primary":   "white",
	"secondary": "black",
}

// parse returns a theme file's content, and its styles with the references in them
// resolved.
func parse(data []byte) (tf ThemeFile, styles map[string]string, err error) {
	if tf, err = semtheme.Parse(data); err != nil {
		var decode *toml.DecodeError
		if errors.As(err, &decode) {
			row, column := decode.Position()
			err = fmt.Errorf("line %d, column %d: %s", row, column, strings.TrimPrefix(decode.Error(), "toml: "))
		}
		return tf, nil, err
	}
	if tf.Palette == nil {
		tf.Palette = make(map[string]string, len(defaultPalette))
	}
	for name, color := range defaultPalette {
		if _, ok := tf.Palette[name]; !ok {
			tf.Palette[name] = color
		}
	}
	styles, err = semtheme.ResolveColors(tf)
	return tf, styles, err
}

// Load makes a theme's styles the ones of all tags with the given prefix, such as
// "Preview_". Without a prefix that's the theme of the Local connection type, which
// the others' own ones are kept beside. It has to be one that works: for one that
// doesn't, the copy of the last theme used takes its place if its file can't be read,
// and otherwise the default theme. The error tells about both.
func Load(nameOrURI, prefix string) error {
	data, err := ResolveThemeData(nameOrURI)
	unreadable := err != nil
	if err == nil {
		err = register(data, prefix)
	}
	if prefix != "" {
		return err
	}
	if err == nil {
		if err := keepCopy(data); err != nil {
			logger.Warn(context.Background(), "Failed to keep a copy of the theme: %v", err)
		}
		return nil
	}
	if unreadable && sourcePath(nameOrURI) != "" {
		if last, copyErr := os.ReadFile(paths.GetActiveThemeFile()); copyErr == nil && register(last, "") == nil {
			return fmt.Errorf("%w (the last theme that was used takes its place)", err)
		}
	}
	data, defaultErr := assets.GetTheme(DefaultName)
	if defaultErr == nil {
		defaultErr = register(data, "")
	}
	return errors.Join(fmt.Errorf("%w (the %s theme takes its place)", err, DefaultName), defaultErr)
}

// keepCopy keeps the content of the Local theme's file, for when that's gone.
func keepCopy(data []byte) error {
	path := paths.GetActiveThemeFile()
	if kept, err := os.ReadFile(path); err == nil && bytes.Equal(kept, data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return atomicfile.Write(path, data, 0600)
}

var (
	registerMu sync.Mutex
	// prefixes are those that a theme is loaded for, as semstyle has them in its
	// tags. They're only used with registerMu held.
	prefixes = map[string]bool{}
)

// register makes the styles in a theme file's content the ones of the tags with the
// given prefix, all at once, so that nothing is ever drawn with only some of them.
func register(data []byte, prefix string) error {
	registerFallbacks()
	_, styles, err := parse(data)
	if err != nil {
		return err
	}
	registerMu.Lock()
	defer registerMu.Unlock()
	keep := func(tag string) bool { return !strings.HasPrefix(tag, tagPrefix(prefix)) }
	if prefix == "" {
		keep = func(tag string) bool {
			for other := range prefixes {
				if strings.HasPrefix(tag, other) {
					return true
				}
			}
			return false
		}
	} else {
		prefixes[tagPrefix(prefix)] = true
	}
	semstyle.ReplaceThemeTags(keep, func(set func(name, value string)) {
		for name, value := range styles {
			set(semtheme.PrefixTag(prefix, name), value)
		}
	})
	StylesChanged()
	return nil
}

// tagPrefix returns what semstyle has the tags of a prefix start with.
func tagPrefix(prefix string) string {
	return strings.ToLower(semtheme.PrefixTag(prefix, ""))
}

// Unload removes the styles that Load made for the tags with the given prefix.
func Unload(prefix string) {
	registerMu.Lock()
	defer registerMu.Unlock()
	delete(prefixes, tagPrefix(prefix))
	semstyle.UnregisterPrefix(semtheme.PrefixTag(prefix, ""))
	StylesChanged()
}

// registerFallbacks registers what a tag looks like that a theme leaves out, from the
// built-in .FALLBACKS.ds2theme. That's the same for all themes, so once is enough. A
// tag with no entry there is meant to stand out, instead of getting the style of a
// command line tag that happens to have the same name.
var registerFallbacks = sync.OnceFunc(func() {
	semstyle.SetAutoConsoleFallback(false)
	var tf ThemeFile
	data, err := assets.GetTheme(".FALLBACKS")
	if err == nil {
		err = toml.Unmarshal(data, &tf)
	}
	if err != nil {
		logger.FatalWithStack(context.Background(), "Failed to read the built-in .FALLBACKS%s: %v", Ext, err)
	}
	for name, fallback := range tf.Styles {
		semstyle.RegisterFallback(name, true, fallback)
	}
})
