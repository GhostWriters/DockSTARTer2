package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	dsexec "DockSTARTer2/internal/exec"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/serve"
	"DockSTARTer2/internal/version"
)

// handleUninstall implements --uninstall, which removes the server's service, the state
// and cache folders, and the program itself. The settings and the compose folder stay,
// for a later install to go on with, and so do the downloaded templates while there's a
// DockSTARTer (DS1) install, which uses the same.
func handleUninstall(ctx context.Context, state *commands.CmdState) error {
	app := "{{|ApplicationName|}}" + version.ApplicationName + "{{[-]}}"
	if runtime.GOOS == "windows" {
		return errors.New("Uninstalling is not supported on Windows")
	}
	yes, err := console.QuestionPrompt(ctx, logger.Notice, "Uninstall", "Do you want to uninstall "+app+"?", "N", state.Yes)
	if err != nil {
		return err
	}
	if !yes {
		logger.Notice(ctx, "Not uninstalling "+app+".")
		return nil
	}
	logger.Notice(ctx, []string{"", "Uninstalling " + app, ""})

	legacy := paths.IsLegacyInstalled()
	logKept(ctx, legacy)
	if err := removeServer(ctx, state.Force); err != nil {
		return err
	}

	var failed error
	remove := func(what, path string, format func(string) string) {
		if _, err := os.Lstat(path); err != nil {
			return
		}
		logger.Notice(ctx, "Removing %s '%s'.", what, format(path))
		if os.RemoveAll(path) == nil {
			return
		}
		if err := dsexec.Sudo(ctx, "rm", "-rf", path); err != nil {
			logger.Error(ctx, "Failed to remove '%s': %v", format(path), err)
			failed = logger.Reported(err)
		}
	}
	remove("the cache folder", paths.GetCacheDir(), console.FormatFolderPath)
	remove("the state folder", paths.GetStateDir(), console.FormatFolderPath)
	if !legacy {
		remove("the downloaded templates in", paths.GetLegacyStateDir(), console.FormatFolderPath)
	}
	if exe, err := os.Executable(); err == nil {
		remove("the program", exe, console.FormatFilePath)
	}
	if failed != nil {
		return failed
	}
	logger.Notice(ctx, app+" has been uninstalled.")
	return nil
}

// logKept lists the folders that uninstalling keeps.
func logKept(ctx context.Context, legacy bool) {
	conf := config.LoadAppConfig()
	folders := []string{paths.GetConfigDir(), conf.ComposeDir}
	if appdata, err := appenv.ResolveDockerVolumeConfig(ctx, filepath.Join(conf.ComposeDir, constants.EnvFileName), conf); err == nil {
		folders = append(folders, appdata)
	}
	if legacy {
		logger.Notice(ctx, "{{|ApplicationName|}}DockSTARTer{{[-]}} is installed too, which uses the same templates.")
		folders = append(folders, paths.GetLegacyConfigDir(), filepath.Dir(paths.GetTemplatesDir()))
	}
	lines := []string{"Keeping:"}
	for _, folder := range folders {
		lines = append(lines, "\t'"+console.FormatFolderPath(folder)+"'")
	}
	logger.Notice(ctx, append(lines, ""))
}

// removeServer stops the server and removes its service, which would start a program
// that isn't there any more.
func removeServer(ctx context.Context, force bool) error {
	installed, err := serve.ServiceInstalled()
	if err != nil {
		return err
	}
	if installed {
		logger.Notice(ctx, "Removing the server's service.")
		if err := serve.UninstallService(ctx); err != nil {
			return fmt.Errorf("Failed to remove the server's service: %w", err)
		}
	}
	if len(serve.FindServersByPort(0)) == 0 {
		return nil
	}
	return serve.StopServer(ctx, force, 0)
}

func init() {
	commands.Handle(func(c *commands.Call) error {
		return handleUninstall(c.Ctx, c.State)
	}, "--uninstall")
}
