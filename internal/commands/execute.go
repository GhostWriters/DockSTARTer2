package commands

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/graphics"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

// CmdState holds per-group flag state.
type CmdState struct {
	Force   bool
	GUI     bool
	Yes     bool
	Verbose int // verbosity level, as ApplyVerbose sets it from the -v flags
	Debug   bool
	Follow  bool
	Deps    bool // -D: include the services the command affects
	NoDeps  bool // --no-deps: neither dependencies nor dependents
}

// UIProvider opens what console commands open, in the session their ctx is from.
type UIProvider interface {
	Navigate(ctx context.Context, target string) error
	AppSelect(ctx context.Context) error
	EditVars(ctx context.Context, appName string) error
	EditValue(ctx context.Context, appName, varName, file string) error
	RunCommand(ctx context.Context, title, subtitle, command string, task func(context.Context) error) error
	ReExecArgs(ctx context.Context, rest []string) []string
}

var uiProvider UIProvider

// SetUIProvider has console commands open their screens through p.
func SetUIProvider(p UIProvider) { uiProvider = p }

// consoleHost opens a console command's screens in the session that owns the panel.
type consoleHost struct{ graphicsSupported bool }

func (consoleHost) Menu(ctx context.Context, target string) error {
	return uiProvider.Navigate(ctx, target)
}

func (consoleHost) AppSelect(ctx context.Context) error { return uiProvider.AppSelect(ctx) }

// EditVars opens the editor over the current screen; root applies only to the
// command line's own program.
func (consoleHost) EditVars(ctx context.Context, appName string, _ bool) error {
	return uiProvider.EditVars(ctx, appName)
}

func (consoleHost) EditValue(ctx context.Context, appName, varName, file string) error {
	return uiProvider.EditValue(ctx, appName, varName, file)
}

func (h consoleHost) ManProtocol(context.Context) graphics.Protocol {
	return manProtocol(h.graphicsSupported)
}

func (consoleHost) ReExecArgs(ctx context.Context, rest []string) []string {
	return uiProvider.ReExecArgs(ctx, rest)
}

// runFlags returns a run's flags: the session's, plus the ones given with the
// command, which state then holds too. The session's own are left as they are.
func runFlags(session *console.SessionFlags, state *CmdState) *console.SessionFlags {
	f := session.Copy()
	f.Set(f.AssumeYes() || state.Yes, f.Force() || state.Force, f.Debug() || state.Debug, max(f.VerboseLevel(), state.Verbose))
	state.Yes, state.Force, state.Debug, state.Verbose = f.AssumeYes(), f.Force(), f.Debug(), f.VerboseLevel()
	return f
}

// ReadFlags returns the state that a group's flags ask for.
func ReadFlags(flags []string) CmdState {
	var s CmdState
	for _, flag := range flags {
		if level, ok := ApplyVerbose(flag, s.Verbose); ok {
			s.Verbose = level
			continue
		}
		switch flag {
		case "-x", "--debug":
			s.Debug = true
		case "-f", "--force":
			s.Force = true
		case "-g", "--gui":
			s.GUI = true
		case "-y", "--yes":
			s.Yes = true
		case "-F", "--follow":
			s.Follow = true
		case "-D", "--deps":
			s.Deps = true
		case "--no-deps":
			s.NoDeps = true
		}
	}
	return s
}

// CheckCompose checks the user's compose override file, unless groups only has
// commands that don't need it.
func CheckCompose(ctx context.Context, groups []CommandGroup) {
	if slices.ContainsFunc(groups, func(g CommandGroup) bool { return !SkipsComposeCheck(g.Command) }) {
		appenv.ValidateComposeOverride(ctx, config.LoadAppConfig())
	}
}

// TakeEditLock takes the edit lock for a group whose command needs it, for the session
// or process of sessionKey, connected from clientIP the way transport says. release
// gives it back. It's nil if someone else is editing, which has been logged then.
func TakeEditLock(ctx context.Context, group CommandGroup, clientIP, source, transport, sessionKey string) (release func()) {
	if !GroupSessionLocked(group) {
		return func() {}
	}
	line := group.CommandLine()
	if !sessionlocks.Sessions.AcquireEditLock(clientIP, line, source, transport, sessionKey) {
		closing := fmt.Sprintf("Cannot run '{{|UserCommand|}}%s{{[-]}}' while the configuration is being edited.", console.Literal(line))
		logger.Error(ctx, sessionlocks.EditLockLines(sessionlocks.Sessions.ReadEditInfo(), closing))
		return nil
	}
	return func() { sessionlocks.Sessions.ReleaseEditHold(sessionKey, source) }
}

// RunInBox runs task, group's command, in the program box that open opens and that
// closes when the user is done with it (-g).
func RunInBox(ctx context.Context, group *CommandGroup, state *CmdState, title string, task func(context.Context) error,
	open func(ctx context.Context, title, subtitle, command string, task func(context.Context) error) error) error {
	subtitle := ""
	switch group.Command {
	case "-c", "--compose":
		subtitle = ComposeSubtitle(group)
	case "-u", "--update":
		subtitle = "Updating " + version.ApplicationName + " and Templates."
	case "--update-app":
		subtitle = "Updating " + version.ApplicationName + "."
	case "--update-templates":
		subtitle = "Updating app templates."
	case "--logs":
		if state.Follow {
			ctx = console.WithFollowMode(ctx) // closing the box ends it
		}
	}
	return open(ctx, title, subtitle, "{{[-]}} {{|CommandLine|}}"+console.Literal(group.CommandLine())+"{{[-]}}", task)
}

// Execute runs the commands of groups, typed in a session's console panel, one after
// another. clientIP, connType and sessionKey are the session's, for the edit lock.
// graphicsSupported is whether its terminal shows images, which --man can't ask it
// while the session's program reads it.
func Execute(ctx context.Context, groups []CommandGroup, clientIP, connType, sessionKey string, graphicsSupported bool) {
	sessionFlags := console.SessionFlagsFrom(ctx)
	CheckCompose(ctx, groups)

	for i, group := range groups {
		if ctx.Err() != nil {
			return
		}
		def := Registry[group.Command]
		if group.Command != "" && !def.ConsoleSafe {
			logger.Warn(ctx, "'{{|UserCommand|}}%s{{[-]}}' cannot be run from the console panel.", group.Command)
			continue
		}

		state := ReadFlags(group.Flags)
		ctx := console.WithSessionFlags(ctx, runFlags(sessionFlags, &state))
		logger.Notice(ctx, "%s Console command: '{{|UserCommand|}}%s{{[-]}}'", version.ApplicationName, console.Literal(group.CommandLine()))
		run := Handler(group.Command)
		if run == nil {
			continue
		}

		release := TakeEditLock(ctx, group, clientIP, sessionlocks.SourceConsole, connType, sessionKey)
		if release == nil {
			return
		}
		conf := config.LoadAppConfig() // the command before may have changed it
		task := func(ctx context.Context) error {
			return logger.Report(ctx, run(&Call{
				Ctx: ctx, Group: &group, State: &state, RestArgs: Flatten(groups[i+1:]), Conf: &conf, Host: consoleHost{graphicsSupported},
			}))
		}
		var err error
		if state.GUI && !def.OwnProgram {
			err = RunInBox(ctx, &group, &state, "Console Command", task, uiProvider.RunCommand)
		} else {
			err = task(ctx)
		}
		release()
		if errors.Is(err, console.ErrUserAborted) || update.PendingReExec != nil {
			return
		}
	}
}
