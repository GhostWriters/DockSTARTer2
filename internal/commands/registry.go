// Package commands provides the CLI command registry shared between the cmd
// executor and the TUI console panel.
package commands

// Def says how a command is run. Its flags share it.
type Def struct {
	Title string

	// SessionLocked has it hold the edit lock, so not run while a session is editing.
	SessionLocked bool
	// ConsoleSafe lets the console panel run it, in Console and System Console mode.
	ConsoleSafe bool
	// ConsoleBlocked keeps it out of the panel in both, even with sudo: it would
	// disturb the very process that the panel is in.
	ConsoleBlocked bool
	// RequiresSudo has a remote System Console session show that it knows the sudo
	// password first. It's for what the menus don't let every remote user do, such
	// as pointing the config folder somewhere else.
	RequiresSudo bool
	// ConfigChanging has the menus load the settings again after it.
	ConfigChanging bool
	// AppsChanging has the menus list the apps again after it.
	AppsChanging bool
	// NoComposeCheck leaves out the check of the compose override file: it has to do
	// with DS2 itself only.
	NoComposeCheck bool
	// OwnProgram is for one that runs the menus or a server itself.
	OwnProgram bool
	// NeedsEnv has .env set up first if it's missing, as -e does.
	NeedsEnv bool
}

// Registry maps CLI flag strings to their definitions, built from commandTable.
// Modeled after the bash version's associative arrays in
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
