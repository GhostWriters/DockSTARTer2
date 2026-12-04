package commands

import (
	"strings"
	"testing"
)

// TestEveryCommandHasHelp checks that each command in commandTable has help lines,
// and -h of each of its flags finds them.
func TestEveryCommandHasHelp(t *testing.T) {
	for _, e := range commandTable {
		for _, c := range e.Commands {
			if len(e.Lines) == 0 {
				t.Errorf("%v: no help lines", c.Flags)
			}
			for _, f := range c.Flags {
				if strings.Contains(GetUsage(f, true), "Unknown option") {
					t.Errorf("-h %s: unknown option", f)
				}
			}
		}
	}
}

// TestConsoleSafeCommandsHaveHandlers checks that each console-safe command runs a
// handler registered in this package, which the console panel uses without cmd's.
func TestConsoleSafeCommandsHaveHandlers(t *testing.T) {
	for _, f := range CommandFlags() {
		if IsConsoleSafe(f) && Handler(f) == nil {
			t.Errorf("%s: console-safe with no handler", f)
		}
	}
}

// TestArgSpecsAreWhole checks each command's Args: a required word has its Missing
// text, Max is -1 or at least Min, EqualsPair comes with Equals, and Parse stands
// alone.
func TestArgSpecsAreWhole(t *testing.T) {
	for _, e := range commandTable {
		for _, c := range e.Commands {
			a := c.Args
			switch {
			case a.Min > 0 && len(a.Missing) == 0:
				t.Errorf("%v: Min %d with no Missing text", c.Flags, a.Min)
			case a.Max >= 0 && a.Max < a.Min:
				t.Errorf("%v: Max %d below Min %d", c.Flags, a.Max, a.Min)
			case a.EqualsPair && !a.Equals:
				t.Errorf("%v: EqualsPair without Equals", c.Flags)
			case a.Parse != nil && (a.Min != 0 || a.Max != 0 || a.Equals || a.Check != nil):
				t.Errorf("%v: Parse with other fields, which it ignores", c.Flags)
			}
		}
	}
}
