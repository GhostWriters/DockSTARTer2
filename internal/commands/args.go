package commands

import (
	"fmt"
	"strconv"
	"strings"
)

// argSpec is how a command reads the words after it on the command line.
type argSpec struct {
	// Min required words, then optional ones up to Max; Max -1: up to the next flag.
	Min, Max int
	// Missing says what each required word is, for its error ("an app name"); the
	// last repeats.
	Missing []string
	// Equals: --flag=value is accepted, the value its first word.
	Equals bool
	// EqualsPair: --flag=name,value is read as the word name=value.
	EqualsPair bool
	// NoFilters: filter words (compose.IsFilterWord) are an error.
	NoFilters bool
	// Check runs after the words are read, for errors in what they say.
	Check func(p *argParser) error
	// Parse reads the words itself, for commands with sub-commands of their own.
	Parse func(p *argParser) error
}

// argParser reads one command's words from the expanded command line.
type argParser struct {
	args  []string // the expanded command line
	i     int      // the next word
	cmd   string   // the command, without any =value
	group *CommandGroup
}

// word reports whether there's a word next, not a flag or the end.
func (p *argParser) word() bool {
	return p.i < len(p.args) && !isFlag(p.args[p.i])
}

// take adds the next word to the group's arguments.
func (p *argParser) take() {
	p.group.Args = append(p.group.Args, p.args[p.i])
	p.i++
}

// takeUpTo takes up to n more words, or every word up to the next flag for n < 0.
func (p *argParser) takeUpTo(n int) {
	for k := 0; (n < 0 || k < n) && p.word(); k++ {
		p.take()
	}
}

// fail returns a ParseError at index, its usage that of the command.
func (p *argParser) fail(index int, msg string) error {
	return &ParseError{Args: p.args, Index: index, FailingCommand: p.cmd, Message: msg}
}

// read reads the command's words as spec says. hasEquals is true when the
// command came as --flag=value, the value already its first word.
func (spec argSpec) read(p *argParser, hasEquals bool) error {
	if spec.Parse != nil {
		return spec.Parse(p)
	}
	have := 0
	if hasEquals {
		have = 1
	}
	for k := have; k < spec.Min; k++ {
		if !p.word() {
			what := spec.Missing[min(k, len(spec.Missing)-1)]
			return p.fail(p.i-1, fmt.Sprintf("Command %s requires %s.", p.cmd, what))
		}
		p.take()
	}
	if spec.Max < 0 {
		p.takeUpTo(-1)
	} else {
		p.takeUpTo(spec.Max - max(have, spec.Min))
	}
	if spec.Check != nil {
		return spec.Check(p)
	}
	return nil
}

// parseHelp takes the flag -h is about, if one follows.
func parseHelp(p *argParser) error {
	if p.i < len(p.args) && isFlag(p.args[p.i]) {
		p.take()
	}
	return nil
}

// parseRest takes every word left, flags included: --server-daemon's own arguments.
func parseRest(p *argParser) error {
	p.group.Args = append(p.group.Args, p.args[p.i:]...)
	p.i = len(p.args)
	return nil
}

// composeSubs are -c's sub-commands.
var composeSubs = map[string]bool{
	"pull": true, "up": true, "down": true, "stop": true, "start": true, "restart": true, "update": true,
	"create": true, "kill": true, "pause": true, "unpause": true, "rm": true, "run": true, "status": true,
	"generate": true, "merge": true,
}

// parseCompose takes -c's optional sub-command, then for all but generate and merge
// its words up to the next flag.
func parseCompose(p *argParser) error {
	if !p.word() {
		return nil
	}
	sub := p.args[p.i]
	if !composeSubs[sub] {
		return p.fail(p.i, "Invalid compose option %o")
	}
	p.take()
	if sub != "generate" && sub != "merge" {
		p.takeUpTo(-1)
	}
	return nil
}

// menuPages are the pages -M opens, each also as start-<page>.
var menuPages = map[string]bool{
	"main": true, "config": true, "options": true, "server": true,
	"options-display": true, "display": true,
	"options-theme": true, "theme": true, "appearance": true,
	"config-app-select": true, "app-select": true, "select": true,
}

// IsMenuPage reports whether page, or start-<page>, is a page -M opens.
func IsMenuPage(page string) bool {
	return menuPages[strings.TrimPrefix(page, "start-")]
}

// parseMenu takes -M's optional page.
func parseMenu(p *argParser) error {
	if !p.word() {
		return nil
	}
	sub := p.args[p.i]
	if !IsMenuPage(sub) {
		return p.fail(p.i, "Invalid option %o")
	}
	p.take()
	return nil
}

// serverSubs are --server's sub-commands.
var serverSubs = map[string]bool{
	"status": true, "start": true, "start-ssh": true, "start-web": true,
	"stop": true, "restart": true,
	"disconnect": true, "install": true, "uninstall": true,
	"enable": true, "disable": true,
}

// parseServer takes --server's optional sub-command, then its port numbers: up to
// three for restart (port, new ssh port, new web port), up to two for the rest, ""
// keeping a port as it is; disconnect then takes an optional target.
func parseServer(p *argParser) error {
	if !p.word() {
		return nil
	}
	sub := p.args[p.i]
	if !serverSubs[sub] {
		return p.fail(p.i, "Invalid option %o")
	}
	p.take()
	ports := 2
	if sub == "restart" {
		ports = 3
	}
	for range ports {
		if !p.word() {
			break
		}
		if a := p.args[p.i]; a != "" {
			if _, err := strconv.Atoi(a); err != nil {
				break
			}
		}
		p.take()
	}
	if sub == "disconnect" && p.word() {
		p.take()
	}
	return nil
}

// checkTintScope checks --tint's type and element words (those after its ref).
func checkTintScope(p *argParser) error {
	if len(p.group.Args) > 1 {
		rest := p.group.Args[1:]
		return checkCLIConnTypeScope(p.args, p.cmd, p.i-len(rest), rest)
	}
	return nil
}

// checkTypeElementScope checks a command's type and element words.
func checkTypeElementScope(p *argParser) error {
	if len(p.group.Args) > 0 {
		return checkCLIConnTypeScope(p.args, p.cmd, p.i-len(p.group.Args), p.group.Args)
	}
	return nil
}
