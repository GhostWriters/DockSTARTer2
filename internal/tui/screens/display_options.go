package screens

import (
	"context"
	"fmt"
	"runtime"
	"sync/atomic"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/tui"
)

// DisplayOptionsScreen is the Appearance Settings page: the themes, tints, color overrides
// and options for the sessions of a connection type, and a preview of how they look.
// Changes are staged until they're applied.
type DisplayOptionsScreen struct {
	sectionPage

	// connType is the session's own connection type, and editType the one whose settings
	// show. unlocked is set if the session may change the others' too, for which one that
	// isn't on the computer's own terminal has to give the sudo password.
	connType, editType string
	unlocked           bool

	staged, saved config.AppearanceConfig
	element       string // whose colors show: "menu", "programbox" or "cli"

	// Set with the checkboxes in the titles. loadDefaults has a theme that's picked stage
	// the options it suggests too.
	showConnections, showElements bool
	loadDefaults                  bool
	suggested                     []string // the options it staged, until the next key or click

	themes      []theme.ThemeMetadata
	catalog     []commands.TintEntry
	downloading bool // more of them

	// The lists, the panes that all but the options are in, and what's around those.
	themeMenu, tintMenu, overrideMenu, optionsMenu *displayengine.MenuModel

	themeFind, tintFind   *findList
	panes                 *displayengine.TabbedPanes
	paneMenus             []*displayengine.MenuModel // the list in each pane
	connTabs, elementTabs *tabFrame
	layoutRow             *appearanceLayoutRow

	// The names of the preview's styles and tints, which no other screen uses.
	previewPrefix, previewTintKey string
	previewTints                  map[string]config.AnsiElementColors // as registered, by key
	schemeTint                    string                              // the tint registered for schemeKey
	previewInvalid                bool                                // the staged theme has an error
	previewMissing                bool                                // the staged theme's file is gone

	previewViewport viewport.Model
	previewScroll   displayengine.Scrollbar
	previewBox      *displayengine.MenuModel
	previewAt       *previewCell   // where on the screen the preview was drawn in this frame
	previewContent  previewContent // as drawn for previewKey
	previewKey      previewKey
	headerPics      headerPictures
}

// previews counts the screens, for the names of their previews' styles.
var previews atomic.Int64

// newDisplayOptionsScreen creates the Appearance Settings page. isRoot is set if there's no
// page to go back to, and noExit for one without an Exit button.
func newDisplayOptionsScreen(isRoot bool, connType string, noExit bool) *DisplayOptionsScreen {
	conf := config.LoadAppConfig().Appearance
	n := previews.Add(1)
	s := &DisplayOptionsScreen{
		sectionPage: sectionPage{about: "Configure the visual appearance of the application, including theme selection, borders, shadows, " +
			"and other display options. The preview shows them; the rest of the screen changes when they're applied."},
		connType: connType, editType: connType, unlocked: connType == "local",
		staged: conf, saved: conf,
		element:         "menu",
		loadDefaults:    true,
		previewPrefix:   fmt.Sprintf("Preview%d_", n),
		previewTintKey:  fmt.Sprintf("preview%d", n),
		previewTints:    map[string]config.AnsiElementColors{},
		previewViewport: viewport.New(),
		previewScroll:   displayengine.Scrollbar{ID: previewID},
	}
	runtime.AddCleanup(s, func(names [2]string) { releasePreview(names[0], names[1]) }, [2]string{s.previewPrefix, s.previewTintKey})

	inUse := make([]string, len(config.ConnTypes))
	for i, ct := range config.ConnTypes {
		inUse[i] = conf.ForConnType(ct).Theme
	}
	var err error
	if s.themes, err = theme.List(inUse...); err != nil {
		logger.Warn(context.Background(), "Not all themes can be read:\n%v", err)
	}
	s.newThemeList()
	s.newTintList()
	s.newOverrideList()
	s.newOptionsList()
	s.newTabs()
	s.loadCatalog()
	s.loadPreview()

	s.previewBox = s.newPreview()
	s.layoutRow = &appearanceLayoutRow{settings: displayengine.NewContentColumn(), preview: s.previewBox, previewHidden: !conf.ForConnType(connType).ShowPreview}
	s.newOuterMenu(isRoot, noExit)
	s.sync()
	selectChecked(s.themeMenu)
	selectChecked(s.tintMenu)
	s.arrange()
	return s
}

// releasePreview frees the names of a screen that's gone.
func releasePreview(prefix, tintKey string) {
	theme.Unload(prefix)
	for _, suffix := range []string{"", "-programbox", "-cli", "-scheme"} {
		semstyle.ReleaseTintKey(tintKey + suffix)
	}
}

// newList returns a list of settings, without its rows. changed reports whether it has
// unapplied changes.
func newList(id, helpPrefix string, changed func() bool) *displayengine.MenuModel {
	menu := newSection(id, "", helpPrefix)
	menu.SetShowLockGutter(false)
	setResetIcon(menu, changed)
	return menu
}

// newOuterMenu creates the page around the settings and the preview.
func (s *DisplayOptionsScreen) newOuterMenu(isRoot, noExit bool) {
	outer := stagedPage{
		id: "appearance_outer", title: "Appearance Settings", isRoot: isRoot, noExit: noExit,
		what: "appearance", resetHelp: "Discard the shown tab's unapplied changes.",
		apply: s.apply, reset: s.resetTab,
		changed:    s.HasUnsavedChanges,
		resettable: func() bool { return *s.tab() != s.savedTab() },
	}.newMenu()
	outer.SetTitleControls([]displayengine.TitleControl{
		{Label: "Connections", Key: 'c', Checked: func() bool { return s.showConnections }, Help: "Show or hide the Local / SSH Server / Web Server tabs"},
		{Label: "Elements", Key: 'm', Checked: func() bool { return s.showElements }, Help: "Show or hide the Menu / ProgramBox / CLI tabs"},
	})
	outer.SetMaximized(true)
	outer.AddContentSection(s.layoutRow)
	s.outerMenu = outer
}

// tab and savedTab return the shown tab's settings, the staged and the saved ones.
func (s *DisplayOptionsScreen) tab() *config.Appearance     { return s.staged.Ptr(s.editType) }
func (s *DisplayOptionsScreen) savedTab() config.Appearance { return s.saved.ForConnType(s.editType) }

// colors and savedColors return those of the shown element on that tab.
func (s *DisplayOptionsScreen) colors() *config.AnsiElementColors {
	return s.tab().AnsiColors.ElementPtr(s.element)
}

func (s *DisplayOptionsScreen) savedColors() config.AnsiElementColors {
	return s.savedTab().AnsiColors.Element(s.element)
}

// staging returns a command that has change make a change to the settings that show now.
func (s *DisplayOptionsScreen) staging(change func(a *config.Appearance)) tea.Cmd {
	connType := s.editType
	return displayengine.Do(func() tea.Cmd {
		change(s.staged.Ptr(connType))
		s.sync()
		return nil
	})
}

// stagingColors is staging for the colors that show now.
func (s *DisplayOptionsScreen) stagingColors(change func(c *config.AnsiElementColors)) tea.Cmd {
	element := s.element
	return s.staging(func(a *config.Appearance) { change(a.AnsiColors.ElementPtr(element)) })
}

// sync has the lists and the preview show the staged settings.
func (s *DisplayOptionsScreen) sync() {
	setRows(s.themeMenu, s.themeItems())
	setRows(s.tintMenu, s.tintItems())
	setRows(s.overrideMenu, s.overrideItems())
	setRows(s.optionsMenu, s.optionItems())
	s.registerTints()
	s.outerMenu.ClearProcessingState()
}

// registerTints registers the staged colors of the shown tab's elements for the preview.
func (s *DisplayOptionsScreen) registerTints() {
	staged := s.tab().AnsiColors
	for _, e := range colorElementsOf(s.editType) {
		key, colors := s.previewTintKey, staged.Element(e.key)
		if e.key != "menu" {
			key += "-" + e.key // see console.ActivateTintForElement
		}
		if registered, ok := s.previewTints[key]; !ok || registered != colors {
			s.previewTints[key] = colors
			tui.RegisterTintKey(context.Background(), key, colors)
		}
	}
}
