package classic

import (
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/config"
)

// ToggleFocusedMsg requests toggling/activating the currently focused item.
// This is triggered by middle mouse click and acts like pressing Space.
type ToggleFocusedMsg struct{}

// LayerHitMsg is sent when a native compositor layer is hit by a mouse event.
type LayerHitMsg struct {
	ID     string
	X      int
	Y      int
	Button tea.MouseButton
	Hit    *HitRegion
}

// LayerWheelMsg is sent when a native compositor layer is hit by a mouse wheel event.
type LayerWheelMsg struct {
	ID     string
	Button tea.MouseButton // MouseWheelUp or MouseWheelDown
	Hit    *HitRegion
}

// HoverButton is a synthetic mouse-button value used to signal a hover-only hit
// (e.g. a click blocked by an open dialog) rather than a real click.
const HoverButton tea.MouseButton = 99

// LockStateChangedMsg is sent when the global configuration lock state changes.
type LockStateChangedMsg struct {
	LockedByOthers bool
}

// CloseDialogMsg closes the current dialog.
type CloseDialogMsg struct {
	Result any
	// ForwardToParent, when true, pops only one dialog level and delivers
	// Result to the restored parent dialog rather than draining the entire
	// stack and sending to the active screen.  Use this for results that
	// belong to a parent dialog (e.g. sinput clipboard operations).
	ForwardToParent bool
}

// TriggerHelpMsg is a message that tells the app to open the help dialog.
type TriggerHelpMsg struct {
	CapturedContext *HelpContext
	// ScreenLevelOnly strips item-specific fields so help shows screen/page context only.
	// Used when [?] is activated from the title bar widget.
	ScreenLevelOnly bool
}

// TitleBarRefreshMsg is dispatched when the [↺] title bar widget is activated.
// Screens that support refresh should handle this message.
type TitleBarRefreshMsg struct{}

// ShowDialogMsg shows a modal dialog.
type ShowDialogMsg struct {
	Dialog tea.Model
}

// DoMsg is run by the session's Update, and so is the command it returns.
type DoMsg func() tea.Cmd

// Do returns a command that has the session's Update run f. Commands run beside
// the Updates, so what reads or changes what's shown goes through this.
func Do(f func() tea.Cmd) tea.Cmd {
	return func() tea.Msg { return DoMsg(f) }
}

// ConfigChangedMsg is sent when configuration (like theme) is updated.
type ConfigChangedMsg struct {
	Config config.AppConfig
}

// EffectivePanelMode returns connType's configured panel mode.
func EffectivePanelMode(cfg config.AppConfig, connType string) string {
	return cfg.Appearance.ForConnType(connType).Panel
}
