package classic

import (
	"context"
	"io"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/linebatch"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/tui/components/sinput"
	"DockSTARTer2/internal/version"
)

// preloadPanelLog reads the last lines of the log file.
func preloadPanelLog() tea.Msg {
	const maxLines, maxBytes = 200, 256 * 1024
	f, err := os.Open(logger.GetLogFilePath())
	if err != nil {
		return nil
	}
	defer f.Close()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return nil
	}
	start := max(size-maxBytes, 0)
	data, err := io.ReadAll(io.NewSectionReader(f, start, size-start))
	if err != nil || len(data) == 0 {
		return nil
	}
	rows := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if start > 0 {
		rows = rows[1:] // it starts in the middle of a line
	}
	rows = rows[max(len(rows)-maxLines, 0):]
	lines := make([]logger.LogLine, len(rows))
	for i, text := range rows {
		lines[i] = logger.LogLine{Text: strings.TrimSuffix(text, "\r")}
	}
	return PanelLinesMsg{Lines: lines, Plain: true}
}

// waitForPanelLines blocks until the panel's own log subscription channel
// (ch, from logger.SubscribeLogLines -- see PanelModel.logSub) sends lines,
// then returns them as one message.
func waitForPanelLines(ch <-chan []logger.LogLine) tea.Cmd {
	return func() tea.Msg {
		lines, ok := <-ch
		if !ok {
			return nil
		}
		return PanelLinesMsg{Lines: lines}
	}
}

// ─── Command execution ────────────────────────────────────────────────────────

// readConsoleOutput returns what the running command has written since the last
// time, or ConsoleDoneMsg once it has ended.
func (m *PanelModel) readConsoleOutput() tea.Cmd {
	out := m.consoleOut
	done := ConsoleDoneMsg{ConfigChanged: m.consoleConfigChanged, AppsChanged: m.consoleAppsChanged}
	return func() tea.Msg {
		items, ended, _ := out.Next()
		if ended {
			return done
		}
		return ConsoleOutputMsg{Items: items}
	}
}

// replaceOutput replaces the command's live output with lines, keeping the
// lines shown before its first live output.
func (m *PanelModel) replaceOutput(lines []string) {
	m.lastLineTime = time.Now()
	if !m.Expanded {
		m.panelChanged = true
	}
	m.Sv.CommandRunning = false
	if m.replaceHeaderCount < 0 {
		m.replaceHeaderCount = m.Sv.TotalLineCount()
	}
	m.Sv.ReplaceTailLines(m.replaceHeaderCount, lines, panelRenderFn())
}

// isDS2Prefix reports whether tok is a name DS2 is run by: its program's
// (e.g. "dockstarter2"), "ds2", or "ds".
func isDS2Prefix(tok string) bool {
	lower := strings.ToLower(tok)
	cmdName := strings.ToLower(version.CommandName)
	return lower == cmdName || lower == "ds2" || lower == "ds"
}

// panelTask is what a line typed in the Command box runs. Its output goes to out;
// it logs and asks through ctx.
type panelTask func(ctx context.Context, out io.Writer) error

// submitCommand runs line, typed in the Command box: "!" in front makes it a shell
// command, "!!" one to run with sudo, and without either it's a DS2 command. What it
// writes shows in the panel, which takes no other command meanwhile. It goes on if
// the session ends.
func (m *PanelModel) submitCommand(line string) tea.Cmd {
	m.consoleConfigChanged, m.consoleAppsChanged = false, false
	var task panelTask
	var err error
	if command, ok := strings.CutPrefix(line, "!!"); ok {
		task, err = m.shellTask(strings.TrimSpace(command), true)
	} else if command, ok := strings.CutPrefix(line, "!"); ok {
		task, err = m.shellTask(strings.TrimSpace(command), false)
	} else {
		task, err = m.ds2Task(line)
	}
	if err != nil {
		task = func(context.Context, io.Writer) error { return err }
	}

	name := "Console command"
	if m.PanelMode == "system" {
		name = "System Console command"
	}
	// The command's lines and live output share one queue, so live output never
	// overtakes the lines written before it.
	out := linebatch.New()
	width := m.outputWidth
	ctx := console.WithPanelWriter(m.inSession(context.Background()), out)
	ctx = console.WithReplaceOutputFunc(ctx, out.Replace)
	ctx = console.WithOutputWidth(ctx, func() int { return int(width.Load()) })

	m.running = true
	m.consoleOut = out
	m.replaceHeaderCount = -1
	m.titleSpinner.Start()
	go func() {
		defer logger.Recover(ctx)
		defer out.Close()
		logger.Notice(ctx, name+": '{{|UserCommand|}}%s{{[-]}}'", console.Literal(line))
		_ = logger.Report(ctx, task(ctx, out))
	}()
	return m.readConsoleOutput()
}

// ds2Task returns the task that runs a DS2 command line, its command name in front or
// not.
func (m *PanelModel) ds2Task(line string) (panelTask, error) {
	args, err := commands.SplitLine(line)
	if err != nil {
		return nil, logger.Errorf("Error in command line '{{|UserCommand|}}%s{{[-]}}': %s.", console.Literal(line), logger.ErrorText(err))
	}
	if len(args) > 0 && isDS2Prefix(args[0]) {
		args = args[1:]
	}
	groups, err := commands.Parse(args)
	if err != nil {
		return nil, err
	}

	needsSudo := false
	for _, g := range groups {
		switch {
		case m.PanelMode == "console" && !commands.IsConsoleSafe(g.Command):
			// Such as --config-panel and --server, which would let a remote
			// user give themselves more access.
			return nil, logger.Errorf("Command '{{|UserCommand|}}%s{{[-]}}' is not permitted in Console mode.", g.Command)
		case commands.IsConsoleBlocked(g.Command):
			return nil, logger.Errorf("Command '{{|UserCommand|}}%s{{[-]}}' cannot be run from the console.", g.Command)
		}
		needsSudo = needsSudo || commands.IsRequiresSudo(g.Command)
	}
	m.consoleConfigChanged = commands.GroupsNeedConfigReload(groups)
	m.consoleAppsChanged = commands.GroupsNeedAppsRefresh(groups)

	clientIP, connType, sessionKey, graphics := m.clientIP, m.connType, m.sessionKey, m.graphicsSupported
	return func(ctx context.Context, _ io.Writer) error {
		if needsSudo && connType != "local" {
			if err := verifySudo(ctx, line); err != nil {
				return err
			}
		}
		// It takes the edit lock for each group that needs it, as the command
		// line does: the groups before one that can't have it still run.
		commands.Execute(ctx, groups, clientIP, connType, sessionKey, graphics)
		return nil
	}, nil
}

// ─── Update ───────────────────────────────────────────────────────────────────

func (m PanelModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case sinput.PasteMsg, sinput.CutMsg, sinput.SelectAllMsg:
		if m.InputEditing() {
			return m, m.updateInput(msg)
		}
		return m, nil

	case ConfigChangedMsg:
		m.PanelMode = EffectivePanelMode(msg.Config, m.connType)
		if m.PanelMode == "none" {
			m.Expanded = false
		}
		m.SetSize(m.width, m.totalHeight)
		return m, nil

	case PanelLinesMsg:
		m.lastLineTime = time.Now()
		if !m.Expanded {
			m.panelChanged = true
		}
		// The lines as this session's line characters setting shows them.
		lineChars := GetActiveContext().LineCharacters
		var rows []string
		for _, line := range msg.Lines {
			rows = append(rows, strings.Split(line.For(lineChars), "\n")...)
		}
		m.Sv.AppendLines(rows, msg.Plain, panelRenderFn())
		if msg.Plain {
			return m, nil // the log file's; Init waits for what comes next
		}
		return m, waitForPanelLines(m.logSub)

	case ConsoleOutputMsg:
		for _, it := range msg.Items {
			if it.Replace {
				m.replaceOutput(it.Lines)
				continue
			}
			m.lastLineTime = time.Now()
			if !m.Expanded {
				m.panelChanged = true
			}
			m.Sv.CommandRunning = true
			m.Sv.AppendLines(it.Lines, it.Plain, panelRenderFn())
		}
		if m.consoleOut == nil {
			return m, nil
		}
		cmd := m.readConsoleOutput()
		return m, cmd

	case ConsoleDoneMsg:
		m.running = false
		m.consoleOut = nil
		m.replaceHeaderCount = -1
		m.Sv.CommandRunning = false
		m.Sv.ClearSpinner()
		return m, nil

	case TogglePanelMsg:
		m.Expanded = !m.Expanded
		if m.Expanded {
			m.panelChanged = false
			m.SetSize(m.width, m.totalHeight)
			m.Sv.GotoBottom()
		}
		return m, nil

	case LayerHitMsg:
		if strings.HasSuffix(msg.ID, ".sb.up") {
			if m.Expanded && msg.Button != HoverButton {
				m.Sv.ScrollUp(1)
			}
			return m, nil
		}
		if strings.HasSuffix(msg.ID, ".sb.down") {
			if m.Expanded && msg.Button != HoverButton {
				m.Sv.ScrollDown(1)
			}
			return m, nil
		}
		if strings.HasSuffix(msg.ID, ".sb.above") {
			if m.Expanded && msg.Button != HoverButton {
				m.Sv.HalfPageUp()
			}
			return m, nil
		}
		if strings.HasSuffix(msg.ID, ".sb.below") {
			if m.Expanded && msg.Button != HoverButton {
				m.Sv.HalfPageDown()
			}
			return m, nil
		}
		if msg.ID == IDConsoleInput && msg.Button == tea.MouseRight {
			// Titled as the box is, not by its prompt.
			var help *HelpContext
			if msg.Hit != nil {
				help = msg.Hit.Help
			}
			return m, ShowInputContextMenuWithTitle(*m.Input, "Command", help, msg.X, msg.Y, m.width, m.totalHeight)
		}
		if msg.ID == panelZoneID {
			return m, func() tea.Msg { return TogglePanelMsg{} }
		}

	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			m.ResizeDrag.StartDrag(msg.Y, m.PanelHeight, ScrollbarInfo{})
			if !m.Expanded {
				m.Expanded = true
				m.PanelHeight = 1
				m.SetSize(m.width, m.totalHeight)
				m.ResizeDrag.StartThumbTop = 1
				m.Sv.GotoBottom()
			}
			return m, nil
		}

	case tea.MouseReleaseMsg:
		if m.ResizeDrag.Dragging {
			m.ResizeDrag.StopDrag()
			m.SetSize(m.width, m.totalHeight)
			return m, nil
		}
		if m.Input.IsSelecting() {
			// The Command box's text drag ends.
			_, cmd := m.inputSection.Update(msg)
			return m, cmd
		}

	case tea.MouseMotionMsg:
		// Applied unconditionally on every event -- the render itself (not
		// this state update) is what gets coalesced during a fast drag, at
		// the AppModel level.
		if m.ResizeDrag.Dragging {
			m.applyDragY(msg.Y)
			return m, nil
		}
		if m.Input.IsSelecting() {
			// The Command box's text drag extends the selection.
			_, cmd := m.inputSection.Update(msg)
			return m, cmd
		}

	case tea.MouseWheelMsg:
		if m.Expanded {
			if msg.Button == tea.MouseWheelUp {
				m.Sv.ScrollUp(3)
				return m, nil
			}
			if msg.Button == tea.MouseWheelDown {
				m.Sv.ScrollDown(3)
				return m, nil
			}
		}

	case tea.KeyPressMsg:
		if m.Focused && m.InputFocused {
			return m.updateInputFocused(msg)
		}
		if m.Expanded {
			switch {
			case key.Matches(msg, Keys.Home):
				m.Sv.GotoTop()
				return m, nil
			case key.Matches(msg, Keys.End):
				m.Sv.GotoBottom()
				return m, nil
			}
		}
	}

	var cmd tea.Cmd
	if m.Expanded {
		cmd = m.Sv.ViewUpdate(msg)
	}
	return m, cmd
}

// updateInputFocused handles key events when the input bar has focus.
func (m PanelModel) updateInputFocused(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.inputIdle {
		switch {
		case key.Matches(msg, Keys.Esc):
			m.InputFocused = false
			m.inputIdle = false
		case key.Matches(msg, Keys.EditInput), key.Matches(msg, Keys.Enter):
			m.inputIdle = false
			cmd := m.Input.Focus()
			return m, tea.Batch(cmd, sinput.Blink)
		}
		return m, nil
	}
	switch {
	case key.Matches(msg, Keys.StopEditing):
		m.Input.Blur()
		m.inputIdle = true
		return m, nil

	case key.Matches(msg, Keys.Up):
		if len(m.history) == 0 {
			return m, nil
		}
		if m.historyIdx == -1 {
			m.historyDraft = m.Input.Value()
			m.historyIdx = len(m.history) - 1
		} else if m.historyIdx > 0 {
			m.historyIdx--
		}
		m.Input.SetValue(m.history[m.historyIdx])
		m.Input.CursorEnd()
		return m, nil

	case key.Matches(msg, Keys.Down):
		if m.historyIdx == -1 {
			return m, nil
		}
		m.historyIdx++
		if m.historyIdx >= len(m.history) {
			m.historyIdx = -1
			m.Input.SetValue(m.historyDraft)
		} else {
			m.Input.SetValue(m.history[m.historyIdx])
		}
		m.Input.CursorEnd()
		return m, nil

	case key.Matches(msg, Keys.Enter):
		cmdStr := strings.TrimSpace(m.Input.Value())
		if cmdStr == "" {
			return m, nil
		}
		m.history = append(m.history, cmdStr)
		m.historyIdx = -1
		m.historyDraft = ""
		m.Input.SetValue("")
		m.Input.Blur()
		m.InputFocused = false

		// Show the submitted command in the scrollback, matching the input
		// prompt's own "text starts immediately after >" spacing.
		m.Sv.AppendLines([]string{">{{|RunningCommand|}}" + console.Literal(cmdStr) + "{{[-]}}"}, false, panelRenderFn())

		cmd := m.submitCommand(cmdStr)
		return m, cmd
	}

	return m, m.updateInput(msg)
}

// updateInput passes msg to the Command box's field and keeps the result.
func (m *PanelModel) updateInput(msg tea.Msg) tea.Cmd {
	inp, cmd := m.Input.Update(msg)
	*m.Input = inp
	return cmd
}
