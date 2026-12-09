// Package commands provides the CLI command registry shared between the cmd
// executor and the TUI console panel.
package commands

// Def holds metadata for a command, shared by its flags.
// SessionLocked: blocks the command when a TUI session is active.
// ConsoleSafe: the command can be run from the console panel input bar, in
// both Console and System Console mode (Execute refuses any other).
// ConsoleBlocked: the command can never be run from EITHER console panel
// mode, System Console included, regardless of sudo -- for commands that
// would disrupt or restart the very process serving the console session
// (re-exec, launching another daemon, etc.), not just ones that need
// elevated trust. Some have handlers in this package (--uninstall, --setcap),
// so this, not a missing handler, keeps them out of the console.
// RequiresSudo: the command requires a fresh sudo re-verification when run
// from a remote System Console session (local sessions and the restricted
// Console mode are unaffected -- ConsoleSafe already gates the latter). For
// ConsoleSafe commands whose action isn't already reachable unrestricted
// through the normal TUI menus for any authenticated remote user -- e.g. one
// that redirects a trusted path (config/compose folder) to somewhere an
// attacker controls, rather than a routine app/config operation the menus
// already permit freely.
// ConfigChanging: after running, the TUI should reload config/styles (ConfigChangedMsg).
// AppsChanging: after running, the TUI should refresh the app list (RefreshAppsListMsg).
// NoComposeCheck: the command reads or changes only DS2's own settings, help or
// versions, so a run of nothing else skips the compose override check.
// OwnProgram: on the command line, the command starts its own Bubble Tea program,
// so the cli tint is released before it runs.
// NeedsEnv: the command reads or writes .env, so on a fresh install .env is set up
// first, as -e does.
type Def struct {
	Title          string
	SessionLocked  bool
	ConsoleSafe    bool
	ConsoleBlocked bool
	RequiresSudo   bool
	ConfigChanging bool
	AppsChanging   bool
	NoComposeCheck bool
	OwnProgram     bool
	NeedsEnv       bool
}

// Registry maps CLI flag strings to their definitions, built from commandTable.
// Modelled after the bash version's associative arrays in
// DockSTARTer/includes/cmdline.sh.
var Registry = buildRegistry()

// SkipsComposeCheck reports whether flag's command skips the compose override check.
func SkipsComposeCheck(flag string) bool {
	return Registry[flag].NoComposeCheck
}

// IsConsoleSafe reports whether a command flag is safe to run from the console panel.
func IsConsoleSafe(flag string) bool {
	return Registry[flag].ConsoleSafe
}

// IsRequiresSudo reports whether a command flag needs a fresh sudo
// re-verification when run from a remote System Console session -- see
// Def's RequiresSudo doc comment.
func IsRequiresSudo(flag string) bool {
	return Registry[flag].RequiresSudo
}

// IsConsoleBlocked reports whether a command flag can never be run from
// either console panel mode (restricted Console or System Console),
// regardless of sudo verification -- see Def's ConsoleBlocked doc comment.
func IsConsoleBlocked(flag string) bool {
	return Registry[flag].ConsoleBlocked
}

// IsSessionLocked reports whether a command flag requires an inactive TUI session.
func IsSessionLocked(flag string) bool {
	return Registry[flag].SessionLocked
}

// GroupSessionLocked reports whether running group takes the edit lock: its command's
// SessionLocked, except -c status, which only reads container states.
func GroupSessionLocked(group CommandGroup) bool {
	switch group.Command {
	case "-c", "--compose":
		if len(group.Args) > 0 && group.Args[0] == "status" {
			return false
		}
	}
	return IsSessionLocked(group.Command)
}

// GroupsNeedConfigReload reports whether any group in groups has ConfigChanging set,
// meaning the TUI should reload config/styles after execution.
func GroupsNeedConfigReload(groups []CommandGroup) bool {
	for _, g := range groups {
		if Registry[g.Command].ConfigChanging {
			return true
		}
	}
	return false
}

// GroupsNeedAppsRefresh reports whether any group in groups has AppsChanging set,
// meaning the TUI should refresh the app list after execution.
func GroupsNeedAppsRefresh(groups []CommandGroup) bool {
	for _, g := range groups {
		if Registry[g.Command].AppsChanging {
			return true
		}
	}
	return false
}
