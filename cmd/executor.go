package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/graphics"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/tui"
	_ "DockSTARTer2/internal/tui/screens" // Register screen creators
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

// quoteCmdPart wraps part in double quotes if it's empty or contains
// whitespace, so a command-echo notice built by joining args with spaces
// (e.g. `ds2 -u "" main`) doesn't silently lose an empty argument or blur
// together an argument containing spaces with its neighbors. Mirrors
// DockSTARTer's bash `printf '%q'` quoting for the same notice, though not
// byte-for-byte identical -- this is for display, not shell re-execution.
func quoteCmdPart(part string) string {
	if part == "" || strings.ContainsAny(part, " \t\n\"") {
		return `"` + strings.ReplaceAll(part, `"`, `\"`) + `"`
	}
	return part
}

// CmdState aliases the shared state struct in internal/commands.
type CmdState = commands.CmdState

// commandDefs aliases the shared registry, built from internal/commands/command_table.go.
var commandDefs = commands.Registry

// Execute runs the logic for a sequence of command groups.
// It handles flag application, command switching, and state resetting.
//
// The pre-flight checks (update/status warnings) that run before this is
// called activate/release local's "cli" element tint on their own, further
// up in main.go's run(); that scope ends before Execute starts. Execute
// manages its own activation from there, independently, re-registering
// fresh at the top of every group (see the loop below) -- a --tint command
// targeting the "cli" element, run as one group in this same invocation,
// must be reflected starting with ITS OWN confirmation message and every
// later group, not just on the next separate invocation.
func Execute(ctx context.Context, groups []CommandGroup) int {
	conf := config.LoadAppConfig()
	tui.RegisterConnTypeTints(ctx, "local", conf.Appearance.Local.AnsiColors)
	_, _ = theme.Load(conf.Appearance.Local.Theme, "")
	var cliTintRestore func()
	defer func() {
		if cliTintRestore != nil {
			cliTintRestore()
		}
	}()
	conf.Appearance.ApplyToConsole()
	exitCode := 0

	// Validate override file for operational commands
	shouldValidate := false
	for _, g := range groups {
		if !commands.SkipsComposeCheck(g.Command) {
			shouldValidate = true
		}
	}

	if shouldValidate {
		appenv.ValidateComposeOverride(ctx, conf)
	}

	ranCommand := false

	for i, group := range groups {
		// Check for context cancellation (e.g. Ctrl-C)
		if ctx.Err() != nil {
			return 1
		}

		// Re-register local's tint fresh for every group, not just once
		// before the loop -- an earlier group in this same invocation
		// (e.g. --tint) may have just changed it on disk, and without
		// this a later group (e.g. --version) in the same invocation would
		// still render with whatever was registered at startup, only
		// picking up the change on the next separate invocation.
		freshAnsiColors := config.LoadAppConfig().Appearance.Local.AnsiColors
		tui.RegisterConnTypeTints(ctx, "local", freshAnsiColors)

		// Same reasoning, for the "cli" element's own activation: a --tint
		// group earlier in this same invocation targeting "cli" must take
		// effect starting with its own confirmation message, not just on the
		// next separate invocation.
		//
		// Skipped whenever this group's task() runs its own Bubble Tea
		// Program -- p.Run()'s Update/View loop calls
		// ActivateSessionRenderContext/ActivateTintFor on every render (see
		// model_update.go/model_view.go), which would deadlock trying to
		// Lock() semstyle's single (non-reentrant) tint mutex while this
		// same goroutine already holds it here. That covers two shapes:
		// a command whose handler directly calls tui.Start/StartEditor/
		// StartVarEditor (or serve.StartServer for --server/--server-daemon,
		// which spins up sessions via tui.Start/StartForSession), and any
		// command at all run with -g/--gui, which routes through
		// tui.RunCommand -> RunProgramBox's own Program. For --server-daemon
		// specifically this isn't just a brief nested-lock stall either: its
		// task blocks until the daemon shuts down, so Execute's own deferred
		// release of cliTintRestore would never run, permanently holding the
		// mutex and deadlocking every SSH/web session's own BeginTintFor
		// call the moment one connects. Any command whose handler ends up
		// calling one of those Start functions needs OwnProgram in the table.
		hasGUIFlag := false
		for _, flag := range group.Flags {
			if flag == "-g" || flag == "--gui" {
				hasGUIFlag = true
				break
			}
		}
		launchesOwnProgram := hasGUIFlag || commandDefs[commands.BaseCommand(group.Command)].OwnProgram
		if launchesOwnProgram {
			// Release rather than leave held -- an earlier group in this
			// same invocation (e.g. --tint ... cli: --server-daemon) may
			// have already acquired it.
			if cliTintRestore != nil {
				cliTintRestore()
				cliTintRestore = nil
			}
		} else if cliTintRestore == nil {
			cliTintRestore = tui.BeginTintForElement("local", "cli")
		}

		// Reset global state for this command set
		console.GlobalYes = false
		console.GlobalForce = false
		console.GlobalGUI = false
		console.GlobalVerbose = 0
		console.GlobalDebug = false
		logger.SetLevel(logger.LevelNotice)

		state := CmdState{}

		// Prepare execution arguments
		flags := group.Flags
		restArgs := Flatten(groups[i+1:])
		console.CurrentFlags = flags
		console.RestArgs = restArgs

		// Apply Flags
		// This logic handles setting state before the command executes.
		for _, flag := range flags {
			if level, ok := commands.ApplyVerbose(flag, state.Verbose); ok {
				state.Verbose = level
				continue
			}
			switch flag {
			case "-x", "--debug":
				state.Debug = true
			case "-f", "--force":
				state.Force = true
				console.GlobalForce = true
			case "-g", "--gui":
				state.GUI = true
				console.GlobalGUI = true
			case "-y", "--yes":
				state.Yes = true
				console.GlobalYes = true
			case "-F", "--follow":
				state.Follow = true
			case "-D", "--deps":
				state.Deps = true
			case "--no-deps":
				state.NoDeps = true
			}
		}
		// Set the log level once all the flags are read, so -x wins over -v in any order.
		console.GlobalVerbose = state.Verbose
		console.GlobalDebug = state.Debug
		switch {
		case state.Debug:
			logger.SetLevel(logger.LevelDebug)
		case state.Verbose > 0:
			logger.SetLevel(logger.LevelInfo)
		}

		// Logging
		cmdStr := version.CommandName
		for _, part := range group.FullSlice() {
			cmdStr += " " + quoteCmdPart(part)
		}
		cmdLine := "{{[-]}} {{|CommandLine|}}" + cmdStr + "{{[-]}}"
		logger.Notice(ctx, fmt.Sprintf("%s command: '{{|UserCommand|}}%s{{[-]}}'", version.ApplicationName, cmdStr))

		// Command Execution
		run := commands.Handler(group.Command)
		if run != nil {
			ranCommand = true
		}
		task := func(subCtx context.Context) error {
			if run == nil {
				return nil
			}
			return run(&commands.Call{Ctx: subCtx, Group: &group, State: &state, RestArgs: restArgs, Conf: &conf, Host: cliHost{}})
		}

		// Block action commands when someone else is currently editing the configuration.
		def := commandDefs[commands.BaseCommand(group.Command)]
		locked := commands.GroupSessionLocked(group)
		cliSessionKey := fmt.Sprintf("cli-%d", os.Getpid())
		if locked {
			cliTransport := "local"
			if os.Getenv("SSH_CONNECTION") != "" {
				cliTransport = "ssh"
			}
			if !sessionlocks.Sessions.AcquireEditLock("local", cmdStr, "cli", cliTransport, cliSessionKey) {
				info := sessionlocks.Sessions.ReadEditInfo()
				closing := fmt.Sprintf("Cannot run '{{|UserCommand|}}%s{{[-]}}' while the configuration is being edited.", cmdStr)
				logger.Error(ctx, sessionlocks.EditLockLines(info, closing))
				return 1
			}
		}

		if state.GUI && commands.BaseCommand(group.Command) == "--man" {
			// The program box takes over the terminal, so query it first.
			ctx = graphics.WithProtocol(ctx, graphics.QueryProtocol(int(os.Stdin.Fd()), os.Stdin, os.Stdout, graphics.DefaultQueryTimeout))
		}

		if state.GUI && group.Command != "" && group.Command != "-M" && group.Command != "--menu" {
			title := def.Title
			if title == "" {
				title = "Running Command"
			}
			title = "{{|TitleSuccess|}}" + title + "{{[-]}}"
			subtitle := ""
			runCtx := ctx
			switch group.Command {
			case "-c", "--compose":
				subtitle = commands.ComposeSubtitle(&group)
			case "-u", "--update":
				subtitle = fmt.Sprintf("Updating %s and Templates to the latest versions.", version.ApplicationName)
			case "--update-app":
				subtitle = fmt.Sprintf("Updating %s.", version.ApplicationName)
			case "--update-templates":
				subtitle = "Updating app templates."
			case "--logs":
				if state.Follow {
					runCtx = console.WithFollowMode(ctx)
				}
			}
			err := tui.RunCommand(runCtx, title, subtitle, cmdLine, task)
			if err != nil {
				exitCode = 1
				if errors.Is(err, console.ErrUserAborted) {
					return exitCode // Stop execution immediately on user abort
				}
				logger.Error(ctx, "TUI Run Error: %v", err)
			}
		} else {
			// -M/--menu blocks for the entire interactive TUI session (not a single
			// quick task), so it must not wrap task() in the CLI spinner: StartSpinner's
			// stop function wouldn't run until the user exits the TUI entirely, leaving
			// its ticker goroutine alive and drawing into the TUI's terminal the whole time.
			isMenu := group.Command == "-M" || group.Command == "--menu"
			var stopSpinner func()
			if !isMenu {
				stopSpinner = console.StartSpinner()
			}
			err := task(ctx)
			if stopSpinner != nil {
				stopSpinner()
			}
			if err != nil {
				exitCode = 1
				if errors.Is(err, console.ErrUserAborted) {
					return exitCode // Stop execution immediately on user abort
				}
				// Logic for non-abort errors if needed, but usually task handles its own logging
			}
		}

		// If a re-exec was scheduled (e.g. self-update), stop processing further
		// groups — they are already included in the re-exec args.
		if update.PendingReExec != nil {
			if locked {
				sessionlocks.Sessions.ReleaseEditLockAs(cliSessionKey)
			}
			break
		}

		if locked {
			sessionlocks.Sessions.ReleaseEditLockAs(cliSessionKey)
		}
	}

	// If no commands matched (or groups empty), launch TUI
	if !ranCommand {
		// A group of flags with no command (e.g. `ds2 -v`) took the cli tint above;
		// the TUI's render loop takes the same lock, so release it first.
		if cliTintRestore != nil {
			cliTintRestore()
			cliTintRestore = nil
		}
		logger.Notice(ctx, fmt.Sprintf("%s command: '{{|UserCommand|}}%s{{[-]}}'", version.ApplicationName, version.CommandName))
		if err := tui.Start(ctx, ""); err != nil {
			exitCode = 1
			if errors.Is(err, tui.ErrUserAborted) {
				return exitCode // Stop execution immediately on user abort
			}
			logger.Error(ctx, "TUI Error: %v", err)
		}
	}

	return exitCode
}
