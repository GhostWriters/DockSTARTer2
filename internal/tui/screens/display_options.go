package screens

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/tui/components/sinput"
)

// DisplayOptionsScreen allows the user to configure UI settings and themes together.
type DisplayOptionsScreen struct {
	themeMenu       *displayengine.MenuModel
	optionsMenu     *displayengine.MenuModel    // the shown connection type's options
	tintMenu        *displayengine.MenuModel    // Tint pane scheme list
	tintSearchMenu  *displayengine.MenuModel    // Tint pane scheme Find box
	tintFilterList  *displayengine.HeaderedList // Tint list with the Find box below its rows
	themeFindMenu   *displayengine.MenuModel    // Theme pane Find box
	themeFindInput  *sinput.Model
	themeFindList   *displayengine.HeaderedList // Theme list with the Find box below its rows
	tintSearchInput *sinput.Model
	elementStrip    *displayengine.TabStrip  // Menu/ProgramBox/CLI tabs (with Elements)
	elementFrame    *tabFrame                // the element tabs' frame around the panes
	overrideMenu    *displayengine.MenuModel // Overrides pane color slot list
	panes           *displayengine.TabbedPanes
	isRoot          bool // true when launched directly via -M appearance; hides Back button
	noExit          bool // opened from the status bar icon's Options; no Exit button

	config       config.AppConfig
	themes       []theme.ThemeMetadata
	currentTheme string
	previewTheme string // Theme currently being highlighted in the list

	width  int
	height int

	outerMenu *displayengine.MenuModel // outer "Appearance Settings" dialog with sections + buttons
	layoutRow *appearanceLayoutRow     // pairs the settings column with the preview section

	// previewViewport/previewScroll hold the preview panel's scroll position
	// across renders. buildPreviewSection rebuilds the mockup's rendered
	// content fresh every render (to stay live), but reuses these persistent
	// fields so scrolling isn't reset to the top each time -- SetContent
	// preserves viewport.Model's YOffset (only clamping it if it's now past
	// the new content's end), so this works as long as the same instances
	// are threaded through instead of constructing fresh ones per render.
	previewViewport viewport.Model
	previewScroll   displayengine.Scrollbar

	focused bool // tracks global screen focus (header/log panel interaction)

	baseConfig     config.AppConfig                // Original exact config before previewing
	themeDefaults  map[string]*theme.ThemeDefaults // Cache parsed defaults
	themeFileCache map[string]theme.ThemeFile      // Cache GetThemeFile results for help text

	// loadThemeDefaults controls whether focusing a theme in the list stages
	// that theme's own [defaults] table on top of the current options. This is
	// a screen-local preference, not part of config.AppConfig -- it only
	// affects behavior while this screen is open, not anything persisted.
	loadThemeDefaults bool

	// themeChangedFields holds the config.Appearance struct field names whose
	// value the most recent applyPreview call set via the theme's own
	// [defaults] table. Drives the transient theme-set markers shown around
	// the corresponding Options row until the next interaction.
	themeChangedFields map[string]bool

	// connType is the session's own connection type; editType is the one
	// whose tab is shown. unlocked reports whether this session may edit
	// other connection types' tabs: always for Local, and for a remote
	// session once it passes the sudo gate (asked when Connections is turned
	// on), until the screen closes.
	connType string
	editType string
	unlocked bool

	tabs  *displayengine.TabStrip
	frame *tabFrame

	// showConnections shows the connection-type tabs, otherwise only the
	// session's own settings; showElements the Menu/ProgramBox/CLI tabs on
	// the Tint and Overrides lists, otherwise only Menu's. Both start off
	// each visit; the title bar checkboxes (Alt+C, Alt+M) turn them on.
	showConnections bool
	showElements    bool

	// tintElement is the tint element ("menu", "programbox", "cli") the Tint
	// pane shows; tintCatalog the schemes it offers.
	tintElement string
	tintQuery   string // scheme Find text
	// tintFilterShown expands the Find box; its text and Word apply only
	// while expanded, Variant and Base always.
	tintFilterShown bool
	// themeFindShown expands the Theme list's Find box, whose text and
	// Word (themePartial off) apply only while expanded.
	themeFindShown bool
	themeQuery     string
	themePartial   bool
	// themeVariant and themeHues narrow the Theme list to one variant and
	// one kind of colors ("" for all), and themeHueColors to themes built on
	// any of those basic colors, whether or not Find shows.
	themeVariant   string
	themeHues      string
	themeHueColors []string
	// themeSource narrows the Theme list to bundled or user themes ("" for
	// both), whether or not Find shows.
	themeSource string
	// themeFound and tintFound count the themes and schemes the Theme and
	// Tint lists show (see foundStatus).
	themeFound, tintFound int
	// tintPartial matches the search's terms anywhere in a word rather
	// than as whole words; tintVariant and tintSystem narrow it to light
	// or dark and to base16 or base24 schemes ("" for all).
	tintPartial bool
	tintVariant string
	tintSystem  string
	// tintSource narrows the scheme list to one source ("embedded", "user",
	// or "repo"; "" for all), tintHues to one kind of colors, and
	// tintHueColors to schemes known by any of those hues, whether or not
	// Find shows.
	tintSource      string
	tintHues        string
	tintHueColors   []string
	tintCatalog     []commands.TintEntry
	tintDownloading bool

	// previewTintKey is the tint key the preview renders under, holding the
	// shown tab's staged Menu tint -- private to this screen, so the rest of
	// the screen keeps the live tint until Apply. The ProgramBox and CLI
	// tints go under keys derived from it (see previewElementKey);
	// previewTints holds each element's last registered tint.
	previewTintKey string
	previewTints   map[string]config.AnsiElementColors

	// The status bar's pictures (see UseHeaderPictures), drawn over the
	// preview's bar; previewAt is where the preview's content was last
	// placed on screen, nil when it wasn't.
	headerPics headerPictures
	previewAt  *[2]int
	previewBox *displayengine.MenuModel

	// schemeColors caches each tint ref's own colors for the Overrides
	// pane's rows; a ref that failed to load maps to nil.
	schemeColors map[string]*config.AnsiElementColors

	// schemeTintRef is the tint ref last registered under schemeTintKey.
	schemeTintRef string

	// previewCache is computePreviewContent's last result, for the inputs
	// previewCacheKey names.
	previewCache    previewContent
	previewCacheKey string
}

// toggleLoadThemeDefaultsMsg flips loadThemeDefaults. Handled directly rather
// than via updateDisplayOptionMsg since it's not a config.AppConfig field.
type toggleLoadThemeDefaultsMsg struct{}

// updateDisplayOptionMsg is sent when an option is changed in the menu
type updateDisplayOptionMsg struct {
	update func(*config.AppConfig)
}

// tabUnlockedMsg reports that the sudo gate passed for connType's tab;
// focusFrame is switchTab's.
type tabUnlockedMsg struct {
	connType   string
	focusFrame bool
}

// connectionsUnlockedMsg reports that the sudo gate passed for showing the
// connection-type tabs.
type connectionsUnlockedMsg struct{}

// displayOptionsBackMsg asks to leave the screen (see confirmBack);
// displayOptionsLeaveMsg leaves it.
type (
	displayOptionsBackMsg  struct{}
	displayOptionsLeaveMsg struct{}
)

// NewDisplayOptionsScreen creates a new consolidated display options screen.
// isRoot suppresses the Back button when this screen is the entry point.
func NewDisplayOptionsScreen(isRoot bool, connType string) *DisplayOptionsScreen {
	return newDisplayOptionsScreen(isRoot, connType, false)
}

// newDisplayOptionsScreen is NewDisplayOptionsScreen; noExit leaves out the
// Exit button, for the screen opened from the status bar icon's Options.
func newDisplayOptionsScreen(isRoot bool, connType string, noExit bool) *DisplayOptionsScreen {
	cfg := config.LoadAppConfig()
	current := cfg.Appearance.ForConnType(connType).Theme // ConfigValue e.g. "DockSTARTer" or "user:MyTheme"
	themes, _ := theme.List(current)

	s := &DisplayOptionsScreen{
		isRoot:            isRoot,
		noExit:            noExit,
		connType:          connType,
		editType:          connType,
		unlocked:          connType == "local",
		config:            cfg,
		baseConfig:        cfg,
		themes:            themes,
		currentTheme:      current,
		previewTheme:      current,
		themeDefaults:     make(map[string]*theme.ThemeDefaults),
		themeFileCache:    make(map[string]theme.ThemeFile),
		loadThemeDefaults: true,
		tintElement:       "menu",
		previewViewport:   viewport.New(),
		// Must match mockupMenu's own ID in buildPreviewSection exactly --
		// MatchesID checks msgID.Contains(m.ID()), so the scrollbar's hit
		// region IDs ("<ID>.sb.*") need mockupMenu's ID as a substring or its
		// clicks/hovers never resolve to the preview section at all.
		previewScroll: displayengine.Scrollbar{ID: "appearance_preview_mockup"},
	}
	labels := make([]string, len(config.ConnTypes))
	for i, ct := range config.ConnTypes {
		labels[i] = config.ConnTypeLabel(ct)
		if ct == connType {
			labels[i] += " (Current)"
		}
	}
	s.tabs = &displayengine.TabStrip{ID: "appearance_conntype", Labels: labels, Active: connTypeIndex(connType)}
	s.tabs.Changed = func(i int) bool { return s.tabChanged(config.ConnTypes[i]) }
	s.frame = &tabFrame{strip: s.tabs, focused: s.frameFocused}
	// Without this, bubbles/viewport only renders as many rows as the
	// content actually has -- any content shorter than the assigned height
	// (even by one line, e.g. from an off-by-one in the backdrop's own
	// fill-to-height math) leaves an unstyled gap at the bottom instead of
	// the viewport padding it out itself.
	s.previewViewport.FillHeight = true
	s.themeDefaults[current], _ = theme.Load(current, "Preview")
	s.loadTintCatalog()
	s.previewTintKey = fmt.Sprintf("ds2-preview-tint-%p", s)
	// Each screen has its own preview keys; once it's gone nothing renders
	// with them, so free their tint placeholder IDs for other keys.
	runtime.AddCleanup(s, releasePreviewTintKeys, s.previewTintKey)

	s.initMenus()
	s.focused = true // Default to focused initially
	return s
}

func (s *DisplayOptionsScreen) initMenus() {
	selected := s.config.Appearance.ForConnType(s.editType).Theme

	// 1. Theme Selection Menu, grouped by source (see themeListItems).
	themeItems := s.themeListItems(selected)

	themeMenu := displayengine.NewMenuModel(displayengine.IDThemePanel, config.ConnTypeLabel(s.editType)+" Theme", "", themeItems)
	s.themeMenu = themeMenu
	s.themeMenu.SetHelpItemPrefix("Theme")
	s.themeMenu.SetItemHelpFunc(s.buildThemeItemHelp)
	s.themeMenu.SetHelpPageText("Configure the visual appearance of the application, including theme selection, borders, shadows, and other display options. With Load Defaults checked (click it, or alt+d), moving to a theme also stages its own suggested options.")
	s.themeMenu.SetSubMenuMode(true)
	s.themeMenu.SetVariableHeight(true)
	s.themeMenu.SetIsDialog(false) // Part of a screen, not a modal
	s.themeMenu.SetButtons([]displayengine.ButtonDef{})
	s.themeMenu.SetMaximized(true)      // Fill available width
	s.themeMenu.SetShowLockGutter(true) // the invalid theme marker
	s.themeMenu.SetNoLeftMargin(true)
	s.markSavedTheme()

	// Find, and Load Defaults: whether focusing a theme stages its
	// suggested options.
	s.themeMenu.SetTitleControls([]displayengine.TitleControl{
		{Label: "Find", Key: 'f', Checked: func() bool { return s.themeFindShown }, Help: "Show or hide the theme search box"},
		{Label: "Load Defaults", Short: "Defaults", Key: 'd', Checked: func() bool { return s.loadThemeDefaults }, Help: "Turn Load Defaults on or off"},
	})
	s.themeMenu.SetFooterBar(&displayengine.FooterBar{
		Status: func() (string, string) { return foundStatus(s.themeFound) },
		Controls: func() []displayengine.TitleControl {
			return []displayengine.TitleControl{
				{Label: "Variant", Key: 'a', Value: func() string { return searchOptionLabel(s.themeVariant) }, Help: "Show all, dark, light, or tinted themes"},
				{Label: "Hues", Key: 'u', Value: func() string { return huesLabel(s.themeHues, s.themeHueColors) }, Help: "Show all, monochrome, semi-monochrome, or multi-color themes, or themes built on some colors"},
				{Label: "Source", Key: 's', Value: func() string { return searchOptionLabel(s.themeSource) }, Help: "Show all, bundled, or user themes"},
			}
		},
	})
	s.themeFindMenu, s.themeFindInput = newFindBox(themeFindID, s.themeQuery,
		"Show only themes whose name, description, or author contains every word typed, comma-separated. Word matches whole words only; turn it off to match part of a word. Turning Find off (alt+f, or its checkbox in the list's title) stops matching the typed words; Variant, Hues, and Source, which narrow to dark, light, or tinted themes, to monochrome, semi-monochrome, or multi-color ones, and to bundled or user ones, apply either way.",
		&s.themePartial, s.applyThemeFind)

	// 3. Options Menu
	// Grouped: visual toggles, then brackets, then title alignment, then performance.
	optionItems := []displayengine.MenuItem{
		// -- Visual toggles --
		{
			Tag:         "Borders",
			Desc:        "Show borders on all dialogs",
			Help:        "Toggle border visibility (Space to toggle)",
			IsCheckbox:  true,
			Checked:     s.config.Appearance.Ptr(s.editType).Borders,
			Selectable:  true,
			SpaceAction: s.toggleBorders(),
		},
		{
			Tag:         "Large Buttons",
			Desc:        "Show large (bordered) buttons",
			Help:        "Toggle large (bordered) vs flat button style (Space to toggle)",
			IsCheckbox:  true,
			Checked:     s.config.Appearance.Ptr(s.editType).LargeButtons,
			Selectable:  true,
			SpaceAction: s.toggleLargeButtons(),
		},
		{
			Tag:         "Large Title Bars",
			Desc:        "Show title in a separate row above content",
			Help:        "Toggle large title bar style (Space to toggle)",
			IsCheckbox:  true,
			Checked:     s.config.Appearance.Ptr(s.editType).LargeTitleBars,
			Selectable:  true,
			SpaceAction: s.toggleLargeTitleBars(),
		},
		{
			Tag:         "Line Characters",
			Desc:        "Use unicode line drawing characters",
			Help:        "Use Unicode characters for borders, arrows and key hints, instead of plain ASCII (Space to toggle)",
			IsCheckbox:  true,
			Checked:     s.config.Appearance.Ptr(s.editType).LineCharacters,
			Selectable:  true,
			SpaceAction: s.toggleLineChars(),
		},
		{
			Tag:       "Logo",
			Desc:      s.dropdownDesc(logoDesc(s.config.Appearance.Ptr(s.editType).Logo)),
			Help:      "How the status bar shows the application name; the logo needs a terminal that shows images (Space for list)",
			SpaceOnly: true,
			Action:    s.showLogoDropdown(),
		},
		{
			Tag:       "Status Bar Size",
			Desc:      s.dropdownDesc(statusBarSizeDesc(s.config.Appearance.Ptr(s.editType).StatusBarSize)),
			Help:      "The status bar's fewest rows; a narrow terminal adds more (Space for list)",
			SpaceOnly: true,
			Action:    s.showStatusBarSizeDropdown(),
		},
		{
			Tag:         "Shadows",
			Desc:        "Enable drop shadows",
			Help:        "Toggle drop shadow effect (Space to toggle)",
			IsCheckbox:  true,
			Checked:     s.config.Appearance.Ptr(s.editType).Shadow,
			Selectable:  true,
			SpaceAction: s.toggleShadow(),
		},
		{
			Tag:       "Shadow Level",
			Desc:      s.dropdownDesc(s.shadowLevelToDesc(s.config.Appearance.Ptr(s.editType).ShadowLevel)),
			Help:      "Adjust the density of the shadow (Space for list)",
			SpaceOnly: true,
			Action:    s.showShadowDropdown(),
		},
		{
			Tag:       "Border Color",
			Desc:      s.dropdownDesc(s.borderColorToDesc(s.config.Appearance.Ptr(s.editType).BorderColor)),
			Help:      "Choose theme colors for borders (Space for list)",
			SpaceOnly: true,
			Action:    s.showBorderColorDropdown(),
		},
		{
			Tag:         "Scrollbars",
			Desc:        "Show scrollbar in lists",
			Help:        "Toggle scrollbar in scrollable lists (Space to toggle)",
			IsCheckbox:  true,
			Checked:     s.config.Appearance.Ptr(s.editType).Scrollbar,
			Selectable:  true,
			SpaceAction: s.toggleScrollbar(),
		},
		{
			Tag:         "Spinners",
			Desc:        "Show loading spinner animations",
			Help:        "Toggle spinner animations during loading (Space to toggle)",
			IsCheckbox:  true,
			Checked:     s.config.Appearance.Ptr(s.editType).Spinner,
			Selectable:  true,
			SpaceAction: s.toggleSpinner(),
		},
		{
			Tag:         "Show Preview",
			Desc:        "Show the preview panel by default (some prefer a less busy screen)",
			Help:        "Default visibility of this preview panel (Space to toggle)",
			IsCheckbox:  true,
			Checked:     s.config.Appearance.Ptr(s.editType).ShowPreview,
			Selectable:  true,
			SpaceAction: s.toggleShowPreview(),
		},
		{
			Tag:       "Theme/Tint Layout",
			Desc:      s.dropdownDesc(tabLayoutDesc(s.config.Appearance.Ptr(s.editType).PaneLayout)),
			Help:      "Default layout of the Theme and Tint panes; alt+w switches it while here (Space for list)",
			SpaceOnly: true,
			Action: s.showTabLayoutDropdown("pane_layout", "Theme/Tint Layout",
				func() string { return s.config.Appearance.Ptr(s.editType).PaneLayout },
				func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).PaneLayout = v }),
		},
		{
			Tag:         "Menu Brackets",
			Desc:        "Wrap the focused menu item in [brackets]",
			Help:        "Bracket the focused row's tag (Space to toggle)",
			IsCheckbox:  true,
			Checked:     s.config.Appearance.Ptr(s.editType).MenuBrackets,
			Selectable:  true,
			SpaceAction: s.toggleMenuBrackets(),
		},
		{
			Tag:         "Line Number Brackets",
			Desc:        "Wrap the focused line number in [brackets]",
			Help:        "Bracket the focused line's number in the env editor (Space to toggle)",
			IsCheckbox:  true,
			Checked:     s.config.Appearance.Ptr(s.editType).LineNumberBrackets,
			Selectable:  true,
			SpaceAction: s.toggleLineNumberBrackets(),
		},
		{
			Tag:       "Tab Layout",
			Desc:      s.dropdownDesc(tabLayoutDesc(s.config.Appearance.Ptr(s.editType).TabLayout)),
			Help:      "Default view when the vars editor has 2 tabs open (Space for list)",
			SpaceOnly: true,
			Action: s.showTabLayoutDropdown("tab_layout", "Tab Layout",
				func() string { return s.config.Appearance.Ptr(s.editType).TabLayout },
				func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).TabLayout = v }),
		},

		// -- Brackets --
		{
			Tag:       "Checkbox Brackets",
			Desc:      s.dropdownDesc(bracketModeDesc(s.config.Appearance.Ptr(s.editType).CheckboxBrackets)),
			Help:      "When checkbox brackets are shown in lists (Space for list)",
			SpaceOnly: true,
			Action: s.showBracketModeDropdown("checkbox_brackets", "Checkbox Brackets",
				func() string { return s.config.Appearance.Ptr(s.editType).CheckboxBrackets },
				func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).CheckboxBrackets = v }),
		},
		{
			Tag:       "Radio Brackets",
			Desc:      s.dropdownDesc(bracketModeDesc(s.config.Appearance.Ptr(s.editType).RadioBrackets)),
			Help:      "When radio button brackets are shown in lists (Space for list)",
			SpaceOnly: true,
			Action: s.showBracketModeDropdown("radio_brackets", "Radio Brackets",
				func() string { return s.config.Appearance.Ptr(s.editType).RadioBrackets },
				func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).RadioBrackets = v }),
		},

		// -- Title alignment --
		{
			Tag:       "Dialog Title",
			Desc:      s.dropdownDesc(titleAlignDesc(s.config.Appearance.Ptr(s.editType).DialogTitleAlign)),
			Help:      "Alignment of titles in dialog borders (Space for list)",
			SpaceOnly: true,
			Action: s.showTitleAlignDropdown("dialog_title_align", "Dialog Title Align",
				func() string { return s.config.Appearance.Ptr(s.editType).DialogTitleAlign },
				func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).DialogTitleAlign = v }),
		},
		{
			Tag:       "Submenu Title",
			Desc:      s.dropdownDesc(titleAlignDesc(s.config.Appearance.Ptr(s.editType).SubmenuTitleAlign)),
			Help:      "Alignment of subtitle rows inside menus (Space for list)",
			SpaceOnly: true,
			Action: s.showTitleAlignDropdown("submenu_title_align", "Submenu Title Align",
				func() string { return s.config.Appearance.Ptr(s.editType).SubmenuTitleAlign },
				func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).SubmenuTitleAlign = v }),
		},
		{
			Tag:       "Panel Title",
			Desc:      s.dropdownDesc(titleAlignDesc(s.config.Appearance.Ptr(s.editType).PanelTitleAlign)),
			Help:      "Alignment of the panel strip label (Space for list)",
			SpaceOnly: true,
			Action: s.showTitleAlignDropdown("panel_title_align", "Panel Title Align",
				func() string { return s.config.Appearance.Ptr(s.editType).PanelTitleAlign },
				func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).PanelTitleAlign = v }),
		},

		// -- Panel, links, and timing --
		{
			Tag:       "Panel Mode",
			Desc:      s.dropdownDesc(s.panelModeToDesc(s.config.Appearance.Ptr(s.editType).Panel)),
			Help:      "Choose the panel shown below the menus (Space for list)",
			SpaceOnly: true,
			Action:    s.showPanelDropdown(),
		},
		{
			Tag:       "Hyperlinks",
			Desc:      s.dropdownDesc(hyperlinksDesc(s.config.Appearance.Ptr(s.editType).Hyperlinks)),
			Help:      "OSC8 hyperlink rendering for DS2's own console/path/link tags (Space for list)",
			SpaceOnly: true,
			Action: s.showMarkdownHyperlinksDropdown("hyperlinks", "Hyperlinks",
				func() string { return s.config.Appearance.Ptr(s.editType).Hyperlinks },
				func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).Hyperlinks = v }),
		},
		{
			Tag:       "Markdown Hyperlinks",
			Desc:      s.dropdownDesc(markdownHyperlinksDesc(s.config.Appearance.Ptr(s.editType).MarkdownHyperlinks)),
			Help:      "OSC8 hyperlink rendering for markdown, e.g. the help dialog doc page and --man (Space for list)",
			SpaceOnly: true,
			Action: s.showMarkdownHyperlinksDropdown("markdown_hyperlinks", "Markdown Hyperlinks",
				func() string { return s.config.Appearance.Ptr(s.editType).MarkdownHyperlinks },
				func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).MarkdownHyperlinks = v }),
		},
		{
			Tag:        "Refresh Rate",
			Desc:       displayengine.InputValueMarkup(fmt.Sprintf("%dms", s.config.Appearance.Ptr(s.editType).RefreshRate)),
			Help:       "Screen repaint interval in milliseconds (Space to change). Applies on restart.",
			SpaceOnly:  true,
			Action:     s.promptRefreshRate(),
			Selectable: true,
		},
		{
			Tag:        "Spinner Speed",
			Desc:       displayengine.InputValueMarkup(fmt.Sprintf("%dms", s.config.Appearance.Ptr(s.editType).SpinnerSpeed)),
			Help:       "Spinner frame speed in milliseconds (Space to change)",
			SpaceOnly:  true,
			Action:     s.promptSpinnerSpeed(),
			Selectable: true,
		},
	}

	optionsMenu := displayengine.NewMenuModel(displayengine.IDOptionsPanel, config.ConnTypeLabel(s.editType)+" Options", "", optionItems)
	s.optionsMenu = optionsMenu
	s.optionsMenu.SetHelpItemPrefix("Option")
	s.optionsMenu.SetHelpPageText("Configure the visual appearance of the application, including theme selection, borders, shadows, and other display options.")
	s.optionsMenu.SetSubMenuMode(true)
	s.optionsMenu.SetIsDialog(false) // Part of a screen, not a modal
	s.optionsMenu.SetButtons([]displayengine.ButtonDef{})
	s.optionsMenu.SetFlowMode(true)
	s.optionsMenu.SetChangeMarks(true)
	s.optionsMenu.SetMaximized(true) // Fill available width
	s.optionsMenu.SetShowLockGutter(false)

	// 4. Outer "Appearance Settings" dialog (sections container + buttons)
	outerMenu := displayengine.NewMenuModel("appearance_outer", "Appearance Settings", "", nil)
	applyAction := func() tea.Msg {
		if connTypes := s.tintThemeMismatches(); len(connTypes) > 0 {
			return s.tintThemeDialog(connTypes)
		}
		return s.handleApply()()
	}
	resetAction := func() tea.Msg { return s.handleReset()() }
	if s.isRoot {
		outerMenu.SetButtons([]displayengine.ButtonDef{
			{Label: "Apply", ZoneID: "btn-select", Action: applyAction, Disabled: func() bool { return !s.anyTabChanged() }, Help: "Apply and save appearance settings."},
			{Label: "Reset", ZoneID: displayengine.IDResetButton, Action: resetAction, Disabled: func() bool { return !s.tabChanged(s.editType) }, Help: "Discard staged changes and revert to the current saved settings."},
			{Label: "Exit", ZoneID: displayengine.IDExitButton, Action: tui.ConfirmExitAction(), Help: "Exit the application."},
		})
	} else {
		buttons := []displayengine.ButtonDef{
			{Label: "Apply", ZoneID: "btn-select", Action: applyAction, Disabled: func() bool { return !s.anyTabChanged() }, Help: "Apply and save appearance settings."},
			{Label: "Reset", ZoneID: displayengine.IDResetButton, Action: resetAction, Disabled: func() bool { return !s.tabChanged(s.editType) }, Help: "Discard staged changes and revert to the current saved settings."},
			{Label: "Back", ZoneID: displayengine.IDBackButton, Action: func() tea.Msg { return displayOptionsBackMsg{} }, Help: "Return to the previous screen."},
		}
		if !s.noExit {
			buttons = append(buttons, displayengine.ButtonDef{Label: "Exit", ZoneID: displayengine.IDExitButton, Action: tui.ConfirmExitAction(), Help: "Exit the application."})
		}
		outerMenu.SetButtons(buttons)
		outerMenu.SetDisabledEnterFallback(displayengine.IDBackButton)
	}
	outerMenu.SetTitleControls([]displayengine.TitleControl{
		{Label: "Connections", Key: 'c', Checked: func() bool { return s.showConnections }, Help: "Show or hide the Local / SSH Server / Web Server tabs"},
		{Label: "Elements", Key: 'm', Checked: func() bool { return s.showElements }, Help: "Show or hide the Menu / ProgramBox / CLI tabs"},
	})
	// Title-bar refresh icon mirrors the Reset button, matching the tabbed
	// vars editor's use of the same widget for its own reload action. Extra
	// widgets go before Help/Close, which stay rightmost by convention (see
	// TitleBarFocus doc comment).
	outerMenu.ConfigureWidgets(displayengine.ResetIconFor(outerMenu, displayengine.IDResetButton), displayengine.WidgetHelp, displayengine.WidgetClose)
	// Apply/Reset/Back/Exit are real, unrelated buttons -- an Options
	// dropdown (or any other nested item) starting its own deferred action
	// has no business visually activating Apply, unlike a simple
	// single-list dialog where an item click IS conceptually "press Select".
	outerMenu.SetSuppressChildProcessingMark(true)
	// Without this, calculateSectionLayout's "!m.maximized" pass shrinks the
	// whole dialog down to its content sections' summed natural heights
	// instead of filling the space the screen actually has available --
	// unlike a small popup dialog, this is a full-screen settings surface
	// (every child section below already calls SetMaximized(true) for the
	// same reason) and should always claim the height it's given.
	outerMenu.SetMaximized(true)
	// Theme, Tint, and Overrides panes (see TabbedPanes) -- no Theme for
	// the ProgramBox and CLI elements, which have none -- keeping the layout
	// and shown pane across rebuilds.
	layout, shownLabel := s.baseConfig.Appearance.Ptr(s.connType).PaneLayout, ""
	if s.panes != nil {
		layout, shownLabel = s.panes.Layout(), s.panes.Strip.Labels[s.panes.Active()]
	}
	s.buildTintMenus()
	type paneSpec struct {
		label   string
		column  *displayengine.ContentColumn
		changed func() bool
	}
	var specs []paneSpec
	if s.themePaneShown() {
		specs = append(specs, paneSpec{"Theme", s.themePaneColumn(), s.themeChanged})
	}
	specs = append(specs,
		paneSpec{"Tint", s.tintPaneColumn(), func() bool { return s.elementPartChanged("", tintPart) }},
		paneSpec{"Overrides", s.overridePaneColumn(), func() bool { return s.elementPartChanged("", overridePart) }})
	labels := make([]string, len(specs))
	columns := make([]*displayengine.ContentColumn, len(specs))
	for i, p := range specs {
		labels[i], columns[i] = p.label, p.column
	}
	s.panes = displayengine.NewTabbedPanes("appearance_panes", labels, columns, layout)
	for i, label := range labels {
		if label == shownLabel {
			s.panes.Strip.Active = i
		}
	}
	s.panes.Changed = func(i int) bool { return specs[i].changed() }
	themeMenu.SetTitleChanged(s.themeChanged)
	optionsMenu.SetTitleChanged(s.optionsChanged)
	themeMenu.SetTitleIcons(sectionResetIcons(s.themeChanged))
	optionsMenu.SetTitleIcons(sectionResetIcons(s.optionsChanged))
	// The element tabs frame the panes with Elements; the connection-type
	// tabs frame those and the options with Connections.
	var panes displayengine.Content = s.panes
	if s.showElements {
		panes = newTabFrameSection(s.panes, s.elementFrame, true, true)
	}
	settingsColumn := displayengine.NewContentColumn(panes, optionsMenu)
	if s.showConnections {
		settingsColumn = displayengine.NewContentColumn(
			newTabFrameSection(panes, s.frame, true, false),
			newTabFrameSection(optionsMenu, s.frame, false, true),
		)
	}
	previewHidden := !s.config.Appearance.Ptr(s.connType).ShowPreview
	if s.layoutRow != nil {
		previewHidden = s.layoutRow.previewHidden
	}
	s.layoutRow = newAppearanceLayoutRow(settingsColumn, s.buildPreviewSection())
	s.layoutRow.previewHidden = previewHidden
	outerMenu.AddContentSection(s.layoutRow)
	s.outerMenu = outerMenu
	s.refreshPreviewTint()
	s.refreshChangeMarkers()
}

// releasePreviewTintKeys releases every tint key a screen with preview key
// base registers: one per element (see previewElementKey) and the scheme
// key (see schemeTintKey).
func releasePreviewTintKeys(base string) {
	for _, key := range []string{base, base + "-programbox", base + "-cli", base + "-scheme"} {
		semstyle.ReleaseTintKey(key)
	}
}

// previewElementKey returns the tint key the preview holds element's staged
// tint under: previewTintKey for Menu, and previewTintKey plus the element for
// the others, where console.ActivateTintForElement looks for them.
func (s *DisplayOptionsScreen) previewElementKey(element string) string {
	if element == "menu" {
		return s.previewTintKey
	}
	return s.previewTintKey + "-" + element
}

// refreshPreviewTint registers the shown tab's staged tint for each element
// under its previewElementKey when it has changed.
func (s *DisplayOptionsScreen) refreshPreviewTint() {
	if s.previewTints == nil {
		s.previewTints = map[string]config.AnsiElementColors{}
	}
	for _, element := range tintElementsFor(s.editType) {
		el := s.config.Appearance.ForConnType(s.editType).AnsiColors.Element(element)
		if prev, ok := s.previewTints[element]; ok && reflect.DeepEqual(prev, el) {
			continue
		}
		s.previewTints[element] = el
		tui.RegisterTintKey(context.Background(), s.previewElementKey(element), el)
	}
}

// focusedSettingsMenu returns the settings menu holding focus, or nil when
// focus is elsewhere (the buttons or the preview) or on a non-menu section.
func (s *DisplayOptionsScreen) focusedSettingsMenu() *displayengine.MenuModel {
	m, _ := s.focusedSettingsLeaf().(*displayengine.MenuModel)
	return m
}

// focusedSettingsLeaf returns the settings section holding focus (looking
// through wrapper layers), or nil when focus is elsewhere.
func (s *DisplayOptionsScreen) focusedSettingsLeaf() displayengine.Content {
	if s.outerMenu == nil || s.layoutRow == nil || s.layoutRow.subFocus == 1 {
		return nil
	}
	if s.outerMenu.GetFocusedItem() != displayengine.FocusList || s.outerMenu.GetFocusedSection() != 0 {
		return nil
	}
	leaves := s.layoutRow.settings.Items()
	i := s.layoutRow.settings.SubFocusIndex()
	if i < 0 || i >= len(leaves) {
		return nil
	}
	c := leaves[i]
	for {
		w, ok := c.(displayengine.ContentWrapper)
		if !ok {
			return c
		}
		c = w.Unwrap()
	}
}

// jumpSectionGroup moves focus to the first section of the previous (-1) or
// next (1) group: the Theme pane, the Tint pane, or Options.
func (s *DisplayOptionsScreen) jumpSectionGroup(dir int) tea.Cmd {
	if s.focusedSettingsLeaf() == nil {
		return nil
	}
	col := s.layoutRow.settings
	i, ok := col.GroupStop(col.SubFocusIndex(), dir)
	if !ok {
		return nil
	}
	col.SetSubFocusIndex(i)
	cmd := s.layoutRow.SetSubFocused(true)
	s.outerMenu.InvalidateCache()
	return cmd
}

// frameFocused reports whether focus is inside the connection-type tab
// frame, which holds every settings section.
func (s *DisplayOptionsScreen) frameFocused() bool {
	return s.focusedSettingsLeaf() != nil
}

// connTypeIndex returns connType's position in config.ConnTypes (0 if unknown).
func connTypeIndex(connType string) int {
	for i, ct := range config.ConnTypes {
		if ct == connType {
			return i
		}
	}
	return 0
}

// switchTab shows connType's tab, keeping the focused rows. focusFrame
// (a tab click) moves focus into the tab frame, to the section last focused
// there; otherwise focus stays where it is, preview and buttons included. A Local session may edit every tab; an SSH or Web Server session must
// pass the sudo gate once before leaving its own tab. Staged changes on
// every tab are kept.
func (s *DisplayOptionsScreen) switchTab(connType string, focusFrame bool) tea.Cmd {
	if connType == s.editType {
		if focusFrame {
			return s.focusFrame()
		}
		return nil
	}
	if !s.unlocked && connType != s.connType {
		return s.unlockTab(connType, focusFrame)
	}
	return s.rebuild(focusFrame, func() {
		s.editType = connType
		s.tabs.Active = connTypeIndex(connType)
		s.currentTheme = s.baseConfig.Appearance.ForConnType(connType).Theme
		s.previewTheme = s.config.Appearance.ForConnType(connType).Theme
		s.themeChangedFields = nil
		s.themeDefaults[s.previewTheme], _ = theme.Load(s.previewTheme, "Preview")
		displayengine.ClearSemanticCachePrefix("Preview_")
	})
}

// rebuild applies change, rebuilds the menus, and keeps the focused
// section and rows (see switchTab); focusFrame moves focus into the
// settings instead.
func (s *DisplayOptionsScreen) rebuild(focusFrame bool, change func()) tea.Cmd {
	focusIdx, rowFocus := 0, 0
	if s.layoutRow != nil {
		focusIdx, rowFocus = s.layoutRow.settings.SubFocusIndex(), s.layoutRow.subFocus
	}
	onButtons := s.outerMenu != nil && s.outerMenu.GetFocusedItem() != displayengine.FocusList
	btnIdx := 0
	if onButtons {
		btnIdx = s.outerMenu.GetFocusedBtnIndex()
	}
	optionCursor := s.optionsMenu.Index()
	focusedTheme := s.themeMenu.SelectedItem()
	change()
	s.initMenus()
	// The options list is the same on every tab, so the same row stays
	// focused. In the theme list, a cursor on the checked theme moves to the
	// new tab's checked theme; any other theme stays focused.
	s.optionsMenu.Select(optionCursor)
	for i, it := range s.themeMenu.GetItems() {
		if it.IsSeparator {
			continue
		}
		if focusedTheme.Checked && it.Checked || !focusedTheme.Checked && itemConfigValue(it) == itemConfigValue(focusedTheme) {
			s.themeMenu.Select(i)
			break
		}
	}
	s.layoutRow.settings.SetSubFocusIndex(focusIdx)
	s.layoutRow.subFocus = rowFocus
	if s.outerMenu != nil {
		s.outerMenu.SetFocused(s.focused)
	}
	s.SetSize(s.width, s.height)
	// The rebuilt menus still show whichever section held focus when they
	// were built; point that at the restored one. After SetSize, since the
	// preview can only hold focus once the row knows it fits.
	if focusFrame {
		return s.focusFrame()
	}
	if onButtons {
		s.outerMenu.SetFocusedBtnIndex(btnIdx)
		return s.layoutRow.SetSubFocused(false)
	}
	return s.layoutRow.SetSubFocused(true)
}

// focusFrame moves focus into the tab frame, to the section last focused
// there.
func (s *DisplayOptionsScreen) focusFrame() tea.Cmd {
	if s.layoutRow == nil || s.outerMenu == nil {
		return nil
	}
	s.layoutRow.subFocus = 0
	s.outerMenu.SetFocusedSection(0)
	return s.layoutRow.SetSubFocused(true)
}

// toggleConnections shows or hides the connection-type tabs for this visit;
// hiding them goes back to the session's own tab. A remote session passes
// the sudo gate before they show.
func (s *DisplayOptionsScreen) toggleConnections() tea.Cmd {
	if !s.showConnections && !s.unlocked {
		return s.askSudo(connectionsUnlockedMsg{})
	}
	return s.rebuild(false, func() {
		s.showConnections = !s.showConnections
		if !s.showConnections && s.editType != s.connType {
			ct := s.connType
			s.editType = ct
			s.tabs.Active = connTypeIndex(ct)
			s.currentTheme = s.baseConfig.Appearance.ForConnType(ct).Theme
			s.previewTheme = s.config.Appearance.ForConnType(ct).Theme
			s.themeChangedFields = nil
			s.themeDefaults[s.previewTheme], _ = theme.Load(s.previewTheme, "Preview")
			displayengine.ClearSemanticCachePrefix("Preview_")
		}
	})
}

// toggleElements shows or hides the Menu/ProgramBox/CLI tabs for this
// visit; hiding them goes back to Menu.
func (s *DisplayOptionsScreen) toggleElements() tea.Cmd {
	return s.rebuild(false, func() {
		s.showElements = !s.showElements
	})
}

// navigateTabs moves delta tabs along the tabs at level (0 the outermost
// shown): the connection-type tabs, the Menu/ProgramBox/CLI tabs, then the
// Theme/Tint/Overrides panes, skipping those not shown. A level past the
// innermost shown moves along the innermost.
func (s *DisplayOptionsScreen) navigateTabs(level, delta int) tea.Cmd {
	var levels []func(int) tea.Cmd
	if s.showConnections {
		levels = append(levels, s.cycleTab)
	}
	if s.showElements {
		levels = append(levels, s.cycleElement)
	}
	levels = append(levels, s.cyclePane)
	return levels[min(level, len(levels)-1)](delta)
}

// HasInnerTabs reports that this screen handles the inner-tab keys itself
// (see navigateTabs).
func (s *DisplayOptionsScreen) HasInnerTabs() bool { return true }

// cyclePane shows and focuses the previous (-1) or next (1) pane.
func (s *DisplayOptionsScreen) cyclePane(delta int) tea.Cmd {
	if s.panes == nil {
		return nil
	}
	menus := map[string]*displayengine.MenuModel{"Theme": s.themeMenu, "Tint": s.tintMenu, "Overrides": s.overrideMenu}
	menu := menus[s.panes.Strip.Labels[s.panes.PaneAfter(delta)]]
	if menu == nil {
		return nil
	}
	return s.focusSettingsStop(menu.ID())
}

// cycleElement moves to the previous (-1) or next (1) element's tab.
func (s *DisplayOptionsScreen) cycleElement(delta int) tea.Cmd {
	elements := tintElementsFor(s.editType)
	n := len(elements)
	element := elements[(tintElementIndex(elements, s.tintElement)+delta+n)%n]
	return func() tea.Msg { return tintElementMsg{element: element} }
}

// cycleTab moves to the previous (-1) or next (1) connection type's tab.
func (s *DisplayOptionsScreen) cycleTab(delta int) tea.Cmd {
	if !s.showConnections {
		return nil
	}
	n := len(config.ConnTypes)
	return s.switchTab(config.ConnTypes[(connTypeIndex(s.editType)+delta+n)%n], false)
}

// unlockTab asks for the sudo password before a remote session may edit
// other connection types' settings, then switches to connType.
func (s *DisplayOptionsScreen) unlockTab(connType string, focusFrame bool) tea.Cmd {
	return s.askSudo(tabUnlockedMsg{connType: connType, focusFrame: focusFrame})
}

// askSudo asks for the sudo password a remote session needs to edit other
// connection types' settings, returning passed once it's verified.
func (s *DisplayOptionsScreen) askSudo(passed tea.Msg) tea.Cmd {
	return func() tea.Msg {
		pass, err := tui.PromptText("Sudo Authentication",
			"Password required to edit other connection types' appearance settings:", true, console.PromptValue{})
		if err != nil {
			if err == console.ErrUserAborted {
				return nil
			}
			return tui.ShowMessageDialogMsg{Title: "Authentication Error", Message: err.Error(), Type: tui.MessageError}
		}
		if msg := verifySudoPassword(pass); msg != "" {
			return tui.ShowMessageDialogMsg{Title: "Authentication Failed", Message: msg, Type: tui.MessageError}
		}
		return passed
	}
}

// verifySudoPassword checks pass with "sudo -S -v", returning "" on success
// or a message describing the failure.
func verifySudoPassword(pass string) string {
	cmd := exec.Command("sudo", "-S", "-v")
	cmd.Stdin = strings.NewReader(pass + "\n")
	if err := cmd.Run(); err != nil {
		if execErr, ok := err.(*exec.Error); ok && execErr.Err == exec.ErrNotFound {
			return "sudo command not found on this system"
		}
		return "sudo: authentication failed"
	}
	return ""
}

// SetFocused updates the global focus state for this screen.
func (s *DisplayOptionsScreen) SetFocused(f bool) {
	s.focused = f
	if s.outerMenu != nil {
		s.outerMenu.SetFocused(f)
	}
}

// getThemeFile returns a cached ThemeFile for the given config value.
func (s *DisplayOptionsScreen) getThemeFile(configValue string) theme.ThemeFile {
	if tf, ok := s.themeFileCache[configValue]; ok {
		return tf
	}
	tf, _ := theme.GetThemeFile(configValue)
	s.themeFileCache[configValue] = tf
	return tf
}

// formatThemeDefaults produces a human-readable list of defaults a theme will apply.
// Returns an empty string when no defaults are set.
func formatThemeDefaults(d *theme.ThemeDefaults) string {
	if d == nil {
		return ""
	}
	boolStr := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	var lines []string
	if d.Borders != nil {
		lines = append(lines, fmt.Sprintf("  Borders: %s", boolStr(*d.Borders)))
	}
	if d.LargeButtons != nil {
		lines = append(lines, fmt.Sprintf("  Large Buttons: %s", boolStr(*d.LargeButtons)))
	}
	if d.LargeTitleBars != nil {
		lines = append(lines, fmt.Sprintf("  Large Title Bars: %s", boolStr(*d.LargeTitleBars)))
	}
	if d.LineCharacters != nil {
		lines = append(lines, fmt.Sprintf("  Line Characters: %s", boolStr(*d.LineCharacters)))
	}
	if d.Shadow != nil {
		lines = append(lines, fmt.Sprintf("  Shadow: %s", boolStr(*d.Shadow)))
	}
	if d.ShadowLevel != nil {
		lines = append(lines, fmt.Sprintf("  Shadow Level: %d", *d.ShadowLevel))
	}
	if d.Scrollbar != nil {
		lines = append(lines, fmt.Sprintf("  Scrollbar: %s", boolStr(*d.Scrollbar)))
	}
	if d.MenuBrackets != nil {
		lines = append(lines, fmt.Sprintf("  Menu Brackets: %s", boolStr(*d.MenuBrackets)))
	}
	if d.BorderColor != nil {
		lines = append(lines, fmt.Sprintf("  Border Color: %d", *d.BorderColor))
	}
	if d.DialogTitleAlign != nil {
		lines = append(lines, fmt.Sprintf("  Dialog Title: %s", *d.DialogTitleAlign))
	}
	if d.SubmenuTitleAlign != nil {
		lines = append(lines, fmt.Sprintf("  Submenu Title: %s", *d.SubmenuTitleAlign))
	}
	if d.PanelTitleAlign != nil {
		lines = append(lines, fmt.Sprintf("  Panel Title: %s", *d.PanelTitleAlign))
	}
	if len(lines) == 0 {
		return ""
	}
	return "Defaults applied by this theme:\n" + strings.Join(lines, "\n")
}

// buildThemeItemHelp returns enriched (itemTitle, itemText) for a theme menu item.
// Used by itemHelpFunc (right-click) and HelpContext (F1).
func (s *DisplayOptionsScreen) buildThemeItemHelp(item displayengine.MenuItem) (itemTitle, itemText string) {
	cv, ok := item.Metadata["config_value"]
	if !ok || cv == "" {
		return "", ""
	}
	tf := s.getThemeFile(cv)

	var parts []string
	desc := tf.Metadata.Description
	if desc == "" {
		// Fallback to what was shown in the list (ThemeMetadata.Description)
		for _, tm := range s.themes {
			if tm.ConfigValue == cv {
				desc = tm.Description
				break
			}
		}
	}
	if desc != "" {
		parts = append(parts, desc)
	}
	var details []string
	if tf.Metadata.Author != "" {
		details = append(details, "By: "+tf.Metadata.Author)
	}
	if variant := s.themeVariantText(tf); variant != "" {
		details = append(details, variant)
	}
	if colors := themeColorsText(tf); colors != "" {
		details = append(details, colors)
	}
	if len(details) > 0 {
		parts = append(parts, strings.Join(details, "\n"))
	}
	if defaults, derr := theme.FileDefaults(tf); derr == nil {
		if defaultsText := formatThemeDefaults(defaults); defaultsText != "" {
			parts = append(parts, defaultsText)
		}
	}
	if len(parts) == 0 {
		return "", ""
	}
	return item.Tag, strings.Join(parts, "\n\n")
}

// themeVariantText returns the "Variant:" help line for tf (see
// theme.Variant): noting when it's detected, and for a tinted theme the
// menu tint being edited and whether that's dark or light.
func (s *DisplayOptionsScreen) themeVariantText(tf theme.ThemeFile) string {
	variant, detected := theme.Variant(tf)
	if variant == "" {
		return ""
	}
	var notes []string
	if detected {
		notes = append(notes, "detected")
	}
	if variant == theme.VariantTinted {
		menu := s.config.Appearance.Ptr(s.editType).AnsiColors.ElementPtr("menu")
		switch {
		case !menu.TintEnabled || menu.Tint == "":
			notes = append(notes, "no tint set")
		case s.catalogTintVariant(menu.Tint) != "":
			notes = append(notes, "currently "+s.catalogTintVariant(menu.Tint)+", from "+menu.Tint)
		default:
			notes = append(notes, "from "+menu.Tint)
		}
	}
	if len(notes) == 0 {
		return "Variant: " + variant
	}
	return "Variant: " + variant + " (" + strings.Join(notes, "; ") + ")"
}

// themeColorsText returns the "Colors:" help line for tf's declared base
// colors (see semtheme.ThemeFile.ColorInfo), "" when it declares none.
func themeColorsText(tf theme.ThemeFile) string {
	info := tf.ColorInfo()
	switch info.Kind {
	case "":
		return ""
	case theme.ColorsTinted:
		return "Colors: from the tint"
	case theme.ColorsSemiMonochrome:
		return "Colors: " + strings.Join(info.Colors, ", ") + " (" + info.Kind + "; also " + strings.Join(info.Extra, ", ") + ")"
	}
	return "Colors: " + strings.Join(info.Colors, ", ") + " (" + info.Kind + ")"
}

// catalogTintVariant returns the tint catalog's variant for ref, "" if unknown.
func (s *DisplayOptionsScreen) catalogTintVariant(ref string) string {
	for _, e := range s.tintCatalog {
		if e.Selects(ref) {
			return e.Variant
		}
	}
	return ""
}

// HelpContext implements displayengine.HelpContextProvider.
func (s *DisplayOptionsScreen) HelpContext(maxWidth int) displayengine.HelpContext {
	screenName := s.outerMenu.Title()
	pageText := "Configure the visual appearance of the application, including theme selection, borders, shadows, and other display options."

	// outerMenu.HelpContext already resolves to whichever leaf is actually
	// focused (via focusedSectionMenu's SubFocusable recursion through
	// ContentColumn/appearanceLayoutRow), so this only needs to layer the
	// theme-specific enrichment on top when that leaf happens to be themeMenu.
	inner := s.outerMenu.HelpContext(maxWidth)
	if s.focusedSettingsMenu() == s.themeMenu {
		items := s.themeMenu.GetItems()
		idx := s.themeMenu.Index()
		if idx >= 0 && idx < len(items) {
			if t, txt := s.buildThemeItemHelp(items[idx]); txt != "" {
				if t != "" {
					inner.ItemTitle = t
				}
				inner.ItemText = txt
			}
		}
	}

	inner.ScreenName = screenName
	inner.PageTitle = "Description"
	inner.PageText = pageText

	return inner
}

func (s *DisplayOptionsScreen) shadowLevelToDesc(l int) string {
	var levels []string
	if s.config.Appearance.Ptr(s.editType).LineCharacters {
		levels = []string{"Off", "░", "▒", "▓", "█"}
	} else {
		levels = []string{
			"Off",
			"{{|Shadow|}}.{{|OptionValue|}}",
			"{{|Shadow|}}:{{|OptionValue|}}",
			"{{|Shadow|}}#{{|OptionValue|}}",
			"{{|Shadow|}}█{{|OptionValue|}}",
		}
	}
	if l < 0 || l >= len(levels) {
		l = 0
	}
	return levels[l]
}

func (s *DisplayOptionsScreen) borderColorToDesc(c int) string {
	modes := map[int]string{1: "1", 2: "2", 3: "3D"}
	return modes[c]
}

func (s *DisplayOptionsScreen) dropdownDesc(val string) string {
	return displayengine.DropdownValueMarkup(val)
}

func titleAlignDesc(v string) string {
	if v == "left" {
		return "Left"
	}
	return "Center"
}

func bracketModeDesc(v string) string {
	switch strings.ToLower(v) {
	case "never":
		return "Never"
	case "always":
		return "Always"
	default:
		return "Selected"
	}
}

func tabLayoutDesc(v string) string {
	switch strings.ToLower(v) {
	case "sidebyside":
		return "Side by side"
	case "stacked":
		return "Stacked"
	default:
		return "Maximized"
	}
}

// logoModes lists the logo setting's values, in picker order.
var logoModes = []string{"text", "original", "autocolor", "theme"}

func logoDesc(v string) string {
	switch strings.ToLower(v) {
	case "text":
		return "Text"
	case "autocolor":
		return "Autocolor"
	case "theme":
		return "Theme"
	default:
		return "Original"
	}
}

// showLogoDropdown shows the picker for the logo setting.
func (s *DisplayOptionsScreen) showLogoDropdown() tea.Cmd {
	return func() tea.Msg {
		current := strings.ToLower(s.config.Appearance.Ptr(s.editType).Logo)
		if !slices.Contains(logoModes, current) {
			current = "original"
		}
		descs := map[string]string{
			"text":      "The application name as text",
			"original":  "The logo's own colors, outlined when the bar clashes",
			"autocolor": "The logo's colors, made lighter or darker to stand out",
			"theme":     "The theme's logo colors",
		}
		helps := map[string]string{
			"theme": "The theme's logo colors, or autocolor when the theme has none",
		}
		apply := func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).Logo = v }
		var items []displayengine.MenuItem
		var applyFuncs []tea.Cmd
		for _, mode := range logoModes {
			help := descs[mode]
			if h, ok := helps[mode]; ok {
				help = h
			}
			items = append(items, displayengine.MenuItem{Tag: logoDesc(mode), Desc: descs[mode], Help: help, IsRadioButton: true, Selectable: true, Checked: current == mode})
			applyFuncs = append(applyFuncs, s.titleAlignAction(apply, mode))
		}
		menu := displayengine.NewMenuModel("logo", "Logo", "Select mode", items)
		menu.SetSavedRadio(savedIndex(logoModes, s.savedSetting("logo"), 1))
		menu.SetUpdateInterceptor(tui.RadioGroupInterceptor("logo"))
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: radioMenuSelectAction(menu, applyFuncs), Disabled: menu.ChecksUnchanged(), Help: "Confirm the marked mode."},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()
		menu.Select(slices.Index(logoModes, current))
		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

// statusBarSizes lists the status bar size setting's values, in picker order.
var statusBarSizes = []string{"small", "medium", "large"}

func statusBarSizeDesc(v string) string {
	switch strings.ToLower(v) {
	case "small":
		return "Small"
	case "large":
		return "Large"
	default:
		return "Medium"
	}
}

// showStatusBarSizeDropdown shows the picker for the status bar size setting.
func (s *DisplayOptionsScreen) showStatusBarSizeDropdown() tea.Cmd {
	return func() tea.Msg {
		current := strings.ToLower(s.config.Appearance.Ptr(s.editType).StatusBarSize)
		if !slices.Contains(statusBarSizes, current) {
			current = "medium"
		}
		descs := map[string]string{
			"small":  "One row when it fits",
			"medium": "Two rows: the flags and the template version on the second",
			"large":  "Three rows: the title on a row of its own",
		}
		apply := func(cfg *config.AppConfig, v string) { cfg.Appearance.Ptr(s.editType).StatusBarSize = v }
		var items []displayengine.MenuItem
		var applyFuncs []tea.Cmd
		for _, size := range statusBarSizes {
			items = append(items, displayengine.MenuItem{Tag: statusBarSizeDesc(size), Desc: descs[size], Help: descs[size], IsRadioButton: true, Selectable: true, Checked: current == size})
			applyFuncs = append(applyFuncs, s.titleAlignAction(apply, size))
		}
		menu := displayengine.NewMenuModel("status_bar_size", "Status Bar Size", "Select size", items)
		menu.SetSavedRadio(savedIndex(statusBarSizes, s.savedSetting("status_bar_size"), 1))
		menu.SetUpdateInterceptor(tui.RadioGroupInterceptor("status_bar_size"))
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: radioMenuSelectAction(menu, applyFuncs), Disabled: menu.ChecksUnchanged(), Help: "Confirm the marked size."},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()
		menu.Select(slices.Index(statusBarSizes, current))
		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

func markdownHyperlinksDesc(v string) string {
	switch strings.ToLower(v) {
	case "off":
		return "Off"
	case "auto":
		return "Auto"
	default:
		return "Inline"
	}
}

// hyperlinksDesc mirrors markdownHyperlinksDesc's shape for ui.hyperlinks --
// same fixed off/inline/auto set, separate function since the two settings
// are independent config fields.
func hyperlinksDesc(v string) string {
	return markdownHyperlinksDesc(v)
}

func (s *DisplayOptionsScreen) panelModeToDesc(v string) string {
	switch strings.ToLower(v) {
	case "none":
		return "None"
	case "log":
		return "Log"
	case "console":
		return "Console"
	case "system":
		return "System Console"
	default:
		return "Default"
	}
}

// radioMenuSelectAction runs the applyFuncs entry for whichever item is
// marked Checked, not the cursor-focused item.
func radioMenuSelectAction(menu *displayengine.MenuModel, applyFuncs []tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		for i, item := range menu.GetItems() {
			if item.Checked && i < len(applyFuncs) && applyFuncs[i] != nil {
				return applyFuncs[i]()
			}
		}
		return displayengine.CloseDialogMsg{}
	}
}

func (s *DisplayOptionsScreen) titleAlignAction(apply func(*config.AppConfig, string), val string) func() tea.Msg {
	return tui.CloseDialogThen(func() tea.Msg {
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) { apply(cfg, val) }}
	})
}

func (s *DisplayOptionsScreen) showTitleAlignDropdown(menuName, label string, getter func() string, apply func(*config.AppConfig, string)) tea.Cmd {
	return func() tea.Msg {
		current := getter()
		items := []displayengine.MenuItem{
			{Tag: "Left", Help: "Align title to the left", IsRadioButton: true, Selectable: true, Checked: current == "left"},
			{Tag: "Center", Help: "Center the title", IsRadioButton: true, Selectable: true, Checked: current != "left"},
		}
		applyFuncs := []tea.Cmd{s.titleAlignAction(apply, "left"), s.titleAlignAction(apply, "center")}
		menu := displayengine.NewMenuModel(menuName, label, "Select alignment", items)
		menu.SetSavedRadio(savedIndex([]string{"left"}, s.savedSetting(menuName), 1))
		menu.SetUpdateInterceptor(tui.RadioGroupInterceptor(menuName))
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: radioMenuSelectAction(menu, applyFuncs), Disabled: menu.ChecksUnchanged(), Help: "Confirm the marked alignment."},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()
		if current == "left" {
			menu.Select(0)
		} else {
			menu.Select(1)
		}
		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

// showBracketModeDropdown shows the Never/Selected/Always picker for
// ui.checkbox_brackets/ui.radio_brackets. Reuses titleAlignAction, which is
// generic (apply a value, close the dialog) despite its title-align-specific
// name.
func (s *DisplayOptionsScreen) showBracketModeDropdown(menuName, label string, getter func() string, apply func(*config.AppConfig, string)) tea.Cmd {
	return func() tea.Msg {
		current := strings.ToLower(getter())
		items := []displayengine.MenuItem{
			{Tag: "Never", Desc: "Only the focused row is bracketed", Help: "Only the focused row is bracketed", IsRadioButton: true, Selectable: true, Checked: current == "never"},
			{Tag: "Selected", Desc: "Bracketed when focused or checked", Help: "Bracketed when focused or checked", IsRadioButton: true, Selectable: true, Checked: current != "never" && current != "always"},
			{Tag: "Always", Desc: "Every row is bracketed", Help: "Every row is bracketed", IsRadioButton: true, Selectable: true, Checked: current == "always"},
		}
		applyFuncs := []tea.Cmd{s.titleAlignAction(apply, "never"), s.titleAlignAction(apply, "selected"), s.titleAlignAction(apply, "always")}
		menu := displayengine.NewMenuModel(menuName, label, "Select mode", items)
		menu.SetSavedRadio(savedIndex([]string{"never", "selected", "always"}, s.savedSetting(menuName), 1))
		menu.SetUpdateInterceptor(tui.RadioGroupInterceptor(menuName))
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: radioMenuSelectAction(menu, applyFuncs), Disabled: menu.ChecksUnchanged(), Help: "Confirm the marked mode."},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()
		switch current {
		case "never":
			menu.Select(0)
		case "always":
			menu.Select(2)
		default:
			menu.Select(1)
		}
		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

// showMarkdownHyperlinksDropdown mirrors showBracketModeDropdown's shape for
// ui.markdown_hyperlinks's 3 fixed options.
func (s *DisplayOptionsScreen) showMarkdownHyperlinksDropdown(menuName, label string, getter func() string, apply func(*config.AppConfig, string)) tea.Cmd {
	return func() tea.Msg {
		current := strings.ToLower(getter())
		items := []displayengine.MenuItem{
			{Tag: "Off", Desc: "Plain text, no hyperlinks", Help: "Plain text, no hyperlinks", IsRadioButton: true, Selectable: true, Checked: current == "off"},
			{Tag: "Inline", Desc: "Underlined clickable text, URL hidden", Help: "Underlined clickable text, URL hidden", IsRadioButton: true, Selectable: true, Checked: current != "off" && current != "auto"},
			{Tag: "Auto", Desc: "Clickable text plus visible URL", Help: "Clickable text plus visible URL", IsRadioButton: true, Selectable: true, Checked: current == "auto"},
		}
		applyFuncs := []tea.Cmd{s.titleAlignAction(apply, "off"), s.titleAlignAction(apply, "inline"), s.titleAlignAction(apply, "auto")}
		menu := displayengine.NewMenuModel(menuName, label, "Select mode", items)
		menu.SetSavedRadio(savedIndex([]string{"off", "inline", "auto"}, s.savedSetting(menuName), 1))
		menu.SetUpdateInterceptor(tui.RadioGroupInterceptor(menuName))
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: radioMenuSelectAction(menu, applyFuncs), Disabled: menu.ChecksUnchanged(), Help: "Confirm the marked mode."},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()
		switch current {
		case "off":
			menu.Select(0)
		case "auto":
			menu.Select(2)
		default:
			menu.Select(1)
		}
		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

// showTabLayoutDropdown mirrors showBracketModeDropdown's shape for
// ui.tab_layout's 3 fixed options.
func (s *DisplayOptionsScreen) showTabLayoutDropdown(menuName, label string, getter func() string, apply func(*config.AppConfig, string)) tea.Cmd {
	return func() tea.Msg {
		current := strings.ToLower(getter())
		items := []displayengine.MenuItem{
			{Tag: "Maximized", Desc: "Show one tab at a time", Help: "Show one tab at a time", IsRadioButton: true, Selectable: true, Checked: current != "sidebyside" && current != "stacked"},
			{Tag: "Side by side", Desc: "Show tabs side by side", Help: "Show tabs side by side", IsRadioButton: true, Selectable: true, Checked: current == "sidebyside"},
			{Tag: "Stacked", Desc: "Show tabs stacked vertically", Help: "Show tabs stacked vertically", IsRadioButton: true, Selectable: true, Checked: current == "stacked"},
		}
		applyFuncs := []tea.Cmd{s.titleAlignAction(apply, "maximized"), s.titleAlignAction(apply, "sidebyside"), s.titleAlignAction(apply, "stacked")}
		menu := displayengine.NewMenuModel(menuName, label, "Select layout", items)
		menu.SetSavedRadio(savedIndex([]string{"maximized", "sidebyside", "stacked"}, s.savedSetting(menuName), 0))
		menu.SetUpdateInterceptor(tui.RadioGroupInterceptor(menuName))
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: radioMenuSelectAction(menu, applyFuncs), Disabled: menu.ChecksUnchanged(), Help: "Confirm the marked layout."},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()
		switch current {
		case "sidebyside":
			menu.Select(1)
		case "stacked":
			menu.Select(2)
		default:
			menu.Select(0)
		}
		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

func (s *DisplayOptionsScreen) showPanelDropdown() tea.Cmd {
	return func() tea.Msg {
		editType := s.editType
		currentMode := s.config.Appearance.Ptr(editType).Panel

		applyChange := func(mode string) tea.Cmd {
			return tui.CloseDialogThen(func() tea.Msg {
				return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
					cfg.Appearance.Ptr(editType).Panel = mode
				}}
			})
		}

		currentLower := strings.ToLower(currentMode)
		var items []displayengine.MenuItem
		var applyFuncs []tea.Cmd

		// None option: always available
		items = append(items, displayengine.MenuItem{
			Tag:           "None",
			Desc:          "Hide the panel entirely",
			Help:          "Removes the panel and stretches content to the bottom of the screen.",
			IsRadioButton: true,
			Selectable:    true,
			Checked:       currentLower == "none",
		})
		applyFuncs = append(applyFuncs, func() tea.Msg { return applyChange("none")() })

		// Log option: always available
		items = append(items, displayengine.MenuItem{
			Tag:           "Log",
			Desc:          "Show read-only log viewer",
			Help:          "Displays application logs but hides the command input bar.",
			IsRadioButton: true,
			Selectable:    true,
			Checked:       currentLower == "log",
		})
		applyFuncs = append(applyFuncs, func() tea.Msg { return applyChange("log")() })

		// Console (ds2-only): always available for both local and remote —
		// it only accepts ds2 subcommands so it is safe in all session types.
		items = append(items, displayengine.MenuItem{
			Tag:           "Console",
			Desc:          "ds2 commands only",
			Help:          "Accepts ds2 subcommands only. Safe for remote sessions.",
			IsRadioButton: true,
			Selectable:    true,
			Checked:       currentLower == "console",
		})
		applyFuncs = append(applyFuncs, func() tea.Msg { return applyChange("console")() })

		// System Console: full shell access.
		// Always show in the dropdown, but require sudo auth if remote.
		systemAction := func() tea.Msg {
			// Warn and require sudo when a remote session enables System
			// Console for a remote connection type.
			if editType != "local" && s.connType != "local" {
				title := "Enable Remote System Console?"
				msg := "System Console grants full interactive shell access to all authenticated " + config.ConnTypeLabel(editType) + " users. Any command, including destructive ones, can be run.\n\nAre you sure you want to proceed?"
				onConfirm := func() tea.Msg {
					// After confirmation, ask for sudo password
					return func() tea.Msg {
						pass, err := tui.PromptText("Sudo Authentication", "Password required to enable System Console:", true, console.PromptValue{})
						if err != nil {
							if err == console.ErrUserAborted {
								return tui.CloseDialog()()
							}
							return tui.ShowMessageDialogMsg{
								Title:   "Authentication Error",
								Message: err.Error(),
								Type:    tui.MessageError,
							}
						}

						if errMsg := verifySudoPassword(pass); errMsg != "" {
							return tui.ShowMessageDialogMsg{
								Title:   "Authentication Failed",
								Message: errMsg,
								Type:    tui.MessageError,
							}
						}

						// Success: close the confirm, then the dropdown, then apply.
						return tui.CloseDialogThen(applyChange("system"))()
					}()
				}
				confirm := tui.NewConfirmModel(title, msg, false, onConfirm, tui.CloseDialog())
				return displayengine.ShowDialogMsg{Dialog: confirm}
			}
			return applyChange("system")()
		}
		items = append(items, displayengine.MenuItem{
			Tag:           "System Console",
			Desc:          "Full shell access",
			Help:          "Passes commands directly to the OS shell. Use with caution for remote sessions.",
			IsRadioButton: true,
			Selectable:    true,
			Checked:       currentLower == "system",
		})
		applyFuncs = append(applyFuncs, systemAction)

		title := config.ConnTypeLabel(editType) + " Panel Mode"
		menu := displayengine.NewMenuModel("panel_dropdown", title, "Choose layout", items)
		menu.SetSavedRadio(savedIndex([]string{"none", "log", "console", "system"}, s.savedSetting("panel"), -1))
		menu.SetUpdateInterceptor(tui.RadioGroupInterceptor("panel_dropdown"))
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: radioMenuSelectAction(menu, applyFuncs), Disabled: menu.ChecksUnchanged(), Help: "Confirm the marked layout."},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()

		// Set initial selection — "system" maps to tag "System Console"
		for i, item := range items {
			if strings.ToLower(item.Tag) == currentLower {
				menu.Select(i)
				break
			}
		}

		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

func (s *DisplayOptionsScreen) showShadowDropdown() tea.Cmd {
	return func() tea.Msg {
		type shadowEntry struct{ label, value string }
		var entries []shadowEntry
		if s.config.Appearance.Ptr(s.editType).LineCharacters {
			entries = []shadowEntry{
				{"Off", ""},
				{"Light", "{{|OptionValue|}}(░){{[-]}}"},
				{"Medium", "{{|OptionValue|}}(▒){{[-]}}"},
				{"Dark", "{{|OptionValue|}}(▓){{[-]}}"},
				{"Solid", "{{|OptionValue|}}(█){{[-]}}"},
			}
		} else {
			entries = []shadowEntry{
				{"Off", ""},
				{"Light", "{{|OptionValue|}}({{|Shadow|}}.{{|OptionValue|}}){{[-]}}"},
				{"Medium", "{{|OptionValue|}}({{|Shadow|}}:{{|OptionValue|}}){{[-]}}"},
				{"Dark", "{{|OptionValue|}}({{|Shadow|}}#{{|OptionValue|}}){{[-]}}"},
				{"Solid", "{{|OptionValue|}}({{|Shadow|}}█{{|OptionValue|}}){{[-]}}"},
			}
		}
		var items []displayengine.MenuItem
		var applyFuncs []tea.Cmd
		for i, e := range entries {
			level := i
			items = append(items, displayengine.MenuItem{
				Tag:           e.label,
				Desc:          e.value,
				Help:          fmt.Sprintf("Set shadow to %s", e.label),
				IsRadioButton: true,
				Selectable:    true,
				Checked:       level == s.config.Appearance.Ptr(s.editType).ShadowLevel,
			})
			applyFuncs = append(applyFuncs, func() tea.Msg {
				return tea.Batch(
					func() tea.Msg {
						return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
							cfg.Appearance.Ptr(s.editType).ShadowLevel = level
						}}
					},
					tui.CloseDialog(),
				)()
			})
		}
		menu := displayengine.NewMenuModel("shadow_dropdown", "Shadow Level", "Select shadow fill pattern", items)
		menu.SetSavedRadio(s.baseConfig.Appearance.ForConnType(s.editType).ShadowLevel)
		menu.SetUpdateInterceptor(tui.RadioGroupInterceptor("shadow_dropdown"))
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: radioMenuSelectAction(menu, applyFuncs), Disabled: menu.ChecksUnchanged(), Help: "Confirm the marked shadow level."},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()
		menu.Select(s.config.Appearance.Ptr(s.editType).ShadowLevel)
		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

func (s *DisplayOptionsScreen) showBorderColorDropdown() tea.Cmd {
	return func() tea.Msg {
		type borderEntry struct {
			mode         int
			label, value string
		}
		entries := []borderEntry{
			{1, "Border 1 (Theme Focus)", "{{|OptionValue|}}(1){{[-]}}"},
			{2, "Border 2 (Theme Accent)", "{{|OptionValue|}}(2){{[-]}}"},
			{3, "Both (3D Effect)", "{{|OptionValue|}}(3D){{[-]}}"},
		}
		var items []displayengine.MenuItem
		var applyFuncs []tea.Cmd
		for _, e := range entries {
			mode := e.mode
			items = append(items, displayengine.MenuItem{
				Tag:           e.label,
				Desc:          e.value,
				Help:          fmt.Sprintf("Set border coloring to %s", e.label),
				IsRadioButton: true,
				Selectable:    true,
				Checked:       mode == s.config.Appearance.Ptr(s.editType).BorderColor,
			})
			applyFuncs = append(applyFuncs, func() tea.Msg {
				return tea.Batch(
					func() tea.Msg {
						return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
							cfg.Appearance.Ptr(s.editType).BorderColor = mode
						}}
					},
					tui.CloseDialog(),
				)()
			})
		}
		menu := displayengine.NewMenuModel("border_dropdown", "Border Coloring", "Select which theme colors highlight borders", items)
		menu.SetSavedRadio(s.baseConfig.Appearance.ForConnType(s.editType).BorderColor - 1)
		menu.SetUpdateInterceptor(tui.RadioGroupInterceptor("border_dropdown"))
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: radioMenuSelectAction(menu, applyFuncs), Disabled: menu.ChecksUnchanged(), Help: "Confirm the marked border coloring."},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()
		menu.Select(s.config.Appearance.Ptr(s.editType).BorderColor - 1)
		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

func (s *DisplayOptionsScreen) toggleBorders() tea.Cmd {
	return func() tea.Msg {
		newState := !s.config.Appearance.Ptr(s.editType).Borders
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).Borders = newState
		}}
	}
}

func (s *DisplayOptionsScreen) toggleLargeButtons() tea.Cmd {
	return func() tea.Msg {
		newState := !s.config.Appearance.Ptr(s.editType).LargeButtons
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).LargeButtons = newState
		}}
	}
}

func (s *DisplayOptionsScreen) toggleLargeTitleBars() tea.Cmd {
	return func() tea.Msg {
		newState := !s.config.Appearance.Ptr(s.editType).LargeTitleBars
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).LargeTitleBars = newState
		}}
	}
}

func (s *DisplayOptionsScreen) toggleLineChars() tea.Cmd {
	return func() tea.Msg {
		newState := !s.config.Appearance.Ptr(s.editType).LineCharacters
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).LineCharacters = newState
		}}
	}
}

func (s *DisplayOptionsScreen) toggleShadow() tea.Cmd {
	return func() tea.Msg {
		newState := !s.config.Appearance.Ptr(s.editType).Shadow
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).Shadow = newState
		}}
	}
}

func (s *DisplayOptionsScreen) toggleScrollbar() tea.Cmd {
	return func() tea.Msg {
		newState := !s.config.Appearance.Ptr(s.editType).Scrollbar
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).Scrollbar = newState
		}}
	}
}

func (s *DisplayOptionsScreen) toggleMenuBrackets() tea.Cmd {
	return func() tea.Msg {
		newState := !s.config.Appearance.Ptr(s.editType).MenuBrackets
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).MenuBrackets = newState
		}}
	}
}

func (s *DisplayOptionsScreen) toggleLineNumberBrackets() tea.Cmd {
	return func() tea.Msg {
		newState := !s.config.Appearance.Ptr(s.editType).LineNumberBrackets
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).LineNumberBrackets = newState
		}}
	}
}

func (s *DisplayOptionsScreen) toggleShowPreview() tea.Cmd {
	return func() tea.Msg {
		newState := !s.config.Appearance.Ptr(s.editType).ShowPreview
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).ShowPreview = newState
		}}
	}
}

func (s *DisplayOptionsScreen) toggleSpinner() tea.Cmd {
	return func() tea.Msg {
		newState := !s.config.Appearance.Ptr(s.editType).Spinner
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).Spinner = newState
		}}
	}
}

func (s *DisplayOptionsScreen) promptSpinnerSpeed() tea.Cmd {
	return func() tea.Msg {
		result, err := console.TextPrompt(context.Background(),
			func(context.Context, any, ...any) {}, "Spinner Speed", "Enter frame speed in milliseconds (50-5000)", false,
			console.PromptValue{
				Initial: strconv.Itoa(s.config.Appearance.Ptr(s.editType).SpinnerSpeed),
				Saved:   strconv.Itoa(s.baseConfig.Appearance.ForConnType(s.editType).SpinnerSpeed),
			})
		if err != nil {
			return nil
		}
		ms, err := strconv.Atoi(strings.TrimSpace(result))
		if err != nil || ms < 50 || ms > 5000 {
			return tui.ShowMessageDialogMsg{
				Title:   "Invalid Speed",
				Message: "Spinner speed must be between 50 and 5000 milliseconds.",
				Type:    tui.MessageError,
			}
		}
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).SpinnerSpeed = ms
		}}
	}
}

func (s *DisplayOptionsScreen) promptRefreshRate() tea.Cmd {
	return func() tea.Msg {
		result, err := console.TextPrompt(context.Background(),
			func(context.Context, any, ...any) {}, "Refresh Rate",
			fmt.Sprintf("Enter screen repaint interval in milliseconds (%d-%d)", config.MinRefreshRateMS, config.MaxRefreshRateMS), false,
			console.PromptValue{
				Initial: strconv.Itoa(s.config.Appearance.Ptr(s.editType).RefreshRate),
				Saved:   strconv.Itoa(s.baseConfig.Appearance.ForConnType(s.editType).RefreshRate),
			})
		if err != nil {
			return nil
		}
		ms, err := strconv.Atoi(strings.TrimSpace(result))
		if err != nil || ms < config.MinRefreshRateMS || ms > config.MaxRefreshRateMS {
			return tui.ShowMessageDialogMsg{
				Title:   "Invalid Refresh Rate",
				Message: fmt.Sprintf("Refresh rate must be between %d and %d milliseconds.", config.MinRefreshRateMS, config.MaxRefreshRateMS),
				Type:    tui.MessageError,
			}
		}
		return updateDisplayOptionMsg{func(cfg *config.AppConfig) {
			cfg.Appearance.Ptr(s.editType).RefreshRate = ms
		}}
	}
}

func (s *DisplayOptionsScreen) handleApply() tea.Cmd {
	return func() tea.Msg {
		// 1. Apply Theme (Find the actually checked radio option)
		themeSelected := s.previewTheme
		for _, item := range s.themeMenu.GetItems() {
			if item.Checked {
				if cv, ok := item.Metadata["config_value"]; ok {
					themeSelected = cv
				} else {
					themeSelected = item.Tag
				}
				break
			}
		}

		if _, err := theme.GetThemeFile(themeSelected); err == nil {
			s.currentTheme = themeSelected
			s.config.Appearance.Ptr(s.editType).Theme = themeSelected
		} else {
			s.config.Appearance.Ptr(s.editType).Theme = s.currentTheme
		}
		// Another tab's staged theme is saved only if its file exists.
		for _, ct := range config.ConnTypes {
			if ct == s.editType {
				continue
			}
			if _, err := theme.GetThemeFile(s.config.Appearance.ForConnType(ct).Theme); err != nil {
				s.config.Appearance.Ptr(ct).Theme = s.baseConfig.Appearance.ForConnType(ct).Theme
			}
		}

		// 2. Save every tab's changes via UpdateAppConfig, applying only this
		// screen's own UI settings onto a freshly-loaded copy, rather than
		// saving s.config (a snapshot from whenever this screen last loaded
		// or saved) wholesale. This screen never touches any other
		// AppConfig field (see the s.config.Appearance assignments above and
		// in display_options_update.go), so anything else -- e.g. a tint set
		// from a different session while this screen was open -- would
		// otherwise be clobbered back to its value as of that stale
		// snapshot. A tab's tint is saved only when edited here, for the
		// same reason.
		staged, base := s.config.Appearance, s.baseConfig.Appearance
		var refreshChanged []string
		for _, ct := range config.ConnTypes {
			if staged.ForConnType(ct).RefreshRate != base.ForConnType(ct).RefreshRate {
				refreshChanged = append(refreshChanged, ct)
			}
		}
		previewChanged := staged.ForConnType(s.connType).ShowPreview != base.ForConnType(s.connType).ShowPreview
		fresh, err := config.UpdateAppConfig(func(c *config.AppConfig) {
			for _, ct := range config.ConnTypes {
				tab, saved := staged.ForConnType(ct), base.ForConnType(ct)
				if reflect.DeepEqual(tab, saved) {
					continue
				}
				a := c.Appearance.Ptr(ct)
				a.CopySettingsFrom(tab)
				if !reflect.DeepEqual(tab.AnsiColors, saved.AnsiColors) {
					a.AnsiColors = tab.AnsiColors
				}
			}
		})
		if err != nil {
			return tui.ShowMessageDialogMsg{
				Title:   "Save Failed",
				Message: fmt.Sprintf("Could not save appearance settings: %v", err),
				Type:    tui.MessageError,
			}
		}
		s.baseConfig = fresh
		s.config = fresh
		s.markSavedTheme()

		var previewCmd tea.Cmd
		if s.layoutRow != nil && previewChanged {
			previewCmd = s.layoutRow.SetPreviewHidden(!s.config.Appearance.Ptr(s.connType).ShowPreview)
		}

		// 3. Trigger synchronized style update
		cmds := []tea.Cmd{func() tea.Msg { return displayengine.ConfigChangedMsg{Config: fresh} }, previewCmd}

		// 4. Refresh rate can only take effect at program construction time
		// (tea.WithFPS has no live-update API). A Local session saving its
		// own refresh rate restarts in place; every other case only affects
		// sessions started later, so it just says so: an SSH or web session
		// reconnecting never needs the whole process restarted.
		var notices []string
		restart := false
		for _, ct := range refreshChanged {
			if ct == "local" && s.connType == "local" {
				restart = true
			} else {
				notices = append(notices, refreshRateNotice(ct))
			}
		}
		if len(notices) > 0 {
			message := strings.Join(notices, "\n\n")
			cmds = append(cmds, func() tea.Msg {
				return tui.ShowMessageDialogMsg{Title: "Refresh Rate Saved", Message: message, Type: tui.MessageInfo}
			})
		}
		if restart {
			if tui.IsRestartSafeLocally() {
				tui.RestartForConfigChange(context.Background())
			} else {
				resultChan := make(chan bool, 1)
				go func() {
					if <-resultChan {
						tui.RestartForConfigChange(context.Background())
					}
				}()
				cmds = append(cmds, func() tea.Msg {
					return tui.ShowConfirmDialogMsg{
						Title:      "Restart Required",
						Question:   "Refresh rate changed. You have unsaved changes — restart now to apply it, or keep editing and it'll apply next session?",
						DefaultYes: false,
						ResultChan: resultChan,
					}
				})
			}
		}

		return tea.Batch(cmds...)()
	}
}

// anyTabChanged reports whether any tab's staged settings differ from the
// saved ones, so Apply has something to save.
func (s *DisplayOptionsScreen) anyTabChanged() bool {
	for _, ct := range config.ConnTypes {
		if s.tabChanged(ct) {
			return true
		}
	}
	return false
}

// tabChanged reports whether connType's staged settings differ from the
// saved ones.
func (s *DisplayOptionsScreen) tabChanged(connType string) bool {
	return !reflect.DeepEqual(s.config.Appearance.ForConnType(connType), s.baseConfig.Appearance.ForConnType(connType))
}

// refreshRateNotice explains when connType's saved refresh rate change
// takes effect.
func refreshRateNotice(connType string) string {
	switch connType {
	case "web":
		return "The Web Server refresh rate applies to web sessions started from now on. To use it in an open browser session, use the gear menu's Apply/Restart, or reload the page."
	case "ssh":
		return "The SSH Server refresh rate applies the next time you connect through the SSH server."
	default:
		return "The Local refresh rate applies the next time DS2 is started in a terminal."
	}
}

// themeChanged reports whether the shown tab's theme has an unapplied
// change.
func (s *DisplayOptionsScreen) themeChanged() bool {
	return s.config.Appearance.ForConnType(s.editType).Theme != s.baseConfig.Appearance.ForConnType(s.editType).Theme
}

// appearanceFieldChanged reports whether the shown tab's config.Appearance
// field has an unapplied change.
func (s *DisplayOptionsScreen) appearanceFieldChanged(field string) bool {
	if field == "" {
		return false
	}
	staged := reflect.ValueOf(s.config.Appearance.ForConnType(s.editType)).FieldByName(field)
	base := reflect.ValueOf(s.baseConfig.Appearance.ForConnType(s.editType)).FieldByName(field)
	return staged.IsValid() && !reflect.DeepEqual(staged.Interface(), base.Interface())
}

// savedSetting returns the shown tab's saved value of the string setting
// whose config key is key (e.g. "checkbox_brackets"), lowercased.
func (s *DisplayOptionsScreen) savedSetting(key string) string {
	v := reflect.ValueOf(s.baseConfig.Appearance.ForConnType(s.editType))
	for i := range v.NumField() {
		if tag, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("toml"), ","); tag == key && v.Field(i).Kind() == reflect.String {
			return strings.ToLower(v.Field(i).String())
		}
	}
	return ""
}

// savedIndex returns saved's position in values, or fallback when absent.
func savedIndex(values []string, saved string, fallback int) int {
	for i, v := range values {
		if v == saved {
			return i
		}
	}
	return fallback
}

// markSavedTheme points the theme list's saved radio at the shown tab's
// saved theme, or at none when the list doesn't show it.
func (s *DisplayOptionsScreen) markSavedTheme() {
	saved := s.baseConfig.Appearance.ForConnType(s.editType).Theme
	idx := -1
	for i, it := range s.themeMenu.GetItems() {
		if !it.IsSeparator && itemConfigValue(it) == saved {
			idx = i
			break
		}
	}
	s.themeMenu.SetSavedRadio(idx)
}

// themeListItems returns the theme list grouped by source (see
// groupedItems), with selected checked, narrowed by the Find box while it
// shows.
func (s *DisplayOptionsScreen) themeListItems(selected string) []displayengine.MenuItem {
	var bundledThemes, userThemes, otherThemes []displayengine.MenuItem
	foundCurrent := false
	s.themeFound = 0
	var matches func(fields ...string) bool
	if s.themeFindShown && s.themeQuery != "" {
		matches = commands.WordMatcher(s.themeQuery, s.themePartial)
	}
	for _, t := range s.themes {
		if matches != nil && !matches(t.Name, t.Description, t.Author) ||
			s.themeVariant != "" && t.Variant != s.themeVariant || s.themeHues != "" && t.Hues != s.themeHues ||
			len(s.themeHueColors) > 0 && !slices.ContainsFunc(s.themeHueColors, func(c string) bool { return slices.Contains(t.BaseColors, c) }) ||
			s.themeSource != "" && t.IsUserTheme != (s.themeSource == themeSourceUser) {
			if selected == t.ConfigValue {
				foundCurrent = true
			}
			continue
		}
		// Theme files are outside text, never read for style tags.
		desc := console.Literal(t.Description)
		if t.Author != "" {
			desc += fmt.Sprintf(" [by %s]", console.Literal(t.Author))
		}
		descTag := "{{|ItemList|}}"
		if t.IsUserTheme {
			descTag = "{{|ItemListUserDefined|}}"
		}
		checked := selected == t.ConfigValue
		if checked {
			foundCurrent = true
		}
		s.themeFound++
		item := displayengine.MenuItem{
			Tag:           console.Literal(t.Name),
			Desc:          descTag + desc,
			Help:          desc,
			IsRadioButton: true,
			Selectable:    true,
			Checked:       checked,
			IsInvalid:     t.IsInvalid,
			IsUserDefined: t.IsUserTheme,
			Metadata:      map[string]string{"config_value": t.ConfigValue},
		}
		if t.IsUserTheme {
			userThemes = append(userThemes, item)
		} else {
			bundledThemes = append(bundledThemes, item)
		}
	}
	// file: themes point outside the themes folder and are never part of
	// s.themes (theme.List only enumerates embedded and user: themes), so
	// foundCurrent is never true for one -- check the file directly instead
	// of treating "not in the list" as "missing".
	if !foundCurrent && strings.HasPrefix(selected, "file:") {
		if _, err := os.Stat(strings.TrimPrefix(selected, "file:")); err == nil {
			otherThemes = append(otherThemes, displayengine.MenuItem{
				Tag:           "file:" + theme.ThemeDisplayName(selected),
				Desc:          "{{|ItemListUserDefined|}}External theme file",
				Help:          "Theme loaded directly from a file outside the themes folder.",
				IsRadioButton: true,
				Selectable:    true,
				Checked:       true,
				IsUserDefined: true,
				Metadata:      map[string]string{"config_value": selected},
			})
			foundCurrent = true
		}
	}
	// If the configured theme still doesn't match anything (its file was
	// removed, or it's a user:/embedded reference no longer on disk),
	// prepend a placeholder so the user can see what is active and
	// optionally switch away from it.
	if !foundCurrent && selected != "" {
		shortURI := selected
		if strings.HasPrefix(selected, "file:") {
			shortURI = "file:" + theme.ThemeDisplayName(selected)
		}
		displayName := "(missing) " + console.Literal(shortURI)
		otherThemes = append(otherThemes, displayengine.MenuItem{
			Tag:           displayName,
			Desc:          "{{|ItemListUserDefined|}}Source file not found — using cached version",
			Help:          "Theme source file is missing. The cached version remains active until you choose another theme.",
			IsRadioButton: true,
			Selectable:    true,
			Checked:       true,
			IsUserDefined: true,
			Metadata:      map[string]string{"config_value": selected},
		})
	}
	items := groupedItems([]listGroup{
		{Label: "Current", Items: otherThemes},
		{Label: "Bundled", Items: bundledThemes},
		{Label: "User", Items: userThemes},
	})
	if matches != nil && len(bundledThemes)+len(userThemes) == 0 {
		items = append(items, displayengine.MenuItem{Tag: "No matching themes", IsSeparator: true})
	}
	return items
}

// markThemeList marks the saved theme's row changed while another theme is
// staged.
func (s *DisplayOptionsScreen) markThemeList() {
	if s.themeMenu == nil {
		return
	}
	saved := s.baseConfig.Appearance.ForConnType(s.editType).Theme
	changed := s.themeChanged()
	items := s.themeMenu.GetItems()
	dirty := false
	for i := range items {
		c := changed && !items[i].IsSeparator && itemConfigValue(items[i]) == saved
		if items[i].Changed != c {
			items[i].Changed, dirty = c, true
		}
	}
	if dirty {
		cursor := s.themeMenu.Index()
		s.themeMenu.SetItems(items)
		s.themeMenu.Select(cursor)
	}
}

// refreshChangeMarkers updates every list's changed markers from the
// staged and saved configs.
func (s *DisplayOptionsScreen) refreshChangeMarkers() {
	if s.optionsMenu != nil {
		s.syncOptionsMenu()
	}
	s.markThemeList()
	s.syncTintMenus()
}

// optionsChanged reports whether any of the shown tab's other settings has
// an unapplied change.
func (s *DisplayOptionsScreen) optionsChanged() bool {
	staged := s.config.Appearance.ForConnType(s.editType)
	base := s.baseConfig.Appearance.ForConnType(s.editType)
	staged.Theme, base.Theme = "", ""
	staged.AnsiColors, base.AnsiColors = config.AnsiColors{}, config.AnsiColors{}
	return !reflect.DeepEqual(staged, base)
}

// confirmBack leaves the screen, first asking to discard any tab's
// unapplied changes.
func (s *DisplayOptionsScreen) confirmBack() tea.Cmd {
	changed := false
	for _, ct := range config.ConnTypes {
		changed = changed || s.tabChanged(ct)
	}
	if !changed {
		return func() tea.Msg { return displayOptionsLeaveMsg{} }
	}
	return func() tea.Msg {
		if !tui.Confirm("Unapplied Changes", "Discard the unapplied appearance changes?", false) {
			return nil
		}
		return displayOptionsLeaveMsg{}
	}
}

// resetTabMsg discards the shown tab's staged changes (see resetTab).
type resetTabMsg struct{}

// handleReset asks Update to discard the shown tab's staged changes.
func (s *DisplayOptionsScreen) handleReset() tea.Cmd {
	return func() tea.Msg { return resetTabMsg{} }
}

// resetTab reverts the shown tab's staged settings to baseConfig (the
// settings as of the last Apply, or as loaded on screen entry); other tabs
// keep theirs. The lists update in place, like a list's own reset. The live
// program never used the staged settings, so nothing outside the preview
// needs restyling.
func (s *DisplayOptionsScreen) resetTab() {
	*s.config.Appearance.Ptr(s.editType) = s.baseConfig.Appearance.ForConnType(s.editType)
	s.currentTheme = s.baseConfig.Appearance.ForConnType(s.editType).Theme
	loadDefaults := s.loadThemeDefaults
	s.loadThemeDefaults = false
	s.applyPreview(s.currentTheme)
	s.loadThemeDefaults = loadDefaults
	s.syncThemeList()
	s.syncTintMenus()
	s.refreshPreviewTint()
	if s.outerMenu != nil {
		s.outerMenu.ClearProcessingState()
		s.outerMenu.InvalidateCache()
	}
}

func (s *DisplayOptionsScreen) MenuName() string {
	return "appearance"
}

func (s *DisplayOptionsScreen) IsDestructive() bool {
	return false
}

func (s *DisplayOptionsScreen) FocusTitleBar() {
	if s.outerMenu != nil {
		s.outerMenu.FocusTitleBar()
	}
}

func (s *DisplayOptionsScreen) BlurTitleBar() {
	if s.outerMenu != nil {
		s.outerMenu.BlurTitleBar()
	}
}

func (s *DisplayOptionsScreen) TitleBarFocused() bool {
	return s.outerMenu != nil && s.outerMenu.TitleBarFocused()
}

func (s *DisplayOptionsScreen) Init() tea.Cmd {
	return tea.Batch(s.themeMenu.Init(), s.tintMenu.Init(), s.optionsMenu.Init(), displayengine.SinputSectionInit())
}

func (s *DisplayOptionsScreen) AdvanceSpinners(now time.Time) bool {
	a := s.themeMenu.AdvanceSpinners(now)
	b := s.optionsMenu.AdvanceSpinners(now)
	c := s.tintMenu.AdvanceSpinners(now)
	d := s.outerMenu != nil && s.outerMenu.AdvanceSpinners(now)
	return a || b || c || d
}
