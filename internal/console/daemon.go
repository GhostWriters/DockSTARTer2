package console

// IsDaemon is true in the server's process (--server-daemon). DaemonArgs are the
// arguments it was started with: it restarts with the same ones, as its ports may be
// told nowhere else.
var (
	IsDaemon   bool
	DaemonArgs []string
)

// What a restart or a crash ends first, nil while it doesn't run: DaemonShutdown the
// server, TUIShutdown the menus with every session in them, and TUIEmergencyShutdown
// the menus after a panic, when they can't be waited for.
var (
	DaemonShutdown       func()
	TUIShutdown          func()
	TUIEmergencyShutdown func()
)
