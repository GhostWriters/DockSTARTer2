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
	// Released and pressed again at once: a quick tap is fresh. Only the keys down
	// can say so, the gap being short; an unflagged press while down agrees with
	// the gap at any age, by design (a long gap means a missed release).
	keys.Observe(release)
	if !pressed() {
		t.Error("press right after a release = repeat; want fresh")
	}
	// A missed release: a long quiet gap still makes the next press fresh.
	g.last["x"] = time.Now().Add(-KeyRepeatGap)
	if !pressed() {
		t.Error("press after a long gap with no release = repeat; want fresh")
	}
	// A flagged repeat is held however long the gap (a long key-repeat delay), and
	// with its press unseen (the key held before the terminal's focus came back).
	repeat := tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl, IsRepeat: true}
	for _, released := range []bool{false, true} {
		if released {
			keys.Observe(release)
		}
		g.last["x"] = time.Now().Add(-2 * KeyRepeatGap)
		keys.Observe(repeat)
		if g.FreshPress("x", repeat) {
			t.Errorf("released=%v: flagged repeat after a long gap = fresh; want a repeat", released)
		}
	}
}

func TestKeyTrackerForgetsKeysDownBeforeEventTypes(t *testing.T) {
	keys := &KeyTracker{}
	defer SetKeyTracker(keys)()
	var g KeyRepeatGuard
	press := tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	keys.Observe(press) // before the terminal reports event types: no release follows
	keys.SetEventTypes(true)
	g.Fresh("x") // the first press, just now: the next one is quick
	keys.Observe(press)
	if !g.FreshPress("x", press) {
		t.Error("quick press after event types came on = repeat; want fresh")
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
