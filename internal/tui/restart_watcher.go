package tui

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

const restartWatchInterval = 3 * time.Second

type (
	// RestartMsg restarts the program, opening the page shown now, for a setting
	// that only applies to a new start. It asks first when that loses something.
	RestartMsg struct{}

	// busyMsg asks a session whether a restart would lose something in it.
	busyMsg struct{ answer chan<- bool }
)

// navState is the page a session shows and the options that open it.
type navState struct {
	page string
	args []string
}

// pageScreen returns the screen whose page a restart opens again: the active one,
// or, while the status bar icon's Options or a screen opened from it is up, the
// one under that Options.
func (m *AppModel) pageScreen() ScreenModel {
	if m.iconOptions == nil {
		return m.activeScreen
	}
	chain := append(slices.Clone(m.screenStack), m.activeScreen)
	switch i := slices.Index(chain, m.iconOptions); i {
	case -1:
		return m.activeScreen
	case 0:
		return nil
	default:
		return chain[i-1]
	}
}

// pageChanged notes the page shown now for the goroutines that ask for it, and
// has a pending restart looked at again.
func (m *AppModel) pageChanged() {
	nav := navState{args: []string{"--menu"}}
	if s := m.pageScreen(); s != nil {
		root := m.root && (len(m.screenStack) == 0 || m.screenStack[0] == s)
		nav.page = s.MenuName()
		if opener, ok := s.(interface{ NavArgs(root bool) []string }); ok {
			nav.args = opener.NavArgs(root)
		} else if _, ok := screenRegistry[nav.page]; ok {
			target := nav.page
			if !root {
				target = "start-" + target // brings the menus above it back too
			}
			nav.args = []string{"--menu", target}
		}
	}
	m.nav.Store(&nav)
	select {
	case m.recheckRestart <- struct{}{}:
	default:
	}
}

// page returns the page shown now.
func (m *AppModel) page() string {
	if nav := m.nav.Load(); nav != nil {
		return nav.page
	}
	return ""
}

// navArgs returns the options that open the page shown now.
func (m *AppModel) navArgs() []string {
	if nav := m.nav.Load(); nav != nil {
		return nav.args
	}
	return nil
}

// reExecArgs returns the arguments to restart this process with, nav opening a
// page: the flags it was started with and the commands it has left to run, or
// those of the server it is.
func reExecArgs(nav ...string) []string {
	if console.IsDaemon {
		return slices.Concat(daemonReExecArgs(), nav)
	}
	return slices.Concat(console.CurrentFlags, nav, console.RestArgs)
}

// daemonReExecArgs returns the arguments this server was started with, such as
// its ports, without the page that an earlier restart had it open.
func daemonReExecArgs() []string {
	var args []string
	skip := false
	for _, arg := range console.DaemonArgs {
		if skip {
			skip = false
			if !strings.HasPrefix(arg, "-") {
				continue
			}
		}
		switch arg {
		case "--menu", "-M", "--start-edit-app", "--edit-app":
			skip = true // its value
		case "--start-edit-global", "--edit-global":
		default:
			args = append(args, arg)
		}
	}
	if len(args) == 0 {
		return []string{"--server-daemon"}
	}
	return args
}

// busy asks m whether a restart would lose something in it. An Update must not
// call it: it would wait for itself.
func (m *AppModel) busy() bool {
	answer := make(chan bool, 1)
	m.Send(busyMsg{answer: answer})
	select {
	case busy := <-answer:
		return busy
	case <-m.exited:
		return false
	}
}

// losesWork reports whether ending the session now would lose something: a
// running task or command, or changes that aren't saved.
func (m *AppModel) losesWork() bool {
	if m.panel.CommandInProgress() {
		return true
	}
	for _, d := range m.openDialogs() {
		if box, ok := d.(*ProgramBoxModel); ok && !box.done {
			return true
		}
	}
	return m.hasUnsavedChanges()
}

// restartLosesWork reports whether restarting this process now would lose
// something in one of its sessions. An Update must not call it.
func restartLosesWork() bool {
	return sessionlocks.Sessions.HoldEditLockLocal() || slices.ContainsFunc(runningSessions(), (*AppModel).busy)
}

// watchForRestart restarts into a version that another process installed, once
// that loses nothing. recheck, if not nil, has it look again right away; nav
// returns the options that open the page shown now. It ends with ctx.
func watchForRestart(ctx context.Context, recheck <-chan struct{}, nav func() []string) {
	defer logger.Recover(ctx)
	ticker := time.NewTicker(restartWatchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-recheck:
		}
		if update.PendingRestart() == "" {
			installed := sessionlocks.Sessions.ReadInstalledVersion(sessionlocks.ResolvedExePath())
			if installed == "" || installed == version.Version {
				continue
			}
			update.SetPendingRestart(installed)
			sendAll(UpdateHeaderMsg{})
		}
		if restartLosesWork() {
			continue
		}
		if restarting, _ := restartIntoInstalled(ctx, nav()...); restarting {
			return
		}
	}
}

// StartDaemonRestartWatcher watches for a server's restart, for all of its
// sessions and also while there are none.
func StartDaemonRestartWatcher(ctx context.Context) {
	go watchForRestart(ctx, nil, func() []string { return nil })
}

// restartIntoInstalled restarts into the program installed now, unless that is
// the version already running. nav opens a page. An Update must not call it: it
// ends the sessions.
func restartIntoInstalled(ctx context.Context, nav ...string) (restarting bool, err error) {
	exe := sessionlocks.ResolvedExePath()
	// The version noted for it can be out of date, and it may be broken.
	out, err := exec.CommandContext(ctx, exe, "--print-version").Output()
	if err != nil {
		return false, fmt.Errorf("the installed program doesn't run: %w", err)
	}
	installed := strings.TrimSpace(string(out))
	if installed == "" {
		return false, fmt.Errorf("the installed program doesn't tell its version")
	}
	_ = sessionlocks.Sessions.WriteInstalledVersion(exe, installed)
	if installed == version.Version {
		update.SetPendingRestart("")
		sendAll(UpdateHeaderMsg{})
		return false, nil
	}
	if err := update.ReExec(ctx, exe, reExecArgs(nav...)); err != nil {
		return false, err
	}
	return true, nil
}

// askRestart returns a command that asks whether to restart into the installed
// version now, telling what that loses.
func (m *AppModel) askRestart() tea.Cmd {
	return func() tea.Msg {
		question := "The application was updated to " + console.Literal(update.PendingRestart()) + "."
		loses := true
		info := sessionlocks.Sessions.ReadEditInfo()
		switch {
		case sessionlocks.Sessions.HoldEditLockLocal() && info.SessionID != m.sessionKey:
			lines, _ := sessionlocks.EditLockDetail(info)
			question += "\n\n" + strings.Join(lines, "\n") + "\n\nRestarting ends that session and loses its unsaved changes. Restart anyway?"
		case restartLosesWork():
			question += " Restarting now loses unsaved changes and stops what is still running. Restart anyway?"
		default:
			question += " Restart now to use the new version?"
			loses = false
		}
		return ShowConfirmDialogMsg{
			Title:      "Restart Pending",
			Question:   question,
			DefaultYes: !loses,
			OnResult: func(yes bool) tea.Cmd {
				if !yes {
					return nil
				}
				return func() tea.Msg {
					_, err := restartIntoInstalled(m.ctx, m.navArgs()...)
					return restartFailed(err)
				}
			},
		}
	}
}

// restart returns a command that restarts the running version, asking first
// when that loses something (see RestartMsg).
func (m *AppModel) restart() tea.Cmd {
	restart := func() tea.Msg {
		return restartFailed(update.ReExec(m.ctx, sessionlocks.ResolvedExePath(), reExecArgs(m.navArgs()...)))
	}
	return func() tea.Msg {
		if !restartLosesWork() {
			return restart()
		}
		return ShowConfirmDialogMsg{
			Title:    "Restart Required",
			Question: "The change applies after a restart, which loses unsaved changes and stops what is still running. Restart now, or have it apply the next time?",
			OnResult: func(yes bool) tea.Cmd {
				if !yes {
					return nil
				}
				return restart
			},
		}
	}
}

// restartFailed returns the message that tells about err, if there is one.
func restartFailed(err error) tea.Msg {
	if err == nil {
		return nil
	}
	return ShowMessageDialogMsg{Title: "Restart Failed", Message: console.Literal(err.Error()), Type: MessageError}
}
