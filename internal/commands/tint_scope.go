package commands

import (
	"fmt"
	"slices"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
)

// scopeNames returns the names in one argument, such as "local,ssh". Each can have a
// ":" after it.
func scopeNames(arg string) []string {
	names := strings.Split(arg, ",")
	for i, name := range names {
		names[i] = strings.TrimSuffix(strings.TrimSpace(name), ":")
	}
	return names
}

// parseConnTypes returns the connection types an argument names: "all", or some of
// them, as in "local,ssh".
func parseConnTypes(arg string) ([]string, error) {
	named := scopeNames(arg)
	for _, name := range named {
		if name != "all" && !slices.Contains(config.ConnTypes, name) {
			return nil, fmt.Errorf("unknown connection type '%s': it must be local, ssh, web, all, or some of them separated by commas", name)
		}
	}
	return inOrder(config.ConnTypes, named), nil
}

// inOrder returns those of all that are named, "all" being each of them.
func inOrder(all, named []string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(name string) bool {
		return !slices.Contains(named, name) && !slices.Contains(named, "all")
	})
}

// tintElements are the elements that have colors of their own (see config.AnsiColors).
var tintElements = []string{"menu", "programbox", "cli"}

// tintScope is what a command about colors changes: those of some elements, for some
// connection types.
type tintScope struct {
	connTypes, elements []string
}

// parseTintScope returns the scope of a command's arguments, each a list of
// connection types or of elements, in any order. Without the first it's for all
// connection types, and without the second for the elements in unnamed. bad is the
// index of the argument that an error is about.
func parseTintScope(args, unnamed []string) (scope tintScope, bad int, err error) {
	var connTypes, elements []string
	remote := -1 // the argument with a connection type that has no command line
	for i, arg := range args {
		if arg == "" {
			continue
		}
		for _, name := range scopeNames(arg) {
			switch {
			case slices.Contains(tintElements, name):
				elements = append(elements, name)
			case name == "all" || slices.Contains(config.ConnTypes, name):
				connTypes = append(connTypes, name)
				if name != "all" && name != "local" {
					remote = i
				}
			default:
				return scope, i, fmt.Errorf("unknown connection type or element '%s': it must be local, ssh, web, all, menu, programbox, cli, or some of them separated by commas", name)
			}
		}
	}
	if slices.Contains(elements, "cli") && remote >= 0 && !slices.Contains(connTypes, "all") {
		return scope, remote, fmt.Errorf("'cli' is for commands run from a shell, which only the local connection type has")
	}
	scope = tintScope{config.ConnTypes, unnamed}
	if len(connTypes) > 0 {
		scope.connTypes = inOrder(config.ConnTypes, connTypes)
	}
	if len(elements) > 0 {
		scope.elements = inOrder(tintElements, elements)
	}
	return scope, -1, nil
}

// checkTintScope checks the arguments after the first skip ones, those of a tintScope.
func checkTintScope(skip int) func(*argParser) error {
	return func(p *argParser) error {
		args := p.group.Args[min(skip, len(p.group.Args)):]
		if _, bad, err := parseTintScope(args, tintElements); err != nil {
			return p.fail(p.i-len(args)+bad, console.Literal(err.Error())+".")
		}
		return nil
	}
}

// elementsOf returns the scope's elements that a connection type has: only the local
// one has a command line.
func (s tintScope) elementsOf(connType string) []string {
	if connType == "local" {
		return s.elements
	}
	return slices.DeleteFunc(slices.Clone(s.elements), func(element string) bool { return element == "cli" })
}

// String lists the scope: "Local (menu, cli), SSH Server (menu)".
func (s tintScope) String() string {
	var parts []string
	for _, ct := range s.connTypes {
		if elements := s.elementsOf(ct); len(elements) > 0 {
			parts = append(parts, config.ConnTypeLabel(ct)+" ("+strings.Join(elements, ", ")+")")
		}
	}
	return strings.Join(parts, ", ")
}

// update changes the colors of everything in the scope in the config file.
func (s tintScope) update(change func(*config.AnsiElementColors)) error {
	_, err := config.UpdateAppConfig(func(conf *config.AppConfig) {
		for _, ct := range s.connTypes {
			for _, element := range s.elementsOf(ct) {
				change(conf.Appearance.Ptr(ct).AnsiColors.ElementPtr(element))
			}
		}
	})
	if err != nil {
		return fmt.Errorf("Failed to save the setting: %w", err)
	}
	return nil
}
