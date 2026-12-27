package classic

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// ClearProcessingState resets any in-flight spinner indicators.
// Called when the menu is restored as the active screen after navigation.
func (m *MenuModel) ClearProcessingState() {
	m.processingItemIdx, m.processingColumn = -1, ColName
	if m.loadingText == "" {
		m.titleSpinner.Stop()
	}
	m.btnRow.Clear()
	// Recurse into content sections -- a plain *MenuModel container has no
	// other place to propagate this. A section's own spinner/processing
	// state would otherwise stay stuck after the outer dialog is
	// reactivated (e.g. returning from a confirm dialog), permanently
	// blocking that section's input.
	for _, sec := range m.contentSections {
		if cp, ok := sec.(interface{ ClearProcessingState() }); ok {
			cp.ClearProcessingState()
		}
	}
	m.InvalidateCache()
}

// SetProcessingBtnDeferred marks the given button as spinning and defers the action
// by a short fixed delay so the button's active state renders before the action runs.
// Use this instead of tea.Batch(SetProcessingBtn, action) for any action that
// is synchronous/blocking (e.g. opens a confirm dialog on the same goroutine).
// zoneID must match the ButtonDef.ZoneID exactly (no aliasing) so the spinner
// state matches the ZoneID checked when rendering (see getButtonSpecs).
func (m *MenuModel) SetProcessingBtnDeferred(zoneID string, action tea.Cmd) tea.Cmd {
	cmd := m.btnRow.SetProcessing(zoneID, action)
	m.InvalidateCache()
	return cmd
}

// AbsorbMessage takes the messages with which this menu's pressed button's or item's
// action starts, and returns nil for others. A screen with several menus calls it for each
// of them at the top of its Update: such a message comes a moment after the click, when
// the focus may be elsewhere.
func (m *MenuModel) AbsorbMessage(msg tea.Msg) tea.Cmd {
	if cmd, ok := m.btnRow.Update(msg); ok {
		return cmd
	}
	if cmd, ok := m.takeDeferred(msg); ok {
		m.InvalidateCache()
		if cmd == nil {
			// Still taken: a row toggled without a command must not reach
			// another menu as an ordinary message.
			return func() tea.Msg { return nil }
		}
		return cmd
	}
	return nil
}

// SetLoadingText sets a centered spinner+message in the list area instead of list items.
// Set to "" to stop.
func (m *MenuModel) SetLoadingText(text string) tea.Cmd {
	m.loadingText = text
	if text != "" {
		m.titleSpinner.Start()
	} else {
		m.titleSpinner.Stop()
	}
	m.InvalidateCache()
	return nil
}

// AdvanceSpinners advances the button spinner, the list-item/loading
// spinner, and those of every menu in its content sections, by one frame
// each if their intervals have elapsed. Returns true if anything changed.
// Called by the global tick.
func (m *MenuModel) AdvanceSpinners(now time.Time) bool {
	changed := m.btnRow.AdvanceSpinner(now)
	if m.titleSpinner.AdvanceSpinner(now) {
		changed = true
	}
	for _, sec := range m.contentSections {
		if AdvanceContentSpinners(sec, now) {
			changed = true
		}
	}
	if changed {
		m.InvalidateCache()
	}
	return changed
}

// AdvanceContentSpinners advances c's spinners, looking through wrappers
// and containers for the menus inside. A spinner advances at most once per
// interval, so one reached twice in a tick still moves one frame.
func AdvanceContentSpinners(c Content, now time.Time) bool {
	switch v := c.(type) {
	case interface{ AdvanceSpinners(time.Time) bool }:
		return v.AdvanceSpinners(now)
	case ContentWrapper:
		return AdvanceContentSpinners(v.Unwrap(), now)
	case interface{ Items() []Content }:
		changed := false
		for _, item := range v.Items() {
			if AdvanceContentSpinners(item, now) {
				changed = true
			}
		}
		return changed
	}
	return false
}
