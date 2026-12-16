package classic

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/atotto/clipboard"

	"DockSTARTer2/internal/tui/components/sinput"
)

var menuInstanceCounter atomic.Uint64

// MenuItem defines an item in a menu
type MenuItem struct {
	Tag         string  // Display name (first letter used as shortcut)
	Desc        string  // Description text
	Help        string  // Help line text shown when item is selected
	Shortcut    rune    // Keyboard shortcut (usually first letter of Tag)
	Action      tea.Cmd // Command to execute when selected (Enter)
	SpaceAction tea.Cmd // Command to execute when Space is pressed
	// Choices, on a row opening a picker, gives the picker's choices, shown
	// in the row's context menu too.
	Choices func() *PickerChoices
	// ActivateLabel, when set, names the row's activate item in its context
	// menu in place of the generated wording.
	ActivateLabel string

	// Checklist support
	Selectable    bool // Whether this item can be toggled
	Selected      bool // Current selection state
	IsCheckbox    bool // Whether this is a checkbox [ ] / [x]
	IsRadioButton bool // Whether this is a radio button ( ) / (*)
	Checked       bool // Current checkbox/radio state (= "Added" in app-selection)

	// Enabled state (app-selection): separate from Added (Checked)
	// Enabled means APP__ENABLED='true' in .env
	Enabled    bool // Current enabled state
	WasEnabled bool // Enabled state when the screen loaded (for gutter diff)

	// Layout support
	IsSeparator bool // Whether this is a non-selectable header/separator
	// IsCategory, with IsSeparator, makes it a category heading, drawn with
	// a heavy line.
	IsCategory bool

	// Grouped list support (app selection with instances)
	IsGroupHeader     bool   // App name header row; checkbox shows group-enabled state (read-only)
	IsSubItem         bool   // Indented instance row under a group header
	IsAddInstance     bool   // "[+] Add instance…" action row
	IsEditing         bool   // Inline text-input row for new instance name entry
	IsNew             bool   // Newly added this session (not yet saved; used to allow rename)
	Changed           bool   // Has an unapplied change: drawn between changed markers, which take the spaces around its label or value
	SpaceOnly         bool   // A row editing its own value (a list or prompt): its Action runs on Space or a click, never Enter, which goes to the buttons
	IsReferenced      bool   // Has env vars / compose reference but no __ENABLED; locked from rename
	WasAdded          bool   // Whether this item was added (present in .env) when the screen loaded (for gutter diff)
	ShowEnabledGutter bool   // Whether to show the Enabled (E/D) gutter column
	BaseApp           string // Base app name this row belongs to (sub-items / add-instance / editing)

	// Metadata
	IsUserDefined bool              // Whether this is a user-defined app (for coloring)
	IsInvalid     bool              // Whether this item is invalid (e.g. broken theme)
	Locked        bool              // Whether this item is locked by another session
	IsDestructive bool              // Whether this item leads to configuration changes
	Metadata      map[string]string // Optional extra data (e.g. internal app name)
}

// Implement list.Item interface for bubbles/list
func (i MenuItem) FilterValue() string { return i.Tag }
func (i MenuItem) Title() string       { return i.Tag }
func (i MenuItem) Description() string { return i.Desc }

// calculateMaxTagLength returns the maximum visual width of item tags
func calculateMaxTagLength(items []MenuItem) int {
	maxTagLen := 0
	for _, item := range items {
		tagWidth := lipgloss.Width(GetPlainText(item.Tag))
		if tagWidth > maxTagLen {
			maxTagLen = tagWidth
		}
	}
	return maxTagLen
}

// calculateMaxTagAndDescLength returns the maximum visual width of item tags and descriptions
func calculateMaxTagAndDescLength(items []MenuItem) (maxTagLen, maxDescLen int) {
	for _, item := range items {
		tagWidth := lipgloss.Width(GetPlainText(item.Tag))
		descWidth := lipgloss.Width(GetPlainText(item.Desc))
		if tagWidth > maxTagLen {
			maxTagLen = tagWidth
		}
		if descWidth > maxDescLen {
			maxDescLen = descWidth
		}
	}
	return
}

// MenuModel represents a selectable menu
type MenuModel struct {
	id             string // Identifier for zone IDs (may be shared across screens)
	instanceID     string // Globally unique per-instance ID for spinner tick and deferred action messages
	title          string // Menu title
	subtitle       string // Optional subtitle/description shown on-screen
	helpPageTitle  string // Optional title for the description box in the help dialog
	helpPageText   string // Optional description shown only in the help dialog (overrides subtitle)
	helpLegend     string // Optional legend shown in help dialog with title "Legend" (overrides helpPageText)
	helpItemPrefix string // Optional prefix for item titles in help dialog, e.g. "App", "Option", "Theme"
	items          []MenuItem
	// ownActivateItem: the context menu function supplies the row's
	// activate item (SetOwnActivateItem).
	ownActivateItem bool
	cursor          int // Current selection
	width           int
	height          int

	// Focus state
	focused      bool
	focusedItem  FocusItem      // Which element has focus
	activeColumn CheckboxColumn // Which checkbox column has focus

	// listFocusOverride keeps list-item/column selection highlighting visible
	// even when focused is false (e.g. a lightweight dialog like a message box
	// is on top) -- unlike focused, it does NOT affect title-bar focus
	// indicators (▸Title◂), which should still reflect that focus has moved
	// to the dialog. Set via SetListFocusOverride.
	listFocusOverride bool

	// Sub-menu mode (for consolidated screens)
	subMenuMode  bool
	focusedSub   bool // If false, use normal borders. If true, use thick borders.
	frameFocused bool // Draw the border focused although the list isn't (see SetFrameFocused)
	disabled     bool // When true, renders title with TitleSubMenuDisabled style.

	// submenuWidgets opts a submenu-mode menu into rendering its own title
	// bar widgets (via ConfigureWidgets) on its border -- off by default so
	// every other existing submenu (the vast majority never call
	// SetSubmenuWidgetsEnabled) keeps rendering exactly as before. See
	// SetSubmenuWidgetsEnabled.
	submenuWidgets bool

	// Bubbles list model
	list        list.Model
	maximized   bool // Whether to maximize the dialog to fill available space
	showButtons bool // Whether to show any buttons (default true)

	// sectionLineBackgrounds is set by viewWithSections (0-based line index
	// within the joined content -> that section's own background) for any
	// content section implementing SectionBackgrounder, and consumed by the
	// very next renderBorderWithTitle call, which passes it to
	// renderBorderedBoxCtxImpl so a section styled against a different
	// background than the dialog (e.g. ProgramBox's console viewport) keeps
	// it through RenderBorderedBoxCtx's per-line reprocessing instead of
	// every line uniformly getting ctx.ContentBackground. nil otherwise
	// (the overwhelmingly common case), leaving that per-line behavior
	// unchanged.
	sectionLineBackgrounds map[int]lipgloss.Style

	// ownBackground, when set (via SetSectionOwnBackground), makes this
	// MenuModel report itself as a SectionBackgrounder when used as a
	// content section -- see sectionLineBackgrounds above.
	ownBackground *lipgloss.Style

	// suppressChildProcessingMark disables updateSection's "mark my own
	// first button processing when a content section's item starts an
	// in-flight action" mirroring (see updateSection's doc comment). Default
	// off, matching the existing behavior everywhere it was already relied
	// on (a simple single-list dialog where an item click IS conceptually
	// "press Select") -- opt in for a multi-section dialog with its own
	// unrelated, real buttons (e.g. Appearance Settings' Apply/Reset/Back/
	// Exit), where an unrelated nested item's action has no business
	// visually activating them.
	suppressChildProcessingMark bool

	// Key override actions
	escAction   tea.Cmd
	enterAction tea.Cmd
	spaceAction tea.Cmd

	// Checkbox mode (for app selection)
	checkboxMode bool
	groupedMode  bool // Grouped hierarchical mode (app selection with instances)
	flowMode     bool // Whether to layout items horizontally instead of vertically
	FlowColumns  int  // When > 1, render as N balanced vertical columns
	MaxFlowRows  int  // When > 0, cap visible rows (enables scrolling in flow/column mode)

	// Dialog positioning
	isDialog bool // True when used as a modal dialog — raises hit-region Z priority above screen regions

	// Unified layout (deterministic sizing)
	Layout DialogLayout

	dialogType DialogType

	// Variable height support (for dynamic word wrapping)
	variableHeight  bool                                      // Allow list to expand naturally up to layout limits
	Interceptor     func(tea.Msg, *MenuModel) (tea.Cmd, bool) // Optional custom message handler
	ContentRenderer func(contentWidth int) string             // Optional: replaces list content in viewSubMenu
	textInput       bool                                      // A text input section (see NewSinputSection): typed keys go to it
	onSubFocused    func() tea.Cmd                            // Optional: called when section gains sub-focus

	// wantsAllMessages opts this section into updateSections' catch-all
	// fallback (see WantsAllMessages) -- unlike WantsHorizontalKeys, this is
	// NOT derived from contentRenderer != nil, since sinput sections declare
	// their message needs exhaustively via explicit case types already
	// present in updateSections and must not additionally opt in here. Set
	// only via SetWantsAllMessages.
	wantsAllMessages bool

	// SectionHeightOverride, when set, is a caller-supplied fixed-height
	// formula checked before SectionHeight's generic contentRenderer
	// default -- e.g. a header section whose height depends on dynamic
	// content (subtitle/task-list/progress-bar) rather than a single line.
	SectionHeightOverride func(width int) int

	// OnResize, when set, is called at the end of SetSize with this
	// section's own final (post-border-inset) content dimensions -- for a
	// section whose contentRenderer wraps an inner widget that needs its
	// own explicit resize (e.g. a streaming viewport recalculating wrapped
	// line layout), not just a re-render at the new width.
	OnResize func(width, height int)

	// borderless, combined with contentRenderer != nil, skips viewSubMenu's
	// outer bordered-box wrap entirely -- for a contentRenderer section that
	// renders fully self-contained content (optionally with its own inner
	// border), e.g. a header or streaming-viewport section. Generalizes the
	// bypass plainText already gets, for content beyond a single text line.
	// Set only via SetBorderless.
	borderless bool

	// borderScroll and borderScrollOffset, set via SetParentBorderScrollbar,
	// hand this borderless section's scrollbar to the bordered submenu it's
	// a content section of, which draws it on its own right border.
	borderScroll       *Scrollbar
	borderScrollOffset func() int

	// lastBoxWidth is the width viewSubMenu last drew this submenu's box at:
	// m.width, or more when its title grew the box. Its scrollbar is on that
	// box's right border.
	lastBoxWidth int

	// titleControlStep holds how far each title control's label is shortened
	// (titleControlFull..titleControlKey), set by renderBorderWithTitle so
	// the title fits the box; hit regions use it too. Nil means all full.
	titleControlStep []int
	cutTitle         bool // renderBorderWithTitle's last resort: cut the title to the box (see TitleBarState.FixedWidth)

	// nonFocusable excludes this section from Tab-cycled focus even though
	// it isn't the plain-text kind (which is non-focusable by default) --
	// e.g. a header section with no interactive content of its own. Set
	// only via SetNonFocusable.
	nonFocusable bool

	// isPlainTextKind marks this MenuModel as the "plain text" Content kind
	// (set only via NewPlainTextSection) -- a borderless, non-focusable
	// single line of theme-styled text instead of a list, used e.g. for a
	// dialog's subtitle expressed as its own content section. Kept separate
	// from plainText being non-empty so a plain-text section constructed
	// with "" (a subtitle set later, e.g. ProgramBoxModel's
	// SetProgramBoxHeaderMsg) still renders as zero-height/borderless
	// instead of falling through to viewSubMenu's bordered list rendering.
	isPlainTextKind bool
	// plainText holds the plain-text kind's current line of text.
	plainText string
	// plainTextThemeTag wraps plainText for RenderThemeText -- "{{|Subtitle|}}"
	// for menu subtitles (default), "" for dialog question/body text that
	// should inherit the surrounding Dialog style unstyled.
	plainTextThemeTag string
	// plainTextVPad adds this many blank lines above and below the text --
	// used by confirm-style dialogs to vertically center the question over
	// the button row without a border.
	plainTextVPad int

	// bottomBorderLabel, when non-empty, is injected into this section's
	// bottom border line (e.g. an INS/OVR mode indicator on a bordered
	// sinput section) via BuildLabeledBottomBorderCtx. Set via
	// SetBottomBorderLabel.
	bottomBorderLabel string
	// bottomBorderRightLabel is shown at the right end of the bottom border
	// (it may carry its own styling), cut to fit beside bottomBorderLabel.
	// Set via SetBottomBorderRightLabel.
	bottomBorderRightLabel string

	// borderStyle overrides the corner/edge shape of this section's outer
	// bordered box independent of dialogType. Zero value (BorderStyleAuto)
	// means "let dialogType decide" (DialogTypeConfirm implies angled,
	// everything else is square) -- the pre-existing behavior. Set via
	// SetBorderStyle.
	borderStyle BorderStyle

	// Memoization for expensive rendering
	lastView         string
	cacheValid       bool   // Indicates if lastView is up-to-date with current state
	lastStateVersion int    // renderVersion snapshot when lastView was saved
	lastViewStamp    string // viewStamp when lastView was saved
	pendingViewStamp string // viewStamp at the start of the draw in progress

	// Memoization specifically for the variable-height list (separated to avoid border recursion loops)
	lastListView string

	// header is a section drawn inside a submenu's border above its list
	// (see SetHeader), or below it sharing the border when headerBottom
	// (see SetFooter); lastHeaderView is its last drawing, to redraw this
	// menu when it changes. footerY is the footer's row within the last
	// drawing.
	header         Content
	headerBottom   bool
	lastHeaderView string
	footerY        int
	// footerBottomY is the row of the footer's bottom edge in the last
	// drawing.
	footerBottomY int
	// lastStyleGen, lastScope, and lastViewportHeight complete
	// renderVariableHeightList's memo key (see recordListMemo).
	lastStyleGen       uint64
	lastScope          string
	lastViewportHeight int

	// rowCache holds list rows' renderings by content (see
	// renderVariableHeightList), valid while rowCacheStamp matches; off
	// when rowCacheOff (see SetRowCache).
	rowCache      map[string]cachedRow
	rowCacheStamp string
	rowCacheOff   bool

	// minTagWidth is the narrowest the label column gets (see
	// SetMinTagWidth).
	minTagWidth int

	// checkboxColumn keeps a blank checkbox-width column before the tag of rows
	// without a checkbox (see SetCheckboxColumn).
	checkboxColumn bool

	// savedRadio is the saved radio row's index plus one, 0 for none (see
	// SetSavedRadio).
	savedRadio int
	// savedReset gives the picker a Reset checking the saved row (see
	// AddSavedReset).
	savedReset bool
	// disabledEnterFallback is the button Enter presses while the Select
	// button is disabled (see SetDisabledEnterFallback); "" for none.
	disabledEnterFallback string
	// onFallbackForSelect is set while button focus sits on the fallback
	// with the Select button disabled (see settleButtonFocus).
	onFallbackForSelect bool

	// titleChanged, when set, reports whether the title should carry the
	// changed marker (see SetTitleChanged).
	titleChanged func() bool

	// titleControls are drawn at the right end of the title bar (see
	// SetTitleControls).
	titleControls []TitleControl

	// frameTitle, when set, is an enclosing frame's title drawn in place of
	// this menu's own (see SetFrameTitle).
	frameTitle *FrameTitle
	// titleIcons are drawn at the right of the title (see SetTitleIcons).
	titleIcons func() []WidgetDef
	// footerBar is drawn in the bottom border (see SetFooterBar);
	// footerBarRegions and footerBarY place its last drawing.
	footerBar        *FooterBar
	footerBarRegions []footerBarRegion
	footerBarY       int
	// darkBorder draws every edge in the Border2 style (see SetDarkBorder).
	darkBorder bool
	// inputControls are drawn at the right of an input section's row (see
	// SetInputControls); inputPrompt is its prompt (see SetInputPrompt), or
	// inputPromptMarkup its prompt as styled markup when set (see
	// SetInputPromptMarkup).
	inputControls     func() []TitleControl
	inputPrompt       string
	inputPromptMarkup string
	// inputTextColumn, when set, is the column inside the box where an input
	// section's text starts (see SetInputTextColumn); inputPromptCol is the
	// column its prompt was last drawn at.
	inputTextColumn int
	inputPromptCol  int
	// inputField is an input section's field (see NewSinputSection);
	// inputHelp is its text region's help (see SetInputHelp).
	inputField *sinput.Model
	inputHelp  *HelpContext
	// inputIdle marks an input section focused but not editing (see
	// SetInputEditing); insOvrLabel draws its INS/OVR mode in its bottom
	// border while editing (see SetInsOvrLabel).
	inputIdle   bool
	insOvrLabel bool

	lastWidth       int
	lastHeight      int
	lastIndex       int
	lastFilter      string
	lastActive      bool
	lastListActive  bool
	lastLineChars   bool
	lastVersion     int
	lastColumn      CheckboxColumn
	lastHitRegions  []HitRegion                                   // Cache for variable height hit regions
	ExtraHitRegions func(offsetX, offsetY, baseZ int) []HitRegion // Optional: extra hit regions injected by section helpers
	ViewStartY      int                                           // Persistent scroll offset for variable height lists
	lastViewStartY  int                                           // Previous scroll offset for memoization check
	lastScrollTotal int                                           // Total content height from last renderVariableHeightList (for scrollbar)
	lastFlowRows    int                                           // Total wrapped rows from last GetFlowHeight (FlowColumns<2 wrap mode, for scrollbar -- mirrors lastScrollTotal)
	lastFlowWidth   int                                           // Content width from the last SetSize call, reused by cursor-follow/clamp logic in Update (wrap-mode row math needs the same width GetFlowHeight/renderFlowContent used)

	// lastItemHeights/lastItemMappings mirror the itemHeights/itemMappings
	// arrays computed by the last renderVariableHeightList pass -- rendered
	// row height per visible row, and which m.items index (or, for a group's
	// synthetic border row, that index with vIdxBorderFlag set) each one
	// corresponds to. Read by RowOffsetForIndex/IndexForRowOffset.
	lastItemHeights  []int
	lastItemMappings []int

	renderVersion       int // Incremented on item changes to invalidate list cache and top-level view cache
	showLockGutter      bool
	noLeftMargin        bool
	tabEntersButtons    bool // Tab/Shift-Tab wrap into the button row at the end of the section cycle; off by default (Left/Right always reach buttons regardless)
	statusGutterWidth   int
	activityGutterWidth int
	itemPaddingWidth    int    // Optional padding after getters
	changeMarks         bool   // keep changed marker columns (see SetChangeMarks)
	menuName            string // Name used for --menu or -M to return to this screen
	connType            string // "local", "ssh", or "web"
	externalLock        bool   // Whether destructive items are locked by an external session (persists across SetItems)
	commandLock         bool   // Whether destructive items are locked by a running panel command

	// Content sections: sub-menus (or ContentRows of sub-menus) rendered
	// stacked inside the outer border. When present, replaces the standard
	// list+inner-border rendering.
	contentSections []Content
	focusedSection  int // index into contentSections; -1 = buttons focused

	// SectionHelp is help text shown in the helpline when this section has
	// no items of its own (e.g. a sinput section) but should still describe
	// itself when focused. See HelpText.
	SectionHelp string

	// Optional hook to enrich the ItemText shown in the help dialog for a menu item.
	// If set, called by showContextMenu (right-click Help) and HelpContext.
	// Return ("", "") to keep the default item.Help text.
	itemHelpFunc func(item MenuItem) (itemTitle, itemText string)

	// itemLabelFunc, if set, names what a row's context menu and help are
	// about as things stand, e.g. the focused checkbox's action; "" keeps
	// the tag.
	itemLabelFunc func(item MenuItem) string

	// Scrollbar component
	Scroll Scrollbar

	contextMenuFunc func(idx int) []ContextMenuItem // hook for screen-specific operations

	// Optional hook to provide markdown documentation for a menu item.
	// If set, called by HelpContext to populate docMarkdown and docAppName.
	itemDocFunc func(item MenuItem) (docMarkdown, docAppName string)

	// Title bar widget focus (keyboard navigation of ? and × widgets)
	TitleBarFocus

	// loadingText, when non-empty, replaces the list area with a centered spinner + message.
	// titleSpinner drives this list-item/loading spinner only — the button
	// spinner is owned by btnRow.
	loadingText  string
	titleSpinner TitleSpinner

	// titleSpinnerIndicator, when set, overrides the title-bar spinner
	// indicators independent of loadingText -- e.g. a wrapper (like
	// ProgramBoxModel) that owns its own task-running spinner state and
	// wants it reflected in this outer MenuModel's title bar without
	// triggering loadingText's full content-area replacement.
	titleSpinnerIndicator func() (left, right string)

	// processingItemIdx is the index of the menu item currently being activated (-1 = none).
	// Shows a spinner indicator while the triggered action is in flight.
	processingItemIdx int
	// processingColumn is the App Select column the processing item spins
	// in: a checkbox's, or ColName for the name's.
	processingColumn CheckboxColumn

	// Slice-based button system. Replaces any legacy configuration.
	// Use SetButtons() to set; focusedBtnIndex tracks which button in the slice is focused.
	// btnRow owns button processing/spinner state; kept in sync by SetButtons.
	buttons         []ButtonDef
	focusedBtnIndex int
	btnRow          *ButtonRow
}

// ButtonDef defines a single button in a dialog's button row.
// Use SetButtons to configure the button row.
type ButtonDef struct {
	Label  string
	ZoneID string         // used for hit regions and processingBtnID tracking
	Action func() tea.Msg // nil = no action (button is inert)
	Locked bool           // show lock marker
	// Disabled, when it returns true, draws the button disabled (see
	// ButtonSpec.Disabled); it can't be pressed (ButtonRow.SetProcessing)
	// or focused. Checked each time, so it follows changes.
	Disabled func() bool
	Help     string // helpline text
}

// TitleBarFocusable is implemented by models whose title bar can receive keyboard focus.
type TitleBarFocusable interface {
	FocusTitleBar()
	BlurTitleBar()
	TitleBarFocused() bool
}

// PaneTitleBarFocusable is an optional refinement of TitleBarFocusable for
// screens with their own nested border widgets below the dialog's own title
// bar (e.g. the tabbed vars editor's per-pane layout icons). The global
// FocusPanelTitle key (F9/Ctrl+T) tries CyclePaneTitleFocus first: content ->
// pane border (only if it has any widgets) -> dialog border -> content.
// Returns true if handled at the pane level; false to fall through to the
// plain dialog-level toggle.
type PaneTitleBarFocusable interface {
	TitleBarFocusable
	CyclePaneTitleFocus() bool
}

// FocusTitleBar overrides the embedded TitleBarFocus method to also clear
// button-row focus (so a button doesn't stay visually "active" while the
// title bar is also focused) and invalidate the render cache — callers may
// invoke this from outside MenuModel.Update() (e.g. the global Ctrl+T
// handler), which doesn't go through Update()'s own cache invalidation.
func (m *MenuModel) FocusTitleBar() {
	m.TitleBarFocus.FocusTitleBar()
	m.focusedItem = FocusList
	m.InvalidateCache()
}

// BlurTitleBar overrides the embedded TitleBarFocus method to also
// invalidate the render cache for the same reason as FocusTitleBar.
func (m *MenuModel) BlurTitleBar() {
	m.TitleBarFocus.BlurTitleBar()
	m.InvalidateCache()
}

// applyItemLocks sets the Locked flag on all destructive items based on the
// current externalLock and commandLock states (either source locks the item).
func (m *MenuModel) applyItemLocks() {
	locked := m.externalLock || m.commandLock
	changed := false
	for i, item := range m.items {
		if item.IsDestructive && item.Locked != locked {
			item.Locked = locked
			m.items[i] = item
			changed = true
		}
	}
	items := m.list.Items()
	for i, it := range items {
		if item, ok := it.(MenuItem); ok {
			if item.IsDestructive && item.Locked != locked {
				item.Locked = locked
				items[i] = item
			}
		}
	}
	if changed {
		m.list.SetItems(items)
		m.renderVersion++
		m.cacheValid = false
	}
}

// SetLockedByOthers updates the Locked status of all destructive menu items.
func (m *MenuModel) SetLockedByOthers(locked bool) {
	m.externalLock = locked
	m.applyItemLocks()

	// Propagate to sub-menus
	for _, sub := range m.contentSections {
		sub.SetLockedByOthers(locked)
	}
}

// ScrollDoneMsg is sent after a wheel scroll is processed to clear the scrollPending flag.
// Exported so wrapper screens (e.g. DisplayOptionsScreen) can forward it to inner menus.
type ScrollDoneMsg struct{ ID string }

// scrollDoneCmd returns a zero-delay Cmd that emits ScrollDoneMsg for the given menu ID.
func scrollDoneCmd(id string) tea.Cmd {
	return func() tea.Msg { return ScrollDoneMsg{ID: id} }
}

// ScrollPending reports whether a scroll event is currently queued but not yet rendered.
func (m *MenuModel) ScrollPending() bool { return m.Scroll.Pending }

// MarkScrollPending sets the scrollPending flag and returns a Cmd that will clear it
// after the next render cycle. Call this in interceptors after processing a wheel event.
func (m *MenuModel) MarkScrollPending() tea.Cmd {
	m.Scroll.Pending = true
	return scrollDoneCmd(m.id)
}

// IsDragging reports whether the menu is currently processing a
// drag: a scrollbar thumb, or an input section's text selection. AppModel
// uses this to give the active screen drag priority (model_mouse.go) --
// mouse motion/release during a drag would otherwise never reach Update().
// Recurses into content sections: a plain *MenuModel container has no
// scrollbar or input of its own, so the drag is happening in a nested
// section instead.
func (m *MenuModel) IsDragging() bool {
	if m.Scroll.Drag.Dragging || (m.inputField != nil && m.inputField.IsSelecting()) {
		return true
	}
	for _, sec := range m.contentSections {
		if d, ok := sec.(interface{ IsDragging() bool }); ok && d.IsDragging() {
			return true
		}
	}
	return false
}

// ScrollTotal returns the total scrollable units (lines or items).
func (m *MenuModel) ScrollTotal() int {
	if m.variableHeight {
		return m.lastScrollTotal
	}
	if m.FlowColumns >= 2 && m.MaxFlowRows > 0 {
		// Return total rows (not items) for column scroll.
		n := 0
		for _, item := range m.items {
			if !item.IsSeparator {
				n++
			}
		}
		return (n + m.FlowColumns - 1) / m.FlowColumns
	}
	if m.flowMode && m.FlowColumns < 2 && m.MaxFlowRows > 0 {
		// Wrap-mode flow (dynamic row breaks, not a fixed grid) -- row count
		// isn't derivable from item count alone, so use the total GetFlowHeight
		// cached on its last call (mirrors lastScrollTotal's own memoization).
		return m.lastFlowRows
	}
	return len(m.items)
}

// FocusItem represents which UI element has focus
type FocusItem int

const (
	FocusList FocusItem = iota
	FocusSelectBtn
	FocusBackBtn
	FocusExitBtn
	// FocusBtn is a generic "one of the buttons[] slice has focus" alias.
	// The specific button is identified by focusedBtnIndex.
	// It is intentionally equal to FocusSelectBtn so that code that checks
	// focusedItem == FocusSelectBtn continues to detect button focus correctly.
	FocusBtn = FocusSelectBtn
)

// CheckboxColumn represents which column (Add, Enable, Expand, or Name) has focus in a row
type CheckboxColumn int

const (
	ColAdd CheckboxColumn = iota
	ColEnable
	ColExpand
	ColName
)

// App Select column headers, with a focus indicator on each side, each
// centered over its 3-wide checkbox. ColAddLabel must be 3 wide; a wider
// ColEnableLabel widens the space around its checkbox.
const (
	ColAddLabel    = "Add"
	ColEnableLabel = "Enable"
	// aeColumnGap is the space between the Add and Enable checkboxes: Add's
	// closing indicator, a border dash, Enable's opening indicator, and the
	// part of ColEnableLabel left of its checkbox.
	aeColumnGap = 3 + (len(ColEnableLabel)-3)/2
	// aeEnableTrail is the part of ColEnableLabel right of its checkbox,
	// kept clear so the expand column and instance names start after it.
	aeEnableTrail = len(ColEnableLabel) - 3 - (len(ColEnableLabel)-3)/2
	// aeAddLead is the column before the Add checkbox, under its label's
	// opening indicator, holding the focused Add checkbox's menu bracket.
	aeAddLead = 1
	// aeRowPrefixWidth is an App Select row's width before the app name:
	// lead(1) + cbAdd(3) + gap + cbEnabled(3) + trail + cbExpand(3) + sp(1).
	aeRowPrefixWidth = aeAddLead + 3 + aeColumnGap + 3 + aeEnableTrail + 3 + 1
)

// SetContextMenuFunc sets the callback that provides custom context menu items for this menu
func (m *MenuModel) SetContextMenuFunc(f func(idx int) []ContextMenuItem) {
	m.contextMenuFunc = f
}

// checkedChoice returns the checked item's index when items is a pick-one
// list: every row other than separators and unselectable headers is a radio
// button.
func checkedChoice(items []MenuItem) (int, bool) {
	checked := -1
	for i, it := range items {
		switch {
		case it.IsSeparator:
		case it.IsRadioButton:
			if it.Checked && checked < 0 {
				checked = i
			}
		case it.Selectable:
			return 0, false
		}
	}
	return checked, checked >= 0
}

// NewMenuModel creates a new menu model
func NewMenuModel(id, title, subtitle string, items []MenuItem) *MenuModel {
	// Set default shortcuts from first letter of Tag
	for i := range items {
		if items[i].Shortcut == 0 && len(items[i].Tag) > 0 {
			items[i].Shortcut = []rune(items[i].Tag)[0]
		}
	}

	// A new menu opens at the top, or a pick-one list on its checked item.
	// Going back to a dialog keeps its cursor, as the dialog itself is kept.
	cursor := 0
	if idx, ok := checkedChoice(items); ok {
		cursor = idx
	}

	// Convert MenuItems to list.Items
	listItems := make([]list.Item, len(items))
	for i, item := range items {
		listItems[i] = item
	}

	// Calculate max tag and desc length for sizing
	maxTagLen, maxDescLen := calculateMaxTagAndDescLength(items)

	// Seed width for list.New only -- calculateLayout (via the SetSize every
	// dialog-display path calls before first render) always recomputes and
	// overwrites this, so it doesn't need to be exact (e.g. no radio/checkbox
	// glyph accounting here; see calculateLayout for the authoritative width).
	initialWidth := maxTagLen + 2 + maxDescLen + 2

	// Create bubbles list

	// Size based on actual number of items for dynamic sizing
	delegate := menuItemDelegate{menuID: id, maxTagLen: maxTagLen, focused: true}

	// Calculate height
	itemHeight := delegate.Height()
	spacing := delegate.Spacing()
	totalItemHeight := len(items) * itemHeight
	if len(items) > 1 && spacing > 0 {
		totalItemHeight += (len(items) - 1) * spacing
	}
	initialHeight := totalItemHeight

	l := list.New(listItems, delegate, initialWidth, initialHeight)
	// Don't set l.Title - we render title in border instead
	l.SetShowTitle(false) // Disable list's built-in title rendering
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)
	l.SetShowHelp(false)
	l.SetShowPagination(false) // Disable pagination indicators

	// Set list background to match dialog background (not black!)
	styles := GetStyles()
	dialogBg := styles.Dialog.GetBackground()
	l.Styles.NoItems = l.Styles.NoItems.Background(dialogBg)
	l.Styles.PaginationStyle = l.Styles.PaginationStyle.Background(dialogBg)
	l.Styles.HelpStyle = l.Styles.HelpStyle.Background(dialogBg)

	// Set initial cursor position
	if cursor > 0 && cursor < len(items) {
		l.Select(cursor)
	}

	return &MenuModel{
		id:                  id,
		instanceID:          fmt.Sprintf("%s#%d", id, menuInstanceCounter.Add(1)),
		title:               title,
		subtitle:            subtitle,
		items:               items,
		cursor:              cursor,
		connType:            "local", // default
		focused:             true,
		focusedItem:         FocusBtn,
		activeColumn:        ColAdd,
		list:                l,
		showButtons:         false,
		Scroll:              Scrollbar{ID: id},
		showLockGutter:      true,
		activityGutterWidth: 0,
		itemPaddingWidth:    1, // Default 1 char padding after marker gutter
		processingItemIdx:   -1,
		processingColumn:    ColName,
		btnRow:              NewButtonRow(nil),
	}
}

// SetConnType updates the connection type for the menu.
func (m *MenuModel) SetConnType(connType string) {
	m.connType = connType
}

// SetChangeMarks makes the list show its rows' changed markers, in columns
// kept around each row, so marking a row or bracketing it moves nothing. A
// list that doesn't mark changes shows none.
func (m *MenuModel) SetChangeMarks(on bool) {
	m.changeMarks = on
	m.InvalidateCache()
}

// marksChanges reports whether the list shows changed markers (see
// SetChangeMarks); a list with a saved radio row always does.
func (m *MenuModel) marksChanges() bool { return m.changeMarks }

// SetItemPaddingWidth sets the optional padding width after the gutters.
func (m *MenuModel) SetItemPaddingWidth(width int) {
	m.itemPaddingWidth = width
	m.renderVersion++
}

// SetShowLockGutter enables or disables the lock indicator gutter.
func (m *MenuModel) SetShowLockGutter(show bool) {
	m.showLockGutter = show
	m.renderVersion++
}

// SetSuppressChildProcessingMark disables updateSection's "mark my own
// first button processing too" mirroring for a content section's in-flight
// item action -- see the field's doc comment for when to use this.
func (m *MenuModel) SetSuppressChildProcessingMark(suppress bool) {
	m.suppressChildProcessingMark = suppress
}

// SetNoLeftMargin removes the ContentSideMargin left indent from the list in subMenuMode.
// Use when the gutter should sit flush against the sub-panel's left border.
func (m *MenuModel) SetNoLeftMargin(v bool) {
	m.noLeftMargin = v
	m.renderVersion++
}

// SetTabEntersButtons controls whether Tab/Shift-Tab wrap into the button row
// at the end of the content-section cycle. Off by default: Enter already
// activates the dual-focused button from any section, and Left/Right always
// reach every button regardless of this setting, so most dialogs don't need
// Tab as a third path there.
func (m *MenuModel) SetTabEntersButtons(v bool) {
	m.tabEntersButtons = v
}

// Title returns the menu title
func (m *MenuModel) Title() string {
	return m.title
}

// Subtitle returns the menu subtitle
func (m *MenuModel) Subtitle() string {
	return m.subtitle
}

// shownSubtitle returns the subtitle as drawn, its key names as hints show
// them (see KeyHints.Text).
func (m *MenuModel) shownSubtitle() string {
	return KeyHintsFor(m.connType).Text(m.subtitle)
}

// SetTitle sets the menu title
func (m *MenuModel) SetTitle(title string) { m.title = title }

// SetHelpPageText sets a description shown only in the help dialog, overriding the subtitle there.
func (m *MenuModel) SetHelpPageText(text string) { m.helpPageText = text }

// SetHelpPageTitle sets a title for the description box shown in the help dialog.
func (m *MenuModel) SetHelpPageTitle(title string) { m.helpPageTitle = title }

// SetHelpLegend sets a legend shown in the help dialog with the title "Legend".
// When set, it takes precedence over helpPageText for both F1 and context-menu Help.
func (m *MenuModel) SetHelpLegend(text string) { m.helpLegend = text }

// SetHelpItemPrefix sets a prefix prepended to item titles in the help dialog, e.g. "App", "Option", "Theme".
func (m *MenuModel) SetHelpItemPrefix(prefix string) { m.helpItemPrefix = prefix }

// SetItemHelpFunc sets an optional callback that enriches the ItemTitle and ItemText shown in
// the help dialog for a focused menu item. Used by showContextMenu (right-click Help) and
// HelpContext. Return ("", "") to keep the default item.Help text.
func (m *MenuModel) SetItemHelpFunc(f func(item MenuItem) (itemTitle, itemText string)) {
	m.itemHelpFunc = f
}

// SetItemLabelFunc sets the hook naming what a row's context menu and help
// are about as things stand, e.g. the focused checkbox's action, in place
// of its tag and the help prefix. Return "" to keep them.
func (m *MenuModel) SetItemLabelFunc(f func(item MenuItem) string) { m.itemLabelFunc = f }

// itemLabel is what row idx's context menu and help are about: the label
// hook's name for it, or "".
func (m *MenuModel) itemLabel(idx int) string {
	if m.itemLabelFunc == nil || idx < 0 || idx >= len(m.items) {
		return ""
	}
	return m.itemLabelFunc(m.items[idx])
}

// SetItemDocFunc sets the hook for providing markdown documentation in the help dialog.
func (m *MenuModel) SetItemDocFunc(f func(item MenuItem) (docMarkdown, docAppName string)) {
	m.itemDocFunc = f
}

// ID returns the unique identifier for this menu
func (m *MenuModel) ID() string { return m.id }

// IsVariableHeight reports whether this menu expands to fill available space
// when used as a content section, rather than having a fixed intrinsic
// height. Part of the Content interface.
func (m *MenuModel) IsVariableHeight() bool { return m.variableHeight }

// ScrollID returns the ID of this menu's own scrollbar, for ScrollDoneMsg
// routing. Part of the Content interface.
func (m *MenuModel) ScrollID() string { return m.Scroll.ID }

// RowOffsetForIndex returns the rendered row position of the item at idx
// within m.items -- NOT the same as idx itself whenever a variable-height
// row appears before it. Two things can make a row taller than 1: a normal
// item's description word-wrapping to multiple lines (variable-height
// lists), and an expanded instance group's synthetic top/bottom border rows
// (see renderSubListSequence), which have no entry in m.items at all.
//
// Reads lastItemHeights/lastItemMappings, the exact per-row heights the
// last real render pass computed, rather than re-deriving wrap widths
// independently -- that formula depends on several width/gutter/tag-length
// values only the render pass assembles.
func (m *MenuModel) RowOffsetForIndex(idx int) int {
	if idx < 0 {
		idx = 0
	}
	if len(m.lastItemMappings) == 0 || len(m.lastItemHeights) != len(m.lastItemMappings) {
		// No render has happened yet to populate the cache -- 1 row per item
		// is the best available guess.
		return idx
	}
	row := 0
	for k, mapped := range m.lastItemMappings {
		if (mapped &^ vIdxBorderFlag) >= idx {
			break
		}
		row += m.lastItemHeights[k]
	}
	return row
}

// IndexForRowOffset is RowOffsetForIndex's inverse: given a rendered row,
// returns the m.items index of whichever item occupies (or, for a
// multi-line wrapped row, starts at or spans) that row. If the row falls on
// an expanded group's synthetic border (see RowOffsetForIndex), returns the
// nearest real item instead, since a border row has none of its own.
func (m *MenuModel) IndexForRowOffset(row int) int {
	if row < 0 {
		row = 0
	}
	if len(m.lastItemMappings) == 0 || len(m.lastItemHeights) != len(m.lastItemMappings) {
		return row
	}
	acc := 0
	lastReal := -1
	for k, mapped := range m.lastItemMappings {
		h := m.lastItemHeights[k]
		if row < acc+h {
			if mapped&vIdxBorderFlag != 0 {
				if lastReal >= 0 {
					return lastReal
				}
				return mapped &^ vIdxBorderFlag
			}
			return mapped
		}
		if mapped&vIdxBorderFlag == 0 {
			lastReal = mapped
		}
		acc += h
	}
	if lastReal >= 0 {
		return lastReal
	}
	return len(m.items) - 1
}

// MatchesID reports whether msgID belongs to this menu (hit-region IDs like
// "item-{id}-{index}" contain the section's own id as a substring). Part of
// the Content interface.
func (m *MenuModel) MatchesID(msgID string) bool {
	return strings.Contains(msgID, m.id)
}

// WantsHorizontalKeys reports true when this menu has a contentRenderer (the
// sinput text-input kind), which consumes Left/Right itself for cursor
// movement via its own interceptor. Part of the Content interface.
// IsTextInput reports whether this is a text input section.
func (m *MenuModel) IsTextInput() bool { return m.textInput }

func (m *MenuModel) WantsHorizontalKeys() bool {
	return m.ContentRenderer != nil
}

// WantsAllMessages reports whether updateSections' catch-all should forward
// otherwise-unhandled message types to this section. Part of the Content
// interface. See SetWantsAllMessages.
func (m *MenuModel) WantsAllMessages() bool {
	return m.wantsAllMessages
}

// SetWantsAllMessages opts this section into updateSections' catch-all
// fallback for message types none of its explicit cases match.
func (m *MenuModel) SetWantsAllMessages(v bool) {
	m.wantsAllMessages = v
}

// Focusable reports false for the plain-text kind (a read-only display line
// with nothing to interact with) and any section explicitly marked
// non-focusable via SetNonFocusable; every other kind can receive Tab focus.
// Part of the Content interface.
func (m *MenuModel) Focusable() bool {
	return !m.isPlainTextKind && !m.nonFocusable && !m.disabled
}

// SetFrameFocused draws this submenu's border as focused, as when a section
// inside it (see SetHeader) holds focus, without making its list active.
func (m *MenuModel) SetFrameFocused(v bool) {
	if m.frameFocused != v {
		m.frameFocused = v
		m.InvalidateCache()
	}
}

// SetHeader draws section inside this submenu's border above its list, like
// a subtitle: the list, and its scrollbar, start below it. The caller routes
// focus and messages to it (see HeaderedList).
func (m *MenuModel) SetHeader(section Content) {
	m.header, m.headerBottom = section, false
	m.lastHeaderView = ""
	m.InvalidateCache()
}

// SetFooter draws section, a bordered box as wide as this submenu, in place
// of the submenu's bottom border: the two share their side edges, and the
// footer's top edge divides it from the list. The caller routes focus and
// messages to it (see NewFooteredList).
func (m *MenuModel) SetFooter(section Content) {
	m.header, m.headerBottom = section, true
	m.lastHeaderView = ""
	m.InvalidateCache()
}

// headerHeight returns how many rows the header or footer adds to a
// submenu sectionWidth wide.
func (m *MenuModel) headerHeight(sectionWidth int) int {
	if m.header == nil || !m.subMenuMode {
		return 0
	}
	if m.headerBottom {
		return max(m.header.SectionHeight(sectionWidth)-GetLayout().SingleBorder(), 0)
	}
	return m.header.SectionHeight(max(sectionWidth-GetLayout().BorderWidth(), 1))
}

// SetBorderless skips viewSubMenu's outer bordered-box wrap for this
// contentRenderer section, so its render closure is responsible for its own
// (optional) framing.
func (m *MenuModel) SetBorderless(v bool) {
	m.borderless = v
}

// SetParentBorderScrollbar has the bordered submenu this borderless section
// sits in draw sb on its own right border, beside this section's rows, with
// sb.Info as the section last computed it and offset giving the scroll
// position (nil: the top). The section draws no scrollbar of its own and
// must reach that border (no right margin in between).
func (m *MenuModel) SetParentBorderScrollbar(sb *Scrollbar, offset func() int) {
	if offset == nil {
		offset = func() int { return 0 }
	}
	m.borderScroll, m.borderScrollOffset = sb, offset
}

// SetNonFocusable excludes this section from Tab-cycled focus.
func (m *MenuModel) SetNonFocusable(v bool) {
	m.nonFocusable = v
}

// SetTitleSpinnerIndicator overrides this MenuModel's title-bar spinner
// indicators, independent of loadingText.
func (m *MenuModel) SetTitleSpinnerIndicator(fn func() (left, right string)) {
	m.titleSpinnerIndicator = fn
}

// IsProcessing reports whether this menu has an in-flight item or button
// action. Part of the Content interface.
func (m *MenuModel) IsProcessing() bool {
	return m.processingItemIdx >= 0 || m.btnRow.IsProcessing()
}

// SetDialogType sets the visual style/type of the menu dialog
func (m *MenuModel) SetDialogType(t DialogType) { m.dialogType = t }

// SetBottomBorderLabel injects label into this section's bottom border line
// (e.g. an INS/OVR indicator). Pass "" to clear it. Invalidates the render
// cache so a changing label (e.g. toggling INS/OVR while typing) is picked
// up immediately.
func (m *MenuModel) SetBottomBorderLabel(label string) {
	if m.bottomBorderLabel == label {
		return
	}
	m.bottomBorderLabel = label
	m.InvalidateCache()
}

// SetBottomBorderRightLabel shows label at the right end of the section's
// bottom border (e.g. why an input's text isn't accepted); "" clears it.
// It may carry its own styling.
func (m *MenuModel) SetBottomBorderRightLabel(label string) {
	if m.bottomBorderRightLabel == label {
		return
	}
	m.bottomBorderRightLabel = label
	m.InvalidateCache()
}

// BottomBorderLabel returns the label set by SetBottomBorderLabel.
func (m *MenuModel) BottomBorderLabel() string { return m.bottomBorderLabel }

// SetBorderStyle overrides the corner/edge shape of this section's outer
// bordered box independent of dialogType. Use BorderStyleAuto to revert to
// the default (DialogTypeConfirm implies angled, everything else square).
func (m *MenuModel) SetBorderStyle(style BorderStyle) {
	m.borderStyle = style
}

// MenuName returns the name used for --menu or -M to return to this screen
func (m *MenuModel) MenuName() string {
	return m.menuName
}

// SetMenuName sets the name used for --menu or -M to return to this screen.
func (m *MenuModel) SetMenuName(name string) {
	m.menuName = name
}

// SetFocusedItem explicitly sets which UI element has focus (list or a button).
func (m *MenuModel) SetFocusedItem(item FocusItem) {
	m.focusedItem = item
}

// GetFocusedItem returns which UI element currently has focus (list or a button).
func (m *MenuModel) GetFocusedItem() FocusItem {
	return m.focusedItem
}

// SetFocusedBtnIndex sets the focused button index within the buttons slice.
func (m *MenuModel) SetFocusedBtnIndex(idx int) {
	m.focusedBtnIndex = idx
	m.focusedItem = FocusBtn
	m.InvalidateCache()
}

// GetFocusedBtnIndex returns the index of the currently focused button.
func (m *MenuModel) GetFocusedBtnIndex() int {
	return m.focusedBtnIndex
}

// SetButtons replaces the button row with an arbitrary slice of ButtonDef entries.
// Pass an empty slice to show no buttons.
func (m *MenuModel) SetButtons(btns []ButtonDef) {
	m.buttons = btns
	m.focusedBtnIndex = 0
	m.btnRow.SetButtons(btns)
	if len(btns) > 0 {
		m.showButtons = true
	} else {
		m.showButtons = false
	}
	m.InvalidateCache()
}

// GetButtonHeight returns the current button row height (1 = flat, 3 = bordered).
func (m *MenuModel) GetButtonHeight() int {
	return m.Layout.ButtonHeight
}

// HasLargeTitleBar reports whether the current layout uses a large title bar.
func (m *MenuModel) HasLargeTitleBar() bool {
	return m.Layout.LargeTitleBar
}

// View implements tea.Model and ScreenModel
func (m *MenuModel) View() tea.View {
	return tea.View{Content: m.ViewString()}
}

func (m *MenuModel) SetFocused(f bool) {
	wasUnfocused := !m.focused
	m.focused = f
	// Clear processing indicators when menu regains focus after having lost it —
	// the previous action resolved (a dialog over it closed, or Back returned
	// to it). The focus, list and button halves both, stays as it was.
	if f && wasUnfocused {
		m.processingItemIdx, m.processingColumn = -1, ColName
		if m.loadingText == "" {
			m.titleSpinner.Stop()
		}
		m.btnRow.Clear()
	}
	m.updateDelegate()
	m.InvalidateCache()
}

// SetMaximized sets whether the menu should expand to fill available space
func (m *MenuModel) SetMaximized(maximized bool) {
	m.maximized = maximized
	m.calculateLayout()
}

// SetSectionOwnBackground marks this MenuModel, when used as a content
// section (see AddContentSection), as rendering itself against style rather
// than the parent dialog's own background -- see SectionBackgrounder.
func (m *MenuModel) SetSectionOwnBackground(style lipgloss.Style) {
	m.ownBackground = &style
}

// SectionBackground implements SectionBackgrounder.
func (m *MenuModel) SectionBackground() (lipgloss.Style, bool) {
	if m.ownBackground == nil {
		return lipgloss.Style{}, false
	}
	return *m.ownBackground, true
}

// SetCommandLocked locks or unlocks all relevant items for a running panel command:
// the Exit button marker and all destructive menu items.
func (m *MenuModel) SetCommandLocked(locked bool) {
	for i, btn := range m.buttons {
		if btn.ZoneID == "btn-exit" {
			m.buttons[i].Locked = locked
			m.InvalidateCache()
			break
		}
	}
	m.commandLock = locked
	m.applyItemLocks()
}

// SetShowButtons sets whether to show the button row at all
func (m *MenuModel) SetShowButtons(show bool) {
	m.showButtons = show
	m.calculateLayout() // Layout needs recalculation when buttons are toggled
}

// IsMaximized returns whether the menu is maximized
func (m MenuModel) IsMaximized() bool {
	return m.maximized
}

// HasDialog returns whether the menu has an active dialog overlay
func (m MenuModel) HasDialog() bool {
	return false // Menus don't have nested dialogs
}

// SetSubMenuMode enables a compact mode for menus inside other screens/containers
func (m *MenuModel) SetSubMenuMode(v bool) {
	m.subMenuMode = v
	if v {
		m.showButtons = false
	}
	m.calculateLayout()
}

// SetSubmenuWidgetsEnabled opts a submenu-mode menu into rendering title bar
// widgets (configured via ConfigureWidgets) on its own border -- submenus
// otherwise never show them (title only, embedded in the border line).
func (m *MenuModel) SetSubmenuWidgetsEnabled(v bool) {
	m.submenuWidgets = v
}

// SetDisabled marks the section as disabled, rendering its title with TitleSubMenuDisabled style.
func (m *MenuModel) SetDisabled(disabled bool) {
	m.disabled = disabled
	m.InvalidateCache()
}

// SetSubFocused sets the focus state specifically for sub-menu mode (thick vs normal border)
func (m *MenuModel) SetSubFocused(focused bool) tea.Cmd {
	if focused && !m.focusedSub && m.textInput {
		// An input section starts editing whenever it gains focus.
		m.inputIdle = false
	}
	m.focusedSub = focused
	var cmd tea.Cmd
	if focused && m.onSubFocused != nil {
		cmd = m.onSubFocused()
	}
	m.updateDelegate()
	return cmd
}

// SetOnSubFocused registers a callback invoked when this section gains sub-focus.
func (m *MenuModel) SetOnSubFocused(fn func() tea.Cmd) {
	m.onSubFocused = fn
}

// IsActive returns whether this menu actually has focus (accounting for subMenuMode)
func (m *MenuModel) IsActive() bool {
	if m.subMenuMode {
		return m.focusedSub
	}
	return m.focused
}

// SetListFocusOverride keeps list-item/column selection highlighting visible
// even while IsActive() is false, without affecting title-bar focus indicators.
// Used when a lightweight dialog (e.g. a plain message box) is on top and the
// underlying list's selection should still read clearly, but the title
// shouldn't falsely claim keyboard focus is still here.
func (m *MenuModel) SetListFocusOverride(v bool) {
	m.listFocusOverride = v
}

// IsListActive is like IsActive but also true when SetListFocusOverride(true)
// is set -- the signal list-item rendering should use instead of IsActive.
func (m *MenuModel) IsListActive() bool {
	return m.IsActive() || m.listFocusOverride
}

// updateDelegate refreshes the list delegate with the current focus state
// calculateMaxTagLengthForHeaders returns the max tag width among IsGroupHeader items only.
func calculateMaxTagLengthForHeaders(items []MenuItem) int {
	maxLen := 0
	for _, item := range items {
		if !item.IsGroupHeader {
			continue
		}
		w := lipgloss.Width(GetPlainText(item.Tag))
		if w > maxLen {
			maxLen = w
		}
	}
	return maxLen
}

func (m *MenuModel) updateDelegate() {
	focused := m.IsActive()
	if m.groupedMode {
		maxTagLen := calculateMaxTagLengthForHeaders(m.items)
		m.list.SetDelegate(groupedItemDelegate{
			maxTagLen:           maxTagLen,
			focused:             focused,
			activeCol:           m.activeColumn,
			showLockGutter:      m.showLockGutter,
			activityGutterWidth: m.activityGutterWidth,
		})
	} else if m.checkboxMode {
		maxTagLen := calculateMaxTagLength(m.items)
		m.list.SetDelegate(checkboxItemDelegate{
			menuID:              m.id,
			maxTagLen:           maxTagLen,
			focused:             focused,
			flowMode:            m.flowMode,
			showLockGutter:      m.showLockGutter,
			activityGutterWidth: m.activityGutterWidth,
			paddingWidth:        m.itemPaddingWidth,
		})
	} else {
		maxTagLen := calculateMaxTagLength(m.items)
		m.list.SetDelegate(menuItemDelegate{
			menuID:              m.id,
			maxTagLen:           maxTagLen,
			focused:             focused,
			flowMode:            m.flowMode,
			showLockGutter:      m.showLockGutter,
			activityGutterWidth: m.activityGutterWidth,
			paddingWidth:        m.itemPaddingWidth,
		})
	}
}

// SetCheckboxMode enables checkbox rendering for app selection
func (m *MenuModel) SetCheckboxMode(enabled bool) {
	m.checkboxMode = enabled
	m.updateDelegate()
}

// SetGroupedMode enables the hierarchical grouped delegate for the app-selection screen.
// This renders IsGroupHeader, IsSubItem, IsAddInstance, and IsEditing items correctly.
func (m *MenuModel) SetGroupedMode(enabled bool) {
	m.groupedMode = enabled
	m.updateDelegate()
}

// SetItem updates a single menu item in-place without replacing the whole list.
// Useful for live updates (e.g. refreshing the inline editing row on each keypress).
// SetStatusGutterWidth sets the number of columns to reserve for the status gutter on the left.
func (m *MenuModel) SetStatusGutterWidth(width int) {
	m.statusGutterWidth = width
	m.updateDelegate()
}

// SetActivityGutterWidth sets the number of columns to reserve for activity markers (typically 1 or 2).
func (m *MenuModel) SetActivityGutterWidth(width int) {
	m.activityGutterWidth = width
	m.updateDelegate()
}

// StatusGutterWidth returns the currently configured gutter width for this menu.
func (m *MenuModel) StatusGutterWidth() int {
	lockWidth := 0
	if m.showLockGutter {
		lockWidth = 1
	}

	activityWidth := m.activityGutterWidth
	return lockWidth + activityWidth
}

// RenderItemGutter returns the consistent gutter string (markers) for a menu item.
// It strictly reserves the width defined by m.StatusGutterWidth().
// spinnerChar, when non-empty, overrides the lock gutter slot with a spinner frame.
func (m *MenuModel) RenderItemGutter(item MenuItem, neutralStyle lipgloss.Style, spinnerChar string) string {
	return RenderMenuGutter(item, m.showLockGutter, m.activityGutterWidth, neutralStyle, spinnerChar)
}

// RenderMenuGutter is a standalone helper that returns the consistent gutter string (markers) for a menu item.
// spinnerChar, when non-empty, overrides the lock gutter slot with a spinner frame.
func RenderMenuGutter(item MenuItem, showLockGutter bool, activityGutterWidth int, neutralStyle lipgloss.Style, spinnerChar string) string {
	res := ""

	// 1. Lock Gutter (1 char)
	if showLockGutter {
		if spinnerChar != "" {
			res += neutralStyle.Render(spinnerChar)
		} else if item.IsInvalid {
			marker := invalidMarker
			if !GetActiveContext().LineCharacters {
				marker = invalidMarkerAscii
			}
			res += RenderThemeText("{{|MarkerInvalid|}}"+marker+"{{[-]}}", neutralStyle)
		} else if item.Locked {
			marker := lockedMarker
			if !GetActiveContext().LineCharacters {
				marker = lockedMarkerAscii
			}
			res += RenderThemeText("{{|MarkerLocked|}}"+marker+"{{[-]}}", neutralStyle)
		} else {
			res += neutralStyle.Render(" ")
		}
	}

	// 2. Activity Gutter 0 (1 char)
	if activityGutterWidth >= 1 {
		g0 := ""
		if item.IsReferenced && !item.IsGroupHeader {
			if item.Checked {
				g0 = RenderThemeText("{{|MarkerAdded|}}R{{[-]}}", neutralStyle)
			} else {
				g0 = RenderThemeText("{{|MarkerModified|}}r{{[-]}}", neutralStyle)
			}
		} else if item.IsCheckbox && !item.IsGroupHeader {
			if item.Checked && !item.WasAdded {
				g0 = RenderThemeText("{{|MarkerAdded|}}+{{[-]}}", neutralStyle)
			} else if !item.Checked && item.WasAdded {
				g0 = RenderThemeText("{{|MarkerDeleted|}}-{{[-]}}", neutralStyle)
			} else {
				g0 = neutralStyle.Render(" ")
			}
		} else {
			g0 = neutralStyle.Render(" ")
		}
		res += g0
	}

	// 3. Activity Gutter 1 (1 char, for Enabled state)
	if activityGutterWidth >= 2 {
		g1 := neutralStyle.Render(" ")
		if !item.IsGroupHeader {
			isRemoving := !item.Checked && item.WasAdded
			if !isRemoving {
				if item.Enabled && !item.WasEnabled {
					g1 = RenderThemeText("{{|MarkerAdded|}}E{{[-]}}", neutralStyle)
				} else if !item.Enabled && item.WasEnabled {
					g1 = RenderThemeText("{{|MarkerDeleted|}}D{{[-]}}", neutralStyle)
				}
			}
		}
		res += g1
	}

	return res
}

// SetTitleChanged makes the title carry the changed marker whenever fn
// reports true -- e.g. while the section has unapplied changes.
func (m *MenuModel) SetTitleChanged(fn func() bool) {
	m.titleChanged = fn
}

// TitleControl is a checkbox or a dropdown drawn at the right end of a
// menu's title bar; its owner handles clicks on its hit region (see
// TitleControlID).
type TitleControl struct {
	Label   string
	Short   string        // optional shorter label, drawn when Label doesn't fit (see titleControlStep)
	Key     rune          // the label's letter drawn as its shortcut (TagKey), if any
	Checked func() bool   // a checkbox, checked whenever this reports true
	Value   func() string // a dropdown showing this value, when Checked is nil
	Changed func() bool   // optional: changed markers take the spaces around the label
	Help    string        // hit region label
}

// SetTitleControls draws controls, in order, at the right end of the title
// bar, before any widgets.
func (m *MenuModel) SetTitleControls(controls []TitleControl) {
	m.titleControls = controls
}

// SetTitleCheckbox draws a single labeled checkbox (e.g. "[x] Enabled") as
// the title bar's only control (see SetTitleControls), with key as its
// shortcut letter.
func (m *MenuModel) SetTitleCheckbox(label string, key rune, checked, changed func() bool) {
	m.SetTitleControls([]TitleControl{{Label: label, Key: key, Checked: checked, Changed: changed, Help: "Turn " + label + " on or off"}})
}

// titleControlRender renders markup for a title control, whose style tags
// name the TitleControl* styles without their prefix: on the large title
// row the LargeTitleControl* styles over that row's area (ctx.Dialog).
func titleControlRender(markup string, ctx StyleContext, large bool) string {
	prefix := "TitleControl"
	if large {
		prefix = "LargeTitleControl"
	}
	markup = strings.ReplaceAll(markup, "{{|", "{{|"+prefix)
	if large {
		return RenderThemeTextCtx(markup, ctx)
	}
	return RenderThemeText(markup, ctx.Dialog)
}

// DropdownValueMarkup returns value as a dropdown shows it, "(value)▼": the
// value in the OptionValue style, the parentheses and arrow in
// OptionValueBrackets.
func DropdownValueMarkup(value string) string {
	return dropdownValuePrefix + "{{[-]}}{{|OptionValue|}}" + value + "{{[-]}}{{|OptionValueBrackets|}})▼{{[-]}}"
}

// InputValueMarkup returns value as a row that opens a text box shows it,
// "(value)": DropdownValueMarkup without the arrow, since there's no list.
func InputValueMarkup(value string) string {
	return dropdownValuePrefix + "{{[-]}}{{|OptionValue|}}" + value + "{{[-]}}{{|OptionValueBrackets|}}){{[-]}}"
}

// dropdownValuePrefix starts every DropdownValueMarkup and InputValueMarkup
// value; a row whose value starts with it is bracketed whole.
const dropdownValuePrefix = "{{|OptionValueBrackets|}}("

// Title control shortening steps, tried in turn until a title fits its box.
const (
	titleControlFull  = iota // Label
	titleControlShort        // Short, where given
	titleControlKey          // just the Key letter (or the label's first)
)

// titleControlLabel renders c's label, shortened to step, with its Key
// letter (the first match, ignoring case) drawn as its shortcut (Tag and
// TagKey). Each style resets before the next, so attributes like bold don't
// carry over.
func titleControlLabel(c TitleControl, step int, ctx StyleContext, large bool) string {
	// keyIn returns where c.Key first appears in runes, ignoring case, or -1.
	keyIn := func(runes []rune) int {
		for i, r := range runes {
			if c.Key != 0 && unicode.ToLower(r) == unicode.ToLower(c.Key) {
				return i
			}
		}
		return -1
	}
	if full := []rune(c.Label); step >= titleControlKey && len(full) > 0 {
		// A lone letter reads clearest in capitals.
		if at := keyIn(full); at >= 0 {
			return titleControlRender("{{|TagKey|}}"+string(unicode.ToUpper(full[at]))+"{{[-]}}", ctx, large)
		}
		return titleControlRender("{{|Tag|}}"+string(unicode.ToUpper(full[0]))+"{{[-]}}", ctx, large)
	}
	label := c.Label
	if step >= titleControlShort && c.Short != "" {
		label = c.Short
	}
	runes := []rune(label)
	keyAt := keyIn(runes)
	markup := "{{|Tag|}}" + label + "{{[-]}}"
	if keyAt >= 0 {
		markup = "{{|Tag|}}" + string(runes[:keyAt]) + "{{[-]}}{{|TagKey|}}" + string(runes[keyAt]) +
			"{{[-]}}{{|Tag|}}" + string(runes[keyAt+1:]) + "{{[-]}}"
	}
	return titleControlRender(markup, ctx, large)
}

// titleControlCheckbox renders a title checkbox's glyph: brackets
// (CheckboxBrackets) around its mark (CheckboxOn or CheckboxOff).
func titleControlCheckbox(checked bool, ctx StyleContext, large bool) string {
	runes := []rune(GetPlainText(renderCheckbox(false, checked, ctx.LineCharacters, false, "always", lipgloss.NewStyle(), lipgloss.NewStyle())))
	mark := "CheckboxOff"
	if checked {
		mark = "CheckboxOn"
	}
	if len(runes) < 3 {
		return titleControlRender("{{|"+mark+"|}}"+string(runes)+"{{[-]}}", ctx, large)
	}
	last := len(runes) - 1
	return titleControlRender("{{|CheckboxBrackets|}}"+string(runes[0])+"{{[-]}}{{|"+mark+"|}}"+string(runes[1:last])+
		"{{[-]}}{{|CheckboxBrackets|}}"+string(runes[last])+"{{[-]}}", ctx, large)
}

// TitleControlID returns the hit region ID of title control i.
func (m *MenuModel) TitleControlID(i int) string { return m.id + ".titlectl" + strconv.Itoa(i) }

// TitleCheckboxID returns the hit region ID of the first title control.
func (m *MenuModel) TitleCheckboxID() string { return m.TitleControlID(0) }

// titleControlPieces returns each title control as drawn in the border: a
// checkbox and its label styled like a checkbox row, or a label and its
// value styled like an option dropdown -- with the changed markers in place
// of the spaces around the label when changed. Styled by the TitleControl*
// styles, or with large for the large title row by the LargeTitleControl*
// ones; both are the same width.
func (m *MenuModel) titleControlPieces(ctx StyleContext, large bool) []string {
	return titleControlPiecesFor(m.titleControls, m.titleControlStep, ctx, large)
}

// titleControlPiecesFor returns controls as drawn in a border (see
// titleControlPieces), each label shortened to its entry in steps (full when
// steps is nil or short).
func titleControlPiecesFor(controls []TitleControl, steps []int, ctx StyleContext, large bool) []string {
	pieces := make([]string, 0, len(controls))
	pad := lipgloss.NewStyle().Background(ctx.Dialog.GetBackground()).Render(" ")
	if large {
		pad = " "
	}
	for i, c := range controls {
		before, after := pad, pad
		if c.Changed != nil && c.Changed() {
			before, after = RenderChangedMarkers(ctx)
		}
		step := titleControlFull
		if i < len(steps) {
			step = steps[i]
		}
		label := titleControlLabel(c, step, ctx, large)
		if c.Checked == nil {
			value := ""
			if c.Value != nil {
				value = c.Value()
			}
			shown := titleControlRender(DropdownValueMarkup(value), ctx, large)
			pieces = append(pieces, before+label+pad+shown+after)
			continue
		}
		glyph := titleControlCheckbox(c.Checked(), ctx, large)
		pieces = append(pieces, pad+glyph+before+label+after)
	}
	return pieces
}

// largeTitleControlsSegment returns the title controls as drawn on the large
// title row.
func (m *MenuModel) largeTitleControlsSegment(ctx StyleContext) string {
	return strings.Join(m.titleControlPieces(ctx, true), "")
}

// titleControlRegions returns the title controls' hit regions for a box at
// (offsetX, offsetY), matching where the title bar places them: just before
// any widgets at the right end, on the large title row when there is one.
func (m *MenuModel) titleControlRegions(offsetX, offsetY, zOrder int) []HitRegion {
	ctx := GetActiveContext()
	pieces := m.titleControlPieces(ctx, false)
	// A small title bar separates the controls with a stretch of the border
	// line (see TitleBarState.RightSegments).
	sep := 1
	if m.Layout.LargeTitleBar {
		sep = 0
	}
	total := sep * (len(pieces) - 1)
	for _, p := range pieces {
		total += WidthWithoutZones(p)
	}
	widgets := 0
	if m.frameTitle != nil {
		widgets = WidthWithoutZones(BuildDialogTitleWidgets(false, "", "", append(m.titleIconDefs(), m.frameTitle.Widgets()...), ctx))
	} else if icons := m.ownTitleIcons(); len(icons) > 0 {
		widgets = WidthWithoutZones(BuildDialogTitleWidgets(false, "", "", icons, ctx))
	} else if m.title != "" && (!m.subMenuMode || m.submenuWidgets) {
		if m.Layout.LargeTitleBar {
			widgets = lipgloss.Width(RenderThemeTextCtx(buildLargeTitleBarWidgets(false, "", "", m.ActiveWidgets(), ctx), ctx))
		} else {
			widgets = WidthWithoutZones(BuildDialogTitleWidgets(false, "", "", m.ActiveWidgets(), ctx))
		}
	}
	if widgets > 0 && sep > 0 && len(pieces) > 0 {
		total += sep // the border line before the widgets
	}
	right := offsetX + m.GetInnerContentWidth() + GetLayout().BorderWidth() - 2
	x := right - widgets - total
	regions := make([]HitRegion, 0, len(pieces))
	for i, p := range pieces {
		w := WidthWithoutZones(p)
		regions = append(regions, HitRegion{
			ID: m.TitleControlID(i), X: x, Y: TitleBarWidgetY(offsetY, m.Layout.LargeTitleBar),
			Width: w, Height: 1, ZOrder: zOrder, Label: m.titleControls[i].Help,
		})
		x += w + sep
	}
	return regions
}

// SetSavedRadio names the radio row holding the saved value: while another
// row is checked, it carries the changed marker. -1 names none. Either way
// the list marks changes (see SetChangeMarks).
func (m *MenuModel) SetSavedRadio(index int) {
	m.savedRadio = index + 1
	m.changeMarks = true
}

// savedRadioTag returns the saved radio row's tag when another row is
// checked, else "".
// rowChanged reports whether item shows a changed marker: in a marking list
// (see SetChangeMarks), a changed row or the saved radio row while another is
// checked. savedTag is savedRadioTag's result.
func (m *MenuModel) rowChanged(item MenuItem, savedTag string) bool {
	return m.marksChanges() && (item.Changed || (savedTag != "" && item.IsRadioButton && item.Tag == savedTag))
}

func (m *MenuModel) savedRadioTag() string {
	saved := m.savedRadio - 1
	if saved < 0 || saved >= len(m.items) || m.items[saved].Checked {
		return ""
	}
	return m.items[saved].Tag
}

// SetRowCache turns the list's row cache on (the default) or off. The
// list reuses each row's rendering, by its content, across frames and item
// changes: moving focus, or a filtered list's items coming and going, only
// renders rows not already drawn.
func (m *MenuModel) SetRowCache(enabled bool) {
	m.rowCacheOff = !enabled
}

// SetMinTagWidth keeps the label column at least width wide, so it stays
// put while the items change (e.g. as a search narrows the list).
func (m *MenuModel) SetMinTagWidth(width int) {
	if m.minTagWidth != width {
		m.minTagWidth = width
		m.InvalidateCache()
	}
}

// SetCheckboxColumn keeps a blank checkbox-width column before the tag of every
// row without a checkbox, so a list with no checkboxes lines its tags up with a
// checkbox list next to it.
func (m *MenuModel) SetCheckboxColumn(v bool) {
	if m.checkboxColumn != v {
		m.checkboxColumn = v
		m.InvalidateCache()
	}
}

func (m *MenuModel) SetItem(index int, item MenuItem) {
	if index < 0 || index >= len(m.items) {
		return
	}
	m.items[index] = item
	m.list.SetItem(index, item)
	m.renderVersion++
	m.InvalidateCache()
}

// SetVariableHeight allows the list viewport to expand instead of forcing pagination
func (m *MenuModel) SetVariableHeight(variable bool) {
	m.variableHeight = variable
}

// SetUpdateInterceptor allows setting a custom handler that runs before normal message processing
func (m *MenuModel) SetUpdateInterceptor(interceptor func(tea.Msg, *MenuModel) (tea.Cmd, bool)) {
	m.Interceptor = interceptor
}

// Index returns the current cursor index
func (m *MenuModel) Index() int {
	return m.cursor
}

// FocusedItem returns the currently focused UI element
func (m *MenuModel) FocusedItem() FocusItem {
	return m.focusedItem
}

// SelectTag moves the cursor to the row tagged tag, in this menu or in one
// of its content sections, and reports whether it found one.
func (m *MenuModel) SelectTag(tag string) bool {
	for i, it := range m.items {
		if it.Tag == tag && !it.IsSeparator {
			m.Select(i)
			return true
		}
	}
	for _, sec := range m.contentSections {
		if s, ok := sec.(interface{ SelectTag(string) bool }); ok && s.SelectTag(tag) {
			return true
		}
	}
	return false
}

// Select programmatically sets the cursor index
func (m *MenuModel) Select(index int) {
	if index >= 0 && index < len(m.items) {
		m.cursor = index
		m.list.Select(index)
	}
}

// GetItems returns the current list of MenuItems
func (m *MenuModel) GetItems() []MenuItem {
	return m.items
}

// GetInnerContentWidth returns the width of the space inside the outer borders
func (m *MenuModel) GetInnerContentWidth() int {
	layout := GetLayout()
	if m.subMenuMode {
		return m.width - layout.BorderWidth()
	}
	// Section-based menus always render at m.width (viewWithSections uses m.width directly).
	if len(m.contentSections) > 0 {
		return m.width - layout.BorderWidth()
	}

	var contentWidth int
	if m.maximized {
		contentWidth, _ = layout.InnerContentSize(m.width, m.height)
	} else {
		contentWidth = m.list.Width() + layout.BorderWidth() + layout.ContentMarginWidth()
		maxWidth, _ := layout.InnerContentSize(m.width, m.height)
		if contentWidth > maxWidth {
			contentWidth = maxWidth
		}
	}
	return contentWidth
}

// SetItems updates the menu items and refreshes the bubbles list
func (m *MenuModel) SetItems(items []MenuItem) {
	m.items = items

	// Convert MenuItems to list.Items
	listItems := make([]list.Item, len(items))
	for i, item := range items {
		listItems[i] = item
	}
	m.list.SetItems(listItems)

	// Re-apply lock state so item rebuilds don't lose lock markers.
	m.applyItemLocks()

	m.renderVersion++
	m.InvalidateCache()

	// Update delegate with new max tag length and focus
	m.updateDelegate()
}

// SetEscAction sets a custom action for the Escape key
func (m *MenuModel) SetEscAction(action tea.Cmd) {
	m.escAction = action
}

// SetEnterAction sets a custom action for the Enter key
func (m *MenuModel) SetEnterAction(action tea.Cmd) {
	m.enterAction = action
}

// SetSpaceAction sets a custom action for the Space key
func (m *MenuModel) SetSpaceAction(action tea.Cmd) {
	m.spaceAction = action
}

// ActiveColumn returns the currently focused checkbox column (Add or Enable)
func (m *MenuModel) ActiveColumn() CheckboxColumn {
	return m.activeColumn
}

// SelectedItem returns the MenuItem currently under the cursor
func (m *MenuModel) SelectedItem() MenuItem {
	idx := m.list.Index()
	if idx >= 0 && idx < len(m.items) {
		return m.items[idx]
	}
	return MenuItem{}
}

// SetActiveColumn sets the focused checkbox column (Add or Enable)
func (m *MenuModel) SetActiveColumn(col CheckboxColumn) {
	m.activeColumn = col
	m.renderVersion++
	m.updateDelegate()
}

// ToggleSelectedItem toggles the selected state of the current item (for checkbox mode)
func (m *MenuModel) ToggleSelectedItem() {
	idx := m.list.Index()
	if idx >= 0 && idx < len(m.items) && m.items[idx].Selectable {
		if m.items[idx].IsCheckbox || m.items[idx].IsRadioButton {
			if m.groupedMode && m.activeColumn == ColEnable {
				m.items[idx].Enabled = !m.items[idx].Enabled
				if m.items[idx].Enabled {
					m.items[idx].Checked = true // Auto-add if user enables
					m.items[idx].ShowEnabledGutter = true
				}
			} else {
				m.items[idx].Checked = !m.items[idx].Checked
				m.items[idx].Selected = m.items[idx].Checked
				if m.items[idx].Checked {
					m.items[idx].Enabled = true
					m.items[idx].ShowEnabledGutter = true
				} else {
					m.items[idx].Enabled = false
					m.items[idx].ShowEnabledGutter = false
				}
			}
		} else {
			m.items[idx].Selected = !m.items[idx].Selected
		}
		// Update the list item too
		m.list.SetItem(idx, m.items[idx])
		m.renderVersion++
		m.InvalidateCache()
	}
}

// helpContextForIdx builds a HelpContext for the item at the given index.
// Both HelpContext (F1) and showContextMenu (right-click Help) call this so the output is identical.
func (m *MenuModel) helpContextForIdx(idx int) HelpContext {
	itemTitle := "Help"
	itemText := ""
	if idx >= 0 && idx < len(m.items) {
		item := m.items[idx]
		if item.Tag != "" {
			itemTitle = item.Tag
		}
		itemText = item.Help
		if m.itemHelpFunc != nil {
			if t, txt := m.itemHelpFunc(item); txt != "" {
				if t != "" {
					itemTitle = t
				}
				itemText = txt
			}
		}
	}
	if label := m.itemLabel(idx); label != "" {
		itemTitle = label
	} else if m.helpItemPrefix != "" && itemTitle != "Help" {
		itemTitle = m.helpItemPrefix + ": " + itemTitle
	}

	pageTitle := m.helpPageTitle
	pageText := m.helpPageText
	if pageText == "" {
		pageText = m.shownSubtitle()
	}
	if m.helpLegend != "" {
		pageText = ""                   // legend takes precedence; suppress the description
		if pageTitle == "Description" { // Fallback cleanup if previously relied on
			pageTitle = ""
		}
	}
	h := HelpContext{
		ScreenName: m.title,
		PageTitle:  pageTitle,
		PageText:   pageText,
		Legend:     m.helpLegend,
		ItemTitle:  itemTitle,
		ItemText:   itemText,
	}

	if idx >= 0 && idx < len(m.items) && m.itemDocFunc != nil {
		h.DocMarkdown, h.DocAppName = m.itemDocFunc(m.items[idx])
	}

	return h
}

// focusedSectionMenu resolves the innermost *MenuModel actually holding the
// user's focus: for an outer container built with no items of its own (e.g.
// NewMenuModel(id, title, "", nil) wrapping content sections, the pattern
// used by Config Menu/Main Menu/Options Menu/etc.), m.list.Index() and
// m.cursor are meaningless -- the real focused item lives inside whichever
// content section currently has focus. Recurses through ContentRow/
// ContentColumn and ContentWrapper layers to find the actual *MenuModel. Returns m itself when it has real items
// (the plain-list case) or no focusable section was found.
func (m *MenuModel) focusedSectionMenu() *MenuModel {
	if len(m.items) > 0 || len(m.contentSections) == 0 {
		return m
	}
	if m.focusedSection < 0 || m.focusedSection >= len(m.contentSections) {
		return m
	}
	c := m.contentSections[m.focusedSection]
	for {
		if row, ok := c.(SubFocusable); ok {
			items := row.Items()
			idx := row.SubFocusIndex()
			if idx < 0 || idx >= len(items) {
				return m
			}
			c = items[idx]
			continue
		}
		if w, ok := c.(ContentWrapper); ok {
			c = w.Unwrap()
			continue
		}
		break
	}
	if mm, ok := c.(*MenuModel); ok {
		return mm
	}
	return m
}

// HelpContext implements HelpContextProvider.
func (m *MenuModel) HelpContext(contentWidth int) HelpContext {
	target := m.focusedSectionMenu()
	return target.helpContextForIdx(target.list.Index())
}

// HandleContextMenuKey implements the ContextMenuKeyHandler interface.
// Called by AppModel when Keys.ContextMenu is pressed and no dialog is open.
func (m *MenuModel) HandleContextMenuKey() (tea.Model, tea.Cmd, bool) {
	target := m.focusedSectionMenu()

	// m's actual screen position varies: a maximized screen is always at
	// (EdgeIndent, ContentStartY), but a centered dialog (e.g. Main Menu) is
	// positioned by DialogPosition based on its own content size, so
	// GetActiveDialogOffset reports whatever AppModel.View() computed for m
	// this frame. m.GetHitRegions already recurses into every content
	// section at the correct cumulative offset, so querying m (not target)
	// reuses that existing offset math instead of reimplementing it.
	absOffsetX, absOffsetY := GetActiveDialogOffset()

	x, y := target.width/2+absOffsetX, target.height/2+absOffsetY
	idx := target.cursor
	if idx >= 0 {
		for _, r := range m.GetHitRegions(absOffsetX, absOffsetY) {
			if suffix, ok := ParseMenuItemIndex(r.ID, target.id); ok && suffix == idx {
				x, y = r.X, r.Y
				break
			}
		}
	}
	cmd := target.ShowContextMenu(idx, x, y)
	return m, cmd, true
}

// activateMenuItem returns the context menu item doing what a click on row
// idx does, named name: Select for a radio button, Turn On/Off for a
// checkbox, Change… for a row opening a picker or prompt, and the row's own
// tag for one running an action, or ActivateLabel when set. A row a click
// does nothing on has none.
func (m *MenuModel) activateMenuItem(idx int, name string) (ContextMenuItem, bool) {
	if idx < 0 || idx >= len(m.items) {
		return ContextMenuItem{}, false
	}
	it := m.items[idx]
	if it.IsSeparator || it.IsEditing {
		return ContextMenuItem{}, false
	}
	act := ContextMenuItem{Disabled: it.Locked, Action: tea.Sequence(
		func() tea.Msg { return CloseDialogMsg{} },
		m.activateRowCmd(idx),
	)}
	switch {
	case it.IsRadioButton:
		act.Label = "Select " + name
		act.Help = "Choose this option, as clicking it or pressing Space does."
		act.Disabled = act.Disabled || it.Checked
	case it.IsCheckbox:
		act.Label = "Turn On " + name
		if it.Checked {
			act.Label = "Turn Off " + name
		}
		act.Help = "Switch this setting, as clicking it or pressing Space does."
	case it.SpaceOnly:
		act.Label = "Change " + name + "…"
		act.Help = "Change this setting, as clicking it or pressing Space does."
	case it.Action != nil || it.SpaceAction != nil || it.Selectable:
		act.Label = name
		act.Help = it.Help
		if act.Help == "" {
			act.Help = "Do what clicking this item or pressing Enter does."
		}
	default:
		return ContextMenuItem{}, false
	}
	if it.ActivateLabel != "" {
		act.Label = it.ActivateLabel
	}
	return act, true
}

// PickerChoices is the choices of a row's picker: its radio buttons or
// checkboxes, the current ones Checked, and Pick, applying choice i or
// toggling it without closing anything. Saved, when set, returns the saved
// radio choice, which carries the changed marker while another is checked,
// as in the picker's dialog (see SetSavedRadio).
type PickerChoices struct {
	Items []MenuItem
	Pick  func(i int) tea.Msg
	Saved func() int
}

// PickChoiceMsg carries a pick made in a context menu to what is under the
// menu, which stays open and redraws, as the flags' menu does.
type PickChoiceMsg struct{ Msg tea.Msg }

// MaxInlineChoices is the most choices a context menu lists; a longer
// picker is only opened.
const MaxInlineChoices = 12

// choiceMenuItems returns row idx's picker choices as context menu items
// under its activate item, or none when it has no short list of them.
func (m *MenuModel) choiceMenuItems(idx int) []ContextMenuItem {
	if idx < 0 || idx >= len(m.items) || m.items[idx].Choices == nil || m.items[idx].Locked {
		return nil
	}
	pc := m.items[idx].Choices()
	if pc == nil || len(pc.Items) == 0 || len(pc.Items) > MaxInlineChoices {
		return nil
	}
	out := make([]ContextMenuItem, 0, len(pc.Items))
	saved := -1
	if pc.Saved != nil {
		saved = pc.Saved()
	}
	marks := m.marksChanges() || pc.Saved != nil
	for i, c := range pc.Items {
		if !c.IsRadioButton && !c.IsCheckbox {
			return nil
		}
		pick := pc.Pick
		changed := c.Changed || (c.IsRadioButton && !c.Checked && pc.Saved != nil && i == saved)
		out = append(out, ContextMenuItem{
			Changed:       changed,
			MarksChanges:  marks,
			Label:         GetPlainText(c.Tag),
			SubLabel:      GetPlainText(c.Desc),
			Help:          c.Help,
			IsRadioButton: c.IsRadioButton,
			IsCheckbox:    c.IsCheckbox,
			Checked:       c.Checked,
			Indent:        2,
			Action:        func() tea.Msg { return PickChoiceMsg{Msg: pick(i)} },
		})
	}
	return out
}

// SetOwnActivateItem marks a menu whose context menu function supplies the
// item doing what a click on the row does, in place of activateMenuItem's.
func (m *MenuModel) SetOwnActivateItem(own bool) { m.ownActivateItem = own }

// ShowContextMenu returns a command to show the context menu for the item at the given index.
func (m *MenuModel) ShowContextMenu(idx int, x, y int) tea.Cmd {
	build := func() []ContextMenuItem { return m.contextMenuItems(idx) }
	items := build()

	// m.width/m.height are section-local when m is a content section nested
	// inside an outer sectioned container (e.g. Config Menu's item list) --
	// use the real terminal size instead so the popup clamps/positions
	// correctly regardless of which MenuModel actually owns the item.
	screenW, screenH := GetActiveScreenSize()

	return func() tea.Msg {
		menu := NewContextMenuModel(x, y, screenW, screenH, items)
		// A pick from the row's choices redraws it (PickChoiceMsg).
		menu.SetBuilder(build)
		return ShowDialogMsg{Dialog: menu}
	}
}

// contextMenuItems returns the context menu's items for row idx: its header,
// its activate item and choices, the screen's own items, then the tail.
func (m *MenuModel) contextMenuItems(idx int) []ContextMenuItem {
	var tag, desc string
	var hCtx *HelpContext

	if idx >= 0 && idx < len(m.items) {
		item := m.items[idx]
		tag = GetPlainText(item.Tag)
		desc = item.Desc
		ctx := m.helpContextForIdx(idx)
		hCtx = &ctx
	}

	header := tag
	if label := m.itemLabel(idx); label != "" {
		header = label
	}
	var items []ContextMenuItem
	if tag != "" {
		items = append(items, ContextMenuItem{IsHeader: true, Label: header, Changed: m.rowChanged(m.items[idx], m.savedRadioTag()), MarksChanges: m.marksChanges()})
		items = append(items, ContextMenuItem{IsSeparator: true})
	}
	if act, ok := m.activateMenuItem(idx, header); ok && !m.ownActivateItem {
		items = append(items, act, ContextMenuItem{IsSeparator: true})
		if choices := m.choiceMenuItems(idx); len(choices) > 0 {
			items = append(append(items, choices...), ContextMenuItem{IsSeparator: true})
		}
	}

	// Inject custom operational items from the screen provider
	if m.contextMenuFunc != nil {
		customItems := m.contextMenuFunc(idx)
		if len(customItems) > 0 {
			items = append(items, customItems...)
			items = append(items, ContextMenuItem{IsSeparator: true})
		}
	}

	var clipItems []ContextMenuItem

	if tag != "" {
		t := tag
		clipItems = append(clipItems, ContextMenuItem{
			Label: "Copy Item Title",
			Help:  "Copy the item's title (tag) to clipboard.",
			Action: func() tea.Msg {
				_ = clipboard.WriteAll(t)
				return CloseDialogMsg{}
			},
		})
	}
	if desc != "" {
		d := desc
		clipItems = append(clipItems, ContextMenuItem{
			Label: "Copy Item Description",
			Help:  "Copy the item's description to clipboard.",
			Action: func() tea.Msg {
				_ = clipboard.WriteAll(d)
				return CloseDialogMsg{}
			},
		})
	}

	return AppendContextMenuTail(items, clipItems, hCtx)
}

// Init implements tea.Model
func (m *MenuModel) Init() tea.Cmd {
	return nil
}

// AnyLocked returns true if any item in the menu is marked as Locked.
func (m *MenuModel) AnyLocked() bool {
	for _, item := range m.items {
		if item.Locked {
			return true
		}
	}
	return false
}

// IsDestructive reports whether this menu can modify data.
// Default for MenuModel is false (read-only navigation).
func (m *MenuModel) IsDestructive() bool { return false }
