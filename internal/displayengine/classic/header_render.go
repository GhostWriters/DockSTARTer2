package classic

import (
	"fmt"
	"os"
	"sort"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

// HeaderFocus states for interactive elements
type HeaderFocus int

const (
	HeaderFocusNone HeaderFocus = iota
	HeaderFocusApp
	HeaderFocusTmpl
	HeaderFocusFlags
	HeaderFocusHostname // the hostname, for its help; Enter does nothing
	HeaderFocusSettings // the System Menu icon
	HeaderFocusTitle    // the app title, a link to the project site
)

// headerFocusOrder is the status bar's focus stops, left to right.
var headerFocusOrder = []HeaderFocus{HeaderFocusSettings, HeaderFocusHostname, HeaderFocusFlags, HeaderFocusTitle, HeaderFocusApp, HeaderFocusTmpl}

// FirstHeaderFocus is the stop focus lands on entering the status bar.
func FirstHeaderFocus() HeaderFocus { return headerFocusOrder[0] }

// NextHeaderFocus returns the stop after f (step 1) or before it (step -1),
// staying put at either end; from no focus, the first stop.
func NextHeaderFocus(f HeaderFocus, step int) HeaderFocus {
	for i, o := range headerFocusOrder {
		if o == f {
			return headerFocusOrder[min(max(i+step, 0), len(headerFocusOrder)-1)]
		}
	}
	return FirstHeaderFocus()
}

// WebDisplaySettingsEnabled gates Web Display Settings, for web sessions,
// which goes in the Options menu, and so the System Menu, when on. Off for
// now: sip (the web terminal library) has no channel for the server to push
// a live appearance change into an already-open session, so Apply in that
// dialog can no longer reach the browser. The dialog/message plumbing
// (WebDisplayDialog, ShowWebDisplaySettingsMsg) is left in place rather than
// removed, in case a future sip release adds one.
const WebDisplaySettingsEnabled = false

// RefreshHeaderMsg signals the header to re-read flags and other dynamic data
type RefreshHeaderMsg struct{}

// Zone IDs
const (
	ZoneTmplVersion = "header_tmpl_ver"
)

// HeaderModel represents the header bar at the top of the TUI
type HeaderModel struct {
	width    int
	ConnType string

	// Cached values
	hostname string
	flags    []string

	sessionFlags *console.SessionFlags // the session's flags it shows; nil, the process's
	focus        HeaderFocus

	// processing is the item whose dialog is up (HeaderFocusNone: none):
	// it spins, showing where that dialog came from. bound is set once the
	// dialog it opened is shown (see StartProcessing); only then does it
	// spin, and a mark no dialog binds to expires (ExpirePending).
	processing   HeaderFocus
	bound        bool
	started      time.Time
	spinnerFrame int
	lastSpinner  time.Time

	logo        headerLogo
	icon        *LogoArt // the settings icon as a picture, or nil for its text
	optionsOpen bool     // what the icon opened is up; the icon spins
	dividerOn   bool     // the divider after the icon reaches the bottom border, set by ViewString
	lowerBlank  []int    // blank columns at the left of each row below the first, set by ViewString
}

// OptionsOpen reports whether what the icon opened is up, so it spins.
func (m *HeaderModel) OptionsOpen() bool { return m.optionsOpen }

// SetOptionsOpen records whether what the icon opened, the Options menu or
// the flags dialog, is up, reporting whether that changed.
func (m *HeaderModel) SetOptionsOpen(open bool) bool {
	if m.optionsOpen == open {
		return false
	}
	m.optionsOpen = open
	if open {
		m.spinnerFrame = 0
	}
	return true
}

// pendingTimeout is how long a started item waits for its dialog to be
// shown before ExpirePending clears it.
const pendingTimeout = time.Second

// StartProcessing marks item as opening a dialog: it spins (a version's
// brackets, or either side of the flags) from when that dialog is shown
// (BindProcessing) until it closes (StopProcessing).
func (m *HeaderModel) StartProcessing(item HeaderFocus) {
	m.processing, m.bound, m.spinnerFrame, m.started = item, false, 0, time.Now()
}

// ExpirePending clears a started item no dialog bound to within
// pendingTimeout (an action that opened nothing), reporting whether it did.
func (m *HeaderModel) ExpirePending(now time.Time) bool {
	if m.ProcessingPending() && now.Sub(m.started) > pendingTimeout {
		m.StopProcessing()
		return true
	}
	return false
}

// spinning reports whether item shows its spinner: its dialog is up.
func (m HeaderModel) spinning(item HeaderFocus) bool {
	return m.processing == item && m.bound && console.SpinnerEnabled()
}

// ProcessingPending reports whether an item started processing and the
// dialog it opens hasn't been shown yet.
func (m *HeaderModel) ProcessingPending() bool {
	return m.processing != HeaderFocusNone && !m.bound
}

// BindProcessing ties the processing item to the dialog being shown.
func (m *HeaderModel) BindProcessing() { m.bound = true }

// Spinning reports whether item is the processing item and what it opened
// is up, whether or not spinners are drawn.
func (m *HeaderModel) Spinning(item HeaderFocus) bool { return m.processing == item && m.bound }

// ProcessingBound reports whether the processing item's dialog is up.
func (m *HeaderModel) ProcessingBound() bool { return m.processing != HeaderFocusNone && m.bound }

// StopProcessing ends the processing item's spinner.
func (m *HeaderModel) StopProcessing() { m.processing, m.bound = HeaderFocusNone, false }

// AdvanceSpinner moves the processing item's spinner on a frame when its
// interval has passed, reporting whether it did.
func (m *HeaderModel) AdvanceSpinner(now time.Time) bool {
	if !m.ProcessingBound() && !m.optionsOpen || !console.SpinnerEnabled() {
		return false
	}
	fps := time.Duration(console.SpinnerSpeed()) * time.Millisecond
	if fps <= 0 || now.Sub(m.lastSpinner) < fps {
		return false
	}
	m.lastSpinner = now
	frames := console.SpinnerFramesTitleUnicode
	if !GetStyles().LineCharacters {
		frames = console.SpinnerFramesTitleASCII
	}
	m.spinnerFrame = (m.spinnerFrame + 1) % len(frames)
	return true
}

// spinnerSlots returns the status bar spinner's current frames for the
// slots either side of an item: TagSpinner, from a reset.
func (m HeaderModel) spinnerSlots() (left, right string) {
	l, r := console.TitleSpinnerFrames(m.spinnerFrame, GetStyles().LineCharacters)
	return "{{[-]}}{{|TagSpinner|}}" + l + "{{[-]}}", "{{[-]}}{{|TagSpinner|}}" + r + "{{[-]}}"
}

// NewHeaderModel creates a new header model with default values
func NewHeaderModel() *HeaderModel {
	hostname, _ := os.Hostname()

	m := &HeaderModel{
		hostname: hostname,
		focus:    HeaderFocusNone,
	}
	m.SyncFlags()
	return m
}

// Init implements tea.Model
func (m *HeaderModel) Init() tea.Cmd {
	return nil
}

// HeaderUpdateHook handles header interaction messages (clicks, wheel, focus
// cycling) and dispatches app-level actions in response (e.g. opening the
// flags dialog, triggering an app/template update). HeaderModel itself
// only owns rendering/hit-region/focus-state; the reaction to a hit is an
// app-navigation concern that classic can't own directly, so BackdropModel.Update
// delegates to this injectable hook. internal/tui's registerCallbacks() sets
// it to the real implementation at startup; defaults to a no-op passthrough
// so classic still builds/runs standalone (e.g. under future unit tests).
var HeaderUpdateHook func(h *HeaderModel, msg tea.Msg) (tea.Model, tea.Cmd) = func(h *HeaderModel, msg tea.Msg) (tea.Model, tea.Cmd) {
	return h, nil
}

// Update implements tea.Model by delegating to HeaderUpdateHook.
func (m *HeaderModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return HeaderUpdateHook(m, msg)
}

// SetWidth sets the header width
func (m *HeaderModel) SetWidth(width int) {
	m.width = width
}

// SetConnType sets the connection type ("local", "ssh", "web")
func (m *HeaderModel) SetConnType(ct string) {
	m.ConnType = ct
}

// SetSessionFlags makes the header show the session's own flags.
func (m *HeaderModel) SetSessionFlags(f *console.SessionFlags) {
	m.sessionFlags = f
	m.SyncFlags()
}

// SyncFlags re-reads the session's flags into the header's cache, in
// alphabetical order (the flags dialog orders them by use instead).
func (m *HeaderModel) SyncFlags() {
	f := m.sessionFlags
	var flags []string
	if f.Verbose() {
		flags = append(flags, verboseFlagLabel(f.VerboseLevel()))
	}
	if f.Debug() {
		flags = append(flags, "DEBUG")
	}
	if f.Force() {
		flags = append(flags, "FORCE")
	}
	if f.AssumeYes() {
		flags = append(flags, "YES")
	}

	sort.Strings(flags)
	m.flags = flags
}

// SetFocus sets the focus state of the header
func (m *HeaderModel) SetFocus(f HeaderFocus) {
	m.focus = f
}

// GetFocus returns the current focus state
func (m *HeaderModel) GetFocus() HeaderFocus {
	return m.focus
}

// Height returns the number of lines the header currently occupies.
func (m *HeaderModel) Height() int {
	return lipgloss.Height(m.ViewString())
}

// View implements tea.Model
func (m *HeaderModel) View() tea.View {
	return tea.NewView(m.ViewString())
}

// ViewString renders the header as a string (used by backdrop for compositing)
func (m *HeaderModel) ViewString() string {
	styles := GetStyles()

	// A window narrower than the logo shows the name as text.
	m.logo.shown = m.logo.cols > 0 && m.logo.cols <= m.width && ActiveAppearance().Logo != LogoText
	left := m.renderLeft()
	center := m.renderCenter()
	appVer, tmplVer := m.renderVersions()

	leftW := WidthWithoutZones(left)
	centerW := WidthWithoutZones(center)
	appW := WidthWithoutZones(appVer)
	tmplW := WidthWithoutZones(tmplVer)

	// Branding (center) ideal position
	centerX := centerX(m.width, centerW)
	// The logo sits past the title's bracket column.
	titleSlot := lipgloss.Width(bracketGlyphsOpen())
	m.logo.x, m.logo.y = centerX+titleSlot, 0
	m.dividerOn, m.lowerBlank = false, nil

	// 1. Single Line Layout: [Left] [Center] [App] [Tmpl]
	// Requirements:
	// - Left doesn't collide with Center (min 1 space)
	// - Center doesn't collide with Right (min 1 space)
	// - Right fits in terminal
	rightW := appW + tmplW
	fitsLine1 := leftW+1 <= centerX

	if centerX+centerW+1+rightW > m.width {
		fitsLine1 = false
	}

	if fitsLine1 {
		m.dividerOn = true
		left = m.renderLeftWith(true)
		fullLine := left + strutil.Repeat(" ", centerX-leftW) + center + strutil.Repeat(" ", m.width-(centerX+centerW)-rightW) + appVer + tmplVer
		return MaintainBackground(fullLine, styles.HeaderBG)
	}

	// 2. Wrap Stage 1: [Left] [Center] [App] on Line 1, [Tmpl] on Line 2
	fitsStage1 := leftW+1 <= centerX

	if centerX+centerW+1+appW > m.width {
		fitsStage1 = false
	}

	if fitsStage1 {
		// The divider runs down to the bottom border past the right-aligned rows.
		m.lowerBlank = []int{m.width - tmplW}
		m.dividerOn = m.width-tmplW > settingsAreaWidth
		left = m.renderLeftWith(m.dividerOn)
		line1 := left + strutil.Repeat(" ", centerX-leftW) + center + strutil.Repeat(" ", m.width-(centerX+centerW)-appW) + appVer
		line2 := m.dividerGap(m.width-tmplW) + tmplVer
		return MaintainBackground(line1, styles.HeaderBG) + "\n" + MaintainBackground(line2, styles.HeaderBG)
	}

	// 3. Wrap Stage 2: [Left] [Center] on Line 1, [App] on Line 2, [Tmpl] on Line 3
	if leftW+1 <= centerX {
		m.lowerBlank = []int{m.width - appW, m.width - tmplW}
		m.dividerOn = m.width-appW > settingsAreaWidth && m.width-tmplW > settingsAreaWidth
		left = m.renderLeftWith(m.dividerOn)
		line1 := left + strutil.Repeat(" ", centerX-leftW) + center
		line1 = line1 + strutil.Repeat(" ", m.width-WidthWithoutZones(line1))
		line2 := m.dividerGap(m.width-appW) + appVer
		line3 := m.dividerGap(m.width-tmplW) + tmplVer
		return MaintainBackground(line1, styles.HeaderBG) + "\n" +
			MaintainBackground(line2, styles.HeaderBG) + "\n" +
			MaintainBackground(line3, styles.HeaderBG)
	}

	// Fallback: Total Stacked Layout
	m.logo.x, m.logo.y = titleSlot, 1
	m.lowerBlank = []int{0, m.width - appW, m.width - tmplW}
	line1 := left
	if WidthWithoutZones(line1) < m.width {
		line1 += strutil.Repeat(" ", m.width-WidthWithoutZones(line1))
	}
	line2 := center
	if WidthWithoutZones(line2) < m.width {
		line2 += strutil.Repeat(" ", m.width-WidthWithoutZones(line2))
	}
	line3 := strutil.Repeat(" ", m.width-appW) + appVer
	line4 := strutil.Repeat(" ", m.width-tmplW) + tmplVer

	return MaintainBackground(line1, styles.HeaderBG) + "\n" +
		MaintainBackground(line2, styles.HeaderBG) + "\n" +
		MaintainBackground(line3, styles.HeaderBG) + "\n" +
		MaintainBackground(line4, styles.HeaderBG)
}

// centerX returns where the title, w wide, starts on a bar width wide.
func centerX(width, w int) int {
	return max((width-w)/2, 0)
}

// bracketGlyphsOpen returns the active opening menu bracket.
func bracketGlyphsOpen() string {
	l, _ := bracketGlyphs(GetActiveContext())
	return l
}

// SettingsIconWidth is the settings icon's width in columns, as text or picture.
const SettingsIconWidth = 3

// settingsAreaWidth is the icon with a column either side, where its spinner
// turns while the Options menu it opened is up.
const settingsAreaWidth = SettingsIconWidth + 2

// SettingsIconText is the status bar's settings icon as theme-tagged text,
// on the bar's colors so it matches the app title.
func SettingsIconText(lineCharacters bool) string {
	return settingsIconMarkup(lineCharacters, false)
}

// settingsIconMarkup is SettingsIconText, in its focused style if focused.
func settingsIconMarkup(lineCharacters, focused bool) string {
	glyph := settingsWidgetAscii
	if lineCharacters {
		glyph = settingsWidget
	}
	tag := "{{|IconSettingsInactive|}}"
	if focused {
		tag = "{{|IconSettingsFocused|}}"
	}
	return "{{|StatusBar|}}" + tag + "[" + glyph + "]{{[-]}}"
}

// SettingsDividerChars returns the divider after the settings icon and the
// tee where it meets the bar's bottom border, heavy while the bar has focus.
func SettingsDividerChars(lineCharacters, focused bool) (divider, tee string) {
	switch {
	case lineCharacters && focused:
		return "┃", "┻"
	case lineCharacters:
		return "│", "┴"
	case focused:
		return "H", "+"
	default:
		return "|", "+"
	}
}

// SettingsDividerX returns the divider's column in the header, or -1 when it
// can't reach the bottom border: on the stacked layout, or with a version
// row under it.
func (m *HeaderModel) SettingsDividerX() int {
	m.ViewString()
	if !m.dividerOn {
		return -1
	}
	return settingsAreaWidth
}

// rowsFree returns how many rows a click area over columns x to x+w-1
// spans: the first, and each row below it that is blank there.
func (m *HeaderModel) rowsFree(x, w int) int {
	rows := 1
	for _, blank := range m.lowerBlank {
		if x+w > blank {
			break
		}
		rows++
	}
	return rows
}

// dividerGap returns n blank columns of a lower header row, with the divider
// in its column when it is drawn.
func (m *HeaderModel) dividerGap(n int) string {
	if !m.dividerOn || n <= settingsAreaWidth {
		return strutil.Repeat(" ", n)
	}
	styles := GetStyles()
	div, _ := SettingsDividerChars(styles.LineCharacters, m.focus != HeaderFocusNone)
	return strutil.Repeat(" ", settingsAreaWidth) +
		StatusBarBorderStyle().Background(styles.HeaderBG.GetBackground()).Render(div) +
		strutil.Repeat(" ", n-settingsAreaWidth-1)
}

// renderLeft returns the left part with a space in the divider's column.
func (m HeaderModel) renderLeft() string {
	return m.renderLeftWith(false)
}

// renderLeftWith returns the left part; divider puts the border-colored
// divider after the settings icon instead of a space.
func (m HeaderModel) renderLeftWith(divider bool) string {
	styles := GetStyles()
	isFlagsFocused := m.focus == HeaderFocusFlags

	// The hostname and the flags each have a column either side, for their
	// spinner while what they opened is up, else their menu brackets
	// (TagBrackets, from a reset) while they have focus, so nothing moves:
	// the hostname's are the spaces before and after it; the flags' the
	// next space and the first of the gap after them.
	hostL, hostR, hostStyle := " ", " ", "{{|StatusHostname|}}"
	spinL, spinR := " ", ""
	if m.focus == HeaderFocusHostname {
		hostStyle = "{{|StatusBarFocused|}}"
	}
	if m.spinning(HeaderFocusHostname) {
		hostL, hostR = m.spinnerSlots()
	} else if ctx := GetActiveContext(); m.focus == HeaderFocusHostname && ctx.MenuBrackets {
		l, r := bracketGlyphs(ctx)
		hostL, hostR = "{{[-]}}{{|TagBrackets|}}"+l+"{{[-]}}", "{{[-]}}{{|TagBrackets|}}"+r+"{{[-]}}"
	}
	if m.spinning(HeaderFocusFlags) {
		spinL, spinR = m.spinnerSlots()
	} else if ctx := GetActiveContext(); isFlagsFocused && ctx.MenuBrackets {
		l, r := bracketGlyphs(ctx)
		spinL, spinR = "{{[-]}}{{|TagBrackets|}}"+l+"{{[-]}}", "{{[-]}}{{|TagBrackets|}}"+r+"{{[-]}}"
	}

	// 1. Settings icon and the divider, or a space in its column, then a
	// space before the hostname, matching the one after the template
	// version; a picture is drawn over the icon's blank (see
	// BackdropModel.HeaderIcon)
	isIconFocused := m.focus == HeaderFocusSettings
	icon := settingsIconMarkup(styles.LineCharacters, isIconFocused)
	if m.iconShown() {
		icon = strutil.Repeat(" ", SettingsIconWidth)
	}
	// A column either side holds its spinner while what it opened is up,
	// else its menu brackets while it has focus.
	if m.optionsOpen && console.SpinnerEnabled() || m.spinning(HeaderFocusSettings) {
		l, r := m.spinnerSlots()
		icon = l + icon + r
	} else if ctx := GetActiveContext(); isIconFocused && ctx.MenuBrackets {
		l, r := bracketGlyphs(ctx)
		icon = "{{[-]}}{{|TagBrackets|}}" + l + "{{[-]}}" + icon + "{{[-]}}{{|TagBrackets|}}" + r + "{{[-]}}"
	} else {
		icon = " " + icon + " "
	}
	var iconPart string
	if divider {
		div, _ := SettingsDividerChars(styles.LineCharacters, m.focus != HeaderFocusNone)
		iconPart = MaintainBackground(RenderThemeText(icon, styles.HeaderBG), styles.HeaderBG) +
			StatusBarBorderStyle().Background(styles.HeaderBG.GetBackground()).Render(div) +
			MaintainBackground(RenderThemeText(hostL, styles.HeaderBG), styles.HeaderBG)
	} else {
		iconPart = MaintainBackground(RenderThemeText(icon+" "+hostL, styles.HeaderBG), styles.HeaderBG)
	}

	// 2. Hostname and the column after it, then the flags' open column
	leftText := hostStyle + m.hostname + "{{[-]}}" + hostR + spinL

	// 3. Start selection if focused
	if isFlagsFocused {
		leftText += "{{|StatusBarFocused|}}"
	}

	// 4. Open bracket for flags
	if !isFlagsFocused {
		leftText += "{{|StatusFlagsBrackets|}}"
	}
	leftText += "|"

	// 5. Flags content
	if len(m.flags) > 0 {
		for i, flag := range m.flags {
			if i > 0 {
				// Internal separator
				if isFlagsFocused {
					leftText += "|"
				} else {
					leftText += "{{[-]}}{{|StatusFlagsBrackets|}}|{{[-]}}{{|StatusFlags|}}"
				}
			} else if !isFlagsFocused {
				leftText += "{{[-]}}{{|StatusFlags|}}"
			}
			leftText += flag
		}
	}

	// 6. Close bracket for flags
	if !isFlagsFocused {
		leftText += "{{[-]}}{{|StatusFlagsBrackets|}}"
	}
	leftText += "|"

	// 7. Close selection
	leftText += "{{[-]}}" + spinR

	// Translate theme tags and render with lipgloss, using header background as default
	return iconPart + MaintainBackground(RenderThemeText(leftText, styles.HeaderBG), styles.HeaderBG)
}

func (m HeaderModel) renderCenter() string {
	styles := GetStyles()
	// The title is always a hyperlink to the project site, regardless of ConnType --
	// unlike Web Display Settings (moved to the hostname), this has no DS2-internal
	// action of its own to focus/highlight, so it's just styled+linked text.
	style := "StatusName"
	if m.focus == HeaderFocusTitle {
		style = "StatusBarFocused"
	}
	centerText := "{{|" + style + "::::" + projectURL + "|}}" + version.ApplicationName + "{{[-]}}"
	if m.logo.shown {
		// The logo's transparent parts show the blank's background: the bar's, not the name's.
		centerText = "{{|StatusBar::::" + projectURL + "|}}" + strutil.Repeat(" ", m.logo.cols) + "{{[-]}}"
	}
	// A column either side holds its spinner while what it opened is up,
	// else its menu brackets while it has focus.
	ctx := GetActiveContext()
	l, r := bracketGlyphs(ctx)
	slotL, slotR := "{{[-]}}"+strutil.Repeat(" ", lipgloss.Width(l)), "{{[-]}}"+strutil.Repeat(" ", lipgloss.Width(r))
	if m.spinning(HeaderFocusTitle) {
		sl, sr := m.spinnerSlots()
		slotL = sl + strutil.Repeat(" ", lipgloss.Width(l)-1)
		slotR = sr + strutil.Repeat(" ", lipgloss.Width(r)-1)
	} else if m.focus == HeaderFocusTitle && ctx.MenuBrackets {
		slotL, slotR = "{{[-]}}{{|TagBrackets|}}"+l+"{{[-]}}", "{{[-]}}{{|TagBrackets|}}"+r+"{{[-]}}"
	}
	centerText = slotL + centerText + slotR
	return MaintainBackground(RenderThemeText(centerText, styles.HeaderBG), styles.HeaderBG)
}

// renderVersions returns app version and template version as separate strings
func (m HeaderModel) renderVersions() (appText, tmplText string) {
	styles := GetStyles()
	appVer := version.Version
	tmplVer := paths.GetTemplatesVersion()

	// Select update marker glyphs based on line character setting.
	var markerAvailable, markerApplied, markerError string
	if styles.LineCharacters {
		markerAvailable = updateAvailable
		markerApplied = updateApplied
		markerError = updateError
	} else {
		markerAvailable = updateAvailableAscii
		markerApplied = updateAppliedAscii
		markerError = updateErrorAscii
	}

	// format: [StatusIcon][Open][Label]:[ [Version] ][Close], with Open before
	// StatusIcon when there is a marker
	// isApplied — an update was applied externally and a restart is pending.
	// Open and Close are plain columns outside the block holding its spinner
	// while its dialog is up, else the menu brackets (TagBrackets, from a
	// reset) while the block has focus and Menu Brackets is on.
	ctx := GetActiveContext()
	menuOpen, menuClose := bracketGlyphs(ctx)
	renderVersionBlock := func(item HeaderFocus, ver, label string, isAvailable, isError, isApplied, isFocused, isFirst bool) string {
		var text string
		openB, closeB := "[", "]"
		outerOpen := "{{[-]}}" + strutil.Repeat(" ", lipgloss.Width(menuOpen))
		outerClose := "{{[-]}}" + strutil.Repeat(" ", lipgloss.Width(menuClose))
		if m.spinning(item) {
			l, r := m.spinnerSlots()
			outerOpen = l + strutil.Repeat(" ", lipgloss.Width(menuOpen)-1)
			outerClose = r + strutil.Repeat(" ", lipgloss.Width(menuClose)-1)
		} else if isFocused && ctx.MenuBrackets {
			outerOpen = "{{[-]}}{{|TagBrackets|}}" + menuOpen + "{{[-]}}"
			outerClose = "{{[-]}}{{|TagBrackets|}}" + menuClose + "{{[-]}}"
		}

		// 1. The status marker and the bracket column: the bracket hugs the
		// marker when there is one, else the label.
		switch {
		case isError:
			text += outerOpen + "{{|StatusUpdateMarker|}}" + markerError + "{{[-]}}{{|StatusBar|}}"
		case isApplied:
			text += outerOpen + "{{|StatusUpdateMarker|}}" + markerApplied + "{{[-]}}{{|StatusBar|}}"
		case isAvailable:
			text += outerOpen + "{{|StatusUpdateMarker|}}" + markerAvailable + "{{[-]}}{{|StatusBar|}}"
		case isFirst:
			text += " " + outerOpen
		default:
			text += "{{|StatusVersionSpace|}} {{[-]}}{{|StatusBar|}}" + outerOpen
		}

		// 2. Label + open bracket
		if isError || isAvailable || isApplied {
			text += "{{|StatusUpdateBrackets|}}" + label + ":" + openB + "{{[-]}}{{|StatusBar|}}"
		} else {
			text += "{{|StatusVersionBrackets|}}" + label + ":" + openB + "{{[-]}}{{|StatusBar|}}"
		}

		// 3. Version string — append " - Restart Pending" when applied
		displayVer := ver
		if isApplied {
			displayVer = ver + " - Restart Pending"
		}

		// 4. Styled version text
		var verStyled string
		if isFocused {
			verStyled = "{{|StatusVersionFocused|}}" + displayVer + "{{[-]}}{{|StatusBar|}}"
		} else if isError || isAvailable || isApplied {
			verStyled = "{{|StatusUpdate|}}" + displayVer + "{{[-]}}{{|StatusBar|}}"
		} else {
			verStyled = "{{|StatusVersion|}}" + displayVer + "{{[-]}}{{|StatusBar|}}"
		}
		text += verStyled

		// 5. Close bracket
		if isError || isAvailable || isApplied {
			text += "{{|StatusUpdateBrackets|}}" + closeB + "{{[-]}}{{|StatusBar|}}"
		} else {
			text += "{{|StatusVersionBrackets|}}" + closeB + "{{[-]}}{{|StatusBar|}}"
		}
		text += outerClose

		return MaintainBackground(RenderThemeText(text, styles.HeaderBG), styles.HeaderBG)
	}

	appText = renderVersionBlock(HeaderFocusApp, appVer, "A", update.AppUpdateAvailable, update.AppUpdateCheckError, update.RestartPending, m.focus == HeaderFocusApp, true)
	tmplText = renderVersionBlock(HeaderFocusTmpl, tmplVer, "T", update.TmplUpdateAvailable, update.TmplUpdateCheckError, false, m.focus == HeaderFocusTmpl, false)

	return appText, tmplText
}

// headerSpinItems are the status bar items that can spin, by hit region.
var headerSpinItems = map[string]HeaderFocus{
	IDHeaderSettings: HeaderFocusSettings,
	IDHeaderFlags:    HeaderFocusFlags,
	IDHeaderTitle:    HeaderFocusTitle,
	IDAppVersion:     HeaderFocusApp,
	IDTmplVersion:    HeaderFocusTmpl,
	IDHeaderHostname: HeaderFocusHostname,
}

// GetHitRegions returns clickable regions for the header version labels
func (m *HeaderModel) GetHitRegions(offsetX, offsetY int) []HitRegion {
	var regions []HitRegion

	left := m.renderLeft()
	center := m.renderCenter()
	appVer, tmplVer := m.renderVersions()

	leftW := WidthWithoutZones(left)
	centerW := WidthWithoutZones(center)
	appW := WidthWithoutZones(appVer)
	tmplW := WidthWithoutZones(tmplVer)

	iconW := settingsAreaWidth + 2 // the icon, the divider's column and a space
	hostnameW := lipgloss.Width(m.hostname)
	flagsW := leftW - iconW - hostnameW - 2
	m.ViewString() // sets lowerBlank, for click areas over blank rows below

	regions = append(regions, HitRegion{
		ID:     IDHeaderSettings,
		X:      offsetX,
		Y:      offsetY,
		Width:  settingsAreaWidth,
		Height: m.rowsFree(0, settingsAreaWidth),
		ZOrder: ZHeader + 1,
		Label:  version.ApplicationName,
		Help: &HelpContext{
			ScreenName: "System Menu",
			PageTitle:  "Status",
			PageText:   "Opens the Options menu from any screen.",
			ItemTitle:  "System Menu",
			ItemText:   "Click or press Enter to open the Options menu; from a screen it opened, click to go back out. Right-click to go straight to one of its screens; items that can't be used right now are greyed out.",
		},
	})

	regions = append(regions, HitRegion{
		ID:     IDHeaderHostname,
		X:      offsetX + iconW,
		Y:      offsetY,
		Width:  hostnameW,
		Height: m.rowsFree(iconW, hostnameW),
		ZOrder: ZHeader + 1,
		Label:  "Hostname",
		Help: &HelpContext{
			ScreenName: "Hostname",
			PageTitle:  "Status",
			PageText:   "Shows the machine this session runs on.",
			ItemTitle:  "Hostname",
			ItemText:   "The hostname of the machine " + version.ApplicationName + " is running on. Each session shows its own host's name, so you can tell windows on different machines apart.",
		},
	})

	titleX, titleY := centerX(m.width, centerW), 0
	if leftW+1 > titleX {
		titleX, titleY = 0, 1 // the stacked layout
	}
	regions = append(regions, HitRegion{
		ID:     IDHeaderTitle,
		X:      offsetX + titleX,
		Y:      offsetY + titleY,
		Width:  centerW,
		Height: 1,
		ZOrder: ZHeader + 1,
		Label:  version.ApplicationName,
		Help: &HelpContext{
			ScreenName: version.ApplicationName,
			PageTitle:  "Status",
			PageText:   "Links to the " + version.ApplicationName + " site.",
			ItemTitle:  version.ApplicationName,
			ItemText:   "Click or press Enter to open the " + version.ApplicationName + " site.",
		},
	})

	regions = append(regions, HitRegion{
		ID:     IDHeaderFlags,
		X:      offsetX + iconW + hostnameW + 2,
		Y:      offsetY,
		Width:  flagsW,
		Height: m.rowsFree(iconW+hostnameW+2, flagsW),
		ZOrder: ZHeader + 1,
		Label:  "Session Flags",
		Help: &HelpContext{
			ScreenName: "Session Flags",
			PageTitle:  "Status",
			PageText:   "Shows this session's flags (DEBUG, FORCE, VERBOSE, YES).",
			ItemTitle:  "Session Flags",
			ItemText:   "Click or press Enter to open the flags dialog; right-click to toggle them here.",
		},
	})

	centerX := centerX(m.width, centerW)

	rightW := appW + tmplW
	fitsLine1 := leftW+1 <= centerX && centerX+centerW+1+rightW <= m.width

	appItemText := "Click or press Enter to check for and apply app updates."
	if update.RestartPending {
		appItemText = "Click or press Enter to restart with the updated binary."
	}
	appHelp := &HelpContext{
		ScreenName: "App Version",
		PageTitle:  "Update",
		PageText:   "The current version of the DockSTARTer2 application.",
		ItemTitle:  "App Version",
		ItemText:   appItemText,
	}
	tmplHelp := &HelpContext{
		ScreenName: "Template Version",
		PageTitle:  "Update",
		PageText:   "The current version of the application templates (configs).",
		ItemTitle:  "Template Version",
		ItemText:   "Click or press Enter to check for and apply template updates.",
	}

	if fitsLine1 {
		// Line 1: [Left] [Center] [App] [Tmpl]
		appX := m.width - rightW
		tmplX := m.width - tmplW
		regions = append(regions, HitRegion{ID: IDAppVersion, X: offsetX + appX, Y: offsetY, Width: appW, Height: 1, ZOrder: ZHeader + 1, Label: "App Version", Help: appHelp})
		regions = append(regions, HitRegion{ID: IDTmplVersion, X: offsetX + tmplX, Y: offsetY, Width: tmplW, Height: 1, ZOrder: ZHeader + 1, Label: "Template Version", Help: tmplHelp})
	} else {
		fitsStage1 := leftW+1 <= centerX && centerX+centerW+1+appW <= m.width

		if fitsStage1 {
			appX := m.width - appW
			tmplX := m.width - tmplW
			regions = append(regions, HitRegion{ID: IDAppVersion, X: offsetX + appX, Y: offsetY, Width: appW, Height: 1, ZOrder: ZHeader + 1, Label: "App Version", Help: appHelp})
			regions = append(regions, HitRegion{ID: IDTmplVersion, X: offsetX + tmplX, Y: offsetY + 1, Width: tmplW, Height: 1, ZOrder: ZHeader + 1, Label: "Template Version", Help: tmplHelp})
		} else if leftW+1 <= centerX {
			appX := m.width - appW
			tmplX := m.width - tmplW
			regions = append(regions, HitRegion{ID: IDAppVersion, X: offsetX + appX, Y: offsetY + 1, Width: appW, Height: 1, ZOrder: ZHeader + 1, Label: "App Version", Help: appHelp})
			regions = append(regions, HitRegion{ID: IDTmplVersion, X: offsetX + tmplX, Y: offsetY + 2, Width: tmplW, Height: 1, ZOrder: ZHeader + 1, Label: "Template Version", Help: tmplHelp})
		} else {
			appX := m.width - appW
			tmplX := m.width - tmplW
			regions = append(regions, HitRegion{ID: IDAppVersion, X: offsetX + appX, Y: offsetY + 2, Width: appW, Height: 1, ZOrder: ZHeader + 1, Label: "App Version", Help: appHelp})
			regions = append(regions, HitRegion{ID: IDTmplVersion, X: offsetX + tmplX, Y: offsetY + 3, Width: tmplW, Height: 1, ZOrder: ZHeader + 1, Label: "Template Version", Help: tmplHelp})
		}
	}

	// Items that spin, in their spinner or bracket columns, while what
	// opened from them is up: a context menu, help, or the dialog an item
	// opens.
	for i := range regions {
		item, ok := headerSpinItems[regions[i].ID]
		if !ok {
			continue
		}
		regions[i].Spin = func() {
			if !m.ProcessingBound() {
				m.StartProcessing(item)
			}
		}
		regions[i].Focused = m.focus == item
	}
	return regions
}

// verboseFlagLabel returns the header's VERBOSE flag, with its level when above 1:
// VERBOSE(2) for -vv.
func verboseFlagLabel(level int) string {
	if level > 1 {
		return fmt.Sprintf("VERBOSE(%d)", level)
	}
	return "VERBOSE"
}
