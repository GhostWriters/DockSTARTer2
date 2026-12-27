package commands

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/compose"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/docker"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/system"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
)

// HandleSetcap runs the explicit --setcap command: offer/apply the optional
// CAP_CHOWN/CAP_FOWNER grant on the binary and persist the answer.
// "-y --setcap" makes it fully scriptable (QuestionPrompt auto-accepts).
func HandleSetcap(ctx context.Context, restArgs []string) error {
	asked, enabled, applied, err := system.RunSetcapCommand(ctx)
	// Unanswered, the question leaves the setting as it is.
	if asked {
		config.SaveSetcapAnswer(ctx, enabled)
	}
	if err != nil {
		return err
	}
	// File capabilities only bind at exec time, so when more commands follow
	// on this command line, re-exec with the remainder (the same pattern as
	// "-u -c": update, then re-exec with "-c") so they run with the
	// capabilities active instead of falling back to sudo.
	if applied && len(restArgs) > 0 {
		return reExecRest(ctx, restArgs)
	}
	return nil
}

// HandleConfigSetcap runs --config-setcap / --config-no-setcap: directly set
// the auto_setcap config option with no question asked (the config-style
// counterpart of --setcap, like --theme-shadows/--theme-no-shadows).
// Enabling applies the grant immediately; disabling also removes the
// capabilities from the binary.
func HandleConfigSetcap(ctx context.Context, enable bool, restArgs []string) error {
	config.SaveSetcapAnswer(ctx, enable)
	if !enable {
		return system.DisableSetcap(ctx)
	}
	applied, err := system.EnableSetcap(ctx)
	if err != nil {
		return err
	}
	// Same re-exec-with-the-remainder pattern as --setcap, so commands that
	// follow on this command line run with the capabilities active.
	if applied && len(restArgs) > 0 {
		return reExecRest(ctx, restArgs)
	}
	return nil
}

// reExecRest re-executes DS2 with the remaining (not yet processed) command
// line, so those commands run in a process that picked up the just-applied
// file capabilities at exec time.
func reExecRest(ctx context.Context, restArgs []string) error {
	return update.ReExec(ctx, sessionlocks.ResolvedExePath(), restArgs)
}

// HandleList lists apps: -l all of them in a table with their state, each --list-*
// command the names of some.
func HandleList(ctx context.Context, group *CommandGroup) error {
	conf := config.LoadAppConfig()
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	var apps []string
	var err error
	switch group.Command {
	case "-l", "--list", "--list-builtin":
		apps, err = appenv.ListBuiltinApps()
	case "--list-added":
		apps, err = appenv.ListAddedApps(ctx, envFile)
	case "--list-deprecated":
		apps, err = appenv.ListDeprecatedApps(ctx)
	case "--list-enabled":
		apps, err = appenv.ListEnabledApps(conf)
	case "--list-disabled":
		apps, err = appenv.ListDisabledApps(envFile)
	case "--list-nondeprecated":
		apps, err = appenv.ListNonDeprecatedApps(ctx)
	case "--list-referenced":
		apps, err = appenv.ListReferencedApps(ctx, conf)
	}
	if err != nil {
		return fmt.Errorf("Cannot list the applications: %w", err)
	}

	if group.Command != "-l" && group.Command != "--list" {
		for _, app := range apps {
			logger.Display(ctx, appenv.GetNiceName(ctx, app))
		}
		return nil
	}
	var cells []string
	for _, app := range apps {
		deprecated, added, disabled := "", "", ""
		if appenv.IsAppDeprecated(ctx, app) {
			deprecated = "[*DEPRECATED*]"
		}
		if appenv.IsAppAdded(ctx, app, envFile) {
			added = "*ADDED*"
			if appenv.IsAppDisabled(ctx, app, envFile) {
				disabled = "(Disabled)"
			}
		}
		cells = append(cells, appenv.GetNiceName(ctx, app), deprecated, added, disabled)
	}
	logger.DisplayTable(ctx, []string{"Application", "Deprecated", "Added", "Disabled"}, cells)
	return nil
}

// HandleConfigShow implements --config-show.
func HandleConfigShow(ctx context.Context, conf *config.AppConfig) error {
	config.ShowAppConfig(ctx, conf)
	return nil
}

// HandlePrune implements --prune.
func HandlePrune(ctx context.Context, state *CmdState) error {
	if err := docker.Prune(ctx, state.Yes); err != nil {
		return fmt.Errorf("Prune failed: %w", err)
	}
	return nil
}

// HandleReset implements --reset, after which every app is looked at again.
func HandleReset(ctx context.Context) error {
	logger.Notice(ctx, "Resetting {{|ApplicationName|}}%s{{[-]}} to process all actions.", version.ApplicationName)
	system.SetPermissions(ctx, paths.GetTimestampsDir())
	if err := paths.ResetNeeds(); err != nil {
		return fmt.Errorf("Failed to reset: %w", err)
	}
	return nil
}

// HandleTest implements --test, for DS2's developers: it runs the tests with a name, in
// the source folder it's started in. "panic" shows what a fatal error looks like.
func HandleTest(ctx context.Context, group *CommandGroup) error {
	name := group.Args[0]
	if strings.EqualFold(name, "panic") {
		logger.FatalWithStack(ctx, "SIMULATED PANIC: This is a test of the stack trace colorization.")
	}
	cmd := exec.CommandContext(ctx, "go", "test", "-v", "-run", name, "./...")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// composeArgs returns the operation and apps that the arguments of --compose name.
func composeArgs(group *CommandGroup) (operation string, apps []string) {
	if len(group.Args) == 0 {
		return "update", nil
	}
	return group.Args[0], group.Args[1:]
}

// ComposeSubtitle returns the line that says what a --compose command is about to do.
func ComposeSubtitle(group *CommandGroup) string {
	operation, apps := composeArgs(group)
	return compose.YesNotice(operation, strings.Join(apps, ", "))
}

// HandleCompose implements --compose.
func HandleCompose(ctx context.Context, group *CommandGroup, state *CmdState) error {
	operation, apps := composeArgs(group)
	if operation == "run" && len(apps) != 1 {
		return logger.Errorf("{{|UsageCommand|}}-c run{{[-]}} takes one job name.")
	}

	deps := compose.DepsDefault
	switch {
	case state.Deps && state.NoDeps:
		return logger.Errorf("{{|UsageCommand|}}-D{{[-]}} and {{|UsageCommand|}}--no-deps{{[-]}} can't be used together.")
	case state.Deps:
		deps = compose.DepsInclude
	case state.NoDeps:
		deps = compose.DepsNone
	}

	if err := compose.ExecuteCompose(ctx, state.Yes, state.Force, deps, operation, apps...); err != nil {
		return fmt.Errorf("Compose failed: %w", err)
	}
	return nil
}

func init() {
	Handle(withGroupState(HandleCompose), "-c", "--compose")
	Handle(withState(HandlePrune), "-p", "--prune")
	Handle(withCtx(HandleReset), "-R", "--reset")
	Handle(withGroup(HandleTest), "-t", "--test")
	Handle(withGroup(HandleList), "-l", "--list", "--list-added", "--list-builtin", "--list-deprecated", "--list-enabled", "--list-disabled", "--list-nondeprecated", "--list-referenced")
	Handle(func(c *Call) error { return HandleSetcap(c.Ctx, c.RestArgs) }, "--setcap")
}
