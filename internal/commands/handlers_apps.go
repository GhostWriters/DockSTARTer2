package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

func HandleHelp(ctx context.Context, group *CommandGroup) error {
	target := ""
	if len(group.Args) > 0 {
		target = group.Args[0]
	}
	PrintHelp(ctx, target)
	return nil
}

// HandlePrintVersion writes just the raw version string to stdout.
// Used by the restart watcher to verify the on-disk binary version without
// parsing the styled --version output.
func HandlePrintVersion(ctx context.Context) error {
	printRaw(ctx, version.Version)
	return nil
}

// HandlePrintTemplatesVersion writes just the raw templates version string to stdout.
func HandlePrintTemplatesVersion(ctx context.Context) error {
	printRaw(ctx, paths.GetTemplatesVersion())
	return nil
}

// printRaw writes s as it is: to the session's output as a plain line, or to
// stdout for a script to capture.
func printRaw(ctx context.Context, s string) {
	if w := console.GetTUIWriter(ctx); w != nil {
		fmt.Fprintln(w, s)
		return
	}
	if console.IsTUIEnabled() {
		logger.Display(ctx, s)
		return
	}
	fmt.Fprintln(console.SpinnerSafeWriter(os.Stdout), s)
}

// HandleVersion implements --version. Its arguments are what --update takes, a version or
// channel of the program and a branch of the templates: it then shows only what those are
// at.
func HandleVersion(ctx context.Context, group *CommandGroup) error {
	app, templates := update.GetAppVersionDisplay(), update.GetTmplVersionDisplay()
	if len(group.Args) == 0 {
		logger.Display(ctx, app)
		logger.Display(ctx, templates)
		logger.Display(ctx, update.GetComposeSdkVersionDisplay())
		logger.Display(ctx, update.GetDockerDaemonVersionDisplay(ctx))
		logger.Display(ctx, update.GetDockerAPIVersionDisplay(ctx))
		return nil
	}
	var err error
	if spec := group.Args[0]; spec != "" {
		if app, err = update.FindAppVersionDisplay(ctx, spec); err != nil {
			return fmt.Errorf("Failed to look up the version of %s: %w", version.ApplicationName, err)
		}
	}
	if len(group.Args) > 1 {
		if templates, err = update.FindTmplVersionDisplay(ctx, group.Args[1]); err != nil {
			return fmt.Errorf("Failed to look up the version of the templates: %w", err)
		}
	}
	logger.Display(ctx, app)
	logger.Display(ctx, templates)
	return nil
}

// HandleSysInfo implements --sysinfo. It shows the same as the report of a fatal error
// has, for problems that don't end in one.
func HandleSysInfo(ctx context.Context) error {
	logger.PrintSystemInfo(ctx)
	return nil
}

// HandleInstall implements --install, which did more in DockSTARTer (DS1).
func HandleInstall(ctx context.Context, group *CommandGroup, state *CmdState) error {
	logger.Warn(ctx, "The '{{|UserCommand|}}%s{{[-]}}' command is deprecated. The only dependency is '{{|UserCommand|}}docker{{[-]}}'.", group.Command)
	if state.Force {
		logger.Notice(ctx, "Force flag ignored.")
	}
	return nil
}

// HandleConfigPm implements the --config-pm commands, which only did something in
// DockSTARTer (DS1).
func HandleConfigPm(ctx context.Context, group *CommandGroup) error {
	logger.Warn(ctx, "The '{{|UserCommand|}}%s{{[-]}}' command is deprecated. Package manager configuration is no longer needed.", group.Command)
	return nil
}

func HandleUpdate(ctx context.Context, group *CommandGroup, state *CmdState, restArgs []string) error {
	arg := func(i int) string {
		if i < len(group.Args) {
			return group.Args[i]
		}
		return ""
	}
	templates := func(spec string) error {
		if err := update.UpdateTemplates(ctx, state.Force, state.Yes, spec); err != nil {
			return logger.Report(ctx, fmt.Errorf("Failed to update the templates: %w", err))
		}
		return nil
	}
	app := func(spec string) error {
		if err := update.SelfUpdate(ctx, state.Force, state.Yes, spec, restArgs); err != nil {
			return logger.Report(ctx, fmt.Errorf("Failed to update %s: %w", version.ApplicationName, err))
		}
		return nil
	}
	switch group.Command {
	case "--update-app":
		return app(arg(0))
	case "--update-templates":
		return templates(arg(0))
	}
	return errors.Join(templates(arg(1)), app(arg(0)))
}

// HandleStatus implements --status.
func HandleStatus(ctx context.Context, group *CommandGroup) error {
	conf := config.LoadAppConfig()
	for _, app := range group.Args {
		logger.Display(ctx, appenv.Status(ctx, app, conf))
	}
	return nil
}

// updateEnv sorts the variables of the env files into place after a command changed them.
func updateEnv(ctx context.Context, conf config.AppConfig, force bool) error {
	err := appenv.Update(ctx, force)
	if err != nil {
		logger.Warn(ctx, "Failed to update env usage: %v", err)
	}
	return err
}

// HandleStatusChange implements --status-enable and --status-disable.
func HandleStatusChange(ctx context.Context, group *CommandGroup) error {
	conf := config.LoadAppConfig()
	change := appenv.Enable
	if group.Command == "--status-disable" {
		change = appenv.Disable
	}
	if err := change(ctx, group.Args, conf); err != nil {
		return fmt.Errorf("Failed to change app status: %w", err)
	}
	_ = updateEnv(ctx, conf, false)
	return nil
}

// HandleRemove implements --remove. Without arguments it's about every disabled app.
func HandleRemove(ctx context.Context, group *CommandGroup, state *CmdState) error {
	conf := config.LoadAppConfig()
	if err := appenv.Remove(ctx, group.Args, conf, state.Yes); err != nil {
		return fmt.Errorf("Failed to remove app variables: %w", err)
	}
	_ = updateEnv(ctx, conf, false)
	return nil
}

// HandleAppVarsCreate implements --add.
func HandleAppVarsCreate(ctx context.Context, group *CommandGroup, state *CmdState) error {
	conf := config.LoadAppConfig()
	var apps []string
	for _, arg := range group.Args {
		app := strings.ToUpper(strings.TrimSpace(arg))
		if !appenv.IsAppBuiltIn(app) {
			logger.Warn(ctx, "Application '{{|App|}}%s{{[-]}}' does not exist.", console.Literal(appenv.GetNiceName(ctx, app)))
			continue
		}
		apps = append(apps, app)
	}
	if len(apps) == 0 {
		return nil
	}

	if err := appenv.MigrateEnabledLines(ctx, conf); err != nil {
		return fmt.Errorf("Failed to update the old variables: %w", err)
	}
	if err := appenv.Enable(ctx, apps, conf); err != nil {
		return fmt.Errorf("Failed to enable apps: %w", err)
	}
	for _, app := range apps {
		if err := appenv.CreateApp(ctx, app, state.Force, conf); err != nil {
			return err
		}
	}
	if updateEnv(ctx, conf, state.Force) == nil {
		for _, app := range apps {
			appenv.UnsetNeedsCreateApp(ctx, app, conf)
		}
	}
	return nil
}

// HandleAppVarsCreateAll implements --env.
func HandleAppVarsCreateAll(ctx context.Context, _group *CommandGroup, state *CmdState) error {
	conf := config.LoadAppConfig()
	if err := appenv.CreateAll(ctx, state.Force, conf); err != nil {
		return fmt.Errorf("Failed to create app variables: %w", err)
	}
	return nil
}

func init() {
	Handle(withGroup(HandleHelp), "-h", "--help")
	Handle(withGroup(HandleVersion), "-V", "--version")
	Handle(withCtx(HandleSysInfo), "--sysinfo")
	Handle(withCtx(HandlePrintVersion), "--print-version")
	Handle(withCtx(HandlePrintTemplatesVersion), "--print-templates-version")
	Handle(withGroupState(HandleInstall), "-i", "--install")
	Handle(withGroupState(HandleAppVarsCreate), "-a", "--add")
	Handle(withGroupState(HandleAppVarsCreateAll), "-e", "--env")
	Handle(withGroup(HandleStatus), "-s", "--status")
	Handle(withGroup(HandleStatusChange), "--status-enable", "--status-disable")
	Handle(withGroup(HandleConfigPm), "--config-pm", "--config-pm-auto", "--config-pm-list", "--config-pm-table", "--config-pm-existing-list", "--config-pm-existing-table")
	Handle(withGroupState(HandleRemove), "-r", "--remove")
}
