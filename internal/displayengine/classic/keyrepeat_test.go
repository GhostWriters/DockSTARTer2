package classic

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestKeyRepeatGuard(t *testing.T) {
	var g KeyRepeatGuard
	if !g.Fresh("delete") {
		t.Fatal("first event = repeat; want fresh")
	}
	if g.Fresh("delete") {
		t.Error("event right after = fresh; want a repeat")
	}
	if !g.Fresh("other") {
		t.Error("another key's first event = repeat; want fresh")
	}
	// A quiet gap makes the next event fresh again.
	g.last["delete"] = time.Now().Add(-KeyRepeatGap)
	if !g.Fresh("delete") {
		t.Error("event after the gap = repeat; want fresh")
	}
}

func TestKeyRepeatGuardFollowsKeysDown(t *testing.T) {
	keys := &KeyTracker{EventTypes: true}
	defer SetKeyTracker(keys)()
	var g KeyRepeatGuard
	press := tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	release := tea.KeyReleaseMsg{Code: 'd'}
	pressed := func() bool { keys.Observe(press); return g.FreshPress("x", press) }

	if !pressed() {
		t.Fatal("first press = repeat; want fresh")
	}
	// Held: a later press with no release between is a repeat, flagged or not.
	if pressed() {
		t.Error("unflagged press while the key is down = fresh; want a repeat")
	}
	// Released and pressed again at once: a quick tap is fresh.
	keys.Observe(release)
	if !pressed() {
		t.Error("press right after a release = repeat; want fresh")
	}
	// A missed release: a long quiet gap still makes the next press fresh.
	g.last["x"] = time.Now().Add(-KeyRepeatGap)
	if !pressed() {
		t.Error("press after a long gap with no release = repeat; want fresh")
	}
}

func TestKeyRepeatGuardWithoutEventTypes(t *testing.T) {
	defer SetKeyTracker(&KeyTracker{})()
	var g KeyRepeatGuard
	press := tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	if !g.FreshPress("x", press) || g.FreshPress("x", press) {
		t.Error("want the first press fresh and a quick second one a repeat")
	}
}
