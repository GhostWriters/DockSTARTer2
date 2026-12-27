package console

import (
	"sync"
	"sync/atomic"

	"github.com/GhostWriters/semstyle"
)

var tuiEnabled, tuiDying atomic.Bool

// IsTUIEnabled reports whether the menus are running.
func IsTUIEnabled() bool {
	return tuiEnabled.Load()
}

// SetTUIEnabled records whether the menus are running. While they are, colors that a
// tint can change are rendered as placeholders for it, by any goroutine, which each
// frame fills in (see ActivateSessionRenderContext).
func SetTUIEnabled(enabled bool) {
	switch {
	case tuiEnabled.Swap(enabled) == enabled:
	case enabled:
		deferTints(1)
	default:
		deferTints(-1)
	}
}

var (
	tintDeferralsMu sync.Mutex
	tintDeferrals   int
)

// deferTints adds n, 1 or -1, to the number of those who need tints deferred (see
// semstyle.SetDeferTints). They are while there's any.
func deferTints(n int) {
	tintDeferralsMu.Lock()
	defer tintDeferralsMu.Unlock()
	tintDeferrals += n
	semstyle.SetDeferTints(tintDeferrals > 0)
}

// IsTUIDying returns true if the TUI has entered its emergency shutdown phase.
// This is used by the renderer goroutine to freeze output and prevent remnants.
func IsTUIDying() bool {
	return tuiDying.Load()
}

// SetTUIDying sets the atomic dying flag to freeze the TUI renderer.
func SetTUIDying(dying bool) {
	tuiDying.Store(dying)
}
