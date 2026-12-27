package theme

import (
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/paths"
)

// ThemeMetadata holds information about a theme.
type ThemeMetadata struct {
	Name        string // as it's shown: "Green Screen", "user:Mine/Green Screen"
	Description string
	Author      string
	Variant     string   // see Variant
	Hues        string   // its colors' kind, see semtheme.ThemeFile.ColorInfo
	BaseColors  []string // its colors as basic colors, see semstyle.BasicColor
	IsUserTheme bool
	IsInvalid   bool   // its file can't be read, or has something wrong in it
	ConfigValue string // the setting that selects it: "GreenScreen", "user:Mine/GreenScreen"
}

// List returns the available themes, the built-in ones first. The error is about what
// couldn't be read of them, which is left out. inUse are the theme settings: a user
// theme whose name starts with "." is only listed if it's one of them.
func List(inUse ...string) ([]ThemeMetadata, error) {
	var metas []ThemeMetadata
	builtIn, err := assets.ListThemes()
	for _, name := range builtIn {
		metas = append(metas, metadata(name, name))
	}
	problems := []error{err}

	// The template (see main) stays out of the list by its name.
	folder := paths.GetThemesDir()
	_ = filepath.WalkDir(folder, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			if file != folder || !errors.Is(err, fs.ErrNotExist) {
				problems = append(problems, err)
			}
			return nil
		}
		hidden := strings.HasPrefix(d.Name(), ".") && file != folder
		if d.IsDir() && hidden {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), Ext) {
			return nil
		}
		name, err := filepath.Rel(folder, file)
		if err != nil {
			return err
		}
		stem := strings.TrimSuffix(filepath.ToSlash(name), Ext)
		if value := "user:" + stem; !hidden || slices.Contains(inUse, value) {
			metas = append(metas, metadata(value, stem))
		}
		return nil
	})
	return metas, errors.Join(problems...)
}

// metadata describes the theme with the given setting and name (see FileStemFromURI).
func metadata(value, stem string) ThemeMetadata {
	tf, err := GetThemeFile(value)
	m := ThemeMetadata{
		Name:        path.Base(stem),
		Description: tf.Metadata.Description,
		Author:      tf.Metadata.Author,
		Hues:        tf.ColorInfo().Kind,
		BaseColors:  baseColorsOf(tf),
		IsUserTheme: strings.HasPrefix(value, "user:"),
		IsInvalid:   err != nil,
		ConfigValue: value,
	}
	m.Variant, _ = Variant(tf)
	if tf.Metadata.Name != "" {
		m.Name = tf.Metadata.Name
	}
	// A user theme can have the name of a built-in one, or of one in another folder.
	if dir := path.Dir(stem); dir != "." {
		m.Name = dir + "/" + m.Name
	}
	if m.IsUserTheme {
		m.Name = "user:" + m.Name
	}
	return m
}

// baseColorsOf returns tf's declared colors as basic colors (see
// semstyle.BasicColor), each once; none for tint slots.
func baseColorsOf(tf ThemeFile) []string {
	var basics []string
	for _, c := range tf.ColorInfo().Colors {
		if basic, ok := semstyle.BasicColor(c); ok && !slices.Contains(basics, basic) {
			basics = append(basics, basic)
		}
	}
	return basics
}
