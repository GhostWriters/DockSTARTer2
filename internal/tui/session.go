package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	semstyle "github.com/GhostWriters/semstyle"
	"github.com/charmbracelet/colorprofile"
	"golang.org/x/term"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/basicterm"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/update"
)

// A session is one running AppModel: the menus in this process's own terminal, or
// in one of the SSH and web clients that a server has at the same time.
var (
	sessionsMu sync.Mutex
	sessions   []*AppModel // running, oldest first
	users      int         // sessions starting or running
	ownUsers   int         // those of them in this process's own terminal

	// sessionsWG counts the sessions whose cleanup isn't done yet.
	sessionsWG sync.WaitGroup

	// The own terminal's state before a session took it over, for
	// EmergencyShutdown.
	initialInputState, initialOutputState *term.State
)

// WindowSizeEvent carries a terminal resize notification from a remote session.
type WindowSizeEvent struct {
	Width  int
	Height int
}

// ProgramOptions tells how a session reaches its terminal. Empty, that's this
// process's own.
type ProgramOptions struct {
	Input  io.Reader
	Output io.Writer
	// WindowSize brings each new size of a remote terminal.
	WindowSize <-chan WindowSizeEvent
	// Environ is the environment of a remote session: TERM and COLORTERM for
	// its colors, and the DS2_* variables that the server describes it with.
	Environ []string
	// InitialWidth and InitialHeight are a remote terminal's size to start
	// with, 0 when unknown.
	InitialWidth  int
	InitialHeight int
	// WebOutbound takes JSON messages for the browser of a web session.
	WebOutbound chan<- []byte
	// WebToken finds what a web session's browser has set, such as its
	// refresh rate.
	WebToken string
}

// tuiBegin prepares the process for a session to start: questions and shutting
// down go through the menus while there's one. own tells that it takes over the
// process's terminal, which log lines then stay off.
func tuiBegin(own bool) {
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	if own {
		ownUsers++
		logger.TUIMode.Store(true)
	}
	if users++; users > 1 {
		return
	}
	// For work that isn't a session's own, whose context would have it (see
	// inSession).
	console.TUIConfirm = func(title, question string, defaultYes bool) bool {
		m := lastSession()
		return m != nil && m.confirm(title, question, defaultYes)
	}
	console.TUIPrompt = func(title, question string, sensitive bool, value console.PromptValue) (string, error) {
		m := lastSession()
		if m == nil {
			return "", console.ErrUserAborted
		}
		return m.promptText(title, question, sensitive, value)
	}
	console.TUIShutdown = Shutdown
	console.TUIEmergencyShutdown = EmergencyShutdown
	console.SetTUIEnabled(true)
}

// tuiEnd undoes tuiBegin.
func tuiEnd(own bool) {
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	if own {
		if ownUsers--; ownUsers == 0 {
			logger.TUIMode.Store(false)
		}
	}
	if users--; users > 0 {
		return
	}
	console.TUIConfirm = nil
	console.TUIPrompt = nil
	console.TUIShutdown = nil
	console.TUIEmergencyShutdown = nil
	console.SetTUIEnabled(false)
}

// opening is what a session starts with.
type opening struct {
	// screens makes the first screen, and those under it for Back to go to,
	// outermost first.
	screens func(ctx context.Context, connType string) (first ScreenModel, under []ScreenModel)
	// box makes a program box to run on its own, without screens.
	box func() *ProgramBoxModel
	// root: the first screen has no Back.
	root bool
}

// openMenu opens the page that a "--menu" value names, the main menu when it
// names none. "edit-global" and "edit-app:<app>" name the variable editor.
func openMenu(target string) opening {
	if target == "edit-global" {
		return openEditor("", false)
	}
	if app, ok := strings.CutPrefix(target, "edit-app:"); ok {
		return openEditor(app, false)
	}
	page, root := resolveMenuTarget(target)
	entry, ok := screenRegistry[page]
	if !ok {
		entry, root = screenRegistry["main"], false
	}
	return opening{root: root, screens: func(_ context.Context, connType string) (ScreenModel, []ScreenModel) {
		var under []ScreenModel
		if !root {
			under = parentStack(entry, connType)
		}
		return entry.create(root, connType), under
	}}
}

// openEditor opens the variable editor on appName's variables, or on the global
// ones for "".
func openEditor(appName string, root bool) opening {
	return opening{root: root, screens: func(_ context.Context, connType string) (ScreenModel, []ScreenModel) {
		var under []ScreenModel
		if !root {
			parents := []string{"main", "config"}
			if appName != "" {
				parents = append(parents, "app-select")
			}
			under = parentStack(&screenEntry{parents: parents}, connType)
		}
		return editorFactory(appName, navigateBack, !root, connType), under
	}}
}

// openValue opens the Set Value screen of one variable (see newVarValueScreen).
func openValue(appName, varName, file string) opening {
	return opening{root: true, screens: func(ctx context.Context, _ string) (ScreenModel, []ScreenModel) {
		return newVarValueScreen(ctx, appName, varName, file, tea.Quit), nil
	}}
}

// navigateBack goes back to the screen below.
func navigateBack() tea.Msg { return NavigateBackMsg{} }

// Start runs the menus, opening the page that startMenu names (see openMenu).
func Start(ctx context.Context, startMenu string, opts ...ProgramOptions) error {
	var options ProgramOptions
	if len(opts) > 0 {
		options = opts[0]
	}
	return runSession(ctx, options, openMenu(startMenu))
}

// StartEditor runs the menus, opening the variable editor on appName's
// variables, or on the global ones for "". isRoot leaves out the menus that lead
// to it, so Back exits.
func StartEditor(ctx context.Context, appName string, isRoot bool) error {
	return runSession(ctx, ProgramOptions{}, openEditor(appName, isRoot))
}

// StartVarEditor runs the menus with only the Set Value screen for varName in
// file. appName is the app of an APP:VAR name, "" otherwise.
func StartVarEditor(ctx context.Context, appName, varName, file string) error {
	return runSession(ctx, ProgramOptions{}, openValue(appName, varName, file))
}

// StartForSession is Start for a caller that runs the program itself. The caller
// must call finish once, after the program has ended.
func StartForSession(ctx context.Context, startMenu string, opts ProgramOptions) (program *tea.Program, finish func(), err error) {
	m, err := newSession(ctx, opts, openMenu(startMenu))
	if err != nil {
		return nil, nil, err
	}
	return m.program, m.finish, nil
}

// RunProgramBox runs task in a program box on its own, returning its error once
// the user has closed it.
func RunProgramBox(ctx context.Context, title, subtitle, command string, task func(context.Context) error) error {
	box := newTaskBox(title, subtitle, command, task)
	box.SetContext(ctx)
	if err := runSession(ctx, ProgramOptions{}, opening{root: true, box: func() *ProgramBoxModel { return box }}); err != nil {
		return err
	}
	if !box.done && ctx.Err() != nil {
		return ctx.Err()
	}
	return box.err
}

// RunCommand runs task in a program box: one that opens in the session ctx is
// from, or on its own without one.
func RunCommand(ctx context.Context, title, subtitle, command string, task func(context.Context) error) error {
	m := sessionFrom(ctx)
	if m == nil {
		return RunProgramBox(ctx, title, subtitle, command, task)
	}
	// Waiting for the task has a console command's groups run one after another,
	// as on the command line.
	done := make(chan error, 1)
	box := newTaskBox(title, subtitle, command, func(ctx context.Context) error {
		err := logger.Report(ctx, task(ctx))
		done <- err
		return err
	})
	box.SetContext(ctx)
	box.unstarted = func() { done <- console.ErrUserAborted }
	m.Send(displayengine.ShowDialogMsg{Dialog: box})
	select {
	case err := <-done:
		return err
	case <-m.exited:
		box.abandon()
		return <-done
	}
}

// newSession builds a session that opens open. Its program is ready to run; once
// that has ended, finish has to be called.
func newSession(ctx context.Context, opts ProgramOptions, open opening) (m *AppModel, err error) {
	clientIP, connType := parseClientInfo(opts.Environ)
	sessionKey := parseSessionKey(opts.Environ)
	conf := config.LoadAppConfig()
	if open.box == nil {
		// Shows what it does, so before the menus take over the terminal.
		if err := appenv.EnsureEnv(ctx, conf); err != nil {
			return nil, err
		}
	}

	own := opts.Input == nil
	// Before anything is built: tints have to be deferred to rendering.
	tuiBegin(own)
	ctx, cancel := context.WithCancel(console.WithConnType(ctx, connType))
	defer func() {
		if m == nil {
			cancel()
			tuiEnd(own)
		}
	}()
	if connType != "local" && !console.SameMachine(clientIP) {
		context.AfterFunc(ctx, console.BlockFileLinks())
	}

	root := open.root
	build := func() (*AppModel, error) {
		// What's built below may resolve colors already. Rendering activates the
		// tint itself, so this ends before the program runs.
		defer console.BeginTint(connType, "menu")()
		applyAppearance(ctx, connType, conf)
		cfg := displayengine.CurrentConfig()
		if open.box != nil {
			return NewAppModelStandalone(ctx, cfg, clientIP, connType, sessionKey, opts.Environ, open.box()), nil
		}

		first, under := open.screens(ctx, connType)
		var start tea.Msg
		if first.IsDestructive() && !sessionlocks.Sessions.AcquireEditLock(clientIP, first.Title(), sessionlocks.SourceMenu, connType, sessionKey) {
			info := sessionlocks.Sessions.ReadEditInfo()
			if own && root {
				return nil, logger.Errorf("%s", strings.Join(sessionlocks.EditLockLines(info,
					"Cannot open '{{|UserCommand|}}"+console.Literal(first.Title())+"{{[-]}}' while the configuration is being edited."), "\n"))
			}
			start = ShowMessageDialogMsg{Title: "Resource Busy", Message: editLockBusyMsg(info, first.Title()), Type: MessageError}
			first, under = openMenu("").screens(ctx, connType)
			root = false
		}
		m := NewAppModel(ctx, cfg, clientIP, connType, sessionKey, opts.Environ, first, under...)
		m.startMsg = start
		return m, nil
	}
	if m, err = build(); err != nil {
		return nil, err
	}
	m.root, m.ownTerminal, m.cancel = root, own, cancel
	m.webOutbound, m.webToken = opts.WebOutbound, opts.WebToken
	m.pageChanged()
	m.program = newProgram(m, opts)

	sessionsMu.Lock()
	sessions = append(sessions, m)
	sessionsMu.Unlock()
	sessionsWG.Add(1)

	if opts.WindowSize != nil {
		go m.forwardWindowSizes(ctx, opts.WindowSize)
	}
	if open.box == nil {
		if !console.IsDaemon {
			// A server does both for all of its sessions.
			logger.ListenForLogs(ctx)
			go watchForRestart(ctx, m.recheckRestart, m.navArgs)
		}
		startConfigWatcher(ctx, m.Send)
		startLockFileWatcher(ctx, m.Send)
		go startUpdateChecker(ctx, m.Send)
	}
	return m, nil
}

// applyAppearance applies conf's appearance: to the console, and to the menus as
// connType's sessions show them.
func applyAppearance(ctx context.Context, connType string, conf config.AppConfig) {
	conf.Appearance.ApplyToConsole()
	conf = loadThemes(ctx, connType, conf)
	RegisterConnTypeTints(ctx, connType, conf.Appearance.ForConnType(connType).AnsiColors)
	displayengine.InitStyles(conf)
}

// forwardWindowSizes passes on the new sizes of a remote terminal.
func (m *AppModel) forwardWindowSizes(ctx context.Context, sizes <-chan WindowSizeEvent) {
	for {
		select {
		case <-ctx.Done():
			return
		case size, ok := <-sizes:
			if !ok {
				return
			}
			m.Send(tea.WindowSizeMsg{Width: size.Width, Height: size.Height})
		}
	}
}

// runSession runs a session that opens open until it ends. It returns
// console.ErrUserAborted when the user interrupted it.
func runSession(ctx context.Context, opts ProgramOptions, open opening) error {
	defer logger.Recover(ctx)
	own := opts.Input == nil
	if own {
		console.PauseSpinner()
		console.EnableVirtualTerminalProcessing()
		initialInputState, _ = term.GetState(int(os.Stdin.Fd()))
		initialOutputState, _ = term.GetState(int(os.Stdout.Fd()))
	}
	m, err := newSession(ctx, opts, open)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, m.program.Quit)
	_, err = m.program.Run()
	stop()
	m.finish()
	if own {
		// The click that confirmed exiting can have more mouse events behind it,
		// which the shell would show as text.
		drainStdin()
		// Colors, mouse modes and the alternate screen, if any is still on.
		fmt.Print("\x1b[0m\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?1049l\n")
	}
	if errors.Is(err, tea.ErrInterrupted) || err == nil && m.Fatal {
		if console.AbortHandler != nil {
			console.AbortHandler(ctx)
		}
		return console.ErrUserAborted
	}
	if err != nil {
		return fmt.Errorf("the menus stopped: %w", err)
	}
	return nil
}

// finish cleans up after m's program has ended.
func (m *AppModel) finish() {
	close(m.exited)
	m.cancel()
	m.Cleanup()
	for _, dialog := range m.openDialogs() {
		if box, ok := dialog.(*ProgramBoxModel); ok {
			box.abandon()
		}
	}
	// A task or console command that's still running holds the lock on its own.
	sessionlocks.Sessions.ReleaseEditHold(m.sessionKey, sessionlocks.SourceMenu)

	sessionsMu.Lock()
	sessions = slices.DeleteFunc(sessions, func(s *AppModel) bool { return s == m })
	sessionsMu.Unlock()
	tuiEnd(m.ownTerminal)
	sessionsWG.Done()
}

// runningSessions returns the sessions that haven't ended, oldest first.
func runningSessions() []*AppModel {
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	return slices.Clone(sessions)
}

// lastSession returns the session started last, nil without one.
func lastSession() *AppModel {
	running := runningSessions()
	if len(running) == 0 {
		return nil
	}
	return running[len(running)-1]
}

// sendAll sends msg to every session. An Update must not call it: it would wait
// for itself.
func sendAll(msg tea.Msg) {
	for _, m := range runningSessions() {
		m.Send(msg)
	}
}

// Shutdown ends every session, and lets go of the edit lock, for this process to
// be replaced. An Update must not call it: it would wait for itself.
func Shutdown() {
	running := runningSessions()
	for _, m := range running {
		m.program.Quit()
	}
	for _, m := range running {
		<-m.exited
	}
	sessionlocks.Sessions.ReleaseEditLock()
}

// WaitForActiveSessions waits until every session has ended and cleaned up. A
// server calls it before its process is replaced, which would otherwise cut a
// cleanup short.
func WaitForActiveSessions() {
	sessionsWG.Wait()
}

// EmergencyShutdown gives the terminal back without waiting for the menus, which
// may be what's stuck.
func EmergencyShutdown() {
	sessionlocks.Sessions.ReleaseEditLock()
	// Freezes the renderer, then gives it time for its last frame.
	console.SetTUIDying(true)
	if initialInputState != nil || initialOutputState != nil {
		time.Sleep(50 * time.Millisecond)
		if initialInputState != nil {
			_ = term.Restore(int(os.Stdin.Fd()), initialInputState)
		}
		if initialOutputState != nil {
			_ = term.Restore(int(os.Stdout.Fd()), initialOutputState)
		}
		// Soft reset, clear, colors, mouse modes, alternate screen, cursor.
		const reset = "\x1b[!p\x1b[2J\x1b[H\x1b[0m\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?1049l\x1b[?25h\r\n"
		_, _ = basicterm.Lines{To: os.Stdout}.Write([]byte(reset))
		_ = os.Stdout.Sync()
	}
	console.SetTUIEnabled(false)
	logger.TUIMode.Store(false)
}

type sessionCtxKey struct{}

// inSession returns ctx for work that m has started: m asks its questions and
// opens what it opens, with m's flags unless ctx has its own.
//
// It's not for m's own Update and View: rendering for the session, as this has
// output do, is what they're in the middle of.
func (m *AppModel) inSession(ctx context.Context) context.Context {
	if console.SessionFlagsFrom(ctx) == nil {
		ctx = console.WithSessionFlags(ctx, m.flags)
	}
	ctx = context.WithValue(ctx, sessionCtxKey{}, m)
	ctx = console.WithConnType(ctx, m.connType)
	ctx = console.WithSessionRenderContext(ctx, m.connType, m.colorProfile)
	ctx = console.WithSendFunc(ctx, m.Send)
	ctx = console.WithConfirmFunc(ctx, m.confirm)
	return console.WithPromptFunc(ctx, m.promptText)
}

// sessionFrom returns the session that the work ctx is for was started in, nil
// when it wasn't in one.
func sessionFrom(ctx context.Context) *AppModel {
	m, _ := ctx.Value(sessionCtxKey{}).(*AppModel)
	return m
}

// ask shows the dialog that dialog makes and waits for its result. It's nil when
// there's no answer, as when the session ends. An Update must not call it: it
// would wait for itself.
func (m *AppModel) ask(dialog func() questionDialog) any {
	if m.program == nil {
		return nil
	}
	answer := make(chan any, 1)
	m.Send(askMsg{dialog: dialog, answer: func(result any) { answer <- result }})
	select {
	case result := <-answer:
		return result
	case <-m.exited:
		return nil
	}
}

// confirm asks a yes or no question. Without an answer it's no.
func (m *AppModel) confirm(title, question string, defaultYes bool) bool {
	yes, _ := m.ask(func() questionDialog { return newConfirmDialog(title, question, defaultYes) }).(bool)
	return yes
}

// promptText asks for a line of text.
func (m *AppModel) promptText(title, question string, sensitive bool, value console.PromptValue) (string, error) {
	answer, _ := m.ask(func() questionDialog { return newPromptDialog(title, question, sensitive, value) }).(promptResultMsg)
	if !answer.confirmed {
		return "", console.ErrUserAborted
	}
	return answer.result, nil
}

// choose asks for one of choices and returns its index, -1 without an answer.
func (m *AppModel) choose(title, question string, choices ...string) int {
	if i, ok := m.ask(func() questionDialog { return newChoiceDialog(title, question, choices, 0) }).(int); ok {
		return i
	}
	return -1
}

// newProgram makes the Bubble Tea program that runs m.
func newProgram(m *AppModel, opts ProgramOptions) *tea.Program {
	out := opts.Output
	if out == nil {
		out = os.Stdout
	}
	teaOpts := []tea.ProgramOption{tea.WithOutput(out), tea.WithoutCatchPanics()}
	if opts.Input != nil {
		// The signals are the server's, which ends its sessions itself.
		teaOpts = append(teaOpts, tea.WithInput(opts.Input), tea.WithoutSignalHandler())
	}
	if len(opts.Environ) > 0 {
		// A remote session's output is never a terminal of this machine, which
		// Bubble Tea takes for one without colors, whatever COLORTERM says.
		teaOpts = append(teaOpts,
			tea.WithEnvironment(opts.Environ),
			tea.WithColorProfile(colorprofile.TrueColor),
		)
	} else if f, ok := out.(*os.File); ok && basicterm.Active() {
		teaOpts = append(teaOpts,
			tea.WithOutput(basicterm.NewFile(f)),
			tea.WithEnvironment(basicterm.Environ(os.Environ())),
			tea.WithColorProfile(semstyle.GetPreferredProfile()),
		)
	} else if p := semstyle.GetPreferredProfile(); p == colorprofile.TrueColor {
		// Bubble Tea's own detection only sees TERM/COLORTERM/terminfo, not
		// the startup terminal query (see terminals.DetectProfile).
		teaOpts = append(teaOpts, tea.WithColorProfile(p))
	}
	if opts.InitialWidth > 0 && opts.InitialHeight > 0 {
		teaOpts = append(teaOpts, tea.WithWindowSize(opts.InitialWidth, opts.InitialHeight))
	}
	if opts.Input == nil && sessionlocks.BehindConPTY() {
		teaOpts = append(teaOpts, tea.WithImageProtocol(tea.ImageProtocolHalfBlocks))
	}
	teaOpts = append(teaOpts, tea.WithFilter(m.holdQuit))
	// Bubble Tea takes less than 1 frame a second for its default.
	teaOpts = append(teaOpts, tea.WithFPS(max(1000/max(resolveRefreshRate(m.connType, m.webToken), 1), 1)))
	return tea.NewProgram(m, teaOpts...)
}

// quitHoldTimeout is how long quitting waits for the mouse button to come up.
const quitHoldTimeout = 500 * time.Millisecond

// quitHoldEndedMsg ends the program, whether or not the button came up.
type quitHoldEndedMsg struct{}

// holdQuit is the program's filter. It keeps the program running until the button of
// the click that ended it is up again: the shell would show that as text.
func (m *AppModel) holdQuit(_ tea.Model, msg tea.Msg) tea.Msg {
	switch msg.(type) {
	case tea.MouseClickMsg:
		m.buttonDown = true
	case tea.MouseReleaseMsg:
		m.buttonDown = false
		if m.quitHeld {
			return tea.QuitMsg{}
		}
	case tea.QuitMsg:
		if !m.buttonDown {
			return msg
		}
		if !m.quitHeld {
			m.quitHeld = true
			time.AfterFunc(quitHoldTimeout, func() { m.Send(quitHoldEndedMsg{}) })
		}
		return nil
	case quitHoldEndedMsg:
		return tea.QuitMsg{}
	}
	return msg
}

// parseClientInfo returns the address of a remote session's client and how it's
// connected, "ssh" or "web", as the server put them in environ. Both are "local"
// for this process's own terminal, also when that was reached by an SSH login.
func parseClientInfo(environ []string) (clientIP, connType string) {
	clientIP, connType = "local", "local"
	for _, env := range environ {
		if ip, ok := strings.CutPrefix(env, "DS2_CLIENT_IP="); ok {
			clientIP = ip
		} else if t, ok := strings.CutPrefix(env, "DS2_CONN_TYPE="); ok {
			connType = t
		}
	}
	return clientIP, connType
}

// parseSessionKey returns the ID a server gave a session in environ, or one for
// this process's own. The edit lock knows sessions by it.
func parseSessionKey(environ []string) string {
	for _, env := range environ {
		if id, ok := strings.CutPrefix(env, "DS2_SESSION_ID="); ok {
			return id
		}
	}
	return fmt.Sprintf("local-%d", os.Getpid())
}

// resolveColorProfile returns the colors that a session's terminal can show.
//
// A web session's is sip's terminal in a browser, which shows all of them. For an
// SSH session it goes by the TERM the client asked for and the COLORTERM it sent,
// if it did. This process's own terminal was asked at startup.
func resolveColorProfile(connType string, environ []string) colorprofile.Profile {
	switch connType {
	case "web":
		return colorprofile.TrueColor
	case "ssh":
		var env []string
		for _, e := range environ {
			if strings.HasPrefix(e, "TERM=") || strings.HasPrefix(e, "COLORTERM=") {
				env = append(env, e)
			}
		}
		// Env rather than Detect, which wants a terminal of this machine.
		return colorprofile.Env(env)
	default:
		return semstyle.GetPreferredProfile()
	}
}

// startUpdateChecker looks for updates now, and again from time to time, until
// ctx is done. send gets an UpdateHeaderMsg when what there is to show changed.
func startUpdateChecker(ctx context.Context, send func(tea.Msg)) {
	defer logger.Recover(ctx)
	update.CheckNow(ctx)
	send(UpdateHeaderMsg{})

	ticker := time.NewTicker(3 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if update.CheckIfDue(ctx) {
				send(UpdateHeaderMsg{})
			}
		}
	}
}
