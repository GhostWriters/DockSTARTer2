package classic

import (
	"sync"
	"testing"
)

// TestMenuCursorsConcurrent builds menus, which read the saved cursors,
// while others move their cursors, as screens built in commands do beside
// Update. An unlocked map dies here with Go's concurrent map error.
func TestMenuCursorsConcurrent(t *testing.T) {
	items := []MenuItem{{Tag: "One"}, {Tag: "Two"}, {Tag: "Three"}}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 500 {
				NewMenuModel("cursor-race", "", "", items)
			}
		}()
		go func() {
			defer wg.Done()
			m := NewMenuModel("cursor-race", "", "", items)
			for i := range 500 {
				m.Select((g + i) % len(items))
			}
		}()
	}
	wg.Wait()
	if idx, ok := savedMenuCursor("cursor-race"); !ok || idx < 0 || idx >= len(items) {
		t.Errorf("saved cursor %d, %v; want one of the items", idx, ok)
	}
}

// TestMenuCursorRekey checks SetMenuName moves a cursor saved under the
// menu's ID to its name, and otherwise restores one saved under the name.
func TestMenuCursorRekey(t *testing.T) {
	items := []MenuItem{{Tag: "One"}, {Tag: "Two"}, {Tag: "Three"}}

	m := NewMenuModel("rekey-id", "", "", items)
	m.Select(2)
	m.SetMenuName("rekey-name")
	if _, ok := savedMenuCursor("rekey-id"); ok {
		t.Error("the cursor stayed under the ID")
	}
	if idx, ok := savedMenuCursor("rekey-name"); !ok || idx != 2 {
		t.Errorf("cursor under the name %d, %v; want 2", idx, ok)
	}

	again := NewMenuModel("rekey-other-id", "", "", items)
	again.SetMenuName("rekey-name")
	if again.cursor != 2 {
		t.Errorf("cursor %d after naming; want 2, restored from the name", again.cursor)
	}
}
