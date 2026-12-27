package tui

import (
	"context"
	"sync/atomic"
	"time"

	"charm.land/bubbles/v2/progress"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/linebatch"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/tui/components/streamvp"
)

// TaskStatus defines the state of a background task
type TaskStatus int

const (
	StatusWaiting TaskStatus = iota
	StatusInProgress
	StatusCompleted
)

// Task represents a structured progress item
type Task struct {
	Label     string
	Command   string
	Apps      []string
	Status    TaskStatus
	ActiveApp string
}

// ProgramBoxModel represents a dialog that displays streaming program output
type ProgramBoxModel struct {
	title   string
	command string // Command being executed (displayed above output)
	// commandRaw and subtitleRaw are the command line and subtitle as given,
	// with any console.FlagsMark not yet filled in (expandFlags).
	commandRaw, subtitleRaw string
	sv                      streamvp.Model
	titleSpinner            displayengine.TitleSpinner // title-bar spinner (advanced by global tick)
	done                    bool
	err                     error
	width                   int
	height                  int

	// SuccessMsg and FailureMsg are what closing the box results in after its task
	// succeeded, or didn't: a message for the screen under it.
	SuccessMsg, FailureMsg tea.Msg
	// task is what the box runs once it's shown, and unstarted what runs instead
	// if the session ends before that. claimed is set by whichever comes first.
	task      func(context.Context) error
	unstarted func()
	claimed   atomic.Bool
	// outputWidth is how many columns the output has, for the task.
	outputWidth atomic.Int32
	focused     bool
	ctx         context.Context
	// session is the one the box is shown in.
	session *AppModel
	// questions are what's asked over the output, the first one shown.
	questions []question

	// taskCancel ends the task's context: closing the box stops a task that
	// doesn't end by itself (see console.IsFollowMode).
	taskCancel context.CancelFunc

	// Progress tracking
	Tasks    []Task
	Percent  float64
	progress progress.Model

	// headerLineCount is how many lines came before the task's live output, -1
	// without any yet.
	headerLineCount int

	Scroll displayengine.Scrollbar

	// outer draws the box's title, buttons and the sections below.
	outer           *displayengine.MenuModel
	subtitleSection *displayengine.MenuModel
	commandSection  *displayengine.MenuModel
	viewportSection *displayengine.MenuModel
	headerSection   *displayengine.MenuModel // Tasks and Percent
}

// UpdateTaskMsg updates a task's status or active app
type UpdateTaskMsg struct {
	Label     string
	Status    TaskStatus
	ActiveApp string
}

// UpdatePercentMsg updates the progress bar percentage
type UpdatePercentMsg struct {
	Percent float64
}

// SetProgramBoxHeaderMsg changes the subtitle and command line, for a task that
// only knows them once it has asked something.
type SetProgramBoxHeaderMsg struct {
	Subtitle string
	Command  string
}

// outputItemsMsg carries everything a running task queued since the last batch,
// in order: runs of lines, and live output replacing the last.
type outputItemsMsg struct{ items []linebatch.Item }

// outputDoneMsg tells that the task has ended.
type outputDoneMsg struct{ err error }

// boxMsg carries a message from box's task, which is for box whichever dialog is
// on top.
type boxMsg struct {
	box *ProgramBoxModel
	msg tea.Msg
}

// questionDialog is a dialog that can be asked over a program box's output.
type questionDialog interface {
	tea.Model
	ViewStringer
	LayeredView
	SpinnerAdvancer
	displayengine.HitRegionProvider
	SetSize(width, height int)
	SetFocused(focused bool)
	ClearProcessingState()
}

// question is a dialog asked over the box's output. answer gets its result.
type question struct {
	dialog questionDialog
	answer func(result any)
}

// NewProgramBoxModel creates a program box. subtitle and command may have a
// console.FlagsMark (see CmdLine).
func NewProgramBoxModel(title, subtitle, command string) *ProgramBoxModel {
	m := &ProgramBoxModel{
		title:           title,
		command:         console.ExpandFlagsMark(command, nil),
		commandRaw:      command,
		subtitleRaw:     subtitle,
		sv:              streamvp.New(),
		Tasks:           []Task{},
		focused:         true,
		ctx:             context.Background(),
		Scroll:          displayengine.Scrollbar{ID: "programbox_viewport"},
		headerLineCount: -1,
	}
	m.titleSpinner.Start()

	m.progress = progress.New()

	outer := displayengine.NewMenuModel("programbox_dialog", title, "", nil)
	outer.SetMaximized(true)
	outer.SetIsDialog(true)
	outer.SetTitleSpinnerIndicator(m.currentSpinnerIndicators)
	// The OK button comes once the task has ended (see fromTask).
	m.subtitleSection = displayengine.NewPlainTextSection("programbox_subtitle", console.ExpandFlagsMark(subtitle, nil))
	outer.AddContentSection(m.subtitleSection)
	m.headerSection = newProgramBoxHeaderSection("programbox_header", m)
	outer.AddContentSection(m.headerSection)
	m.commandSection = newProgramBoxCommandSection("programbox_command", m)
	outer.AddContentSection(m.commandSection)
	m.viewportSection = newStreamOutputSection("programbox_viewport", m)
	outer.AddContentSection(m.viewportSection)
	m.outer = outer

	return m
}

// okButtons returns the OK button that closes the box. Esc and the title bar's
// [x] do what it does.
func (m *ProgramBoxModel) okButtons() []displayengine.ButtonDef {
	return []displayengine.ButtonDef{
		{Label: "OK", ZoneID: "btn-select", Action: func() tea.Msg {
			if m.taskCancel != nil {
				m.taskCancel()
			}
			result := m.SuccessMsg
			if m.err != nil {
				result = m.FailureMsg
			}
			if result == nil {
				result = true
			}
			return displayengine.CloseDialogMsg{Result: result}
		}, Help: "Dismiss and return."},
	}
}

// pbRenderFn returns what streamvp draws a program box's lines with: the program box's
// own tint. Plain lines are drawn as they are.
func pbRenderFn() streamvp.RenderFunc {
	return func(raw string, plain bool) string {
		var rendered string
		console.ActivateTintForElement("programbox", func() {
			if plain {
				rendered = displayengine.RenderConsolePlain(raw, displayengine.GetStyles().Console)
			} else {
				rendered = displayengine.RenderConsoleText(raw, displayengine.GetStyles().Console)
			}
		})
		return rendered
	}
}

// AddTask adds a task category to the progress header
func (m *ProgramBoxModel) AddTask(label, command string, apps []string) {
	m.Tasks = append(m.Tasks, Task{
		Label:   label,
		Command: command,
		Apps:    apps,
		Status:  StatusWaiting,
	})
}

// UpdateTaskStatus updates a task's state and active app
func (m *ProgramBoxModel) UpdateTaskStatus(label string, status TaskStatus, activeApp string) {
	for i, t := range m.Tasks {
		if t.Label == label {
			m.Tasks[i].Status = status
			m.Tasks[i].ActiveApp = activeApp
			break
		}
	}
}

// SetPercent updates the progress bar percentage (0.0 to 1.0)
func (m *ProgramBoxModel) SetPercent(percent float64) {
	m.Percent = percent
}

// IsMaximized: a program box takes all the room there is.
func (m *ProgramBoxModel) IsMaximized() bool { return true }

// WithDialogType sets the dialog type for title area styling (e.g. displayengine.DialogTypeSuccess).
func (m *ProgramBoxModel) WithDialogType(t displayengine.DialogType) *ProgramBoxModel {
	m.outer.SetDialogType(t)
	return m
}

// SetTask sets what the box runs once it's shown. Its output goes to the box.
func (m *ProgramBoxModel) SetTask(task func(context.Context) error) { m.task = task }

// whenOver has f run when the task has ended, or instead of it when the session
// ends before it starts.
func (m *ProgramBoxModel) whenOver(f func()) {
	task := m.task
	m.task = func(ctx context.Context) error {
		defer f()
		return task(ctx)
	}
	m.unstarted = f
}

// SetContext sets the context that the task's is made from.
func (m *ProgramBoxModel) SetContext(ctx context.Context) {
	m.ctx = ctx
	m.expandFlags()
}

// useSession makes s the session that the box is shown in: its task runs with
// s's flags and asks there. s's colors have to be active.
func (m *ProgramBoxModel) useSession(s *AppModel) {
	m.session = s
	m.SetContext(s.inSession(m.ctx))
	output := displayengine.OutputConsoleStyle()
	m.sv.SetStyle(lipgloss.NewStyle().
		Background(output.GetBackground()).
		Foreground(output.GetForeground()))
	m.viewportSection.SetSectionOwnBackground(output)
}

// Send gives msg to the box, from the task.
func (m *ProgramBoxModel) Send(msg tea.Msg) { m.session.Send(boxMsg{box: m, msg: msg}) }

// Choice asks for one of choices over the box's output, from the task, and
// returns its index, -1 without an answer.
func (m *ProgramBoxModel) Choice(title, question string, choices ...string) int {
	return m.session.choose(title, question, choices...)
}

// claim reports whether the task is still to start. Only the first call gets it.
func (m *ProgramBoxModel) claim() bool { return m.claimed.CompareAndSwap(false, true) }

// abandon is called when the session has ended: a task that hasn't started never
// will.
func (m *ProgramBoxModel) abandon() {
	if m.claim() && m.unstarted != nil {
		m.unstarted()
	}
}

// expandFlags fills the subtitle's and command line's flags in from the
// flags the task runs with.
func (m *ProgramBoxModel) expandFlags() {
	f := console.SessionFlagsFrom(m.ctx)
	if m.subtitleSection != nil {
		m.subtitleSection.SetPlainText(console.ExpandFlagsMark(m.subtitleRaw, f))
	}
	m.command = console.ExpandFlagsMark(m.commandRaw, f)
}

// appendOutputLines adds a run of the task's lines to the viewport, plain ones
// shown as they are. New output doesn't scroll the view while the scrollbar is
// being dragged.
func (m *ProgramBoxModel) appendOutputLines(lines []string, plain bool) {
	m.sv.SetFollowFrozen(m.Scroll.Drag.Dragging)
	m.sv.CommandRunning = true
	m.sv.AppendLines(lines, plain, pbRenderFn())
}

// replaceOutputLines replaces the task's live output, keeping the lines shown
// before its first.
func (m *ProgramBoxModel) replaceOutputLines(lines []string) {
	m.sv.SetFollowFrozen(m.Scroll.Drag.Dragging)
	m.sv.CommandRunning = false
	if m.headerLineCount < 0 {
		m.headerLineCount = m.sv.TotalLineCount()
	}
	m.sv.ReplaceTailLines(m.headerLineCount, lines, pbRenderFn())
}

// SetFocused gives the focus to the box, or to the question that's open over it.
func (m *ProgramBoxModel) SetFocused(focused bool) {
	m.focused = focused
	m.outer.SetFocused(focused)
	if m.asking() {
		m.questions[0].dialog.SetFocused(focused)
	}
}

func (m *ProgramBoxModel) IsFocused() bool { return m.focused }

// IsDragging reports whether the viewport's scrollbar, which outer doesn't know
// of, or anything in outer is being dragged.
func (m *ProgramBoxModel) IsDragging() bool {
	return m.Scroll.Drag.Dragging || m.outer.IsDragging()
}

// FocusTitleBar, BlurTitleBar and TitleBarFocused implement
// displayengine.TitleBarFocusable with outer's title bar.
func (m *ProgramBoxModel) FocusTitleBar()        { m.outer.FocusTitleBar() }
func (m *ProgramBoxModel) BlurTitleBar()         { m.outer.BlurTitleBar() }
func (m *ProgramBoxModel) TitleBarFocused() bool { return m.outer.TitleBarFocused() }

// Init starts the task.
func (m *ProgramBoxModel) Init() tea.Cmd {
	if m.task == nil {
		return nil
	}
	task := m.task
	m.task = nil // it runs once
	m.sv.CommandRunning = true
	if console.IsFollowMode(m.ctx) {
		m.outer.SetButtons(m.okButtons())
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.taskCancel = cancel
	return func() tea.Msg {
		defer cancel()
		if !m.claim() {
			return nil
		}
		// One queue for the lines and the live output keeps them in order. What
		// comes while the program is busy goes to it as one batch.
		out := linebatch.New()
		sent := make(chan struct{})
		go func() {
			defer close(sent)
			for {
				items, done, _ := out.Next()
				if done {
					return
				}
				m.Send(outputItemsMsg{items: items})
			}
		}()
		ctx := console.WithReplaceOutputFunc(console.WithTUIWriter(ctx, out), out.Replace)
		ctx = console.WithOutputWidth(ctx, func() int { return int(m.outputWidth.Load()) })
		err := logger.Report(ctx, task(ctx))
		_ = out.Close()
		<-sent
		return boxMsg{box: m, msg: outputDoneMsg{err: err}}
	}
}

// fromTask takes in what the task sent.
func (m *ProgramBoxModel) fromTask(msg tea.Msg) {
	switch msg := msg.(type) {
	case outputItemsMsg:
		for _, it := range msg.items {
			if it.Replace {
				m.replaceOutputLines(it.Lines)
			} else {
				m.appendOutputLines(it.Lines, it.Plain)
			}
		}
		m.viewportSection.InvalidateCache()
	case outputDoneMsg:
		m.done, m.err = true, msg.err
		m.titleSpinner.Stop()
		m.sv.CommandRunning = false
		m.sv.ClearSpinner()
		m.viewportSection.InvalidateCache()
		m.outer.SetButtons(m.okButtons())
		m.outer.SetSize(m.width, m.height)
	case UpdateTaskMsg:
		m.UpdateTaskStatus(msg.Label, msg.Status, msg.ActiveApp)
		m.headerSection.InvalidateCache()
	case UpdatePercentMsg:
		m.SetPercent(msg.Percent)
		m.headerSection.InvalidateCache()
	case SetProgramBoxHeaderMsg:
		m.subtitleRaw, m.commandRaw = msg.Subtitle, msg.Command
		m.expandFlags()
		// They may need more rows, or fewer.
		m.outer.SetSize(m.width, m.height)
	}
	// outer draws from a cache of its own, before it looks at the sections'.
	m.outer.InvalidateCache()
}

// asking reports whether a question is open over the output.
func (m *ProgramBoxModel) asking() bool { return len(m.questions) > 0 }

// ask shows q over the output, once those before it are answered.
func (m *ProgramBoxModel) ask(q question) tea.Cmd {
	m.questions = append(m.questions, q)
	if len(m.questions) > 1 {
		return nil
	}
	return m.showQuestion()
}

func (m *ProgramBoxModel) showQuestion() tea.Cmd {
	d := m.questions[0].dialog
	d.SetFocused(m.focused)
	d.SetSize(m.width, m.height)
	return d.Init()
}

// answerQuestion closes the open question with result, and shows the next one.
func (m *ProgramBoxModel) answerQuestion(result any) tea.Cmd {
	q := m.questions[0]
	m.questions = m.questions[1:]
	q.answer(result)
	if !m.asking() {
		return nil
	}
	return m.showQuestion()
}

// Update implements tea.Model. An open question gets everything.
func (m *ProgramBoxModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	if m.asking() {
		_, cmd = m.questions[0].dialog.Update(msg)
	} else {
		_, cmd = m.outer.Update(msg)
	}
	return m, cmd
}

// AdvanceSpinners advances the spinners in the title bar, the output, the buttons
// and an open question, and reports whether any did.
func (m *ProgramBoxModel) AdvanceSpinners(now time.Time) bool {
	advanced := m.outer.AdvanceSpinners(now)
	if m.asking() && m.questions[0].dialog.AdvanceSpinners(now) {
		advanced = true
	}
	title, output := m.titleSpinner.AdvanceSpinner(now), m.sv.AdvanceSpinner(now)
	if title || output {
		m.viewportSection.InvalidateCache()
		m.outer.InvalidateCache()
		advanced = true
	}
	return advanced
}

// currentSpinnerIndicators returns the left and right spinner frame characters for the title bar,
// or "" when the spinner is disabled or the task is complete.
func (m *ProgramBoxModel) currentSpinnerIndicators() (left, right string) {
	if m.done {
		return "", ""
	}
	return m.titleSpinner.Indicators()
}

// ClearProcessingState stops the spinner of the item that a context menu or help
// opened from, once they close.
func (m *ProgramBoxModel) ClearProcessingState() {
	m.outer.ClearProcessingState()
	if m.asking() {
		m.questions[0].dialog.ClearProcessingState()
	}
}
