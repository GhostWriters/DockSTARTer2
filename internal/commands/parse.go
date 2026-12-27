package commands

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/compose"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/version"
)

// isFlag reports whether arg is an option: it starts with "-" and isn't a lone "-",
// which is a word like any other (a filter's subtract).
func isFlag(arg string) bool {
	return strings.HasPrefix(arg, "-") && arg != "-"
}

// ParseError is a command line that can't be read. Error shows it as the bash
// version does: the line up to the word at fault, a caret under that word, the
// message and the command's usage.
type ParseError struct {
	Args  []string // the expanded command line
	Index int      // the word at fault, in Args
	// Message says what's wrong, with style tags; %c stands for the command and %o
	// for the word at fault.
	Message string
	// FailingCommand is the command being read, for its usage; "" for none.
	FailingCommand string
}

func (e *ParseError) StyledText() {} // see logger.ErrorText

// message returns Message with %c and %o filled in.
func (e *ParseError) message() string {
	failing := ""
	if e.Index < len(e.Args) {
		failing = QuoteWord(e.Args[e.Index])
	}
	return strings.NewReplacer(
		"%c", "'{{|UserCommand|}}"+e.FailingCommand+"{{[-]}}'",
		"%o", "'{{|UserCommand|}}"+console.Literal(failing)+"{{[-]}}'",
	).Replace(e.Message)
}

func (e *ParseError) Error() string {
	const indent = "   "

	words := []string{"{{|UserCommand|}}" + version.CommandName + "{{[-]}}"}
	caret := len(indent) + 1 + len(version.CommandName) + 1
	for i, arg := range e.Args[:min(e.Index+1, len(e.Args))] {
		word := QuoteWord(arg)
		tag := "UserCommand"
		if i == e.Index {
			tag = "UserCommandError"
		} else {
			caret += ansi.StringWidth(word) + 1
		}
		words = append(words, "{{|"+tag+"|}}"+console.Literal(word)+"{{[-]}}")
	}

	var out strings.Builder
	fmt.Fprintf(&out, "Error in command line:\n\n%s'%s'\n", indent, strings.Join(words, " "))
	fmt.Fprintf(&out, "%s{{|UserCommandErrorMarker|}}^{{[-]}}\n\n%s%s\n", strutil.Repeat(" ", caret), indent, e.message())
	if e.FailingCommand == "" {
		fmt.Fprintf(&out, "\n%sRun '{{|UserCommand|}}%s --help{{[-]}}' for usage.\n", indent, version.CommandName)
		return out.String()
	}
	out.WriteString("\nUsage is:\n")
	for _, line := range strings.Split(GetUsage(e.FailingCommand, true), "\n") {
		out.WriteString(indent + line + "\n")
	}
	return out.String()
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

// Flatten converts a slice of CommandGroups into a single slice of strings
func Flatten(groups []CommandGroup) []string {
	var s []string
	for _, g := range groups {
		s = append(s, g.FullSlice()...)
	}
	return s
}

// CommandLine returns cg as it's typed: `ds2 -a "my app"`.
func (cg CommandGroup) CommandLine() string {
	words := []string{version.CommandName}
	for _, word := range cg.FullSlice() {
		words = append(words, QuoteWord(word))
	}
	return strings.Join(words, " ")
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
			return nil, &ParseError{Args: expandedArgs, Index: i, Message: "Invalid option %o", FailingCommand: lastCommand}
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
					return nil, &ParseError{Args: expandedArgs, Index: i - 1, FailingCommand: cmd, Message: "Command %c requires a variable name and a value, separated by a comma."}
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
