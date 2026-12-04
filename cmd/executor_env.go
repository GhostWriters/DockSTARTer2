package cmd

import (
	"context"
	"errors"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/tui"
)

func handleEnvEdit(ctx context.Context, group *CommandGroup) error {
	appName, varName, file, err := commands.EnvEditArgs(ctx, group, config.LoadAppConfig())
	if err != nil {
		return err
	}
	if err := tui.StartVarEditor(ctx, appName, varName, file); err != nil {
		if !errors.Is(err, tui.ErrUserAborted) {
			logger.Error(ctx, "TUI Error: %v", err)
		}
		return err
	}
	return nil
}
