package cmd

import (
	"testing"

	"DockSTARTer2/internal/commands"
)

// TestEveryCommandHasHandler checks that each flag outside the Flags section runs a
// handler, the cmd package's included.
func TestEveryCommandHasHandler(t *testing.T) {
	for _, flag := range commands.CommandFlags() {
		if commands.Handler(flag) == nil {
			t.Errorf("%s: no handler", flag)
		}
	}
}
