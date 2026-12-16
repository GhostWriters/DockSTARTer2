package tui

import (
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
)

// FlagsToggleDialog is the dialog for toggling a session's flags.
// Built as an outer container displayengine.MenuModel (title, buttons) with
// submenu-mode content sections, matching the pattern used by Main Menu/Config
// Menu/Options Menu/Config Apps Menu. The on/off flags are checkboxes in one
// section; VERBOSE, whose level is picked from a dropdown and is changed most
// often, has its own section above them, its tag and value lined up with theirs.
type FlagsToggleDialog struct {
	outer     *displayengine.MenuModel
	list      *displayengine.MenuModel // the checkbox flags
	levels    *displayengine.MenuModel // the VERBOSE row
	verbosity int                      // the VERBOSE level picked, applied on Done
	flags     *console.SessionFlags    // the session's flags it shows and changes
}

// flagsLevelsID is the VERBOSE section's id. Like displayengine.IDListPanel, it
// must not be a substring of the outer's id, since MatchesID uses strings.Contains.
const flagsLevelsID = "flags_level_panel"

type TriggerApplyFlagsMsg struct{}

// resetFlagsMsg puts the live flags back in the dialog (see reset).
type resetFlagsMsg struct{}

// setVerbosityMsg carries the level picked in the VERBOSE dropdown back to the dialog.
type setVerbosityMsg struct{ level int }

// verbosityLevels names each verbosity level, for the VERBOSE dropdown.
var verbosityLevels = []struct{ name, help string }{
	{"Off", "Normal output"},
	{"1 Details", "-v: also Docker image details, and every dependency and health check line"},
	{"2 Layers", "-vv: also Docker image layers"},
}

// verbosityName returns level's name in the VERBOSE dropdown.
func verbosityName(level int) string {
	return verbosityLevels[min(max(level, 0), len(verbosityLevels)-1)].name
}

// sessionFlagRows are the on/off flags, most used first: YES, then FORCE
// (riskier), then DEBUG (troubleshooting).
var sessionFlagRows = []struct{ tag, desc, help string }{
	{"YES", "Answer yes", "Automatically answers 'yes' to confirmation prompts"},
	{"FORCE", "Force operations", "Forces operations that might otherwise be skipped"},
	{"DEBUG", "Debug logging", "Shows internal debugging information"},
}

// sessionFlag returns whether the flag named tag is on in f; ok is false
// for any other tag.
func sessionFlag(f *console.SessionFlags, tag string) (on, ok bool) {
	switch tag {
	case "DEBUG":
		return f.Debug(), true
	case "FORCE":
		return f.Force(), true
	case "YES":
		return f.AssumeYes(), true
	}
	return false, false
}

// flagsFromMenuMsg opens the flags dialog from the flags' right-click menu.
type flagsFromMenuMsg struct{}

// toggleSessionFlagMsg turns the session's flag named Tag on or off, from
// the flags menu.
type toggleSessionFlagMsg struct{ Tag string }

// setSessionVerbosityMsg sets the session's VERBOSE level, from the flags
// menu.
type setSessionVerbosityMsg struct{ Level int }

// flagsMenuItems returns the session's flags as context menu rows, indent
// columns in: VERBOSE with its levels in a submenu, then YES, FORCE and
// DEBUG checkboxes. A pick applies at once; the menu stays open, a level
// closing only its list. They're off while the flags dialog is open, whose
// boxes would go stale.
func (m *AppModel) flagsMenuItems(indent int) []displayengine.ContextMenuItem {
	off := m.flagsOpen()
	level := min(m.flags.VerboseLevel(), len(verbosityLevels)-1)
	levels := make([]displayengine.ContextMenuItem, len(verbosityLevels))
	for i, l := range verbosityLevels {
		levels[i] = displayengine.ContextMenuItem{
			Label:         l.name,
			Help:          l.help,
			IsRadioButton: true,
			Checked:       i == level,
			Action:        func() tea.Msg { return setSessionVerbosityMsg{i} },
		}
	}
	// In the dialog's order: VERBOSE, then the on/off flags.
	items := []displayengine.ContextMenuItem{{
		Label:    "VERBOSE",
		SubLabel: verbosityName(level),
		Help:     "Shows more detailed output",
		Disabled: off,
		SubItems: levels,
		Indent:   indent,
	}}
	for _, r := range sessionFlagRows {
		on, _ := sessionFlag(m.flags, r.tag)
		tag := r.tag
		items = append(items, displayengine.ContextMenuItem{
			Label:      r.tag,
			SubLabel:   r.desc,
			Help:       r.help,
			IsCheckbox: true,
			Checked:    on,
			Disabled:   off,
			Indent:     indent,
			Action:     func() tea.Msg { return toggleSessionFlagMsg{tag} },
		})
	}
	return items
}

// refreshFlagsMenu redraws an open context menu after a flag in it changed.
func (m *AppModel) refreshFlagsMenu() {
	if menu, ok := m.dialog.(*displayengine.ContextMenuModel); ok {
		menu.Rebuild()
	}
}

// FlagsItemTag is the Options menu's row for the flags dialog.
const FlagsItemTag = "Flags"

// SessionFlagsItems returns the Options menu's Current Session heading and
// its Flags row, which opens the flags dialog. Flags apply to this session
// only and aren't saved.
func SessionFlagsItems() []displayengine.MenuItem {
	return []displayengine.MenuItem{
		{Tag: "Current Session", IsSeparator: true, IsCategory: true},
		flagsRow(),
	}
}

// flagsRow returns the Flags row, which opens the flags dialog.
func flagsRow() displayengine.MenuItem {
	return displayengine.MenuItem{
		Tag:           FlagsItemTag,
		ActivateLabel: "Enter " + FlagsItemTag + " Menu",
		Desc:          "Toggle this session's flags",
		Help:          "Toggle this session's flags, as clicking them in the status bar does. Other sessions keep their own, and they reset when this session ends.",
		Action:        func() tea.Msg { return ShowGlobalFlagsMsg{} },
	}
}

// NewFlagsToggleDialog creates a dialog showing and changing flags, a
// session's own.
func NewFlagsToggleDialog(flags *console.SessionFlags) *FlagsToggleDialog {
	d := &FlagsToggleDialog{verbosity: flags.VerboseLevel(), flags: flags}
	var items []displayengine.MenuItem
	for _, r := range sessionFlagRows {
		on, _ := sessionFlag(flags, r.tag)
		items = append(items, displayengine.MenuItem{
			Tag:        r.tag,
			Desc:       r.desc,
			Help:       r.help,
			IsCheckbox: true,
			Selectable: true,
			Checked:    on,
			Selected:   on,
		})
	}

	// displayengine.IDListPanel (not e.g. "global_flags") deliberately avoids being a
	// substring of the outer's own id ("global_flags_outer") -- MatchesID
	// uses strings.Contains, so a section id that's a prefix of the outer's
	// id would incorrectly claim hits meant for the outer (e.g. its Done/
	// Cancel button clicks), which never reach the outer's own button-click
	// switch as a result. Matches the id convention every other migrated
	// section-owning screen already uses for its inner list.
	list := displayengine.NewMenuModel(displayengine.IDListPanel, "", "", items)
	list.SetSubMenuMode(true)
	list.SetVariableHeight(true)
	list.SetIsDialog(false)
	list.SetButtons([]displayengine.ButtonDef{})
	list.SetMaximized(true)
	// viewWithSections already wraps every content section in its own
	// ContentSideMargin padding; suppress the section's own internal left
	// margin to avoid doubling up (matches the convention used by every
	// other migrated section-owning screen).
	list.SetNoLeftMargin(true)
	list.SetChangeMarks(true)

	// The VERBOSE section keeps a blank checkbox column, and both sections share the
	// widest tag, so its tag and value line up with the flags below. It's fixed
	// height: two variable-height sections would split the rows evenly.
	levels := displayengine.NewMenuModel(flagsLevelsID, "", "", []displayengine.MenuItem{d.verbosityItem()})
	levels.SetSubMenuMode(true)
	levels.SetChangeMarks(true)
	levels.SetIsDialog(false)
	levels.SetButtons([]displayengine.ButtonDef{})
	levels.SetMaximized(true)
	levels.SetNoLeftMargin(true)
	levels.SetCheckboxColumn(true)
	tagWidth := 0
	for _, it := range append(list.GetItems(), levels.GetItems()...) {
		tagWidth = max(tagWidth, lipgloss.Width(it.Tag))
	}
	list.SetMinTagWidth(tagWidth)
	levels.SetMinTagWidth(tagWidth)

	outer := displayengine.NewMenuModel("global_flags_outer", "Session Flags", "", nil)
	outer.SetMaximized(false) // Ensure it is NOT maximized -- grow to fit, matching original behavior
	outer.SetIsDialog(true)   // Mark this menu as a modal dialog so it elevates ZOrder
	outer.SetDialogType(displayengine.DialogTypeConfirm)
	outer.SetShowButtons(true)
	outer.SetButtons([]displayengine.ButtonDef{
		{Label: "Done", ZoneID: "btn-select", Action: func() tea.Msg { return TriggerApplyFlagsMsg{} }, Disabled: func() bool { return !d.flagsChanged() }, Help: "Apply flag changes and close."},
		{Label: "Reset", ZoneID: displayengine.IDResetButton, Action: d.reset, Disabled: func() bool { return !d.flagsChanged() }, Help: "Put the live flags back."},
		{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Close without applying."},
	})
	outer.ConfigureWidgets(displayengine.ResetIconPressing(outer, displayengine.IDResetButton, d.reset), displayengine.WidgetHelp, displayengine.WidgetClose)
	outer.SetDisabledEnterFallback("btn-cancel")
	outer.SetEscAction(CloseDialog())
	outer.AddContentSection(displayengine.NewPlainTextSection("global_flags_subtitle", "Toggle this session's flags. They aren't saved, and reset when this session ends."))
	outer.AddContentSection(levels)
	outer.AddContentSection(list)

	d.outer, d.list, d.levels = outer, list, levels
	return d
}

// flagsChanged reports whether a flag's box or the verbosity level differs
// from the live setting, so Done has something to apply.
func (d *FlagsToggleDialog) flagsChanged() bool {
	if d.verbosity != d.flags.VerboseLevel() {
		return true
	}
	for _, it := range d.list.GetItems() {
		if live, ok := d.liveFlag(it.Tag); ok && it.Selected != live {
			return true
		}
	}
	return false
}

// liveFlag returns the live setting of the flag named tag; ok is false for
// any other tag.
func (d *FlagsToggleDialog) liveFlag(tag string) (live, ok bool) {
	return sessionFlag(d.flags, tag)
}

// markChanged marks each flag whose box differs from the live setting.
func (d *FlagsToggleDialog) markChanged() {
	for i, it := range d.list.GetItems() {
		live, ok := d.liveFlag(it.Tag)
		if changed := ok && it.Selected != live; changed != it.Changed {
			it.Changed = changed
			d.list.SetItem(i, it)
		}
	}
}

// reset puts the live flags back in the dialog.
func (d *FlagsToggleDialog) reset() tea.Msg { return resetFlagsMsg{} }

// verbosityItem returns the VERBOSE row: the level picked as a dropdown value, opening
// the level list when selected.
func (d *FlagsToggleDialog) verbosityItem() displayengine.MenuItem {
	return displayengine.MenuItem{
		Tag:        "VERBOSE",
		Desc:       displayengine.DropdownValueMarkup(verbosityName(d.verbosity)),
		Help:       "Shows more detailed output (Space for list)",
		SpaceOnly:  true,
		Selectable: true,
		Changed:    d.verbosity != d.flags.VerboseLevel(),
		Action:     d.showVerbosityDropdown(),
	}
}

// showVerbosityDropdown opens the list of verbosity levels over the dialog.
func (d *FlagsToggleDialog) showVerbosityDropdown() tea.Cmd {
	return func() tea.Msg {
		items := make([]displayengine.MenuItem, len(verbosityLevels))
		for i, l := range verbosityLevels {
			items[i] = displayengine.MenuItem{
				Tag:           l.name,
				Help:          l.help,
				IsRadioButton: true,
				Selectable:    true,
				Checked:       i == min(d.verbosity, len(verbosityLevels)-1),
			}
		}
		menu := displayengine.NewMenuModel("verbosity_dropdown", "Verbose", "Select the verbosity level", items)
		menu.SetUpdateInterceptor(RadioGroupInterceptor("verbosity_dropdown"))
		menu.SetSavedRadio(min(d.flags.VerboseLevel(), len(verbosityLevels)-1))
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Help: "Confirm the marked level.", Disabled: menu.ChecksUnchanged(), Action: func() tea.Msg {
				for i, it := range menu.GetItems() {
					if it.Checked {
						return CloseDialogThen(func() tea.Msg { return setVerbosityMsg{i} })()
					}
				}
				return displayengine.CloseDialogMsg{}
			}},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: func() tea.Msg { return displayengine.CloseDialogMsg{} }, Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.AddSavedReset()
		menu.Select(min(d.verbosity, len(verbosityLevels)-1))
		return displayengine.ShowDialogMsg{Dialog: menu}
	}
}

// Init implements tea.Model
func (d *FlagsToggleDialog) Init() tea.Cmd {
	return d.outer.Init()
}

// Update implements tea.Model
func (d *FlagsToggleDialog) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case setVerbosityMsg:
		d.verbosity = msg.level
		d.levels.SetItems([]displayengine.MenuItem{d.verbosityItem()})
		return d, nil
	case resetFlagsMsg:
		for i, it := range d.list.GetItems() {
			if live, ok := d.liveFlag(it.Tag); ok {
				it.Selected, it.Checked = live, live
				d.list.SetItem(i, it)
			}
		}
		d.verbosity = d.flags.VerboseLevel()
		d.levels.SetItems([]displayengine.MenuItem{d.verbosityItem()})
		d.markChanged()
		d.outer.ClearProcessingState()
		d.outer.InvalidateCache()
		return d, nil
	case tea.KeyPressMsg:
		// Alt+R and Alt+Shift+R reset, as in Appearance and App Select.
		if key.Matches(msg, displayengine.Keys.ResetSection) || key.Matches(msg, displayengine.Keys.ResetAll) {
			return d, d.outer.SetProcessingBtnDeferred(displayengine.IDResetButton, d.reset)
		}
	case TriggerApplyFlagsMsg:
		yes, force, debug := d.flags.AssumeYes(), d.flags.Force(), d.flags.Debug()
		for _, it := range d.list.GetItems() {
			switch it.Tag {
			case "DEBUG":
				debug = it.Selected
			case "FORCE":
				force = it.Selected
			case "YES":
				yes = it.Selected
			}
		}
		d.flags.Set(yes, force, debug, d.verbosity)
		// Refresh header and close dialog
		return d, tea.Batch(
			func() tea.Msg { return displayengine.RefreshHeaderMsg{} },
			CloseDialog(),
		)
	}

	var cmd tea.Cmd
	var newOuter tea.Model
	newOuter, cmd = d.outer.Update(msg)
	if outer, ok := newOuter.(*displayengine.MenuModel); ok {
		d.outer = outer
	}
	// Sync d.list and d.levels from outer's content sections so GetItems() in
	// TriggerApplyFlagsMsg above reflects their latest state.
	for _, sec := range d.outer.GetContentSections() {
		if mm, ok := sec.(*displayengine.MenuModel); ok {
			switch mm.ID() {
			case displayengine.IDListPanel:
				d.list = mm
			case flagsLevelsID:
				d.levels = mm
			}
		}
	}
	d.markChanged()

	return d, cmd
}

// View implements tea.Model
func (d *FlagsToggleDialog) View() tea.View {
	return d.outer.View()
}

// ViewString implements ViewStringer for overlay compositing
func (d *FlagsToggleDialog) ViewString() string {
	return d.outer.ViewString()
}

// SetSize implements sizing
func (d *FlagsToggleDialog) SetSize(width, height int) {
	if width > 60 {
		width = 60
	}
	d.outer.SetSize(width, height)
}

// ClearProcessingState stops the spinner the VERBOSE row started when it opened its
// dropdown; AppModel calls it as it hides this dialog behind the dropdown. The outer
// menu clears its sections too.
func (d *FlagsToggleDialog) ClearProcessingState() {
	d.outer.ClearProcessingState()
}

// IsMaximized lets the AppModel know its size state
func (d *FlagsToggleDialog) IsMaximized() bool {
	return d.outer.IsMaximized()
}

// SetFocused propagates focus state
func (d *FlagsToggleDialog) SetFocused(f bool) {
	d.outer.SetFocused(f)
}

// Layers implements LayeredView for compositing
func (d *FlagsToggleDialog) Layers() []*lipgloss.Layer {
	return d.outer.Layers()
}

// GetHitRegions implements displayengine.HitRegionProvider for mouse hit testing
func (d *FlagsToggleDialog) GetHitRegions(offsetX, offsetY int) []displayengine.HitRegion {
	return d.outer.GetHitRegions(offsetX, offsetY)
}

// IsDragging contributes to the dragger interface for mouse motion forwarding
func (d *FlagsToggleDialog) IsDragging() bool {
	return d.outer.IsDragging()
}

// HelpText returns help info
func (d *FlagsToggleDialog) HelpText() string {
	return d.outer.HelpText()
}

// AdvanceSpinners advances the dialog's spinners. Called by the global tick.
func (d *FlagsToggleDialog) AdvanceSpinners(now time.Time) bool { return d.outer.AdvanceSpinners(now) }
