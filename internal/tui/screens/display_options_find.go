package screens

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/tui/components/sinput"
)

// findList is the Theme or the Tint list with what narrows it: a Find box below its rows,
// shown by a checkbox in the list's title, and the filters in its footer. The box only
// counts while it's shown, the filters always do.
type findList struct {
	menu   *displayengine.MenuModel
	box    *displayengine.MenuModel
	input  *sinput.Model
	framed *displayengine.HeaderedList // menu with box in its frame

	noun  string // what the list holds: "themes" or "schemes"
	items func() []displayengine.MenuItem
	found int // how many of them it shows

	shown   bool // the Find box
	query   string
	partial bool // Find matches parts of words too

	filters                     []findFilter
	variant, base, source, hues string   // what the filters show, "" for all
	colors                      []string // the colors checked in the Hues filter
}

// findFilter is one of the filters in a findList's footer.
type findFilter struct {
	label, help string
	letter      rune // of label, drawn as its key
	key         key.Binding
	value       *string // the findList's field for it
	values      []string
	// The Hues filter also has colors to check. verb says how a theme or scheme relates to
	// one of them.
	colors []string
	verb   string
}

// What the help of both Find boxes tells about the words that are typed, and about typing.
const (
	findWordsHelp = " contains every word typed, comma-separated. Word matches whole words only; turn it off to match part of a word. " +
		"Turning Find off (alt+f, or its checkbox in the list's title) stops matching the typed words; "
	findTypingHelp = " Esc stops typing, leaving the box focused so plain keys navigate; Space or F2 types again, where the cursor was."
)

// newFindList adds a Find box and filters to menu, a list of the noun that items returns.
// boxID is the box's section ID, and help its help page's text.
func newFindList(menu *displayengine.MenuModel, noun, boxID, help string, items func() []displayengine.MenuItem) *findList {
	f := &findList{menu: menu, noun: noun, items: items}
	f.box, f.input = displayengine.NewSinputSection(boxID, "Find", "")
	f.box.SetHelpPageText(help + findTypingHelp)
	f.box.SetDarkBorder(true)
	f.box.SetInputPrompt("Find>")
	f.box.SetInsOvrLabel(true)
	f.box.SetInputControls(func() []displayengine.TitleControl {
		return []displayengine.TitleControl{{Label: "Word", Key: 'o', Checked: func() bool { return !f.partial },
			Help: "Match whole words only, or part of a word"}}
	})
	update := f.box.Interceptor
	f.box.SetUpdateInterceptor(func(msg tea.Msg, box *displayengine.MenuModel) (tea.Cmd, bool) {
		cmd, handled := update(msg, box)
		if query := f.input.Value(); query != f.query {
			f.query = query
			f.narrow()
		}
		return cmd, handled
	})
	f.framed = displayengine.NewFooteredList(f.box, menu)
	f.framed.SetSectionShown(false)
	menu.SetFooterBar(&displayengine.FooterBar{
		Status:   func() (label, value string) { return "Found:", strconv.Itoa(f.found) },
		Controls: f.filterControls,
	})
	return f
}

// control is the checkbox for the list's title that shows the Find box. It has to be the
// title's first control.
func (f *findList) control() displayengine.TitleControl {
	return displayengine.TitleControl{Label: "Find", Key: 'f', Checked: func() bool { return f.shown },
		Help: "Show or hide the " + strings.TrimSuffix(f.noun, "s") + " search box"}
}

// filterControls returns the controls in the list's footer, one for each filter.
func (f *findList) filterControls() []displayengine.TitleControl {
	controls := make([]displayengine.TitleControl, len(f.filters))
	for i, filter := range f.filters {
		controls[i] = displayengine.TitleControl{Label: filter.label, Key: filter.letter, Help: filter.help, Value: func() string {
			shows := filterLabel(*filter.value)
			if len(filter.colors) > 0 && len(f.colors) > 0 {
				shows += ": " + strings.Join(f.colors, ", ")
			}
			return shows
		}}
	}
	return controls
}

// words returns what Find looks for, "" while its box is hidden.
func (f *findList) words() string {
	if !f.shown {
		return ""
	}
	return f.query
}

// narrow fills the list again after a change of what it shows, with the cursor on the
// checked row.
func (f *findList) narrow() {
	setRows(f.menu, f.items())
	selectChecked(f.menu)
}

// toggleWord switches Find between whole words and parts of words.
func (f *findList) toggleWord() {
	f.partial = !f.partial
	f.narrow()
}

// toggleFind shows or hides f's Find box. The focus goes to the box, and from a box that
// goes away to the list.
func (s *DisplayOptionsScreen) toggleFind(f *findList) tea.Cmd {
	focused := s.focusedStop() == f.box
	f.shown = !f.shown
	f.framed.SetSectionShown(f.shown)
	if f.query != "" {
		f.narrow()
	}
	s.SetSize(s.width, s.height)
	switch {
	case f.shown:
		return s.focusList(f.box)
	case focused:
		return s.focusList(f.menu)
	}
	return nil
}

// findClick handles a click on a control of f's title, footer or Find box.
func (s *DisplayOptionsScreen) findClick(f *findList, id string) (cmd tea.Cmd, handled bool) {
	switch id {
	case f.menu.TitleControlID(0):
		return s.toggleFind(f), true
	case f.box.InputControlID(0):
		f.toggleWord()
		return nil, true
	case f.box.ID() + "." + displayengine.IDInsOvr:
		f.input.ToggleOverwrite()
		return nil, true
	}
	for i, filter := range f.filters {
		if id == f.menu.FooterBarControlID(i) {
			return f.pick(filter), true
		}
	}
	return nil, false
}

// findKey handles the keys for Find and the filters while f's list or box has the focus.
func (s *DisplayOptionsScreen) findKey(f *findList, msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	switch {
	case key.Matches(msg, displayengine.Keys.ToggleFilter):
		return s.toggleFind(f), true
	case f.shown && key.Matches(msg, displayengine.Keys.SearchWholeWords):
		f.toggleWord()
		return nil, true
	case s.typing() != nil:
		return nil, false // the filters' keys edit the text
	}
	for _, filter := range f.filters {
		if key.Matches(msg, filter.key) {
			return f.pick(filter), true
		}
	}
	return nil, false
}

// focusedFind returns the list with the focus, if it has a Find box, or if the focus is in
// the box itself.
func (s *DisplayOptionsScreen) focusedFind() *findList {
	stop := s.focusedStop()
	for _, f := range []*findList{s.themeFind, s.tintFind} {
		if stop == f.menu || stop == f.box {
			return f
		}
	}
	return nil
}

// typing returns the Find box that's being typed in, or nil.
func (s *DisplayOptionsScreen) typing() *displayengine.MenuModel {
	if f := s.focusedFind(); f != nil && s.focusedStop() == f.box && f.box.InputEditing() {
		return f.box
	}
	return nil
}

// pick returns a command that asks what filter shows.
func (f *findList) pick(filter findFilter) tea.Cmd {
	if len(filter.colors) > 0 {
		return f.pickHues(filter)
	}
	return tui.RadioPicker{
		ID:       f.menu.ID() + "_" + strings.ToLower(filter.label),
		Title:    filter.label,
		Subtitle: "Show only these " + f.noun,
		Done:     "Confirm the marked choice.",
		Choices: func() tui.RadioChoices {
			var c tui.RadioChoices
			for _, value := range filter.values {
				c.Add(f.filterItem(filter, value), displayengine.Do(func() tea.Cmd {
					*filter.value = value
					f.narrow()
					return nil
				}))
			}
			return c
		},
	}.Show()
}

// filterItem is the row to pick value for filter with.
func (f *findList) filterItem(filter findFilter, value string) displayengine.MenuItem {
	label := filterLabel(value)
	return displayengine.MenuItem{Tag: label, Help: "Show " + strings.ToLower(label) + " " + f.noun, Checked: value == *filter.value}
}

// pickHues returns a command that asks what the Hues filter shows: one of its values, and
// any of its colors.
func (f *findList) pickHues(filter findFilter) tea.Cmd {
	return displayengine.Do(func() tea.Cmd {
		items := []displayengine.MenuItem{{Tag: "Kind", IsSeparator: true}}
		kinds := len(items)
		for _, value := range filter.values {
			item := f.filterItem(filter, value)
			item.IsRadioButton, item.Selectable = true, true
			items = append(items, item)
		}
		items = append(items, displayengine.MenuItem{Tag: "Colors", IsSeparator: true})
		colors := len(items)
		for _, color := range filter.colors {
			items = append(items, displayengine.MenuItem{Tag: filterLabel(color), IsCheckbox: true, Selectable: true,
				Checked: slices.Contains(f.colors, color),
				Help:    "Show " + f.noun + " " + filter.verb + " " + color + ", with any other checked color"})
		}

		id := f.menu.ID() + "_hues"
		menu := displayengine.NewMenuModel(id, filter.label, "Show only these "+f.noun, items)
		menu.SetUpdateInterceptor(tui.RadioGroupInterceptor(id))
		done := displayengine.Do(func() tea.Cmd {
			rows := menu.GetItems()
			for i, value := range filter.values {
				if rows[kinds+i].Checked {
					*filter.value = value
				}
			}
			f.colors = nil
			for i, color := range filter.colors {
				if rows[colors+i].Checked {
					f.colors = append(f.colors, color)
				}
			}
			f.narrow()
			return tui.CloseDialog()
		})
		menu.SetButtons([]displayengine.ButtonDef{
			{Label: "Done", ZoneID: "btn-select", Action: done, Disabled: menu.ChecksUnchanged(), Help: "Confirm the marked choices."},
			{Label: "Cancel", ZoneID: "btn-cancel", Action: tui.CloseDialog(), Help: "Cancel and close."},
		})
		menu.SetDisabledEnterFallback("btn-cancel")
		menu.Select(kinds + max(slices.Index(filter.values, *filter.value), 0))
		return func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: menu} }
	})
}

// filterLabel is a filter's value as it's shown, "" being all.
func filterLabel(value string) string {
	switch value {
	case "":
		return "All"
	case "embedded":
		return "Bundled"
	}
	return strings.ToUpper(value[:1]) + value[1:]
}
