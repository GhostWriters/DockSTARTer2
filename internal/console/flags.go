package console

// The flags DS2 was started with, set by cmd/executor.go. Each TUI session
// starts its own SessionFlags from them; code that runs in a session reads
// those through its context (ForceFor and the like). GlobalGUI is the -g of
// the command running now.
var (
	GlobalYes     bool
	GlobalForce   bool
	GlobalGUI     bool
	GlobalVerbose int // verbosity level, as the -v flags set it (commands.ApplyVerbose)
	GlobalDebug   bool
)

// CurrentFlags holds the modifier flags (like -f, --force) encountered on the command line,
// mirroring Bash's CURRENT_FLAGS_ARRAY.
var CurrentFlags []string

// RestArgs holds the remaining command line arguments and commands that haven't been processed yet,
// mirroring Bash's REST_OF_ARGS_ARRAY.
var RestArgs []string

// GUI returns true if the --gui flag is set.
func GUI() bool {
	return GlobalGUI
}
