package tui

import (
	"context"
	"image/color"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/graphics"
	"DockSTARTer2/internal/logger"
)

// ScreenType identifies different screens in the TUI
type ScreenType int

const (
	ScreenMainMenu ScreenType = iota
	ScreenConfigMenu
	ScreenOptionsMenu
	ScreenAppSelect
	ScreenThemeSelect
	ScreenDisplayOptions
)

// ScreenModel is the interface for all screen models
type ScreenModel interface {
	tea.Model
	Title() string
	HelpText() string
	SetSize(width, height int)
	IsMaximized() bool
	HasDialog() bool
	MenuName() string    // Returns the name used for --menu or -M to return to this screen
	IsDestructive() bool // Returns true if this screen modifies data and needs an edit lock
}

// SpinnerAdvancer is implemented by any screen or dialog that drives spinners
// via the global tick rather than independent tea.Tick commands.
type SpinnerAdvancer interface {
	AdvanceSpinners(now time.Time) bool
}

// LayeredView is an interface for models that provide multiple visual layers
type LayeredView interface {
	Layers() []*lipgloss.Layer
}

// HeaderPictureUser is a screen that shows the status bar's pictures in a
// mock status bar of its own, as the Appearance preview does.
type HeaderPictureUser interface {
	// UseHeaderPictures passes the session's status bar, the pictures'
	// source, before the screen renders.
	UseHeaderPictures(h *displayengine.HeaderModel)
	// HeaderPictures returns the pictures placed on screen for the frame
	// just rendered.
	HeaderPictures() []tea.Image
}

// EscapeActioner is implemented by screens that have a back/cancel action.
// The close widget [×] uses this to follow the same path as pressing Esc.
type EscapeActioner interface {
	EscapeAction() tea.Cmd
}

// HaloProvider is an interface for models that require a background halo decoration.
// When a model implements this, AppModel.View() will add a background halo layer
// using the specified color.
type HaloProvider interface {
	HasHalo() bool
	HaloColor() color.Color
}

// Navigation messages
type (
	// NavigateMsg requests navigation to a new screen. PushStack, if set, is
	// pushed onto the navigation stack (bottom to top) below Screen at the
	// same time -- e.g. for a wizard-like flow of N screens navigated to in
	// one shot, where each screen's own (unmodified) Back action naturally
	// reveals the next one in sequence, purely from existing stack-pop
	// behavior (see NavigateBackMsg) rather than needing every screen in
	// the chain to support a custom "on complete" callback.
	NavigateMsg struct {
		Screen    ScreenModel
		PushStack []ScreenModel
	}

	// NavigateBackMsg requests navigation back to previous screen.
	// When Refresh is true, a RefreshAppsListMsg is dispatched to the restored
	// screen after the stack pop (avoids the batch-ordering race condition).
	NavigateBackMsg struct {
		Refresh bool
	}

	// HideDialogsMsg temporarily hides all open dialogs without closing them.
	// Use UnhideDialogsMsg to restore them.
	HideDialogsMsg struct{}

	// UnhideDialogsMsg restores dialogs previously hidden by HideDialogsMsg.
	UnhideDialogsMsg struct{}

	// FreezeDisplayMsg clears the terminal then suppresses all rendering until
	// ThawDisplayMsg arrives. Used when an external event (e.g. font change) will
	// cause the browser to reflow and send a WindowSizeMsg.
	FreezeDisplayMsg struct{}

	// ThawDisplayMsg invalidates all caches and resumes rendering in one clean frame.
	ThawDisplayMsg struct{}

	// ForceRepaintMsg sends a synthetic WindowSizeMsg with current dimensions
	// after a short delay, triggering BubbleTea's full repaint path.
	ForceRepaintMsg struct{}

	// UpdateHeaderMsg triggers a header refresh
	UpdateHeaderMsg struct{}

	// RefreshAppsListMsg requests a refresh of the application configuration menu list
	RefreshAppsListMsg struct{}

	// QuitMsg requests application exit
	QuitMsg struct{}

	// TemplateUpdateSuccessMsg indicates that templates have been successfully updated
	TemplateUpdateSuccessMsg struct{}

	// FinalizeSelectionMsg combines navigation and dialog display for atomic transitions
	FinalizeSelectionMsg struct {
		Dialog tea.Model
	}

	// ConfirmQuitMsg requests a "Do you want to exit?" confirm dialog.
	// On Yes the AppModel sends tea.Quit; on No it simply closes the dialog.
	// Use this instead of calling Confirm() inside a tea.Cmd (which deadlocks).
	ConfirmQuitMsg struct{}

	// ShowConfirmDialogMsg shows a confirmation dialog. Prefer OnResult over
	// ResultChan for a follow-up tea.Msg: since this message (and the dialog's
	// eventual result) is always handled within the issuing session's own
	// AppModel.Update loop, OnResult's returned Cmd is guaranteed to land back
	// in the same session -- unlike tui.Confirm/PromptChoice, which resolve via
	// the process-wide global program var and can route to the wrong session
	// when multiple are connected to one --server-daemon. ResultChan is still
	// useful for a caller that only needs the answer as a plain value (e.g. a
	// side effect with no further tea.Msg to dispatch), not a next message.
	ShowConfirmDialogMsg struct {
		Title      string
		Question   string
		DefaultYes bool
		ResultChan chan bool
		OnResult   func(confirmed bool) tea.Cmd
	}

	// ShowMessageDialogMsg shows a message dialog (info/success/warning/error)
	ShowMessageDialogMsg struct {
		Title   string
		Message string
		Type    MessageType
	}

	// ShowPromptDialogMsg shows a text prompt dialog with a result channel
	ShowPromptDialogMsg struct {
		Title      string
		Question   string
		Sensitive  bool
		Value      console.PromptValue
		ResultChan chan promptResultMsg
	}

	// SubDialogMsg signals a request to show a sub-dialog and blocks the task
	SubDialogMsg struct {
		Model tea.Model
		Chan  any
	}

	// SubDialogResultMsg signals the completion of a sub-dialog
	SubDialogResultMsg struct {
		Result any
	}

	// globalTickMsg is the single shared ticker that drives all spinner advances
	// and triggers the periodic screen repaint. Fired at RefreshRate ms.
	globalTickMsg struct{ time time.Time }

	// outputDoneMsg signals that output is complete
	outputDoneMsg struct {
		err error
	}

	// EnvLoadDoneMsg is a message sent when environment metadata and variables have been loaded.
	EnvLoadDoneMsg struct {
		Tabs []EnvTabData
	}

	EnvTabData struct {
		Index           int
		Content         string
		DefaultFilePath string
		DefaultLines    []string
		ComposeEnvPath  string
		ReadOnlyVars    []string
		InitialVars     map[string]string
		NiceName        string
		Description     string
		EnvFilePath     string
		DefaultFunc     func(string) string
		AddPrefix       string
		ValidationType  string
		ValidationApp   string
		IsGlobal        bool
		AppMeta         *appenv.AppMeta
	}

	// UniversalPromptMsg is a generic message for triggering a prompt
	// that can be routing to either a global dialog or a sub-dialog.
	UniversalPromptMsg struct {
		Title      string
		Question   string
		DefaultYes bool                // For Confirm
		Sensitive  bool                // For Prompt
		Value      console.PromptValue // For Text prompts: pre-filled and saved values
		ResultChan any                 // chan bool or chan promptResultMsg
		Type       UniversalPromptType
	}
)

type UniversalPromptType int

const (
	PromptTypeConfirm UniversalPromptType = iota
	PromptTypeText
)

// AppModel is the root Bubble Tea model
type AppModel struct {
	ctx        context.Context
	config     config.AppConfig
	clientIP   string
	connType   string
	sessionKey string // identifies this session for edit-lock re-entry (see sessionlocks.SessionManager.localSessionKey)

	// colorProfile is this session's own color profile (see
	// resolveColorProfile), applied around every Update/View call (see
	// ActivateTintFor's call sites) so semstyle's own ANSI generation
	// (logger output, ProgramBox content, etc. -- separate from Bubble
	// Tea's own per-program renderer, which already gets this right via
	// tea.WithEnvironment) matches what this specific session's terminal
	// can actually render, not whatever the process happened to detect
	// from its own launch environment.
	colorProfile colorprofile.Profile

	// graphicsSupported reports whether this session's terminal listed Sixel
	// in its reply to the Primary Device Attributes (DA1) query sent from
	// Init() (see model_update.go's uv.PrimaryDeviceAttributesEvent case).
	// Starts false and flips true if/when the terminal answers -- most
	// terminals respond within a frame or two of startup, but an unsupported
	// one may never respond, so false is also the permanent answer in that
	// case. "web" sessions skip the query and count as supported (the
	// browser frontend is sip's WebGL terminal, which draws Sixel and Kitty
	// images, placeholders included).
	graphicsSupported bool

	// kittyImages reports whether this session's terminal answered the
	// Init()-time Kitty graphics probe (graphics.KittyProbe) and can place
	// images by Unicode placeholders (see noPlaceholders), so it can show the
	// help dialog's images as Kitty placeholders. "web" sessions skip the
	// probe and always count (sip's terminal draws them).
	kittyImages bool
	// noPlaceholders is set when the terminal's XTVERSION reply matches a
	// terminals.toml entry with kitty_placeholders = false: it answers the
	// probe but draws images at the cursor, so kittyImages stays off.
	noPlaceholders bool

	// keys follows which keys are down, when this session's terminal reports key
	// event types (View asks for them), so held keys can be told from presses;
	// active for the length of each Update (displayengine.SetKeyTracker).
	keys displayengine.KeyTracker

	// program is this session's own *tea.Program, set via SetProgram once it
	// exists (AppModel is constructed before NewProgram(model, ...) returns
	// it, so this can't be captured at construction time -- same two-phase
	// pattern as PanelModel.SetConfirmFunc/SetPromptFunc). Given to dialogs
	// that need to deliver a tea.Msg back from an external goroutine (e.g.
	// ProgramBoxModel's task-output streaming), instead of them reaching for
	// the process-wide global program var, which can point at the wrong
	// session in a --server-daemon serving multiple concurrent sessions.
	program *tea.Program

	// lockedByOthers indicates if the configuration is locked by another session
	lockedByOthers bool

	// Terminal dimensions
	width  int
	height int

	// Screen management
	activeScreen ScreenModel
	screenStack  []ScreenModel
	iconOptions  ScreenModel // the Options menu the status bar icon opened, while open
	// iconOptionsShown: iconOptions has been navigated to, so leaving the
	// stack means it closed.
	iconOptionsShown bool
	// iconUnwind is the screen the icon asked to go Back from; once it does,
	// iconUnwinding keeps going Back until iconOptions has closed too.
	iconUnwind    ScreenModel
	iconUnwinding bool

	// flags are this session's own flags (YES, FORCE, DEBUG, VERBOSE).
	flags *console.SessionFlags
	// iconFlags is the flags dialog the icon's right-click menu opened,
	// while open; iconFlagsShown: it has been shown, so leaving means it
	// closed.
	iconFlags      tea.Model
	iconFlagsShown bool

	// needsInit tracks screens pushed onto screenStack via
	// NavigateMsg.PushStack that haven't been made active (and therefore
	// haven't had Init() called) yet -- calling Init() while still buried in
	// the stack would strand its result message, since messages route only
	// to m.activeScreen. NavigateBackMsg calls Init() (and clears the entry)
	// when a pushed screen actually becomes active.
	needsInit map[ScreenModel]bool

	// Persistent backdrop (header + separator + helpline)
	backdrop *displayengine.BackdropModel

	// Slide-up log panel (always present below helpline)
	panel                displayengine.PanelModel
	panelFocused         bool
	panelTitleFocused    bool
	panelInputWasFocused bool                             // saved state before title-bar focus so F9 can restore it
	panelSbDrag          displayengine.ScrollbarDragState // log-panel scrollbar drag tracking state
	panelSbAbsTopY       int                              // absolute Y of the scrollbar's first row (for drag computation)
	panelSbInfo          displayengine.ScrollbarInfo      // scrollbar geometry captured at drag start

	// Modal dialog overlay (nil when no dialog)
	dialog      tea.Model
	dialogStack []tea.Model

	// Stashed dialogs while hidden (see HideDialogsMsg / UnhideDialogsMsg)
	hiddenDialog      tea.Model
	hiddenDialogStack []tea.Model

	// suppressRender, when true, causes View() to return the last rendered frame
	// unchanged. Used during hide/unhide to prevent spinner ticks or other async
	// msgs from painting a partial frame between hide and reflow settling.
	suppressRender bool

	// lastInteractionRender is when a mouse motion/wheel event last triggered
	// a real render. Motion/wheel events can arrive far faster than a frame
	// can be composed (e.g. one motion event per terminal cell crossed while
	// dragging a scrollbar thumb), so this bounds how often they're allowed
	// to trigger a new View() composition -- see renderSkipped and cachedView.
	lastInteractionRender time.Time

	// renderSkipped, when true, tells View() to return cachedView instead of
	// recomposing the frame. Set only for coalesced motion/wheel events (see
	// Update's mouse-message case); every other message resets it to false,
	// so anything that actually changes the screen still renders promptly.
	renderSkipped bool

	// cachedView is the most recently composed frame, returned by View()
	// when renderSkipped is set; haveCachedView reports there is one.
	cachedView     tea.View
	haveCachedView bool

	// renderPending is set while a coalesced motion/wheel frame hasn't been
	// drawn yet, so the next tick draws it even if nothing animated.
	renderPending bool

	// lastPanelInteraction / lastDialogInteraction record when a wheel event
	// last landed on the log panel / modal dialog respectively. Streamed
	// output targeting that same component is coalesced to the interaction
	// frame budget while its timestamp is recent -- mouse activity elsewhere
	// on screen must not affect it, only interaction with that component's
	// own viewport (see panelInteractionActive/dialogInteractionActive).
	lastPanelInteraction  time.Time
	lastDialogInteraction time.Time

	// lastTextInputActive tracks whether the hardware cursor (see View's
	// InputCursorProvider checks) was showing on the last frame, so web
	// sessions only get a text-input-focus message on an actual transition,
	// not every render.
	lastTextInputActive bool

	// Channel for receiving confirmation result from a modal dialog
	pendingConfirm chan bool

	// Optional follow-up, set alongside pendingConfirm from
	// ShowConfirmDialogMsg.OnResult -- invoked with the result when the
	// dialog resolves, its returned Cmd added to that Update() call's batch.
	pendingConfirmOnResult func(confirmed bool) tea.Cmd

	// Channel for receiving prompt result from a modal dialog
	pendingPrompt chan promptResultMsg

	// headerOriginDepth is how many dialogs were open beneath the one a
	// header item opened (see bindHeaderOrigin).
	headerOriginDepth int

	// originSpin spins the item the open context menu or help came from
	// (see spinOrigin), until a dialog closes.
	originSpin func()

	// Ready flag (set after first WindowSizeMsg)
	ready bool

	// Fatal indicates if the program should exit with a fatal error message
	Fatal bool

	// Hit regions for mouse click detection (simpler than compositor hit testing)
	hitRegions displayengine.HitRegions
}

// NewAppModel creates a new application model.
// initialStack is optional; pass parent screens (outermost first) to pre-populate
// the navigation stack so that Back navigates to the parent rather than quitting.
func NewAppModel(ctx context.Context, cfg config.AppConfig, clientIP, connType, sessionKey string, environ []string, startScreen ScreenModel, initialStack ...ScreenModel) *AppModel {
	// Get initial help text from screen if available
	helpText := ""
	if startScreen != nil {
		helpText = startScreen.HelpText()
		CurrentPageName = startScreen.MenuName()
	}

	stack := make([]ScreenModel, len(initialStack))
	copy(stack, initialStack)

	bd := displayengine.NewBackdropModel(helpText)
	bd.SetConnType(connType)
	m := &AppModel{
		ctx:          ctx,
		config:       cfg,
		clientIP:     clientIP,
		connType:     connType,
		sessionKey:   sessionKey,
		colorProfile: resolveColorProfile(connType, environ),
		activeScreen: startScreen,
		screenStack:  stack,
		needsInit:    make(map[ScreenModel]bool),
		backdrop:     bd,
		panel:        displayengine.NewPanelModel(displayengine.EffectivePanelMode(cfg, connType), connType, clientIP, sessionKey),
	}
	m.useSessionFlags()
	// Focus the start screen as NavigateMsg does an opened one, so keys work
	// before any mouse event.
	m.updateComponentFocus()
	return m
}

// NewAppModelStandalone creates a new application model that starts with a modal dialog only
func NewAppModelStandalone(ctx context.Context, cfg config.AppConfig, clientIP, connType, sessionKey string, environ []string, dialog tea.Model) *AppModel {
	bd := displayengine.NewBackdropModel("")
	bd.SetConnType(connType)
	m := &AppModel{
		ctx:          ctx,
		config:       cfg,
		clientIP:     clientIP,
		connType:     connType,
		sessionKey:   sessionKey,
		colorProfile: resolveColorProfile(connType, environ),
		needsInit:    make(map[ScreenModel]bool),
		backdrop:     bd,
		panel:        displayengine.NewPanelModel(displayengine.EffectivePanelMode(cfg, connType), connType, clientIP, sessionKey),
		dialog:       dialog,
	}
	m.useSessionFlags()
	return m
}

// useSessionFlags gives the session its own flags, starting as the ones DS2
// was started with: what it runs reads them through its context, and its
// status bar and console panel use them.
func (m *AppModel) useSessionFlags() {
	m.flags = console.NewSessionFlags()
	m.ctx = console.WithSessionFlags(m.ctx, m.flags)
	m.backdrop.Header.SetSessionFlags(m.flags)
	m.panel.SetSessionFlags(m.flags)
}

// Cleanup releases per-session resources that would otherwise leak for the
// lifetime of a long-running server-daemon process (e.g. this session's log
// subscription channel and its blocked reader goroutine). Call once after
// this AppModel's Program.Run() returns.
func (m *AppModel) Cleanup() {
	m.panel.UnsubscribeLog()
}

// SetProgram sets this session's own *tea.Program (see the program field's
// doc comment). Called once by the tui package after NewProgram returns it.
func (m *AppModel) SetProgram(p *tea.Program) {
	m.program = p
}

// Send delivers msg to this session's own Program, safe to call from any
// goroutine (Bubble Tea's Program.Send is designed for exactly this). Used
// by dialogs this session owns (see ProgramBoxModel.SetSendFunc) instead of
// the process-wide global program var.
func (m *AppModel) Send(msg tea.Msg) {
	if m.program != nil {
		m.program.Send(msg)
	}
}

// Init implements tea.Model
func (m *AppModel) Init() tea.Cmd {
	cmds := []tea.Cmd{
		globalTickCmd(m.connType),
		m.backdrop.Init(),
		m.panel.Init(),
		tea.RequestImageSupport,
		tea.RequestBackgroundColor,
	}
	if m.activeScreen != nil {
		cmds = append(cmds, m.activeScreen.Init())
	}
	if m.dialog != nil {
		cmds = append(cmds, m.dialog.Init())
	}
	if m.connType == "local" || m.connType == "ssh" {
		// "web" is already trusted (see graphicsSupported's doc comment);
		// querying it too would be harmless but pointless.
		cmds = append(cmds, tea.Raw(ansi.RequestPrimaryDeviceAttributes), tea.Raw(graphics.KittyProbe), tea.RequestTerminalVersion)
	}
	RegisterConnTypeTints(m.ctx, m.connType, m.config.Appearance.ForConnType(m.connType).AnsiColors)
	RegisterConnTypeTheme(m.ctx, m.connType, m.config)
	return logger.BatchRecoverTUI(m.ctx, cmds...)
}
