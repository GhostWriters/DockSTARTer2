package screens

import (
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/displayengine"
)

func (s *DisplayOptionsScreen) Init() tea.Cmd { return displayengine.SinputSectionInit() }

func (s *DisplayOptionsScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// What a row or button that was pressed does. It can be one that no longer shows.
	if cmd := s.outerMenu.AbsorbMessage(msg); cmd != nil {
		return s, cmd
	}

	switch msg.(type) {
	case tea.KeyPressMsg, displayengine.LayerHitMsg:
		// The marks of what the theme changed show until something else is done.
		if len(s.suggested) > 0 {
			s.suggested = nil
			setRows(s.optionsMenu, s.optionItems())
		}
	}

	switch msg := msg.(type) {
	case displayengine.ConfigChangedMsg:
		s.takeOver(msg.Config.Appearance, s.saved)
		s.sync()
		return s, nil
	case displayengine.PaneLayoutMsg:
		if s.panes.OwnsLayoutMsg(msg) {
			return s, s.setPaneLayout(s.panes.SetLayout(msg.Layout, msg.Pane))
		}
		return s, nil
	case displayengine.LayerHitMsg:
		if cmd, handled := s.click(msg); handled {
			return s, cmd
		}
	case tea.KeyPressMsg:
		if cmd, handled := s.key(msg); handled {
			return s, cmd
		}
	}
	_, cmd := s.outerMenu.Update(msg)
	return s, cmd
}

// click handles the clicks on what isn't in one of the lists: the tabs, and the controls in
// the frames.
func (s *DisplayOptionsScreen) click(msg displayengine.LayerHitMsg) (cmd tea.Cmd, handled bool) {
	if cmd, handled = s.tabClick(msg.ID); handled || msg.Button != tea.MouseLeft {
		return cmd, handled
	}
	for _, f := range []*findList{s.themeFind, s.tintFind} {
		if cmd, handled = s.findClick(f, msg.ID); handled {
			return cmd, true
		}
	}
	for _, menu := range s.lists() {
		if msg.ID == menu.TitleIconsID()+"."+displayengine.IDTitleWidgetReset {
			s.resetList(menu)
			return nil, true
		}
	}
	switch msg.ID {
	case s.outerMenu.TitleControlID(0):
		return s.toggleConnections(), true
	case s.outerMenu.TitleControlID(1):
		s.toggleElements()
	case s.themeMenu.TitleControlID(1):
		s.loadDefaults = !s.loadDefaults
	case s.tintMenu.TitleControlID(1):
		s.toggleTint()
	case s.overrideMenu.TitleCheckboxID():
		s.toggleOverrides()
	default:
		return nil, false
	}
	return nil, true
}

// key handles the keys that aren't for the list with the focus alone.
func (s *DisplayOptionsScreen) key(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	if s.TitleBarFocused() {
		return nil, false
	}
	keys := displayengine.Keys
	stop, typing := s.focusedStop(), s.typing()
	if f := s.focusedFind(); f != nil {
		if cmd, handled = s.findKey(f, msg); handled {
			return cmd, true
		}
	}
	switch {
	case typing != nil && key.Matches(msg, keys.Esc):
		typing.SetInputEditing(false)
	case key.Matches(msg, keys.TabStripPrev):
		return s.navigateTabs(0, -1), true
	case key.Matches(msg, keys.TabStripNext):
		return s.navigateTabs(0, 1), true
	case key.Matches(msg, keys.InnerTabPrev):
		return s.navigateTabs(1, -1), true
	case key.Matches(msg, keys.InnerTabNext):
		return s.navigateTabs(1, 1), true
	case key.Matches(msg, keys.SectionPrev):
		return s.focusGroup(-1), true
	case key.Matches(msg, keys.SectionNext):
		return s.focusGroup(1), true
	case key.Matches(msg, keys.EnvCycleLayout):
		return s.setPaneLayout(s.panes.CycleLayout()), true
	case stop != nil && key.Matches(msg, keys.EnvClosePane):
		return s.panes.CloseFocused(), true
	case stop == s.themeMenu && key.Matches(msg, keys.ToggleLoadDefaults):
		s.loadDefaults = !s.loadDefaults
	case stop == s.tintMenu && key.Matches(msg, keys.ToggleEnabled):
		s.toggleTint()
	case stop == s.overrideMenu && key.Matches(msg, keys.ToggleEnabled):
		s.toggleOverrides()
	case typing == nil && key.Matches(msg, keys.ToggleConnections):
		return s.toggleConnections(), true
	case typing == nil && key.Matches(msg, keys.ToggleElements):
		s.toggleElements()
	case key.Matches(msg, keys.ResetAll):
		return s.pressReset(s.resetTab), true
	case key.Matches(msg, keys.ResetSection):
		s.resetFocused()
	default:
		return nil, false
	}
	return nil, true
}

// setPaneLayout divides the room among the panes after a change of their layout, which
// returned cmd.
func (s *DisplayOptionsScreen) setPaneLayout(cmd tea.Cmd) tea.Cmd {
	s.SetSize(s.width, s.height)
	return cmd
}

// toggleTint and toggleOverrides turn the shown element's tint and overrides on or off.
func (s *DisplayOptionsScreen) toggleTint() {
	s.colors().TintEnabled = !s.colors().TintEnabled
	s.sync()
}

func (s *DisplayOptionsScreen) toggleOverrides() {
	s.colors().OverrideEnabled = !s.colors().OverrideEnabled
	s.sync()
}

func (s *DisplayOptionsScreen) IsDragging() bool {
	return s.previewScroll.Drag.Dragging || s.sectionPage.IsDragging()
}

func (s *DisplayOptionsScreen) MenuName() string    { return "appearance" }
func (s *DisplayOptionsScreen) IsDestructive() bool { return false }

// IsMaximized is false, though the page takes all the room there is.
func (s *DisplayOptionsScreen) IsMaximized() bool { return false }

// MinHeight is enough for the page to be of use: the outer border's 2 rows, 5 for the theme
// list, 4 for the options and 3 for the buttons.
func (s *DisplayOptionsScreen) MinHeight() int { return 14 }

func (s *DisplayOptionsScreen) ShortHelp() []key.Binding { return displayengine.Keys.ShortHelp() }

// FullHelp adds the page's own keys: those that go somewhere, those that switch or reset
// something, and those for the Find boxes.
func (s *DisplayOptionsScreen) FullHelp() [][]key.Binding {
	keys := displayengine.Keys
	return append(keys.FullHelp(),
		[]key.Binding{
			keys.InnerTabPrev, keys.InnerTabNext, keys.SectionPrev, keys.SectionNext,
			keys.PreviewForward, keys.PreviewBack, keys.EnvCycleLayout, keys.EnvClosePane,
		},
		[]key.Binding{
			keys.ToggleConnections, keys.ToggleElements, keys.ToggleEnabled, keys.ToggleLoadDefaults,
			keys.ToggleFilter, keys.ResetSection, keys.ResetAll,
		},
		[]key.Binding{
			keys.EditInput, keys.StopEditing, keys.SearchWholeWords,
			keys.SearchVariant, keys.SearchHues, keys.SearchBase, keys.SearchSource,
		},
	)
}

// GetInputCursor returns where the terminal's cursor goes: into the Find box that's being
// typed in.
func (s *DisplayOptionsScreen) GetInputCursor() (relX, relY int, shape tea.CursorShape, ok bool) {
	box := s.typing()
	if box == nil {
		return 0, 0, tea.CursorBar, false
	}
	input := s.focusedFind().input
	// Asking for the regions here has the input take them for where it's on the screen.
	x := input.ScreenTextX()
	defer input.SetScreenTextX(x)
	regions := s.GetHitRegions(0, 0)
	i := slices.IndexFunc(regions, func(r displayengine.HitRegion) bool { return r.ID == box.ID()+".sinput" })
	if i < 0 {
		return 0, 0, tea.CursorBar, false
	}
	shape = tea.CursorBar
	if input.IsOverwrite() {
		shape = tea.CursorBlock
	}
	return regions[i].X + 1 + input.CursorColumn(), regions[i].Y, shape, true // after the section's padding
}
