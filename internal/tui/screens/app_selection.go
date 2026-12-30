package screens

import (
	"context"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/clip"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/tui/glyphs"
)

// columnLabel renders a column label as the focused column header shows it.
func columnLabel(label string) string {
	l, r := ">", "<"
	if displayengine.GetActiveContext().LineCharacters {
		l, r = "▸", "◂"
	}
	return "{{|TitleFocusIndicator|}}" + l + "{{[-]}}{{|TitleCheckboxFocused|}}" + label + "{{[-]}}{{|TitleFocusIndicator|}}" + r + "{{[-]}}"
}

// legendCheckbox renders a checkbox glyph with the theme tags a focused
// Add/Enable checkbox uses; the unfocused tags may be empty.
func legendCheckbox(on bool) string {
	state := "Off"
	glyph := glyphs.CheckOffAscii
	if on {
		state = "On"
		glyph = glyphs.CheckOnAscii
	}
	if displayengine.GetActiveContext().LineCharacters {
		glyph = glyphs.CheckOff
		if on {
			glyph = glyphs.CheckOn
		}
	}
	runes := []rune(glyph)
	bracket := "{{|CheckboxBrackets" + state + "Focused|}}"
	return bracket + string(runes[0]) + "{{[-]}}" +
		"{{|Checkbox" + state + "Focused|}}" + string(runes[1:len(runes)-1]) + "{{[-]}}" +
		bracket + string(runes[len(runes)-1]) + "{{[-]}}"
}

func getAppSelectionLegend() string {
	cbChecked, cbUnchecked := legendCheckbox(true), legendCheckbox(false)

	// Line 1: Gutter markers
	parts := []string{
		"| {{|MarkerAdded|}}+{{[-]}} Added",
		"{{|MarkerDeleted|}}-{{[-]}} Removed",
		"{{|MarkerModified|}}r{{[-]}} Referenced",
		"{{|MarkerAdded|}}R{{[-]}} Referenced \u0026 Added",
		"{{|MarkerAdded|}}E{{[-]}} Enabled",
		"{{|MarkerDeleted|}}D{{[-]}} Disabled |",
	}
	line1 := strings.Join(parts, " | ")

	// Line 2: Focus markers and Checkbox Simulation
	parts2 := []string{
		"| " + columnLabel(displayengine.ColAddLabel) + " Add/Remove",
		columnLabel(displayengine.ColEnableLabel) + " Enable/Disable",
		cbChecked + " Checked",
		cbUnchecked + " Unchecked |",
	}
	line2 := strings.Join(parts2, " | ")

	return line2 + "\n" + line1
}

// columnHelp is the action and help of App Select's checkbox columns: the
// title of a checkbox's menu and help, and the text above the app's own.
var columnHelp = map[displayengine.CheckboxColumn]struct{ title, text string }{
	displayengine.ColAdd: {"Add/Remove", "Ticked, the app is added: applying puts its variables in your .env files, " +
		"enabled or not as its Enable box says. Unticking an added app removes it, and its variables, when you apply."},
	displayengine.ColEnable: {"Enable/Disable", "Ticked, the app is enabled: compose runs its container. " +
		"Unticked, it stays added with its settings kept, and compose leaves it out."},
}

// AppSelectionScreen is the list to add, remove, enable and disable apps in, and
// their instances.
type AppSelectionScreen struct {
	*displayengine.MenuModel
	conf config.AppConfig

	// apps is how the files had the apps when the list loaded, nil until then.
	// What's ticked or unticked since are the changes.
	apps  map[string]appState
	ready bool // the list has loaded

	// edit is the instance's name being typed, nil when none is.
	edit *nameEdit

	// menuCol is the column a right-clicked row's menu is about, while
	// menuColSet; else its menu and help are about the active column.
	menuCol    displayengine.CheckboxColumn
	menuColSet bool
}

// NewAppSelectionScreen creates the app selection screen.
func NewAppSelectionScreen(conf config.AppConfig, isRoot bool, connType string) *AppSelectionScreen {
	menu := displayengine.NewMenuModel(
		"app-select",
		"Select Applications",
		"{{[-]}}Choose which apps you would like to install:\nUse {{|KeyCap|}}[up]{{[-]}}/{{|KeyCap|}}[down]{{[-]}} and {{|KeyCap|}}[space]{{[-]}} to select; {{|KeyCap|}}[alt+←/→]{{[-]}} to move between columns.",
		nil,
	)
	s := &AppSelectionScreen{MenuModel: menu, conf: conf}

	menu.SetMenuName("app-select")
	menu.SetConnType(connType)
	menu.SetHelpItemPrefix("App")
	menu.SetHelpLegend(getAppSelectionLegend())
	menu.SetItemHelpFunc(s.itemHelp)
	menu.SetItemDocFunc(appItemDoc)
	menu.SetItemLabelFunc(s.menuLabel)
	menu.SetContextMenuFunc(s.contextMenu)
	menu.SetOwnActivateItem(true)
	menu.SetUpdateInterceptor(s.intercept)

	buttons := []displayengine.ButtonDef{s.applyButton(), s.resetButton()}
	if !isRoot {
		buttons = append(buttons, displayengine.ButtonDef{Label: "Cancel", ZoneID: displayengine.IDBackButton,
			Action: displayengine.Do(s.leave), Help: "Return to the previous screen."})
		menu.SetDisabledEnterFallback(displayengine.IDBackButton)
	}
	menu.SetButtons(append(buttons, displayengine.ButtonDef{Label: "Exit", ZoneID: displayengine.IDExitButton,
		Action: tui.ConfirmExitAction(), Help: "Exit the application."}))
	menu.ConfigureWidgets(s.resetWidget(), displayengine.WidgetHelp, displayengine.WidgetClose)
	menu.SetFocusedItem(displayengine.FocusBtn)

	menu.SetGroupedMode(true)
	menu.SetVariableHeight(true)
	menu.SetMaximized(true)
	menu.SetSubMenuMode(false)
	menu.SetShowLockGutter(false)
	menu.SetActivityGutterWidth(2)
	menu.SetLoadingText(" ") // blank at first, see noticeSlowLoad
	return s
}

// applyButton applies the changes (adds, removes, enables, disables) and
// leaves; disabled with nothing to apply.
func (s *AppSelectionScreen) applyButton() displayengine.ButtonDef {
	return displayengine.ButtonDef{Label: "Apply", ZoneID: "btn-select",
		Action:   displayengine.Do(s.apply),
		Disabled: func() bool { return s.changes().empty() },
		Help:     "Apply the changes and return."}
}

// resetButton reloads the list as it is in the files, undoing the changes
// made here; disabled with nothing to undo.
func (s *AppSelectionScreen) resetButton() displayengine.ButtonDef {
	return displayengine.ButtonDef{Label: "Reset", ZoneID: displayengine.IDResetButton,
		Action:   s.loadApps(),
		Disabled: func() bool { return s.changes().empty() },
		Help:     "Undo the changes made here."}
}

// resetWidget is the title bar's reset icon: the Reset button's action,
// dim exactly while the button is disabled.
func (s *AppSelectionScreen) resetWidget() displayengine.WidgetDef {
	icon := displayengine.WidgetRefresh
	icon.ID = displayengine.IDTitleWidgetReset
	icon.Label = "Reset"
	icon.HelpText = "Undo the changes made here (alt+r)."
	icon.DisabledWhen = func() bool { return s.ButtonDisabled(displayengine.IDResetButton) }
	icon.Action = s.reset
	return icon
}

// reset presses the Reset button.
func (s *AppSelectionScreen) reset() tea.Cmd {
	return s.SetProcessingBtnDeferred(displayengine.IDResetButton, s.loadApps())
}

func (s *AppSelectionScreen) Init() tea.Cmd {
	return tea.Batch(s.MenuModel.Init(), s.noticeSlowLoad(), s.loadApps())
}

func (s *AppSelectionScreen) IsDestructive() bool { return true }
func (s *AppSelectionScreen) IsLoading() bool     { return !s.ready }

func (s *AppSelectionScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case appSelectLoadedMsg:
		return s, s.showApps(msg)
	case appSelectSlowMsg:
		if !s.ready {
			s.SetLoadingText("Loading...")
		}
		return s, nil
	case tui.RefreshAppsListMsg:
		// Reloading would lose what was changed here.
		if s.ready && !s.HasUnsavedChanges() {
			return s, s.loadApps()
		}
		return s, nil
	case tea.KeyPressMsg, displayengine.LayerHitMsg:
		// The marker of an instance just added goes with the next key or click.
		if i := slices.IndexFunc(s.GetItems(), func(it displayengine.MenuItem) bool { return it.IsNew }); i >= 0 {
			row := s.GetItems()[i]
			row.IsNew = false
			s.SetItem(i, row)
		}
	}
	_, cmd := s.MenuModel.Update(msg)
	return s, cmd
}

// showApps shows the list that loaded.
func (s *AppSelectionScreen) showApps(msg appSelectLoadedMsg) tea.Cmd {
	s.ready, s.apps, s.edit = true, msg.apps, nil
	s.SetLoadingText("")
	s.SetItems(msg.rows)
	s.Select(min(s.Index(), len(msg.rows)-1))
	s.ClearProcessingState() // that of Reset
	return notListed(msg.err)
}

// HelpText returns what the focused column of the selected row does.
func (s *AppSelectionScreen) HelpText() string {
	item := s.SelectedItem()
	if item.IsEditing || item.BaseApp == "" {
		return s.MenuModel.HelpText()
	}
	name := appenv.StyledDisplayName(context.Background(), item.BaseApp)
	if item.IsAddInstance {
		return "Add an instance of " + name
	}
	col := s.ActiveColumn()
	if col == displayengine.ColName {
		return "Go to documentation for " + name
	}
	switch {
	case item.IsGroupHeader:
		if col == displayengine.ColExpand {
			return "Enter instance list of " + name
		}
		return s.MenuModel.HelpText()
	case col == displayengine.ColExpand && item.IsSubItem:
		return "Rename instance of " + name
	case col == displayengine.ColExpand:
		return "Expand instance list of " + name
	}
	if item.IsSubItem {
		name = "instance of " + name
	}
	if col == displayengine.ColEnable {
		return "Enable or disable " + name
	}
	return "Add or remove " + name
}

// itemHelp returns what help tells about a row: what its focused box does, then
// about the app.
func (s *AppSelectionScreen) itemHelp(item displayengine.MenuItem) (title, text string) {
	title, text = appItemHelp(item)
	if col, ok := columnHelp[s.helpColumn()]; ok && item.IsCheckbox {
		text = strings.TrimSpace(col.text + "\n\n" + text)
	}
	return title, text
}

// menuLabel names what row item's menu and help are about: a checkbox's
// action, or "" for the row itself.
func (s *AppSelectionScreen) menuLabel(item displayengine.MenuItem) string {
	if col, ok := columnHelp[s.helpColumn()]; ok && item.IsCheckbox {
		return col.title + " " + displayengine.GetPlainText(item.Tag)
	}
	return ""
}

// helpColumn is the column a row's menu and help are about: the
// right-clicked one while its menu is built, else the active one.
func (s *AppSelectionScreen) helpColumn() displayengine.CheckboxColumn {
	if s.menuColSet {
		return s.menuCol
	}
	return s.ActiveColumn()
}

// GetInputCursor implements tui.InputCursorProvider: the terminal's cursor is
// where the name of an instance is typed.
func (s *AppSelectionScreen) GetInputCursor() (relX, relY int, shape tea.CursorShape, ok bool) {
	if s.edit == nil {
		return 0, 0, tea.CursorBar, false
	}
	id := displayengine.GetMenuItemID(s.ID(), s.editRow()) + "-expand"
	for _, r := range s.GetHitRegions(0, 0) {
		if r.ID == id {
			// After the "[" and what's typed.
			return r.X + 1 + lipgloss.Width(s.edit.label()), r.Y, tea.CursorBar, true
		}
	}
	return 0, 0, tea.CursorBar, false
}

// FocusTitleBar gives the title bar the focus, unless a name is being typed, which
// keeps the keys.
func (s *AppSelectionScreen) FocusTitleBar() {
	if s.edit == nil {
		s.MenuModel.FocusTitleBar()
	}
}

// toggle does what Space or a click does in column col of row idx.
func (s *AppSelectionScreen) toggle(idx int, col displayengine.CheckboxColumn) tea.Cmd {
	rows := s.GetItems()
	if idx < 0 || idx >= len(rows) {
		return nil
	}
	item := rows[idx]
	switch {
	case item.IsAddInstance:
		s.addInstance(item.BaseApp)
		return nil
	case !item.Selectable, item.IsEditing:
		return nil
	case col == displayengine.ColName:
		return tui.OpenAppLink(item.Metadata["docsURL"], "Docs Page")
	case col == displayengine.ColExpand:
		if item.IsGroupHeader {
			s.Select(idx + 1)
		} else {
			s.expand(item.BaseApp)
			s.tidy(item.BaseApp)
		}
		s.SetActiveColumn(displayengine.ColAdd)
		return nil
	case item.IsGroupHeader:
		return nil
	case col == displayengine.ColEnable:
		item.Enabled = !item.Enabled
		item.Checked = item.Checked || item.Enabled // enabling adds it
	default:
		item.Checked = !item.Checked
		item.Enabled = item.Checked // it's enabled once added
	}
	s.SetItem(idx, item)
	return nil
}

// move selects the next row in direction step (1 or -1): in the group while on one of
// its rows, else the next app's.
func (s *AppSelectionScreen) move(step int) {
	rows, idx := s.GetItems(), s.Index()
	inGroup := isGroupRow(rows[idx])
	for i := idx + step; i >= 0 && i < len(rows); i += step {
		if inGroup {
			if isGroupRow(rows[i]) {
				s.Select(i)
			}
			return
		}
		if isMainRow(rows[i]) {
			s.Select(i)
			s.tidy("")
			return
		}
	}
}

// moveToEnd selects the last row that move can get to in direction step.
func (s *AppSelectionScreen) moveToEnd(step int) {
	rows, idx := s.GetItems(), s.Index()
	inGroup := isGroupRow(rows[idx])
	last := idx
	for i := idx + step; i >= 0 && i < len(rows); i += step {
		if inGroup && !isGroupRow(rows[i]) {
			break
		}
		if inGroup || isMainRow(rows[i]) {
			last = i
		}
	}
	s.Select(last)
	if !inGroup {
		s.tidy("")
	}
}

// movePage scrolls a page in direction step, selecting the app that's then where
// the selected row was. In a group it's moveToEnd.
func (s *AppSelectionScreen) movePage(step int) {
	rows, idx := s.GetItems(), s.Index()
	if isGroupRow(rows[idx]) {
		s.moveToEnd(step)
		return
	}
	s.scrollPage(step)
}

// scrollPage is movePage for the scrollbar, which leaves a group.
func (s *AppSelectionScreen) scrollPage(step int) {
	page := s.Layout.ViewportHeight
	if page < 1 {
		page = 5
	}
	rows := s.GetItems()
	inView := max(s.RowOffsetForIndex(s.Index())-s.ViewStartY, 0)
	top := max(s.ViewStartY+step*page, 0)
	target := s.IndexForRowOffset(top + inView)
	for _, dir := range []int{step, -step} {
		i := target
		for i >= 0 && i < len(rows) && !isMainRow(rows[i]) {
			i += dir
		}
		if i >= 0 && i < len(rows) {
			s.Select(i)
			break
		}
	}
	s.ViewStartY = top
}

// intercept does what the list does differently from other menus, and reports
// false for the rest.
func (s *AppSelectionScreen) intercept(msg tea.Msg, _ *displayengine.MenuModel) (tea.Cmd, bool) {
	idx := s.Index()
	if idx < 0 || idx >= len(s.GetItems()) {
		return nil, false
	}
	switch msg := msg.(type) {
	case displayengine.ToggleFocusedMsg:
		return s.toggle(idx, s.ActiveColumn()), true
	case displayengine.LayerHitMsg:
		return s.click(msg)
	case tea.MouseWheelMsg:
		return nil, s.wheel(msg.Button)
	case displayengine.LayerWheelMsg:
		return nil, s.wheel(msg.Button)
	case tea.KeyPressMsg:
		if s.edit != nil {
			s.editKey(msg)
			return nil, true
		}
		if s.TitleBarFocused() {
			return nil, false
		}
		return s.key(msg)
	}
	return nil, false
}

// wheel moves the selection a row, and reports whether button is the wheel's.
func (s *AppSelectionScreen) wheel(button tea.MouseButton) bool {
	step := 1
	switch button {
	case tea.MouseWheelUp:
		step = -1
	case tea.MouseWheelDown:
	default:
		return false
	}
	if s.edit == nil {
		s.move(step)
	}
	return true
}

// click does what a click in the list does. It reports false for one elsewhere.
func (s *AppSelectionScreen) click(msg displayengine.LayerHitMsg) (tea.Cmd, bool) {
	if msg.Button != tea.MouseLeft && msg.Button != tea.MouseRight {
		return nil, false
	}
	if s.edit != nil {
		return nil, true
	}
	if msg.Button == tea.MouseLeft {
		switch {
		case strings.HasSuffix(msg.ID, ".sb.above"):
			s.scrollPage(-1)
			return nil, true
		case strings.HasSuffix(msg.ID, ".sb.below"):
			s.scrollPage(1)
			return nil, true
		}
	}

	id, part := msg.ID, ""
	for _, p := range []string{"add", "enable", "expand", "parent", "border"} {
		if row, ok := strings.CutSuffix(id, "-"+p); ok {
			id, part = row, p
			break
		}
	}
	idx, ok := displayengine.ParseMenuItemIndex(id, s.ID())
	if !ok {
		if msg.ID == s.ID() {
			// Beside the rows, which is away from any group.
			s.tidy("")
			return nil, true
		}
		return nil, false
	}
	rows := s.GetItems()
	if idx < 0 || idx >= len(rows) {
		return nil, true
	}
	item := rows[idx]

	if msg.Button == tea.MouseRight {
		// The row's menu is about the column clicked, and leaves the focus where
		// it is.
		s.menuCol, s.menuColSet = displayengine.ColName, true
		switch part {
		case "add":
			s.menuCol = displayengine.ColAdd
		case "enable":
			s.menuCol = displayengine.ColEnable
		}
		cmd := s.ShowContextMenu(idx, msg.X, msg.Y)
		s.menuColSet = false
		return cmd, true
	}

	s.Select(idx)
	// Any other group is left by the click. The clicked one stays open, even with no
	// instance in it.
	keep := item.BaseApp
	var cmd tea.Cmd
	switch part {
	case "add", "enable":
		col := displayengine.ColAdd
		if part == "enable" {
			col = displayengine.ColEnable
		}
		s.SetActiveColumn(col)
		if item.IsGroupHeader {
			keep = ""
			break
		}
		cmd = s.toggle(idx, col)
		if s.edit != nil {
			return cmd, true
		}
	case "parent", "border":
		// The frame around the group: selecting the row beside it is all.
	default:
		// The arrow, or the name.
		s.tidy(keep)
		idx = s.Index()
		switch {
		case item.IsSubItem:
			s.rename(idx)
			return nil, true
		case item.IsAddInstance:
			s.addInstance(item.BaseApp)
			return nil, true
		case item.IsGroupHeader:
			// It closes, unless there are instances to see.
			keep = ""
			s.SetActiveColumn(displayengine.ColExpand)
		default:
			s.expand(item.BaseApp)
			// Where the row that's selected now shows a focus.
			s.SetActiveColumn(displayengine.ColAdd)
		}
	}
	s.tidy(keep)
	return cmd, true
}

// key does what a key does in the list. It reports false for one that's the same as
// in any menu.
func (s *AppSelectionScreen) key(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	idx := s.Index()
	item := s.GetItems()[idx]
	switch {
	case key.Matches(msg, displayengine.Keys.ResetSection, displayengine.Keys.ResetAll):
		return s.reset(), true
	case key.Matches(msg, displayengine.Keys.EnvPrevTab):
		s.previousColumn(item)
		return nil, true
	case key.Matches(msg, displayengine.Keys.EnvNextTab):
		s.nextColumn(idx, item)
		return nil, true
	}
	switch msg.String() {
	case "up":
		s.move(-1)
	case "down":
		s.move(1)
	case "pgup", "ctrl+b", "ctrl+up", "ctrl+u":
		s.movePage(-1)
	case "pgdown", "ctrl+f", "ctrl+down", "ctrl+d":
		s.movePage(1)
	case "home", "ctrl+home":
		s.moveToEnd(-1)
	case "end", "ctrl+end":
		s.moveToEnd(1)
	case "space":
		return s.toggle(idx, s.ActiveColumn()), true
	case "f2":
		if item.IsAddInstance {
			s.addInstance(item.BaseApp)
		} else {
			s.rename(idx)
		}
	default:
		return nil, false
	}
	return nil, true
}

// previousColumn moves the focus a column to the left. From a group's first that's to
// the arrow of its header.
func (s *AppSelectionScreen) previousColumn(item displayengine.MenuItem) {
	switch s.ActiveColumn() {
	case displayengine.ColName:
		s.SetActiveColumn(displayengine.ColExpand)
	case displayengine.ColExpand:
		s.SetActiveColumn(displayengine.ColEnable)
	case displayengine.ColEnable:
		s.SetActiveColumn(displayengine.ColAdd)
	case displayengine.ColAdd:
		if !isGroupRow(item) {
			return
		}
		s.Select(slices.IndexFunc(s.GetItems(), func(it displayengine.MenuItem) bool {
			return it.IsGroupHeader && it.BaseApp == item.BaseApp
		}))
		s.SetActiveColumn(displayengine.ColExpand)
		s.tidy("")
	}
}

// nextColumn moves the focus a column to the right. After Enable an instance has its
// name, which it's to be typed in, and the last row of a group does what it says.
func (s *AppSelectionScreen) nextColumn(idx int, item displayengine.MenuItem) {
	switch s.ActiveColumn() {
	case displayengine.ColAdd:
		s.SetActiveColumn(displayengine.ColEnable)
	case displayengine.ColEnable:
		switch {
		case item.IsAddInstance:
			s.addInstance(item.BaseApp)
		case item.IsSubItem:
			s.rename(idx)
		default:
			s.SetActiveColumn(displayengine.ColExpand)
		}
	case displayengine.ColExpand:
		s.SetActiveColumn(displayengine.ColName)
	case displayengine.ColName:
	}
}

// contextMenu returns the items that the context menu of row idx has of its own.
func (s *AppSelectionScreen) contextMenu(idx int) []displayengine.ContextMenuItem {
	rows := s.GetItems()
	if idx < 0 || idx >= len(rows) || rows[idx].IsSeparator || rows[idx].IsEditing {
		return nil
	}
	item := rows[idx]
	name := displayengine.GetPlainText(item.Tag)
	toggle := func(label, help string, col displayengine.CheckboxColumn) *displayengine.ContextMenuItem {
		return &displayengine.ContextMenuItem{Label: label, Help: help, Action: tui.CloseDialogThen(displayengine.Do(func() tea.Cmd {
			return s.toggle(idx, col)
		}))}
	}

	// What a click on the row does comes first: ticking the box clicked, or the Add
	// one from the name.
	var first, other *displayengine.ContextMenuItem
	switch {
	case item.IsGroupHeader:
		first = toggle("Enter Instance List", "Move to the first instance, as clicking the expand arrow does.", displayengine.ColExpand)
	case item.IsAddInstance:
		first = toggle("Add Instance", "Type a name for a new instance (Space).", displayengine.ColAdd)
	default:
		add, enable := "Add ", "Enable "
		if item.Checked {
			add = "Remove "
		}
		if item.Enabled {
			enable = "Disable "
		}
		first = toggle(add+name, "Toggle selection state (Space).", displayengine.ColAdd)
		other = toggle(enable+name, "Toggle enabled state (alt+→ on checkbox area).", displayengine.ColEnable)
		if s.helpColumn() == displayengine.ColEnable {
			first, other = other, first
		}
	}
	menu := []displayengine.ContextMenuItem{*first, {IsSeparator: true}}

	renameHelp := "Customize this instance name (F2)."
	switch {
	case item.IsGroupHeader:
		renameHelp = "Expand to rename specific instances."
	case item.IsAddInstance:
		renameHelp = "Right-click an instance to rename it."
	case !canRename(item):
		renameHelp = "Cannot rename an app that is added or referenced in the files."
	}
	menu = append(menu, displayengine.ContextMenuItem{
		Label:    "Rename Instance",
		Help:     renameHelp,
		Disabled: !canRename(item),
		Action: tui.CloseDialogThen(displayengine.Do(func() tea.Cmd {
			s.rename(idx)
			return nil
		})),
	})
	if other != nil {
		menu = append(menu, *other)
	}

	if url := item.Metadata["docsURL"]; url != "" {
		menu = append(menu, displayengine.ContextMenuItem{
			Label:  "Open Docs Page",
			Help:   "Open this app's documentation page.",
			Action: tui.CloseDialogThen(tui.OpenAppLink(url, "Docs Page")),
		}, displayengine.ContextMenuItem{
			Label:  "Copy Link",
			Help:   "Copy the documentation page's address to the clipboard.",
			Action: tui.CloseDialogThen(clip.Copy(url)),
		})
	}
	return menu
}

func (s *AppSelectionScreen) ShortHelp() []key.Binding {
	return []key.Binding{displayengine.Keys.Up, displayengine.Keys.Down, displayengine.Keys.Enter, displayengine.Keys.Esc, displayengine.Keys.Help}
}

func (s *AppSelectionScreen) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{
			displayengine.Keys.Help,
			displayengine.Keys.Esc,
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter/left click", "activate button")),
			key.NewBinding(key.WithKeys("space"), key.WithHelp("space/middle click", "toggle item")),
			displayengine.Keys.MouseRight,
			displayengine.Keys.ContextMenu,
			key.NewBinding(key.WithKeys("up"), key.WithHelp("↑/↓/scroll", "up/down")),
			key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup/pgdn", "page up/down")),
			key.NewBinding(key.WithKeys("home"), key.WithHelp("home/end", "top/bottom")),
		},
		{
			key.NewBinding(key.WithKeys("left"), key.WithHelp("←/→", "previous/next button")),
			key.NewBinding(key.WithKeys("ctrl+n", "alt+n", "ctrl+alt+n"), key.WithHelp("alt+n/p", "next/previous element")),
			displayengine.Keys.CycleTab,
			displayengine.Keys.CycleShiftTab,
			key.NewBinding(key.WithKeys("f2"), key.WithHelp("F2", "edit instance name")),
			displayengine.Keys.ToggleLog,
			displayengine.Keys.FocusPanelTitle,
			displayengine.Keys.ForceQuit,
		},
	}
}
