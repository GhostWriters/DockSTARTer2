package tui

import (
	"context"
	"image/color"
	"slices"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/graphics"
	"DockSTARTer2/internal/logger"
)

// ScreenModel is the interface for all screen models
type ScreenModel interface {
	tea.Model
	Title() string
	HelpText() string
	SetSize(width, height int)
	IsMaximized() bool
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

	// openScreenMsg opens the screen that create makes, if any. It's for opening one
	// from outside of an Update: making it can take the session's colors.
	openScreenMsg struct{ create func(m *AppModel) ScreenModel }

	// ScreenMsg gives Msg to Screen, wherever that is by now: active, under a
	// dialog, or under another screen. It's for what a screen has running in the
	// background to come back with.
	ScreenMsg struct {
		Screen ScreenModel
		Msg    tea.Msg
	}

	// FreezeDisplayMsg blanks the terminal until ThawDisplayMsg arrives, for when
	// something that's about to happen (e.g. a font change) has the browser lay it
	// out again and send a new size.
	FreezeDisplayMsg struct{}

	// ThawDisplayMsg draws everything again after FreezeDisplayMsg.
	ThawDisplayMsg struct{}

	// UpdateHeaderMsg triggers a header refresh
	UpdateHeaderMsg struct{}

	// RefreshAppsListMsg requests a refresh of the application configuration menu list
	RefreshAppsListMsg struct{}

	// globalTickMsg is the single shared ticker that drives all spinner advances
	// and triggers the periodic screen repaint. Fired at RefreshRate ms.
	globalTickMsg struct{ time time.Time }
)

// AppModel is the root Bubble Tea model
type AppModel struct {
	ctx        context.Context
	config     config.AppConfig
	clientIP   string
	connType   string
	sessionKey string // identifies this session for edit-lock re-entry (see sessionlocks.SessionManager.localSessionKey)

	// colorProfile is what this session's terminal can show (see resolveColorProfile).
	// Text made for it while it's updated or drawn uses it instead of the process's own.
	colorProfile colorprofile.Profile

	// graphicsSupported is whether the terminal listed Sixel in its answer to the DA1
	// query of Init's RequestImageSupport, false until then. It isn't read for a web
	// session: sip's terminal draws Sixel and Kitty images.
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

	// program runs this session, nil until it's made.
	program *tea.Program
	// cancel ends ctx, which what the session has running in the background
	// lives by, and exited closes when the program has ended.
	cancel context.CancelFunc
	exited chan struct{}
	// ownTerminal: the session is in this process's own terminal.
	ownTerminal bool
	// root: the session started at a page of its own, which has no Back.
	root bool
	// buttonDown is whether a mouse button is held, and quitHeld whether the program
	// ends once it's up (see holdQuit).
	buttonDown, quitHeld bool
	// startMsg, if set, is sent once the program runs.
	startMsg tea.Msg

	// webOutbound takes messages for the browser of a web session, nil when it
	// takes none, and webToken finds what the browser has set.
	webOutbound chan<- []byte
	webToken    string

	// nav is the page shown now, for other goroutines, and recheckRestart has the
	// session's watchForRestart look again (see pageChanged).
	nav            atomic.Pointer[navState]
	recheckRestart chan struct{}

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

	// needsInit has the screens in screenStack whose Init hasn't run: those put
	// there without having been active. It runs once they are.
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

	// suppressRender has View draw a blank screen (see FreezeDisplayMsg).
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

	// lastTextInputActive is what the browser of a web session was last told about
	// a text field having the focus.
	lastTextInputActive bool

	// answers holds what to do with the result of each open dialog that was asked
	// for one (see openDialog).
	answers map[tea.Model]func(result any) tea.Cmd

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

	// hitRegions are what can be clicked where, and frame is where things are, in
	// the last View.
	hitRegions displayengine.HitRegions
	frame      frameLayout
}

// NewAppModel creates a session's model, opening startScreen. initialStack holds
// the screens under it for Back to go to, outermost first.
func NewAppModel(ctx context.Context, cfg config.AppConfig, clientIP, connType, sessionKey string, environ []string, startScreen ScreenModel, initialStack ...ScreenModel) *AppModel {
	helpText := ""
	if startScreen != nil {
		helpText = startScreen.HelpText()
	}
	m := newAppModel(ctx, cfg, clientIP, connType, sessionKey, environ, helpText)
	m.activeScreen = startScreen
	m.screenStack = slices.Clone(initialStack)
	for _, s := range initialStack {
		m.needsInit[s] = true
	}
	// Focus the start screen as NavigateMsg does an opened one, so keys work
	// before any mouse event.
	m.updateComponentFocus()
	return m
}

// NewAppModelStandalone creates a session's model with only a program box, whose
// closing ends it.
func NewAppModelStandalone(ctx context.Context, cfg config.AppConfig, clientIP, connType, sessionKey string, environ []string, box *ProgramBoxModel) *AppModel {
	m := newAppModel(ctx, cfg, clientIP, connType, sessionKey, environ, "")
	m.dialog = box
	box.useSession(m)
	return m
}

func newAppModel(ctx context.Context, cfg config.AppConfig, clientIP, connType, sessionKey string, environ []string, helpText string) *AppModel {
	bd := displayengine.NewBackdropModel(helpText)
	bd.SetConnType(connType)
	m := &AppModel{
		ctx:            ctx,
		config:         cfg,
		clientIP:       clientIP,
		connType:       connType,
		sessionKey:     sessionKey,
		colorProfile:   resolveColorProfile(connType, environ),
		needsInit:      make(map[ScreenModel]bool),
		answers:        make(map[tea.Model]func(any) tea.Cmd),
		exited:         make(chan struct{}),
		recheckRestart: make(chan struct{}, 1),
		backdrop:       bd,
		panel:          displayengine.NewPanelModel(displayengine.EffectivePanelMode(cfg, connType), connType, clientIP, sessionKey),
	}
	m.useSessionFlags()
	m.panel.SetSessionContext(m.inSession)
	return m
}

// useSessionFlags gives the session its own flags, starting as the ones DS2
// was started with: what it runs reads them through its context, and its
// status bar and console panel use them.
func (m *AppModel) useSessionFlags() {
	m.flags = console.NewSessionFlags()
	m.ctx = console.WithSessionFlags(m.ctx, m.flags)
	m.backdrop.Header.SetSessionFlags(m.flags)
}

// Cleanup releases what would otherwise stay for as long as a server runs. Call it
// once the session's program has ended.
func (m *AppModel) Cleanup() {
	m.panel.Close()
}

// Send gives msg to this session, from any goroutine but its own Update, which
// would wait for itself. A session that has ended ignores it.
func (m *AppModel) Send(msg tea.Msg) {
	if m.program != nil {
		m.program.Send(msg)
	}
}

// Init implements tea.Model
func (m *AppModel) Init() tea.Cmd {
	cmds := []tea.Cmd{
		globalTickCmd(m.connType, m.webToken),
		m.backdrop.Init(),
		m.panel.Init(),
		tea.RequestImageSupport,
		tea.RequestBackgroundColor,
	}
	if start := m.startMsg; start != nil {
		cmds = append(cmds, func() tea.Msg { return start })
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
		// RequestImageSupport asks for the DA1 answer and the terminal's name too.
		// Asked for here as well, a name could come in time for its check through
		// Windows' ConPTY, which misplaces the images of the terminal around it.
		cmds = append(cmds, tea.Raw(graphics.KittyProbe))
	}
	return logger.RecoverTUI(m.ctx, tea.Batch(cmds...))
}
