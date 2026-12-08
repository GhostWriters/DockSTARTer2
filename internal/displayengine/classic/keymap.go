package classic

import (
	"charm.land/bubbles/v2/key"
)

// KeyMap defines all key bindings for the TUI.
// Groups:
//   - Navigation:   Up, Down (list), Left, Right (buttons)
//   - Focus:        Tab, ShiftTab (screen-level element cycling)
//   - Action:       Enter (select/confirm), Esc (back/exit)
//   - Confirm:      Yes, No
//   - Scroll:       PageUp, PageDown (viewport)
//   - Utility:      Help, ForceQuit
type KeyMap struct {
	// List navigation
	Up   key.Binding
	Down key.Binding

	// Button navigation
	Left  key.Binding
	Right key.Binding

	// Screen-level element cycling (different windows/panels, header widgets, etc.)
	Tab      key.Binding
	ShiftTab key.Binding

	// Internal screen cycling (tab/shift-tab)
	CycleTab      key.Binding
	CycleShiftTab key.Binding

	// Actions
	Enter key.Binding
	Space key.Binding
	Esc   key.Binding

	// Viewport scrolling (programbox)
	PageUp   key.Binding
	PageDown key.Binding
	Home     key.Binding
	End      key.Binding

	// Utility
	Help      key.Binding
	ForceQuit key.Binding

	// Panel
	ToggleLog       key.Binding
	FocusPanelTitle key.Binding

	// Mouse (Mock bindings for help display)
	MouseLeft  key.Binding
	MouseRight key.Binding
	MouseWheel key.Binding

	// Environment Editor specific keys (shortcuts defined in textarea and tabbed_vars_editor)
	EnvRefresh     key.Binding
	EnvAddVar      key.Binding
	EnvDelete      key.Binding
	EnvReorderU    key.Binding
	EnvReorderD    key.Binding
	EnvInsert      key.Binding
	EnvSplitLine   key.Binding
	EnvEditValue   key.Binding
	EnvNextTab     key.Binding
	EnvPrevTab     key.Binding
	EnvCycleLayout key.Binding
	EnvResizeSplit key.Binding
	EnvClosePane   key.Binding

	// Tab strip switching (TabStrip owners)
	TabStripNext key.Binding
	TabStripPrev key.Binding

	// Turn the focused list's own enable checkbox on or off
	ToggleEnabled key.Binding

	// Turn a theme list's Load Defaults on or off
	ToggleLoadDefaults key.Binding

	// Show or hide a screen's advanced settings
	ToggleConnections key.Binding
	ToggleElements    key.Binding
	InnerTabNext      key.Binding
	InnerTabPrev      key.Binding

	// A search's options: whole words or partial, and its variant and
	// base pickers
	ToggleFilter     key.Binding
	SearchWholeWords key.Binding
	SearchVariant    key.Binding
	ResetSection     key.Binding
	EditInput        key.Binding
	StopEditing      key.Binding
	ResetAll         key.Binding
	SearchBase       key.Binding
	SearchHues       key.Binding
	SearchSource     key.Binding

	// Jump to the previous/next group of sections
	SectionPrev key.Binding
	SectionNext key.Binding

	// Appearance Settings preview: show/focus, and back to settings/hide
	PreviewForward key.Binding
	PreviewBack    key.Binding

	// Program-wide context menu (keyboard equiv of right-click)
	ContextMenu key.Binding
}

// ShortHelp returns bindings shown in the compact helpline.
func (k KeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Up, k.Down, k.Enter, k.Esc, k.Help}
}

// FullHelp returns all bindings grouped into columns for better vertical scaling.
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{
			k.Help,
			k.Esc,
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter/left click", "activate button")),
			key.NewBinding(key.WithKeys("space"), key.WithHelp("space/middle click", "toggle item")),
			k.MouseRight,
			k.ContextMenu,
			key.NewBinding(key.WithKeys("up"), key.WithHelp("↑/↓/scroll", "up/down")),
			key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup/pgdn", "page up/down")),
			key.NewBinding(key.WithKeys("home"), key.WithHelp("home/end", "top/bottom")),
		},
		{
			key.NewBinding(key.WithKeys("left"), key.WithHelp("←/→", "previous/next button")),
			key.NewBinding(key.WithKeys("ctrl+left", "alt+left", "ctrl+alt+left"), key.WithHelp("alt+←/→ ,/.", "switch tab/col")),
			key.NewBinding(key.WithKeys("ctrl+n", "alt+n", "ctrl+alt+n"), key.WithHelp("alt+n/p ]/[", "next/previous element")),
			k.CycleTab,
			k.CycleShiftTab,
			k.ToggleLog,
			k.FocusPanelTitle,
			k.ForceQuit,
		},
	}
}

// Keys is the default key map used throughout the TUI.
var Keys = KeyMap{
	Up: key.NewBinding(
		key.WithKeys("up"),
		key.WithHelp("↑", "move up"),
	),
	Down: key.NewBinding(
		key.WithKeys("down"),
		key.WithHelp("↓", "move down"),
	),
	Left: key.NewBinding(
		key.WithKeys("left"),
		key.WithHelp("←", "prev button"),
	),
	Right: key.NewBinding(
		key.WithKeys("right"),
		key.WithHelp("→", "next button"),
	),
	Tab: key.NewBinding(
		key.WithKeys("ctrl+n", "alt+n", "ctrl+alt+n"),
		key.WithHelp("alt+n/]", "next screen element"),
	),
	ShiftTab: key.NewBinding(
		key.WithKeys("ctrl+p", "alt+p", "ctrl+alt+p"),
		key.WithHelp("alt+p/[", "prev screen element"),
	),
	CycleTab: key.NewBinding(
		key.WithKeys("tab"),
		key.WithHelp("tab", "next focus"),
	),
	CycleShiftTab: key.NewBinding(
		key.WithKeys("shift+tab"),
		key.WithHelp("shift+tab", "prev focus"),
	),
	Enter: key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "activate button"),
	),
	Space: key.NewBinding(
		key.WithKeys("space"),
		key.WithHelp("space", "toggle item"),
	),
	Esc: key.NewBinding(
		key.WithKeys("esc"),
		key.WithHelp("esc", "back/exit"),
	),
	PageUp: key.NewBinding(
		key.WithKeys("pgup"),
		key.WithHelp("pgup", "scroll up"),
	),
	PageDown: key.NewBinding(
		key.WithKeys("pgdown"),
		key.WithHelp("pgdn", "scroll down"),
	),
	Home: key.NewBinding(
		key.WithKeys("home", "ctrl+home", "alt+home", "ctrl+alt+home"),
		key.WithHelp("home", "top"),
	),
	End: key.NewBinding(
		key.WithKeys("end", "ctrl+end", "alt+end", "ctrl+alt+end"),
		key.WithHelp("end", "bottom"),
	),
	Help: key.NewBinding(
		key.WithKeys("?", "f1"),
		key.WithHelp("?/F1", "help"),
	),
	ForceQuit: key.NewBinding(
		key.WithKeys("ctrl+\\"),
		key.WithHelp("ctrl+\\", "force quit"),
	),
	ToggleLog: key.NewBinding(
		key.WithKeys("f10", "ctrl+l", "alt+l", "ctrl+alt+l"),
		key.WithHelp("F10/alt+l", "expand/collapse panel"),
	),
	FocusPanelTitle: key.NewBinding(
		key.WithKeys("f9", "ctrl+t", "alt+t", "ctrl+alt+t"),
		key.WithHelp("F9/alt+t", "focus title bar"),
	),
	MouseLeft: key.NewBinding(
		key.WithHelp("left click", "select/confirm"),
	),
	MouseRight: key.NewBinding(
		key.WithHelp("right click", "context menu"),
	),
	MouseWheel: key.NewBinding(
		key.WithHelp("scroll wheel", "scroll list/logs"),
	),
	EnvRefresh: key.NewBinding(
		key.WithKeys("f5", "ctrl+r", "alt+r", "ctrl+alt+r"),
		key.WithHelp("F5/alt+r", "refresh"),
	),
	EnvAddVar: key.NewBinding(
		key.WithKeys("ctrl+a", "alt+a", "ctrl+alt+a"),
		key.WithHelp("alt+a", "add var"),
	),
	EnvDelete: key.NewBinding(
		key.WithKeys("ctrl+d", "alt+d", "ctrl+alt+d"),
		key.WithHelp("alt+d", "delete/restore var"),
	),
	EnvReorderU: key.NewBinding(
		key.WithKeys("ctrl+up", "alt+up", "ctrl+alt+up"),
		key.WithHelp("alt+↑", "move up"),
	),
	EnvReorderD: key.NewBinding(
		key.WithKeys("ctrl+down", "alt+down", "ctrl+alt+down"),
		key.WithHelp("alt+↓", "move down"),
	),
	EnvInsert: key.NewBinding(
		key.WithKeys("ctrl+o", "alt+o", "ctrl+alt+o"),
		key.WithHelp("alt+o", "insert row"),
	),
	EnvSplitLine: key.NewBinding(
		key.WithKeys("ctrl+j", "alt+j", "ctrl+alt+j"),
		key.WithHelp("alt+j", "split line at cursor"),
	),
	EnvEditValue: key.NewBinding(
		key.WithKeys("f2", "ctrl+e", "alt+e", "ctrl+alt+e"),
		key.WithHelp("F2/alt+e", "edit value"),
	),
	EnvNextTab: key.NewBinding(
		key.WithKeys("ctrl+right", "alt+right", "ctrl+alt+right", "ctrl+pgdown", "alt+pgdown", "ctrl+alt+pgdown"),
		key.WithHelp("alt+→/.", "next tab"),
	),
	EnvPrevTab: key.NewBinding(
		key.WithKeys("ctrl+left", "alt+left", "ctrl+alt+left", "ctrl+pgup", "alt+pgup", "ctrl+alt+pgup"),
		key.WithHelp("alt+←/,", "prev tab"),
	),
	EnvCycleLayout: key.NewBinding(
		key.WithKeys("f6", "ctrl+w", "alt+w", "ctrl+alt+w"),
		key.WithHelp("F6/alt+w", "cycle layout"),
	),
	// alt+s is the primary fallback for ctrl+s specifically (not just the
	// usual redundancy) -- ctrl+s is traditionally XOFF (terminal software
	// flow control), which may not reach the app in every terminal/SSH
	// client/web-frontend combination even under raw mode.
	EnvResizeSplit: key.NewBinding(
		key.WithKeys("f8", "ctrl+s", "alt+s", "ctrl+alt+s"),
		key.WithHelp("F8/alt+s", "resize split"),
	),
	EnvClosePane: key.NewBinding(
		key.WithKeys("ctrl+q", "alt+q", "ctrl+alt+q"),
		key.WithHelp("alt+q", "close pane"),
	),
	TabStripNext: key.NewBinding(
		key.WithKeys("ctrl+right", "alt+right", "ctrl+alt+right"),
		key.WithHelp("alt+→/.", "next tab"),
	),
	TabStripPrev: key.NewBinding(
		key.WithKeys("ctrl+left", "alt+left", "ctrl+alt+left"),
		key.WithHelp("alt+←/,", "prev tab"),
	),
	ToggleEnabled: key.NewBinding(
		key.WithKeys("ctrl+e", "alt+e", "ctrl+alt+e"),
		key.WithHelp("alt+e", "turn list on/off"),
	),
	ToggleLoadDefaults: key.NewBinding(
		key.WithKeys("ctrl+d", "alt+d", "ctrl+alt+d"),
		key.WithHelp("alt+d", "load theme defaults on/off"),
	),
	ToggleConnections: key.NewBinding(
		key.WithKeys("ctrl+c", "alt+c", "ctrl+alt+c"),
		key.WithHelp("alt+c", "show/hide connection tabs"),
	),
	ToggleElements: key.NewBinding(
		key.WithKeys("alt+m", "ctrl+alt+m"),
		key.WithHelp("alt+m", "show/hide element tabs"),
	),
	InnerTabNext: key.NewBinding(
		key.WithKeys("ctrl+shift+right", "alt+shift+right", "ctrl+alt+shift+right"),
		key.WithHelp("alt+shift+→/>", "next inner tab"),
	),
	InnerTabPrev: key.NewBinding(
		key.WithKeys("ctrl+shift+left", "alt+shift+left", "ctrl+alt+shift+left"),
		key.WithHelp("alt+shift+←/<", "prev inner tab"),
	),
	ToggleFilter: key.NewBinding(
		key.WithKeys("ctrl+f", "alt+f", "ctrl+alt+f"),
		key.WithHelp("alt+f", "expand/collapse find"),
	),
	SearchWholeWords: key.NewBinding(
		key.WithKeys("ctrl+o", "alt+o", "ctrl+alt+o"),
		key.WithHelp("alt+o", "find whole words/partial"),
	),
	SearchVariant: key.NewBinding(
		key.WithKeys("ctrl+a", "alt+a", "ctrl+alt+a"),
		key.WithHelp("alt+a", "find variant"),
	),
	EditInput: key.NewBinding(
		key.WithKeys("f2", "space"),
		key.WithHelp("F2/space", "type in the field again"),
	),
	StopEditing: key.NewBinding(
		key.WithKeys("esc"),
		key.WithHelp("esc", "stop typing (again: back)"),
	),
	ResetSection: key.NewBinding(
		key.WithKeys("ctrl+r", "alt+r", "ctrl+alt+r"),
		key.WithHelp("alt+r", "reset focused list"),
	),
	ResetAll: key.NewBinding(
		key.WithKeys("ctrl+shift+r", "alt+shift+r", "ctrl+alt+shift+r"),
		key.WithHelp("alt+shift+r", "reset all"),
	),
	SearchBase: key.NewBinding(
		key.WithKeys("ctrl+b", "alt+b", "ctrl+alt+b"),
		key.WithHelp("alt+b", "find base"),
	),
	SearchHues: key.NewBinding(
		key.WithKeys("ctrl+u", "alt+u", "ctrl+alt+u"),
		key.WithHelp("alt+u", "find hues"),
	),
	SearchSource: key.NewBinding(
		key.WithKeys("ctrl+s", "alt+s", "ctrl+alt+s"),
		key.WithHelp("alt+s", "find source"),
	),
	SectionPrev: key.NewBinding(
		key.WithKeys("ctrl+up", "alt+up", "ctrl+alt+up"),
		key.WithHelp("alt+↑", "previous section group"),
	),
	SectionNext: key.NewBinding(
		key.WithKeys("ctrl+down", "alt+down", "ctrl+alt+down"),
		key.WithHelp("alt+↓", "next section group"),
	),
	PreviewForward: key.NewBinding(
		key.WithKeys("ctrl+pgdown", "alt+pgdown", "ctrl+alt+pgdown"),
		key.WithHelp("alt+pgdn", "show/focus preview"),
	),
	PreviewBack: key.NewBinding(
		key.WithKeys("ctrl+pgup", "alt+pgup", "ctrl+alt+pgup"),
		key.WithHelp("alt+pgup", "focus settings/hide preview"),
	),
	ContextMenu: key.NewBinding(
		key.WithKeys("f3", "ctrl+space", "alt+space", "ctrl+alt+space", "shift+F10", "alt+enter", "ctrl+enter", "ctrl+alt+enter", "menu"),
		key.WithHelp("F3/alt+space/alt+enter", "context menu"),
	),
}
