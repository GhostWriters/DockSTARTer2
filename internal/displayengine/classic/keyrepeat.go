package classic

import (
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// KeyRepeatGap is how long a key must go quiet before a toggle it drives flips
// back when its release can't be seen: longer than common key-repeat delays (X11
// defaults to 660 ms), so a held key's repeats keep its first effect.
const KeyRepeatGap = 700 * time.Millisecond

// KeyTracker follows which keys are down in one session, from the press and
// release events a terminal that reports key event types sends.
type KeyTracker struct {
	// EventTypes reports whether the terminal reports key event types (presses
	// flag repeats, and releases arrive).
	EventTypes bool
	down       map[rune]bool
	// heldPress reports whether the latest press came while its key was already
	// down, i.e. is a repeat however it was flagged.
	heldPress bool
}

// SetEventTypes records whether the terminal reports key event types. Keys seen
// down before then had no releases to follow, so none count as down.
func (k *KeyTracker) SetEventTypes(on bool) {
	k.EventTypes = on
	k.down = nil
}

// Observe records a key press or release.
func (k *KeyTracker) Observe(msg tea.Msg) {
	if k.down == nil {
		k.down = map[rune]bool{}
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		k.heldPress = k.down[msg.Code]
		k.down[msg.Code] = true
	case tea.KeyReleaseMsg:
		k.down[msg.Code] = false
	}
}

// activeKeys is the updating session's KeyTracker, set for the length of its
// update (SetKeyTracker) under the render scope lock that keeps sessions from
// interleaving; nil outside one.
var activeKeys *KeyTracker

// SetKeyTracker makes k the updating session's key tracker and returns a
// function restoring the previous one.
func SetKeyTracker(k *KeyTracker) (restore func()) {
	prev := activeKeys
	activeKeys = k
	return func() { activeKeys = prev }
}

// KeyRepeatGuard tells a held key's repeats from fresh presses, per key ID: by
// which keys are down when the terminal reports key event types, otherwise by a
// gap longer than the key-repeat delay.
type KeyRepeatGuard struct {
	mu   sync.Mutex
	last map[string]time.Time
}

// FreshPress reports whether msg, a key event for id, starts a new press rather
// than repeating a held one. With key event types, a press the terminal flags as
// a repeat is held however long the gap (a long key-repeat delay), its press
// seen or not; an unflagged press while its key is still down is held too,
// unless a long quiet gap says its release was missed.
func (g *KeyRepeatGuard) FreshPress(id string, msg tea.KeyMsg) bool {
	kp, _ := msg.(tea.KeyPressMsg)
	quiet := g.Fresh(id)
	if k := activeKeys; k != nil && k.EventTypes {
		switch {
		case kp.IsRepeat:
			return false
		case k.heldPress:
			return quiet
		}
		return true
	}
	return quiet && !kp.IsRepeat
}

// Fresh records an event for id and reports whether it came at least
// KeyRepeatGap after id's previous one.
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
