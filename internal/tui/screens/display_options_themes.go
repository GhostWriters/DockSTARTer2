package screens

import (
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/theme"
)

// The values of the Theme list's Source filter.
const (
	themesBundled = "bundled"
	themesUser    = "user"
)

// newThemeList creates the theme list with its Find box.
func (s *DisplayOptionsScreen) newThemeList() {
	menu := newList(displayengine.IDThemePanel, "Theme", s.themeChanged)
	menu.SetHelpPageText("Choose the theme that everything is drawn in. While Load Defaults is on (click it, or alt+d), choosing one also stages the options it suggests.")
	menu.SetItemHelpFunc(s.themeHelp)
	menu.SetVariableHeight(true)
	menu.SetNoLeftMargin(true)
	menu.SetChangeMarks(true)
	menu.SetTitleChanged(s.themeChanged)
	menu.SetShowLockGutter(true) // with the mark of a theme that has an error
	s.themeMenu = menu

	f := newFindList(menu, "themes", "theme_find_input", "Show only themes whose name, description, or author"+findWordsHelp+
		"Variant, Hues, and Source, which narrow to dark, light, or tinted themes, to monochrome, semi-monochrome, or multi-color ones, "+
		"and to bundled or user ones, apply either way.", s.themeItems)
	f.filters = []findFilter{
		{label: "Variant", letter: 'a', key: displayengine.Keys.SearchVariant, value: &f.variant,
			help:   "Show all, dark, light, or tinted themes",
			values: []string{"", theme.VariantDark, theme.VariantLight, theme.VariantTinted}},
		{label: "Hues", letter: 'u', key: displayengine.Keys.SearchHues, value: &f.hues,
			help:   "Show all, monochrome, semi-monochrome, or multi-color themes, or themes built on some colors",
			values: []string{"", theme.ColorsMonochrome, theme.ColorsSemiMonochrome, theme.ColorsMultiColor},
			colors: semstyle.BasicColors[:], verb: "built on"},
		{label: "Source", letter: 's', key: displayengine.Keys.SearchSource, value: &f.source,
			help:   "Show all, bundled, or user themes",
			values: []string{"", themesBundled, themesUser}},
	}
	menu.SetTitleControls([]displayengine.TitleControl{
		f.control(),
		{Label: "Load Defaults", Short: "Defaults", Key: 'd', Checked: func() bool { return s.loadDefaults }, Help: "Turn Load Defaults on or off"},
	})
	s.themeFind = f
}

// themeChanged reports whether the shown tab has another theme staged.
func (s *DisplayOptionsScreen) themeChanged() bool { return s.tab().Theme != s.savedTab().Theme }

// themeItems returns the rows of the theme list: the staged and the saved theme if they
// aren't in a folder, then the bundled ones and the user's own that the Find box and the
// filters let through.
func (s *DisplayOptionsScreen) themeItems() []displayengine.MenuItem {
	var current, bundled, user []displayengine.MenuItem
	staged, saved := s.tab().Theme, s.savedTab().Theme
	for _, name := range slices.Compact([]string{saved, staged}) {
		if name != "" && !slices.ContainsFunc(s.themes, func(t theme.ThemeMetadata) bool { return t.ConfigValue == name }) {
			current = append(current, s.unlistedThemeItem(name))
		}
	}

	f := s.themeFind
	matches := commands.WordMatcher(f.words(), f.partial)
	f.found = 0
	for _, t := range s.themes {
		if !matches(t.Name, t.Description, t.Author) || !f.shows(t) {
			continue
		}
		f.found++
		item := s.themeItem(t.ConfigValue)
		item.Tag, item.IsUserDefined, item.IsInvalid = console.Literal(t.Name), t.IsUserTheme, t.IsInvalid
		item.Help = console.Literal(t.Description)
		if t.Author != "" {
			item.Help += " [by " + console.Literal(t.Author) + "]"
		}
		if t.IsUserTheme {
			item.Desc = "{{|ItemListUserDefined|}}" + item.Help
			user = append(user, item)
		} else {
			item.Desc = "{{|ItemList|}}" + item.Help
			bundled = append(bundled, item)
		}
	}
	items := groupedItems([]listGroup{
		{Label: "Current", Items: current},
		{Label: "Bundled", Items: bundled},
		{Label: "User", Items: user},
	})
	if f.found == 0 {
		items = append(items, displayengine.MenuItem{Tag: "No matching themes", IsSeparator: true})
	}
	return items
}

// shows reports whether the filters let t through.
func (f *findList) shows(t theme.ThemeMetadata) bool {
	return (f.variant == "" || t.Variant == f.variant) &&
		(f.hues == "" || t.Hues == f.hues) &&
		(len(f.colors) == 0 || slices.ContainsFunc(f.colors, func(c string) bool { return slices.Contains(t.BaseColors, c) })) &&
		(f.source == "" || t.IsUserTheme == (f.source == themesUser))
}

// themeItem returns the row that stages the theme with the given setting, without what
// it's called.
func (s *DisplayOptionsScreen) themeItem(setting string) displayengine.MenuItem {
	staged, connType := s.tab().Theme, s.editType
	return displayengine.MenuItem{
		IsRadioButton: true, Selectable: true,
		Checked:  setting == staged,
		Changed:  setting != staged && setting == s.savedTab().Theme,
		Metadata: map[string]string{rowKey: setting},
		SpaceAction: displayengine.Do(func() tea.Cmd {
			s.stageTheme(connType, setting, s.loadDefaults)
			s.sync()
			return nil
		}),
	}
}

// unlistedThemeItem returns the row of a theme that's in none of the theme folders: one
// from another file, or one whose file is gone.
func (s *DisplayOptionsScreen) unlistedThemeItem(setting string) displayengine.MenuItem {
	item := s.themeItem(setting)
	item.IsUserDefined = true
	path, external := strings.CutPrefix(setting, "file:")
	name := setting
	if external {
		name = "file:" + theme.FileStemFromURI(setting)
		if _, err := os.Stat(path); err == nil {
			item.Tag, item.Desc = console.Literal(name), "{{|ItemListUserDefined|}}External theme file"
			item.Help = "Theme loaded directly from a file outside the themes folder."
			return item
		}
	}
	item.Tag = "(missing) " + console.Literal(name)
	item.Desc = "{{|ItemListUserDefined|}}Source file not found — using cached version"
	item.Help = "Theme source file is missing. The cached version remains active until you choose another theme."
	return item
}

// stageTheme stages a theme for a connection type, also with the options it suggests if
// withDefaults is set.
func (s *DisplayOptionsScreen) stageTheme(connType, setting string, withDefaults bool) {
	a := s.staged.Ptr(connType)
	if a.Theme == setting {
		return
	}
	a.Theme = setting
	var suggested []string
	if withDefaults {
		if tf, err := theme.GetThemeFile(setting); err == nil {
			defaults, _ := theme.FileDefaults(tf)
			defaults.ApplyTo(a)
			suggested = defaults.Keys
		}
	}
	if connType == s.editType {
		s.suggested = suggested
		s.loadPreview()
	}
}

// loadPreview gives the preview the styles of the staged theme, or in place of one whose
// file is gone those of the copy that's used then.
func (s *DisplayOptionsScreen) loadPreview() {
	setting := s.tab().Theme
	s.previewInvalid, s.previewMissing = false, false
	if theme.Load(setting, s.previewPrefix) == nil {
		return
	}
	theme.Unload(s.previewPrefix)
	if _, err := theme.ResolveThemeData(setting); err == nil {
		s.previewInvalid = true
		return
	}
	s.previewMissing = true
	_ = theme.Load("file:"+paths.GetActiveThemeFile(), s.previewPrefix)
}

// themeHelp returns the details of a theme for its help page.
func (s *DisplayOptionsScreen) themeHelp(item displayengine.MenuItem) (title, text string) {
	tf, err := theme.GetThemeFile(item.Metadata[rowKey])
	if err != nil {
		return "", ""
	}
	var parts []string
	if tf.Metadata.Description != "" {
		parts = append(parts, console.Literal(tf.Metadata.Description))
	}
	var details []string
	if tf.Metadata.Author != "" {
		details = append(details, "By: "+console.Literal(tf.Metadata.Author))
	}
	if variant := s.themeVariantText(tf); variant != "" {
		details = append(details, "Variant: "+variant)
	}
	if colors := themeColorsText(tf); colors != "" {
		details = append(details, "Colors: "+colors)
	}
	if len(details) > 0 {
		parts = append(parts, strings.Join(details, "\n"))
	}
	suggests := []string{"Options this theme suggests:"}
	defaults, _ := theme.FileDefaults(tf)
	defaults.Each(func(name, value string) { suggests = append(suggests, "  "+name+": "+value) })
	if len(suggests) > 1 {
		parts = append(parts, strings.Join(suggests, "\n"))
	}
	return item.Tag, strings.Join(parts, "\n\n")
}

// themeVariantText tells whether a theme is a dark or a light one, if that's known. A
// tinted theme takes that from the staged tint.
func (s *DisplayOptionsScreen) themeVariantText(tf theme.ThemeFile) string {
	variant, detected := theme.Variant(tf)
	var notes []string
	if detected {
		notes = append(notes, "detected")
	}
	if variant == theme.VariantTinted {
		menu := s.tab().AnsiColors.Element("menu")
		tint := "from " + console.Literal(menu.Tint)
		if entry, ok := s.catalogEntry(menu.Tint); ok && entry.Variant != "" {
			tint = "currently " + entry.Variant + ", " + tint
		}
		if !menu.TintEnabled || menu.Tint == "" {
			tint = "no tint set"
		}
		notes = append(notes, tint)
	}
	if variant == "" || len(notes) == 0 {
		return variant
	}
	return variant + " (" + strings.Join(notes, "; ") + ")"
}

// themeColorsText tells what colors a theme is built on, if it says so.
func themeColorsText(tf theme.ThemeFile) string {
	info := tf.ColorInfo()
	colors := strings.Join(info.Colors, ", ")
	switch info.Kind {
	case "":
		return ""
	case theme.ColorsTinted:
		return "from the tint"
	case theme.ColorsSemiMonochrome:
		return colors + " (" + info.Kind + "; also " + strings.Join(info.Extra, ", ") + ")"
	}
	return colors + " (" + info.Kind + ")"
}
