package theme

import (
	"strconv"
	"testing"
)

func TestCache(t *testing.T) {
	c := Cache[string, int]{Limit: 20}
	made := 0
	get := func(key string) int {
		return c.Get(key, func() int { made++; return made })
	}

	if a, b := get("a"), get("a"); a != 1 || b != 1 {
		t.Errorf("the same key twice gave %d and %d, want 1 both times", a, b)
	}
	if got := get("b"); got != 2 {
		t.Errorf("another key gave %d, want a value of its own", got)
	}
	StylesChanged()
	if got := get("a"); got != 3 {
		t.Errorf("after the styles changed the key gave %d, want a new value", got)
	}

	// A value from the time before the change isn't kept.
	c.Get("c", func() int { StylesChanged(); return -1 })
	if got := get("c"); got != 4 {
		t.Errorf("a value made during a change was kept: got %d", got)
	}

	for i := range c.Limit + 10 {
		get(strconv.Itoa(i))
	}
	if n := len(c.entries); n > c.Limit {
		t.Errorf("the cache holds %d entries, more than its limit", n)
	}
}
