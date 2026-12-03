package screens

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/tui/components/sinput"
)

// addVarItemKind classifies each row in the Add Variable list.
type addVarItemKind int

const (
	addVarKindTemplate addVarItemKind = iota // prefix template — fills input on select
	addVarKindAll                            // "All (n of m)": checks or unchecks the stock variables in it
	addVarKindStock                          // individual stock variable, checked to add
)

type addVarItem struct {
	kind     addVarItemKind
	name     string // full var name or prefix
	label    string // display text: a template's prefix, a stock variable's name, the All row's label
	tag      string // a template's category (e.g. "Port", "Volume"), shown as its name
	subLabel string // default value for stock, shown beside the name
	note     string // shown after the value, e.g. "(deleted)" for a line staged for deletion
	checked  bool   // a stock row's checkbox; the All row's while every stock variable in it is checked
	inAll    bool   // a stock variable the All row checks (all but APP__ENABLED)
	some     bool   // the All row: some, not all, of its variables checked
	// inTemplate marks a stock variable the app's template has; checking a
	// Management row (APP__ENABLED) checks those.
	inTemplate bool
	help       string
}

type addVarFocus int

const (
	addVarFocusInput addVarFocus = iota
	addVarFocusTemplates
	addVarFocusManage
	addVarFocusStock
	addVarFocusCreate
	addVarFocusReset
	addVarFocusCancel
	addVarFocusExit
)

// addVarDialogModel is the "Add Variable" dialog that mimics bash menu_add_var.sh.
// It shows a FormatMenuHeading block, an editable text input for the new variable
// name, and two list boxes: name templates, and the stock variables not yet in
// the file.
type addVarDialogModel struct {
	width   int
	height  int
	focused bool

	displayengine.TitleBarFocus
	buttons *displayengine.ButtonRow

	appName string
	appDesc string

	// input is the name field, owned by inputSection (an input section
	// like every other text box; see NewSinputSection), which draws it.
	input        *sinput.Model
	inputSection *displayengine.MenuModel
	inputRelY    int // row of input text within dialog (for hardware cursor)
	templates    addVarList
	stock        addVarList
	manage       addVarList // Management: stock variables the All row leaves out (APP__ENABLED)

	focus        addVarFocus
	focusSwapped bool // Focus is on Cancel and Create was disabled when it got there (see settleFocus)

	// exists reports whether a name is already in the file (not staged for
	// deletion); Create reads "Go To" for one. Nil: nothing is.
	exists func(name string) bool

	// exitAction is Exit's confirmation: the editor's, which mentions unsaved
	// changes. Nil: the standard one. Exit always asks.
	exitAction func() tea.Cmd

	// prefix starts every name typed here (APPNAME__); the name box keeps
	// it (see keepPrefix).
	prefix string
	// validName reports whether a name is valid for the file: the editor's
	// own check (enveditor ValidVarName). Nil: every name is.
	validName func(name string) bool
}

// newAddVarDialog constructs the Add Variable dialog.
func newAddVarDialog(
	appName, appDesc string,
	templates []struct{ prefix, label, tag, help string },
	stockItems []addVarItem,
	addAllVars []string,
) *addVarDialogModel {
	prefix := ""
	if len(appName) > 0 {
		prefix = strings.ToUpper(appName) + "__"
	}
	section, inp := displayengine.NewSinputSection(addVarInputID, "Variable Name", prefix)
	section.SetInsOvrLabel(true)
	section.SetInputHelp(&displayengine.HelpContext{
		ScreenName: "Add Variable",
		PageTitle:  "Editing",
		PageText:   "Enter a name for the new environment variable.",
		ItemText:   "Type the name and press Enter to create, or Esc to cancel.",
	})
	inp.Placeholder = prefix
	inp.CharLimit = 256

	var tplItems []addVarItem
	for _, t := range templates {
		tplItems = append(tplItems, addVarItem{
			kind:  addVarKindTemplate,
			name:  t.prefix,
			label: t.label,
			tag:   t.tag,
			help:  t.help,
		})
	}
	// The All row checks every stock variable in addAllVars; the others
	// (APP__ENABLED, which makes DS2 manage the app) go in the Management
	// box. The All row shows with two or more to check.
	inAll := make(map[string]bool, len(addAllVars))
	for _, v := range addAllVars {
		inAll[v] = true
	}
	var stock, manage []addVarItem
	for _, it := range stockItems {
		if inAll[it.name] {
			it.inAll = true
			stock = append(stock, it)
		} else {
			it.help += " Checking it also checks the stock variables below that the app's template has."
			manage = append(manage, it)
		}
	}
	if len(stock) > 1 {
		stock = append([]addVarItem{{kind: addVarKindAll, help: "Check or uncheck all the stock variables below."}}, stock...)
	}

	m := &addVarDialogModel{
		appName:      appName,
		appDesc:      appDesc,
		input:        inp,
		inputSection: section,
		templates:    addVarList{id: "addvar_templates", title: "Variable Templates", items: tplItems},
		stock: addVarList{id: "addvar_stock", title: "Stock Variables", items: stock,
			empty: "All stock variables are already in the file."},
		manage: addVarList{id: "addvar_manage", title: "Management", items: manage},
		focus:  addVarFocusInput,
		prefix: prefix,
	}
	m.syncChecks() // the All row's label
	m.buttons = displayengine.NewButtonRow([]displayengine.ButtonDef{
		{Label: "Create", ZoneID: "Create", Disabled: func() bool { return m.createDisabled() }},
		{Label: "Reset", ZoneID: "Reset", Disabled: func() bool { return !m.hasEntries() }},
		{Label: "Cancel", ZoneID: "Cancel"},
		{Label: "Exit", ZoneID: "Exit"},
	})
	reset := displayengine.WidgetRefresh
	reset.Label = "Reset"
	reset.HelpText = "Clear the name and checked variables (same as Reset)."
	reset.DisabledWhen = func() bool { return !m.hasEntries() }
	reset.Action = func() tea.Cmd { return m.pressReset() }
	m.ConfigureWidgets(reset, displayengine.WidgetHelp, displayengine.WidgetClose)
	return m
}

// resetAddVarMsg clears the name and checked variables (see pressReset).
type resetAddVarMsg struct{}

// pressReset spins Reset, which clears the name back to the prefix and
// unchecks every stock variable, leaving focus where it is (the title icon
// and Alt+R).
func (m *addVarDialogModel) pressReset() tea.Cmd {
	if !m.hasEntries() {
		return nil
	}
	return m.buttons.SetProcessing("Reset", func() tea.Msg { return resetAddVarMsg{} })
}

// pressResetButton is pressReset for the Reset button itself, which takes
// the focus (and hands it to the name box once reset).
func (m *addVarDialogModel) pressResetButton() tea.Cmd {
	cmd := m.pressReset()
	if cmd != nil {
		m.focus = addVarFocusReset
		m.input.Blur()
	}
	return cmd
}

// reset clears the name back to the prefix and unchecks every stock
// variable; focus on Reset moves to the name box.
func (m *addVarDialogModel) reset() {
	m.input.SetValue(m.prefix)
	m.input.CursorEnd()
	for _, l := range []*addVarList{&m.stock, &m.manage} {
		for i := range l.items {
			l.items[i].checked = false
		}
	}
	m.syncChecks()
	m.buttons.Clear()
	if m.focus == addVarFocusReset {
		m.focus = addVarFocusInput
		m.input.Focus()
	}
}

// hasEntries reports whether anything is entered: a name past the prefix,
// or a checked stock variable.
func (m *addVarDialogModel) hasEntries() bool {
	return m.nameTyped() || m.checkedCount() > 0
}

// nameTyped reports whether a name is typed past the prefix.
func (m *addVarDialogModel) nameTyped() bool {
	val := strings.TrimSpace(m.input.Value())
	return val != "" && val != m.prefix
}

// settleFocus keeps focus off a disabled button, swapping only between
// Create and Cancel: focus on Create moves to Cancel while Create is
// disabled, and focus on Cancel moves to Create once it's enabled, as long
// as Create was disabled when focus got there. Reset disabling moves focus
// to whichever of the two Enter would press.
func (m *addVarDialogModel) settleFocus() {
	create := !m.createDisabled()
	switch {
	case m.focus == addVarFocusCancel:
		if !create {
			m.focusSwapped = true
		} else if m.focusSwapped {
			m.focus = addVarFocusCreate
			m.focusSwapped = false
		}
		return
	case m.focus == addVarFocusCreate && !create:
		m.focus = addVarFocusCancel
		m.focusSwapped = true
		return
	case m.focus == addVarFocusReset && !m.hasEntries():
		m.focus = addVarFocusCancel
		if create {
			m.focus = addVarFocusCreate
		}
	}
	m.focusSwapped = false
}

// stepButtonFocus moves the focus dir buttons along the row, wrapping and
// skipping disabled buttons.
func (m *addVarDialogModel) stepButtonFocus(dir int) {
	row := []addVarFocus{addVarFocusCreate, addVarFocusReset, addVarFocusCancel, addVarFocusExit}
	cur := slices.Index(row, m.focus)
	for range row {
		cur = (cur + dir + len(row)) % len(row)
		if (row[cur] != addVarFocusCreate || !m.createDisabled()) && (row[cur] != addVarFocusReset || m.hasEntries()) {
			break
		}
	}
	m.focus = row[cur]
}

// pressDefault presses the button Enter stands for outside the buttons,
// leaving focus where it is: Create, or Cancel while Create is disabled.
func (m *addVarDialogModel) pressDefault() tea.Cmd {
	if m.createDisabled() {
		return m.buttons.SetProcessing("Cancel", m.cancelOrConfirm())
	}
	return m.buttons.SetProcessing("Create", m.submit())
}

// buttonSpecs returns the button row: Create, Reset, Cancel and Exit. While
// the name box or a list has focus, the button Enter presses is drawn as
// the default.
func (m *addVarDialogModel) buttonSpecs() []displayengine.ButtonSpec {
	m.settleFocus()
	def := m.focus != addVarFocusCreate && m.focus != addVarFocusReset && m.focus != addVarFocusCancel && m.focus != addVarFocusExit
	createOff := m.createDisabled()
	return m.buttons.ApplySpinner([]displayengine.ButtonSpec{
		{Text: m.createLabel(), Active: m.buttons.ActiveFor("Create", def && !createOff || m.focus == addVarFocusCreate), ZoneID: "Create", Disabled: createOff, Help: m.createHelp()},
		{Text: "Reset", Active: m.buttons.ActiveFor("Reset", m.focus == addVarFocusReset), ZoneID: "Reset", Disabled: !m.hasEntries(), Help: "Clear the name and checked variables."},
		{Text: "Cancel", Active: m.buttons.ActiveFor("Cancel", def && createOff || m.focus == addVarFocusCancel), ZoneID: "Cancel", Help: "Cancel and return to the editor."},
		{Text: "Exit", Active: m.buttons.ActiveFor("Exit", m.focus == addVarFocusExit), ZoneID: "Exit", Help: "Exit the application."},
	})
}

func (m *addVarDialogModel) Init() tea.Cmd {
	return sinput.Blink
}

func (m *addVarDialogModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.settleFocus()
	if tickCmd, ok := m.buttons.Update(msg); ok {
		return m, tickCmd
	}

	// While a button spins its press is under way: ignore keys and clicks,
	// as menus do, so a quick second Enter can't press it again.
	if m.buttons.IsProcessing() {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.MouseClickMsg, tea.MouseReleaseMsg, displayengine.LayerHitMsg, displayengine.LayerWheelMsg, tea.MouseWheelMsg:
			return m, nil
		}
	}

	if m.HandleWidgetClearPress(msg) {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.recalc()
		return m, nil

	case resetAddVarMsg:
		m.reset()
		return m, nil

	case tea.KeyPressMsg:
		// Only Close, pressed, cancels; the title bar's other keys move or
		// press its icons.
		closing := m.ActiveWidget() == displayengine.IDTitleWidgetClose &&
			(key.Matches(msg, displayengine.Keys.Enter) || key.Matches(msg, displayengine.Keys.Space))
		if handled, cmd := m.HandleTitleBarKey(msg, nil); handled {
			if closing {
				cmd = tea.Batch(cmd, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm()))
			}
			return m, cmd
		}
		switch {
		case key.Matches(msg, displayengine.Keys.ResetSection), key.Matches(msg, displayengine.Keys.ResetAll):
			// Alt+R and Alt+Shift+R reset, as in Appearance and App Select.
			return m, m.pressReset()
		case key.Matches(msg, displayengine.Keys.Esc):
			return m, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm())
		case key.Matches(msg, displayengine.Keys.ForceQuit):
			return m, m.cancelOrConfirm()

		case m.focus == addVarFocusInput && displayengine.IsTypedText(msg):
			// "." and "," are typed, not focus shortcuts, in the input.
			return m, m.updateInput(msg)

		case key.Matches(msg, displayengine.Keys.Tab), key.Matches(msg, displayengine.Keys.CycleTab):
			m.cycleFocus(+1)
			return m, nil

		case key.Matches(msg, displayengine.Keys.ShiftTab), key.Matches(msg, displayengine.Keys.CycleShiftTab):
			m.cycleFocus(-1)
			return m, nil

		case key.Matches(msg, displayengine.Keys.Up):
			// Up from a box's first row steps into the box above.
			if l := m.focusedList(); l != nil && !l.moveCursor(-1) {
				m.stepList(l, -1)
			}
			return m, nil

		case key.Matches(msg, displayengine.Keys.Down):
			// Down from a box's last row steps into the box below.
			if l := m.focusedList(); l != nil && !l.moveCursor(+1) {
				m.stepList(l, +1)
			}
			return m, nil

		case key.Matches(msg, displayengine.Keys.Left), key.Matches(msg, displayengine.Keys.Right):
			switch m.focus {
			case addVarFocusCreate, addVarFocusReset, addVarFocusCancel, addVarFocusExit:
				dir := +1
				if key.Matches(msg, displayengine.Keys.Left) {
					dir = -1
				}
				m.stepButtonFocus(dir)
				return m, nil
			}
			// When focus is on input, fall through to input routing below

		case msg.String() == "space" && m.focusedList() != nil:
			// Space checks a stock variable, or copies a template into the
			// input and switches focus.
			l := m.focusedList()
			return m, m.selectItem(l, l.cursor)

		case key.Matches(msg, displayengine.Keys.Enter):
			switch m.focus {
			case addVarFocusInput, addVarFocusTemplates, addVarFocusStock, addVarFocusManage:
				// Create (adding any checked variables), or with nothing to
				// create, Cancel.
				return m, m.pressDefault()
			case addVarFocusReset:
				return m, m.pressResetButton()
			case addVarFocusCreate:
				if m.createDisabled() {
					return m, nil
				}
				return m, m.buttons.SetProcessing("Create", m.submit())
			case addVarFocusCancel:
				return m, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm())
			case addVarFocusExit:
				return m, m.buttons.SetProcessing("Exit", m.confirmExit())
			}
			return m, nil
		}

	case displayengine.DragDoneMsg:
		for _, l := range m.lists() {
			if !l.sbDrag.Dragging || msg.ID != l.boxID() {
				continue
			}
			l.sbDrag.DragPending = false
			// Catch up to any position skipped while the render was in-flight.
			if l.sbDrag.PendingDragY != l.sbDrag.LastDragY {
				lastY := l.sbDrag.PendingDragY
				if l.applySbDrag(lastY) {
					l.sbDrag.LastDragY = lastY
					l.sbDrag.DragPending = true
					return m, displayengine.DragDoneCmd(l.boxID())
				}
				l.sbDrag.LastDragY = lastY
			}
		}
		return m, nil

	case tea.MouseWheelMsg:
		// Fallback: raw wheel scrolls the focused list.
		if l := m.focusedList(); l != nil {
			wheelList(l, msg.Button)
		}
		return m, nil

	case displayengine.LayerWheelMsg:
		// Semantic wheel from IDListPanel path — scroll the list under the
		// mouse without focus snap.
		if l := m.listForHit(msg.Hit); l != nil && !l.disabled {
			wheelList(l, msg.Button)
		}
		return m, nil

	case tea.MouseMotionMsg:
		// Applied unconditionally on every event -- the render itself (not
		// this state update) is what gets coalesced during a fast drag, at
		// the AppModel level.
		if l := m.draggingList(); l != nil {
			l.applySbDrag(msg.Y)
			return m, nil
		}
		return m, m.updateSection(msg)

	case tea.MouseReleaseMsg:
		if l := m.draggingList(); l != nil {
			l.sbDrag.StopDrag()
			return m, nil
		}
		return m, m.updateSection(msg)

	case sinput.PasteMsg, sinput.CutMsg, sinput.SelectAllMsg:
		return m, m.updateInput(msg)

	case displayengine.LayerHitMsg:
		if msg.Button == tea.MouseMiddle {
			return m, nil
		}
		// The name box: clicks, drags, right-click and INS/OVR; nothing
		// while it's disabled.
		if strings.HasPrefix(msg.ID, addVarInputID+".") {
			if m.checkedCount() > 0 {
				return m, nil
			}
			if msg.Button == tea.MouseLeft {
				m.focus = addVarFocusInput
				m.input.Focus()
			}
			return m, m.updateSection(msg)
		}
		if msg.Button == tea.MouseLeft && strings.HasSuffix(msg.ID, "."+displayengine.IDTitleWidgetClose) {
			m.BlurTitleBar()
			return m, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm())
		}
		if msg.Button == tea.MouseLeft && strings.HasSuffix(msg.ID, "."+displayengine.IDTitleWidgetHelp) {
			m.BlurTitleBar()
			return m, func() tea.Msg { return displayengine.TriggerHelpMsg{ScreenLevelOnly: true} }
		}
		if msg.Button == tea.MouseLeft && strings.HasSuffix(msg.ID, "."+displayengine.IDTitleWidgetRefresh) {
			m.BlurTitleBar()
			return m, m.pressReset()
		}
		// Hover focus from wheel routing: focus the list under the mouse
		// without selecting.
		if msg.Button == displayengine.HoverButton && msg.ID == displayengine.IDListPanel {
			if l := m.listForHit(msg.Hit); l != nil && !l.disabled {
				m.focusList(l)
			}
			return m, nil
		}
		if msg.Button == tea.MouseLeft {
			if strings.HasSuffix(msg.ID, ".Create") {
				if m.createDisabled() {
					return m, nil
				}
				m.focus = addVarFocusCreate
				return m, m.buttons.SetProcessing("Create", m.submit())
			}
			if strings.HasSuffix(msg.ID, ".Reset") {
				return m, m.pressResetButton()
			}
			if strings.HasSuffix(msg.ID, ".Cancel") {
				m.focus = addVarFocusCancel
				return m, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm())
			}
			if strings.HasSuffix(msg.ID, ".Exit") {
				m.focus = addVarFocusExit
				return m, m.buttons.SetProcessing("Exit", m.confirmExit())
			}
			for _, l := range m.lists() {
				if !l.matchesHit(msg.ID) {
					continue
				}
				if l.disabled {
					return m, nil
				}
				switch {
				case msg.ID == l.id:
					// A row: focus the list and pick the row's item.
					m.focusList(l)
					if idx := l.indexAt(msg.Y); idx >= 0 {
						l.cursor = idx
						return m, m.selectItem(l, idx)
					}
				case msg.ID == l.boxID():
					// The border, not the scrollbar: focus only.
					m.focusList(l)
				case strings.HasSuffix(msg.ID, ".sb.thumb"):
					m.focusList(l)
					l.sbDrag.StartDrag(msg.Y, l.sbAbsTopY, l.lastSbInfo)
				default:
					if newOff, changed := displayengine.HandleScrollbarLayerHit(l.boxID(), msg, l.offset, len(l.items), l.visRows); changed {
						m.focusList(l)
						l.offset = newOff
						l.clampScroll()
					}
				}
				return m, nil
			}
		}
	}

	if m.focus == addVarFocusInput {
		return m, m.updateInput(msg)
	}

	return m, nil
}

// addVarInputBoxHeight is the name box's height: a bordered row.
const addVarInputBoxHeight = 3

// addVarInputID is the name box's input section ID; its hit regions' IDs
// start with it and a dot.
const addVarInputID = "addvar_input"

// updateInput passes msg to the name field and keeps the result, and the
// prefix (see keepPrefix).
func (m *addVarDialogModel) updateInput(msg tea.Msg) tea.Cmd {
	old, oldPos := m.input.Value(), m.input.Position()
	inp, cmd := m.input.Update(msg)
	*m.input = inp
	m.keepPrefix(old, oldPos)
	return cmd
}

// updateSection passes msg to the name box's input section, which handles
// its clicks, drags, right-click and INS/OVR label, and keeps the prefix.
func (m *addVarDialogModel) updateSection(msg tea.Msg) tea.Cmd {
	old, oldPos := m.input.Value(), m.input.Position()
	_, cmd := m.inputSection.Update(msg)
	m.keepPrefix(old, oldPos)
	return cmd
}

// keepPrefix keeps the name box's text starting with the prefix after an
// edit: an edit that would remove any of it is undone (old, oldPos), a full
// name pasted after it drops its own copy, and the cursor stays after it.
func (m *addVarDialogModel) keepPrefix(old string, oldPos int) {
	p := m.prefix
	if p == "" {
		return
	}
	v := m.input.Value()
	switch {
	case !strings.HasPrefix(v, p):
		m.input.SetValue(old)
		m.input.SetCursor(oldPos)
	case strings.HasPrefix(v, p+p):
		pos := m.input.Position()
		m.input.SetValue(v[len(p):])
		m.input.SetCursor(pos - len(p))
	}
	if m.input.Position() < len([]rune(p)) {
		m.input.SetCursor(len([]rune(p)))
	}
}

// nameProblem returns why the typed name can't be created, or "": not a
// valid name, or another app's or a global variable (the editor's check,
// see validName). Nothing typed after the prefix isn't a problem to show;
// Create is just disabled (see createDisabled).
func (m *addVarDialogModel) nameProblem() string {
	val := strings.TrimSpace(m.input.Value())
	if val == "" || val == m.prefix || m.validName == nil || m.validName(val) {
		return ""
	}
	if !appenv.VarNameIsValid(val, "_BARE_") {
		return "not a valid name"
	}
	if app := appenv.VarNameToAppName(val); app != "" {
		return "would belong to " + strings.ToLower(app)
	}
	return "would be a global variable"
}

// lists returns the dialog's list boxes, top to bottom.
func (m *addVarDialogModel) lists() []*addVarList {
	return []*addVarList{&m.templates, &m.manage, &m.stock}
}

// stepList moves the focus from list l to the next list in dir (+1 down,
// -1 up) that has rows and isn't disabled, onto its nearest row.
func (m *addVarDialogModel) stepList(l *addVarList, dir int) {
	lists := m.lists()
	i := slices.Index(lists, l)
	for i += dir; i >= 0 && i < len(lists); i += dir {
		next := lists[i]
		if len(next.items) == 0 || next.disabled {
			continue
		}
		m.focusList(next)
		next.cursor = 0
		if dir < 0 {
			next.cursor = len(next.items) - 1
		}
		next.clampScroll()
		return
	}
}

// focusedList returns the list box with the focus, or nil.
func (m *addVarDialogModel) focusedList() *addVarList {
	switch m.focus {
	case addVarFocusTemplates:
		return &m.templates
	case addVarFocusStock:
		return &m.stock
	case addVarFocusManage:
		return &m.manage
	}
	return nil
}

// focusList moves the focus to list box l.
func (m *addVarDialogModel) focusList(l *addVarList) {
	switch l {
	case &m.stock:
		m.focus = addVarFocusStock
	case &m.manage:
		m.focus = addVarFocusManage
	default:
		m.focus = addVarFocusTemplates
	}
	m.input.Blur()
}

// listForHit returns the list box a hit region belongs to, or the focused
// one when the hit is none of them.
func (m *addVarDialogModel) listForHit(hit *displayengine.HitRegion) *addVarList {
	if hit != nil {
		for _, l := range m.lists() {
			if l.matchesHit(hit.ID) {
				return l
			}
		}
	}
	return m.focusedList()
}

// draggingList returns the list box whose scrollbar thumb is being dragged,
// or nil.
func (m *addVarDialogModel) draggingList() *addVarList {
	for _, l := range m.lists() {
		if l.sbDrag.Dragging {
			return l
		}
	}
	return nil
}

// wheelList moves list l's cursor a row for a wheel turn.
func wheelList(l *addVarList, button tea.MouseButton) {
	switch button {
	case tea.MouseWheelDown:
		l.moveCursor(+1)
	case tea.MouseWheelUp:
		l.moveCursor(-1)
	}
}

func (m *addVarDialogModel) cycleFocus(dir int) {
	order := []addVarFocus{addVarFocusInput, addVarFocusTemplates, addVarFocusManage, addVarFocusStock, addVarFocusCreate, addVarFocusReset, addVarFocusCancel, addVarFocusExit}
	cur := 0
	for i, f := range order {
		if f == m.focus {
			cur = i
			break
		}
	}
	// Skip a list box with nothing to pick, the name box and templates
	// while stock variables are checked, and Create and Reset while
	// disabled.
	next := cur
	for {
		next = ((next + dir) + len(order)) % len(order)
		switch order[next] {
		case addVarFocusInput, addVarFocusTemplates:
			if m.checkedCount() > 0 {
				continue
			}
		case addVarFocusCreate:
			if m.createDisabled() {
				continue
			}
		case addVarFocusReset:
			if !m.hasEntries() {
				continue
			}
		}
		if (order[next] != addVarFocusTemplates || len(m.templates.items) > 0) &&
			(order[next] != addVarFocusStock || len(m.stock.items) > 0) &&
			(order[next] != addVarFocusManage || len(m.manage.items) > 0) {
			break
		}
	}
	m.focus = order[next]
	if m.focus == addVarFocusInput {
		m.input.Focus()
	} else {
		m.input.Blur()
	}
}

func (m *addVarDialogModel) closeWith(result any) tea.Cmd {
	return func() tea.Msg { return displayengine.CloseDialogMsg{Result: result} }
}

func (m *addVarDialogModel) cancelOrConfirm() tea.Cmd {
	return func() tea.Msg {
		question := "Discard the variable name you entered?"
		switch {
		case !m.hasEntries():
			return displayengine.CloseDialogMsg{}
		case m.checkedCount() > 0 && m.nameTyped():
			question = "Discard the variable name and the checked variables?"
		case m.checkedCount() > 0:
			question = "Discard the checked variables?"
		}
		return tui.ShowConfirmDialogMsg{
			Title:      "Discard Input",
			Question:   question,
			DefaultYes: false,
			OnResult: func(confirmed bool) tea.Cmd {
				if !confirmed {
					return nil
				}
				return func() tea.Msg { return displayengine.CloseDialogMsg{} }
			},
		}
	}
}

// EscapeAction implements tui.EscapeActioner: same as clicking Cancel.
func (m *addVarDialogModel) EscapeAction() tea.Cmd {
	return m.cancelOrConfirm()
}

// createDisabled reports whether Create would do nothing: no stock
// variable checked, and the name is invalid (see nameProblem) or nothing is
// typed after the prefix.
func (m *addVarDialogModel) createDisabled() bool {
	if m.checkedCount() > 0 {
		return false
	}
	val := strings.TrimSpace(m.input.Value())
	return val == "" || val == m.prefix || m.nameProblem() != ""
}

func (m *addVarDialogModel) submit() tea.Cmd {
	if vars, defaults := m.checkedVars(); len(vars) > 0 {
		return m.closeWith(envAddStockVarsMsg{vars: vars, defaults: defaults})
	}
	if m.createDisabled() {
		return nil
	}
	return m.closeWith(envAddVarMsg{key: strings.TrimSpace(m.input.Value())})
}

// goesTo reports whether the typed name is already in the file, so Create
// goes to its line instead of adding it (see envAddVarMsg).
func (m *addVarDialogModel) goesTo() bool {
	return m.exists != nil && m.exists(strings.TrimSpace(m.input.Value()))
}

// createLabel is the Create button's label: "Add N Variables" while stock
// variables are checked, "Go To" for a name already in the file.
func (m *addVarDialogModel) createLabel() string {
	switch n := m.checkedCount(); {
	case n == 1:
		return "Add 1 Variable"
	case n > 1:
		return "Add " + strconv.Itoa(n) + " Variables"
	case m.goesTo():
		return "Go To"
	}
	return "Create"
}

// createHelp is the Create button's help line.
func (m *addVarDialogModel) createHelp() string {
	if m.checkedCount() > 0 {
		return "Add the checked stock variables with their default values."
	}
	if m.goesTo() {
		return "This variable is already in the file: go to its line in the editor."
	}
	return "Create the new variable with the entered name."
}

// confirmExit asks before quitting: the editor's question when opened
// from it (see exitAction), else the standard one.
func (m *addVarDialogModel) confirmExit() tea.Cmd {
	if m.exitAction != nil {
		return m.exitAction()
	}
	return tui.ConfirmExitAction()
}

func (m *addVarDialogModel) selectItem(l *addVarList, idx int) tea.Cmd {
	if idx < 0 || idx >= len(l.items) {
		return nil
	}
	switch l.items[idx].kind {
	case addVarKindTemplate:
		if l.disabled {
			return nil
		}
		m.input.SetValue(l.items[idx].name)
		m.input.CursorEnd()
		m.focus = addVarFocusInput
		m.input.Focus()
	case addVarKindStock, addVarKindAll:
		m.toggle(l, idx)
	}
	return nil
}

// toggle flips row idx's checkbox in checkbox list l; on the All row, it
// checks every stock variable in it, or unchecks them when they're all
// checked. Checking a Management row (APP__ENABLED) also checks the stock
// variables the app's template has; unchecking it leaves them.
func (m *addVarDialogModel) toggle(l *addVarList, idx int) {
	items := l.items
	if idx < 0 || idx >= len(items) {
		return
	}
	switch items[idx].kind {
	case addVarKindAll:
		on := !items[idx].checked
		for i := range items {
			if items[i].inAll {
				items[i].checked = on
			}
		}
	default:
		items[idx].checked = !items[idx].checked
		if l == &m.manage && items[idx].checked {
			for i := range m.stock.items {
				if m.stock.items[i].inTemplate {
					m.stock.items[i].checked = true
				}
			}
		}
	}
	m.syncChecks()
}

// syncChecks keeps the All row's checkbox and label, and the name box and
// templates, in step with the checked stock variables: while any is
// checked, Create adds them, so the name box and templates are disabled.
func (m *addVarDialogModel) syncChecks() {
	checked, total := 0, 0
	for _, it := range m.stock.items {
		if it.kind == addVarKindStock && it.inAll {
			total++
			if it.checked {
				checked++
			}
		}
	}
	for i := range m.stock.items {
		if it := &m.stock.items[i]; it.kind == addVarKindAll {
			it.checked = total > 0 && checked == total
			it.some = checked > 0 && checked < total
			it.label = "All (" + strconv.Itoa(checked) + " of " + strconv.Itoa(total) + ")"
		}
	}
	disabled := m.checkedCount() > 0
	m.templates.disabled = disabled
	m.inputSection.SetDisabled(disabled)
	title := "Variable Name"
	if disabled {
		title += " (uncheck the stock variables to type a name)"
		m.input.Blur()
		if m.focus == addVarFocusInput || m.focus == addVarFocusTemplates {
			m.focus = addVarFocusStock
			if len(m.stock.items) == 0 {
				m.focus = addVarFocusManage
			}
		}
	}
	m.inputSection.SetTitle(title)
}

// checkedItems returns the checked stock variables, in both checkbox lists.
func (m *addVarDialogModel) checkedItems() []addVarItem {
	var out []addVarItem
	for _, l := range []*addVarList{&m.manage, &m.stock} {
		for _, it := range l.items {
			if it.kind == addVarKindStock && it.checked {
				out = append(out, it)
			}
		}
	}
	return out
}

// checkedCount returns how many stock variables are checked.
func (m *addVarDialogModel) checkedCount() int { return len(m.checkedItems()) }

// checkedVars returns the checked stock variables and their defaults.
func (m *addVarDialogModel) checkedVars() ([]string, map[string]string) {
	var vars []string
	defaults := map[string]string{}
	for _, it := range m.checkedItems() {
		vars = append(vars, it.name)
		defaults[it.name] = it.subLabel
	}
	return vars, defaults
}

func (m *addVarDialogModel) HelpText() string {
	if l := m.focusedList(); l != nil && l.cursor < len(l.items) {
		return l.items[l.cursor].help
	}
	return ""
}

func (m *addVarDialogModel) SetFocused(f bool) { m.focused = f }

// ClearProcessingState stops the button spinner; AppModel calls it when a
// dialog this one opened closes (e.g. Exit's prompt, answered No).
func (m *addVarDialogModel) ClearProcessingState() { m.buttons.Clear() }

func (m *addVarDialogModel) Title() string { return "Add Variable" }

// IsDragging reports a drag in progress: a list's scrollbar thumb,
// or a text selection in the name box.
func (m *addVarDialogModel) IsDragging() bool {
	return m.draggingList() != nil || m.input.IsSelecting()
}

func (m *addVarDialogModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	m.recalc()
}

func (m *addVarDialogModel) recalc() {
	m.layout()
}

// addVarLayout is where the dialog's parts go, in rows from its top.
type addVarLayout struct {
	useLarge  bool // a large title bar
	heading   string
	btnH      int
	inputTop  int // the name box
	tplTop    int // the Variable Templates box
	tplH      int
	manageTop int // the Management box; manageH is 0 when it isn't shown
	manageH   int
	stockTop  int // the Stock Variables box
	stockH    int
}

// layout works out where the dialog's parts go and sizes the list boxes to
// fit: the templates and Management boxes take their rows (Management only
// when it has any), the stock box the rest, and when the stock box would
// drop below one row, the others shrink too.
func (m *addVarDialogModel) layout() addVarLayout {
	ctx := displayengine.GetActiveContext()
	contentW := m.innerWidth()
	sInnerW := contentW - 2
	heading := strings.TrimRight(ctx.Dialog.Padding(1, 2).Width(contentW).Render(theme.ToANSI(FormatMenuHeading(MenuHeadingParams{
		AppName:        m.appName,
		AppDescription: m.appDesc,
	}, contentW), "")), "\n")
	headingH := lipgloss.Height(heading)
	btnH := displayengine.ButtonRowHeight(contentW, 0, displayengine.ButtonSpec{Text: m.createLabel()}, displayengine.ButtonSpec{Text: "Cancel"}, displayengine.ButtonSpec{Text: "Exit"})

	// The outer border, heading, name box, the two list boxes' borders and
	// the buttons; a large title bar needs 3 rows left after them.
	titleBudget := m.height - 2 - headingH - addVarInputBoxHeight - 4 - btnH
	useLarge, _ := displayengine.DecideLargeTitleBar(ctx.LargeTitleBars, titleBudget, 3)
	largeOverhead := 0
	if useLarge {
		largeOverhead = displayengine.LargeTitleBarOverhead
	}

	m.templates.setWidth(sInnerW)
	m.stock.setWidth(sInnerW)
	m.manage.setWidth(sInnerW)
	avail := m.height - 2 - largeOverhead - headingH - addVarInputBoxHeight - btnH
	tplH := max(m.templates.totalRows(), 1) + 2
	manageH := 0
	if len(m.manage.items) > 0 {
		manageH = m.manage.totalRows() + 2
	}
	stockH := avail - tplH - manageH
	if stockH < 3 {
		stockH = 3
		rest := avail - stockH
		if manageH > 0 {
			manageH = min(manageH, max(rest-3, 3))
		}
		tplH = max(rest-manageH, 3)
	}
	m.templates.setHeight(tplH)
	m.stock.setHeight(stockH)
	if manageH > 0 {
		m.manage.setHeight(manageH)
	}

	inputTop := 1 + largeOverhead + headingH
	tplTop := inputTop + addVarInputBoxHeight
	return addVarLayout{
		useLarge:  useLarge,
		heading:   heading,
		btnH:      btnH,
		inputTop:  inputTop,
		tplTop:    tplTop,
		tplH:      tplH,
		manageTop: tplTop + tplH,
		manageH:   manageH,
		stockTop:  tplTop + tplH + manageH,
		stockH:    stockH,
	}
}

func (m *addVarDialogModel) IsMaximized() bool { return true }

// MinHeight returns the minimum content-area height for the Add Variable dialog.
// Breakdown: outer border(2) + heading min(3) + varName box(3) + two list boxes min(3 each) + flat buttons(1) = 15.
// Increases by LargeTitleBarOverhead when large titlebars are enabled.
func (m *addVarDialogModel) MinHeight() int {
	base := 15
	if displayengine.GetActiveContext().LargeTitleBars {
		base += displayengine.LargeTitleBarOverhead
	}
	return base
}

func (m *addVarDialogModel) innerWidth() int {
	w := m.width - 2
	if w < 20 {
		w = 20
	}
	return w
}

// GetInputCursor returns the hardware cursor position relative to the dialog's
// top-left corner, cursor shape, and whether to show it.
func (m *addVarDialogModel) GetInputCursor() (relX, relY int, shape tea.CursorShape, ok bool) {
	if m.focus != addVarFocusInput || !m.input.Focused() {
		return 0, 0, tea.CursorBar, false
	}
	relX = 1 + m.inputSection.InputCursorX() // inside the dialog's border
	relY = m.inputRelY
	if m.input.IsOverwrite() {
		shape = tea.CursorBlock
	} else {
		shape = tea.CursorBar
	}
	return relX, relY, shape, true
}

func (m *addVarDialogModel) ViewString() string {
	if m.width == 0 {
		return ""
	}
	ctx := displayengine.GetActiveContext()
	contentW := m.innerWidth()
	sInnerW := contentW - 2 // inner width of each bordered section
	lay := m.layout()

	// "Variable Name": an input section, focused while the focus is on it.
	m.inputSection.SetSubFocused(m.focus == addVarFocusInput)
	m.inputSection.SetSize(contentW, addVarInputBoxHeight)
	// The field changes outside the section (templates, Focus/Blur).
	m.inputSection.InvalidateCache()
	// Why the typed name can't be created, at the bottom border's right.
	problem := ""
	if p := m.nameProblem(); p != "" && m.checkedCount() == 0 {
		problem = displayengine.SemanticRawStyle("EnvInvalid").Render(p)
	}
	m.inputSection.SetBottomBorderRightLabel(problem)
	varNameSection := strings.TrimRight(m.inputSection.ViewString(), "\n")

	templatesSection := m.templates.render(sInnerW, lay.tplH, m.focus == addVarFocusTemplates, ctx)
	boxes := []string{templatesSection}
	if lay.manageH > 0 {
		boxes = append(boxes, m.manage.render(sInnerW, lay.manageH, m.focus == addVarFocusManage, ctx))
	}
	boxes = append(boxes, m.stock.render(sInnerW, lay.stockH, m.focus == addVarFocusStock, ctx))

	buttonRow := strings.TrimRight(displayengine.RenderCenteredButtonsCtx(contentW, ctx, m.buttonSpecs()...), "\n")

	parts := append(append([]string{lay.heading, varNameSection}, boxes...), buttonRow)
	return displayengine.RenderDialogWithTypeAndWidgets("Add Variable", lipgloss.JoinVertical(lipgloss.Left, parts...), m.focused || m.TitleBarFocused(), m.height, displayengine.DialogTypeInfo, m.State())
}

func (m *addVarDialogModel) View() tea.View {
	return tea.NewView(m.ViewString())
}

func (m *addVarDialogModel) Layers() []*lipgloss.Layer {
	return []*lipgloss.Layer{
		lipgloss.NewLayer(m.ViewString()).Z(displayengine.ZScreen).ID("addvar_dialog"),
	}
}

func (m *addVarDialogModel) GetHitRegions(offsetX, offsetY int) []displayengine.HitRegion {
	ctx := displayengine.GetActiveContext()
	contentW := m.innerWidth()
	lay := m.layout()
	useLarge := lay.useLarge

	// The name box's text row is below its top border.
	m.inputRelY = lay.inputTop + 1
	regions := m.inputSection.ExtraHitRegions(offsetX+1, offsetY+lay.inputTop, displayengine.ZDialog)
	regions = append(regions, m.templates.hitRegions(offsetX+1, offsetY+lay.tplTop, contentW, displayengine.ZDialog+5)...)
	regions = append(regions, m.stock.hitRegions(offsetX+1, offsetY+lay.stockTop, contentW, displayengine.ZDialog+5)...)
	if lay.manageH > 0 {
		regions = append(regions, m.manage.hitRegions(offsetX+1, offsetY+lay.manageTop, contentW, displayengine.ZDialog+5)...)
	}

	// Dialog background
	regions = append(regions, displayengine.HitRegion{
		ID:     "addvar_dialog",
		X:      offsetX,
		Y:      offsetY,
		Width:  m.width,
		Height: m.height,
		ZOrder: displayengine.ZDialog,
		Label:  "Add Variable",
		Help: &displayengine.HelpContext{
			ScreenName: "Add Variable",
			PageTitle:  "Description",
			PageText:   "Enter a name for the new environment variable.",
		},
	})

	btnH := lay.btnH
	buttonY := m.height - 1 - btnH
	regions = append(regions, displayengine.HitRegion{
		ID:     "addvar_buttons",
		X:      offsetX + 1,
		Y:      offsetY + buttonY,
		Width:  contentW,
		Height: btnH,
		ZOrder: displayengine.ZDialog + 5,
		Label:  "Actions",
		Help: &displayengine.HelpContext{
			ScreenName: "Add Variable",
			PageTitle:  "Description",
			PageText:   "Enter a name for the new environment variable.",
		},
	})
	regions = append(regions, displayengine.GetButtonHitRegions(
		displayengine.HelpContext{
			ScreenName: "Add Variable",
			PageTitle:  "Description",
			PageText:   "Enter a name for the new environment variable.",
		},
		"addvar_dialog", offsetX+1, offsetY+buttonY, contentW, displayengine.ZDialog+20,
		m.buttonSpecs()...,
	)...)

	// Title widget regions
	activeW := m.ActiveWidgets()
	widgetStr := displayengine.BuildInactiveTitleWidgetsFor(activeW, ctx)
	widgetWidth := lipgloss.Width(displayengine.GetPlainText(widgetStr))
	widgetsStartX := offsetX + m.width - 1 - 1 - widgetWidth
	widgetY := displayengine.TitleBarWidgetY(offsetY, useLarge)
	regions = append(regions, displayengine.TitleBarWidgetRegions("addvar_dialog", activeW, widgetsStartX, widgetY, displayengine.ZDialog)...)

	return regions
}

func (m *addVarDialogModel) AdvanceSpinners(now time.Time) bool {
	return m.buttons.AdvanceSpinner(now)
}
