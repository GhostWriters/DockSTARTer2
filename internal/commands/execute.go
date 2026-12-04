package commands

import (
	"context"
	"errors"
	"fmt"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/graphics"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/theme"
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

// UIProvider defines an interface for commands to request UI interactions.
type UIProvider interface {
	Prompt(ctx context.Context, title, message string, defaultVal bool) (bool, error)
	AppSelect(ctx context.Context) error
	ValueEdit(ctx context.Context, appName, varName, file, mode string) error
	EditValue(ctx context.Context, appName, varName, file string) error
	RunCommand(ctx context.Context, title, subtitle, command string, task func(context.Context) error) error
	Navigate(ctx context.Context, target string) error
}

var GlobalUIProvider UIProvider

// consoleHost opens a console command's screens in the session that owns the panel.
type consoleHost struct{ graphicsSupported bool }

func (consoleHost) Menu(ctx context.Context, target string) error {
	if GlobalUIProvider == nil {
		return nil
	}
	return GlobalUIProvider.Navigate(ctx, target)
}

func (consoleHost) AppSelect(ctx context.Context) error {
	if GlobalUIProvider == nil {
		return nil
	}
	return GlobalUIProvider.AppSelect(ctx)
}

// EditVars opens the editor over the current screen; root applies only to the
// command line's own program.
func (consoleHost) EditVars(ctx context.Context, appName string, _ bool) error {
	if GlobalUIProvider == nil {
		return nil
	}
	if appName == "" {
		return GlobalUIProvider.ValueEdit(ctx, "", "", "", "global")
	}
	return GlobalUIProvider.ValueEdit(ctx, appName, "", "", "app")
}

func (consoleHost) EditValue(ctx context.Context, appName, varName, file string) error {
	if GlobalUIProvider == nil {
		return nil
	}
	return GlobalUIProvider.EditValue(ctx, appName, varName, file)
}

func (h consoleHost) ManProtocol(context.Context) graphics.Protocol {
	return manProtocol(h.graphicsSupported)
}

func SetUIProvider(p UIProvider) {
	GlobalUIProvider = p
}

// Execute runs a sequence of command groups in console mode (no TUI, no GUI
// wrapping). Non-consoleSafe commands are rejected with a warning line.
// clientIP, connType, and sessionKey identify the owning session (not the
// server daemon process) for edit-lock re-entry and "Resource Busy"
// attribution -- see sessionlocks.SessionManager.localSessionKey and
// sessionlocks.SessionLabel. graphicsSupported is the owning session's
// already-resolved image capability (Kitty placeholders, see PanelModel.
// GraphicsSupported), used by --man instead of re-querying the terminal --
// a Bubble Tea Program already owns input/output here, so a second reader
// would race it. Returns the exit code (0 = success).
func Execute(ctx context.Context, groups []CommandGroup, clientIP, connType, sessionKey string, graphicsSupported bool) int {
	// Ensure globals are reset on exit so console flags don't leak into the TUI.
	defer func() {
		console.GlobalYes = false
		console.GlobalForce = false
		console.GlobalGUI = false
		console.GlobalVerbose = 0
		console.GlobalDebug = false
		logger.SetLevel(logger.LevelNotice)
	}()

	conf := config.LoadAppConfig()
	_, _ = theme.Load(conf.Appearance.Local.Theme, "")
	exitCode := 0

	shouldValidate := false
	for _, g := range groups {
		if !SkipsComposeCheck(g.Command) {
			shouldValidate = true
		}
	}
	if shouldValidate {
		appenv.ValidateComposeOverride(ctx, conf)
	}

	for i, group := range groups {
		if ctx.Err() != nil {
			return 1
		}

		// Block non-consoleSafe commands.
		def := Registry[group.Command]
		if group.Command != "" && !def.ConsoleSafe {
			logger.Warn(ctx, fmt.Sprintf("'{{|UserCommand|}}%s{{[-]}}' cannot be run from the console panel.", group.Command))
			continue
		}

		// Reset global state.
		console.GlobalYes = false
		console.GlobalForce = false
		console.GlobalGUI = false
		console.GlobalVerbose = 0
		console.GlobalDebug = false
		logger.SetLevel(logger.LevelNotice)

		state := CmdState{}

		flags := group.Flags
		restArgs := Flatten(groups[i+1:])
		console.CurrentFlags = flags
		console.RestArgs = restArgs

		for _, flag := range flags {
			if level, ok := ApplyVerbose(flag, state.Verbose); ok {
				state.Verbose = level
				continue
			}
			switch flag {
			case "-x", "--debug":
				state.Debug = true
			case "-f", "--force":
				state.Force = true
				console.GlobalForce = true
			case "-y", "--yes":
				state.Yes = true
				console.GlobalYes = true
			case "-g", "--gui":
				state.GUI = true
				console.GlobalGUI = true
			case "-F", "--follow":
				state.Follow = true
			case "-D", "--deps":
				state.Deps = true
			case "--no-deps":
				state.NoDeps = true
			}
		}

		cmdStr := version.CommandName
		for _, part := range group.FullSlice() {
			cmdStr += " " + QuoteWord(part)
		}
		logger.Notice(ctx, fmt.Sprintf("DockSTARTer2 Console command: '{{|UserCommand|}}%s{{[-]}}'", console.Literal(cmdStr)))

		// Apply final state to globals
		console.GlobalYes = state.Yes
		console.GlobalForce = state.Force
		console.GlobalGUI = state.GUI
		console.GlobalVerbose = state.Verbose
		console.GlobalDebug = state.Debug

		// Sync logger level
		if console.GlobalDebug {
			logger.SetLevel(logger.LevelDebug)
		} else if console.GlobalVerbose > 0 {
			logger.SetLevel(logger.LevelInfo)
		} else {
			logger.SetLevel(logger.LevelNotice)
		}

		// Block action commands when someone else is currently editing the configuration.
		locked := GroupSessionLocked(group)
		if locked {
			if !sessionlocks.Sessions.AcquireEditLock(clientIP, cmdStr, "console", connType, sessionKey) {
				info := sessionlocks.Sessions.ReadEditInfo()
				closing := fmt.Sprintf("Cannot run '{{|UserCommand|}}%s{{[-]}}' while the configuration is being edited.", console.Literal(cmdStr))
				logger.Error(ctx, sessionlocks.EditLockLines(info, closing))
				return 1
			}
		}

		// Execute logic
		runWithUI := func(innerCtx context.Context) error {
			run := Handler(group.Command)
			if run == nil {
				return nil
			}
			return run(&Call{Ctx: innerCtx, Group: &group, State: &state, RestArgs: restArgs, Conf: &conf, Host: consoleHost{graphicsSupported}})
		}

		var err error
		if state.GUI && GlobalUIProvider != nil && group.Command != "" && group.Command != "-h" && group.Command != "--help" {
			// Wrap in Program Box
			subtitle := ""
			runCtx := ctx
			switch group.Command {
			case "-c", "--compose":
				subtitle = ComposeSubtitle(&group)
			case "--logs":
				if state.Follow {
					// See console.IsFollowMode: ProgramBoxModel shows its OK
					// button immediately and cancels the task on early close.
					runCtx = console.WithFollowMode(ctx)
				}
			}
			err = GlobalUIProvider.RunCommand(runCtx, "Console Command", subtitle, "{{[-]}} {{|CommandLine|}}"+cmdStr+"{{[-]}}", runWithUI)
		} else {
			err = runWithUI(ctx)
		}

		if err != nil {
			exitCode = 1
			if errors.Is(err, console.ErrUserAborted) {
				return exitCode
			}
		}

		if locked {
			sessionlocks.Sessions.ReleaseEditLockAs(sessionKey)
		}

		if update.PendingReExec != nil {
			break
		}
	}

	return exitCode
}
