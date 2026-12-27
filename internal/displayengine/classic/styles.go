package classic

import (
	"image/color"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// GetMenuItemID returns a unique ID for a menu item
func GetMenuItemID(menuID string, index int) string {
	return "item-" + menuID + "-" + strconv.Itoa(index)
}

// ParseMenuItemIndex parses a menu item ID of the form "item-<menuID>-<index>"
// and returns the index. Returns (0, false) if the id does not match.
func ParseMenuItemIndex(id, menuID string) (int, bool) {
	prefix := "item-" + menuID + "-"
	if !strings.HasPrefix(id, prefix) {
		return 0, false
	}
	idx, err := strconv.Atoi(strings.TrimPrefix(id, prefix))
	if err != nil {
		return 0, false
	}
	return idx, true
}

// HitRegion represents a clickable area for mouse hit testing
type HitRegion struct {
	ID     string
	X, Y   int
	Width  int
	Height int
	ZOrder int // Higher values are checked first (on top)
	Label  string
	Help   *HelpContext
	// RightClick marks a region whose owner handles right-clicks itself (a
	// row's or an input's own menu, a context menu's rows); a right-click
	// anywhere else opens the global context menu and never reaches the
	// region's owner.
	RightClick bool
	// Spin, when set, makes the region's item spin while the context menu
	// or help opened from it is up; its owner stops it when they close.
	Spin func()
	// Focused marks the region of the item holding the keyboard focus, the
	// one F1 or the context menu key opens help or a menu for.
	Focused bool
	// HelpFunc, when set, gives the help for what the region shows, as F1
	// gives it with that focused, without moving the focus; it's called
	// only when help is wanted. It wins over Help.
	HelpFunc func() *HelpContext
}

// HelpFor returns r's help: HelpFunc's, else Help.
func (r *HitRegion) HelpFor() *HelpContext {
	if r.HelpFunc != nil {
		if h := r.HelpFunc(); h != nil {
			return h
		}
	}
	return r.Help
}

// HitRegionProvider is implemented by components that have clickable areas
type HitRegionProvider interface {
	GetHitRegions(offsetX, offsetY int) []HitRegion
}

// HitRegions is a slice of HitRegion that can be sorted by ZOrder
type HitRegions []HitRegion

// FindHit returns the topmost region containing the point, or nil
func (regions HitRegions) FindHit(x, y int) *HitRegion {
	// Check in reverse order (higher ZOrder regions are at the end after sorting)
	for i := len(regions) - 1; i >= 0; i-- {
		r := &regions[i]
		if x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height {
			return r
		}
	}
	return nil
}

// LinkHitPrefix starts the ID of every hyperlink hit region ("link:<URL>").
const LinkHitPrefix = "link:"

// FindHitUnderLinks returns the topmost non-hyperlink region containing the
// point, or nil. Right-clicks use it so a link inside a row opens the row's
// context menu.
func (regions HitRegions) FindHitUnderLinks(x, y int) *HitRegion {
	for i := len(regions) - 1; i >= 0; i-- {
		r := &regions[i]
		if strings.HasPrefix(r.ID, LinkHitPrefix) {
			continue
		}
		if x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height {
			return r
		}
	}
	return nil
}

// hyperlinkRegex matches an OSC 8 hyperlink span: \x1b]8;[params];[url]\a[content]\x1b]8;;\a
// Both \x07 (BEL) and \x1b\\ (ST) terminators are supported. Used by
// ScanForHyperlinks (hit-region detection), which needs the paired
// url/content capture groups.
var hyperlinkRegex = regexp.MustCompile(`\x1b\]8;.*?;(.*?)(?:\x07|\x1b\\)(.*?)\x1b\]8;;(?:\x07|\x1b\\)`)

// osc8MarkerRegex matches a single OSC 8 marker (open or close) independent
// of pairing. Unlike hyperlinkRegex, which matches a whole open-content-close
// span and so breaks on nested hyperlinks (e.g. an image inside a link --
// the inner close consumes the outer's closer too, leaving the outer's open
// marker stranded), this removes every marker on its own regardless of
// nesting depth, since StripHyperlinks only needs the markers gone, not to
// correlate which open belongs to which close.
var osc8MarkerRegex = regexp.MustCompile(`\x1b\]8;[^\x07\x1b]*(?:\x07|\x1b\\)`)

// StripHyperlinks removes OSC 8 hyperlink markers from rendered text while
// keeping the visible content and its own styling intact -- a file:// link
// only resolves on the machine DS2 itself runs on, so it's meaningless for
// SSH and web sessions (unlike an https:// docs link, there's no useful
// fallback since the remote machine doesn't have the file). Call for any
// non-local session before displaying such text.
func StripHyperlinks(rendered string) string {
	return osc8MarkerRegex.ReplaceAllString(rendered, "")
}

// ScanForHyperlinks scans a rendered string for OSC 8 hyperlinks and returns hit regions for them.
// offsetX and offsetY are the absolute screen coordinates of the top-left of the rendered block.
// Z is the base ZOrder for the new regions.
func ScanForHyperlinks(rendered string, offsetX, offsetY, baseZ int) []HitRegion {
	var regions []HitRegion
	lines := strings.Split(rendered, "\n")

	for y, line := range lines {
		matches := hyperlinkRegex.FindAllStringSubmatchIndex(line, -1)
		for _, match := range matches {
			if len(match) < 6 {
				continue
			}
			url := line[match[2]:match[3]]
			content := line[match[4]:match[5]]

			prefix := line[:match[0]]
			// Use lipgloss.Width on prefix to get the visual X offset.
			// Lipgloss internally handles stripping ANSI for width calculation.
			visualX := lipgloss.Width(prefix)
			visualW := lipgloss.Width(content)

			regions = append(regions, HitRegion{
				ID:     LinkHitPrefix + url,
				X:      offsetX + visualX,
				Y:      offsetY + y,
				Width:  visualW,
				Height: 1,
				ZOrder: baseZ + 50, // Top priority
				Label:  "Link: " + url,
			})
		}
	}
	return regions
}

// Z-Level constants for layering (used for rendering and hit region ordering)
const (
	ZBackdrop = 0
	ZHeader   = 2
	ZHelpline = 4
	ZScreen   = 10
	ZPanel    = 20
	ZDialog   = 30

	ZModalBaseOffset = 100 // Z gap above the highest screen layer for the first modal
	ZModalStackStep  = 100 // Additional Z gap for each subsequent stacked modal
)

// Global Layer IDs for hit testing
const (
	IDPanel           = "panel"
	IDPanelToggle     = "panel_toggle"
	IDPanelResize     = "panel_resize"
	IDPanelViewport   = "panel_viewport"
	IDConsoleInput    = "console_input"
	IDConsoleInputBox = "console_input_box" // the console Command box's input section
	IDAppVersion      = "app_version"
	IDTmplVersion     = "tmpl_version"

	// Status bar
	IDStatusBar = "status_bar"

	// Display Options IDs
	IDThemePanel     = "theme_panel"
	IDOptionsPanel   = "options_panel"
	IDOverridePanel  = "ansi_overrides_panel"
	IDTintPanel      = "tint_schemes_panel"
	IDButtonPanel    = "button_panel"
	IDListPanel      = "list_panel"
	IDSaveButton     = "save_button"
	IDRefreshButton  = "refresh_button"
	IDApplyButton    = "apply_button"
	IDResetButton    = "reset_button"
	IDBackButton     = "back_button"
	IDExitButton     = "exit_button"
	IDHeaderFlags    = "header_flags"
	IDHeaderHostname = "header_hostname"
	IDHeaderSettings = "header_settings"
	IDHeaderTitle    = "header_title"
	IDHelpline       = "helpline"

	// INS/OVR mode toggle hit region ID
	IDInsOvr = "ins_ovr"

	// Title bar widget IDs (suffix appended to menu ID)
	IDTitleWidgetRefresh    = "title_widget_refresh"
	IDTitleWidgetReset      = "title_widget_reset"
	IDTitleWidgetHelp       = "title_widget_help"
	IDTitleWidgetClose      = "title_widget_close"
	IDTitleWidgetMaximize   = "title_widget_maximize"
	IDTitleWidgetSideBySide = "title_widget_sidebyside"
	IDTitleWidgetStacked    = "title_widget_stacked"

	// Panel resize widget IDs
	IDPanelResizeUp = "panel_resize_up"
	IDPanelResizeDn = "panel_resize_dn"
)

// Styles holds all lipgloss styles derived from the theme
type Styles struct {
	// Screen
	Screen lipgloss.Style

	// Dialog
	Dialog               lipgloss.Style
	ContentBackground    lipgloss.Style
	DialogTitle          lipgloss.Style
	SubmenuTitle         lipgloss.Style
	SubmenuTitleFocused  lipgloss.Style
	SubmenuTitleDisabled lipgloss.Style
	LargeTitleArea       lipgloss.Style

	// Borders
	Border               lipgloss.Border
	BorderColor          color.Color
	Border2Color         color.Color
	BorderDisabledColor  color.Color
	Border2DisabledColor color.Color
	BorderFlags          semstyle.StyleFlags
	Border2Flags         semstyle.StyleFlags
	BorderDisabledFlags  semstyle.StyleFlags
	Border2DisabledFlags semstyle.StyleFlags

	// Shadow
	Shadow      lipgloss.Style
	ShadowColor color.Color

	// Buttons
	ButtonActive       lipgloss.Style
	ButtonInactive     lipgloss.Style
	ButtonSpinner      lipgloss.Style // Spinner flanking flat button label when processing
	LargeButtonSpinner lipgloss.Style // Spinner at edges of bordered button when processing

	// Title bar icon widgets
	IconFocused          lipgloss.Style
	IconPressed          lipgloss.Style
	IconInactive         lipgloss.Style
	IconHelpInactive     lipgloss.Style
	IconRefreshInactive  lipgloss.Style
	IconExitInactive     lipgloss.Style
	IconResizeUpInactive lipgloss.Style
	IconResizeDnInactive lipgloss.Style
	ButtonKeyActive      lipgloss.Style
	ButtonKeyInactive    lipgloss.Style

	// List items
	ItemNormal  lipgloss.Style
	ItemFocused lipgloss.Style

	// Tags (menu item labels)
	TagNormal     lipgloss.Style
	TagFocused    lipgloss.Style
	TagKey        lipgloss.Style // First letter highlight
	TagKeyFocused lipgloss.Style
	// PositionIndicator draws a scrolled box's position (its scroll percent).
	PositionIndicator lipgloss.Style
	TagSpinner        lipgloss.Style // Spinner flanking the tag when processing

	// Header
	StatusBar        lipgloss.Style
	StatusBarBorder  lipgloss.Style
	StatusBarFocused lipgloss.Style

	// Help line
	HelpLine lipgloss.Style

	// Separator
	SepChar string

	// Settings
	LineCharacters     bool
	DrawBorders        bool
	LargeButtons       bool
	LargeTitleBars     bool
	DialogTitleAlign   string
	SubmenuTitleAlign  string
	PanelTitleAlign    string
	CheckboxBrackets   string
	RadioBrackets      string
	MenuBrackets       bool
	LineNumberBrackets bool
	Spinner            bool

	// Option value (dropdown/inline value in flow menus)
	OptionValueFocused lipgloss.Style

	// Semantic styles derived from theme tags
	StatusSuccess lipgloss.Style
	StatusWarn    lipgloss.Style
	Console       lipgloss.Style

	// Panel title color
	PanelTitleColor color.Color
}

// StyleContext is what a dialog or a box is drawn with: the Styles, and what's its own.
type StyleContext struct {
	Styles

	Type DialogType
	// The kinds of border besides the usual one. A DialogTypeConfirm has an angled one
	// unless SquareBorder is set.
	AngledBorder, SquareBorder bool
	BlockBorder                bool // solid blocks, whatever the others say

	DrawShadow  bool
	ShadowLevel int
}

// builtStyles has the Styles of each StylesKey, as a style's colors are those of the
// theme and tint it was made with.
var builtStyles = &theme.Cache[StylesKey, Styles]{}

// GetStyles returns the styles for the rendering going on.
func GetStyles() Styles {
	return builtStyles.Get(ActiveStylesKey(), func() Styles { return buildStyles(ActiveAppearance()) })
}

// WithDisabledBorders returns c with its borders in the disabled colors
// and flags, as a disabled section or button draws them.
func (c StyleContext) WithDisabledBorders() StyleContext {
	c.BorderColor = c.BorderDisabledColor
	c.Border2Color = c.Border2DisabledColor
	c.BorderFlags = c.BorderDisabledFlags
	c.Border2Flags = c.Border2DisabledFlags
	return c
}

// GetActiveContext returns the context for the rendering going on.
func GetActiveContext() StyleContext {
	return newStyleContext(GetStyles(), ActiveAppearance())
}

// AppearanceContext returns the context that a's settings give with the theme and tint
// of the rendering going on.
func AppearanceContext(a config.Appearance) StyleContext {
	return newStyleContext(buildStyles(a), a)
}

func newStyleContext(styles Styles, a config.Appearance) StyleContext {
	return StyleContext{Styles: styles, Type: DialogTypeInfo, DrawShadow: a.Shadow, ShadowLevel: a.ShadowLevel}
}

// AsciiBorder defines a simple ASCII-only border for terminals without Unicode support
var AsciiBorder = lipgloss.Border{
	Top:         "-",
	Bottom:      "-",
	Left:        "|",
	Right:       "|",
	TopLeft:     "+",
	TopRight:    "+",
	BottomLeft:  "+",
	BottomRight: "+",
}

// RoundedAsciiBorder defines a softer ASCII border with rounded appearance for buttons
var RoundedAsciiBorder = lipgloss.Border{
	Top:         "-",
	Bottom:      "-",
	Left:        "|",
	Right:       "|",
	TopLeft:     ".",
	TopRight:    ".",
	BottomLeft:  "'",
	BottomRight: "'",
}

// thickAsciiBorder simulates a thick border using ASCII characters (#===# style)
var thickAsciiBorder = lipgloss.Border{
	Top:         "=",
	Bottom:      "=",
	Left:        "H",
	Right:       "H",
	TopLeft:     "#",
	TopRight:    "#",
	BottomLeft:  "#",
	BottomRight: "#",
}

// RoundedThickAsciiBorder simulates a thick border with rounded corners (.===H===. style)
var RoundedThickAsciiBorder = lipgloss.Border{
	Top:         "=",
	Bottom:      "=",
	Left:        "H",
	Right:       "H",
	TopLeft:     ".",
	TopRight:    ".",
	BottomLeft:  "'",
	BottomRight: "'",
}

// ThickRoundedBorder defines a thick border with rounded corners (━┃╭╮ style)
var ThickRoundedBorder = lipgloss.Border{
	Top:         "━",
	Bottom:      "━",
	Left:        "┃",
	Right:       "┃",
	TopLeft:     "╭",
	TopRight:    "╮",
	BottomLeft:  "╰",
	BottomRight: "╯",
}

// roundedBorder returns the border with round corners, for what has the focus if heavy is
// set.
func roundedBorder(lineCharacters, heavy bool) lipgloss.Border {
	switch {
	case lineCharacters && heavy:
		return ThickRoundedBorder
	case lineCharacters:
		return lipgloss.RoundedBorder()
	case heavy:
		return RoundedThickAsciiBorder
	}
	return RoundedAsciiBorder
}

// SlantedAsciiBorder defines a beveled ASCII border with slanted corners
var SlantedAsciiBorder = lipgloss.Border{
	Top:         "-",
	Bottom:      "-",
	Left:        "|",
	Right:       "|",
	TopLeft:     "/",
	TopRight:    "\\",
	BottomLeft:  "\\",
	BottomRight: "/",
}

// SlantedBorder defines a beveled border with slanted corners (Unicode)
var SlantedBorder = lipgloss.Border{
	Top:         "─",
	Bottom:      "─",
	Left:        "│",
	Right:       "│",
	TopLeft:     "◢",
	TopRight:    "◣",
	BottomLeft:  "◥",
	BottomRight: "◤",
}

// SlantedThickBorder defines a thick beveled border with slanted corners (Unicode)
var SlantedThickBorder = lipgloss.Border{
	Top:         "━",
	Bottom:      "━",
	Left:        "┃",
	Right:       "┃",
	TopLeft:     "◢",
	TopRight:    "◣",
	BottomLeft:  "◥",
	BottomRight: "◤",
}

// SlantedThickAsciiBorder defines a thick beveled ASCII border with slanted corners
var SlantedThickAsciiBorder = lipgloss.Border{
	Top:         "=",
	Bottom:      "=",
	Left:        "H",
	Right:       "H",
	TopLeft:     "/",
	TopRight:    "\\",
	BottomLeft:  "\\",
	BottomRight: "/",
}

// currentConfig is the settings everything's drawn with (see InitStyles).
var (
	configMu      sync.Mutex
	currentConfig config.AppConfig
)

// CurrentConfig returns the settings that everything's drawn with.
func CurrentConfig() config.AppConfig {
	configMu.Lock()
	defer configMu.Unlock()
	return currentConfig
}

// hasHardResetField reports whether tagName's raw fg:bg:flags code has an
// explicit "~" in the given field index (0 = fg, 1 = bg) -- semstyle's
// "defer entirely to the real terminal" marker. A lipgloss.NoColor{} alone
// can't distinguish that deliberate choice from a theme simply never
// specifying a color there (both resolve to the same zero value), so
// styleWithFallback consults the raw code directly instead.
func hasHardResetField(tagName string, field int) bool {
	parts := strings.Split(semstyle.GetRawTagCode(tagName), ":")
	return field < len(parts) && parts[field] == "~"
}

// styleWithFallback returns tagName's style, with fallback's colors where it has none. A
// color the theme resets on purpose ("~") stays unset.
func styleWithFallback(tagName string, fallback lipgloss.Style) lipgloss.Style {
	style := SemanticRawStyle(tagName)
	if _, noBG := style.GetBackground().(lipgloss.NoColor); noBG && !hasHardResetField(tagName, 1) {
		style = style.Background(fallback.GetBackground())
	}
	if _, noFG := style.GetForeground().(lipgloss.NoColor); noFG && !hasHardResetField(tagName, 0) {
		style = style.Foreground(fallback.GetForeground())
	}
	return style
}

// InitStyles makes cfg the settings that everything's drawn with.
func InitStyles(cfg config.AppConfig) {
	configMu.Lock()
	currentConfig = cfg
	configMu.Unlock()
	theme.StylesChanged()
}

// StylesKey identifies the settings, theme and tint that something was rendered with.
// It holds for as long as ActiveStylesKey returns the same.
type StylesKey struct {
	ConnType   string
	Scope      theme.Scope
	Generation uint64
}

// ActiveStylesKey returns the key of the rendering going on.
func ActiveStylesKey() StylesKey {
	return StylesKey{ConnType: console.ActiveConnType(), Scope: theme.ActiveScope(), Generation: theme.Generation()}
}

// ActiveAppearance returns the rendering connType's Appearance (see
// console.ActiveConnType).
func ActiveAppearance() config.Appearance {
	return CurrentConfig().Appearance.ForConnType(console.ActiveConnType())
}

// buildStyles resolves every Styles field from a and whichever theme
// prefix and tint are active right now.
func buildStyles(a config.Appearance) Styles {
	var s Styles

	// Store LineCharacters setting for later use
	s.LineCharacters = a.LineCharacters
	s.DrawBorders = a.Borders
	s.LargeButtons = a.LargeButtons
	s.LargeTitleBars = a.LargeTitleBars

	// Border style based on LineCharacters setting
	if a.LineCharacters {
		s.Border = lipgloss.RoundedBorder()
		s.SepChar = "─"
	} else {
		s.Border = AsciiBorder
		s.SepChar = "-"
	}

	// Screen background
	s.Screen = SemanticRawStyle("Screen")

	// Dialog
	s.Dialog = SemanticRawStyle("Dialog")
	s.ContentBackground = s.Dialog

	s.DialogTitle = SemanticRawStyle("Title")

	border, border2 := BorderTags(a.BorderColor)
	s.BorderColor = SemanticRawStyle(border).GetForeground()
	s.Border2Color = SemanticRawStyle(border2).GetForeground()
	s.BorderFlags = semstyle.CodeToFlags(semstyle.GetRawTagCode(border))
	s.Border2Flags = semstyle.CodeToFlags(semstyle.GetRawTagCode(border2))

	disabled, flags := ResolveDisabledStyle(border)
	disabled2, flags2 := ResolveDisabledStyle(border2)
	s.BorderDisabledColor, s.BorderDisabledFlags = disabled.GetForeground(), flags
	s.Border2DisabledColor, s.Border2DisabledFlags = disabled2.GetForeground(), flags2

	// Shadow defines the shadow color and any attributes (e.g. dim, bold) for shade characters.
	shadowDef := SemanticRawStyle("Shadow")
	s.ShadowColor = shadowDef.GetForeground()
	if s.ShadowColor == (lipgloss.NoColor{}) {
		s.ShadowColor = shadowDef.GetBackground()
	}
	s.Shadow = shadowDef.UnsetBackground()

	// Buttons (spacing handled at layout level)
	// lipgloss v2 GetBackground() returns NoColor{} (never nil) for unset colors.
	// Use type assertion to detect truly unset colors and fall back to Dialog's.
	s.ButtonActive = styleWithFallback("ButtonActive", s.Dialog)
	s.ButtonInactive = styleWithFallback("ButtonInactive", s.Dialog)

	// Title bar icon widgets
	s.IconFocused = styleWithFallback("IconFocused", s.Dialog)
	s.IconPressed = styleWithFallback("IconPressed", s.Dialog)
	s.IconInactive = styleWithFallback("IconInactive", s.Dialog)
	s.IconHelpInactive = styleWithFallback("IconHelpInactive", s.Dialog)
	s.IconRefreshInactive = styleWithFallback("IconRefreshInactive", s.Dialog)
	s.IconExitInactive = styleWithFallback("IconExitInactive", s.Dialog)
	s.IconResizeUpInactive = styleWithFallback("IconResizeUpInactive", s.Dialog)
	s.IconResizeDnInactive = styleWithFallback("IconResizeDnInactive", s.Dialog)
	s.ButtonKeyActive = styleWithFallback("ButtonKeyActive", s.ButtonActive)
	s.ButtonKeyInactive = styleWithFallback("ButtonKeyInactive", s.ButtonInactive)

	// List items
	s.ItemNormal = styleWithFallback("Item", s.Dialog)
	s.ItemFocused = styleWithFallback("ItemFocused", s.Dialog)
	s.OptionValueFocused = styleWithFallback("OptionValueFocused", s.Dialog)

	// Tags
	s.TagNormal = styleWithFallback("Tag", s.Dialog)
	s.TagFocused = styleWithFallback("TagFocused", s.Dialog)
	s.TagKey = styleWithFallback("TagKey", s.Dialog)
	s.TagKeyFocused = styleWithFallback("TagKeyFocused", s.Dialog)
	s.PositionIndicator = styleWithFallback("PositionIndicator", s.Dialog)
	s.TagSpinner = styleWithFallback("TagSpinner", s.Dialog)

	s.ButtonSpinner = styleWithFallback("ButtonSpinner", s.ButtonActive)
	s.LargeButtonSpinner = styleWithFallback("LargeButtonSpinner", s.ButtonActive)

	// Header / Status Bar
	s.StatusBar = SemanticRawStyle("StatusBar")
	s.StatusBarFocused = SemanticRawStyle("StatusBarFocused")
	s.StatusBarBorder = styleWithFallback("StatusBarBorder", s.StatusBar)

	// Help line
	s.HelpLine = SemanticRawStyle("Helpline")

	// Submenu Title
	s.SubmenuTitle = SemanticRawStyle("TitleSubMenu")
	s.SubmenuTitleFocused = SemanticRawStyle("TitleSubMenuFocused")
	// ResolveDisabledStyle, not a plain lookup: themes rarely define an explicit
	// TitleSubMenuDisabled tag, and a bare lookup of a tag the theme never
	// registered resolves to an undefined/generic style instead of falling back
	// to TitleSubMenu with Bold stripped and Dim applied (the same rule every
	// other disabled element uses -- see ResolveDisabledStyle).
	s.SubmenuTitleDisabled, _ = ResolveDisabledStyle("TitleSubMenu")

	// Large Title Bar
	s.LargeTitleArea = SemanticRawStyle("LargeTitleArea")

	// Initialize semantic styles from console color tags (Theme-specific to avoid log interference)
	s.StatusSuccess = SemanticRawStyle("TitleNotice")
	s.StatusWarn = SemanticRawStyle("TitleWarn")
	s.Console = theme.ConsoleSemanticRawStyle("ProgramBox")

	s.PanelTitleColor = SemanticRawStyle("PanelTitle").GetForeground()

	s.DialogTitleAlign = a.DialogTitleAlign
	s.SubmenuTitleAlign = a.SubmenuTitleAlign
	s.PanelTitleAlign = a.PanelTitleAlign
	s.CheckboxBrackets = a.CheckboxBrackets
	s.RadioBrackets = a.RadioBrackets
	s.MenuBrackets = a.MenuBrackets
	s.LineNumberBrackets = a.LineNumberBrackets
	s.Spinner = a.Spinner

	return s
}

// Helper functions for common style operations

// CenterText centers text within a given width.
// It is ANSI-aware: it strips escape codes before measuring to correctly
// handle pre-styled strings.
func CenterText(s string, width int) string {
	textWidth := lipgloss.Width(GetPlainText(s))
	if textWidth >= width {
		return s
	}
	leftPad := (width - textWidth) / 2
	rightPad := width - textWidth - leftPad
	return strutil.Repeat(" ", leftPad) + s + strutil.Repeat(" ", rightPad)
}
