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
