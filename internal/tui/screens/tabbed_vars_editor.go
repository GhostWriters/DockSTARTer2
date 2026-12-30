package screens

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/tui/components/enveditor"
)

type envFocusArea int

const (
	envFocusEditor envFocusArea = iota
	envFocusButtons
)

// envLayoutMode controls how open tabs are displayed. With 0 or 1 tabs
// there's nothing to split, so it's always effectively maximized.
type envLayoutMode int

const (
	envLayoutMaximized envLayoutMode = iota
	envLayoutSideBySide
	envLayoutStacked
)

// minPaneContentWidth/minPaneEditorHeight are the smallest a split pane can
// get before SetSize auto-collapses to Maximized rendering for this size,
// without changing the user's chosen layoutMode.
const (
	minPaneContentWidth = 30
	minPaneEditorHeight = 4
)

// doubleClickWindow is how close together two clicks on the same target
// (a pane's border, or a tab strip entry) have to land to count as a
// double-click-to-maximize, matching enveditor's own multi-click timing.
const doubleClickWindow = 400 * time.Millisecond

// clickPair recognizes the second of two clicks on the same thing.
type clickPair struct {
	idx  int
	time time.Time
}

// isDouble notes a click on the thing numbered idx, and reports whether it's the second
// one within doubleClickWindow. A third one starts a new pair.
func (c *clickPair) isDouble(idx int) bool {
	now := time.Now()
	if !c.time.IsZero() && c.idx == idx && now.Sub(c.time) <= doubleClickWindow {
		*c = clickPair{}
		return true
	}
	*c = clickPair{idx: idx, time: now}
	return false
}

// gutterDrag is a mouse drag of the gutter between two panes.
type gutterDrag struct {
	Dragging    bool
	GutterIndex int
	startMouse  int // the mouse's column, or its row when stacked, where the drag started
	startSize   int // the size then of the pane before the gutter
}

// StartDrag starts dragging gutter from mouse, the pane before it having size.
func (g *gutterDrag) StartDrag(gutter, mouse, size int) {
	*g = gutterDrag{Dragging: true, GutterIndex: gutter, startMouse: mouse, startSize: size}
}

// StopDrag ends the drag.
func (g *gutterDrag) StopDrag() { g.Dragging = false }

// envSetLayoutMsg is dispatched by the Maximize/Side-by-side/Stacked title
// bar widgets to change layoutMode.
type envSetLayoutMsg struct {
	mode envLayoutMode
}

type EnvTabSpec struct {
	Title    string
	App      string // Empty string for global vars, app name for app-specific vars
	IsGlobal bool   // Indicates if this tab edits the global .env file (potentially filtered by App)
	// FileApp is the appenv-qualified name identifying which physical
	// .env.app.* file this tab targets -- e.g. "immich-database" or
	// "immich___postgres" for a multi-service app's per-service or
	// shared/virtual files. Empty for the plain file and for global tabs,
	// where App alone already identifies the target.
	FileApp string
}

// fileApp returns the qualified name identifying which .env.app.* file this
// spec targets: FileApp when set, App otherwise (the plain-file case).
func (s EnvTabSpec) fileApp() string {
	if s.FileApp != "" {
		return s.FileApp
	}
	return s.App
}

// buildAppEditorSpecs returns the tab specs for editing appName: the
// global-vars tab (filtered to appName) plus one tab per .env.app.* file
// appName currently has on disk -- the plain file, and for a multi-service
// app, any per-service or shared/virtual files alongside it. Falls back to
// a single plain-file tab if no files are found on disk yet (e.g. an app
// whose vars haven't been created).
func buildAppEditorSpecs(appName string) []EnvTabSpec {
	specs := []EnvTabSpec{
		{Title: ".env", App: appName, IsGlobal: true},
	}

	conf := config.LoadAppConfig()
	files := appenv.AppVarFileNames(appName, conf)
	if len(files) == 0 {
		specs = append(specs, EnvTabSpec{
			Title: ".env.app." + strings.ToLower(appName),
			App:   appName,
		})
		return specs
	}

	for _, name := range files {
		fileApp := strings.TrimPrefix(name, constants.AppEnvFileNamePrefix)
		specs = append(specs, EnvTabSpec{
			Title:   name,
			App:     appName,
			FileApp: fileApp,
		})
	}
	return specs
}

type envTab struct {
	spec           EnvTabSpec
	editor         enveditor.Model
	initialVars    map[string]string // Captured when loaded, used for scoped syncing on save
	defaultLines   []string          // Template lines cached in memory (avoids re-reading on F5)
	composeEnvPath string            // Path to the main .env file (for metadata lookups on F5)
	readOnlyVars   []string          // Cached for Refresh
	// Cached heading display info (populated during loadEnv)
	envFilePath      string          // Actual .env file being edited
	displayName      string          // the app's display name (empty for global tabs)
	description      string          // App description (empty for global tabs or if unavailable)
	appMeta          *appenv.AppMeta // Optional metadata from appname.meta.toml (nil if not present)
	lastEnabledState string          // "active", "disabled", or "absent" — triggers auto-refresh on change
	// open is whether this tab currently renders as a tiled pane. Closing
	// only hides it -- the editor buffer, cursor, and any unsaved edits
	// stay intact; Save still covers it regardless. Ignored entirely in
	// Maximized mode, which always shows exactly one tab (open or not) by
	// tab-strip/Ctrl+Left/Right switching, independent of tiling.
	open bool
}

// defaultVal returns the computed default for any variable name via DefaultValueFunc
// (which calls VarDefaultValue — the single source of truth, same as the bash version).
func (t *envTab) defaultVal(key string) string {
	if t.editor.DefaultValueFunc != nil {
		return t.editor.DefaultValueFunc(key)
	}
	return ""
}

type TabbedVarsEditorModel struct {
	// blinkHidden is the active editor's cursor blink phase as of the last
	// AdvanceSpinners, so a blink redraws the screen.
	blinkHidden bool

	// editorIdle marks the focused editor not editing: Esc stops editing,
	// keeping focus, so keys stop reaching the text and plain keys
	// navigate (see AppModel.keyAlias); Space or a click edits again, and
	// so does focus returning to the editor.
	editorIdle bool

	// deleteKeys tells the delete toggle's held-key repeats from fresh presses.
	deleteKeys *displayengine.KeyRepeatGuard

	tabs      []envTab
	activeTab int

	width  int
	height int
	title  string

	focus envFocusArea

	buttons            []displayengine.ButtonDef
	btnIdx             int
	buttonHeight       int
	subtitleHeight     int
	largeTitleOverhead int
	// paneEditorHeight/paneContentWidth are indexed by pane *slot* (position
	// within openTabIndices(), not raw tab index -- see paneSlotFor),
	// resized to openCount() in SetSize. Side-by-side splits width but
	// shares height across all panes; stacked splits height but shares
	// width -- see SetSize. In Maximized mode (or when tiling has collapsed
	// for lack of room) every entry holds the same full-content value, so
	// slot 0 is always a safe stand-in regardless of which tab is active.
	paneEditorHeight []int
	paneContentWidth []int
	fullContentWidth int // full dialog content width, spans all panes when tiled -- used by buttons/outer border
	focused          bool

	// layoutMode is the user's chosen view (Maximize/Side-by-side/Stacked);
	// splitMode is SetSize's actual per-render decision, which falls back to
	// false when the current size is too small for the chosen split, same
	// collapse-and-spring-back as the Appearance Settings preview panel.
	// "splitMode" now means "tiled" (2 or more panes), not just exactly 2.
	layoutMode envLayoutMode
	splitMode  bool

	// sideBySideShares and stackedShares have each pane's share of the width or height,
	// adding up to 1. All are equal when the editor opens, and when the number of tabs
	// changes. SetSize keeps each pane at its least size.
	sideBySideShares []float64
	stackedShares    []float64

	// resizingGutter is whether the arrow keys move a gutter, activeGutter (see
	// resizeKey). gutterDrag is the mouse doing that.
	resizingGutter bool
	activeGutter   int
	gutterDrag     gutterDrag

	// paneOffsetXs/Ys hold where each visible pane is, from the first one.
	paneOffsetXs []int
	paneOffsetYs []int

	// tiledTabStripHeight is 1 when tiled (m.splitMode) -- the shared tab
	// strip renders as its own row above all panes in that mode (each pane
	// keeps its own small title segment too; see renderPane), rather than
	// living in a single pane's own top border like Maximized mode. 0
	// otherwise. Added at every pane-box-top calculation that already adds
	// largeTitleOverhead + subtitleHeight -- see paneBoxTop.
	tiledTabStripHeight int

	// dialogOffsetX/Y is where the page is on the screen.
	dialogOffsetX int
	dialogOffsetY int

	// paneTitleFocused/paneActiveWidget track keyboard focus on the active
	// pane's own border widgets, a level below the dialog's own title bar,
	// cycled by CyclePaneTitleFocus (F9/Ctrl+T).
	paneTitleFocused bool
	paneActiveWidget string

	// A double-click on a tab, or on a pane's border, maximizes it.
	tabClick    clickPair
	borderClick clickPair

	// strip draws the tabs; see tabStrip.
	strip displayengine.TabStrip

	// Callbacks
	onClose tea.Cmd

	lockedByOthers bool
	loadFailed     bool // the files couldn't be read, so nothing is saved
	connType       string

	// Title bar focus state
	displayengine.TitleBarFocus

	// Spinner while env data is loading from disk
	loading      bool
	titleSpinner displayengine.TitleSpinner

	// lineSpinner spins line spinLine of tab spinTab, in its line number's
	// bracket slots, while the context menu or help opened from it is up.
	lineSpinner       displayengine.TitleSpinner
	spinTab, spinLine int

	btnRow *displayengine.ButtonRow
}

// ClearProcessingState clears any in-flight button spinner. Called by
// AppModel when a dialog closes and returns focus to this screen (e.g. the
// Exit or Back confirm dialog resolving) -- without this, a button's
// spinner started via btnRow.SetProcessing keeps running forever once its
// action resolves without navigating away.
func (m *TabbedVarsEditorModel) ClearProcessingState() {
	if m.btnRow != nil {
		m.btnRow.Clear()
	}
	m.lineSpinner.Stop()
}

// AdvanceSpinners advances the loading title spinner and the button-row
// spinner if their intervals have elapsed. Returns true if either frame
// changed, or the editor's cursor blinked. Called by the global tick via
// globalTickMsg.
func (m *TabbedVarsEditorModel) AdvanceSpinners(now time.Time) bool {
	changed := m.btnRow != nil && m.btnRow.AdvanceSpinner(now)
	if m.titleSpinner.AdvanceSpinner(now) {
		changed = true
	}
	if m.lineSpinner.AdvanceSpinner(now) {
		changed = true
	}
	if len(m.tabs) > 0 && m.activeTab < len(m.tabs) {
		if hidden := m.tabs[m.activeTab].editor.BlinkHidden(now); hidden != m.blinkHidden {
			m.blinkHidden = hidden
			changed = true
		}
	}
	return changed
}

func (m *TabbedVarsEditorModel) currentSpinnerIndicators() (left, right string) {
	return m.titleSpinner.Indicators()
}

type envAddVarMsg struct {
	key string
}

// envAddStockVarsMsg adds stock variables with their defaults (Add
// Variable's checked rows).
type envAddStockVarsMsg struct {
	vars     []string
	defaults map[string]string
}

type envSaveSuccessMsg struct{}

// ApplyVarValueMsg is dispatched by the context menu to set a variable's value in the active editor.
type ApplyVarValueMsg struct {
	VarName string
	Value   string
}

// deleteVarMsg is dispatched by the context menu to delete a variable line from the active editor.
type deleteVarMsg struct {
	VarName string
}

// cutSelectionMsg is dispatched by the context menu's "Cut Selection" item
// (clipboard write already happened synchronously in the menu action) to
// delete the active editor's current text selection.
type cutSelectionMsg struct{}

// restoreVarMsg is dispatched by the context menu to undelete a pending-delete line.
type restoreVarMsg struct {
	VarName string
}

// envRefreshMsg triggers the same staged reformat as F5.
// preservePendingDeletes keeps staged deletions intact — used for auto-refresh
// triggered by ENABLED changes so the user doesn't lose staged deletions silently.
// Manual F5 and context-menu Refresh set it false (explicit re-sync).
type envRefreshMsg struct {
	preservePendingDeletes bool
}

func NewEnvEditorGlobal(onClose tea.Cmd, showBack bool, connType string) *TabbedVarsEditorModel {
	return NewTabbedVarsEditorScreen(onClose, "Global Variables", []EnvTabSpec{
		{Title: ".env", App: "", IsGlobal: true},
	}, showBack, connType)
}

// applyEditorTheme sets editor's line-drawing settings and every style it
// draws with from the active theme, so none falls back to the editor's own
// plain-color defaults.
func applyEditorTheme(editor *enveditor.Model) {
	ctx := displayengine.GetActiveContext()
	editor.SetLineCharacters(ctx.LineCharacters)
	editor.LineNumberBrackets = ctx.LineNumberBrackets
	editor.LineNumberBracketOpen, editor.LineNumberBracketClose = displayengine.TagBracketGlyphs()

	text := displayengine.GetStyles().ItemNormal
	styles := editor.Styles()
	for _, s := range []*enveditor.StyleState{&styles.Focused, &styles.Blurred} {
		s.Text = text
		s.CursorLine = text
		s.Prompt = text
		s.Placeholder = displayengine.SemanticRawStyle("LineComment")
		s.EndOfBuffer = displayengine.SemanticRawStyle("LineNumber")
		s.LineNumber = displayengine.SemanticRawStyle("LineNumber")
		s.LineNumberFocused = displayengine.SemanticRawStyle("LineNumberFocused")
		s.LineNumberModified = displayengine.SemanticRawStyle("LineNumberModified")
		s.LineNumberModifiedFocused = displayengine.SemanticRawStyle("LineNumberModifiedFocused")
		s.LineNumberBrackets = displayengine.SemanticRawStyle("LineNumberBrackets")
		s.InvalidText = displayengine.SemanticRawStyle("EnvInvalid")
		s.DuplicateText = displayengine.SemanticRawStyle("EnvDuplicate")
		s.BuiltinText = displayengine.SemanticRawStyle("EnvBuiltin")
		s.CommentText = displayengine.SemanticRawStyle("LineComment")
		s.ModifiedText = displayengine.SemanticRawStyle("ModifiedText")
		s.ReadOnlyText = displayengine.SemanticRawStyle("EnvReadOnly")
		s.PendingDeleteText = displayengine.SemanticRawStyle("EnvPendingDelete")
		s.GutterAdded = displayengine.SemanticRawStyle("MarkerAdded")
		s.GutterDeleted = displayengine.SemanticRawStyle("MarkerDeleted")
		s.GutterModified = displayengine.SemanticRawStyle("MarkerModified")
		s.GutterInvalid = displayengine.SemanticRawStyle("MarkerInvalid")
	}
	styles.Cursor.Color = displayengine.TextCursorColor()
	styles.Cursor.Style = displayengine.TextCursorStyle()
	styles.Cursor.FlashStyle = displayengine.TextCursorFlashStyle()
	editor.SetStyles(styles)
}

func NewTabbedVarsEditorScreen(onClose tea.Cmd, title string, specs []EnvTabSpec, showBack bool, connType string) *TabbedVarsEditorModel {
	var tabs []envTab
	for _, spec := range specs {
		editor := enveditor.New()
		editor.ShowLineNumbers = true
		applyEditorTheme(&editor)
		// The native/hardware cursor's color comes from the terminal
		// emulator's own theme, not DS2's -- on some terminals (e.g.
		// WezTerm) that can end up invisible against a given DS2 theme. The
		// virtual (drawn) cursor is just styled text, so it always reflects
		// the active theme regardless of frontend.
		editor.SetVirtualCursor(true)
		tabs = append(tabs, envTab{spec: spec, editor: editor, open: true})
	}

	m := &TabbedVarsEditorModel{
		tabs:     tabs,
		title:    title,
		focus:    envFocusEditor,
		onClose:  onClose,
		connType: connType,
		strip:    displayengine.TabStrip{ID: "tabbed_vars"},
	}
	for _, spec := range specs {
		m.strip.Labels = append(m.strip.Labels, spec.Title)
	}
	m.resetSharesToEqual()
	m.buttons = []displayengine.ButtonDef{
		{Label: "Save", ZoneID: displayengine.IDSaveButton, Help: "Save all changes in all tabs to the environment file.",
			Disabled: func() bool { return m.loadFailed || !m.hasChanges() }},
		{Label: "Refresh", ZoneID: displayengine.IDRefreshButton, Help: "Reformat and re-stage all tabs (same as pressing F5)."},
	}
	if showBack {
		m.buttons = append(m.buttons, displayengine.ButtonDef{Label: "Close", ZoneID: displayengine.IDBackButton,
			Help: "Close (prompts to discard first if unsaved changes exist)."})
	}
	m.buttons = append(m.buttons, displayengine.ButtonDef{Label: "Exit", ZoneID: displayengine.IDExitButton,
		Help: "Exit the application (prompts first, and warns about unsaved changes)."})
	m.btnRow = displayengine.NewButtonRow(m.buttons)
	// Maximize/Side-by-side/Stacked live on the pane's own (submenu-style)
	// border, not here -- see renderPane/paneLayoutWidgets. The main dialog
	// title bar only ever gets the standard Refresh/Help/Close set.
	m.ConfigureWidgets(displayengine.WidgetRefresh, displayengine.WidgetHelp, displayengine.WidgetClose)

	if len(tabs) >= 2 {
		switch config.LoadAppConfig().Appearance.ForConnType(m.connType).TabLayout {
		case "sidebyside":
			m.layoutMode = envLayoutSideBySide
		case "stacked":
			m.layoutMode = envLayoutStacked
		default:
			m.layoutMode = envLayoutMaximized
		}
	}
	return m
}

// envLayoutSetAction returns a Cmd that dispatches envSetLayoutMsg to switch
// to the given layout mode.
func envLayoutSetAction(mode envLayoutMode) func() tea.Cmd {
	return func() tea.Cmd {
		return func() tea.Msg { return envSetLayoutMsg{mode: mode} }
	}
}

// envLayoutWidget builds a title-bar widget that switches to the given
// layout mode when activated. iconName is its own theme tag prefix (e.g.
// "Maximize"); a theme need not define Maximize/SideBySide/StackedIcon* at
// all -- WidgetDef falls back to the generic Icon{Inactive,Focused,Pressed}
// tags when a widget-specific one isn't defined (see IconName's doc comment).
func envLayoutWidget(id, label, help, glyph, glyphAscii, iconName string, mode envLayoutMode) displayengine.WidgetDef {
	return displayengine.WidgetDef{
		ID:         id,
		Label:      label,
		HelpText:   help,
		Glyph:      glyph,
		GlyphAscii: glyphAscii,
		IconName:   iconName,
		Action:     envLayoutSetAction(mode),
	}
}

// maximizeWidget builds the per-pane Maximize icon -- clicking it maximizes
// to that specific pane's tab. Its ID alone doesn't say which pane; Update
// recovers that from the "tabbed_vars.paneN." hit-region ID prefix.
func maximizeWidget() displayengine.WidgetDef {
	return envLayoutWidget(displayengine.IDTitleWidgetMaximize, "Maximize", "Show only this tab, full size.", "□", "+", "Maximize", envLayoutMaximized)
}

// closeWidget returns the icon that closes a pane while there are several. Its edits stay,
// and the tab strip opens it again. Update handles the click, as the pane's number is only
// in the region's ID.
func closeWidget() displayengine.WidgetDef {
	return displayengine.WidgetDef{
		ID:         displayengine.IDTitleWidgetClose,
		Label:      "Close",
		HelpText:   "Close this pane (its edits are kept -- reopen it from the tab strip, alt+←/→ then Space, or alt+q).",
		Glyph:      "×",
		GlyphAscii: "x",
		IconName:   "Close",
	}
}

// paneLayoutWidgets returns the layout-control widgets shown on every pane's
// border -- only meaningful with 2+ tabs open; nil otherwise. Maximize
// is last (rightmost, matching Close's convention) and omitted in Maximized
// mode. Only offers the split direction not already active. Keyed off
// layoutMode, not splitMode, so the icons stay consistent with what's
// actually selected even while temporarily auto-collapsed (see SetSize).
func (m *TabbedVarsEditorModel) paneLayoutWidgets() []displayengine.WidgetDef {
	if len(m.tabs) < 2 {
		return nil
	}
	sideBySide := envLayoutWidget(displayengine.IDTitleWidgetSideBySide, "Side by side", "Show the open tabs side by side.", "▥", "|", "SideBySide", envLayoutSideBySide)
	stacked := envLayoutWidget(displayengine.IDTitleWidgetStacked, "Stacked", "Show the open tabs stacked vertically.", "▤", "-", "Stacked", envLayoutStacked)
	var widgets []displayengine.WidgetDef
	switch m.layoutMode {
	case envLayoutMaximized:
		widgets = []displayengine.WidgetDef{sideBySide, stacked}
	case envLayoutSideBySide:
		widgets = []displayengine.WidgetDef{stacked, maximizeWidget()}
	default: // envLayoutStacked
		widgets = []displayengine.WidgetDef{sideBySide, maximizeWidget()}
	}
	for i := range widgets {
		widgets[i].Focused = m.paneTitleFocused && widgets[i].ID == m.paneActiveWidget
	}
	return widgets
}

// paneBoxTop returns the Y coordinate where every pane's own outer box
// begins, given the dialog's screen-relative Y origin -- outer border, large
// titlebar rows, the shared subtitle, and (when tiled) the middle "tab
// list" box's own top/title row, all common to every pane regardless of
// which one.
func (m *TabbedVarsEditorModel) paneBoxTop(offsetY int) int {
	return offsetY + 1 + m.largeTitleOverhead + m.subtitleHeight + m.tiledTabStripHeight
}

// paneBoxLeft returns the X coordinate where every pane's own outer box
// begins, given the dialog's screen-relative X origin -- outer border,
// content margin, and (when tiled) the middle "tab list" box's own left
// border column.
func (m *TabbedVarsEditorModel) paneBoxLeft(offsetX int) int {
	layout := displayengine.GetLayout()
	left := offsetX + 1 + layout.ContentSideMargin
	if m.splitMode {
		left += layout.BorderWidth() / 2
	}
	return left
}

// tabStrip returns the strip of tabs, which marks the active one.
func (m *TabbedVarsEditorModel) tabStrip() *displayengine.TabStrip {
	m.strip.Active = m.activeTab
	return &m.strip
}

// tabStripPlace returns where the strip starts from the left border of the box that has it
// as its title, and the width it may use: the box around the panes, or the only pane.
func (m *TabbedVarsEditorModel) tabStripPlace() (x, avail int) {
	ctx := displayengine.GetActiveContext()
	return m.tabStrip().TitlePlacement(m.fullContentWidth-displayengine.GetLayout().BorderWidth(), ctx.SubmenuTitleAlign, m.paneLayoutWidgets(), ctx)
}

// paneOffsetFor returns pane idx's top-left offset relative to pane 0 --
// (0,0) unless tiled, from SetSize's cached paneOffsetXs/Ys.
func (m *TabbedVarsEditorModel) paneOffsetFor(idx int) (x, y int) {
	slot, ok := m.paneSlotFor(idx)
	if !m.splitMode || !ok || slot >= len(m.paneOffsetXs) {
		return 0, 0
	}
	return m.paneOffsetXs[slot], m.paneOffsetYs[slot]
}

// openTabIndices returns the real tab index of every currently open tab, in
// tab order -- the geometry arrays (paneContentWidth, paneEditorHeight,
// paneOffsetXs/Ys, sideBySideShares, stackedShares) are indexed by position
// within this slice ("pane slot"), not by raw tab index, since a closed tab
// in between two open ones would otherwise leave a gap.
func (m *TabbedVarsEditorModel) openTabIndices() []int {
	var open []int
	for i := range m.tabs {
		if m.tabs[i].open {
			open = append(open, i)
		}
	}
	return open
}

// openCount returns how many tabs are currently open (rendered as tiled
// panes, or the single Maximized pane if exactly one).
func (m *TabbedVarsEditorModel) openCount() int {
	n := 0
	for i := range m.tabs {
		if m.tabs[i].open {
			n++
		}
	}
	return n
}

// paneSlotFor resolves a real tab index to its position within
// openTabIndices() -- the index every pane-geometry array actually uses.
// ok is false if tabIdx is out of range or currently closed (nothing
// rendered to have geometry for).
func (m *TabbedVarsEditorModel) paneSlotFor(tabIdx int) (slot int, ok bool) {
	if tabIdx < 0 || tabIdx >= len(m.tabs) || !m.tabs[tabIdx].open {
		return 0, false
	}
	slot = 0
	for i := 0; i < tabIdx; i++ {
		if m.tabs[i].open {
			slot++
		}
	}
	return slot, true
}

// activeSplitShares returns whichever of sideBySideShares/stackedShares
// applies to m.layoutMode, so callers can read or write "the current
// layout's shares" without duplicating the switch at every call site.
// Defaults to sideBySideShares when maximized (there's nothing to share in
// that mode, so the choice is arbitrary).
func (m *TabbedVarsEditorModel) activeSplitShares() []float64 {
	if m.layoutMode == envLayoutStacked {
		return m.stackedShares
	}
	return m.sideBySideShares
}

// resetSharesToEqual resets every pane's share in both layouts' share
// slices to 1/N, matching the open tab count -- called whenever the open
// tab count changes (including a pane opening/closing) and by the keyboard
// resize mode's Space key.
func (m *TabbedVarsEditorModel) resetSharesToEqual() {
	n := m.openCount()
	if n == 0 {
		m.sideBySideShares, m.stackedShares = nil, nil
		return
	}
	equal := make([]float64, n)
	for i := range equal {
		equal[i] = 1.0 / float64(n)
	}
	m.sideBySideShares = append([]float64(nil), equal...)
	m.stackedShares = append([]float64(nil), equal...)
}

// paneBoxAt returns which pane's box contains the given absolute screen
// coordinates -- for raw mouse events with coordinates but no hit-region ID
// (scrollbar drag clicks, raw tea.MouseWheelMsg). Always m.activeTab when
// not split.
func (m *TabbedVarsEditorModel) paneBoxAt(x, y int) (idx int, ok bool) {
	if !m.splitMode {
		return m.activeTab, true
	}
	layout := displayengine.GetLayout()
	boxLeft := m.paneBoxLeft(m.dialogOffsetX)
	boxTop := m.paneBoxTop(m.dialogOffsetY)
	for _, i := range m.openTabIndices() {
		slot, _ := m.paneSlotFor(i)
		offX, offY := m.paneOffsetFor(i)
		bx, by := boxLeft+offX, boxTop+offY
		boxHeight := m.paneEditorHeight[slot] + layout.BorderHeight()
		if x >= bx && x < bx+m.paneContentWidth[slot] && y >= by && y < by+boxHeight {
			return i, true
		}
	}
	return m.activeTab, false
}

// editorOrigin returns where on the screen tab idx's text starts.
func (m *TabbedVarsEditorModel) editorOrigin(idx int) (x, y int) {
	x, y = m.paneOffsetFor(idx)
	return m.paneBoxLeft(m.dialogOffsetX) + x + 1, m.paneBoxTop(m.dialogOffsetY) + y + 1
}

// editorRelCoords returns the screen's x and y from where tab idx's text starts.
func (m *TabbedVarsEditorModel) editorRelCoords(idx, x, y int) (relX, relY int) {
	left, top := m.editorOrigin(idx)
	return x - left, y - top
}

// overText reports whether the screen's x and y are in tab idx's text or on its
// scrollbar, and not on its pane's border.
func (m *TabbedVarsEditorModel) overText(idx, x, y int) bool {
	x, y = m.editorRelCoords(idx, x, y)
	slot, _ := m.paneSlotFor(idx)
	width := m.paneContentWidth[slot] - displayengine.GetLayout().BorderWidth()
	return y >= 0 && y < m.paneEditorHeight[slot] && x >= 0 && (x < width || m.onPaneScrollbar(idx, x, width))
}

// onPaneScrollbar reports whether editor-relative column relX is pane idx's
// right border while it shows a scrollbar there (see renderPane: two rows at
// least); clicks on it go to the editor's scrollbar handling, not the border's.
func (m *TabbedVarsEditorModel) onPaneScrollbar(idx, relX, editorW int) bool {
	if relX != editorW || !displayengine.IsScrollbarEnabled() {
		return false
	}
	ed := &m.tabs[idx].editor
	return ed.Height() >= 2 && ed.TotalDisplayLines() > ed.Height()
}

// closePane hides tab idx (its editor buffer, cursor, and any unsaved edits
// stay intact -- see envTab.open) -- the shared core of the per-pane Close
// widget click and EnvClosePane (Ctrl+Q). A no-op if idx is already closed
// or it's the last open tab (Close isn't offered in that case, but this
// stays safe to call regardless). If idx was active, moves focus to the
// next open tab (wrapping), matching Ctrl+Right's own wrap-free linear
// order as closely as a "skip closed tabs" search can.
func (m *TabbedVarsEditorModel) closePane(idx int) {
	if idx < 0 || idx >= len(m.tabs) || !m.tabs[idx].open || m.openCount() <= 1 {
		return
	}
	m.tabs[idx].open = false
	if idx == m.activeTab {
		m.tabs[m.activeTab].editor.Blur()
		for offset := 1; offset < len(m.tabs); offset++ {
			next := (idx + offset) % len(m.tabs)
			if m.tabs[next].open {
				m.activeTab = next
				break
			}
		}
		if m.focus == envFocusEditor {
			m.tabs[m.activeTab].editor.Focus()
		}
	}
	m.resetSharesToEqual()
	m.SetSize(m.width, m.height)
}

// CyclePaneTitleFocus implements displayengine.PaneTitleBarFocusable --
// F9/Ctrl+T tries this before the plain dialog-level title bar toggle.
// Cycles editor content -> active pane's border widgets (only if it has any)
// -> dialog border (handled by the fallback toggle, not here) -> content.
func (m *TabbedVarsEditorModel) CyclePaneTitleFocus() bool {
	if m.TitleBarFocused() {
		// Dialog border already focused -- this press is the plain toggle's
		// to blur, not the pane level's.
		return false
	}
	if m.paneTitleFocused {
		// Pane border focused -- advance up to the dialog border instead of
		// blurring straight back to editor content.
		m.paneTitleFocused = false
		m.FocusTitleBar()
		return true
	}
	if m.focus != envFocusEditor || len(m.tabs) == 0 {
		return false // buttons focused, or nothing loaded -- nothing pane-specific to do
	}
	widgets := m.paneLayoutWidgets()
	if len(widgets) == 0 {
		return false // this pane has no border widgets -- skip straight to the dialog border
	}
	m.tabs[m.activeTab].editor.Blur()
	m.paneTitleFocused = true
	m.paneActiveWidget = widgets[len(widgets)-1].ID // default to rightmost, matching FocusTitleBar's convention
	return true
}

// cyclePaneWidget moves paneActiveWidget left/right among the active pane's
// current border widgets, wrapping at the ends.
func (m *TabbedVarsEditorModel) cyclePaneWidget(dir int) {
	widgets := m.paneLayoutWidgets()
	for i, w := range widgets {
		if w.ID == m.paneActiveWidget {
			next := (i + dir + len(widgets)) % len(widgets)
			m.paneActiveWidget = widgets[next].ID
			return
		}
	}
	if len(widgets) > 0 {
		m.paneActiveWidget = widgets[len(widgets)-1].ID
	}
}

func (m *TabbedVarsEditorModel) Init() tea.Cmd { return m.load() }

// EscapeAction implements tui.EscapeActioner: prompts for unsaved changes if needed.
func (m *TabbedVarsEditorModel) EscapeAction() tea.Cmd {
	if m.hasChanges() {
		return m.promptUnsavedChanges(m.onClose)
	}
	return m.onClose
}

func (m *TabbedVarsEditorModel) hasErrors() bool {
	for _, tab := range m.tabs {
		if tab.editor.HasValidationErrors() {
			return true
		}
	}
	return false
}

// enabledStateForApp computes the tri-state enabled status for the given app
// from the global tab's active (non-pending-delete) lines.
// Returns "active", "disabled", or "absent".
func (m *TabbedVarsEditorModel) enabledStateForApp(appUpper string) string {
	for i := range m.tabs {
		if m.tabs[i].spec.IsGlobal && strings.ToUpper(m.tabs[i].spec.App) == appUpper {
			lines := m.tabs[i].editor.ActiveLines()
			switch {
			case appenv.IsAppEnabledFromLines(appUpper, lines):
				return "active"
			case appenv.IsAppDisabledFromLines(appUpper, lines):
				return "disabled"
			default:
				return "absent"
			}
		}
	}
	return "absent"
}

// addVariable adds key with value to the active tab. A line for key staged
// for deletion comes back with value instead of a second line being added,
// as editing a deleted variable does (see ApplyVarValueMsg).
func (m *TabbedVarsEditorModel) addVariable(key, value string) tea.Cmd {
	ed := &m.tabs[m.activeTab].editor
	if ed.UndeleteVariableByName(key) {
		ed.SetVariableValue(key, value)
	} else {
		ed.AddVariable(key, value)
	}
	return m.checkEnabledChangedForKey(key)
}

// checkEnabledChangedForKey finds the global tab whose APPNAME__ENABLED key
// matches the given varName and calls checkEnabledChanged on it. Used when
// an ENABLED variable is added, set, deleted, or restored, to trigger an
// immediate refresh.
func (m *TabbedVarsEditorModel) checkEnabledChangedForKey(varName string) tea.Cmd {
	upper := strings.ToUpper(varName)
	for i := range m.tabs {
		if !m.tabs[i].spec.IsGlobal || m.tabs[i].spec.App == "" {
			continue
		}
		// Exact match only: APPNAME__ENABLED — vars like APPNAME__FOO__ENABLED are unrelated.
		if upper == strings.ToUpper(m.tabs[i].spec.App)+"__ENABLED" {
			return m.checkEnabledChanged(i)
		}
	}
	return nil
}

// checkEnabledChanged computes the current enabled state for the app on the
// given global tab and, if it differs from lastEnabledState, updates it and
// returns a cmd that dispatches envRefreshMsg{}.
// No-ops for non-global tabs, apps with no name, or apps that are not built-in
// (user-defined apps have no template sections to reorganize).
func (m *TabbedVarsEditorModel) checkEnabledChanged(tabIdx int) tea.Cmd {
	tab := &m.tabs[tabIdx]
	if !tab.spec.IsGlobal || tab.spec.App == "" {
		return nil
	}
	appUpper := strings.ToUpper(tab.spec.App)
	if !appenv.IsAppBuiltIn(appUpper) {
		return nil
	}
	newState := m.enabledStateForApp(appUpper)
	if newState == tab.lastEnabledState {
		return nil
	}
	tab.lastEnabledState = newState
	return func() tea.Msg { return envRefreshMsg{preservePendingDeletes: true} }
}

func (m *TabbedVarsEditorModel) Title() string {
	return m.title
}

func (m *TabbedVarsEditorModel) SetFocused(f bool) {
	m.focused = f
	if f {
		if m.focus == envFocusEditor && len(m.tabs) > 0 {
			m.tabs[m.activeTab].editor.Focus()
		}
	} else {
		if len(m.tabs) > 0 {
			m.tabs[m.activeTab].editor.Blur()
		}
	}
}

func (m *TabbedVarsEditorModel) IsMaximized() bool {
	return true
}

// MinHeight returns the minimum content-area height for the tabbed vars editor.
// Breakdown: outer border(2) + subtitle min(1) + inner editor border(2) + editor min(3) + flat buttons(1) = 9.
// Increases by LargeTitleBarOverhead when large titlebars are enabled.
func (m *TabbedVarsEditorModel) MinHeight() int {
	base := 9
	if displayengine.GetActiveContext().LargeTitleBars {
		base += displayengine.LargeTitleBarOverhead
	}
	return base
}

func (m *TabbedVarsEditorModel) MenuName() string {
	return "tabbed_vars"
}

func (m *TabbedVarsEditorModel) IsDestructive() bool { return true }
func (m *TabbedVarsEditorModel) IsLoading() bool     { return m.loading }

// TextInputFocused implements tui.TextInputFocuser: the editor draws its own
// cursor, so GetInputCursor shows none.
func (m *TabbedVarsEditorModel) TextInputFocused() bool {
	if m.focus != envFocusEditor || m.editorIdle || len(m.tabs) == 0 {
		return false
	}
	return m.paneShown()
}

// GetInputCursor implements tui.InputCursorProvider: the hardware cursor
// position relative to the screen's top-left corner, for AppModel.View().
// It shows none while the editor draws its own cursor (SetVirtualCursor in
// NewTabbedVarsEditorScreen).
func (m *TabbedVarsEditorModel) GetInputCursor() (relX, relY int, shape tea.CursorShape, ok bool) {
	if !m.TextInputFocused() {
		return 0, 0, tea.CursorBar, false
	}
	editor := m.tabs[m.activeTab].editor
	c := editor.Cursor()
	if c == nil {
		return 0, 0, tea.CursorBar, false
	}
	x, y := m.editorOrigin(m.activeTab)
	relX, relY = x-m.dialogOffsetX+c.X, y-m.dialogOffsetY+c.Y
	switch {
	case !editor.IsEditableAtCursor():
		shape = tea.CursorUnderline
	case editor.IsOverwrite():
		shape = tea.CursorBlock
	default:
		shape = tea.CursorBar
	}
	return relX, relY, shape, true
}

// IsDragging returns true if the current editor is dragging a line, a
// scrollbar or a text selection, or the split gutter is being dragged. AppModel's mouse
// router (model_mouse.go) only forwards MouseMotionMsg/MouseReleaseMsg to
// the active screen while this is true -- without gutterDrag included here,
// a gutter drag would start on click but never receive another motion
// event, since those get dropped before reaching Update at all.
func (m *TabbedVarsEditorModel) IsDragging() bool {
	if m.gutterDrag.Dragging {
		return true
	}
	if len(m.tabs) > 0 {
		return m.tabs[m.activeTab].editor.IsDragging()
	}
	return false
}

func (m *TabbedVarsEditorModel) hasChanges() bool {
	for _, tab := range m.tabs {
		// Value-keyed map comparison below can't see position -- a swapped
		// pair of vars produces the identical map -- so a pure reorder needs
		// its own check.
		if tab.editor.HasMovedLines() {
			return true
		}
		currentVars := appenv.ListLiterals(tab.editor.GetContent())
		if len(currentVars) != len(tab.initialVars) {
			return true
		}
		for k, v := range currentVars {
			if initialV, ok := tab.initialVars[k]; !ok || initialV != v {
				return true
			}
		}
	}
	return false
}

func (m *TabbedVarsEditorModel) promptUnsavedChanges(onConfirm tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		return tui.ShowConfirmDialogMsg{
			Title:      "Unsaved Changes",
			Question:   "You have unsaved changes. Do you want to leave without saving?",
			DefaultYes: false,
			OnResult: func(confirmed bool) tea.Cmd {
				if !confirmed {
					return nil
				}
				return onConfirm
			},
		}
	}
}
