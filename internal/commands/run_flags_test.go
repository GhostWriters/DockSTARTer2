package commands

import (
	"testing"

	"DockSTARTer2/internal/console"
)

// TestRunFlags checks a console command runs with its session's flags plus
// its own, and its own don't stick to the session.
func TestRunFlags(t *testing.T) {
	session := console.NewSessionFlags()
	session.Set(false, true, false, 1)
	state := CmdState{Yes: true, Verbose: 2}
	f := runFlags(session, &state)
	if !f.AssumeYes() || !f.Force() || f.VerboseLevel() != 2 || !state.Force {
		t.Errorf("run flags yes %v force %v verbose %d, state force %v; want the session's and the command's",
			f.AssumeYes(), f.Force(), f.VerboseLevel(), state.Force)
	}
	if session.AssumeYes() || session.VerboseLevel() != 1 {
		t.Error("the command's flags stuck to the session")
	}
}
