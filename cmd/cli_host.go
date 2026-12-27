package cmd

import (
	"context"
	"os"

	"DockSTARTer2/internal/graphics"
	"DockSTARTer2/internal/tui"
)

// cliHost runs the menus on their own for a command that opens a screen.
type cliHost struct{}

func (cliHost) Menu(ctx context.Context, target string) error { return tui.Start(ctx, target) }

func (cliHost) AppSelect(ctx context.Context) error { return tui.Start(ctx, "app-select") }

func (cliHost) EditVars(ctx context.Context, appName string, root bool) error {
	return tui.StartEditor(ctx, appName, root)
}

func (cliHost) EditValue(ctx context.Context, appName, varName, file string) error {
	return tui.StartVarEditor(ctx, appName, varName, file)
}

// ManProtocol asks the terminal, unless Execute did before it opened a program box.
func (cliHost) ManProtocol(ctx context.Context) graphics.Protocol {
	if protocol, ok := graphics.ProtocolFromContext(ctx); ok {
		return protocol
	}
	return graphics.QueryProtocol(int(os.Stdin.Fd()), os.Stdin, os.Stdout, graphics.DefaultQueryTimeout)
}

func (cliHost) ReExecArgs(_ context.Context, rest []string) []string { return rest }
