package classic

import (
	"sync"
	"time"
)

// KeyRepeatGap is how long a key must go quiet before a toggle it drives flips
// back: longer than common key-repeat delays (X11 defaults to 660 ms), so a held
// key's repeats, which arrive without a repeat flag unless the terminal reports
// key event types, keep its first effect.
const KeyRepeatGap = 700 * time.Millisecond

// KeyRepeatGuard tells a held key's repeats from fresh presses by the gap since
// that key's previous event, per key ID.
type KeyRepeatGuard struct {
	mu   sync.Mutex
	last map[string]time.Time
}

// Fresh records an event for id and reports whether it came at least
// KeyRepeatGap after id's previous one, i.e. starts a new press rather than
// repeating a held one.
func (g *KeyRepeatGuard) Fresh(id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	if g.last == nil {
		g.last = map[string]time.Time{}
	}
	prev, seen := g.last[id]
	g.last[id] = now
	return !seen || now.Sub(prev) >= KeyRepeatGap
}
