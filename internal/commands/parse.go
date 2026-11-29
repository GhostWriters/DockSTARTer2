package commands

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"DockSTARTer2/internal/compose"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/version"
)

var ErrHelp = errors.New("help shown")

// isFlag reports whether arg is an option: it starts with "-" and isn't a lone "-",
// which is a word like any other (a filter's subtract).
func isFlag(arg string) bool {
	return strings.HasPrefix(arg, "-") && arg != "-"
}

// refusesFilters lists the commands that take app or container names but no filters
// yet, so filter syntax (compose.IsFilterWord) given to them is a parse error.
var refusesFilters = map[string]bool{
	"-a": true, "--add": true,
	"-r": true, "--remove": true,
	"-s": true, "--status": true,
	"--status-enable": true, "--status-disable": true,
	"--env-appvars": true, "--env-appvars-lines": true,
	"--start": true, "--stop": true, "--restart": true,
	"--logs": true,
}

// ParseError wraps argument parsing errors to provide rich output matching bash script style
type ParseError struct {
	Args           []string // The full argument list passed to Parse
	Index          int      // The index where the error occurred
	Message        string   // The specific error message
	FailingCommand string   // The command being processed (e.g. "--test")
}

func (e *ParseError) Error() string {
	indent := "   "

	// Build command line string
	var cmdLineParts []string

	// Prepend "ds2" as the command text
	cmdLineParts = append(cmdLineParts, fmt.Sprintf("{{|UserCommand|}}%s{{[-]}}", version.CommandName))

	for i := 0; i <= e.Index && i < len(e.Args); i++ {
		str := e.Args[i]
		if i == e.Index {
			// Highlight failing option
			str = fmt.Sprintf("{{|UserCommandError|}}%s{{[-]}}", str)
		} else {
			str = fmt.Sprintf("{{|UserCommand|}}%s{{[-]}}", str)
		}
		cmdLineParts = append(cmdLineParts, str)
	}

	// Join parts and wrap in single quotes as a whole visual unit (bash style)
	cmdLineStr := "'" + strings.Join(cmdLineParts, " ") + "'"
	caretOffset := len(indent) + 1 + len(version.CommandName) + 1
	for i := 0; i < e.Index && i < len(e.Args); i++ {
		caretOffset += len(e.Args[i]) + 1
	}
	pointerLine := strutil.Repeat(" ", caretOffset) + "{{|UserCommandErrorMarker|}}^{{[-]}}"

	// Format Message
	failingOpt := ""
	if e.Index < len(e.Args) {
		failingOpt = e.Args[e.Index]
	}

	formattedCmd := fmt.Sprintf("'{{|UserCommand|}}%s{{[-]}}'", e.FailingCommand)
	formattedOpt := fmt.Sprintf("'{{|UserCommand|}}%s{{[-]}}'", failingOpt)

	replacer := strings.NewReplacer(
		"%c", formattedCmd,
		"%o", formattedOpt,
	)
	formattedMsg := replacer.Replace(e.Message)

	out := fmt.Sprintf("Error in command line:\n\n%s%s\n%s\n\n%s%s\n", indent, cmdLineStr, pointerLine, indent, formattedMsg)

	if e.FailingCommand != "" {
		out += "\nUsage is:\n"
		usageStr := GetUsage(e.FailingCommand, true)
		lines := strings.Split(usageStr, "\n")
		for _, line := range lines {
			out += fmt.Sprintf("%s%s\n", indent, line)
		}
	} else {
		out += fmt.Sprintf("\n%sRun '{{|UserCommand|}}%s --help{{[-]}}' for usage.\n", indent, version.CommandName)
	}

	return out
}

// CommandGroup represents a parsed group of flags and a command with its arguments
type CommandGroup struct {
	Flags   []string
	Command string
	Args    []string
}

// FullSlice returns the reconstructed slice of strings for the group
func (cg CommandGroup) FullSlice() []string {
	var s []string
	s = append(s, cg.Flags...)
	if cg.Command != "" {
		s = append(s, cg.Command)
	}
	s = append(s, cg.Args...)
	return s
}

// CommandSlice returns the command and its arguments as a slice
func (cg CommandGroup) CommandSlice() []string {
	var s []string
	if cg.Command != "" {
		s = append(s, cg.Command)
	}
	s = append(s, cg.Args...)
	return s
}

// Flatten converts a slice of CommandGroups into a single slice of strings
func Flatten(groups []CommandGroup) []string {
	var s []string
	for _, g := range groups {
		s = append(s, g.FullSlice()...)
	}
	return s
}

// Parse parses the raw command line arguments into groups of command operations
// mimicking the logic in DockSTARTer's bash implementation.
// Each call uses a fresh FlagSet so repeated calls (e.g. from the console panel)
// never share or re-register flag state with each other or the CLI.
func Parse(args []string) ([]CommandGroup, error) {
	fs := NewFlagSet()

	// Lists based on cmdline.sh
	modifiers := map[string]bool{
		"-f": true, "--force": true,
		"-g": true, "--gui": true,
		"-v": true, "--verbose": true,
		"-x": true, "--debug": true,
		"-y": true, "--yes": true,
		"-F": true, "--follow": true,
		"-D": true, "--deps": true,
		"--no-deps": true,
	}

	IsModifier := func(s string) bool {
		_, isVerbose := ApplyVerbose(s, 0)
		return modifiers[s] || isVerbose
	}

	// Pre-process args to expand combined short flags (e.g. -fc -> -f -c)
	var expandedArgs []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && len(arg) > 2 {
			// A value after = or : belongs to the last flag in the group: -xv=2 -> -x -v=2.
			chars, value := arg[1:], ""
			if i := strings.IndexAny(chars, "=:"); i > 0 {
				chars, value = chars[:i], chars[i:]
			}
			for j, c := range chars {
				flag := fmt.Sprintf("-%c", c)
				if j == len(chars)-1 {
					flag += value
				}
				expandedArgs = append(expandedArgs, flag)
			}
		} else {
			expandedArgs = append(expandedArgs, arg)
		}
	}

	var groups []CommandGroup
	var currentGroup CommandGroup
	var lastCommand string

	i := 0
	for i < len(expandedArgs) {
		arg := expandedArgs[i]

		if !isFlag(arg) {
			return nil, &ParseError{Args: expandedArgs, Index: i, Message: fmt.Sprintf("invalid option '%s'", arg), FailingCommand: lastCommand}
		}

		if IsModifier(arg) {
			currentGroup.Flags = append(currentGroup.Flags, arg)
			lastCommand = arg
			i++
			continue
		}

		// Validate that the command is a known flag
		cmdToCheck := arg
		if strings.Contains(cmdToCheck, "=") {
			cmdToCheck = strings.SplitN(cmdToCheck, "=", 2)[0]
		}

		cmdName := strings.TrimLeft(cmdToCheck, "-")
		var validFlag *pflag.Flag
		if strings.HasPrefix(cmdToCheck, "--") {
			validFlag = fs.Lookup(cmdName)
		} else if len(cmdName) == 1 {
			validFlag = fs.ShorthandLookup(cmdName)
		}

		// A flag not supporting "=value" (only envShorthandCommands do) is
		// treated the same as an unrecognized flag entirely -- same error,
		// same caret pointer -- rather than a separate bespoke message.
		if validFlag == nil || (strings.Contains(arg, "=") && !envShorthandCommands[cmdToCheck]) {
			return nil, &ParseError{Args: expandedArgs, Index: i, Message: "Invalid option %o"}
		}

		// Set command. currentGroup.Command keeps the raw arg (with any
		// "=value" shorthand still attached, for handlers like HandleEnvGet
		// that split it back out themselves); cmd/lastCommand use the base
		// flag name so the switch below and ParseError's usage lookup both
		// match regardless of whether the shorthand was used.
		currentGroup.Command = arg
		cmd := BaseCommand(arg)
		lastCommand = cmd
		// hasEqualsValue is true for the "--flag=value" shorthand -- the
		// value is already embedded in arg itself, so the required-argument
		// checks below (which look at the *next* token) must not apply.
		hasEqualsValue := arg != cmd
		i++
		argStart := i // where this command's arguments start in expandedArgs

		consumesUntilDash := false

		switch cmd {
		case "-a", "--add",
			"--env-appvars", "--env-appvars-lines",
			"-s", "--status",
			"--status-enable", "--status-disable":
			if !hasEqualsValue && (i >= len(expandedArgs) || isFlag(expandedArgs[i])) {
				return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: fmt.Sprintf("Command %s requires one or more application names.", cmd)}
			}
			consumesUntilDash = true

		case "--env-get", "--env-get-line", "--env-get-line-regex", "--env-get-literal",
			"--env-get-lower", "--env-get-lower-line", "--env-get-lower-literal":
			if !hasEqualsValue && (i >= len(expandedArgs) || isFlag(expandedArgs[i])) {
				return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: fmt.Sprintf("Command %s requires one or more variable names.", cmd)}
			}
			consumesUntilDash = true

		case "--env-set", "--env-set-lower", "--env-set-literal", "--env-set-lower-literal",
			"-r", "--remove",
			"--config-web-ancestors", "--config-web-frame-ancestors",
			"--config-web-hosts", "--config-web-allowed-hosts":
			consumesUntilDash = true

		case "--start", "--stop", "--restart":
			if i >= len(expandedArgs) || isFlag(expandedArgs[i]) {
				return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: fmt.Sprintf("Command %s requires at least one container name.", cmd)}
			}
			consumesUntilDash = true

		case "--logs":
			if i >= len(expandedArgs) || isFlag(expandedArgs[i]) {
				return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: fmt.Sprintf("Command %s requires a container name.", cmd)}
			}
			currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
			i++

		case "-c", "--compose":
			if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
				sub := expandedArgs[i]
				validSubs := map[string]bool{
					"pull": true, "up": true, "down": true, "stop": true, "start": true, "restart": true, "update": true,
					"create": true, "kill": true, "pause": true, "unpause": true, "rm": true, "run": true, "status": true,
					"generate": true, "merge": true,
				}
				if !validSubs[sub] {
					return nil, &ParseError{Args: expandedArgs, Index: i, FailingCommand: cmd, Message: "Invalid compose option %o"}
				}
				currentGroup.Args = append(currentGroup.Args, sub)
				i++
				if sub != "generate" && sub != "merge" {
					consumesUntilDash = true
				}
			}

		case "-t", "--test", "--man", "--config-pm", "--config-folder", "--config-compose-folder",
			"--edit-app", "--start-edit-app",
			"--env-edit", "--env-edit-lower", "--env-appfiles":
			if i >= len(expandedArgs) || isFlag(expandedArgs[i]) {
				return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: fmt.Sprintf("Command %s requires an argument.", cmd)}
			}
			currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
			i++

		case "-T", "--theme", "--theme-shadow-level", "--theme-border-color",
			"--theme-dialog-title", "--theme-submenu-title", "--theme-panel-title",
			"--theme-checkbox-brackets", "--theme-radio-brackets", "--theme-tab-layout", "--theme-pane-layout",
			"--theme-spinner-speed", "--theme-refresh-rate",
			"--theme-markdown-hyperlinks", "--theme-hyperlinks", "--config-panel":
			// An optional value, then an optional connection-type list (see
			// splitThemeValueArgs).
			for range 2 {
				if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
					currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
					i++
				} else {
					break
				}
			}

		case "--theme-lines", "--theme-no-lines", "--theme-line", "--theme-no-line",
			"--theme-borders", "--theme-no-borders", "--theme-border", "--theme-no-border",
			"--theme-large-buttons", "--theme-no-large-buttons",
			"--theme-large-titlebars", "--theme-no-large-titlebars",
			"--theme-shadows", "--theme-no-shadows", "--theme-shadow", "--theme-no-shadow",
			"--theme-scrollbar", "--theme-no-scrollbar", "--theme-scrollbars", "--theme-no-scrollbars",
			"--theme-spinner", "--theme-no-spinner", "--theme-spinners", "--theme-no-spinners",
			"--theme-menu-brackets", "--theme-no-menu-brackets",
			"--theme-show-preview", "--theme-no-show-preview":
			// An optional connection-type list.
			if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
				currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
				i++
			}

		case "-S", "--select", "--menu-config-app-select", "--menu-app-select":
			if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
				currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
				i++
			}

		case "-M", "--menu":
			if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
				sub := expandedArgs[i]
				validSubs := map[string]bool{
					"main": true, "config": true, "options": true,
					"options-display": true, "display": true,
					"options-theme": true, "theme": true, "appearance": true,
					"config-app-select": true, "app-select": true, "select": true,
				}
				bare := strings.TrimPrefix(sub, "start-")
				if !validSubs[sub] && (!strings.HasPrefix(sub, "start-") || !validSubs[bare]) {
					return nil, &ParseError{Args: expandedArgs, Index: i, FailingCommand: cmd, Message: "Invalid option %o"}
				}
				currentGroup.Args = append(currentGroup.Args, sub)
				i++
			}

		case "--disconnect":
			// Optional target: all, web, ssh, ip:port, or a bare port number.
			if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
				currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
				i++
			}

		case "--server":
			if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
				sub := expandedArgs[i]
				validSubs := map[string]bool{
					"status": true, "start": true, "start-ssh": true, "start-web": true,
					"stop": true, "restart": true,
					"disconnect": true, "install": true, "uninstall": true,
					"enable": true, "disable": true,
				}
				if !validSubs[sub] {
					return nil, &ParseError{Args: expandedArgs, Index: i, FailingCommand: cmd, Message: "Invalid option %o"}
				}
				currentGroup.Args = append(currentGroup.Args, sub)
				i++
				// Consume optional numeric args:
				//   stop:    [port]
				//   restart: [port [newSshPort [newWebPort]]]  — port=0 targets single instance
				//   start/install/enable: [sshPort [webPort]]
				maxExtra := 2
				if sub == "restart" {
					maxExtra = 3
				}
				for count := 0; count < maxExtra; count++ {
					if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
						arg := expandedArgs[i]
						// Accept empty string ("") or numeric value; reject anything else.
						if arg != "" {
							if _, err := strconv.Atoi(arg); err != nil {
								break
							}
						}
						currentGroup.Args = append(currentGroup.Args, arg)
						i++
					} else {
						break
					}
				}
				// disconnect also takes an optional non-numeric target arg
				if sub == "disconnect" && i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
					currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
					i++
				}
			}

		case "--theme-extract":
			if i >= len(expandedArgs) || isFlag(expandedArgs[i]) {
				return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: fmt.Sprintf("Command %s requires a theme name.", cmd)}
			}
			currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
			i++
			for count := 0; count < 2; count++ {
				if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
					currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
					i++
				} else {
					break
				}
			}

		case "--tint":
			// <ref> plus up to two more args, in any order (see
			// splitTintTypeElementArgs -- an element arg ends with ":",
			// a connection-type arg doesn't); either or both may be omitted,
			// meaning "all". <ref> uses the same vocabulary as ui.theme
			// ("user:"/"file:"/"embedded:"/"repo:"/bare-name).
			for range 3 {
				if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
					currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
					i++
				} else {
					break
				}
			}
			if len(currentGroup.Args) > 1 {
				typeElementArgs := currentGroup.Args[1:]
				if err := checkCLIConnTypeScope(expandedArgs, cmd, i-len(typeElementArgs), typeElementArgs); err != nil {
					return nil, err
				}
			}

		case "--theme-tint", "--theme-no-tint", "--theme-ansi-override", "--theme-no-ansi-override":
			// Up to two args, in any order (see splitTintTypeElementArgs);
			// either or both may be omitted, meaning "all".
			for range 2 {
				if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
					currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
					i++
				} else {
					break
				}
			}
			if len(currentGroup.Args) > 0 {
				if err := checkCLIConnTypeScope(expandedArgs, cmd, i-len(currentGroup.Args), currentGroup.Args); err != nil {
					return nil, err
				}
			}

		case "--tint-list", "--tint-table":
			// Any number of args, all optional, in any order -- splitTintArgs
			// sorts each by shape (a source filter's parts all end with
			// ":") and joins same-kind ones together. Just capture every
			// non-flag token here.
			for i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
				currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
				i++
			}

		case "--ansi-override":
			// <slot> <value> are both required; the trailing connection-type
			// arg is optional (omitted means "all"), same as --tint.
			if i >= len(expandedArgs) || isFlag(expandedArgs[i]) {
				return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: fmt.Sprintf("Command %s requires a color slot name.", cmd)}
			}
			currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
			i++
			if i >= len(expandedArgs) || isFlag(expandedArgs[i]) {
				return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: fmt.Sprintf("Command %s requires a value (a color, or \"none\" to clear).", cmd)}
			}
			currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
			i++
			if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
				currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
				i++
			}

		case "--theme-extract-all":
			if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
				currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
				i++
			}

		case "--app-template-extract", "--app-template-new":
			if i >= len(expandedArgs) || isFlag(expandedArgs[i]) {
				return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: fmt.Sprintf("Command %s requires an app name.", cmd)}
			}
			currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
			i++
			if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
				currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
				i++
			}

		case "-u", "--update", "--update-app", "--update-templates", "-V", "--version":
			for count := 0; count < 2; count++ {
				if i < len(expandedArgs) && !isFlag(expandedArgs[i]) {
					currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
					i++
				} else {
					break
				}
			}

		case "-h", "--help":
			if i < len(expandedArgs) && isFlag(expandedArgs[i]) {
				currentGroup.Args = append(currentGroup.Args, expandedArgs[i])
				i++
			}

		case "--server-daemon":
			currentGroup.Args = append(currentGroup.Args, expandedArgs[i:]...)
			i = len(expandedArgs)

		case "-i", "--install",
			"-p", "--prune",
			"-R", "--reset",
			"--start-all", "--stop-all", "--restart-all",
			"--start-stopped", "--stop-started", "--restart-started",
			"--uninstall",
			"-e", "--env",
			"--setcap", "--config-setcap", "--config-no-setcap",
			"--edit-global", "--start-edit-global",
			"-l", "--list", "--list-added", "--list-builtin", "--list-deprecated", "--list-enabled", "--list-disabled", "--list-nondeprecated", "--list-referenced",
			"--config-pm-list", "--config-pm-table", "--config-pm-existing-list", "--config-pm-existing-table",
			"--config-show", "--show-config":
			// Do nothing, consumesUntilDash is false

		default:
		}

		if consumesUntilDash {
			for i < len(expandedArgs) {
				nextArg := expandedArgs[i]
				if isFlag(nextArg) {
					break
				}
				currentGroup.Args = append(currentGroup.Args, nextArg)
				i++
			}
		}

		if refusesFilters[cmd] {
			for k, a := range currentGroup.Args {
				if compose.IsFilterWord(a) {
					return nil, &ParseError{Args: expandedArgs, Index: argStart + k, FailingCommand: cmd, Message: "%c doesn't support filters."}
				}
			}
		}

		groups = append(groups, currentGroup)
		currentGroup = CommandGroup{}
	}

	if len(currentGroup.Flags) > 0 {
		groups = append(groups, currentGroup)
	}

	return groups, nil
}

// ApplyVerbose reports whether flag is a verbose modifier and, if so, returns the
// verbosity level after it: level+1 for -v or --verbose, N for -v=N or --verbose=N (or
// with : for =). Flags apply left to right, so -v=2 -v is level 3 and -v -v=2 is 2.
func ApplyVerbose(flag string, level int) (int, bool) {
	name, value, hasValue := strings.Cut(flag, "=")
	if !hasValue {
		name, value, hasValue = strings.Cut(flag, ":")
	}
	if name != "-v" && name != "--verbose" {
		return level, false
	}
	if !hasValue {
		return level + 1, true
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return level, false
	}
	return n, true
}
