// Package update finds and installs new versions of the program and of the app
// templates.
package update

import "sync"

// Check is what the last check for an update found.
type Check struct {
	Available bool
	Version   string // the newest version
	Failed    bool   // the check couldn't be made, e.g. without a network
}

var (
	stateMu        sync.Mutex
	appCheck       Check
	templatesCheck Check
	pendingRestart string
)

// PendingReExec is the command line main replaces this process with once
// everything has shut down.
var PendingReExec []string

// App returns the last check for a new version of the program.
func App() Check {
	stateMu.Lock()
	defer stateMu.Unlock()
	return appCheck
}

// Templates returns the last check for a new version of the templates.
func Templates() Check {
	stateMu.Lock()
	defer stateMu.Unlock()
	return templatesCheck
}

func setApp(c Check) {
	stateMu.Lock()
	defer stateMu.Unlock()
	appCheck = c
}

func setTemplates(c Check) {
	stateMu.Lock()
	defer stateMu.Unlock()
	templatesCheck = c
}

// PendingRestart returns the version another process installed and this one has
// yet to restart into, "" when there's none.
func PendingRestart() string {
	stateMu.Lock()
	defer stateMu.Unlock()
	return pendingRestart
}

// SetPendingRestart sets what PendingRestart returns.
func SetPendingRestart(version string) {
	stateMu.Lock()
	defer stateMu.Unlock()
	pendingRestart = version
}
