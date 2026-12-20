package classic

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/strutil"
)

// BackdropModel represents the shared background for all dialogs
// It renders the Header, fills the middle space, and shows the helpline
type BackdropModel struct {
	width          int
	height         int
	helpText       string
	connType       string // the session's, for key hints
	Header         *HeaderModel
	helpline       *HelplineModel
	cacheValid     bool
	cachedHeader   string
	cachedHelpline string
	cachedBg       string
	helplineHeight int // cached measured height of helpline; 0 = not yet measured
}

// NewBackdropModel creates a new backdrop model
func NewBackdropModel(helpText string) *BackdropModel {
	return &BackdropModel{
		helpText: helpText,
		Header:   NewHeaderModel(),
		helpline: NewHelplineModel(),
	}
}

// SetConnType keeps the connection type for the help line's key hints and
// passes it to the Header so it can show web-only UI elements (e.g. the
// Display Settings widget).
func (m *BackdropModel) SetConnType(ct string) {
	if ct != m.connType {
		m.connType = ct
		m.invalidateCache()
	}
	if m.Header != nil {
		m.Header.SetConnType(ct)
	}
}

func (m *BackdropModel) invalidateCache() {
	m.cacheValid = false
	m.cachedHeader = ""
	m.cachedHelpline = ""
	m.cachedBg = ""
	m.helplineHeight = 0
}

// SetHelpText updates the help text displayed in the helpline.
// No-ops when the text hasn't changed to avoid dirtying the cache unnecessarily.
func (m *BackdropModel) SetHelpText(text string) {
	if text == m.helpText {
		return
	}
	m.helpText = text
	m.invalidateCache()
	if m.helpline != nil {
		m.helpline.SetText(KeyHintsFor(m.connType).Text(text))
	}
}

// InvalidateBackdropCache forces a full re-render on the next Layers() call.
// Call this after a theme change or any other global state change.
func (m *BackdropModel) InvalidateBackdropCache() {
	m.invalidateCache()
}

// Init implements tea.Model
func (m *BackdropModel) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model
func (m *BackdropModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.Header != nil {
		prevFocus := m.Header.GetFocus()
		updated, cmd := m.Header.Update(msg)
		m.Header = updated.(*HeaderModel)
		if m.Header.GetFocus() != prevFocus {
			m.invalidateCache()
		}
		// RefreshHeaderMsg (e.g. after the flags dialog applies changes
		// via SyncFlags) updates the Header's underlying data but doesn't
		// change focus -- without this, the stale cachedHeader string keeps
		// rendering until some unrelated event (focus change, resize, theme
		// change) happens to invalidate the cache for a different reason.
		if _, ok := msg.(RefreshHeaderMsg); ok {
			m.invalidateCache()
		}
		return m, cmd
	}
	return m, nil
}

// SetSize updates the backdrop dimensions
func (m *BackdropModel) SetSize(width, height int) {
	if width == m.width && height == m.height {
		return
	}
	m.width = width
	m.height = height
	m.invalidateCache()
	if m.Header != nil {
		m.Header.SetWidth(width - 2)
	}
	if m.helpline != nil {
		m.helpline.SetText(KeyHintsFor(m.connType).Text(m.helpText))
	}
}

// SetTerminalHeight gives the status bar the terminal's whole height, which
// caps its size. The backdrop's own height can stay the same while it
// changes, when the log panel takes the difference.
func (m *BackdropModel) SetTerminalHeight(h int) {
	if m.Header == nil || m.Header.termH == h {
		return
	}
	m.Header.SetTerminalHeight(h)
	m.invalidateCache()
}

// ViewString returns the solid background box to fill the entire screen
func (m *BackdropModel) ViewString() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	if m.cacheValid && m.cachedBg != "" {
		return m.cachedBg
	}
	styles := GetStyles()
	bgStyle := lipgloss.NewStyle().Background(styles.Screen.GetBackground())
	m.cachedBg = bgStyle.Width(m.width).Height(m.height).Render("")
	return m.cachedBg
}

// StatusBarBorderStyle is the status bar frame's style, StatusBarBorder with
// the bar's own colors for anything it leaves unset.
func StatusBarBorderStyle() lipgloss.Style {
	styles := GetStyles()
	borderFG := styles.StatusBarBorder.GetForeground()
	if borderFG == (lipgloss.NoColor{}) {
		borderFG = styles.StatusBar.GetForeground()
	}
	borderBG := styles.StatusBarBorder.GetBackground()
	if borderBG == (lipgloss.NoColor{}) {
		borderBG = styles.StatusBar.GetBackground()
	}
	return lipgloss.NewStyle().Foreground(borderFG).Background(borderBG)
}

// renderHeader returns the status bar Header with its borders (cached)
func (m *BackdropModel) renderHeader() string {
	if m.Header == nil {
		return ""
	}
	if m.cacheValid && m.cachedHeader != "" {
		return m.cachedHeader
	}

	styles := GetStyles()
	var b strings.Builder

	m.Header.SetWidth(m.width - 2)
	headerContent := m.Header.ViewString()

	lineChars := styles.LineCharacters
	focused := m.Header.GetFocus() != HeaderFocusNone

	borderStyle := StatusBarBorderStyle()

	var leftChar, rightChar, bottomChar, bottomLeftChar, bottomRightChar string
	if lineChars {
		bottomLeftChar = "╰"
		bottomRightChar = "╯"
		if focused {
			leftChar = "┃"
			rightChar = "┃"
			bottomChar = "━"
		} else {
			leftChar = "│"
			rightChar = "│"
			bottomChar = "─"
		}
	} else {
		bottomLeftChar = "'"
		bottomRightChar = "'"
		if focused {
			leftChar = "H"
			rightChar = "H"
			bottomChar = "="
		} else {
			leftChar = "|"
			rightChar = "|"
			bottomChar = "-"
		}
	}

	headerLines := strings.Split(headerContent, "\n")
	for _, line := range headerLines {
		paddedLine := line
		if lw := WidthWithoutZones(paddedLine); lw < m.width-2 {
			paddedLine += strutil.Repeat(" ", m.width-2-lw)
		}
		styledContent := styles.StatusBar.Render(paddedLine)
		b.WriteString(borderStyle.Render(leftChar) + styledContent + borderStyle.Render(rightChar) + "\n")
	}

	bottom := strutil.Repeat(bottomChar, m.width-2)
	if x := m.Header.SettingsDividerX(); x >= 0 && x < m.width-2 {
		_, tee := SettingsDividerChars(lineChars, focused)
		bottom = strutil.Repeat(bottomChar, x) + tee + strutil.Repeat(bottomChar, m.width-3-x)
	}
	bottomBorder := borderStyle.Render(bottomLeftChar + bottom + bottomRightChar)
	b.WriteString(bottomBorder)

	m.cachedHeader = b.String()
	return m.cachedHeader
}

// renderHelpline returns the help text line positioned at the bottom (cached)
func (m *BackdropModel) renderHelpline() string {
	if m.helpline == nil {
		return ""
	}
	if m.cacheValid && m.cachedHelpline != "" {
		return m.cachedHelpline
	}
	m.helpline.SetText(KeyHintsFor(m.connType).Text(m.helpText))
	m.cachedHelpline = m.helpline.ViewString(m.width)
	m.helplineHeight = lipgloss.Height(m.cachedHelpline)
	return m.cachedHelpline
}

// Layers returns the backdrop layers for visual compositing:
// 1. ZBackdrop: Solid background plane
// 2. ZHeader: The status bar at the top
// 3. ZHelpline: The help line at the bottom
func (m *BackdropModel) Layers() []*lipgloss.Layer {
	layers := []*lipgloss.Layer{
		lipgloss.NewLayer(m.ViewString()).Z(ZBackdrop),
	}

	if headerStr := m.renderHeader(); headerStr != "" {
		layers = append(layers, lipgloss.NewLayer(headerStr).X(0).Y(0).Z(ZHeader).ID(IDStatusBar))
	}

	if helpStr := m.renderHelpline(); helpStr != "" {
		helpY := m.height - m.helplineHeight
		layers = append(layers, lipgloss.NewLayer(helpStr).X(0).Y(helpY).Z(ZHelpline))
	}

	// Mark all three sub-renders valid now that Layers() has run through them.
	m.cacheValid = true

	return layers
}

// GetHitRegions returns clickable regions for the backdrop (Header version labels)
func (m *BackdropModel) GetHitRegions(offsetX, offsetY int) []HitRegion {
	var regions []HitRegion

	// Full status bar background region (lower Z so specific version regions take priority).
	// Covers the Header content lines + bottom border line.
	layout := GetLayout()
	headerH := 1
	if m.Header != nil {
		m.Header.SetWidth(m.width - 2)
		headerH = m.Header.Height()
	}
	regions = append(regions, HitRegion{
		ID:     IDStatusBar,
		X:      offsetX,
		Y:      offsetY,
		Width:  m.width,
		Height: layout.ChromeHeight(headerH),
		ZOrder: ZHeader, // Match Header layer
		Label:  "Status Bar",
	})

	if m.Header != nil {
		// Version click targets are 1 char in from the left border char.
		regions = append(regions, m.Header.GetHitRegions(offsetX+1, offsetY)...)
		// The settings icon's box takes in the left border, the divider's
		// column when it has one, and the bottom border under it when
		// nothing sits below the icon.
		for i := range regions {
			if r := &regions[i]; r.ID == IDHeaderSettings {
				r.X, r.Width = offsetX, r.Width+1+dividerColW()
				if r.Y+r.Height == offsetY+headerH {
					r.Height += layout.SeparatorHeight
				}
			}
		}
	}

	// Helpline
	helplineH := m.HelplineActualHeight()
	regions = append(regions, HitRegion{
		ID:     IDHelpline,
		X:      offsetX,
		Y:      offsetY + m.height - helplineH,
		Width:  m.width,
		Height: helplineH,
		ZOrder: ZHelpline,
		Label:  "Help Line",
		Help: &HelpContext{
			ScreenName: "Help Line",
			PageTitle:  "Navigation Info",
			PageText:   "Displays keyboard shortcuts and hints relevant to the active screen.",
			ItemText:   "Right-click for global options or press F1 for detailed help.",
		},
	})

	return regions
}

// View implements tea.Model
// Matches AppModel.View() rendering approach for consistent spacing
func (m *BackdropModel) View() tea.View {
	return tea.NewView(m.ViewString())
}

// ChromeHeight returns the total rendered height of the status bar chrome:
// Header content lines + bottom border line.
func (m *BackdropModel) ChromeHeight() int {
	layout := GetLayout()
	headerH := 0
	if m.Header != nil {
		m.Header.SetWidth(m.width - 2)
		headerH = m.Header.Height()
	}
	return layout.ChromeHeight(headerH)
}

// HelplineActualHeight returns the actual rendered height of the helpline.
// Uses a cached value when available to avoid re-rendering just for measurement.
func (m *BackdropModel) HelplineActualHeight() int {
	if m.helplineHeight > 0 {
		return m.helplineHeight
	}
	if m.helpline == nil || m.width == 0 {
		return GetLayout().HelplineHeight
	}
	// Render and cache
	m.helpline.SetText(KeyHintsFor(m.connType).Text(m.helpText))
	m.cachedHelpline = m.helpline.ViewString(m.width)
	if h := lipgloss.Height(m.cachedHelpline); h > 0 {
		m.helplineHeight = h
		return h
	}
	return GetLayout().HelplineHeight
}

// GetContentArea returns the dimensions available for overlay content
// This is the space between the Header/separator and the helpline, accounting for shadow
func (m *BackdropModel) GetContentArea() (width, height int) {
	if m.width == 0 || m.height == 0 {
		return 0, 0
	}

	// Use Layout helpers for consistent calculations
	layout := GetLayout()
	hasShadow := ActiveAppearance().Shadow
	headerH := 1
	if m.Header != nil {
		headerH = m.Header.Height()
	}

	return layout.ContentArea(m.width, m.height, hasShadow, false, headerH, m.HelplineActualHeight())
}
