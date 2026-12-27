package classic

import tea "charm.land/bubbletea/v2"

// Sizer reports how many rows a Content would occupy at a given width,
// without actually resizing it. calculateSectionLayout's Pass 1 uses this to
// measure every fixed-height section before distributing remaining height to
// expandable ones.
type Sizer interface {
	SectionHeight(width int) int
	// SectionNaturalWidth returns how wide this Content would naturally like
	// to be, given at most maxWidth -- used by calculateSectionLayout to
	// shrink a non-maximized MenuModel to intrinsic content width. Most
	// kinds just return maxWidth; the plain-list kind measures from its
	// items' Tag/Desc text.
	SectionNaturalWidth(maxWidth int) int
}

// Content is a part of a dialog's content area that has a size, a look, and maybe the
// focus: a section on its own (MenuModel), or several of them (ContentRow, ContentColumn,
// ContentWrapper).
type Content interface {
	Sizer
	SetSize(width, height int)
	ViewString() string
	GetHitRegions(offsetX, offsetY int) []HitRegion
	Update(msg tea.Msg) (tea.Model, tea.Cmd)
	SetSubFocused(focused bool) tea.Cmd
	SetIsDialog(isDialog bool)
	SetLockedByOthers(locked bool)
	SetCommandLocked(locked bool)
	IsVariableHeight() bool
	Height() int
	ID() string
	// MatchesID reports whether the given hit-region/message ID belongs to
	// this Content (or, for a ContentRow, to any of its children). Used by
	// updateSections to find which section a LayerHitMsg/LayerWheelMsg
	// targets -- a *MenuModel checks strings.Contains(msgID, m.ID()); a
	// ContentRow delegates to each child so a hit inside any single child's
	// rendered region is still recognized as belonging to the row.
	MatchesID(msgID string) bool
	// WantsHorizontalKeys reports whether this Content consumes Left/Right
	// key presses itself (e.g. a sinput text field moving its cursor) rather
	// than letting updateSections' outer Left/Right-jumps-to-buttons
	// shortcut claim them. A *MenuModel reports true when it has a
	// contentRenderer (the sinput kind); a ContentRow delegates to whichever
	// child currently holds row-internal focus.
	WantsHorizontalKeys() bool
	// WantsAllMessages reports whether this Content must see every message
	// type reaching updateSections, not just the ones its switch explicitly
	// handles (Tab/Shift-Tab, LayerHitMsg, wheel/drag/motion/release,
	// ToggleFocusedMsg, sinput clipboard messages). A *MenuModel reports true
	// only when it wraps a variable-height contentRenderer section whose
	// inner widget needs raw message types beyond those (e.g. a streaming
	// viewport forwarding PgUp/PgDn). A ContentRow reports true if any child does.
	WantsAllMessages() bool
	// Focusable reports whether this Content can receive Tab-cycled focus.
	// A *MenuModel reports false only for the plain-text kind (a read-only
	// display line Tab/Shift-Tab must skip); every other kind reports true.
	// A ContentRow reports true if any child is focusable.
	Focusable() bool
	// AbsorbMessage takes the messages with which a pressed button's or item's action
	// starts. Every section gets every message, whichever has the focus. nil if msg isn't
	// its own.
	AbsorbMessage(msg tea.Msg) tea.Cmd
	// IsProcessing reports whether this section has an in-flight item/button
	// action (spinner visible). updateSections uses this to detect when a
	// section just started processing an item click, so the outer dialog's
	// own Select-role button can spin too. A ContentRow reports true if any
	// child is processing.
	IsProcessing() bool
}

var _ Content = (*MenuModel)(nil)

// forEverySection reports whether msg is for the scrollbar or the title bar it comes
// from, whichever section that's in: the ones that hold others pass it on to all of
// them, instead of the one that has the focus.
func forEverySection(msg tea.Msg) bool {
	switch msg.(type) {
	case ScrollDoneMsg, WidgetClearPressMsg:
		return true
	}
	return false
}

// updateAll passes msg on to each of items.
func updateAll(items []Content, msg tea.Msg) tea.Cmd {
	cmds := make([]tea.Cmd, len(items))
	for i := range items {
		var updated tea.Model
		updated, cmds[i] = items[i].Update(msg)
		if c, ok := updated.(Content); ok {
			items[i] = c
		}
	}
	return tea.Batch(cmds...)
}

// ContentWrapper is a Content that decorates another one (e.g. adding a
// frame around it). Lookups that need the underlying section, such as
// finding the focused section's menu, unwrap through it.
type ContentWrapper interface {
	Unwrap() Content
}

// SubFocusable is implemented by a Content that itself contains multiple Tab
// stops (e.g. ContentRow, ContentColumn, or a composite wrapping one of
// them) -- Tab/Shift-Tab cycling (menu_sections.go) checks for this instead
// of a concrete type so any such container is recursed into uniformly,
// regardless of how deeply it's nested or what wraps it.
type SubFocusable interface {
	NumTabStops() int
	SubFocusIndex() int
	SetSubFocusIndex(i int)
	NextFocusableSub(from int) (int, bool)
	PrevFocusableSub(from int) (int, bool)
	Items() []Content
}

// GroupJumper is a SubFocusable whose Tab stops form groups (e.g. a
// column's sections, or a TabbedPanes' panes) that Ctrl+Up/Down jump
// between.
type GroupJumper interface {
	// GroupStop returns the first Tab stop of the group after (dir > 0) or
	// before (dir < 0) the one holding stop from; from may be -1 or
	// NumTabStops() to enter from before the first or after the last.
	GroupStop(from, dir int) (int, bool)
}

var (
	_ SubFocusable = (*ContentRow)(nil)
	_ SubFocusable = (*ContentColumn)(nil)
)

// resolveSubFocusHit makes the item that a click or the wheel hit the one with the focus
// in its container, and has setSubFocused redraw it so. nil for another message, or when
// it hit none of items.
func resolveSubFocusHit(items []Content, subFocus *int, msg tea.Msg, setSubFocused func(bool) tea.Cmd) tea.Cmd {
	var id string
	switch m := msg.(type) {
	case LayerHitMsg:
		id = m.ID
	case LayerWheelMsg:
		id = m.ID
	default:
		return nil
	}
	for i, item := range items {
		if item.MatchesID(id) {
			*subFocus = i
			return setSubFocused(true)
		}
	}
	return nil
}
