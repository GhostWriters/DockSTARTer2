package classic

import (
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/tui/components/sinput"
)

// ComfortableMinHeight is for an expandable section that would like more rows than
// minExpandable. The dialog gives up its large title and bordered buttons first, before
// the section gets fewer.
type ComfortableMinHeight interface {
	ComfortableMinHeight() int
}

// AddContentSection appends a sub-menu (or ContentRow) as a stacked section
// rendered inside this menu's border, one section = one row. When sections
// are present the standard list is not rendered.
func (m *MenuModel) AddContentSection(section Content) {
	// Inherit isDialog so section hit regions use ZDialog base, staying above
	// the outer dialog's frame catch-all region (ZDialog-1).
	section.SetIsDialog(m.isDialog)
	// The first section that can have the focus gets it. Until there is one, the buttons
	// have it.
	hadFocusableSection := false
	for _, sec := range m.contentSections {
		if sec.Focusable() {
			hadFocusableSection = true
			break
		}
	}
	if len(m.contentSections) == 0 {
		m.focusedSection = -1
		m.focusedItem = FocusBtn
	}
	m.contentSections = append(m.contentSections, section)
	if !hadFocusableSection && section.Focusable() {
		m.focusedSection = len(m.contentSections) - 1
		m.focusedItem = FocusList
		m.updateSectionFocus()
	}
}

// AddContentRow groups the given items into a single horizontal row and adds
// that row as one section (i.e. multiple sections sharing one row of
// vertical space, side by side).
func (m *MenuModel) AddContentRow(items ...Content) {
	m.AddContentSection(NewContentRow(items...))
}

// updateSection routes msg to sec (the section at index i), then -- if sec
// wasn't processing before but is now (e.g. its own item Action click just
// started) -- marks this outer menu's own first button spinning too. This
// mirrors the pre-Content-migration behavior where a single MenuModel's
// button row and its item spinner were the same object; once split into an
// outer container + inner section, nothing else tells the outer's visible
// Select-role button to react to an inner section's item click.
func (m *MenuModel) updateSection(i int, msg tea.Msg) tea.Cmd {
	sec := m.contentSections[i]
	wasProcessing := sec.IsProcessing()
	updated, cmd := sec.Update(msg)
	if s, ok := updated.(Content); ok {
		sec = s
		m.contentSections[i] = s
	}
	if !wasProcessing && sec.IsProcessing() && len(m.buttons) > 0 && !m.suppressChildProcessingMark {
		m.btnRow.MarkProcessing(m.buttons[0].ZoneID)
		// Specs() highlights both the focused index and whatever's
		// processing independently, so keep them pointing at the same button.
		m.focusedItem = FocusBtn
		m.focusedBtnIndex = 0
	}
	return cmd
}

// updateSections routes a message to the focused content section and returns
// (model, cmd, handled). It handles Tab/Shift-Tab to cycle sections, and
// LayerHitMsg to focus the clicked section. Called from Update when
// contentSections is non-empty.
func (m *MenuModel) updateSections(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	n := len(m.contentSections)
	if n == 0 {
		return m, nil, false
	}

	// A pressed button's or item's action starts a moment after the click, when the focus
	// may be in another section already.
	for i, sec := range m.contentSections {
		if cmd := sec.AbsorbMessage(msg); cmd != nil {
			// A row activated from its context menu takes the focus, as a
			// click on it does.
			if d, ok := msg.(MenuDeferredActionMsg); ok && d.activate {
				cmd = tea.Batch(m.focusSectionAt(i, d.row), cmd)
			}
			m.InvalidateCache()
			return m, cmd, true
		}
	}

	anyFocusable := false
	for _, sec := range m.contentSections {
		if sec.Focusable() {
			anyFocusable = true
			break
		}
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		// Every printable key types into a focused text input.
		if m.focusedItem == FocusList && m.focusedSection >= 0 && m.focusedSection < n &&
			IsTypedText(msg) && isTextInput(focusedLeaf(m.contentSections[m.focusedSection])) {
			cmd := m.updateSection(m.focusedSection, msg)
			m.InvalidateCache()
			return m, cmd, true
		}
		if !anyFocusable && len(m.buttons) > 0 {
			// The buttons are all there is to go to.
			switch {
			case key.Matches(msg, Keys.CycleTab):
				m.cycleButtonFocus(1)
				return m, nil, true
			case key.Matches(msg, Keys.CycleShiftTab):
				m.cycleButtonFocus(-1)
				return m, nil, true
			}
		}
		if key.Matches(msg, Keys.CycleTab) {
			// A ContentRow contributes one Tab stop per child (Left/Right at
			// this level already means "jump to the button row," so a row
			// can't also claim it for intra-row navigation -- Tab must visit
			// each child individually instead), skipping any disabled child
			// (e.g. Font Size, forced off when browser defaults are on).
			if m.focusedSection >= 0 && m.focusedSection < n && m.focusedItem == FocusList {
				if row, ok := m.contentSections[m.focusedSection].(SubFocusable); ok {
					if i, ok := row.NextFocusableSub(row.SubFocusIndex()); ok {
						row.SetSubFocusIndex(i)
						cmd := m.updateSectionFocus()
						m.InvalidateCache()
						return m, cmd, true
					}
				}
			}
			next := m.focusedSection + 1
			for next < n && !m.contentSections[next].Focusable() {
				next++
			}
			if next >= n {
				next = 0
				for next < n && !m.contentSections[next].Focusable() {
					next++
				}
			}
			if next >= n {
				m.focusedSection = -1
				m.focusedItem = FocusBtn
			} else {
				m.focusedSection = next
				m.focusedItem = FocusList
				if row, ok := m.contentSections[next].(SubFocusable); ok {
					if i, ok := row.NextFocusableSub(-1); ok {
						row.SetSubFocusIndex(i)
					}
				}
			}
			cmd := m.updateSectionFocus()
			m.InvalidateCache()
			return m, cmd, true
		}
		if key.Matches(msg, Keys.CycleShiftTab) {
			if m.focusedSection >= 0 && m.focusedSection < n && m.focusedItem == FocusList {
				if row, ok := m.contentSections[m.focusedSection].(SubFocusable); ok {
					if i, ok := row.PrevFocusableSub(row.SubFocusIndex()); ok {
						row.SetSubFocusIndex(i)
						cmd := m.updateSectionFocus()
						m.InvalidateCache()
						return m, cmd, true
					}
				}
			}
			prev := m.focusedSection - 1
			if m.focusedSection == -1 {
				prev = n - 1
			}
			for prev >= 0 && !m.contentSections[prev].Focusable() {
				prev--
			}
			if prev < 0 {
				// Around to the last one.
				prev = n - 1
				for prev >= 0 && !m.contentSections[prev].Focusable() {
					prev--
				}
				if prev < 0 {
					return m, nil, true
				}
			}
			m.focusedSection = prev
			m.focusedItem = FocusList
			if row, ok := m.contentSections[m.focusedSection].(SubFocusable); ok {
				if i, ok := row.PrevFocusableSub(row.NumTabStops()); ok {
					row.SetSubFocusIndex(i)
				}
			}
			cmd := m.updateSectionFocus()
			m.InvalidateCache()
			return m, cmd, true
		}
		// Esc is for the buttons of this menu, which the section doesn't know.
		if key.Matches(msg, Keys.Esc) {
			return m, nil, false
		}

		// Route keyboard to focused section when a section has focus.
		// Left/Right navigate buttons while keeping section highlighted (dual focus).
		// Up/Down always go to the section even in dual-focus (button highlighted) mode.
		if m.focusedSection >= 0 && m.focusedSection < n {
			if m.focusedItem == FocusList {
				sec := m.contentSections[m.focusedSection]
				if (key.Matches(msg, Keys.Left) || key.Matches(msg, Keys.Right)) && !sec.WantsHorizontalKeys() {
					// Switch focus to buttons without losing section highlight.
					if key.Matches(msg, Keys.Right) {
						m.focusedItem = m.nextButtonFocus()
					} else {
						m.focusedItem = m.prevButtonFocus()
					}
					m.InvalidateCache()
					return m, nil, true
				}
				cmd := m.updateSection(m.focusedSection, msg)
				m.InvalidateCache()
				// Enter left unhandled by the section (nil cmd) activates the
				// outer's own "btn-select" button instead.
				if cmd == nil && key.Matches(msg, Keys.Enter) {
					if m.enterFallsBack() {
						return m, m.pressButton(m.disabledEnterFallback), true
					}
					for _, btn := range m.buttons {
						if btn.ZoneID == "btn-select" && btn.Action != nil {
							action := btn.Action
							return m, m.SetProcessingBtnDeferred(btn.ZoneID, func() tea.Msg { return action() }), true
						}
					}
				}
				return m, cmd, true
			}
			// Dual-focus: button is highlighted but section still active.
			// Up/Down/Space route to section; Left/Right/Enter stay in button navigation (fall through).
			if m.focusedItem == FocusBtn && (key.Matches(msg, Keys.Up) || key.Matches(msg, Keys.Down) || key.Matches(msg, Keys.Space)) {
				cmd := m.updateSection(m.focusedSection, msg)
				m.InvalidateCache()
				return m, cmd, true
			}
		}
		return m, nil, false

	case LayerHitMsg:
		// Check if the hit belongs to one of our sections.
		// Item IDs are "item-{sectionID}-{index}", background is "{sectionID}",
		// list panel is "{sectionID}.list-panel" — all contain the section ID.
		for i, sec := range m.contentSections {
			if sec.MatchesID(msg.ID) {
				// A right-click opens a menu and leaves the focus where it
				// is, but on a text input, whose menu edits it.
				if msg.Button == tea.MouseRight && !isTextInput(hitLeaf(sec, msg.ID)) {
					cmd := m.updateSection(i, msg)
					m.InvalidateCache()
					return m, cmd, true
				}
				focusCmd := m.focusSectionAt(i, msg.ID)
				cmd := m.updateSection(i, msg)
				m.InvalidateCache()
				return m, tea.Batch(focusCmd, cmd), true
			}
		}
		return m, nil, false

	case tea.MouseWheelMsg:
		if m.focusedSection >= 0 && m.focusedSection < n {
			// Send the raw MouseWheelMsg so the section's Scroll.Update handles it
			// (3-step scroll with pending throttle), not the 1-step LayerWheelMsg path.
			cmd := m.updateSection(m.focusedSection, msg)
			m.InvalidateCache()
			return m, cmd, true
		}
		return m, nil, false

	case ScrollDoneMsg, WidgetClearPressMsg:
		return m, updateAll(m.contentSections, msg), true

	case ToggleFocusedMsg:
		if m.focusedSection >= 0 && m.focusedSection < n {
			cmd := m.updateSection(m.focusedSection, msg)
			m.InvalidateCache()
			return m, cmd, true
		}
		return m, nil, false

	case LayerWheelMsg:
		// Route wheel to whichever section owns the hit ID.
		for i, sec := range m.contentSections {
			if sec.MatchesID(msg.ID) {
				var focusCmd tea.Cmd
				if m.focusedSection != i {
					m.focusedSection = i
					m.focusedItem = FocusList
					focusCmd = m.updateSectionFocus()
				}
				cmd := m.updateSection(i, msg)
				m.InvalidateCache()
				return m, tea.Batch(focusCmd, cmd), true
			}
		}
		return m, nil, false
	case sinput.CutMsg, sinput.PasteMsg, sinput.SelectAllMsg:
		// Forwarded clipboard messages from the context menu — route to focused section.
		if m.focusedSection >= 0 && m.focusedSection < n && m.focusedItem == FocusList {
			cmd := m.updateSection(m.focusedSection, msg)
			m.InvalidateCache()
			return m, cmd, true
		}

	case tea.MouseMotionMsg, tea.MouseReleaseMsg:
		// Scrollbar thumb drag continuation/release: a drag started on the
		// focused section's scrollbar needs these follow-up events routed
		// back to that section regardless of the mouse's current position.
		// A section's Scroll is nested one level down from the top-level
		// MenuModel's own (menu_update.go), so nothing else forwards these
		// once contentSections is non-empty.
		if m.focusedSection >= 0 && m.focusedSection < n {
			cmd := m.updateSection(m.focusedSection, msg)
			m.InvalidateCache()
			return m, cmd, true
		}
	}

	// Catch-all: forward otherwise-unhandled message types to the focused
	// section only if it opted in via WantsAllMessages -- e.g. a streaming
	// viewport section needs raw key messages (PgUp/PgDn, etc.) and internal
	// bubbles/viewport messages that none of the explicit cases above match.
	// Every other section kind does not opt in, so this changes no existing
	// behavior.
	if m.focusedSection >= 0 && m.focusedSection < n && m.contentSections[m.focusedSection].WantsAllMessages() {
		cmd := m.updateSection(m.focusedSection, msg)
		m.InvalidateCache()
		return m, cmd, true
	}
	return m, nil, false
}

// focusSectionAt moves the focus to section i, from the buttons too (dual
// focus), and in a ContentRow to its child that hit ID id belongs to, before
// updateSectionFocus, so SetSubFocused reaches that child.
func (m *MenuModel) focusSectionAt(i int, id string) tea.Cmd {
	if row, ok := m.contentSections[i].(SubFocusable); ok {
		for ci, item := range row.Items() {
			if item.MatchesID(id) {
				row.SetSubFocusIndex(ci)
				break
			}
		}
	}
	m.focusedSection = i
	m.focusedItem = FocusList
	return m.updateSectionFocus()
}

// updateSectionFocus propagates SetSubFocused to all sections based on focusedSection.
// Returns any cmd from the newly-focused section (e.g. sinput blink).
func (m *MenuModel) updateSectionFocus() tea.Cmd {
	var cmd tea.Cmd
	for i, sec := range m.contentSections {
		c := sec.SetSubFocused(m.focused && i == m.focusedSection)
		if m.focused && i == m.focusedSection {
			cmd = c
		}
	}
	return cmd
}

// ApplySectionFocus propagates the current focusedSection state to all sections via SetSubFocused.
// Call this after SetFocused when the outer menu owns section focus management.
func (m *MenuModel) ApplySectionFocus() {
	m.updateSectionFocus()
}

// GetContentSections returns the current content sections.
func (m *MenuModel) GetContentSections() []Content {
	return m.contentSections
}

// ReplaceSections replaces all content sections with the provided ones.
func (m *MenuModel) ReplaceSections(sections ...Content) {
	for _, sec := range sections {
		sec.SetIsDialog(m.isDialog)
	}
	m.contentSections = sections
	m.InvalidateCache()
}

// SetFlowMode toggles horizontal flow layout for this menu (used by sections that
// should size to their intrinsic height rather than filling available space).
func (m *MenuModel) SetFlowMode(flow bool) {
	m.flowMode = flow
}

func (m *MenuModel) SetFlowColumns(n int) {
	m.FlowColumns = n
}

func (m *MenuModel) SetMaxFlowRows(n int) {
	m.MaxFlowRows = n
}

// minExpandable is the default floor for expandableComfortThreshold when no
// content section defines a larger ComfortableMinHeight.
const minExpandable = 4

// expandableComfortThreshold returns the rows that the expandable sections should have
// left before the title bar or the buttons get more than one row: minExpandable, or more
// if a section wants that (ComfortableMinHeight). 0 without such sections.
func (m *MenuModel) expandableComfortThreshold(expandableCount int) int {
	if expandableCount == 0 {
		return 0
	}
	threshold := minExpandable
	for _, sec := range m.contentSections {
		if !sec.IsVariableHeight() {
			continue
		}
		if ch, ok := sec.(ComfortableMinHeight); ok {
			if want := ch.ComfortableMinHeight(); want > threshold {
				threshold = want
			}
		}
	}
	return threshold
}

// SectionHeight returns the rows that this menu takes as a section, sectionWidth being the
// width inside the outer dialog's border and margin. Sections with a variable height have
// none; callers handle those themselves.
func (m *MenuModel) SectionHeight(sectionWidth int) int {
	layout := GetLayout()
	switch {
	case m.SectionHeightOverride != nil:
		// Caller-supplied fixed-height formula, checked before the generic
		// contentRenderer "1 + BorderHeight()" default -- e.g. a header
		// section whose height depends on dynamic subtitle/task-list/
		// progress-bar content, not a single fixed line.
		return m.SectionHeightOverride(sectionWidth)
	case m.isPlainTextKind:
		// Borderless kind -- no BorderHeight contribution, unlike every other
		// case here. Empty text (a subtitle not yet set) takes zero rows.
		// Otherwise measure the actual rendered line count (word-wrap aware)
		// rather than assuming 1, matching how the plain-list subtitle height
		// is measured in menu_update.go's calculateLayout. Measured at
		// sectionWidth directly (not via m.width) since SectionHeight is
		// called before this section's own SetSize has assigned m.width.
		if m.plainText == "" {
			return 0
		}
		return lipgloss.Height(m.renderPlainText(sectionWidth))
	case m.flowMode:
		flowContentW := sectionWidth - layout.BorderWidth()
		if flowContentW < 1 {
			flowContentW = 1
		}
		flowH := m.GetFlowHeight(flowContentW)
		// A grid's MaxFlowRows is set by its owner. That of wrapped items is what SetSize
		// made of the height it got, not what they need, so they're counted in full.
		if m.FlowColumns >= 2 && m.MaxFlowRows > 0 && flowH > m.MaxFlowRows {
			flowH = m.MaxFlowRows
		}
		return flowH + layout.BorderHeight()
	case m.ContentRenderer != nil:
		return 1 + layout.BorderHeight()
	default:
		return len(m.items) + layout.BorderHeight() + m.headerHeight(sectionWidth)
	}
}

// SectionNaturalWidth returns the width this section would take of maxWidth: that of a
// list's longest item or of a line of text, and all of it for flow lists and input fields.
func (m *MenuModel) SectionNaturalWidth(maxWidth int) int {
	if m.isPlainTextKind {
		if m.plainText == "" {
			return 0
		}
		natural := lipgloss.Width(RenderThemeText(m.plainTextThemeTag + m.plainText))
		if natural > maxWidth {
			natural = maxWidth
		}
		return natural
	}
	if m.flowMode || m.ContentRenderer != nil {
		return maxWidth
	}
	layout := GetLayout()
	maxTagLen, maxDescLen := calculateMaxTagAndDescLength(m.items)
	// Mirrors menu_render_list.go's own availableWidth formula (scrollbar
	// gutter + totalGutterWidth + menuPrefixWidth + maxTagLen + minGap),
	// inverted to solve for the sectionWidth that fits maxDescLen unwrapped.
	menuPrefixWidth := 0
	if m.id == "app-select" {
		menuPrefixWidth = aeRowPrefixWidth
	} else if m.checkboxColumn {
		menuPrefixWidth = layout.CheckboxWidth()
	} else {
		for _, it := range m.items {
			if it.IsCheckbox || it.IsRadioButton || it.IsGroupHeader {
				menuPrefixWidth = layout.CheckboxWidth()
				break
			}
		}
	}
	marks := m.id != "app-select" && m.marksChanges()
	if marks {
		menuPrefixWidth++ // the leading changed marker's column
	}
	minGap := m.descGap(GetActiveContext(), marks)
	// Overhead subtracted between this section's assigned width and the
	// actual text-formatting budget: viewSubMenu's own border (BorderWidth,
	// 2) + listContentWidth's own -1 (menu_render_list.go). The scrollbar
	// sits on the border.
	frameOverhead := 3
	if !m.noLeftMargin {
		frameOverhead += layout.ContentSideMargin
	}
	totalGutterWidth := m.StatusGutterWidth() + rowPadding
	natural := maxTagLen + maxDescLen + minGap + frameOverhead + totalGutterWidth + menuPrefixWidth
	// A dropdown value keeps a column after it for its close bracket, and in
	// a marking list one for its trailing changed marker.
	for _, it := range m.items {
		if strings.HasPrefix(it.Desc, dropdownValuePrefix) {
			_, closeCh := bracketGlyphs(GetActiveContext())
			natural += lipgloss.Width(closeCh)
			if m.id != "app-select" && m.marksChanges() {
				natural++
			}
			break
		}
	}
	if natural > maxWidth {
		natural = maxWidth
	}
	return natural
}

// calculateSectionLayout distributes available height among content sections.
// Fixed sections (flowMode) get their intrinsic height; the remaining height goes
// to expandable sections.  Called by calculateLayout when contentSections is set.
func (m *MenuModel) calculateSectionLayout() {
	layout := GetLayout()

	// Non-maximized dialogs shrink to their natural content width, the same
	// way calculateSectionLayout already shrinks to natural content height
	// below -- mirroring the plain-list path's own maximized check
	// (menu_update.go's calculateLayout). Take the max natural width across
	// all sections (the widest content dictates the dialog's width) at the
	// given max available width, then re-derive contentWidth/sectionWidth
	// from the (possibly shrunk) m.width below as normal.
	if !m.maximized {
		// Matches the plain-list path's own minWidth (menu_update.go's
		// calculateLayout) so a sectioned dialog's minimum width is
		// consistent with the un-sectioned convention it's replacing.
		const minSectionWidth = 34
		maxAvailable := m.width - layout.BorderWidth() - layout.ContentMarginWidth()
		if maxAvailable < 1 {
			maxAvailable = 1
		}
		// Wide enough for the title bar too, so the sections fill the box.
		naturalWidth := max(minSectionWidth, m.titleMinWidth()-layout.ContentMarginWidth())
		for _, sec := range m.contentSections {
			w := sec.SectionNaturalWidth(maxAvailable)
			if w > naturalWidth {
				naturalWidth = w
			}
		}
		if naturalWidth > maxAvailable {
			naturalWidth = maxAvailable
		}
		shrunkWidth := naturalWidth + layout.BorderWidth() + layout.ContentMarginWidth()
		if shrunkWidth < m.width {
			m.width = shrunkWidth
		}
	}

	contentWidth := m.width - layout.BorderWidth()
	if contentWidth < 1 {
		contentWidth = 1
	}
	// Sections are inset by 1-char margin on each side (matching standard menu list padding).
	sectionWidth := contentWidth - layout.ContentMarginWidth()
	if sectionWidth < 1 {
		sectionWidth = 1
	}

	// Button height — width-based decision using the inset section width.
	// 0 (not DialogButtonHeight) when buttons are hidden, so viewWithSections
	// doesn't reserve/center an empty button row and DecideLargeTitleBar's
	// budget isn't short-changed by phantom button space.
	buttonHeight := 0
	buttonBudget := 0
	if m.showButtons {
		buttonHeight = ButtonRowHeight(sectionWidth, 0, m.GetButtonSpecsForState()...)
		buttonBudget = buttonHeight
	}

	// Available height inside the outer border (subtract only borders).
	// Shadow space is handled by the outer renderer; we use all inner rows for content.
	innerHeight := m.height - layout.BorderHeight()

	// Pass 1: measure fixed sections (flow mode or contentRenderer = intrinsic height).
	// Expandable sections' natural height is also measured (via the same
	// SectionHeight -- e.g. a plain list's len(items)+BorderHeight formula
	// works regardless of IsVariableHeight) but kept separate from fixedTotal:
	// it's only used below to compute a non-maximized dialog's natural total
	// height, never added to the fixed budget an expandable section would
	// otherwise be excluded from filling.
	sectionHeights := make([]int, len(m.contentSections))
	fixedTotal := 0
	expandableCount := 0
	expandableNaturalTotal := 0
	for i, sec := range m.contentSections {
		if sec.IsVariableHeight() {
			expandableCount++
			expandableNaturalTotal += sec.SectionHeight(sectionWidth)
			continue
		}
		sectionH := sec.SectionHeight(sectionWidth)
		sectionHeights[i] = sectionH
		fixedTotal += sectionH
	}

	// A dialog that isn't maximized shrinks to its content, expandable sections included.
	// With several of those, each still gets an equal share. What the buttons look like is
	// settled first, as their height is part of it.
	if !m.maximized {
		naturalInner := fixedTotal + expandableNaturalTotal + buttonBudget
		// Submenus never render a separate title-bar row -- viewSubMenu
		// embeds the title in the border line itself (tbs.Show is forced
		// false for subMenuMode) -- so reserving LargeTitleBarOverhead rows
		// here for one would leave a permanent gap nothing ever fills.
		titleBarEnabled := m.title != "" && ActiveAppearance().LargeTitleBars && !m.subMenuMode
		if titleBarEnabled {
			naturalInner += LargeTitleBarOverhead
		}
		naturalHeight := naturalInner + layout.BorderHeight()
		// Only pre-decide flat buttons for a fixed-only dialog: with an
		// expandable section, expandableNaturalTotal is its full unscrolled
		// size, which is routinely bigger than the terminal by design (it's
		// meant to scroll) -- naturalHeight > m.height there is normal and
		// must not force flat buttons. The later remaining < comfortThreshold
		// check (based on actual available space, not full natural size)
		// still handles that case correctly.
		if expandableCount == 0 && naturalHeight > m.height && m.showButtons && buttonHeight == DialogButtonHeight {
			// Bordered buttons don't fit naturally within the given height -- retry flat.
			buttonHeight = 1
			buttonBudget = 1
			naturalInner = fixedTotal + expandableNaturalTotal + buttonBudget
			if titleBarEnabled {
				naturalInner += LargeTitleBarOverhead
			}
			naturalHeight = naturalInner + layout.BorderHeight()
		}
		if naturalHeight < m.height {
			m.height = naturalHeight
			innerHeight = naturalInner
		}
	}

	// Remaining height for expandable sections.
	// Allocate every single remaining row to avoid gaps.
	comfortThreshold := m.expandableComfortThreshold(expandableCount)

	// Large titlebar: drop before buttons if space is tight, using the same
	// comfort floor buttons check below -- otherwise the title bar could
	// keep its overhead using a much smaller, unrelated threshold while an
	// expandable section (e.g. a scrollable list) still ends up squeezed
	// well below what it actually needs.
	enabled := m.title != "" && ActiveAppearance().LargeTitleBars && !m.subMenuMode
	useLargeTitleBar, _ := DecideLargeTitleBar(enabled, innerHeight-fixedTotal-buttonBudget, comfortThreshold)
	if useLargeTitleBar {
		innerHeight -= LargeTitleBarOverhead
	}

	remaining := innerHeight - fixedTotal - buttonBudget

	// Height-based button border fallback: drop to flat only when expandable
	// sections would have no room at all (or less than their own comfort
	// floor, per comfortThreshold above).
	if m.showButtons && buttonHeight == DialogButtonHeight && remaining < comfortThreshold {
		buttonHeight = 1
		buttonBudget = 1
		remaining = innerHeight - fixedTotal - buttonBudget
	}
	if remaining < minExpandable {
		remaining = minExpandable
	}

	expandableH := 0
	remainder := 0
	if expandableCount > 0 {
		expandableH = remaining / expandableCount
		remainder = remaining % expandableCount
	}

	// Pass 2: size each section at the inset width. Dispatch on
	// IsVariableHeight() directly, not "sectionHeights[i] == 0" -- a FIXED
	// section (e.g. a header with no subtitle/tasks/progress bar to show)
	// can legitimately have a genuine natural height of 0, which the old
	// zero-as-sentinel check misread as "not set, treat as expandable,"
	// handing it a full share of expandableH and starving/overflowing every
	// section after it.
	for i, sec := range m.contentSections {
		var h int
		if sec.IsVariableHeight() {
			h = expandableH
			if remainder > 0 {
				h++
				remainder--
			}
		} else {
			h = sectionHeights[i]
		}
		w := sectionWidth
		if rms, ok := sec.(RightMarginSuppressor); ok && rms.SuppressRightMargin() {
			// Reclaim the column viewWithSections' matching asymmetric
			// padding won't spend on this section's right margin.
			w++
		}
		sec.SetSize(w, h)
	}

	shadowHeight := 0
	if ActiveAppearance().Shadow {
		shadowHeight = DialogShadowHeight
	}

	// Compute ButtonY: outer top border + large title overhead + all section heights.
	buttonY := layout.SingleBorder()
	if useLargeTitleBar {
		buttonY += LargeTitleBarOverhead
	}
	for _, sec := range m.contentSections {
		buttonY += sec.Height()
	}

	m.Layout = DialogLayout{
		Width:         m.width,
		Height:        m.height,
		ButtonHeight:  buttonHeight,
		ButtonY:       buttonY,
		ShadowHeight:  shadowHeight,
		LargeTitleBar: useLargeTitleBar,
	}
}

// GetFocusedSection returns the index of the currently focused content section (-1 = buttons).
func (m *MenuModel) GetFocusedSection() int {
	return m.focusedSection
}

// SetFocusedSection sets focus to the given content section index without triggering tab navigation.
func (m *MenuModel) SetFocusedSection(idx int) {
	n := len(m.contentSections)
	if idx < 0 || idx >= n {
		return
	}
	m.focusedSection = idx
	m.focusedItem = FocusList
	for i, sec := range m.contentSections {
		sec.SetSubFocused(i == idx)
	}
	m.InvalidateCache()
}

// IsTypedText reports whether msg types a printable character, rather than
// being a named key like Tab.
func IsTypedText(msg tea.KeyPressMsg) bool {
	r := []rune(msg.Text)
	return len(r) == 1 && unicode.IsPrint(r[0])
}

// focusedLeaf returns the Content holding c's focus, descending through
// nested Tab stops.
func focusedLeaf(c Content) Content {
	for {
		sf, ok := c.(SubFocusable)
		if !ok {
			return c
		}
		items, i := sf.Items(), sf.SubFocusIndex()
		if i < 0 || i >= len(items) || items[i] == c {
			return c
		}
		c = items[i]
	}
}

// hitLeaf returns the innermost content of c that id belongs to.
func hitLeaf(c Content, id string) Content {
	for {
		sf, ok := c.(SubFocusable)
		if !ok {
			return c
		}
		next := c
		for _, item := range sf.Items() {
			if item != c && item.MatchesID(id) {
				next = item
				break
			}
		}
		if next == c {
			return c
		}
		c = next
	}
}

// isTextInput reports whether c is a text input section.
func isTextInput(c Content) bool {
	t, ok := c.(interface{ IsTextInput() bool })
	return ok && t.IsTextInput()
}
