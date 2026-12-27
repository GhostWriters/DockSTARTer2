package classic

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// BackdropModel is what's behind the screens and dialogs: the status bar, the help line
// and the background between them.
type BackdropModel struct {
	Header *HeaderModel

	width, height int
	helpText      string
	connType      string // the session's, for key hints

	// The parts as last drawn, "" for one that has to be drawn again, and the styles they
	// were drawn with.
	header, helpline, background string
	drawnWith                    StylesKey
}

// NewBackdropModel creates a backdrop with a text for its help line.
func NewBackdropModel(helpText string) *BackdropModel {
	return &BackdropModel{helpText: helpText, Header: NewHeaderModel()}
}

// SetConnType sets the session's connection type.
func (m *BackdropModel) SetConnType(connType string) {
	m.connType = connType
	m.Header.SetConnType(connType)
	m.InvalidateBackdropCache()
}

// SetHelpText sets the text of the help line.
func (m *BackdropModel) SetHelpText(text string) {
	if text != m.helpText {
		m.helpText, m.helpline = text, ""
	}
}

// InvalidateBackdropCache has all of the backdrop drawn again. It's for calling when
// something in the status bar has changed.
func (m *BackdropModel) InvalidateBackdropCache() {
	m.header, m.helpline, m.background = "", "", ""
}

// drawn returns a part as it was drawn before if that still holds, else as draw draws it.
func (m *BackdropModel) drawn(part *string, draw func() string) string {
	if key := ActiveStylesKey(); key != m.drawnWith {
		m.InvalidateBackdropCache()
		m.drawnWith = key
	}
	if *part == "" {
		*part = draw()
	}
	return *part
}

func (m *BackdropModel) Init() tea.Cmd { return nil }

func (m *BackdropModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	focus := m.Header.GetFocus()
	updated, cmd := m.Header.Update(msg)
	m.Header = updated.(*HeaderModel)
	if _, refresh := msg.(RefreshHeaderMsg); refresh || m.Header.GetFocus() != focus {
		m.header = ""
	}
	return m, cmd
}

// SetSize sets the size of what the backdrop covers.
func (m *BackdropModel) SetSize(width, height int) {
	if width == m.width && height == m.height {
		return
	}
	m.width, m.height = width, height
	m.Header.SetWidth(width - 2)
	m.InvalidateBackdropCache()
}

// SetTerminalHeight sets the height of the whole terminal, which limits how high the
// status bar gets.
func (m *BackdropModel) SetTerminalHeight(height int) {
	if m.Header.termH != height {
		m.Header.SetTerminalHeight(height)
		m.header = ""
	}
}

func (m *BackdropModel) View() tea.View { return tea.NewView(m.ViewString()) }

// ViewString draws the background, as large as the backdrop.
func (m *BackdropModel) ViewString() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	return m.drawn(&m.background, func() string {
		return lipgloss.NewStyle().Background(GetStyles().Screen.GetBackground()).Width(m.width).Height(m.height).Render("")
	})
}

// renderHeader draws the status bar.
func (m *BackdropModel) renderHeader() string {
	return m.drawn(&m.header, func() string {
		content := m.Header.ViewString()
		return RenderStatusBar(GetStyles(), content, m.Header.dividerX(), m.Header.GetFocus() != HeaderFocusNone)
	})
}

// renderHelpline draws the help line.
func (m *BackdropModel) renderHelpline() string {
	return m.drawn(&m.helpline, func() string {
		return RenderHelpline(GetStyles(), KeyHintsFor(m.connType).Text(m.helpText), m.width)
	})
}

// RenderStatusBar draws a status bar with the given rows, which are all as wide, and a
// frame around them that's open at the top. divider is the column of the line after the
// settings icon, for the frame to join it, or -1 for none.
func RenderStatusBar(styles Styles, content string, divider int, focused bool) string {
	border := roundedBorder(styles.LineCharacters, focused)
	frame := styles.StatusBarBorder
	width := lipgloss.Width(content)

	var b strings.Builder
	for row := range strings.SplitSeq(content, "\n") {
		b.WriteString(frame.Render(border.Left) + styles.StatusBar.Render(row) + frame.Render(border.Right) + "\n")
	}
	bottom := strutil.Repeat(border.Bottom, width)
	if divider >= 0 && divider < width {
		_, tee := SettingsDividerChars(styles.LineCharacters, focused)
		bottom = strutil.Repeat(border.Bottom, divider) + tee + strutil.Repeat(border.Bottom, width-divider-1)
	}
	b.WriteString(frame.Render(border.BottomLeft + bottom + border.BottomRight))
	return b.String()
}

// RenderHelpline draws the help line, centered. It takes more than one row if text is too
// long for that.
func RenderHelpline(styles Styles, text string, width int) string {
	line := styles.HelpLine.Width(width).Align(lipgloss.Center).Render(theme.ToANSI(text, ""))
	return MaintainBackground(line, styles.HelpLine)
}

// Layers returns the backdrop's parts as layers.
func (m *BackdropModel) Layers() []*lipgloss.Layer {
	return []*lipgloss.Layer{
		lipgloss.NewLayer(m.ViewString()).Z(ZBackdrop),
		lipgloss.NewLayer(m.renderHeader()).Z(ZHeader).ID(IDStatusBar),
		lipgloss.NewLayer(m.renderHelpline()).Y(m.height - m.HelplineActualHeight()).Z(ZHelpline),
	}
}

// GetHitRegions returns the regions of the status bar, with what's in it, and of the help
// line.
func (m *BackdropModel) GetHitRegions(offsetX, offsetY int) []HitRegion {
	chromeHeight := m.ChromeHeight()
	regions := []HitRegion{{
		ID: IDStatusBar, Label: "Status Bar",
		X: offsetX, Y: offsetY, Width: m.width, Height: chromeHeight, ZOrder: ZHeader,
	}}
	for _, r := range m.Header.GetHitRegions(offsetX+1, offsetY) { // after the frame
		if r.ID == IDHeaderSettings {
			// The icon's region has the frame beside it too, the divider's column if there's
			// one, and the frame below unless there's something else between.
			r.X, r.Width = offsetX, r.Width+1+dividerColW()
			if r.Y+r.Height == offsetY+chromeHeight-1 {
				r.Height++
			}
		}
		regions = append(regions, r)
	}

	helplineHeight := m.HelplineActualHeight()
	return append(regions, HitRegion{
		ID: IDHelpline, Label: "Help Line",
		X: offsetX, Y: offsetY + m.height - helplineHeight, Width: m.width, Height: helplineHeight, ZOrder: ZHelpline,
		Help: &HelpContext{
			ScreenName: "Help Line",
			PageTitle:  "Navigation Info",
			PageText:   "Displays keyboard shortcuts and hints relevant to the active screen.",
			ItemText:   "Right-click for global options or press F1 for detailed help.",
		},
	})
}

// ChromeHeight returns the height of the status bar with its frame.
func (m *BackdropModel) ChromeHeight() int { return lipgloss.Height(m.renderHeader()) }

// HelplineActualHeight returns the height of the help line, which wraps.
func (m *BackdropModel) HelplineActualHeight() int {
	if m.width == 0 {
		return GetLayout().HelplineHeight
	}
	return lipgloss.Height(m.renderHelpline())
}
