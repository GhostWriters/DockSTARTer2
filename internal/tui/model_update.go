package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/graphics"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/terminals"
	"DockSTARTer2/internal/webmsg"
)

// Update implements tea.Model. The session's own colors are active meanwhile:
// sessions connected another way have theirs (see console.ActivateSessionRenderContext).
func (m *AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	console.ActivateSessionRenderContext(m.connType, m.colorProfile, func() {
		defer displayengine.SetKeyTracker(&m.keys)()
		m.frame.activate()
		cmd = m.update(msg)
		m.syncOptionsSpinner()
		switch msg.(type) {
		case globalTickMsg, tea.MouseMotionMsg:
			// They come often, and don't change what the help line is about.
		default:
			m.showHelpText()
		}
	})
	return m, logger.RecoverTUI(m.ctx, cmd)
}

// syncOptionsSpinner spins the status bar icon while the Options menu it
// opened, or a screen reached from it, is showing, or the flags dialog it
// opened is open, and forgets each once it has closed. Its right-click
// menu and help spin it as any item's do (spinOrigin).
func (m *AppModel) syncOptionsSpinner() {
	if m.iconOptions == nil && m.iconFlags == nil {
		return
	}
	open := false
	if m.iconOptions != nil {
		open = m.activeScreen == m.iconOptions || (m.iconOptionsShown && slices.Contains(m.screenStack, m.iconOptions))
		if m.activeScreen == m.iconOptions {
			m.iconOptionsShown = true
		} else if m.iconOptionsShown && !open {
			m.iconOptions, m.iconOptionsShown = nil, false
		}
	}
	if m.iconFlags != nil {
		up := m.dialog == m.iconFlags || slices.Contains(m.dialogStack, m.iconFlags)
		if up {
			m.iconFlagsShown = true
		} else if m.iconFlagsShown {
			m.iconFlags, m.iconFlagsShown = nil, false
		}
		open = open || up
	}
	if m.backdrop.Header.SetOptionsOpen(open) {
		m.backdrop.InvalidateBackdropCache()
	}
}

// update is what Update does with msg.
func (m *AppModel) update(msg tea.Msg) tea.Cmd {
	defer func() {
		if r := recover(); r != nil {
			// Restore terminal immediately
			EmergencyShutdown()

			// Log and exit
			logger.FatalWithStackSkip(m.ctx, 2, "TUI Update Panic: %v", r)
		}
	}()

	// Only throttleRender and a tick with nothing to draw keep the last frame.
	m.renderSkipped = false

	switch msg := msg.(type) {
	// What the terminal answers to Init.
	case uv.PrimaryDeviceAttributesEvent:
		if graphics.HasSixelSupport(msg) {
			m.graphicsSupported = true
		}
		return nil
	case uv.KittyGraphicsEvent:
		if graphics.IsKittyProbeReply(msg.Options.ID, msg.Payload) && !m.noPlaceholders {
			m.kittyImages = true
			m.panel.SetGraphicsSupported(true)
		}
		return nil
	case tea.TerminalVersionMsg:
		// This and the probe's reply may come in either order.
		if info, ok := terminals.Lookup(msg.Name); ok && info.NoKittyPlaceholders {
			m.noPlaceholders = true
			m.kittyImages = false
			m.panel.SetGraphicsSupported(false)
		}
		return nil
	case tea.ImageSupportMsg:
		m.applyImageSupport(msg)
		return nil
	case tea.BackgroundColorMsg:
		m.applyTerminalBackground(msg)
		return nil

	// View asks for key event types so held keys can be told from presses. A
	// release only updates which keys are down: nothing acts on one.
	case tea.KeyboardEnhancementsMsg:
		m.keys.SetEventTypes(msg.SupportsEventTypes())
		return nil
	case tea.KeyReleaseMsg:
		m.keys.Observe(msg)
		return nil
	case tea.KeyPressMsg:
		m.keys.Observe(msg)
	}

	// Input with no dialog up means a Back the icon asked for was canceled.
	if m.iconUnwind != nil && m.dialog == nil {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.MouseClickMsg:
			m.iconUnwind = nil
		}
	}

	msg = m.keyAlias(msg)

	if !m.ready {
		switch msg.(type) {
		case tea.KeyMsg, tea.MouseMsg, tea.PasteMsg:
			// There's nothing to type in or click on before the first size.
			return nil
		}
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height, m.ready = msg.Width, msg.Height, true
		m.backdrop.SetTerminalHeight(m.height)
		m.layOut()
		if m.suppressRender {
			// The browser has changed to the size that this waited for.
			return func() tea.Msg { return ThawDisplayMsg{} }
		}
		return nil

	case displayengine.WidgetClearPressMsg:
		// For the title bar it was pressed in, which a dialog may be over by now.
		m.panel.ClearPress()
		return m.updateAll(msg)

	case editLockMsg:
		// The lock this session holds for its own screen isn't in the way.
		locked := msg.locked && !sessionlocks.Sessions.HoldEditLockAs(m.sessionKey)
		if locked == m.lockedByOthers {
			return nil
		}
		m.lockedByOthers = locked
		return m.updateAll(displayengine.LockStateChangedMsg{LockedByOthers: locked})

	case triggerComposeUpdateMsg:
		return m.openLockedBox("Start All Applications", "compose-start", newComposeUpdateBox())

	case triggerComposeStopMsg:
		return m.openLockedBox("Stop All Applications", "compose-stop", newComposeStopBox())

	case triggerDockerPruneMsg:
		return m.openLockedBox("Prune Docker System", "docker-prune", newDockerPruneBox())

	case displayengine.PickChoiceMsg:
		// A choice picked in a context menu: it's for what the menu is over, the
		// dialog under it or the screen, and the menu redraws. A menu closed
		// before the pick arrives leaves the top dialog its owner.
		menu, open := m.dialog.(*displayengine.ContextMenuModel)
		do, isDo := msg.Msg.(displayengine.DoMsg)
		var cmd tea.Cmd
		switch n := len(m.dialogStack); {
		case isDo:
			cmd = do()
		case !open:
			cmd = m.updateTop(msg.Msg)
		case n > 0:
			m.dialogStack[n-1], cmd = m.dialogStack[n-1].Update(msg.Msg)
		default:
			cmd = m.updateScreen(msg.Msg)
		}
		if !open {
			return cmd
		}
		menu.Rebuild()
		// A pick's handler may stop the spin of the row the menu is still
		// open on.
		if m.originSpin != nil {
			m.originSpin()
			m.backdrop.InvalidateBackdropCache()
		}
		return cmd

	case regionActivateMsg:
		// A status bar item's activate item: what a click on it does.
		if m.awaitingAnswer() && !regionOpensNoDialog(msg.ID) {
			return nil
		}
		return m.updateBackdrop(displayengine.LayerHitMsg{ID: msg.ID, Button: tea.MouseLeft})

	case displayengine.TogglePanelMsg:
		cmd := m.updatePanel(msg)
		m.setPanelFocus(m.panel.Expanded)
		m.layOut()
		return cmd

	case displayengine.MenuDeferredActionMsg:
		// For the menu that has its button spinning, in the dialog or on the
		// screen: any other ignores it.
		return tea.Batch(m.updateScreen(msg), m.updateDialog(msg))

	case globalTickMsg:
		advanced := m.panel.AdvanceSpinners(msg.time)
		if m.backdrop.Header.ExpirePending(msg.time) || m.backdrop.Header.AdvanceSpinner(msg.time) {
			m.backdrop.InvalidateBackdropCache()
			advanced = true
		}
		// The dialogs under the top one are drawn too, and a button there spins
		// while the dialog its action opened is up (e.g. Exit under its prompt).
		for _, shown := range append(m.openDialogs(), m.activeScreen) {
			if sa, ok := shown.(SpinnerAdvancer); ok && sa.AdvanceSpinners(msg.time) {
				advanced = true
			}
		}
		m.renderSkipped = !advanced && !m.renderPending && m.haveCachedView
		return globalTickCmd(m.connType, m.webToken)

	case displayengine.PanelLinesMsg, displayengine.ConsoleOutputMsg:
		// New lines don't scroll the view while its scrollbar is being dragged.
		m.panel.Sv.FollowFrozen = m.panelSbDrag.Dragging
		cmd := m.updatePanel(msg)
		if m.panelInteractionActive() {
			m.throttleRender()
		}
		return cmd

	case boxMsg:
		msg.box.fromTask(msg.msg)
		if _, output := msg.msg.(outputItemsMsg); output && m.dialog == msg.box && m.dialogInteractionActive() {
			m.throttleRender()
		}
		return nil

	case displayengine.ConsoleDoneMsg:
		cmds := []tea.Cmd{m.updatePanel(msg)}
		if m.panelFocused {
			cmds = append(cmds, m.panel.FocusInput()) // for the next command
		}
		if msg.ConfigChanged {
			cmds = append(cmds, func() tea.Msg { return displayengine.ConfigChangedMsg{Config: config.LoadAppConfig()} })
		}
		if msg.AppsChanged {
			cmds = append(cmds, func() tea.Msg { return RefreshAppsListMsg{} })
		}
		return tea.Batch(cmds...)

	case displayengine.DoMsg:
		return msg()

	case ScreenMsg:
		if msg.Screen == m.activeScreen {
			return m.updateScreen(msg.Msg)
		}
		if i := slices.Index(m.screenStack, msg.Screen); i >= 0 {
			return m.updateStacked(i, msg.Msg)
		}
		return nil

	case RefreshAppsListMsg:
		return m.updateScreens(msg)

	case displayengine.ScrollDoneMsg:
		// For the list it names, which a dialog may be over by now.
		return m.updateAll(msg)

	case tea.KeyPressMsg:
		if cmd, handled := m.handleKeyMsg(msg); handled {
			return cmd
		}

	case tea.MouseMsg:
		cmd, handled := m.handleMouseMsg(msg)
		// Motion and wheel events can arrive far faster than a frame can be
		// composed (one motion event per cell crossed while dragging a
		// scrollbar thumb or resize handle; fast wheel/trackpad scrolling).
		// The event's state is applied above; only redundant frames are left
		// out: the next tick, or the click or release that follows, draws it.
		switch msg.(type) {
		case tea.MouseMotionMsg, tea.MouseWheelMsg:
			m.throttleRender()
		}
		if handled {
			return cmd
		}

	case openFromIconMsg:
		m.iconOptions, m.iconOptionsShown = msg.Screen, false
		return func() tea.Msg { return NavigateMsg{Screen: msg.Screen} }

	case flagsFromIconMsg:
		if m.flagsLocked() {
			return nil
		}
		d := NewFlagsToggleDialog(m.flags)
		m.iconFlags, m.iconFlagsShown = d, false
		return func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: d} }

	case ShowOptionsMsg:
		// On Options already, the icon does nothing; Back or Esc leaves.
		// Under a dialog too, since Options would open behind it.
		if m.onOptions() || m.dialogOpen() {
			return nil
		}
		// From a screen the icon's Options led to, the icon goes Back as Esc
		// does, prompting about unsaved changes, then on out past Options.
		if m.iconOptions != nil && (m.activeScreen == m.iconOptions || slices.Contains(m.screenStack, m.iconOptions)) {
			m.iconUnwind = m.activeScreen
			if ea, ok := m.activeScreen.(EscapeActioner); ok {
				return ea.EscapeAction()
			}
			return func() tea.Msg { return NavigateBackMsg{} }
		}
		if optionsFromIcon != nil {
			s := optionsFromIcon(m.connType)
			m.iconOptions, m.iconOptionsShown = s, false
			return func() tea.Msg { return NavigateMsg{Screen: s} }
		}
		return nil

	case toggleSessionFlagMsg:
		if m.flagsOpen() {
			return nil
		}
		yes, force, debug := m.flags.AssumeYes(), m.flags.Force(), m.flags.Debug()
		switch msg.Tag {
		case "YES":
			yes = !yes
		case "FORCE":
			force = !force
		case "DEBUG":
			debug = !debug
		}
		m.flags.Set(yes, force, debug, m.flags.VerboseLevel())
		m.refreshFlagsMenu()
		return func() tea.Msg { return displayengine.RefreshHeaderMsg{} }

	case setSessionVerbosityMsg:
		if m.flagsOpen() {
			return nil
		}
		m.flags.Set(m.flags.AssumeYes(), m.flags.Force(), m.flags.Debug(), msg.Level)
		m.refreshFlagsMenu()
		return func() tea.Msg { return displayengine.RefreshHeaderMsg{} }

	case flagsFromMenuMsg:
		// From the flags' own menu: they spin on into the dialog.
		if !m.flagsLocked() {
			m.backdrop.Header.StartProcessing(displayengine.HeaderFocusFlags)
		}
		return func() tea.Msg { return ShowGlobalFlagsMsg{} }

	case ShowGlobalFlagsMsg:
		// With the flags dialog already open, or another dialog but a task's
		// output box, nothing opens, so the flags' spinner doesn't start.
		if m.flagsLocked() {
			if m.backdrop.Header.ProcessingPending() {
				m.backdrop.Header.StopProcessing()
			}
			return nil
		}
		return func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: NewFlagsToggleDialog(m.flags)} }

	case ShowWebDisplaySettingsMsg:
		if _, ok := m.dialog.(*WebDisplayDialog); ok {
			if m.backdrop.Header.ProcessingPending() {
				m.backdrop.Header.StopProcessing()
			}
			return CloseDialog()
		}
		d := webmsg.GetDisplaySettings(m.webToken)
		current := WebDisplaySettings{
			FontFamily:     d.FontFamily,
			FontSize:       d.FontSize,
			UseDefaultFont: d.UseDefaultFont,
			RefreshRate:    d.RefreshRate,
		}
		if current.FontFamily == "" || current.FontSize == 0 {
			current = DefaultWebDisplaySettings()
		}
		dialog := NewWebDisplayDialog(current)
		dialog.session = m
		return m.openDialog(dialog, nil)

	case ShowPendingRestartMsg:
		return m.askRestart()

	case RestartMsg:
		return m.restart()

	case busyMsg:
		msg.answer <- m.losesWork()
		return nil

	case openLinkMsg:
		return m.openLink(msg.url, msg.title)

	case displayengine.TriggerHelpMsg:
		return m.showHelpCmd(msg.CapturedContext, msg.ScreenLevelOnly)

	case NavigateMsg:
		return m.navigate(msg)

	case openScreenMsg:
		if screen := msg.create(m); screen != nil {
			return m.navigate(NavigateMsg{Screen: screen})
		}
		return nil

	case NavigateBackMsg:
		return m.goBack(msg)

	case displayengine.ShowDialogMsg:
		if msg.Dialog == nil || msg.Dialog == m.activeScreen {
			return nil
		}
		return m.openDialog(msg.Dialog, nil)

	case ShowConfirmDialogMsg:
		return m.openDialog(newConfirmDialog(msg.Title, msg.Question, msg.DefaultYes), func(result any) tea.Cmd {
			if msg.OnResult == nil {
				return nil
			}
			yes, _ := result.(bool)
			return msg.OnResult(yes)
		})

	case ShowPromptDialogMsg:
		return m.openDialog(newPromptDialog(msg.Title, msg.Question, msg.Sensitive, msg.Value), func(result any) tea.Cmd {
			if msg.OnResult == nil {
				return nil
			}
			answer, _ := result.(promptResultMsg)
			return msg.OnResult(answer.result, answer.confirmed)
		})

	case ShowChoiceDialogMsg:
		return m.openDialog(newChoiceDialog(msg.Title, msg.Question, msg.Choices, msg.Default), func(result any) tea.Cmd {
			choice, ok := result.(int)
			if !ok {
				choice = len(msg.Choices) - 1
			}
			return msg.OnResult(choice)
		})

	case ShowMessageDialogMsg:
		return m.openDialog(newMessageDialog(msg.Title, msg.Message, msg.Type), nil)

	case ConfirmQuitMsg:
		return m.confirmQuit()

	case askMsg:
		if box, ok := m.dialog.(*ProgramBoxModel); ok {
			// The question gets the keys, which the log panel may have now.
			m.setPanelFocus(false)
			return box.ask(question{dialog: msg.dialog(), answer: msg.answer})
		}
		return m.openDialog(msg.dialog(), func(result any) tea.Cmd {
			msg.answer(result)
			return nil
		})

	case displayengine.CloseDialogMsg:
		m.originSpin = nil
		if box, ok := m.dialog.(*ProgramBoxModel); ok && box.asking() {
			return box.answerQuestion(msg.Result)
		}
		closing := m.dialog
		cmd := m.closeDialog(msg)
		m.describeEdit()
		return tea.Batch(cmd, m.answerClosed(closing, msg.Result))

	case FreezeDisplayMsg:
		m.suppressRender = true
		return nil

	case ThawDisplayMsg:
		m.backdrop.InvalidateBackdropCache()
		for _, shown := range append(m.openDialogs(), m.activeScreen) {
			if ic, ok := shown.(interface{ InvalidateCache() }); ok {
				ic.InvalidateCache()
			}
		}
		m.suppressRender = false
		// Has every cell written again, over what the browser left.
		return tea.ClearScreen

	case UpdateHeaderMsg:
		m.backdrop.Header.SyncFlags()
		// The header also reads what it shows as it renders, such as a pending
		// restart.
		m.backdrop.InvalidateBackdropCache()
		return nil

	case displayengine.ConfigChangedMsg:
		m.config = msg.Config
		applyAppearance(m.ctx, m.connType, m.config)
		m.backdrop.InvalidateBackdropCache()
		m.backdrop.Header.SyncFlags()
		cmd := m.updatePanel(msg)
		m.layOut()
		// Screens under the top one restyle too, e.g. an editor left open
		// while Options was opened from the status bar icon.
		return tea.Batch(cmd, m.updateScreens(msg))
	}

	var cmds []tea.Cmd
	if _, isKey := msg.(tea.KeyPressMsg); !isKey || m.dialog == nil {
		cmds = append(cmds, m.updateBackdrop(msg))
	}
	cmds = append(cmds, m.updateTop(msg))
	return tea.Batch(cmds...)
}

// updateTop gives msg to the top dialog, or to the screen when none is open.
func (m *AppModel) updateTop(msg tea.Msg) tea.Cmd {
	if m.dialog != nil {
		return m.updateDialog(msg)
	}
	return m.updateScreen(msg)
}

// updateDialog gives msg to the top dialog, if there's one.
func (m *AppModel) updateDialog(msg tea.Msg) tea.Cmd {
	if m.dialog == nil {
		return nil
	}
	var cmd tea.Cmd
	m.dialog, cmd = m.dialog.Update(msg)
	return cmd
}

// updateScreen gives msg to the active screen.
func (m *AppModel) updateScreen(msg tea.Msg) tea.Cmd {
	if m.activeScreen == nil {
		return nil
	}
	updated, cmd := m.activeScreen.Update(msg)
	if s, ok := updated.(ScreenModel); ok {
		m.activeScreen = s
	}
	return cmd
}

// updateStacked gives msg to screen i of those under the active one.
func (m *AppModel) updateStacked(i int, msg tea.Msg) tea.Cmd {
	updated, cmd := m.screenStack[i].Update(msg)
	if s, ok := updated.(ScreenModel); ok {
		m.screenStack[i] = s
	}
	return cmd
}

// updateScreens gives msg to the active screen and those under it.
func (m *AppModel) updateScreens(msg tea.Msg) tea.Cmd {
	cmds := []tea.Cmd{m.updateScreen(msg)}
	for i := range m.screenStack {
		cmds = append(cmds, m.updateStacked(i, msg))
	}
	return tea.Batch(cmds...)
}

// updateAll gives msg to every screen and dialog that's open.
func (m *AppModel) updateAll(msg tea.Msg) tea.Cmd {
	cmds := []tea.Cmd{m.updateScreens(msg), m.updateDialog(msg)}
	for i, d := range m.dialogStack {
		var cmd tea.Cmd
		m.dialogStack[i], cmd = d.Update(msg)
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// updatePanel gives msg to the log panel.
func (m *AppModel) updatePanel(msg tea.Msg) tea.Cmd {
	busy := m.panel.CommandInProgress()
	updated, cmd := m.panel.Update(msg)
	m.panel = updated.(displayengine.PanelModel)
	if m.panel.CommandInProgress() != busy {
		m.showCommandLock()
	}
	return cmd
}

// updateBackdrop gives msg to the status bar.
func (m *AppModel) updateBackdrop(msg tea.Msg) tea.Cmd {
	updated, cmd := m.backdrop.Update(msg)
	m.backdrop = updated.(*displayengine.BackdropModel)
	return cmd
}

// showHelpText has the help line show the text of the top dialog, or of the
// screen.
func (m *AppModel) showHelpText() {
	var top any = m.activeScreen
	if m.dialog != nil {
		top = m.dialog
	}
	if h, ok := top.(interface{ HelpText() string }); ok {
		m.backdrop.SetHelpText(h.HelpText())
	}
}

// throttleRender keeps the last frame on screen if it was drawn just now. The
// next tick draws what changed.
func (m *AppModel) throttleRender() {
	m.renderSkipped = !m.interactionRenderDue()
	m.renderPending = m.renderPending || m.renderSkipped
}

// navigate opens msg's screen, unless another session is editing and it would
// too.
func (m *AppModel) navigate(msg NavigateMsg) tea.Cmd {
	// Not while a screen is still loading: this may be the press that opened it,
	// again.
	for _, s := range append(slices.Clone(m.screenStack), m.activeScreen) {
		if l, ok := s.(interface{ IsLoading() bool }); ok && l.IsLoading() && !m.needsInit[s] {
			return nil
		}
	}
	if msg.Screen == nil {
		return nil
	}
	if msg.Screen.IsDestructive() &&
		!sessionlocks.Sessions.AcquireEditLock(m.clientIP, msg.Screen.Title(), sessionlocks.SourceMenu, m.connType, m.sessionKey) {
		busy := editLockBusyMsg(sessionlocks.Sessions.ReadEditInfo(), msg.Screen.Title())
		return m.openDialog(newMessageDialog("Resource Busy", busy, MessageError), nil)
	}

	if m.activeScreen != nil {
		// What opened the screen spins until it shows.
		m.stopScreenSpinner()
		m.screenStack = append(m.screenStack, m.activeScreen)
	}
	m.screenStack = append(m.screenStack, msg.PushStack...)
	for _, s := range msg.PushStack {
		m.needsInit[s] = true
	}
	m.activeScreen = msg.Screen
	m.needsInit[msg.Screen] = true
	return m.showScreen()
}

// goBack closes the screen, showing the one it was opened from. On a page of its
// own that's exiting, which is asked about first.
func (m *AppModel) goBack(msg NavigateBackMsg) tea.Cmd {
	if m.iconUnwind != nil && m.activeScreen == m.iconUnwind {
		m.iconUnwind, m.iconUnwinding = nil, true
	}
	under := len(m.screenStack) - 1
	if under < 0 {
		m.iconUnwinding = false
		return ConfirmExitAction()
	}
	m.activeScreen, m.screenStack = m.screenStack[under], m.screenStack[:under]
	m.stopScreenSpinner()
	cmds := []tea.Cmd{m.showScreen()}
	if m.editScreen() == nil {
		sessionlocks.Sessions.ReleaseEditHold(m.sessionKey, sessionlocks.SourceMenu)
	}
	if m.iconUnwinding {
		m.iconUnwinding = m.iconOptions != nil && (m.activeScreen == m.iconOptions || slices.Contains(m.screenStack, m.iconOptions))
		if m.iconUnwinding {
			cmds = append(cmds, navigateBack)
		}
	}
	if msg.Refresh {
		cmds = append(cmds, func() tea.Msg { return RefreshAppsListMsg{} })
	}
	return tea.Batch(cmds...)
}

// showScreen has the screen that has just become the active one take its place,
// starting it if it's new.
func (m *AppModel) showScreen() tea.Cmd {
	m.showHelpText()
	m.layOut()
	m.updateComponentFocus()
	m.describeEdit()
	m.pageChanged()
	m.showCommandLock()
	cmd := m.updateScreen(displayengine.LockStateChangedMsg{LockedByOthers: m.lockedByOthers})
	if m.needsInit[m.activeScreen] {
		delete(m.needsInit, m.activeScreen)
		cmd = tea.Batch(cmd, m.activeScreen.Init())
	}
	return cmd
}

// closeDialog closes the top dialog, going back to the one under it or to the
// screen. Its result, unless that's the answer to a question (see answerClosed),
// is for the screen, closing what's still open over that, or with
// ForwardToParent for the dialog under it.
func (m *AppModel) closeDialog(msg displayengine.CloseDialogMsg) tea.Cmd {
	_, menu := m.dialog.(*displayengine.ContextMenuModel)
	forward := forwardResult(msg.Result)
	m.dialog = nil
	if len(m.dialogStack) > 0 && (forward == nil || msg.ForwardToParent || m.activeScreen == nil) {
		m.restoreParentDialog()
		return forward
	}
	if m.activeScreen == nil {
		// A program box on its own has closed.
		if done, _ := msg.Result.(bool); done && !m.panel.CommandInProgress() {
			return tea.Quit
		}
		return ConfirmExitAction()
	}
	m.dialogStack = nil
	m.stopScreenSpinner()
	if !menu {
		// A menu that the status bar has opened leaves it the focus, which the
		// next Esc takes away.
		m.setHeaderFocus(displayengine.HeaderFocusNone)
		if tb, ok := m.activeScreen.(displayengine.TitleBarFocusable); ok {
			tb.BlurTitleBar()
		}
	}
	m.updateComponentFocus()
	return forward
}

// forwardResult returns the command that delivers the result a dialog has closed
// with: a message, or a command to run. An answer to a question is neither.
func forwardResult(result any) tea.Cmd {
	switch result := result.(type) {
	case nil, bool, int, promptResultMsg:
		return nil
	case tea.Cmd:
		return result
	case func() tea.Msg:
		return result
	default:
		return func() tea.Msg { return result }
	}
}

// restoreParentDialog pops the dialog under the one that closed and gives it
// back the focus.
func (m *AppModel) restoreParentDialog() {
	m.dialog = m.dialogStack[len(m.dialogStack)-1]
	m.dialogStack = m.dialogStack[:len(m.dialogStack)-1]
	m.updateComponentFocus()
	// Its title bar's icons don't keep the focus.
	if tb, ok := m.dialog.(displayengine.TitleBarFocusable); ok {
		tb.BlurTitleBar()
	}
	// The button or row that opened the one that closed stops spinning (e.g.
	// Exit, answered No).
	if cp, ok := m.dialog.(interface{ ClearProcessingState() }); ok {
		cp.ClearProcessingState()
	}
	m.stopClosedHeaderSpin()
}

// focusedDialog returns the top dialog, or the one under it when that's a context
// menu, which leaves what it's over the focus. Nil is the screen.
func (m *AppModel) focusedDialog() tea.Model {
	if _, menu := m.dialog.(*displayengine.ContextMenuModel); !menu {
		return m.dialog
	}
	if n := len(m.dialogStack); n > 0 {
		return m.dialogStack[n-1]
	}
	return nil
}

// dialogOverPanel reports whether a dialog keeps the focus from the log panel: any
// but a program box, beside which the panel can be used.
func (m *AppModel) dialogOverPanel() bool {
	d := m.focusedDialog()
	_, box := d.(*ProgramBoxModel)
	return d != nil && !box
}

// panelHasKeys reports whether the keys and the mouse wheel are for the log panel.
func (m *AppModel) panelHasKeys() bool {
	_, box := m.dialog.(*ProgramBoxModel)
	return m.panelFocused && (m.dialog == nil || box)
}

// setPanelFocus gives the log panel the focus, or takes it away. Under a dialog the
// focus stays where it is, for when that closes.
func (m *AppModel) setPanelFocus(focused bool) {
	if m.dialogOverPanel() {
		return
	}
	m.panelFocused = focused
	m.panelTitleFocused = false
	if focused {
		m.backdrop.Header.SetFocus(displayengine.HeaderFocusNone)
		m.backdrop.InvalidateBackdropCache()
	} else {
		m.panel.Input.Blur()
		m.panel.InputFocused = false
	}
	m.updateComponentFocus()
}

// setPanelTitleFocus gives the log panel's title bar the focus, or takes it away.
func (m *AppModel) setPanelTitleFocus(focused bool) {
	m.panelTitleFocused = focused
	if focused {
		m.panelFocused = false
		m.panel.Input.Blur()
		m.panel.InputFocused = false
		m.backdrop.Header.SetFocus(displayengine.HeaderFocusNone)
		m.backdrop.InvalidateBackdropCache()
	}
	m.updateComponentFocus()
}

// setHeaderFocus gives a status bar item the focus, or with HeaderFocusNone takes it
// away.
func (m *AppModel) setHeaderFocus(focus displayengine.HeaderFocus) {
	m.backdrop.Header.SetFocus(focus)
	m.backdrop.InvalidateBackdropCache()
	if focus != displayengine.HeaderFocusNone {
		m.panelFocused = false
		m.panelTitleFocused = false
		m.panel.Input.Blur()
		m.panel.InputFocused = false
	}
	m.updateComponentFocus()
}

// updateComponentFocus tells the log panel, the screen and the top dialog whether
// they have the focus now.
func (m *AppModel) updateComponentFocus() {
	underDialog := m.dialogOverPanel()
	m.panel.Focused = m.panelFocused && !underDialog
	switch title := m.panelTitleFocused && !underDialog; {
	case title && !m.panel.TitleBarFocused():
		m.panel.FocusTitleBar()
		m.panel.SetWidget(displayengine.PanelWidgetUp)
	case !title && m.panel.TitleBarFocused():
		m.panel.BlurTitleBar()
	}

	inPanel := m.panelFocused || m.panelTitleFocused
	elsewhere := inPanel || m.backdrop.Header.GetFocus() != displayengine.HeaderFocusNone
	_, menu := m.dialog.(*displayengine.ContextMenuModel)
	_, message := m.dialog.(*messageDialogModel)
	if s, ok := m.activeScreen.(interface{ SetFocused(bool) }); ok {
		// Its selected item stays highlighted under a context menu.
		s.SetFocused((m.dialog == nil || menu) && !elsewhere)
	}
	if s, ok := m.activeScreen.(interface{ SetListFocusOverride(bool) }); ok {
		// Under a message that item does too, though the title has no focus.
		s.SetListFocusOverride(message && !elsewhere)
	}
	if d, ok := m.dialog.(interface{ SetFocused(bool) }); ok {
		_, box := m.dialog.(*ProgramBoxModel)
		d.SetFocused(!box || !inPanel)
	}
}

// layOut gives the status bar, the screen, the log panel and the open dialogs the
// room there is for them. The first size does it for all that came before.
func (m *AppModel) layOut() {
	if !m.ready {
		return
	}
	m.backdrop.SetSize(m.width, m.backdropHeight())
	w, h := m.getContentArea()
	if m.activeScreen != nil {
		m.activeScreen.SetSize(w, h)
	}
	// How high the panel can be takes the screen's MinHeight, known once the
	// screen has a size.
	m.applyPanelMax()
	m.panel.SetSize(m.width, m.height)
	m.backdrop.SetSize(m.width, m.backdropHeight())
	if w2, h2 := m.getContentArea(); m.activeScreen != nil && (w2 != w || h2 != h) {
		m.activeScreen.SetSize(w2, h2)
	}
	for _, d := range m.openDialogs() {
		m.sizeDialog(d)
	}
}

// resizePanel makes the log panel rows higher, or lower for less than 0.
func (m *AppModel) resizePanel(rows int) {
	m.panel.ResizeBy(rows)
	m.layOut()
}

// applyPanelMax limits the log panel's height to what leaves the screen its
// minimum.
func (m *AppModel) applyPanelMax() {
	minContentH := displayengine.MinDialogHeight
	if mh, ok := m.activeScreen.(interface{ MinHeight() int }); ok {
		minContentH = max(minContentH, mh.MinHeight())
	}
	_, contentH := m.contentArea(m.height, false)
	maxHeight := max(contentH-minContentH, 2)
	m.panel.SetMaxHeight(maxHeight)
	if m.panel.Expanded && m.panel.PanelHeight > maxHeight {
		m.panel.PanelHeight = maxHeight
	}
}

// backdropHeight returns the height available for the backdrop (terminal minus log panel).
func (m *AppModel) backdropHeight() int {
	return m.height - m.panel.Height()
}

// showCommandLock has the screen show whether a console command is running: Exit,
// and what changes the configuration, wait for it.
func (m *AppModel) showCommandLock() {
	if s, ok := m.activeScreen.(interface{ SetCommandLocked(bool) }); ok {
		s.SetCommandLocked(m.panel.CommandInProgress())
	}
}

// dialogDepth returns how many dialogs are open, the top one included.
func (m *AppModel) dialogDepth() int {
	if m.dialog == nil {
		return len(m.dialogStack)
	}
	return len(m.dialogStack) + 1
}

// bindHeaderOrigin ties a header item that just started processing (a
// click, Enter or middle-click on flags or a version) to the dialog about
// to open, remembering the depth beneath it: it spins until dialogs close
// back to that depth (see stopClosedHeaderSpin).
func (m *AppModel) bindHeaderOrigin() {
	if m.backdrop.Header.ProcessingPending() {
		m.backdrop.Header.BindProcessing()
		m.headerOriginDepth = m.dialogDepth()
		m.backdrop.InvalidateBackdropCache() // it starts spinning
	}
}

// stopClosedHeaderSpin stops the header item spinning while the dialog it
// opened is up (see bindHeaderOrigin) once dialogs close back past it, as
// restoreParentDialog and stopScreenSpinner stop what they return to. The
// backdrop caches the header's drawing, so a change invalidates it.
func (m *AppModel) stopClosedHeaderSpin() {
	if !m.backdrop.Header.ProcessingBound() || m.dialogDepth() > m.headerOriginDepth {
		return
	}
	m.backdrop.Header.StopProcessing()
	m.backdrop.InvalidateBackdropCache()
}

// stopScreenSpinner stops the active screen's button spinner, run when a
// dialog it opened (directly or through others) closes back to it.
func (m *AppModel) stopScreenSpinner() {
	if cp, ok := m.activeScreen.(interface{ ClearProcessingState() }); ok {
		cp.ClearProcessingState()
	}
	m.stopClosedHeaderSpin()
}

// getContentArea returns the dimensions available for screens and dialogs.
func (m *AppModel) getContentArea() (int, int) {
	return m.contentArea(m.backdropHeight(), false)
}

// contentArea returns the room between the status bar and the help line in height rows
// of the screen, less that for a dialog's shadow, and its halo if it has one.
func (m *AppModel) contentArea(height int, halo bool) (int, int) {
	return displayengine.GetLayout().ContentArea(m.width, height, displayengine.ActiveAppearance().Shadow, halo,
		m.backdrop.ChromeHeight()-1, m.backdrop.HelplineActualHeight())
}

// getDialogArea returns the dimensions available for d. Help covers the log panel
// too, and a context menu, which opens at the mouse, can be anywhere.
func (m *AppModel) getDialogArea(d tea.Model) (int, int) {
	switch d.(type) {
	case *HelpDialogModel:
		return m.contentArea(m.height, true)
	case *displayengine.ContextMenuModel:
		return m.width, m.height
	default:
		return m.getContentArea()
	}
}
