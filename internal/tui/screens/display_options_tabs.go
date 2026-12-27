package screens

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
)

// newTabs creates the tabs for the connection types and for the elements.
func (s *DisplayOptionsScreen) newTabs() {
	labels := make([]string, len(config.ConnTypes))
	for i, ct := range config.ConnTypes {
		labels[i] = config.ConnTypeLabel(ct)
		if ct == s.connType {
			labels[i] += " (Current)"
		}
	}
	s.connTabs = &tabFrame{
		strip: &displayengine.TabStrip{ID: "appearance_conntype", Labels: labels, Changed: func(i int) bool {
			ct := config.ConnTypes[i]
			return s.staged.ForConnType(ct) != s.saved.ForConnType(ct)
		}},
		focused: func() bool { return s.focusedStop() != nil },
	}
	s.elementTabs = &tabFrame{
		strip: &displayengine.TabStrip{ID: "appearance_elements", Changed: func(i int) bool {
			element := colorElementsOf(s.editType)[i].key
			return s.tab().AnsiColors.Element(element) != s.savedTab().AnsiColors.Element(element)
		}},
		focused: func() bool {
			stop := s.focusedStop()
			return stop != nil && stop != s.optionsMenu
		},
	}
}

// arrange puts the panes and the options into the tabs that show, with the focus in the
// same list as before. From a Theme list that's gone it goes to the Tint list.
func (s *DisplayOptionsScreen) arrange() {
	focused := ""
	if s.panes != nil {
		focused = s.settingsStop().ID()
	}
	themed := s.element == "menu" // the other elements have no theme
	if s.panes == nil || themed != slices.Contains(s.paneMenus, s.themeMenu) {
		s.newPanes(themed)
	}

	label := config.ConnTypeLabel(s.editType)
	s.themeMenu.SetTitle(label + " Theme")
	s.tintMenu.SetTitle(label + " Tint")
	s.overrideMenu.SetTitle(label + " Overrides")
	s.optionsMenu.SetTitle(label + " Options")
	s.connTabs.strip.Active = slices.Index(config.ConnTypes, s.editType)
	s.elementTabs.strip.Labels = nil
	for i, e := range colorElementsOf(s.editType) {
		s.elementTabs.strip.Labels = append(s.elementTabs.strip.Labels, e.label)
		if e.key == s.element {
			s.elementTabs.strip.Active = i
		}
	}

	var panes, options displayengine.Content = s.panes, s.optionsMenu
	if s.showElements {
		panes = newTabFrameSection(panes, s.elementTabs, true, true)
	}
	if s.showConnections {
		panes = newTabFrameSection(panes, s.connTabs, true, false)
		options = newTabFrameSection(options, s.connTabs, false, true)
	}
	s.layoutRow.setSettings(displayengine.NewContentColumn(panes, options))
	if focused != "" && !s.selectStop(focused) {
		s.selectStop(s.tintMenu.ID())
	}
	s.SetSize(s.width, s.height)
	s.outerMenu.ApplySectionFocus()
}

// newPanes creates the panes, in the layout and with the pane shown that there were.
func (s *DisplayOptionsScreen) newPanes(themed bool) {
	layout, shown := s.saved.ForConnType(s.connType).PaneLayout, ""
	if s.panes != nil {
		layout, shown = s.panes.Layout(), s.panes.Strip.Labels[s.panes.Active()]
	}

	var labels []string
	var columns []*displayengine.ContentColumn
	var changed []func() bool
	s.paneMenus = nil
	add := func(label string, menu *displayengine.MenuModel, content displayengine.Content, paneChanged func() bool) {
		labels = append(labels, label)
		s.paneMenus = append(s.paneMenus, menu)
		columns = append(columns, displayengine.NewContentColumn(content))
		changed = append(changed, paneChanged)
	}
	if themed {
		add("Theme", s.themeMenu, s.themeFind.framed, s.themeChanged)
	}
	add("Tint", s.tintMenu, s.tintFind.framed, func() bool { return s.colorsChanged(tintPart) })
	add("Overrides", s.overrideMenu, s.overrideMenu, func() bool { return s.colorsChanged(overridePart) })

	s.panes = displayengine.NewTabbedPanes("appearance_panes", labels, columns, layout)
	s.panes.Changed = func(i int) bool { return changed[i]() }
	if i := slices.Index(labels, shown); i > 0 {
		s.panes.ShowPane(i)
	}
}

// showTab shows the settings of a connection type.
func (s *DisplayOptionsScreen) showTab(connType string) {
	if connType != s.editType {
		s.editType = connType
		s.suggested = nil
		if !slices.ContainsFunc(colorElementsOf(connType), func(e colorElement) bool { return e.key == s.element }) {
			s.element = "menu"
		}
		onChecked := s.themeMenu.SelectedItem().Checked
		s.loadPreview()
		s.sync()
		if onChecked {
			selectChecked(s.themeMenu)
		}
		selectChecked(s.tintMenu)
	}
	s.arrange()
}

// showElement shows the colors of an element.
func (s *DisplayOptionsScreen) showElement(element string) {
	s.element = element
	s.sync()
	selectChecked(s.tintMenu)
	s.arrange()
}

// toggleConnections shows the tabs of the connection types, or hides them, which goes back
// to the session's own settings.
func (s *DisplayOptionsScreen) toggleConnections() tea.Cmd {
	if !s.showConnections && !s.unlocked {
		return askSudo("Password required to edit other connection types' appearance settings:", func() tea.Cmd {
			s.unlocked = true
			return s.toggleConnections()
		})
	}
	s.showConnections = !s.showConnections
	s.showTab(s.connType)
	return nil
}

// toggleElements shows the tabs of the elements, or hides them, which goes back to the
// menus' colors.
func (s *DisplayOptionsScreen) toggleElements() {
	s.showElements = !s.showElements
	s.showElement("menu")
}

// navigateTabs goes delta tabs on, along the tabs at level: 0 are the outermost that show,
// of the connection types, the elements and the panes. A higher level than there is means
// the innermost.
func (s *DisplayOptionsScreen) navigateTabs(level, delta int) tea.Cmd {
	next := func(i, n int) int { return (i + delta + n) % n }
	var levels []func() tea.Cmd
	if s.showConnections {
		levels = append(levels, func() tea.Cmd {
			s.showTab(config.ConnTypes[next(s.connTabs.strip.Active, len(config.ConnTypes))])
			return nil
		})
	}
	if s.showElements {
		levels = append(levels, func() tea.Cmd {
			elements := colorElementsOf(s.editType)
			s.showElement(elements[next(s.elementTabs.strip.Active, len(elements))].key)
			return nil
		})
	}
	levels = append(levels, func() tea.Cmd { return s.focusList(s.paneMenus[s.panes.PaneAfter(delta)]) })
	return levels[min(level, len(levels)-1)]()
}

// HasInnerTabs tells the session that the keys for inner tabs work here.
func (s *DisplayOptionsScreen) HasInnerTabs() bool { return true }

// tabClick handles a click on the tabs of the connection types or of the elements, which
// gives the focus to what's in them.
func (s *DisplayOptionsScreen) tabClick(id string) (cmd tea.Cmd, handled bool) {
	if i, ok := s.connTabs.strip.TabFromID(id); ok {
		s.showTab(config.ConnTypes[i])
		return s.focusSettings(), true
	}
	if i, ok := s.elementTabs.strip.TabFromID(id); ok {
		s.showElement(colorElementsOf(s.editType)[i].key)
		if s.settingsStop() == s.optionsMenu { // which isn't in these tabs
			return s.focusList(s.paneMenus[s.panes.Active()]), true
		}
		return s.focusSettings(), true
	}
	for _, strip := range []*displayengine.TabStrip{s.connTabs.strip, s.elementTabs.strip} {
		if delta, ok := strip.ScrollFromID(id); ok {
			strip.ScrollBy(delta)
			return nil, true
		}
	}
	return nil, false
}

// settingsStop returns the list or Find box of the settings that has the focus, or had it
// last.
func (s *DisplayOptionsScreen) settingsStop() displayengine.Content {
	settings := s.layoutRow.settings
	stop := settings.Items()[settings.SubFocusIndex()]
	for {
		wrapper, ok := stop.(displayengine.ContentWrapper)
		if !ok {
			return stop
		}
		stop = wrapper.Unwrap()
	}
}

// focusedStop returns the list or Find box that has the focus, nil if something else has.
func (s *DisplayOptionsScreen) focusedStop() displayengine.Content {
	if s.layoutRow.subFocus != 0 || s.outerMenu.GetFocusedItem() != displayengine.FocusList {
		return nil
	}
	return s.settingsStop()
}

// selectStop has the focus go to the list or Find box with the given ID when the settings
// get it. It reports whether there's one.
func (s *DisplayOptionsScreen) selectStop(id string) bool {
	settings := s.layoutRow.settings
	i := slices.IndexFunc(settings.Items(), func(stop displayengine.Content) bool { return stop.ID() == id && stop.Focusable() })
	if i >= 0 {
		settings.SetSubFocusIndex(i)
	}
	return i >= 0
}

// focusSettings gives the settings the focus, where it was last.
func (s *DisplayOptionsScreen) focusSettings() tea.Cmd {
	s.layoutRow.subFocus = 0
	s.outerMenu.SetFocusedSection(0)
	return s.layoutRow.SetSubFocused(true)
}

// focusList gives a list or Find box the focus.
func (s *DisplayOptionsScreen) focusList(menu *displayengine.MenuModel) tea.Cmd {
	s.selectStop(menu.ID())
	return s.focusSettings()
}

// focusGroup moves the focus from its pane to the one before (-1) or after it (1), the
// options being the last one.
func (s *DisplayOptionsScreen) focusGroup(delta int) tea.Cmd {
	if s.focusedStop() == nil {
		return nil
	}
	settings := s.layoutRow.settings
	i, ok := settings.GroupStop(settings.SubFocusIndex(), delta)
	if !ok {
		return nil
	}
	settings.SetSubFocusIndex(i)
	return s.focusSettings()
}
