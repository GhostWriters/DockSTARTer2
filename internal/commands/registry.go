// Package commands provides the CLI command registry shared between the cmd
// executor and the TUI console panel.
package commands

import "strings"

// envShorthandCommands is every flag whose handler actually supports the
// legacy "--flag=value" syntax (HandleEnvGet/HandleEnvSet split it back out
// of CommandGroup.Command themselves) -- BaseCommand only normalizes these.
// Any other flag typed with "=" is left alone and rejected as an unknown
// option, rather than silently routed to a handler whose own internal
// switch still compares the untouched raw command and finds no match.
var envShorthandCommands = map[string]bool{
	"--env-get": true, "--env-get-line": true, "--env-get-line-regex": true, "--env-get-literal": true,
	"--env-get-lower": true, "--env-get-lower-line": true, "--env-get-lower-literal": true,
	"--env-set": true, "--env-set-lower": true, "--env-set-literal": true, "--env-set-lower-literal": true,
}

// BaseCommand strips a "=value" shorthand suffix (e.g. "--env-get=VAR") off
// a raw flag argument, returning just the flag name -- every Registry
// lookup and top-level dispatch switch must compare against this, not the
// raw argument, for the handful of flags in envShorthandCommands, which are
// stored with the value still attached in CommandGroup.Command for their
// own handlers to split back out. Any other flag is returned unchanged.
func BaseCommand(s string) string {
	idx := strings.Index(s, "=")
	if idx == -1 {
		return s
	}
	base := s[:idx]
	if !envShorthandCommands[base] {
		return s
	}
	return base
}

// Def holds metadata for a command, shared by its flags.
// SessionLocked: blocks the command when a TUI session is active.
// ConsoleSafe: the command can be run from the restricted console panel
// input bar (unenforced in System Console, which allows any ds2 command).
// ConsoleBlocked: the command can never be run from EITHER console panel
// mode, System Console included, regardless of sudo -- for commands that
// would disrupt or restart the very process serving the console session
// (re-exec, launching another daemon, etc.), not just ones that need
// elevated trust. Currently these have no commands.Execute dispatch case at
// all (they're handled elsewhere, e.g. cmd/executor.go's startup-flag path),
// so this is a deliberate guard against a future case being added there
// without anyone reconsidering console-safety.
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
type Def struct {
	Title          string
	SessionLocked  bool
	ConsoleSafe    bool
	ConsoleBlocked bool
	RequiresSudo   bool
	ConfigChanging bool
	AppsChanging   bool
}

// Registry maps CLI flag strings to their definitions, built from commandTable.
// Modelled after the bash version's associative arrays in
// DockSTARTer/includes/cmdline.sh.
var Registry = buildRegistry()

// composeCheckSkipped is every command that reads or changes only DS2's own settings,
// help or versions, so a run of nothing else skips the compose override check.
var composeCheckSkipped = map[string]bool{
	"--ansi-override": true, "--app-template-extract": true, "--app-template-new": true,
	"--config-compose-folder": true, "--config-folder": true, "--config-panel": true,
	"--config-show": true, "--config-web-allowed-hosts": true, "--config-web-ancestors": true,
	"--config-web-frame-ancestors": true, "--config-web-hosts": true, "--env-appfiles": true,
	"--help": true, "--man": true, "--print-templates-version": true, "--print-version": true,
	"--show-config": true, "--sysinfo": true, "--theme": true, "--theme-ansi-override": true,
	"--theme-border": true, "--theme-border-color": true, "--theme-borders": true,
	"--theme-checkbox-brackets": true, "--theme-dialog-title": true, "--theme-extract": true,
	"--theme-extract-all": true, "--theme-hyperlinks": true, "--theme-large-buttons": true,
	"--theme-large-titlebars": true, "--theme-line": true, "--theme-lines": true,
	"--theme-list": true, "--theme-markdown-hyperlinks": true, "--theme-menu-brackets": true,
	"--theme-no-ansi-override": true, "--theme-no-border": true, "--theme-no-borders": true,
	"--theme-no-large-buttons": true, "--theme-no-large-titlebars": true, "--theme-no-line": true,
	"--theme-no-lines": true, "--theme-no-menu-brackets": true, "--theme-no-scrollbar": true,
	"--theme-no-scrollbars": true, "--theme-no-shadow": true, "--theme-no-shadows": true,
	"--theme-no-show-preview": true, "--theme-no-spinner": true, "--theme-no-spinners": true,
	"--theme-no-tint": true, "--theme-pane-layout": true, "--theme-panel-title": true,
	"--theme-radio-brackets": true, "--theme-refresh-rate": true, "--theme-scrollbar": true,
	"--theme-scrollbars": true, "--theme-shadow": true, "--theme-shadow-level": true,
	"--theme-shadows": true, "--theme-show-preview": true, "--theme-spinner": true,
	"--theme-spinner-speed": true, "--theme-spinners": true, "--theme-submenu-title": true,
	"--theme-tab-layout": true, "--theme-table": true, "--theme-tint": true, "--tint": true,
	"--tint-list": true, "--tint-table": true, "--version": true, "-T": true, "-V": true, "-h": true,
}

// SkipsComposeCheck reports whether flag's command skips the compose override check.
func SkipsComposeCheck(flag string) bool {
	return composeCheckSkipped[BaseCommand(flag)]
}

// IsConsoleSafe reports whether a command flag is safe to run from the console panel.
func IsConsoleSafe(flag string) bool {
	return Registry[BaseCommand(flag)].ConsoleSafe
}

// IsRequiresSudo reports whether a command flag needs a fresh sudo
// re-verification when run from a remote System Console session -- see
// Def's RequiresSudo doc comment.
func IsRequiresSudo(flag string) bool {
	return Registry[BaseCommand(flag)].RequiresSudo
}

// IsConsoleBlocked reports whether a command flag can never be run from
// either console panel mode (restricted Console or System Console),
// regardless of sudo verification -- see Def's ConsoleBlocked doc comment.
func IsConsoleBlocked(flag string) bool {
	return Registry[BaseCommand(flag)].ConsoleBlocked
}

// IsSessionLocked reports whether a command flag requires an inactive TUI session.
func IsSessionLocked(flag string) bool {
	return Registry[BaseCommand(flag)].SessionLocked
}

// GroupSessionLocked reports whether running group takes the edit lock: its command's
// SessionLocked, except -c status, which only reads container states.
func GroupSessionLocked(group CommandGroup) bool {
	switch BaseCommand(group.Command) {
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
		if Registry[BaseCommand(g.Command)].ConfigChanging {
			return true
		}
	}
	return false
}

// GroupsNeedAppsRefresh reports whether any group in groups has AppsChanging set,
// meaning the TUI should refresh the app list after execution.
func GroupsNeedAppsRefresh(groups []CommandGroup) bool {
	for _, g := range groups {
		if Registry[BaseCommand(g.Command)].AppsChanging {
			return true
		}
	}
	return false
}
