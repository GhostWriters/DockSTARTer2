package commands

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/graphics"
)

// Call is what a command's run function gets: the group being run, its flag state,
// the groups after it as arguments, the loaded config, and the host running it.
type Call struct {
	Ctx      context.Context
	Group    *CommandGroup
	State    *CmdState
	RestArgs []string
	Conf     *config.AppConfig
	Host     Host
}

// Host is where a command runs, for the commands that open a screen: the command
// line starts its own program, a session's console panel opens it in the session.
type Host interface {
	Menu(ctx context.Context, target string) error
	AppSelect(ctx context.Context) error
	EditVars(ctx context.Context, appName string, root bool) error
	EditValue(ctx context.Context, appName, varName, file string) error
	ManProtocol(ctx context.Context) graphics.Protocol
	// ReExecArgs returns what to start DS2 again with after an update, given
	// the commands left to run.
	ReExecArgs(ctx context.Context, rest []string) []string
}

// RunFunc runs a command.
type RunFunc func(*Call) error

// handlers maps each flag to its command's run function, registered by Handle.
var handlers = map[string]RunFunc{}

// Handle registers run for flags, which must be a command's flags in commandTable,
// each registered once. Called from init next to each handler.
func Handle(run RunFunc, flags ...string) {
	for _, f := range flags {
		if !inCommandTable(f) {
			panic(fmt.Sprintf("Handle: %s is not a command in commandTable", f))
		}
		if _, dup := handlers[f]; dup {
			panic(fmt.Sprintf("Handle: %s is registered twice", f))
		}
		handlers[f] = run
	}
}

// Handler returns the run function of flag's command, or nil for none. A NeedsEnv
// command sets up a missing .env first.
func Handler(flag string) RunFunc {
	run := handlers[flag]
	if run == nil || !Registry[flag].NeedsEnv {
		return run
	}
	return func(c *Call) error {
		if err := appenv.EnsureEnv(c.Ctx, config.LoadAppConfig()); err != nil {
			return err
		}
		return run(c)
	}
}

// inCommandTable reports whether flag is one of a command's flags in commandTable.
func inCommandTable(flag string) bool {
	for _, e := range commandTable {
		for _, c := range e.Commands {
			if slices.Contains(c.Flags, flag) {
				return true
			}
		}
	}
	return false
}

// withCtx adapts a handler that takes only the context.
func withCtx(f func(context.Context) error) RunFunc {
	return func(c *Call) error { return f(c.Ctx) }
}

// withGroup adapts a handler that takes the context and group.
func withGroup(f func(context.Context, *CommandGroup) error) RunFunc {
	return func(c *Call) error { return f(c.Ctx, c.Group) }
}

// withState adapts a handler that takes the context and flag state.
func withState(f func(context.Context, *CmdState) error) RunFunc {
	return func(c *Call) error { return f(c.Ctx, c.State) }
}

// withGroupState adapts a handler that takes the context, group and flag state.
func withGroupState(f func(context.Context, *CommandGroup, *CmdState) error) RunFunc {
	return func(c *Call) error { return f(c.Ctx, c.Group, c.State) }
}

// runMenu opens the menus at the page the group names, if any.
func runMenu(c *Call) error {
	target := ""
	if len(c.Group.Args) > 0 {
		target = c.Group.Args[0]
	}
	return c.Host.Menu(c.Ctx, target)
}

// runAppSelect opens Application Selection.
func runAppSelect(c *Call) error {
	return c.Host.AppSelect(c.Ctx)
}

// runEditVars opens the variables editor: the global one, or with --edit-app and
// --start-edit-app the named app's. The --edit-* forms open it as the root screen.
func runEditVars(c *Call) error {
	appName := ""
	if strings.HasSuffix(c.Group.Command, "-app") && len(c.Group.Args) > 0 {
		appName = strings.ToUpper(c.Group.Args[0])
	}
	root := strings.HasPrefix(c.Group.Command, "--edit-")
	return c.Host.EditVars(c.Ctx, appName, root)
}

// runEnvEdit opens Set Value for the variable the group names, in the folders an
// earlier group may have just changed.
func runEnvEdit(c *Call) error {
	appName, varName, file, err := EnvEditArgs(c.Group, config.LoadAppConfig())
	if err != nil {
		return err
	}
	return c.Host.EditValue(c.Ctx, appName, varName, file)
}

// runMan shows an app's documentation, with images if the host's terminal draws them.
func runMan(c *Call) error {
	return HandleMan(c.Ctx, c.Group, c.Host.ManProtocol(c.Ctx))
}

// runUpdate updates DS2 and the templates, passing the groups after it on for a
// re-exec.
func runUpdate(c *Call) error {
	return HandleUpdate(c.Ctx, c.Group, c.State, c.Host.ReExecArgs(c.Ctx, c.RestArgs))
}

// runConfigShow shows the loaded config.
func runConfigShow(c *Call) error {
	return HandleConfigShow(c.Ctx, c.Conf)
}

// runConfigSetcap turns the capability grant on (--config-setcap) or off.
func runConfigSetcap(c *Call) error {
	return HandleConfigSetcap(c.Ctx, c.Group.Command == "--config-setcap", c.RestArgs)
}

func init() {
	Handle(runMenu, "-M", "--menu")
	Handle(runAppSelect, "-S", "--select", "--menu-config-app-select", "--menu-app-select")
	Handle(runEditVars, "--edit-global", "--start-edit-global", "--edit-app", "--start-edit-app")
	Handle(runEnvEdit, "--env-edit", "--env-edit-lower")
	Handle(runMan, "--man")
	Handle(runUpdate, "-u", "--update", "--update-app", "--update-templates")
	Handle(runConfigShow, "--config-show", "--show-config")
	Handle(runConfigSetcap, "--config-setcap", "--config-no-setcap")
}

// CommandFlags returns every command flag in commandTable, the Flags section's
// modifiers left out.
func CommandFlags() []string {
	var out []string
	for _, e := range commandTable {
		if e.Section == usageFlags {
			continue
		}
		for _, c := range e.Commands {
			out = append(out, c.Flags...)
		}
	}
	return out
}
