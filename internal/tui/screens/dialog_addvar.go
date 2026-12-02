package screens

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/tui/components/sinput"
)

// addVarItemKind classifies each row in the Add Variable list.
type addVarItemKind int

const (
	addVarKindTemplate addVarItemKind = iota // prefix template — fills input on select
	addVarKindAddAll                         // "Add All Stock Variables" action
	addVarKindStock                          // individual stock variable
)

type addVarItem struct {
	kind     addVarItemKind
	name     string   // full var name or prefix
	label    string   // display text: a template's prefix, a stock variable's name, an Add All row's label
	tag      string   // a template's category (e.g. "Port", "Volume"), shown as its name
	subLabel string   // default value for stock, shown beside the name
	note     string   // shown after the value, e.g. "(deleted)" for a line staged for deletion
	addVars  []string // the variables an Add All row adds
	help     string
}

type addVarFocus int

const (
	addVarFocusInput addVarFocus = iota
	addVarFocusTemplates
	addVarFocusStock
	addVarFocusCreate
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

	focus addVarFocus

	// addAllDefaults holds the default of every variable an Add All row adds.
	addAllDefaults map[string]string

	// exists reports whether a name is already in the file (not staged for
	// deletion); Create reads "Go To" for one. Nil: nothing is.
	exists func(name string) bool
}

// newAddVarDialog constructs the Add Variable dialog.
func newAddVarDialog(
	appName, appDesc string,
	templates []struct{ prefix, label, tag, help string },
	stockItems []addVarItem,
	addAllVars []string,
	addAllDefaults map[string]string,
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
	// Stock items left out of Add All (APP__ENABLED) get an Add All row of
	// their own that adds them with the rest, in place of their own row;
	// with nothing else to add they keep their row.
	var stock, listed []addVarItem
	defaults := make(map[string]string, len(addAllDefaults))
	for k, v := range addAllDefaults {
		defaults[k] = v
	}
	if len(addAllVars) > 0 {
		stock = append(stock, addVarItem{
			kind:    addVarKindAddAll,
			label:   "Add All Stock Variables",
			help:    "Add all stock variables listed below with their default values.",
			addVars: addAllVars,
		})
	}
	for _, it := range stockItems {
		if _, inAll := addAllDefaults[it.name]; inAll || len(addAllVars) == 0 {
			listed = append(listed, it)
			continue
		}
		defaults[it.name] = it.subLabel
		stock = append(stock, addVarItem{
			kind:    addVarKindAddAll,
			label:   "Add All Stock Variables + " + it.name,
			note:    it.note,
			help:    "Add all stock variables listed below and " + it.name + " with their default values. " + it.help,
			addVars: append(append([]string(nil), addAllVars...), it.name),
		})
	}
	stock = append(stock, listed...)

	m := &addVarDialogModel{
		appName:      appName,
		appDesc:      appDesc,
		input:        inp,
		inputSection: section,
		templates:    addVarList{id: "addvar_templates", title: "Variable Templates", items: tplItems},
		stock: addVarList{id: "addvar_stock", title: "Stock Variables", items: stock,
			empty: "All stock variables are already in the file."},
		focus:          addVarFocusInput,
		addAllDefaults: defaults,
	}
	m.buttons = displayengine.NewButtonRow([]displayengine.ButtonDef{
		{Label: "Create", ZoneID: "Create"},
		{Label: "Cancel", ZoneID: "Cancel"},
		{Label: "Exit", ZoneID: "Exit"},
	})
	return m
}

func (m *addVarDialogModel) Init() tea.Cmd {
	return sinput.Blink
}

func (m *addVarDialogModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if tickCmd, ok := m.buttons.Update(msg); ok {
		return m, tickCmd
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

	case tea.KeyPressMsg:
		if handled, cmd := m.HandleTitleBarKey(msg, nil); handled {
			m.focus = addVarFocusCancel
			return m, tea.Batch(cmd, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm()))
		}
		switch {
		case key.Matches(msg, displayengine.Keys.Esc):
			m.focus = addVarFocusCancel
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
			// Up from the first stock variable steps into the templates.
			if l := m.focusedList(); l != nil && !l.moveCursor(-1) && l == &m.stock && len(m.templates.items) > 0 {
				m.focus = addVarFocusTemplates
				m.templates.cursor = len(m.templates.items) - 1
				m.templates.clampScroll()
			}
			return m, nil

		case key.Matches(msg, displayengine.Keys.Down):
			// Down from the last template steps into the stock variables.
			if l := m.focusedList(); l != nil && !l.moveCursor(+1) && l == &m.templates && len(m.stock.items) > 0 {
				m.focus = addVarFocusStock
				m.stock.cursor = 0
				m.stock.clampScroll()
			}
			return m, nil

		case key.Matches(msg, displayengine.Keys.Left), key.Matches(msg, displayengine.Keys.Right):
			switch m.focus {
			case addVarFocusCreate:
				m.focus = addVarFocusCancel
				return m, nil
			case addVarFocusCancel:
				m.focus = addVarFocusExit
				return m, nil
			case addVarFocusExit:
				m.focus = addVarFocusCreate
				return m, nil
			}
			// When focus is on input, fall through to input routing below

		case msg.String() == "space" && m.focusedList() != nil:
			// Space copies the selected name into the input and switches focus.
			l := m.focusedList()
			return m, m.selectItem(l, l.cursor)

		case key.Matches(msg, displayengine.Keys.Enter):
			switch m.focus {
			case addVarFocusInput:
				m.focus = addVarFocusCreate
				return m, m.buttons.SetProcessing("Create", m.submit())
			case addVarFocusTemplates, addVarFocusStock:
				return m, nil
			case addVarFocusCreate:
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
		if l := m.listForHit(msg.Hit); l != nil {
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
		// The name box: clicks, drags, right-click and INS/OVR.
		if strings.HasPrefix(msg.ID, addVarInputID+".") {
			if msg.Button == tea.MouseLeft {
				m.focus = addVarFocusInput
				m.input.Focus()
			}
			return m, m.updateSection(msg)
		}
		if msg.Button == tea.MouseLeft && strings.HasSuffix(msg.ID, "."+displayengine.IDTitleWidgetClose) {
			m.BlurTitleBar()
			m.focus = addVarFocusCancel
			return m, m.buttons.SetProcessing("Cancel", m.cancelOrConfirm())
		}
		if msg.Button == tea.MouseLeft && strings.HasSuffix(msg.ID, "."+displayengine.IDTitleWidgetHelp) {
			m.BlurTitleBar()
			return m, func() tea.Msg { return displayengine.TriggerHelpMsg{ScreenLevelOnly: true} }
		}
		// Hover focus from wheel routing: focus the list under the mouse
		// without selecting.
		if msg.Button == displayengine.HoverButton && msg.ID == displayengine.IDListPanel {
			if l := m.listForHit(msg.Hit); l != nil {
				m.focusList(l)
			}
			return m, nil
		}
		if msg.Button == tea.MouseLeft {
			if strings.HasSuffix(msg.ID, ".Create") {
				m.focus = addVarFocusCreate
				return m, m.buttons.SetProcessing("Create", m.submit())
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

// updateInput passes msg to the name field and keeps the result.
func (m *addVarDialogModel) updateInput(msg tea.Msg) tea.Cmd {
	inp, cmd := m.input.Update(msg)
	*m.input = inp
	return cmd
}

// updateSection passes msg to the name box's input section, which handles
// its clicks, drags, right-click and INS/OVR label.
func (m *addVarDialogModel) updateSection(msg tea.Msg) tea.Cmd {
	_, cmd := m.inputSection.Update(msg)
	return cmd
}

// lists returns the dialog's list boxes, top to bottom.
func (m *addVarDialogModel) lists() []*addVarList {
	return []*addVarList{&m.templates, &m.stock}
}

// focusedList returns the list box with the focus, or nil.
func (m *addVarDialogModel) focusedList() *addVarList {
	switch m.focus {
	case addVarFocusTemplates:
		return &m.templates
	case addVarFocusStock:
		return &m.stock
	}
	return nil
}

// focusList moves the focus to list box l.
func (m *addVarDialogModel) focusList(l *addVarList) {
	m.focus = addVarFocusTemplates
	if l == &m.stock {
		m.focus = addVarFocusStock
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
	order := []addVarFocus{addVarFocusInput, addVarFocusTemplates, addVarFocusStock, addVarFocusCreate, addVarFocusCancel, addVarFocusExit}
	cur := 0
	for i, f := range order {
		if f == m.focus {
			cur = i
			break
		}
	}
	// Skip a list box with nothing to pick.
	next := cur
	for {
		next = ((next + dir) + len(order)) % len(order)
		if (order[next] != addVarFocusTemplates || len(m.templates.items) > 0) &&
			(order[next] != addVarFocusStock || len(m.stock.items) > 0) {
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
		if m.input.Value() == "" {
			return displayengine.CloseDialogMsg{}
		}
		return tui.ShowConfirmDialogMsg{
			Title:      "Discard Input",
			Question:   "Discard the variable name you entered?",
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

func (m *addVarDialogModel) submit() tea.Cmd {
	val := strings.TrimSpace(m.input.Value())
	if val == "" {
		return nil
	}
	return m.closeWith(envAddVarMsg{key: val})
}

// goesTo reports whether the typed name is already in the file, so Create
// goes to its line instead of adding it (see envAddVarMsg).
func (m *addVarDialogModel) goesTo() bool {
	return m.exists != nil && m.exists(strings.TrimSpace(m.input.Value()))
}

// createLabel is the Create button's label: "Go To" for a name already in
// the file.
func (m *addVarDialogModel) createLabel() string {
	if m.goesTo() {
		return "Go To"
	}
	return "Create"
}

// createHelp is the Create button's help line.
func (m *addVarDialogModel) createHelp() string {
	if m.goesTo() {
		return "This variable is already in the file: go to its line in the editor."
	}
	return "Create the new variable with the entered name."
}

func (m *addVarDialogModel) confirmExit() tea.Cmd {
	return func() tea.Msg { return tui.QuitMsg{} }
}

func (m *addVarDialogModel) selectItem(l *addVarList, idx int) tea.Cmd {
	if idx < 0 || idx >= len(l.items) {
		return nil
	}
	item := l.items[idx]
	switch item.kind {
	case addVarKindTemplate, addVarKindStock:
		m.input.SetValue(item.name)
		m.input.CursorEnd()
		m.focus = addVarFocusInput
		m.input.Focus()
	case addVarKindAddAll:
		return m.closeWith(envAddAllStockMsg{vars: item.addVars, defaults: m.addAllDefaults})
	}
	return nil
}

func (m *addVarDialogModel) HelpText() string {
	if l := m.focusedList(); l != nil && l.cursor < len(l.items) {
		return l.items[l.cursor].help
	}
	return ""
}

func (m *addVarDialogModel) SetFocused(f bool) { m.focused = f }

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
	useLarge bool // a large title bar
	heading  string
	btnH     int
	inputTop int // the name box
	tplTop   int // the Variable Templates box
	tplH     int
	stockTop int // the Stock Variables box
	stockH   int
}

// layout works out where the dialog's parts go and sizes the list boxes to
// fit: the templates box takes its rows, the stock box the rest, and when
// the stock box would drop below one row, the templates box shrinks too.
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
	avail := m.height - 2 - largeOverhead - headingH - addVarInputBoxHeight - btnH
	tplH := max(m.templates.totalRows(), 1) + 2
	stockH := avail - tplH
	if stockH < 3 {
		stockH = 3
		tplH = max(avail-stockH, 3)
	}
	m.templates.setHeight(tplH)
	m.stock.setHeight(stockH)

	inputTop := 1 + largeOverhead + headingH
	tplTop := inputTop + addVarInputBoxHeight
	return addVarLayout{
		useLarge: useLarge,
		heading:  heading,
		btnH:     btnH,
		inputTop: inputTop,
		tplTop:   tplTop,
		tplH:     tplH,
		stockTop: tplTop + tplH,
		stockH:   stockH,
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
	varNameSection := strings.TrimRight(m.inputSection.ViewString(), "\n")

	templatesSection := m.templates.render(sInnerW, lay.tplH, m.focus == addVarFocusTemplates, ctx)
	stockSection := m.stock.render(sInnerW, lay.stockH, m.focus == addVarFocusStock, ctx)

	avBtnSpecs := m.buttons.ApplySpinner([]displayengine.ButtonSpec{
		{Text: m.createLabel(), Active: m.focus == addVarFocusInput || m.focus == addVarFocusCreate || m.buttons.IsProcessingID("Create"), ZoneID: "Create"},
		{Text: "Cancel", Active: m.focus == addVarFocusCancel || m.buttons.IsProcessingID("Cancel"), ZoneID: "Cancel"},
		{Text: "Exit", Active: m.focus == addVarFocusExit || m.buttons.IsProcessingID("Exit"), ZoneID: "Exit"},
	})
	buttonRow := strings.TrimRight(displayengine.RenderCenteredButtonsCtx(contentW, ctx, avBtnSpecs...), "\n")

	parts := []string{lay.heading, varNameSection, templatesSection, stockSection, buttonRow}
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
		displayengine.ButtonSpec{Text: m.createLabel(), ZoneID: "Create", Help: m.createHelp()},
		displayengine.ButtonSpec{Text: "Cancel", ZoneID: "Cancel", Help: "Cancel and return to the editor."},
		displayengine.ButtonSpec{Text: "Exit", ZoneID: "Exit", Help: "Exit the application."},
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
