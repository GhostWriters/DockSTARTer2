package cmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/graphics"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/tui"
	_ "DockSTARTer2/internal/tui/screens" // Register screen creators
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

// Execute runs the commands of groups one after another and returns the exit code.
// Without a command, it runs the menus.
func Execute(ctx context.Context, groups []commands.CommandGroup) int {
	commands.CheckCompose(ctx, groups)

	// The command line's tint can't be on while a Bubble Tea program runs: each of its
	// frames waits for the lock that comes with it.
	var endTint func()
	setTint := func(on bool) {
		switch {
		case on && endTint == nil:
			endTint = console.BeginTint("local", "cli")
		case !on && endTint != nil:
			endTint()
			endTint = nil
		}
	}
	defer setTint(false)

	exitCode, ran := 0, false
	for i, group := range groups {
		if ctx.Err() != nil {
			return 1
		}
		// The command before may have changed the settings.
		conf := config.LoadAppConfig()
		conf.Appearance.ApplyToConsole()
		tui.RegisterConnTypeTints(ctx, "local", conf.Appearance.Local.AnsiColors)

		state := commands.ReadFlags(group.Flags)
		useFlags(state)
		console.CurrentFlags, console.RestArgs = group.Flags, commands.Flatten(groups[i+1:])

		def := commands.Registry[group.Command]
		inBox := state.GUI && group.Command != "" && !def.OwnProgram
		setTint(!inBox && !def.OwnProgram)
		logger.Notice(ctx, "%s command: '{{|UserCommand|}}%s{{[-]}}'", version.ApplicationName, console.Literal(group.CommandLine()))

		run := commands.Handler(group.Command)
		if run == nil {
			continue // flags for the menus
		}
		ran = true
		release := commands.TakeEditLock(ctx, group, "local", sessionlocks.SourceCLI, "local", fmt.Sprintf("cli-%d", os.Getpid()))
		if release == nil {
			return 1
		}
		task := func(ctx context.Context) error {
			return logger.Report(ctx, run(&commands.Call{
				Ctx: ctx, Group: &group, State: &state, RestArgs: console.RestArgs, Conf: &conf, Host: cliHost{},
			}))
		}
		var err error
		switch {
		case inBox:
			boxCtx := ctx
			if group.Command == "--man" {
				// The box takes over the terminal, so this asks it first.
				boxCtx = graphics.WithProtocol(ctx, graphics.QueryProtocol(int(os.Stdin.Fd()), os.Stdin, os.Stdout, graphics.DefaultQueryTimeout))
			}
			err = logger.Report(ctx, commands.RunInBox(boxCtx, &group, &state, cmp.Or(def.Title, "Running Command"), task, tui.RunCommand))
		case def.OwnProgram:
			err = task(ctx)
		default:
			stopSpinner := console.StartSpinner()
			err = task(ctx)
			stopSpinner()
		}
		release()
		if err != nil {
			exitCode = 1
			if errors.Is(err, console.ErrUserAborted) {
				return exitCode
			}
		}
		// The program that's started next runs the commands that are left.
		if update.PendingReExec != nil {
			return exitCode
		}
	}

	if !ran {
		setTint(false)
		logger.Notice(ctx, "%s command: '{{|UserCommand|}}%s{{[-]}}'", version.ApplicationName, version.CommandName)
		if err := logger.Report(ctx, tui.Start(ctx, "")); err != nil {
			exitCode = 1
		}
	}
	return exitCode
}

// useFlags makes a command's flags this process's.
func useFlags(state commands.CmdState) {
	console.GlobalYes = state.Yes
	console.GlobalForce = state.Force
	console.GlobalGUI = state.GUI
	console.GlobalVerbose = state.Verbose
	console.GlobalDebug = state.Debug
	switch {
	case state.Debug:
		logger.SetLevel(logger.LevelDebug)
	case state.Verbose > 0:
		logger.SetLevel(logger.LevelInfo)
	default:
		logger.SetLevel(logger.LevelNotice)
	}
}
