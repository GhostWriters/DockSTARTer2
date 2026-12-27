package classic

import (
	"context"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/linebatch"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/tui/components/sinput"
	"DockSTARTer2/internal/tui/components/streamvp"
)

const (
	panelZoneID  = IDPanelToggle
	ResizeZoneID = IDPanelResize
)

// ─── Message types ────────────────────────────────────────────────────────────

// PanelLinesMsg carries new log lines: everything the subscription channel had
// queued, each with any version without line characters, or the log file's
// last lines when the panel opens.
type PanelLinesMsg struct {
	Lines []logger.LogLine
	Plain bool // lines read back from the log file, already plain text
}

// TogglePanelMsg requests the log panel to expand or collapse.
type TogglePanelMsg struct{}

// ConsoleOutputMsg carries everything a running console command queued since
// the last one: line runs and live output, in order.
type ConsoleOutputMsg struct{ Items []linebatch.Item }

// ConsoleDoneMsg signals that a console command has finished.
type ConsoleDoneMsg struct {
	ConfigChanged bool // reload TUI styles (ConfigChangedMsg)
	AppsChanged   bool // refresh app list (RefreshAppsListMsg)
}

// ─── Model ───────────────────────────────────────────────────────────────────

// PanelModel is the slide-up console panel that lives below the helpline.
// When collapsed it shows only a 1-line toggle strip (^).
// When expanded it shows a log/output viewport and a single-line input bar.
type PanelModel struct {
	Expanded bool
	Focused  bool
	Sv       streamvp.Model
	width    int
	// totalHeight is the full height of the terminal (used for max constraint)
	totalHeight int
	// PanelHeight is the current variable height of the panel (when expanded)
	PanelHeight int

	// Resizing state
	ResizeDrag ScrollbarDragState

	// maxHeight is the externally imposed height ceiling (set by AppModel).
	// Zero means "no override" — panelMaxHeight() is used as the fallback.
	maxHeight int

	// Console input bar
	InputFocused bool
	// inputIdle marks the input bar focused but not editing (see
	// InputEditing).
	inputIdle bool
	// Input is the Command box's field, owned by inputSection (an input
	// section like every other text box; see NewSinputSection), which
	// draws it. A pointer, so every copy of the panel shares it.
	Input        *sinput.Model
	inputSection *MenuModel
	history      []string // in-session command history, oldest first
	historyIdx   int      // -1 = new command; >=0 = navigating history
	historyDraft string   // saved in-progress text when navigating up

	// Title bar focus state (for keyboard resize and press flash)
	TitleBarFocus

	// The running command: its output, and what it changes, which the session
	// takes over once it's done.
	running              bool
	consoleOut           *linebatch.Writer
	consoleConfigChanged bool
	consoleAppsChanged   bool

	PanelMode         string // "log", "console", "system", or "none"
	connType          string // "local", "ssh", or "web"
	graphicsSupported bool   // see SetGraphicsSupported
	clientIP          string // who the edit lock names while a command holds it
	sessionKey        string // the session the edit lock knows a command by
	// inSession returns a context for work of the session (see SetSessionContext).
	inSession func(context.Context) context.Context
	// outputWidth is how many columns the output has, shared with the command
	// that's running.
	outputWidth        *atomic.Int32
	logSub             <-chan []logger.LogLine // this panel's own log lines
	logUnsub           func()                  // releases logSub (see Close)
	titleSpinner       TitleSpinner
	lastLineTime       time.Time // when the last log line arrived; spinner runs until idle for spinnerIdleTimeout
	panelChanged       bool      // new content arrived while collapsed; cleared on expand
	replaceHeaderCount int       // line count before the command's first live output (-1 = not yet set)
}

const spinnerIdleTimeout = 1500 * time.Millisecond

const (
	PanelWidgetUp = "panel-up" // widget ID for the resize-up button in the panel title bar
	PanelWidgetDn = "panel-dn" // widget ID for the resize-down button in the panel title bar
)

// AdvanceSpinners advances the panel title spinner and the inline streamvp
// spinner if their interval has elapsed. Returns true if anything changed.
// Called by the global tick in AppModel.Update.
func (m *PanelModel) AdvanceSpinners(now time.Time) bool {
	isSpinnerActive := !m.lastLineTime.IsZero() && time.Since(m.lastLineTime) < spinnerIdleTimeout
	if isSpinnerActive {
		m.titleSpinner.Start()
	} else {
		m.titleSpinner.Stop()
	}
	changed := m.titleSpinner.AdvanceSpinner(now)
	if m.Sv.AdvanceSpinner(now) {
		changed = true
	}
	return changed
}

// changedIndicatorChar returns the changed marker drawn before a changed label
// (see ChangedIndicatorChars), for callers that need only its presence or
// width.
func changedIndicatorChar(lineCharacters bool) string {
	left, _ := ChangedIndicatorChars(lineCharacters)
	return left
}

// ChangedIndicatorChars returns the changed markers drawn before and after a
// changed label or value, pointing in at it: "»" and "«", or "*" and "*" without line
// characters. Both are in every monospace font's basic set and single-width.
func ChangedIndicatorChars(lineCharacters bool) (left, right string) {
	if lineCharacters {
		return "»", "«"
	}
	return "*", "*"
}

// currentSpinnerMarker returns the spinner frame to use in the panel title,
// the changed indicator when new content arrived while collapsed,
// or "" when idle.
func (m *PanelModel) currentSpinnerMarker() (indicatorL, indicatorR string, changed bool) {
	if l, r := m.titleSpinner.Indicators(); l != "" {
		return l, r, !m.Expanded
	}
	if m.panelChanged && !m.Expanded {
		ctx := GetActiveContext()
		left, right := ChangedIndicatorChars(ctx.LineCharacters)
		return left, right, true
	}
	return "", "", false
}

// OutputConsoleStyle returns the Console style under the "programbox"
// element's tint (see console.ActivateTintForElement): the text and
// background of command output's content area, in the log panel and a
// ProgramBox, whose borders keep the session's own tint.
func OutputConsoleStyle() lipgloss.Style {
	var s lipgloss.Style
	console.ActivateTintForElement("programbox", func() {
		s = GetStyles().Console
	})
	return s
}

// panelRenderFn returns the render function for streamvp line rendering.
// Renders under the "programbox" element's tint (see
// console.ActivateTintForElement), the same as a ProgramBox's streamed
// output. Plain lines are drawn as they are (RenderConsolePlain).
func panelRenderFn() streamvp.RenderFunc {
	return func(raw string, plain bool) string {
		var rendered string
		console.ActivateTintForElement("programbox", func() {
			if plain {
				rendered = RenderConsolePlain(raw, GetStyles().Console)
			} else {
				rendered = RenderConsoleText(raw, GetStyles().Console)
			}
		})
		return rendered
	}
}

// InputEditing reports whether the input bar is focused and editing. Esc
// stops editing but leaves it focused, so plain keys work as shortcuts;
// EditInput or Enter edits again, and Esc again leaves it.
func (m PanelModel) InputEditing() bool { return m.InputFocused && !m.inputIdle }

// NewPanelModel creates a new console panel in the requested state.
func NewPanelModel(panelMode string, connType string, clientIP string, sessionKey string) PanelModel {
	section, inp := NewSinputSection(IDConsoleInputBox, "Command", "")
	section.SetInsOvrLabel(true)
	inp.CharLimit = 0 // commands can be long
	inp.Blur()

	logSub, logUnsub := logger.SubscribeLogLines()
	m := PanelModel{
		Sv:                 streamvp.New(),
		Input:              inp,
		inputSection:       section,
		historyIdx:         -1,
		PanelMode:          panelMode,
		connType:           connType,
		graphicsSupported:  connType == "web", // local/ssh start false, resolved later via SetGraphicsSupported
		clientIP:           clientIP,
		sessionKey:         sessionKey,
		inSession:          func(ctx context.Context) context.Context { return ctx },
		outputWidth:        new(atomic.Int32),
		logSub:             logSub,
		logUnsub:           logUnsub,
		Expanded:           false,
		replaceHeaderCount: -1,
	}
	return m
}

// SetSessionContext sets how the panel's commands get a context of its session,
// where they ask their questions and open what they open.
func (m *PanelModel) SetSessionContext(inSession func(context.Context) context.Context) {
	m.inSession = inSession
}

// Close ends the panel's part in what goes on without it, once its session has
// ended: the log lines it would show, and the output of a command still running.
func (m *PanelModel) Close() {
	m.logUnsub()
	if m.consoleOut != nil {
		m.consoleOut.Discard()
	}
}

// SetGraphicsSupported tells whether the session's terminal shows images as Kitty
// placeholders, which --man uses. It's known once the terminal has answered.
func (m *PanelModel) SetGraphicsSupported(v bool) {
	m.graphicsSupported = v
}

// HasInputBox reports whether this panel mode renders the 3-row command
// input box below the viewport (console/system modes) or just the viewport
// on its own (e.g. log mode).
func (m PanelModel) HasInputBox() bool {
	return m.PanelMode == "console" || m.PanelMode == "system"
}

// Title returns the panel's title-bar text (marker-wrapped, mode-dependent:
// "Log", "Console", or "System Console"). Used by both rendering and
// hit-region placement.
func (m PanelModel) Title() string { return PanelTitle(m.PanelMode, m.Expanded) }

// PanelTitle returns the title of a panel in the given mode, between markers that tell
// whether it opens or closes.
func PanelTitle(mode string, expanded bool) string {
	name := "Console"
	switch mode {
	case "log":
		name = "Log"
	case "system":
		name = "System Console"
	}
	marker := "^"
	if expanded {
		marker = "v"
	}
	return marker + " " + name + " " + marker
}

// TitleBarLayout describes where the title text sits along the panel's top
// border, in columns relative to the border's left edge (0 = the corner).
type TitleBarLayout struct {
	// TitleSectionLen is the rendered width of "<space><title><space>"
	// including its flanking T-bar connector columns.
	TitleSectionLen int
	// LeftPad is the number of border-line characters before the title
	// section (0 when PanelTitleAlign is "left").
	LeftPad int
	// Start/End are the title section's column range: Start is the first
	// connector column, End is one past the last (both relative to the
	// border's left edge, i.e. Start already includes the leading corner).
	Start int
	End   int
}

// ComputeTitleBarLayout computes where a RenderTopBorderBoxCtx title section
// lands for the given rendered title width and content width. Used by both
// rendering and hit-region placement.
func ComputeTitleBarLayout(renderedTitleWidth, contentWidth int, panelTitleAlign string) TitleBarLayout {
	actualWidth := contentWidth - 2
	titleSectionLen := 1 + 1 + renderedTitleWidth + 1 + 1
	leftPad := 0
	if panelTitleAlign != "left" {
		leftPad = (actualWidth - titleSectionLen) / 2
	}
	if leftPad < 0 {
		leftPad = 0
	}
	start := 1 + leftPad
	return TitleBarLayout{
		TitleSectionLen: titleSectionLen,
		LeftPad:         leftPad,
		Start:           start,
		End:             start + titleSectionLen,
	}
}

// ViewportHeight returns the console viewport's row count: the title row
// (and, when HasInputBox is true, the 3-row input box) subtracted from
// PanelHeight. This is the single source of truth for that figure --
// rendering, hit-region placement, and scrollbar-drag math all call this
// so they can't drift out of sync with each other.
func (m PanelModel) ViewportHeight() int {
	vpH := m.PanelHeight - 1
	if m.HasInputBox() {
		vpH -= 3
	}
	if vpH < 1 {
		if m.totalHeight > 0 {
			fullH := (m.totalHeight / 2) - 1
			if m.HasInputBox() {
				fullH -= 3
			}
			vpH = fullH
		}
		if vpH < 1 {
			vpH = 1
		}
	}
	return vpH
}

// Height returns the current rendered height of the panel.
func (m PanelModel) Height() int {
	if m.Expanded {
		if m.PanelHeight > 2 {
			return m.PanelHeight
		}
		if m.totalHeight > 2 {
			return m.totalHeight / 2
		}
	}
	if m.PanelMode == "none" {
		return 0
	}
	return 1
}

// SetMaxHeight updates the externally imposed height ceiling. Pass 0 to revert to default.
func (m *PanelModel) SetMaxHeight(h int) { m.maxHeight = h }

// ResizeBy adjusts the panel height by delta lines (positive = taller, negative = shorter).
// Returns true if the height actually changed.
func (m *PanelModel) ResizeBy(delta int) bool {
	if !m.Expanded {
		return false
	}
	current := m.PanelHeight
	if current == 0 {
		if m.totalHeight > 0 {
			current = m.totalHeight / 2
		} else {
			current = 10
		}
	}
	newHeight := current + delta
	maxH := m.effectiveMaxHeight()
	if newHeight > maxH {
		newHeight = maxH
	}
	if newHeight < 5 {
		newHeight = 5
	}
	if newHeight == m.PanelHeight {
		return false
	}
	m.PanelHeight = newHeight
	vpH := m.ViewportHeight()
	m.Sv.SetSize(m.Sv.Width(), vpH)
	m.Sv.SetYOffset(m.Sv.YOffset())
	return true
}

// CommandInProgress reports whether a console command is running. The Command box is
// locked meanwhile.
func (m PanelModel) CommandInProgress() bool { return m.running }

// applyDragY computes the new panel height from the current mouse Y.
func (m *PanelModel) applyDragY(mouseY int) {
	delta := m.ResizeDrag.StartMouseY - mouseY
	newHeight := m.ResizeDrag.StartThumbTop + delta
	maxH := m.effectiveMaxHeight()
	if newHeight > maxH {
		newHeight = maxH
	}
	if newHeight < 5 {
		newHeight = 5
	}
	m.PanelHeight = newHeight
	if m.Expanded {
		vpH := m.ViewportHeight()
		m.Sv.SetSize(m.Sv.Width(), vpH)
		m.Sv.SetYOffset(m.Sv.YOffset())
	}
}

// effectiveMaxHeight returns the ceiling used for clamping.
func (m *PanelModel) effectiveMaxHeight() int {
	if m.maxHeight > 0 {
		return m.maxHeight
	}
	return panelMaxHeight(m.totalHeight)
}

// SetSize stores dimensions and adjusts the viewport and input bar.
func (m *PanelModel) SetSize(width, totalTermHeight int) {
	oldWidth := m.width
	m.width = width
	m.totalHeight = totalTermHeight

	svWidth := width - panelSideWidth
	m.outputWidth.Store(int32(svWidth))
	if oldWidth != width && width > 0 {
		m.Sv.SetSize(svWidth, m.Sv.Height())
		m.Sv.ReRenderWith(panelRenderFn())
	} else {
		m.Sv.SetSize(svWidth, m.Sv.Height())
	}

	// The Command box sits between the panel's side borders.
	m.inputSection.SetSize(width-panelSideWidth, panelInputBoxHeight)

	if m.Expanded {
		if m.PanelHeight == 0 {
			m.PanelHeight = totalTermHeight / 2
		}
		maxH := m.effectiveMaxHeight()
		if m.PanelHeight > maxH {
			m.PanelHeight = maxH
		}
		if m.PanelHeight < 5 {
			m.PanelHeight = 5
		}

		vpH := m.ViewportHeight()
		prevH := m.Sv.Height()
		m.Sv.SetSize(svWidth, vpH)
		if prevH == 0 && vpH > 0 {
			m.Sv.GotoBottom()
		} else if vpH > 0 {
			m.Sv.SetYOffset(m.Sv.YOffset())
		}
	}
}

// Init shows the last lines of the log file, then the new ones as they come.
func (m PanelModel) Init() tea.Cmd {
	return tea.Sequence(preloadPanelLog, waitForPanelLines(m.logSub))
}

// CanFocusInput reports whether there's a Command box to type in now.
func (m PanelModel) CanFocusInput() bool {
	return m.Expanded && m.HasInputBox() && !m.CommandInProgress()
}

// FocusInput gives the Command box the focus, if it can have it, and returns the
// command that blinks its cursor.
func (m *PanelModel) FocusInput() tea.Cmd {
	if !m.CanFocusInput() {
		return nil
	}
	m.InputFocused = true
	m.inputIdle = false
	cmd := m.Input.Focus()
	return tea.Batch(cmd, sinput.Blink)
}

// GetInputCursor returns the hardware cursor position relative to the panel's
// top-left corner, cursor shape, and whether to show it.
func (m PanelModel) GetInputCursor() (relX, relY int, shape tea.CursorShape, ok bool) {
	if !m.Expanded || !m.InputFocused || !m.Input.Focused() {
		return 0, 0, tea.CursorBar, false
	}
	vpH := m.PanelHeight - 4
	relY = vpH + 2
	relX = panelSideWidth/2 + m.inputSection.InputCursorX() // the box sits inside the panel's side
	if m.Input.IsOverwrite() {
		shape = tea.CursorBlock
	} else {
		shape = tea.CursorBar
	}
	return relX, relY, shape, true
}

// DragScrollbar scrolls the viewport to match the dragged thumb position.
func (m PanelModel) DragScrollbar(mouseY int, drag *ScrollbarDragState, sbAbsTopY int, info ScrollbarInfo) (PanelModel, bool) {
	total := m.Sv.TotalLineCount()
	visible := m.Sv.Height()
	if total <= visible {
		return m, false
	}
	maxOff := total - visible
	newOff, _ := drag.ScrollOffset(mouseY, sbAbsTopY, maxOff, info)
	if newOff == m.Sv.YOffset() {
		return m, false
	}
	m.Sv.GotoTop()
	m.Sv.ScrollDown(newOff)
	return m, true
}

// panelMaxHeight returns the maximum height the console panel may occupy.
func panelMaxHeight(totalTermHeight int) int {
	layout := GetLayout()
	shadowH := 0
	if ActiveAppearance().Shadow {
		shadowH = layout.ShadowHeight
	}
	usable := totalTermHeight - layout.ChromeHeight(1) - layout.BottomChrome(layout.HelplineHeight) - shadowH
	maxH := usable / 2
	if maxH < 3 {
		maxH = 3
	}
	return maxH
}
