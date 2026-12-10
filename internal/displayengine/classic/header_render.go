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
	HeaderFocusWebDisplay
)

// WebDisplaySettingsEnabled gates the header's WebDisplay entry (hostname,
// web sessions only) on top of the existing ConnType == "web" check. Off for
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
	focus    HeaderFocus

	// processing is the item whose dialog is up (HeaderFocusNone: none):
	// it spins, showing where that dialog came from. bound is set once the
	// dialog it opened is shown (see StartProcessing); only then does it
	// spin, and a mark no dialog binds to expires (ExpirePending).
	processing   HeaderFocus
	bound        bool
	started      time.Time
	spinnerFrame int
	lastSpinner  time.Time

	logo headerLogo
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

// ProcessingBound reports whether the processing item's dialog is up.
func (m *HeaderModel) ProcessingBound() bool { return m.processing != HeaderFocusNone && m.bound }

// StopProcessing ends the processing item's spinner.
func (m *HeaderModel) StopProcessing() { m.processing, m.bound = HeaderFocusNone, false }

// AdvanceSpinner moves the processing item's spinner on a frame when its
// interval has passed, reporting whether it did.
func (m *HeaderModel) AdvanceSpinner(now time.Time) bool {
	if !m.ProcessingBound() || !console.SpinnerEnabled() {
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

// brackets returns item's open and close brackets: open and closeCh, or
// the spinner's frames while item's dialog is up (see spinning).
func (m HeaderModel) brackets(item HeaderFocus, open, closeCh string) (string, string) {
	if m.spinning(item) {
		return console.TitleSpinnerFrames(m.spinnerFrame, GetStyles().LineCharacters)
	}
	return open, closeCh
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
// Global Flags dialog, triggering an app/template update). HeaderModel itself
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

// SyncFlags re-reads the global console flags into the header's cache, in
// alphabetical order (the flags dialog orders them by use instead).
func (m *HeaderModel) SyncFlags() {
	var flags []string
	if console.Verbose() {
		flags = append(flags, verboseFlagLabel())
	}
	if console.Debug() {
		flags = append(flags, "DEBUG")
	}
	if console.Force() {
		flags = append(flags, "FORCE")
	}
	if console.AssumeYes() {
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
	centerX := (m.width - centerW) / 2
	if centerX < 0 {
		centerX = 0
	}
	m.logo.x, m.logo.y = centerX, 0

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
		fullLine := left + strutil.Repeat(" ", centerX-leftW) + center + strutil.Repeat(" ", m.width-(centerX+centerW)-rightW) + appVer + tmplVer
		return MaintainBackground(fullLine, styles.HeaderBG)
	}

	// 2. Wrap Stage 1: [Left] [Center] [App] on Line 1, [Tmpl] on Line 2
	fitsStage1 := leftW+1 <= centerX

	if centerX+centerW+1+appW > m.width {
		fitsStage1 = false
	}

	if fitsStage1 {
		line1 := left + strutil.Repeat(" ", centerX-leftW) + center + strutil.Repeat(" ", m.width-(centerX+centerW)-appW) + appVer
		line2 := strutil.Repeat(" ", m.width-tmplW) + tmplVer
		return MaintainBackground(line1, styles.HeaderBG) + "\n" + MaintainBackground(line2, styles.HeaderBG)
	}

	// 3. Wrap Stage 2: [Left] [Center] on Line 1, [App] on Line 2, [Tmpl] on Line 3
	if leftW+1 <= centerX {
		line1 := left + strutil.Repeat(" ", centerX-leftW) + center
		line1 = line1 + strutil.Repeat(" ", m.width-WidthWithoutZones(line1))
		line2 := strutil.Repeat(" ", m.width-appW) + appVer
		line3 := strutil.Repeat(" ", m.width-tmplW) + tmplVer
		return MaintainBackground(line1, styles.HeaderBG) + "\n" +
			MaintainBackground(line2, styles.HeaderBG) + "\n" +
			MaintainBackground(line3, styles.HeaderBG)
	}

	// Fallback: Total Stacked Layout
	m.logo.x, m.logo.y = 0, 1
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

func (m HeaderModel) renderLeft() string {
	styles := GetStyles()
	isFlagsFocused := m.focus == HeaderFocusFlags
	// Web Display Settings' click target lives on the hostname (not the title) --
	// only reachable for web sessions, matching GetHitRegions' gating.
	isWebFocused := WebDisplaySettingsEnabled && m.ConnType == "web" && m.focus == HeaderFocusWebDisplay

	// The flags' spinner takes the spaces either side of them while their
	// dialog is up: the one after the hostname, and the first of the gap
	// after the flags, so nothing moves.
	spinL, spinR := " ", ""
	if m.spinning(HeaderFocusFlags) {
		l, r := console.TitleSpinnerFrames(m.spinnerFrame, styles.LineCharacters)
		spinL, spinR = "{{|StatusFlagsBrackets|}}"+l+"{{[-]}}", "{{|StatusFlagsBrackets|}}"+r+"{{[-]}}"
	}

	// 1. Hostname, then the space before the flags
	var leftText string
	if isWebFocused {
		leftText = "{{|StatusBarFocused|}}" + m.hostname + "{{[-]}}" + spinL
	} else {
		leftText = "{{|StatusHostname|}}" + m.hostname + "{{[-]}}" + spinL
	}

	// 2. Start selection if focused
	if isFlagsFocused {
		leftText += "{{|StatusBarFocused|}}"
	}

	// 3. Open bracket for flags
	if !isFlagsFocused {
		leftText += "{{|StatusFlagsBrackets|}}"
	}
	leftText += "|"

	// 4. Flags content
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

	// 5. Close bracket for flags
	if !isFlagsFocused {
		leftText += "{{[-]}}{{|StatusFlagsBrackets|}}"
	}
	leftText += "|"

	// 6. Close selection
	leftText += "{{[-]}}" + spinR

	// Translate theme tags and render with lipgloss, using header background as default
	return MaintainBackground(RenderThemeText(leftText, styles.HeaderBG), styles.HeaderBG)
}

func (m HeaderModel) renderCenter() string {
	styles := GetStyles()
	// The title is always a hyperlink to the project site, regardless of ConnType --
	// unlike Web Display Settings (moved to the hostname), this has no DS2-internal
	// action of its own to focus/highlight, so it's just styled+linked text.
	centerText := "{{|StatusName::::" + projectURL + "|}}" + version.ApplicationName + "{{[-]}}"
	if m.logo.shown {
		// The logo's transparent parts show the blank's background: the bar's, not the name's.
		centerText = "{{|StatusBar::::" + projectURL + "|}}" + strutil.Repeat(" ", m.logo.cols) + "{{[-]}}"
	}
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

	// format: [StatusIcon] [Label]:[ [Version] ]
	// isApplied — an update was applied externally and a restart is pending.
	renderVersionBlock := func(item HeaderFocus, ver, label string, isAvailable, isError, isApplied, isFocused, isFirst bool) string {
		var text string
		// The brackets are a spinner while this item's dialog is up.
		openB, closeB := m.brackets(item, "[", "]")

		// 1. Status marker
		switch {
		case isError:
			text += "{{|StatusUpdateMarker|}}" + markerError + "{{[-]}}{{|StatusBar|}}"
		case isApplied:
			text += "{{|StatusUpdateMarker|}}" + markerApplied + "{{[-]}}{{|StatusBar|}}"
		case isAvailable:
			text += "{{|StatusUpdateMarker|}}" + markerAvailable + "{{[-]}}{{|StatusBar|}}"
		case isFirst:
			text += " "
		default:
			text += "{{|StatusVersionSpace|}} {{[-]}}{{|StatusBar|}}"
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

		return MaintainBackground(RenderThemeText(text, styles.HeaderBG), styles.HeaderBG)
	}

	appText = renderVersionBlock(HeaderFocusApp, appVer, "A", update.AppUpdateAvailable, update.AppUpdateCheckError, update.RestartPending, m.focus == HeaderFocusApp, true)
	tmplText = renderVersionBlock(HeaderFocusTmpl, tmplVer, "T", update.TmplUpdateAvailable, update.TmplUpdateCheckError, false, m.focus == HeaderFocusTmpl, false)

	return appText, tmplText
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

	hostnameW := lipgloss.Width(m.hostname)
	flagsW := leftW - hostnameW - 1

	if WebDisplaySettingsEnabled && m.ConnType == "web" {
		regions = append(regions, HitRegion{
			ID:     IDHeaderWebDisplay,
			X:      offsetX,
			Y:      offsetY,
			Width:  hostnameW,
			Height: 1,
			ZOrder: ZHeader + 1,
			Label:  "Display Settings",
			Help: &HelpContext{
				ScreenName: "Display Settings",
				PageTitle:  "Web Display",
				PageText:   "Configure xterm.js display settings for this browser session.",
				ItemTitle:  "Display Settings",
				ItemText:   "Click or press Enter to open font and display settings for the web terminal.",
			},
		})
	}

	regions = append(regions, HitRegion{
		ID:     IDHeaderFlags,
		X:      offsetX + hostnameW + 1,
		Y:      offsetY,
		Width:  flagsW,
		Height: 1,
		ZOrder: ZHeader + 1,
		Label:  "Global Flags",
		Help: &HelpContext{
			ScreenName: "Global Flags",
			PageTitle:  "Status",
			PageText:   "Shows the currently active global flags (DEBUG, FORCE, VERBOSE, YES).",
			ItemTitle:  "Global Flags",
			ItemText:   "Click or press Enter to open the Global Flags toggle dialog.",
		},
	})

	centerX := (m.width - centerW) / 2
	if centerX < 0 {
		centerX = 0
	}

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

	return regions
}

// verboseFlagLabel returns the header's VERBOSE flag, with its level when above 1:
// VERBOSE(2) for -vv.
func verboseFlagLabel() string {
	if level := console.VerboseLevel(); level > 1 {
		return fmt.Sprintf("VERBOSE(%d)", level)
	}
	return "VERBOSE"
}
