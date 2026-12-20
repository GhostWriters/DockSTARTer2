package classic

import (
	"fmt"
	"os"
	"sort"
	"strings"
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
	termH    int // the terminal's height; 0: unknown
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

	logo           headerLogo
	icon           *LogoArt     // the settings icon as a picture, or nil for its text
	iconTall       *LogoArt     // the icon's picture over two rows, where it has them; nil: the one-row one
	iconLarge      *LogoArt     // the icon's picture over three rows, where it has them; nil: the two-row one
	largeIconFits  bool         // the titled layout's title leaves the icon room on the first row, set by ViewString
	titleX, titleW int          // the title's column and width with its marker columns, set by ViewString
	optionsOpen    bool         // what the icon opened is up; the icon spins
	dividerOn      bool         // the divider after the icon reaches the bottom border, set by ViewString
	lowerBlank     []int        // blank columns at the left of each row below the icon's, set by ViewString
	layout         headerLayout // how the bar fits its width, set by ViewString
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
	m.spinnerFrame = (m.spinnerFrame + 1) % console.SpinnerFrameCycle
	return true
}

// spinnerSlots returns the status bar spinner's current frames for the
// slots either side of an item: TagSpinner, from a reset.
func (m HeaderModel) spinnerSlots() (left, right string) {
	l, r := console.TitleSpinnerFrames(m.spinnerFrame, GetStyles().LineCharacters)
	return "{{[-]}}{{|TagSpinner|}}" + l + "{{[-]}}", "{{[-]}}{{|TagSpinner|}}" + r + "{{[-]}}"
}

// osHostname returns the machine's name for the status bar; tests set a
// fixed one.
var osHostname = os.Hostname

// NewHeaderModel creates a new header model with default values
func NewHeaderModel() *HeaderModel {
	hostname, _ := osHostname()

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

// SetTerminalHeight sets the terminal's whole height, which caps the status
// bar's size (see statusBarSize). 0 leaves it uncapped.
func (m *HeaderModel) SetTerminalHeight(h int) {
	m.termH = h
}

// The terminal rows Medium and Large need: the main menu's, with the
// default options, plus the bar's extra rows. Below them the bar takes the
// next size down, so the main menu still fits.
const (
	MediumStatusBarMinRows = 21
	LargeStatusBarMinRows  = 22
)

// statusBarSize returns the size the bar starts from: the configured one,
// Medium when unset or unknown, a size down while the terminal is shorter
// than it needs. It goes by the terminal's height alone, never the bar's,
// so the two can't push each other back and forth.
func (m HeaderModel) statusBarSize() string {
	size := ActiveAppearance().StatusBarSize
	if size != StatusBarSmall && size != StatusBarLarge {
		size = StatusBarMedium
	}
	if m.termH <= 0 {
		return size
	}
	if size == StatusBarLarge && m.termH < LargeStatusBarMinRows {
		size = StatusBarMedium
	}
	if size == StatusBarMedium && m.termH < MediumStatusBarMinRows {
		size = StatusBarSmall
	}
	return size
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
	m.logo.rows, m.logo.fit = 1, logoFit{}
	// Each layout is measured as it draws: the icon is wider from wrapped on.
	m.layout, m.largeIconFits = headerOneLine, false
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
	least := statusBarLeast(m.statusBarSize())

	// 1. One line: [Left] [Center] [App] [Tmpl], with at least a space
	// either side of the title.
	rightW := appW + tmplW
	if least <= headerOneLine && leftW+1 <= centerX && centerX+centerW+1+rightW <= m.width {
		m.dividerOn = SettingsDividerShown
		left = m.renderLeftWith(m.dividerOn)
		fullLine := left + strutil.Repeat(" ", centerX-leftW) + center + strutil.Repeat(" ", m.width-(centerX+centerW)-rightW) + appVer + tmplVer
		return MaintainBackground(fullLine, styles.HeaderBG)
	}

	// 2. Wrapped, both sides: the flags under the hostname, from their open
	// column under its, and the template version under the app version.
	// From here the icon has two rows, so its picture can be taller.
	m.layout = headerWrapped
	flagsX := m.flagsUnderX()
	hostPart, flagsPart := m.renderLeftParts(false)
	hostPartW, flagsPartW := WidthWithoutZones(hostPart), WidthWithoutZones(flagsPart)
	if least <= headerWrapped && hostPartW+1 <= centerX && centerX+centerW+1+appW <= m.width && flagsX+flagsPartW+1+tmplW <= m.width {
		m.lowerBlank = []int{flagsX}
		m.dividerOn = SettingsDividerShown
		host, flags := m.renderLeftParts(m.dividerOn)
		center, centerX, centerW = m.growTitle(centerW, [][2]int{{hostPartW, m.width - appW}, {flagsX + flagsPartW, m.width - tmplW}})
		line1 := host + strutil.Repeat(" ", centerX-hostPartW) + center + strutil.Repeat(" ", m.width-(centerX+centerW)-appW) + appVer
		line2 := m.iconLower(true) + flags + m.titleGap(flagsX+flagsPartW, m.width-flagsX-flagsPartW-tmplW, 1) + tmplVer
		return MaintainBackground(line1, styles.HeaderBG) + "\n" + MaintainBackground(line2, styles.HeaderBG)
	}

	// 3. Titled: the title alone, centred, over the two wrapped lines.
	// The divider runs down from the title's line where the title leaves
	// its column free. The icon takes all three rows where the title leaves
	// it room on the first, which makes the left side wider.
	m.layout = headerTitled
	m.largeIconFits = centerX >= LargeIconWidth+2+2
	flagsX = m.flagsUnderX()
	hostPart, flagsPart = m.renderLeftParts(false)
	hostPartW, flagsPartW = WidthWithoutZones(hostPart), WidthWithoutZones(flagsPart)
	if hostPartW+1+appW <= m.width && flagsX+flagsPartW+1+tmplW <= m.width {
		m.lowerBlank = []int{flagsX}
		m.dividerOn = SettingsDividerShown
		host, flags := m.renderLeftParts(m.dividerOn)
		center, centerX, centerW = m.growTitle(centerW, [][2]int{{m.iconAreaW() + dividerColW(), m.width}, {hostPartW, m.width - appW}, {flagsX + flagsPartW, m.width - tmplW}})
		line1 := m.dividerGap(centerX) + center + strutil.Repeat(" ", max(m.width-centerX-centerW, 0))
		line2 := host + m.titleGap(hostPartW, m.width-hostPartW-appW, 1) + appVer
		line3 := m.iconLower(true) + flags + m.titleGap(flagsX+flagsPartW, m.width-flagsX-flagsPartW-tmplW, 2) + tmplVer
		return MaintainBackground(line1, styles.HeaderBG) + "\n" +
			MaintainBackground(line2, styles.HeaderBG) + "\n" +
			MaintainBackground(line3, styles.HeaderBG)
	}

	// 4. Stacked: the title, the hostname, the flags under it, the app
	// version and the template version, a line each.
	m.layout, m.largeIconFits = headerStacked, false
	flagsX = m.flagsUnderX()
	hostPart, flagsPart = m.renderLeftParts(false)
	m.lowerBlank = []int{flagsX} // the icon reaches down beside the flags, not the versions
	lines := []string{
		center + strutil.Repeat(" ", max(m.width-centerX-centerW, 0)),
		hostPart,
		m.iconLower(false) + flagsPart,
		strutil.Repeat(" ", max(m.width-appW, 0)) + appVer,
		strutil.Repeat(" ", max(m.width-tmplW, 0)) + tmplVer,
	}
	lines[0] = strutil.Repeat(" ", centerX) + lines[0]
	for i, line := range lines {
		if w := WidthWithoutZones(line); w < m.width {
			line += strutil.Repeat(" ", m.width-w)
		}
		lines[i] = MaintainBackground(line, styles.HeaderBG)
	}
	return strings.Join(lines, "\n")
}

// growTitle makes the title's picture as many rows tall as fit: rows gives,
// for each row of the layout from the top, the end of what is left of the
// title and the start of what is right of it. A taller picture is wider. On
// the first row the title, with its spinner columns, needs a space clear of
// both sides, as one row tall; below it the title's spinner columns need
// only to clear them, as they keep blank columns of their own at their
// ends. It returns the title as drawn on the first row, its column and its
// width; w is its width one row tall.
func (m *HeaderModel) growTitle(w int, rows [][2]int) (center string, x, width int) {
	m.logo.rows, m.logo.fit = 1, logoFit{}
	if m.logo.shown {
		for _, f := range m.logo.fits {
			if f.rows > len(rows) {
				continue
			}
			tw := w - m.logo.cols + f.cols
			tx := centerX(m.width, tw)
			fits := true
			for i, row := range rows[:f.rows] {
				start, end := tx-1, tx+tw+1
				if i > 0 {
					start, end = tx, tx+tw
				}
				if row[0] > start || end > row[1] {
					fits = false
					break
				}
			}
			if fits {
				m.logo.rows, m.logo.fit = f.rows, f
				break
			}
		}
	}
	center = m.renderCenter()
	width = WidthWithoutZones(center)
	x = centerX(m.width, width)
	titleSlot := lipgloss.Width(bracketGlyphsOpen())
	m.logo.x = x + titleSlot
	m.titleX, m.titleW = x, width
	return center, x, width
}

// titleGap returns n blank columns of row, a row of the title below its
// first, from column from: with the title's marker columns where a taller
// title reaches down beside them, and the logo's link between them.
func (m HeaderModel) titleGap(from, n, row int) string {
	slot := lipgloss.Width(bracketGlyphsOpen())
	lx, rx := m.titleX, m.titleX+m.titleW-slot
	if row >= m.logo.rows || lx < from || rx+slot > from+n {
		return strutil.Repeat(" ", max(n, 0))
	}
	l, r := m.titleMarkers(row)
	styles := GetStyles()
	return strutil.Repeat(" ", lx-from) +
		MaintainBackground(RenderThemeText(l, styles.HeaderBG), styles.HeaderBG) +
		MaintainBackground(RenderThemeText(logoLinkBlank(rx-lx-slot), styles.HeaderBG), styles.HeaderBG) +
		MaintainBackground(RenderThemeText(r, styles.HeaderBG), styles.HeaderBG) +
		strutil.Repeat(" ", from+n-rx-slot)
}

// titleMarkers returns the title's marker columns on its row'th row: its
// spinner while what it opened is up, as tall as a taller title, else its
// menu brackets while it has focus, else blanks.
func (m HeaderModel) titleMarkers(row int) (slotL, slotR string) {
	ctx := GetActiveContext()
	l, r := bracketGlyphs(ctx)
	slotL, slotR = "{{[-]}}"+strutil.Repeat(" ", lipgloss.Width(l)), "{{[-]}}"+strutil.Repeat(" ", lipgloss.Width(r))
	switch {
	case m.spinning(HeaderFocusTitle):
		sl, sr := m.spinnerSlots()
		if m.logo.rows > 1 && GetStyles().LineCharacters {
			tl, tr := console.TallTitleSpinnerFrames(m.spinnerFrame, m.logo.rows)
			sl, sr = "{{[-]}}{{|TagSpinner|}}"+tl[row]+"{{[-]}}", "{{[-]}}{{|TagSpinner|}}"+tr[row]+"{{[-]}}"
		}
		slotL = sl + strutil.Repeat(" ", lipgloss.Width(l)-1)
		slotR = sr + strutil.Repeat(" ", lipgloss.Width(r)-1)
	case m.focus == HeaderFocusTitle && ctx.MenuBrackets:
		slotL, slotR = "{{[-]}}{{|TagBrackets|}}"+l+"{{[-]}}", "{{[-]}}{{|TagBrackets|}}"+r+"{{[-]}}"
	}
	return slotL, slotR
}

// statusBarLeast returns the first layout the status bar size allows: the
// one with its rows.
func statusBarLeast(size string) headerLayout {
	switch size {
	case StatusBarSmall:
		return headerOneLine
	case StatusBarLarge:
		return headerTitled
	default:
		return headerWrapped
	}
}

// leftRow is the row of the icon and the hostname: under the title when
// it has a line of its own.
func (m *HeaderModel) leftRow() int {
	if m.layout == headerTitled || m.layout == headerStacked {
		return 1
	}
	return 0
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

// TallIconWidth and TallIconRows are the icon's picture where it has two
// rows to itself, and LargeIconWidth and LargeIconRows where the titled
// layout gives it all three: round at the usual cell shape.
const (
	TallIconWidth  = 4
	TallIconRows   = 2
	LargeIconWidth = 6
	LargeIconRows  = 3
)

// settingsAreaWidth is the one-row icon with a column either side, where its
// spinner turns while the Options menu it opened is up.
const settingsAreaWidth = SettingsIconWidth + 2

// iconRows returns how many rows the icon's picture takes: three beside the
// titled layout's three rows, two where the layout gives it a second row,
// else one.
func (m HeaderModel) iconRows() int {
	large := m.layout == headerTitled && m.largeIconFits
	switch {
	case !m.iconShown() && large:
		return LargeIconRows
	case !m.iconShown() && m.layout != headerOneLine:
		return TallIconRows
	case !m.iconShown():
		return 1
	case large && m.iconLarge != nil:
		return LargeIconRows
	case m.layout != headerOneLine && m.iconTall != nil:
		return TallIconRows
	}
	return 1
}

// TextIconWidth is the icon's width as text three rows tall, and
// TallTextIconWidth two rows tall, its bar against the brackets.
const (
	TextIconWidth     = 6
	TallTextIconWidth = 4
)

// textIconWidth returns the icon's width as text rows tall.
func textIconWidth(rows int) int {
	if rows == TallIconRows {
		return TallTextIconWidth
	}
	return TextIconWidth
}

// textIconRow returns row of the icon as text rows tall, without and with
// line characters: a bracket, a bar's ends and middle, a bracket. With line
// characters one bar sits in the middle, inside the brackets' hooks: two
// rows tall, on the rows' join, half on each row, against the brackets;
// three rows tall, the whole middle row, thicker to match the bigger icon.
func textIconRow(lines bool, rows, row int) [5]string {
	switch {
	case !lines:
		return [5]string{"[", "=", "=", "=", "]"}
	case rows == 2 && row == 0:
		return [5]string{"┏", "▁", "▁", "▁", "┓"}
	case rows == 2:
		return [5]string{"┗", "▔", "▔", "▔", "┛"}
	case row == 0:
		return [5]string{"┏", " ", " ", " ", "┓"}
	case row == rows-1:
		return [5]string{"┗", " ", " ", " ", "┛"}
	}
	return [5]string{"┃", " ", "█", " ", "┃"}
}

// iconBody returns the icon's row'th row between its marker columns: blank
// under a picture, a row of the taller icon as text, else the one-row icon.
func (m HeaderModel) iconBody(row int) string {
	switch {
	case m.iconShown():
		return strutil.Repeat(" ", m.iconCols())
	case m.iconRows() > 1:
		part := textIconRow(GetStyles().LineCharacters, m.iconRows(), row)
		tag := "{{|IconSettingsInactive|}}"
		if m.focus == HeaderFocusSettings {
			tag = "{{|IconSettingsFocused|}}"
		}
		return "{{|StatusBar|}}" + tag + part[0] + part[1] + strutil.Repeat(part[2], m.iconCols()-4) + part[3] + part[4] + "{{[-]}}"
	}
	return settingsIconMarkup(GetStyles().LineCharacters, m.focus == HeaderFocusSettings)
}

// iconCols returns the icon's width in columns at its rows.
func (m HeaderModel) iconCols() int {
	if !m.iconShown() && m.iconRows() > 1 {
		return textIconWidth(m.iconRows())
	}
	switch m.iconRows() {
	case LargeIconRows:
		return LargeIconWidth
	case TallIconRows:
		return TallIconWidth
	}
	return SettingsIconWidth
}

// iconTop returns the icon's first row: the top, when it takes the title's
// row too, else the hostname's.
func (m HeaderModel) iconTop() int {
	if m.iconRows() == LargeIconRows {
		return 0
	}
	return m.leftRow()
}

// iconAreaW is the icon with its marker column either side.
func (m HeaderModel) iconAreaW() int {
	return m.iconCols() + 2
}

// hostnameX is the hostname's column: past the icon area, the divider's
// column when shown and the hostname's open column.
func (m HeaderModel) hostnameX() int { return m.iconAreaW() + dividerColW() + 1 }

// flagsUnderX is the flags' open column under the hostname's.
func (m HeaderModel) flagsUnderX() int { return m.hostnameX() - 1 }

// headerLayout is how the status bar fits its width (see ViewString).
type headerLayout int

const (
	headerOneLine headerLayout = iota // everything on one line
	headerWrapped                     // flags and template version on a second line
	headerTitled                      // the title on a line of its own over the wrapped two
	headerStacked                     // title, hostname, flags, app and template version a line each
)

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

// SettingsDividerShown is whether a line divides the settings icon from the
// hostname and flags, down to the bar's bottom border. Without it the
// hostname and flags follow the icon's marker column.
const SettingsDividerShown = false

// dividerColW is the divider's column, 1 when it is shown, else 0.
func dividerColW() int {
	if SettingsDividerShown {
		return 1
	}
	return 0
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
	return m.iconAreaW()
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

// dividerGap returns n columns of the row over the hostname's: the icon's
// top row where it takes that row too, then the divider in its column when
// it is drawn, then blanks.
func (m *HeaderModel) dividerGap(n int) string {
	area := m.iconAreaW()
	if n <= area {
		return strutil.Repeat(" ", n)
	}
	styles := GetStyles()
	icon := strutil.Repeat(" ", area)
	if m.iconTop() == 0 && m.leftRow() > 0 {
		l, r := m.iconMarkers(0)
		icon = MaintainBackground(RenderThemeText(l+m.iconBody(0)+r, styles.HeaderBG), styles.HeaderBG)
	}
	div := strutil.Repeat(" ", dividerColW())
	if m.dividerOn {
		div, _ = SettingsDividerChars(styles.LineCharacters, m.focus != HeaderFocusNone)
		div = StatusBarBorderStyle().Background(styles.HeaderBG.GetBackground()).Render(div)
	}
	return icon + div + strutil.Repeat(" ", n-area-dividerColW())
}

// iconMarkers returns the icon's marker columns on its row'th row: its
// spinner while what it opened is up, as tall as a tall picture, else its
// menu brackets while it has focus, else blanks.
func (m HeaderModel) iconMarkers(row int) (l, r string) {
	if m.optionsOpen && console.SpinnerEnabled() || m.spinning(HeaderFocusSettings) {
		if rows := m.iconRows(); rows > 1 && GetStyles().LineCharacters {
			tl, tr := console.TallTitleSpinnerFrames(m.spinnerFrame, rows)
			return "{{[-]}}{{|TagSpinner|}}" + tl[row] + "{{[-]}}", "{{[-]}}{{|TagSpinner|}}" + tr[row] + "{{[-]}}"
		}
		return m.spinnerSlots()
	}
	if ctx := GetActiveContext(); m.focus == HeaderFocusSettings && ctx.MenuBrackets {
		l, r := bracketGlyphs(ctx)
		return "{{[-]}}{{|TagBrackets|}}" + l + "{{[-]}}", "{{[-]}}{{|TagBrackets|}}" + r + "{{[-]}}"
	}
	return " ", " "
}

// iconLower returns the start of the row under the hostname's, up to the
// flags' open column: a tall picture's next row with its markers, else
// blanks, then the divider when divider and it's drawn, else a blank in its
// column when it has one.
func (m HeaderModel) iconLower(divider bool) string {
	styles := GetStyles()
	area := strutil.Repeat(" ", m.iconAreaW())
	if row := m.leftRow() - m.iconTop() + 1; row < m.iconRows() {
		l, r := m.iconMarkers(row)
		area = l + m.iconBody(row) + r
	}
	out := MaintainBackground(RenderThemeText(area, styles.HeaderBG), styles.HeaderBG)
	if divider && m.dividerOn {
		div, _ := SettingsDividerChars(styles.LineCharacters, m.focus != HeaderFocusNone)
		return out + StatusBarBorderStyle().Background(styles.HeaderBG.GetBackground()).Render(div)
	}
	return out + MaintainBackground(strutil.Repeat(" ", dividerColW()), styles.HeaderBG)
}

// renderLeft returns the left part with a space in the divider's column.
func (m HeaderModel) renderLeft() string {
	return m.renderLeftWith(false)
}

// renderLeftWith returns the left part; divider puts the border-colored
// divider after the settings icon instead of a space.
func (m HeaderModel) renderLeftWith(divider bool) string {
	host, flags := m.renderLeftParts(divider)
	return host + flags
}

// renderLeftParts returns the left part in two: the icon and the hostname,
// with its columns, then the flags, from their open column, which the
// wrapped layout puts under the hostname's.
func (m HeaderModel) renderLeftParts(divider bool) (host, flags string) {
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

	// 1. Settings icon, then the divider or a space in its column when it
	// has one, then a space before the hostname, matching the one after the
	// template version; a picture is drawn over the icon's blank (see
	// BackdropModel.HeaderIcon)
	icon := m.iconBody(m.leftRow() - m.iconTop())
	iconL, iconR := m.iconMarkers(m.leftRow() - m.iconTop())
	icon = iconL + icon + iconR
	var iconPart string
	if divider {
		div, _ := SettingsDividerChars(styles.LineCharacters, m.focus != HeaderFocusNone)
		iconPart = MaintainBackground(RenderThemeText(icon, styles.HeaderBG), styles.HeaderBG) +
			StatusBarBorderStyle().Background(styles.HeaderBG.GetBackground()).Render(div) +
			MaintainBackground(RenderThemeText(hostL, styles.HeaderBG), styles.HeaderBG)
	} else {
		iconPart = MaintainBackground(RenderThemeText(icon+strutil.Repeat(" ", dividerColW())+hostL, styles.HeaderBG), styles.HeaderBG)
	}

	// 2. Hostname and the column after it
	hostText := hostStyle + m.hostname + "{{[-]}}" + hostR

	// The flags' open column
	flagsText := spinL

	// 3. Start selection if focused
	if isFlagsFocused {
		flagsText += "{{|StatusBarFocused|}}"
	}

	// 4. Open bracket for flags
	if !isFlagsFocused {
		flagsText += "{{|StatusFlagsBrackets|}}"
	}
	flagsText += "|"

	// 5. Flags content
	if len(m.flags) > 0 {
		for i, flag := range m.flags {
			if i > 0 {
				// Internal separator
				if isFlagsFocused {
					flagsText += "|"
				} else {
					flagsText += "{{[-]}}{{|StatusFlagsBrackets|}}|{{[-]}}{{|StatusFlags|}}"
				}
			} else if !isFlagsFocused {
				flagsText += "{{[-]}}{{|StatusFlags|}}"
			}
			flagsText += flag
		}
	}

	// 6. Close bracket for flags
	if !isFlagsFocused {
		flagsText += "{{[-]}}{{|StatusFlagsBrackets|}}"
	}
	flagsText += "|"

	// 7. Close selection
	flagsText += "{{[-]}}" + spinR

	// Translate theme tags and render with lipgloss, using header background as default
	return iconPart + MaintainBackground(RenderThemeText(hostText, styles.HeaderBG), styles.HeaderBG),
		MaintainBackground(RenderThemeText(flagsText, styles.HeaderBG), styles.HeaderBG)
}

// logoLinkBlank is n columns of a row of the logo's blank, linking to the
// project site, on the bar's background: the logo's transparent parts show it.
func logoLinkBlank(n int) string {
	return "{{|StatusBar::::" + projectURL + "|}}" + strutil.Repeat(" ", n) + "{{[-]}}"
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
		centerText = logoLinkBlank(m.logo.shownCols())
	}
	// A column either side holds its spinner while what it opened is up,
	// else its menu brackets while it has focus.
	slotL, slotR := m.titleMarkers(0)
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

	m.ViewString() // sets layout, and lowerBlank for click areas over blank rows below
	left := m.renderLeft()
	center := m.renderCenter()
	appVer, tmplVer := m.renderVersions()

	leftW := WidthWithoutZones(left)
	centerW := WidthWithoutZones(center)
	appW := WidthWithoutZones(appVer)
	tmplW := WidthWithoutZones(tmplVer)

	iconW := m.hostnameX()
	areaW := m.iconAreaW()
	hostnameW := lipgloss.Width(m.hostname)
	flagsW := leftW - iconW - hostnameW - 2
	leftY := m.leftRow()

	iconH := m.rowsFree(0, areaW)
	if m.iconRows() == LargeIconRows {
		iconH = LargeIconRows
	}
	regions = append(regions, HitRegion{
		ID:     IDHeaderSettings,
		X:      offsetX,
		Y:      offsetY + m.iconTop(),
		Width:  areaW,
		Height: iconH,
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
		Y:      offsetY + leftY,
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
	regions = append(regions, HitRegion{
		ID:     IDHeaderTitle,
		X:      offsetX + titleX,
		Y:      offsetY + titleY,
		Width:  centerW,
		Height: m.logo.rows,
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

	// The flags follow the hostname, or are under it.
	flagsX, flagsY, flagsH := iconW+hostnameW+2, 0, m.rowsFree(iconW+hostnameW+2, flagsW)
	if m.layout != headerOneLine {
		flagsX, flagsY, flagsH = iconW, leftY+1, 1
	}
	regions = append(regions, HitRegion{
		ID:     IDHeaderFlags,
		X:      offsetX + flagsX,
		Y:      offsetY + flagsY,
		Width:  flagsW,
		Height: flagsH,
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

	// The versions, right-aligned: on the first line, else the template
	// version under the app version, beside the hostname and the flags
	// or, stacked, a line each.
	appX, appY, tmplX, tmplY := m.width-appW-tmplW, 0, m.width-tmplW, 0
	switch m.layout {
	case headerWrapped, headerTitled:
		appX, appY, tmplY = m.width-appW, leftY, leftY+1
	case headerStacked:
		appX, appY, tmplY = m.width-appW, 3, 4
	}
	// A version wider than the bar starts at its left edge, cut off at its right.
	inBar := func(x, w int) (int, int) {
		x = max(x, 0)
		return x, max(min(w, m.width-x), 0)
	}
	appX, appW = inBar(appX, appW)
	tmplX, tmplW = inBar(tmplX, tmplW)
	regions = append(regions, HitRegion{ID: IDAppVersion, X: offsetX + appX, Y: offsetY + appY, Width: appW, Height: 1, ZOrder: ZHeader + 1, Label: "App Version", Help: appHelp})
	regions = append(regions, HitRegion{ID: IDTmplVersion, X: offsetX + tmplX, Y: offsetY + tmplY, Width: tmplW, Height: 1, ZOrder: ZHeader + 1, Label: "Template Version", Help: tmplHelp})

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
