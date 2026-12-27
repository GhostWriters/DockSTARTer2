package theme

import (
	"cmp"
	"sync"
	"sync/atomic"

	semstyle "github.com/GhostWriters/semstyle/lg"
)

// generation counts the changes of themes, tints and what else styles depend on.
var generation atomic.Uint64

// Generation returns a number that's another one after each StylesChanged, for telling
// whether something made with the theme's styles still holds.
func Generation() uint64 { return generation.Load() }

// StylesChanged is for calling after a theme, a tint or a setting that styles depend on
// has changed. Every Cache starts over then.
func StylesChanged() { generation.Add(1) }

// Scope is the theme and tint that's being rendered with, which are another session's
// from one frame to the next, and whether the tint's colors are to be filled in later.
type Scope struct {
	Prefix, Tint string
	Deferred     bool
}

// ActiveScope returns the Scope of the rendering going on.
func ActiveScope() Scope {
	return Scope{Prefix: semstyle.ActiveThemePrefix(), Tint: semstyle.ActiveTintKey(), Deferred: semstyle.DeferTints()}
}

// defaultLimit is the Limit of a Cache that has none set.
const defaultLimit = 10000

// Cache keeps what's made with the theme's styles, until StylesChanged is called. Its
// keys need the Scope in them. The zero value is an empty Cache.
type Cache[K comparable, V any] struct {
	Limit int // how many entries it holds before it starts over

	mu         sync.RWMutex
	generation uint64
	entries    map[K]V
}

// Get returns the value for key, from make unless it's known.
func (c *Cache[K, V]) Get(key K, make func() V) V {
	now := Generation()
	c.mu.RLock()
	value, ok := c.entries[key]
	ok = ok && c.generation == now
	c.mu.RUnlock()
	if ok {
		return value
	}
	value = make()

	c.mu.Lock()
	defer c.mu.Unlock()
	// A value made while the styles changed may have some of the old ones in it.
	if now != Generation() {
		return value
	}
	if c.entries == nil || c.generation != now || len(c.entries) >= cmp.Or(c.Limit, defaultLimit) {
		c.entries = map[K]V{}
		c.generation = now
	}
	c.entries[key] = value
	return value
}
