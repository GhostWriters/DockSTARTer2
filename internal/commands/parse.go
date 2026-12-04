package commands

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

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
// mimicking the logic in DockSTARTer's bash implementation. Each command reads its
// words as its Args in commandTable says.
func Parse(args []string) ([]CommandGroup, error) {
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

		if isModifier(arg) {
			currentGroup.Flags = append(currentGroup.Flags, arg)
			lastCommand = arg
			i++
			continue
		}

		// A flag not in the table, or given a "=value" it doesn't take, is an
		// unknown option.
		cmd, value, hasEqualsValue := strings.Cut(arg, "=")
		spec, known := commandArgs[cmd]
		if !known || (hasEqualsValue && !spec.Equals) {
			return nil, &ParseError{Args: expandedArgs, Index: i, Message: "Invalid option %o"}
		}
		currentGroup.Command = cmd
		lastCommand = cmd
		i++
		// --flag=value: the value is the first argument, a name,value pair read as
		// name=value.
		filterBase := i
		if hasEqualsValue {
			if spec.EqualsPair {
				name, val, ok := strings.Cut(value, ",")
				if !ok || strings.Contains(name, "=") {
					return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: fmt.Sprintf("Command %s requires a variable name and a value, separated by a comma.", cmd)}
				}
				value = name + "=" + val
			}
			currentGroup.Args = append(currentGroup.Args, value)
			filterBase--
		}
		p := &argParser{args: expandedArgs, i: i, cmd: cmd, group: &currentGroup}
		if err := spec.read(p, hasEqualsValue); err != nil {
			return nil, err
		}
		if spec.NoFilters {
			for k, a := range currentGroup.Args {
				if compose.IsFilterWord(a) {
					return nil, &ParseError{Args: expandedArgs, Index: filterBase + k, FailingCommand: cmd, Message: "%c doesn't support filters."}
				}
			}
		}
		i = p.i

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

// commandArgs maps each flag in commandTable to how its command reads its words.
var commandArgs = func() map[string]argSpec {
	m := map[string]argSpec{}
	for _, e := range commandTable {
		for _, c := range e.Commands {
			for _, f := range c.Flags {
				m[f] = c.Args
			}
		}
	}
	return m
}()

// isModifier reports whether flag is a modifier: a flag in the table's Flags section,
// or -v/--verbose with a level.
func isModifier(flag string) bool {
	if _, ok := ApplyVerbose(flag, 0); ok {
		return true
	}
	for _, e := range commandTable {
		if e.Section != usageFlags {
			continue
		}
		for _, c := range e.Commands {
			if slices.Contains(c.Flags, flag) {
				return true
			}
		}
	}
	return false
}
