package screens

import (
	"context"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/logger"
)

// colorElement is something that has colors of its own, with its key in
// config.AnsiColors.
type colorElement struct{ key, label string }

// colorElementsOf returns the elements of a connection type's sessions. Only a Local one
// can have a command line.
func colorElementsOf(connType string) []colorElement {
	elements := []colorElement{{"menu", "Menu"}, {"programbox", "ProgramBox"}}
	if connType == "local" {
		elements = append(elements, colorElement{"cli", "CLI"})
	}
	return elements
}

// tintPart and overridePart return what the Tint and what the Overrides list changes of an
// element's colors.
func tintPart(c config.AnsiElementColors) config.AnsiElementColors {
	return config.AnsiElementColors{Tint: c.Tint, TintEnabled: c.TintEnabled}
}

func overridePart(c config.AnsiElementColors) config.AnsiElementColors {
	c.Tint, c.TintEnabled = "", false
	return c
}

// colorsChanged reports whether the given part of the colors of one of the shown tab's
// elements has unapplied changes.
func (s *DisplayOptionsScreen) colorsChanged(part func(config.AnsiElementColors) config.AnsiElementColors) bool {
	staged, saved := s.tab().AnsiColors, s.savedTab().AnsiColors
	return slices.ContainsFunc(colorElementsOf(s.editType), func(e colorElement) bool {
		return part(staged.Element(e.key)) != part(saved.Element(e.key))
	})
}

// newTintList creates the Tint list with its Find box.
func (s *DisplayOptionsScreen) newTintList() {
	menu := newList(displayengine.IDTintPanel, "Tint", func() bool { return tintPart(*s.colors()) != tintPart(s.savedColors()) })
	menu.SetHelpPageText("Choose an ANSI color scheme to tint this element with.")
	menu.SetItemHelpFunc(s.tintHelp)
	menu.SetVariableHeight(true)
	menu.SetNoLeftMargin(true)
	menu.SetChangeMarks(true)
	menu.SetTitleChanged(func() bool { return s.colors().Tint != s.savedColors().Tint })
	s.tintMenu = menu

	f := newFindList(menu, "schemes", "tint_search_input", "Show only schemes whose name, slug, variant, or author"+findWordsHelp+
		"Variant, Base, Hues, and Source, which narrow to light or dark, to base16 or base24, to monochrome or multi-color or some hues, "+
		"and to bundled, user, or repo schemes, apply either way. \"base16\" or \"base24\" among the words shows only that format: "+
		"it's the same search --tint-list and --tint-table use.", s.tintItems)
	f.filters = []findFilter{
		{label: "Variant", letter: 'a', key: displayengine.Keys.SearchVariant, value: &f.variant,
			help:   "Show all, light, or dark schemes",
			values: []string{"", "light", "dark"}},
		{label: "Base", letter: 'b', key: displayengine.Keys.SearchBase, value: &f.base,
			help:   "Show all, base16, or base24 schemes",
			values: []string{"", "base16", "base24"}},
		{label: "Hues", letter: 'u', key: displayengine.Keys.SearchHues, value: &f.hues,
			help:   "Show all, monochrome, or multi-color schemes, or schemes known by some hues",
			values: []string{"", commands.TintKindMonochrome, commands.TintKindMultiColor},
			colors: commands.TintHueNames, verb: "known by"},
		{label: "Source", letter: 's', key: displayengine.Keys.SearchSource, value: &f.source,
			help:   "Show all, bundled, user, or repo schemes",
			values: []string{"", "embedded", "user", "repo"}},
	}
	menu.SetTitleControls([]displayengine.TitleControl{
		f.control(),
		{Label: "Enabled", Key: 'e', Checked: func() bool { return s.colors().TintEnabled },
			Changed: func() bool { return s.colors().TintEnabled != s.savedColors().TintEnabled }, Help: "Turn Enabled on or off"},
	})
	s.tintFind = f
}

// loadCatalog reads the schemes that the Tint list offers. Its columns are as wide as they
// need with all of them, to stay where they are while it's narrowed.
func (s *DisplayOptionsScreen) loadCatalog() {
	var err error
	if s.catalog, err = commands.TintCatalog(context.Background()); err != nil {
		logger.Warn(context.Background(), "Not all color schemes can be read:\n%v", err)
	}
	width := 0
	for _, e := range s.catalog {
		width = max(width, lipgloss.Width(e.Slug))
	}
	s.tintMenu.SetMinTagWidth(width)
}

// catalogEntry returns the scheme that a tint setting selects.
func (s *DisplayOptionsScreen) catalogEntry(ref string) (entry commands.TintEntry, ok bool) {
	i := slices.IndexFunc(s.catalog, func(e commands.TintEntry) bool { return e.Selects(ref) })
	if i < 0 {
		return commands.TintEntry{}, false
	}
	return s.catalog[i], true
}

// tintItems returns the rows of the Tint list: none, the staged and the saved scheme if
// they aren't in the catalog, then the schemes that the Find box and the filters let
// through.
func (s *DisplayOptionsScreen) tintItems() []displayengine.MenuItem {
	f := s.tintFind
	staged, saved := s.colors().Tint, s.savedColors().Tint
	none := s.tintItem("")
	none.Tag, none.Desc, none.Help = "None", "{{|ItemList|}}No tint", "Use the terminal's own colors for this element."

	var current []displayengine.MenuItem
	for _, ref := range slices.Compact([]string{saved, staged}) {
		if _, ok := s.catalogEntry(ref); !ok && ref != "" {
			current = append(current, s.unlistedTintItem(ref))
		}
	}

	matches, err := commands.TintSearch{Query: f.words(), Partial: f.partial, Variant: f.variant, System: f.base}.Matcher()
	schemes := map[string][]displayengine.MenuItem{}
	f.found = 0
	for _, e := range s.catalog {
		if err != nil || !matches(e) || (f.source != "" && e.Source != f.source) || (f.hues != "" && e.Kind != f.hues) ||
			(len(f.colors) > 0 && !slices.ContainsFunc(f.colors, func(hue string) bool { return slices.Contains(e.Hues, hue) })) {
			continue
		}
		f.found++
		schemes[e.Source] = append(schemes[e.Source], s.schemeItems(e)...)
	}
	onlySource := f.words() == "" && f.variant == "" && f.base == "" && f.hues == "" && len(f.colors) == 0
	download := onlySource && (f.source == "" || f.source == "repo") && !commands.TintRepoCloned()
	if download {
		schemes["repo"] = []displayengine.MenuItem{s.downloadItem()}
	}

	items := []displayengine.MenuItem{none}
	switch {
	case err != nil:
		items = append(items, displayengine.MenuItem{Tag: "Search: " + console.Literal(err.Error()), IsSeparator: true})
	case f.found == 0 && !download:
		items = append(items, displayengine.MenuItem{Tag: "No matching schemes", IsSeparator: true})
	}
	return append(items, groupedItems([]listGroup{
		{Label: "Current", Items: current},
		{Label: "Bundled", Items: schemes["embedded"]},
		{Label: "User", Items: schemes["user"]},
		{Label: "Repo (tinted-theming)", Items: schemes["repo"]},
	})...)
}

// tintItem returns the row that stages the given tint for the shown element, without what
// it's called.
func (s *DisplayOptionsScreen) tintItem(ref string) displayengine.MenuItem {
	staged := s.colors().Tint
	return displayengine.MenuItem{
		IsRadioButton: true, Selectable: true,
		Checked:  ref == staged,
		Changed:  ref != staged && ref == s.savedColors().Tint,
		Metadata: map[string]string{rowKey: ref},
		SpaceAction: s.stagingColors(func(c *config.AnsiElementColors) {
			c.Tint = ref
			c.TintEnabled = c.TintEnabled || ref != ""
		}),
	}
}

// unlistedTintItem returns the row of a tint that isn't in the catalog.
func (s *DisplayOptionsScreen) unlistedTintItem(ref string) displayengine.MenuItem {
	item := s.tintItem(ref)
	item.IsUserDefined = true
	item.Tag = console.Literal(ref)
	item.Desc = "{{|ItemListUserDefined|}}Not one of the schemes below"
	item.Help = "The configured tint isn't one of the listed schemes."
	if path, external := strings.CutPrefix(ref, "file:"); external {
		if _, err := os.Stat(path); err == nil {
			item.Desc = "{{|ItemListUserDefined|}}External scheme file"
			item.Help = "Scheme loaded directly from a file outside the tints folder."
		}
	}
	return item
}

// schemeItems returns the rows of a scheme in the catalog. Without a Base filter it's one
// for whichever file the scheme has, base24 before base16. Of the saved one there's a row
// for each, so it's clear which it uses, and picking it again doesn't switch.
func (s *DisplayOptionsScreen) schemeItems(e commands.TintEntry) []displayengine.MenuItem {
	base := s.tintFind.base
	staged, saved := s.colors().Tint, s.savedColors().Tint
	systems := []string{base}
	each := base == "" && e.HasBase16 && e.HasBase24 && e.Selects(saved)
	if each {
		systems = []string{"base24", "base16"}
	}
	user := e.Source == "user"
	tag := "ItemList"
	if user {
		tag = "ItemListUserDefined"
	}
	name := e.Name
	if name == "" {
		name = e.Slug
	}
	name = console.Literal(name)

	items := make([]displayengine.MenuItem, len(systems))
	for i, system := range systems {
		item := s.tintItem(e.RefFor(system))
		item.Tag, item.IsUserDefined = console.Literal(e.Slug), user
		item.Checked = item.Checked || (base == "" && !each && e.Selects(staged))
		more := ""
		if each {
			more = " (" + system + ")"
		}
		if author := authorName(e.Author); author != "" {
			more += " [by " + console.Literal(author) + "]"
		}
		item.Help = name + more
		item.Desc = "{{|" + tag + "|}}" + name + more
		if url := e.SourceURLFor(system); url != "" {
			item.Desc = "{{|" + tag + "::::" + url + "|}}" + name + "{{[-]}}{{|" + tag + "|}}" + more
		}
		items[i] = item
	}
	return items
}

// authorName returns the name of a scheme's author without the "(url)" or "<email>" that
// often follows it.
func authorName(author string) string {
	if i := strings.IndexAny(author, "(<"); i >= 0 {
		author = author[:i]
	}
	return strings.TrimSpace(author)
}

// downloadItem returns the row that downloads the tinted-theming schemes.
func (s *DisplayOptionsScreen) downloadItem() displayengine.MenuItem {
	desc := "Adds several hundred schemes from github.com/tinted-theming/schemes"
	if s.downloading {
		desc = "Downloading..."
	}
	return displayengine.MenuItem{
		Tag: "Download schemes", Desc: "{{|ItemList|}}" + desc, Help: "Download the tinted-theming scheme collection (Enter).",
		Selectable: true,
		Action: displayengine.Do(func() tea.Cmd {
			if s.downloading {
				return nil
			}
			s.downloading = true
			s.sync()
			return s.downloadSchemes
		}),
	}
}

// downloadSchemes downloads the tinted-theming schemes, and adds them to the Tint list.
func (s *DisplayOptionsScreen) downloadSchemes() tea.Msg {
	err := commands.DownloadTintRepo(context.Background())
	return displayengine.DoMsg(func() tea.Cmd {
		s.downloading = false
		if err == nil {
			s.loadCatalog()
		}
		s.sync()
		if err != nil {
			return showError("Download Failed", console.Literal(err.Error()))
		}
		return nil
	})
}

// tintHelp returns the details of a scheme for its help page.
func (s *DisplayOptionsScreen) tintHelp(item displayengine.MenuItem) (title, text string) {
	ref := item.Metadata[rowKey]
	if ref == "" {
		return "", ""
	}
	e, ok := s.catalogEntry(ref)
	if !ok {
		return item.Tag, item.Help + "\n\nReference: " + console.Literal(ref)
	}
	var details []string
	add := func(name, value string) {
		if value != "" {
			details = append(details, name+": "+value)
		}
	}
	add("Variant", e.Variant)
	var formats []string
	if e.HasBase16 {
		formats = append(formats, "base16")
	}
	if e.HasBase24 {
		formats = append(formats, "base24")
	}
	add("Formats", strings.Join(formats, ", "))
	hues := strings.Join(e.Hues, ", ")
	if e.Kind == commands.TintKindMonochrome && hues != "" {
		hues += " (monochrome)"
	}
	add("Hues", hues)
	add("By", console.Literal(e.Author))
	add("Source", map[string]string{
		"embedded": "Bundled with DS2",
		"user":     "User tint folder",
		"repo":     "tinted-theming schemes collection",
	}[e.Source])
	add("Reference", console.Literal(ref))
	text = strings.Join(details, "\n")
	if e.Name != "" {
		text = console.Literal(e.Name) + "\n\n" + text
	}
	return item.Tag, text
}
