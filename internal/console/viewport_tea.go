package console

import (
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// What a Viewport sends its view: lines printed, and compose's lines.
type (
	cliAppendMsg   struct{ lines []string }
	cliSetLinesMsg struct{ lines []string }
)

// cliViewportModel is the program a Viewport shows its view with. Log lines wrap at the
// view's width, as they do on the terminal after it closes; they're kept as written and
// rewrapped when the width changes. Compose's lines are already laid out for the width
// and are only cut to it.
type cliViewportModel struct {
	vp              viewport.Model
	historyLines    []string // as written
	historyWrapped  []string // historyLines wrapped at width
	composeRendered []string
	width           int
	termHeight      int
	ready           bool
	readyCh         chan struct{}
}

func newCLIViewportModel(history []string) *cliViewportModel {
	m := &cliViewportModel{
		vp:      viewport.New(),
		readyCh: make(chan struct{}),
	}
	m.historyLines = append(m.historyLines, history...)
	return m
}

func (m *cliViewportModel) Init() tea.Cmd { return nil }

func (m *cliViewportModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		if msg.Width != m.width || !m.ready {
			m.width = msg.Width
			m.historyWrapped = make([]string, len(m.historyLines))
			for i, l := range m.historyLines {
				m.historyWrapped[i] = m.wrapLine(l)
			}
		}
		m.termHeight = msg.Height
		m.vp.SetWidth(msg.Width)
		m.vp.SetHeight(msg.Height)
		if !m.ready {
			m.ready = true
			close(m.readyCh)
		}
		m.rebuild(true)
		return m, nil

	case cliAppendMsg:
		atBottom := m.vp.AtBottom()
		for _, l := range msg.lines {
			m.historyLines = append(m.historyLines, l)
			m.historyWrapped = append(m.historyWrapped, m.wrapLine(l))
		}
		m.rebuild(atBottom)
		return m, nil

	case cliSetLinesMsg:
		atBottom := m.vp.AtBottom()
		m.composeRendered = make([]string, len(msg.lines))
		for i, l := range msg.lines {
			m.composeRendered[i] = m.fitLine(l)
		}
		m.rebuild(atBottom)
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			viewportSendSignal(0x03)
			return m, nil
		case "ctrl+\\":
			viewportSendSignal(0x1C)
			return m, nil
		}
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd

	case tea.MouseMsg:
		mouse := msg.Mouse()
		switch mouse.Button {
		case tea.MouseWheelUp:
			m.vp.ScrollUp(3)
		case tea.MouseWheelDown:
			m.vp.ScrollDown(3)
		}
		return m, nil

	default:
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd
	}
}

// View leaves AltScreen off: Viewport switches screens itself (see Activate).
func (m *cliViewportModel) View() tea.View {
	content := ""
	if m.ready {
		content = m.vp.View()
	}
	return tea.View{Content: content, MouseMode: tea.MouseModeCellMotion}
}

// wrapLine wraps a log line at the viewport's width, keeping its styles and links.
func (m *cliViewportModel) wrapLine(line string) string {
	if m.width > 0 {
		return ansi.Wrap(line, m.width, "")
	}
	return line
}

// fitLine cuts one of compose's lines to the viewport's width.
func (m *cliViewportModel) fitLine(line string) string {
	if m.width > 0 {
		return lipgloss.NewStyle().MaxWidth(m.width).Render(line)
	}
	return line
}

func (m *cliViewportModel) rebuild(scrollToBottom bool) {
	var parts []string
	if len(m.historyWrapped) > 0 {
		parts = append(parts, strings.Join(m.historyWrapped, "\n"))
	}
	if len(m.composeRendered) > 0 {
		parts = append(parts, strings.Join(m.composeRendered, "\n"))
	}
	m.vp.SetContent(strings.Join(parts, "\n"))
	if scrollToBottom {
		m.vp.GotoBottom()
	}
}
