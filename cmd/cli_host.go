package cmd

import (
	"context"
	"errors"
	"os"

	"DockSTARTer2/internal/graphics"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/tui"
)

// cliHost opens a command's screens in a Bubble Tea program of its own.
type cliHost struct{}

// Menu starts the menus at target, its "app select" names normalized.
func (cliHost) Menu(ctx context.Context, target string) error {
	switch target {
	case "config-app-select", "app-select", "select":
		target = "app-select"
	}
	return logTUIError(ctx, tui.Start(ctx, target))
}

func (cliHost) AppSelect(ctx context.Context) error {
	return logTUIError(ctx, tui.Start(ctx, "app-select"))
}

func (cliHost) EditVars(ctx context.Context, appName string, root bool) error {
	return logTUIError(ctx, tui.StartEditor(ctx, appName, root))
}

func (cliHost) EditValue(ctx context.Context, appName, varName, file string) error {
	return logTUIError(ctx, tui.StartVarEditor(ctx, appName, varName, file))
}

// ManProtocol queries the terminal, which the command line owns until a program
// starts; under -g the query already ran before the program box (see Execute).
func (cliHost) ManProtocol(ctx context.Context) graphics.Protocol {
	if protocol, ok := graphics.ProtocolFromContext(ctx); ok {
		return protocol
	}
	return graphics.QueryProtocol(int(os.Stdin.Fd()), os.Stdin, os.Stdout, graphics.DefaultQueryTimeout)
}

// logTUIError logs a program's error, other than the user's abort, and returns it.
func logTUIError(ctx context.Context, err error) error {
	if err != nil && !errors.Is(err, tui.ErrUserAborted) {
		logger.Error(ctx, "TUI Error: %v", err)
	}
	return err
}
