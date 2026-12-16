package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/graphics"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/terminals"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/version"
)

// Update implements tea.Model. Wraps updateWithTint so this session's own
// connType's tint and color profile (see ActivateSessionRenderContext) are
// active for the duration of the update -- concurrent sessions of a
// different connType/profile don't clobber each other's rendering.
func (m *AppModel) Update(msg tea.Msg) (model tea.Model, cmd tea.Cmd) {
	ActivateSessionRenderContext(m.connType, m.colorProfile, func() {
		defer displayengine.SetKeyTracker(&m.keys)()
		model, cmd = m.updateWithTint(msg)
		m.syncOptionsSpinner()
	})
	return model, cmd
}

// pageName returns the page a restart resumes on: the active screen's, or,
// while the icon's Options or a screen opened from it is up, the page of the
// screen under that Options.
func (m *AppModel) pageName() string {
	if m.activeScreen == nil {
		return ""
	}
	if m.iconOptions != nil {
		chain := append(slices.Clone(m.screenStack), m.activeScreen)
		if i := slices.Index(chain, m.iconOptions); i > 0 {
			return chain[i-1].MenuName()
		} else if i == 0 {
			return ""
		}
	}
	return m.activeScreen.MenuName()
}

// syncOptionsSpinner spins the status bar icon while the Options menu it
// opened, or a screen reached from it, is showing, or the flags dialog it
// opened is open, and forgets each once it has closed. Its right-click
// menu and help spin it as any item's do (spinOrigin).
func (m *AppModel) syncOptionsSpinner() {
	if m.iconOptions == nil && m.iconFlags == nil || m.backdrop == nil || m.backdrop.Header == nil {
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

func (m *AppModel) updateWithTint(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer func() {
		if r := recover(); r != nil {
			// Restore terminal immediately
			EmergencyShutdown()

			// Log and exit
			logger.FatalWithStackSkip(m.ctx, 2, "TUI Update Panic: %v", r)
		}
	}()

	// The terminal's reply to the Init()-time DA1 query (see model.go's
	// graphicsSupported doc comment). Handled before the !m.ready gate below
	// since the reply can arrive before the first WindowSizeMsg; doesn't
	// affect anything currently on screen, so no re-render is needed.
	if da1, ok := msg.(uv.PrimaryDeviceAttributesEvent); ok {
		if graphics.HasSixelSupport(da1) {
			m.graphicsSupported = true
		}
		return m, nil
	}

	// Input with no dialog up means a Back the icon asked for was cancelled.
	if m.iconUnwind != nil && m.dialog == nil {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.MouseClickMsg:
			m.iconUnwind = nil
		}
	}

	// View asks for key event types so held keys can be told from presses. A
	// release only updates which keys are down: nothing acts on one.
	switch msg := msg.(type) {
	case tea.KeyboardEnhancementsMsg:
		m.keys.SetEventTypes(msg.SupportsEventTypes())
		return m, nil
	case tea.KeyReleaseMsg:
		m.keys.Observe(msg)
		return m, nil
	case tea.KeyPressMsg:
		m.keys.Observe(msg)
	}

	if reply, ok := msg.(uv.KittyGraphicsEvent); ok {
		if graphics.IsKittyProbeReply(reply.Options.ID, reply.Payload) && !m.noPlaceholders {
			m.kittyImages = true
			m.panel.SetGraphicsSupported(true)
		}
		return m, nil
	}

	if version, ok := msg.(tea.TerminalVersionMsg); ok {
		// Either reply may come first.
		if info, ok := terminals.Lookup(version.Name); ok && info.NoKittyPlaceholders {
			m.noPlaceholders = true
			m.kittyImages = false
			m.panel.SetGraphicsSupported(false)
		}
	}

	if support, ok := msg.(tea.ImageSupportMsg); ok {
		m.applyImageSupport(support)
		return m, nil
	}
	if bg, ok := msg.(tea.BackgroundColorMsg); ok {
		m.applyTerminalBackground(bg)
		return m, nil
	}

	msg = m.keyAlias(msg)

	var cmds []tea.Cmd

	// Reset each cycle so only the coalesced-motion/wheel case below (which
	// re-sets it when throttling) can make View() return the cached frame --
	// every other message type always gets a fresh render.
	m.renderSkipped = false

	if !m.ready {
		switch msg.(type) {
		case tea.WindowSizeMsg:
			// Allow resizing to proceed
		case EnvLoadDoneMsg, RefreshAppsListMsg, SubDialogMsg, SubDialogResultMsg,
			UniversalPromptMsg, ShowConfirmDialogMsg, ShowPromptDialogMsg, ShowMessageDialogMsg,
			ConfirmQuitMsg, displayengine.ConsoleLockMsg:
			// Allow data-loading, dialog triggers, and results to pass through
			// even if terminal size isn't yet synced. ConsoleLockMsg must also pass:
			// the lockfile watcher's startup goroutine sends the pre-existing
			// edit.lock state almost immediately, racing the first WindowSizeMsg --
			// if dropped here, m.lockedByOthers never gets set and no menu ever
			// shows the lock markers for a lock that was already held at launch.
		default:
			return m, nil
		}
	}

	if _, ok := msg.(displayengine.WidgetClearPressMsg); ok {
		m.panel.ClearPress()
		// Forward to dialog and screen so their title bar pressed states also clear,
		// even if a different dialog (e.g. help) was open when the tick fired.
		if m.dialog != nil {
			m.dialog, _ = m.dialog.Update(msg)
		}
		if m.activeScreen != nil {
			updated, _ := m.activeScreen.Update(msg)
			if sm, ok := updated.(ScreenModel); ok {
				m.activeScreen = sm
			}
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case displayengine.PanelCommandLockChangedMsg:
		m.updateExitLockedState(msg.Locked)
		return m, logger.BatchRecoverTUI(m.ctx, cmds...)

	case triggerComposeUpdateMsg:
		return m, func() tea.Msg { return doTriggerComposeUpdate(m.clientIP, m.connType, m.sessionKey) }

	case triggerComposeStopMsg:
		return m, func() tea.Msg { return doTriggerComposeStop(m.clientIP, m.connType, m.sessionKey) }

	case triggerDockerPruneMsg:
		return m, func() tea.Msg { return doTriggerDockerPrune(m.clientIP, m.connType, m.sessionKey, m.colorProfile) }

	case displayengine.LockStateChangedMsg:
		// Broadcast lock changes to both the active screen and any open dialog
		// to ensure background items update even if a dialog has focus.
		if m.activeScreen != nil {
			_, cmd := m.activeScreen.Update(msg)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		if m.dialog != nil {
			var cmd tea.Cmd
			m.dialog, cmd = m.dialog.Update(msg)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmds...)

	case displayengine.PickChoiceMsg:
		// A choice picked in a context menu: it goes to what the menu is
		// over, the dialog under it or the screen, and the menu redraws. A
		// menu closed before the pick arrives leaves the top dialog its owner.
		var cmd tea.Cmd
		menu, menuUp := m.dialog.(*displayengine.ContextMenuModel)
		if n := len(m.dialogStack); menuUp && n > 0 {
			m.dialogStack[n-1], cmd = m.dialogStack[n-1].Update(msg.Msg)
		} else if !menuUp && m.dialog != nil {
			m.dialog, cmd = m.dialog.Update(msg.Msg)
		} else if m.activeScreen != nil {
			updated, sCmd := m.activeScreen.Update(msg.Msg)
			if sm, ok := updated.(ScreenModel); ok {
				m.activeScreen = sm
			}
			cmd = sCmd
		}
		if menuUp {
			menu.Rebuild()
			// A pick's handler may stop the spin of the row the menu is
			// still open on.
			if m.originSpin != nil {
				m.originSpin()
				if m.backdrop != nil {
					m.backdrop.InvalidateBackdropCache()
				}
			}
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmd)

	case regionActivateMsg:
		// A status bar item's activate item: what a click on it does.
		if m.backdrop == nil || m.awaitingAnswer() && !regionOpensNoDialog(msg.ID) {
			return m, nil
		}
		updated, cmd := m.backdrop.Update(displayengine.LayerHitMsg{ID: msg.ID, Button: tea.MouseLeft})
		if backdrop, ok := updated.(*displayengine.BackdropModel); ok {
			m.backdrop = backdrop
		}
		return m, cmd

	case displayengine.TogglePanelMsg:
		updated, cmd := m.panel.Update(msg)
		m.panel = updated.(displayengine.PanelModel)
		// Sync focus with expansion state
		m.setPanelFocus(m.panel.Expanded)
		// Resize backdrop, screen, and dialog to match new panel height
		m.backdrop.SetSize(m.width, m.backdropHeight())

		caW, caH := m.getContentArea()
		if m.activeScreen != nil {
			m.activeScreen.SetSize(caW, caH)
		}
		if m.dialog != nil {
			if sizable, ok := m.dialog.(interface{ SetSize(int, int) }); ok {
				dW, dH := m.getDialogArea(m.dialog)
				sizable.SetSize(dW, dH)
			}
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmd)

	case displayengine.MenuDeferredActionMsg:
		// Route to both the active screen AND any open dialog — these messages are
		// scoped by instanceID so each recipient ignores ones that aren't its own.
		// Dialogs that are MenuModels (e.g. flags, shadow dropdown) own their own
		// spinner/deferred-action pairs and must receive these messages directly.
		var screenCmd, dialogCmd tea.Cmd
		if m.activeScreen != nil {
			updated, cmd := m.activeScreen.Update(msg)
			if sm, ok := updated.(ScreenModel); ok {
				m.activeScreen = sm
			}
			screenCmd = cmd
		}
		if m.dialog != nil {
			m.dialog, dialogCmd = m.dialog.Update(msg)
		}
		return m, logger.BatchRecoverTUI(m.ctx, screenCmd, dialogCmd)

	case globalTickMsg:
		// Advance all active spinners before the repaint so the frame is already
		// updated when Bubble Tea flushes the frame to the terminal.
		advanced := m.panel.AdvanceSpinners(msg.time)
		if sa, ok := m.dialog.(SpinnerAdvancer); ok && sa.AdvanceSpinners(msg.time) {
			advanced = true
		}
		if m.backdrop.Header.ExpirePending(msg.time) || m.backdrop.Header.AdvanceSpinner(msg.time) {
			m.backdrop.InvalidateBackdropCache()
			advanced = true
		}
		// Dialogs under the top one are drawn too, and a button there spins
		// while the dialog its action opened is up (e.g. Exit under its
		// prompt).
		for _, d := range m.dialogStack {
			if sa, ok := d.(SpinnerAdvancer); ok && sa.AdvanceSpinners(msg.time) {
				advanced = true
			}
		}
		if sa, ok := m.activeScreen.(SpinnerAdvancer); ok && sa.AdvanceSpinners(msg.time) {
			advanced = true
		}
		// A tick that moved nothing reuses the last frame, unless a
		// coalesced motion/wheel frame is still waiting to be drawn.
		m.renderSkipped = !advanced && !m.renderPending && m.haveCachedView
		return m, logger.BatchRecoverTUI(m.ctx, globalTickCmd(m.connType))

	case displayengine.PanelLinesMsg:
		// Freeze auto-follow while the log-panel scrollbar thumb is being
		// dragged, so new lines can't yank the view back to the bottom out
		// from under the user's manual scroll.
		m.panel.Sv.FollowFrozen = m.panelSbDrag.Dragging
		updated, cmd := m.panel.Update(msg)
		m.panel = updated.(displayengine.PanelModel)
		if m.panelInteractionActive() {
			m.renderSkipped = !m.interactionRenderDue()
			m.renderPending = m.renderPending || m.renderSkipped
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmd)

	case displayengine.ReplaceOutputMsg:
		// A running programbox dialog is the true owner of live-updating output
		// (e.g. compose progress). Route it there, never to the panel, even if
		// the panel also has a command pipe open — otherwise an unrelated
		// programbox's live output bleeds into the console panel.
		//
		// While the dialog/panel is actively being dragged or was just
		// wheel-scrolled, these renders are throttled to the same frame
		// budget as mouse motion (state is still applied on every message;
		// only the redraw is coalesced). Scoped per-component so mouse
		// activity elsewhere on screen has no effect on this viewport.
		if pb, ok := m.dialog.(*ProgramBoxModel); ok && !pb.done {
			dialog, cmd := pb.Update(msg)
			m.dialog = dialog
			if m.dialogInteractionActive() {
				m.renderSkipped = !m.interactionRenderDue()
				m.renderPending = m.renderPending || m.renderSkipped
			}
			return m, logger.BatchRecoverTUI(m.ctx, cmd)
		}
		if m.panel.ConsoleCancel != nil {
			m.panel.Sv.FollowFrozen = m.panelSbDrag.Dragging
			updated, cmd := m.panel.Update(msg)
			m.panel = updated.(displayengine.PanelModel)
			if m.panelInteractionActive() {
				m.renderSkipped = !m.interactionRenderDue()
				m.renderPending = m.renderPending || m.renderSkipped
			}
			return m, logger.BatchRecoverTUI(m.ctx, cmd)
		}

	case outputItemsMsg:
		// A program box task's batch: throttled like its live output above.
		if pb, ok := m.dialog.(*ProgramBoxModel); ok {
			dialog, cmd := pb.Update(msg)
			m.dialog = dialog
			if m.dialogInteractionActive() {
				m.renderSkipped = !m.interactionRenderDue()
				m.renderPending = m.renderPending || m.renderSkipped
			}
			return m, logger.BatchRecoverTUI(m.ctx, cmd)
		}

	case displayengine.ConsoleOutputMsg:
		m.panel.Sv.FollowFrozen = m.panelSbDrag.Dragging
		updated, cmd := m.panel.Update(msg)
		m.panel = updated.(displayengine.PanelModel)
		m.updateExitLocked()
		if m.panelInteractionActive() {
			m.renderSkipped = !m.interactionRenderDue()
			m.renderPending = m.renderPending || m.renderSkipped
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmd)

	case displayengine.ConsoleOutputReadyMsg:
		updated, cmd := m.panel.Update(msg)
		m.panel = updated.(displayengine.PanelModel)
		return m, logger.BatchRecoverTUI(m.ctx, cmd)

	case displayengine.ConsoleDoneMsg:
		updated, cmd := m.panel.Update(msg)
		m.panel = updated.(displayengine.PanelModel)
		if msg.ConfigChanged {
			conf := config.LoadAppConfig()
			cmd = tea.Batch(cmd, func() tea.Msg { return displayengine.ConfigChangedMsg{Config: conf} })
		}
		if msg.AppsChanged {
			cmd = tea.Batch(cmd, func() tea.Msg { return RefreshAppsListMsg{} })
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmd)

	case displayengine.ScrollDoneMsg:
		if m.dialog != nil {
			updated, cmd := m.dialog.Update(msg)
			m.dialog = updated
			return m, logger.BatchRecoverTUI(m.ctx, cmd)
		}
		if m.activeScreen != nil {
			updated, cmd := m.activeScreen.Update(msg)
			if s, ok := updated.(ScreenModel); ok {
				m.activeScreen = s
			}
			return m, logger.BatchRecoverTUI(m.ctx, cmd)
		}

	case displayengine.DragDoneMsg:
		if msg.ID == displayengine.ResizeZoneID {
			updated, cmd := m.panel.Update(msg)
			m.panel = updated.(displayengine.PanelModel)
			m.refreshPanelLayout()
			return m, logger.BatchRecoverTUI(m.ctx, cmd)
		}

	case tea.KeyMsg:
		if model, cmd, handled := m.handleKeyMsg(msg); handled {
			return model, logger.BatchRecoverTUI(m.ctx, cmd)
		}

	case tea.MouseClickMsg, tea.MouseWheelMsg, tea.MouseMotionMsg, tea.MouseReleaseMsg:
		// Convert to tea.MouseMsg interface for the handler
		resModel, resCmd, handled := m.handleMouseMsg(msg.(tea.MouseMsg))
		m = resModel.(*AppModel) // Preserve any state changes from handleMouseMsg

		// Motion and wheel events can arrive far faster than a frame can be
		// composed (one motion event per cell crossed while dragging a
		// scrollbar thumb or resize handle; fast wheel/trackpad scrolling).
		// handleMouseMsg above has already applied this event's state
		// unconditionally, so coalescing the render here only drops
		// redundant intermediate frames -- the next tick or the eventual
		// click/release (never throttled) always flushes the latest state.
		switch msg.(type) {
		case tea.MouseMotionMsg, tea.MouseWheelMsg:
			m.renderSkipped = !m.interactionRenderDue()
			m.renderPending = m.renderPending || m.renderSkipped
		}

		if handled {
			// Update helpline on click/wheel/release — selection can change.
			// Skip on motion: hover doesn't change the active item, and motion
			// events fire at high frequency, making this a hot path over SSH.
			if _, isMotion := msg.(tea.MouseMotionMsg); !isMotion {
				if m.dialog != nil {
					if h, ok := m.dialog.(interface{ HelpText() string }); ok {
						m.backdrop.SetHelpText(h.HelpText())
					}
				} else if m.activeScreen != nil {
					m.backdrop.SetHelpText(m.activeScreen.HelpText())
				}
			}
			return m, logger.BatchRecoverTUI(m.ctx, resCmd)
		}
		if resCmd != nil {
			cmds = append(cmds, resCmd)
		}
		// Fall through to common update logic (backdrop and activeScreen)

	case openFromIconMsg:
		m.iconOptions, m.iconOptionsShown = msg.Screen, false
		return m, func() tea.Msg { return NavigateMsg{Screen: msg.Screen} }

	case flagsFromIconMsg:
		if m.flagsLocked() {
			return m, nil
		}
		d := NewFlagsToggleDialog(m.flags)
		m.iconFlags, m.iconFlagsShown = d, false
		return m, func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: d} }

	case ShowOptionsMsg:
		// On Options already, the icon does nothing; Back or Esc leaves.
		// Under a dialog too, since Options would open behind it.
		if m.onOptions() || m.dialogOpen() {
			return m, nil
		}
		// From a screen the icon's Options led to, the icon goes Back as Esc
		// does, prompting about unsaved changes, then on out past Options.
		if m.iconOptions != nil && (m.activeScreen == m.iconOptions || slices.Contains(m.screenStack, m.iconOptions)) {
			m.iconUnwind = m.activeScreen
			if ea, ok := m.activeScreen.(EscapeActioner); ok {
				return m, ea.EscapeAction()
			}
			return m, func() tea.Msg { return NavigateBackMsg{} }
		}
		if optionsFromIcon != nil {
			s := optionsFromIcon(m.connType)
			m.iconOptions, m.iconOptionsShown = s, false
			return m, func() tea.Msg { return NavigateMsg{Screen: s} }
		}
		return m, nil

	case toggleSessionFlagMsg:
		if m.flagsOpen() {
			return m, nil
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
		return m, func() tea.Msg { return displayengine.RefreshHeaderMsg{} }

	case setSessionVerbosityMsg:
		if m.flagsOpen() {
			return m, nil
		}
		m.flags.Set(m.flags.AssumeYes(), m.flags.Force(), m.flags.Debug(), msg.Level)
		m.refreshFlagsMenu()
		return m, func() tea.Msg { return displayengine.RefreshHeaderMsg{} }

	case flagsFromMenuMsg:
		// From the flags' own menu: they spin on into the dialog.
		if !m.flagsLocked() {
			m.backdrop.Header.StartProcessing(displayengine.HeaderFocusFlags)
		}
		return m, func() tea.Msg { return ShowGlobalFlagsMsg{} }

	case ShowGlobalFlagsMsg:
		// With the flags dialog already open, or another dialog but a task's
		// output box, nothing opens, so the flags' spinner doesn't start.
		if m.flagsLocked() {
			if m.backdrop.Header.ProcessingPending() {
				m.backdrop.Header.StopProcessing()
			}
			return m, nil
		}
		return m, func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: NewFlagsToggleDialog(m.flags)} }

	case ShowWebDisplaySettingsMsg:
		if _, ok := m.dialog.(*WebDisplayDialog); ok {
			if m.backdrop.Header.ProcessingPending() {
				m.backdrop.Header.StopProcessing()
			}
			return m, func() tea.Msg { return displayengine.CloseDialogMsg{} }
		}
		d := GetWebDisplaySettings()
		current := WebDisplaySettings{
			FontFamily:     d.FontFamily,
			FontSize:       d.FontSize,
			UseDefaultFont: d.UseDefaultFont,
			RefreshRate:    d.RefreshRate,
		}
		if current.FontFamily == "" || current.FontSize == 0 {
			current = DefaultWebDisplaySettings()
		}
		return m, func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: NewWebDisplayDialog(current)} }

	case ShowPendingRestartMsg:
		return m, showPendingRestartDialog(m.ctx)

	case displayengine.TriggerHelpMsg:
		return m, m.showHelpCmd(msg.CapturedContext, msg.ScreenLevelOnly)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ready = true
		invalidateShadowCache()
		if m.backdrop != nil {
			m.backdrop.SetTerminalHeight(m.height)
		}

		// If dialogs are hidden waiting for browser reflow, restore them now.
		if m.hiddenDialog != nil || len(m.hiddenDialogStack) > 0 {
			cmds = append(cmds, func() tea.Msg { return UnhideDialogsMsg{} })
		}
		// If display is frozen waiting for reflow, thaw now that resize arrived.
		if m.suppressRender {
			cmds = append(cmds, func() tea.Msg { return ThawDisplayMsg{} })
		}

		// Size the active screen first so calculateLayout populates SubtitleHeight (needed by MinHeight).
		{
			caW, caH := m.getContentArea()
			if m.activeScreen != nil {
				m.activeScreen.SetSize(caW, caH)
			}
		}
		// Apply screen-aware log panel ceiling (may snap height down).
		m.applyPanelMax()
		// Update log panel with full dimensions (so Height() is correct for backdrop)
		m.panel.SetSize(m.width, m.height)

		// Update backdrop with adjusted height so helpline is visible above log panel
		m.backdrop.SetSize(m.width, m.backdropHeight())

		caW, caH := m.getContentArea()
		contentSizeMsg := tea.WindowSizeMsg{Width: caW, Height: caH}

		// Update dialog or active screen with content area dimensions
		if m.dialog != nil {
			if sizable, ok := m.dialog.(interface{ SetSize(int, int) }); ok {
				dW, dH := m.getDialogArea(m.dialog)
				sizable.SetSize(dW, dH)
			}
			var dialogCmd tea.Cmd
			m.dialog, dialogCmd = m.dialog.Update(contentSizeMsg)
			if dialogCmd != nil {
				cmds = append(cmds, logger.BatchRecoverTUI(m.ctx, dialogCmd))
			}
		} else if m.activeScreen != nil {
			m.activeScreen.SetSize(caW, caH)
			updated, screenCmd := m.activeScreen.Update(contentSizeMsg)
			if screen, ok := updated.(ScreenModel); ok {
				m.activeScreen = screen
			}
			if screenCmd != nil {
				cmds = append(cmds, logger.BatchRecoverTUI(m.ctx, screenCmd))
			}
			m.backdrop.SetHelpText(m.activeScreen.HelpText())
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmds...)

	case NavigateMsg:
		// Block navigation if any screen in the stack is still loading.
		type loader interface{ IsLoading() bool }
		if l, ok := m.activeScreen.(loader); ok && l.IsLoading() {
			return m, logger.BatchRecoverTUI(m.ctx, cmds...)
		}
		for _, s := range m.screenStack {
			if l, ok := s.(loader); ok && l.IsLoading() {
				return m, logger.BatchRecoverTUI(m.ctx, cmds...)
			}
		}
		if msg.Screen != nil && msg.Screen.IsDestructive() {
			if !sessionlocks.Sessions.AcquireEditLock(m.clientIP, msg.Screen.Title(), "menu", m.connType, m.sessionKey) {
				info := sessionlocks.Sessions.ReadEditInfo()
				busyMsg := editLockBusyMsg(info, msg.Screen.Title())
				return m, func() tea.Msg {
					return ShowMessageDialogMsg{
						Title:   "Resource Busy",
						Message: busyMsg,
						Type:    MessageError,
					}
				}
			}
			// Lock acquired or already held — update ConnType to reflect current screen.
			sessionlocks.Sessions.UpdateEditLockConnType(msg.Screen.Title())
		}

		// Push current screen to stack and switch to new screen.
		// Clear its spinner first — it kept spinning while the cmd built the new screen.
		if m.activeScreen != nil {
			if cp, ok := m.activeScreen.(interface{ ClearProcessingState() }); ok {
				cp.ClearProcessingState()
			}
			m.screenStack = append(m.screenStack, m.activeScreen)
		}
		if len(msg.PushStack) > 0 {
			m.screenStack = append(m.screenStack, msg.PushStack...)
			// Don't call Init() on these now -- messages are routed only to
			// m.activeScreen.Update(), so firing Init() while a screen is
			// still buried in the stack would strand its result message
			// nowhere. Flag them instead; NavigateBackMsg calls Init() when
			// one actually becomes active, same as this handler does for
			// msg.Screen below.
			for _, s := range msg.PushStack {
				m.needsInit[s] = true
			}
		}
		m.activeScreen = msg.Screen
		if m.activeScreen != nil {
			CurrentPageName = m.pageName()
			// Size the screen first so calculateLayout populates SubtitleHeight (needed by MinHeight).
			caW, caH := m.getContentArea()
			m.activeScreen.SetSize(caW, caH)
			// Re-apply log panel ceiling with accurate MinHeight data; snap if needed.
			if m.applyPanelMax() {
				m.panel.SetSize(m.width, m.height)
				m.backdrop.SetSize(m.width, m.backdropHeight())
				// Re-size with updated content area after panel snap.
				caW, caH = m.getContentArea()
				m.activeScreen.SetSize(caW, caH)
			}
			m.backdrop.SetHelpText(m.activeScreen.HelpText())
			cmds = append(cmds, logger.BatchRecoverTUI(m.ctx, m.activeScreen.Init()))
			m.updateComponentFocus()

			// Sync current lock state to the new screen immediately
			if m.lockedByOthers {
				cmds = append(cmds, func() tea.Msg { return displayengine.LockStateChangedMsg{LockedByOthers: true} })
			}
		}
		updateRestartSafeMarker()
		checkPendingRestart(m.ctx)
		return m, logger.BatchRecoverTUI(m.ctx, cmds...)

	case NavigateBackMsg:
		if m.iconUnwind != nil && m.activeScreen == m.iconUnwind {
			m.iconUnwind, m.iconUnwinding = nil, true
		}
		if m.activeScreen != nil && m.activeScreen.IsDestructive() {
			// Check if the previous screen is also destructive — if so, update
			// the lock to reflect it rather than releasing.
			var prevScreen ScreenModel
			if len(m.screenStack) > 0 {
				prevScreen = m.screenStack[len(m.screenStack)-1]
			}
			if prevScreen != nil && prevScreen.IsDestructive() {
				sessionlocks.Sessions.UpdateEditLockConnType(prevScreen.Title())
			} else {
				sessionlocks.Sessions.ReleaseEditLockAs(m.sessionKey)
			}
		}

		// Pop from stack and return to previous screen
		if m.activeScreen != nil && m.activeScreen.MenuName() == "tabbed_vars" {
			CurrentEditorApp = ""
		}
		if len(m.screenStack) > 0 {
			m.activeScreen = m.screenStack[len(m.screenStack)-1]
			m.screenStack = m.screenStack[:len(m.screenStack)-1]
			if m.activeScreen != nil {
				if cp, ok := m.activeScreen.(interface{ ClearProcessingState() }); ok {
					cp.ClearProcessingState()
				}
				CurrentPageName = m.pageName()
				// Size the screen first so calculateLayout populates SubtitleHeight (needed by MinHeight).
				caW, caH := m.getContentArea()
				m.activeScreen.SetSize(caW, caH)
				// Re-apply log panel ceiling with accurate MinHeight data; snap if needed.
				if m.applyPanelMax() {
					m.panel.SetSize(m.width, m.height)
					m.backdrop.SetSize(m.width, m.backdropHeight())
					// Re-size with updated content area after panel snap.
					caW, caH = m.getContentArea()
					m.activeScreen.SetSize(caW, caH)
				}
				m.backdrop.SetHelpText(m.activeScreen.HelpText())

				// A screen pushed via NavigateMsg.PushStack (see that
				// handler above) never got Init() called on it -- do so now
				// that it's actually the active screen, so its Init() cmd's
				// eventual result message has somewhere to land.
				if m.needsInit[m.activeScreen] {
					delete(m.needsInit, m.activeScreen)
					cmds = append(cmds, logger.BatchRecoverTUI(m.ctx, m.activeScreen.Init()))
				}

				// Sync current lock state to the restored screen immediately
				if m.lockedByOthers {
					cmds = append(cmds, func() tea.Msg { return displayengine.LockStateChangedMsg{LockedByOthers: true} })
				}
			}
		} else {
			// If stack is empty, we "go back" to nothing (which triggers quit at the bottom)
			m.activeScreen = nil
			CurrentPageName = ""
		}

		// Check for application exit immediately if we just cleared the last screen and have no dialog.
		// This avoids the "No active screen" splotch and ensures ESC works for standalone tools.
		if m.ready && m.activeScreen == nil && m.dialog == nil {
			return m, m.exitOrWarn()
		}
		updateRestartSafeMarker()
		checkPendingRestart(m.ctx)
		if m.iconUnwinding {
			if m.iconOptions != nil && (m.activeScreen == m.iconOptions || slices.Contains(m.screenStack, m.iconOptions)) {
				cmds = append(cmds, func() tea.Msg { return NavigateBackMsg{} })
			} else {
				m.iconUnwinding = false
			}
		}
		if msg.Refresh && m.activeScreen != nil {
			return m, func() tea.Msg { return RefreshAppsListMsg{} }
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmds...)
	case displayengine.ShowDialogMsg:
		m.bindHeaderOrigin()
		// Push current dialog to stack if one exists
		if m.dialog != nil {
			// Never push context menus to the stack; they should always be discarded when a new dialog opens.
			if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
				m.dialogStack = append(m.dialogStack, m.dialog)
			}
		}

		// Safeguard: Prevent pushing the active screen as its own dialog
		if msg.Dialog == m.activeScreen {
			return m, nil
		}

		m.dialog = msg.Dialog
		if m.dialog != nil {
			// Give a ProgramBoxModel this session's own Send/Choice callbacks
			// (see AppModel.Send's doc comment) -- it doesn't otherwise know
			// which session owns it, since it's constructed before being
			// shown via this message.
			if pb, ok := m.dialog.(*ProgramBoxModel); ok {
				pb.UseSessionFlags(m.flags)
				pb.SetSendFunc(m.Send)
				pb.SetChoiceFunc(sessionChoiceFunc(m.program))
			}
			// Ensure MenuModels are marked as dialogs so they render with shadows
			if menu, ok := m.dialog.(*displayengine.MenuModel); ok {
				menu.SetIsDialog(true)
			}
			// Clear header focus so modal dialogs receive keyboard input immediately.
			if _, isCtxMenu := m.dialog.(*displayengine.ContextMenuModel); !isCtxMenu {
				m.backdrop.Header.SetFocus(displayengine.HeaderFocusNone)
				m.backdrop.InvalidateBackdropCache()
			}
			dW, dH := m.getDialogArea(m.dialog)
			if sizable, ok := m.dialog.(interface{ SetSize(int, int) }); ok {
				sizable.SetSize(dW, dH)
			}
			m.updateComponentFocus()
			cmds = append(cmds, logger.BatchRecoverTUI(m.ctx, m.dialog.Init()))
			// Update lock ConnType to show the active screen + dialog context.
			if m.activeScreen != nil && m.activeScreen.IsDestructive() {
				connType := m.activeScreen.Title()
				if titled, ok := m.dialog.(interface{ Title() string }); ok {
					if t := titled.Title(); t != "" {
						connType += "|" + t
					}
				}
				sessionlocks.Sessions.UpdateEditLockConnType(connType)
			}
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmds...)

	case HideDialogsMsg:
		// Stash the entire dialog stack and freeze rendering so that spinner ticks
		// and other async messages cannot paint a partial frame during reflow.
		m.hiddenDialog = m.dialog
		m.hiddenDialogStack = m.dialogStack
		m.dialog = nil
		m.dialogStack = nil
		m.suppressRender = true
		m.updateComponentFocus()
		invalidateShadowCache()
		m.backdrop.InvalidateBackdropCache()
		return m, nil

	case UnhideDialogsMsg:
		// Restore the previously hidden dialog stack and unfreeze rendering so
		// everything reappears in one clean frame at the new layout.
		if m.hiddenDialog != nil || len(m.hiddenDialogStack) > 0 {
			m.dialog = m.hiddenDialog
			m.dialogStack = m.hiddenDialogStack
			m.hiddenDialog = nil
			m.hiddenDialogStack = nil
			if m.dialog != nil {
				dW, dH := m.getDialogArea(m.dialog)
				if sizable, ok := m.dialog.(interface{ SetSize(int, int) }); ok {
					sizable.SetSize(dW, dH)
				}
			}
			m.updateComponentFocus()
			invalidateShadowCache()
			m.backdrop.InvalidateBackdropCache()
		}
		m.suppressRender = false
		return m, nil

	case ForceRepaintMsg:
		// ClearScreen forces BubbleTea's renderer to repaint every cell,
		// regardless of whether dimensions changed.
		return m, tea.ClearScreen

	case FreezeDisplayMsg:
		// Suppress rendering — View() returns a blank frame while frozen,
		// clearing the terminal until ThawDisplayMsg arrives.
		m.suppressRender = true
		return m, nil

	case ThawDisplayMsg:
		// Unfreeze and force a full repaint via ClearScreen so BubbleTea rewrites
		// every cell, clearing any stale content from the browser reflow.
		invalidateShadowCache()
		m.backdrop.InvalidateBackdropCache()
		if m.activeScreen != nil {
			if ic, ok := m.activeScreen.(interface{ InvalidateCache() }); ok {
				ic.InvalidateCache()
			}
		}
		if m.dialog != nil {
			if ic, ok := m.dialog.(interface{ InvalidateCache() }); ok {
				ic.InvalidateCache()
			}
		}
		m.suppressRender = false
		return m, tea.ClearScreen

	case ConfirmQuitMsg:
		m.bindHeaderOrigin()
		// Show an exit confirmation dialog. On Yes we quit; on No the dialog just closes.
		resultChan := make(chan bool, 1)
		dialog := newConfirmDialog("Exit "+version.ApplicationName, "Do you want to exit "+version.ApplicationName+"?", true)
		dW, dH := m.getDialogArea(dialog)
		if sizable, ok := interface{}(dialog).(interface{ SetSize(int, int) }); ok {
			sizable.SetSize(dW, dH)
		}
		if m.dialog != nil {
			if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
				m.dialogStack = append(m.dialogStack, m.dialog)
			}
		}
		m.dialog = dialog
		m.updateComponentFocus()
		m.pendingConfirm = resultChan
		// Drain the channel in a goroutine and send tea.Quit when confirmed.
		go func() {
			if result := <-resultChan; result {
				m.Send(tea.QuitMsg{})
			}
		}()
		return m, logger.RecoverTUI(m.ctx, m.dialog.Init())

	case ShowConfirmDialogMsg:
		m.bindHeaderOrigin()
		// If a dialog is already open, push it to stack and show the confirm dialog as the new top
		if m.dialog != nil {
			// Never push context menus to the stack
			if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
				m.dialogStack = append(m.dialogStack, m.dialog)
			}
		}

		// Show it as the main dialog (top of stack)
		dialog := newConfirmDialog(msg.Title, msg.Question, msg.DefaultYes)
		dW, dH := m.getDialogArea(dialog)
		if sizable, ok := interface{}(dialog).(interface{ SetSize(int, int) }); ok {
			sizable.SetSize(dW, dH)
		}
		m.dialog = dialog
		m.updateComponentFocus()
		m.pendingConfirm = msg.ResultChan
		m.pendingConfirmOnResult = msg.OnResult
		return m, logger.RecoverTUI(m.ctx, m.dialog.Init())

	case ShowMessageDialogMsg:
		m.bindHeaderOrigin()
		// If a dialog is already open, push it to stack
		if m.dialog != nil {
			// Never push context menus to the stack
			if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
				m.dialogStack = append(m.dialogStack, m.dialog)
			}
		}

		// Show message dialog as the main dialog
		dialog := newMessageDialog(msg.Title, msg.Message, msg.Type)
		dW, dH := m.getDialogArea(dialog)
		if sizable, ok := interface{}(dialog).(interface{ SetSize(int, int) }); ok {
			sizable.SetSize(dW, dH)
		}
		m.dialog = dialog
		m.updateComponentFocus()
		return m, logger.BatchRecoverTUI(m.ctx, m.dialog.Init())

	case ShowPromptDialogMsg:
		// If a dialog is already open, push it to stack
		if m.dialog != nil {
			// Never push context menus to the stack
			if _, ok := m.dialog.(*displayengine.ContextMenuModel); !ok {
				m.dialogStack = append(m.dialogStack, m.dialog)
			}
		}

		// Show prompt dialog as the main dialog
		dialog := newPromptDialog(msg.Title, msg.Question, msg.Sensitive, msg.Value)
		dW, dH := m.getDialogArea(dialog)
		if sizable, ok := interface{}(dialog).(interface{ SetSize(int, int) }); ok {
			sizable.SetSize(dW, dH)
		}
		m.dialog = dialog
		m.updateComponentFocus()
		m.pendingPrompt = msg.ResultChan
		return m, logger.RecoverTUI(m.ctx, m.dialog.Init())

	case UniversalPromptMsg:
		// Smart routing for prompts
		// If we have an active ProgramBox, forward as a sub-dialog to keep the box visible and responsive.
		if _, ok := m.dialog.(*ProgramBoxModel); ok {
			var subModel tea.Model
			if msg.Type == PromptTypeConfirm {
				confirm := newConfirmDialog(msg.Title, msg.Question, msg.DefaultYes)
				confirm.onResult = func(r bool) tea.Msg { return SubDialogResultMsg{Result: r} }
				subModel = confirm
			} else {
				prompt := newPromptDialog(msg.Title, msg.Question, msg.Sensitive, msg.Value)
				prompt.onResult = func(r string, c bool) tea.Msg {
					return SubDialogResultMsg{Result: promptResultMsg{result: r, confirmed: c}}
				}
				subModel = prompt
			}
			return m, func() tea.Msg {
				return SubDialogMsg{
					Model: subModel,
					Chan:  msg.ResultChan,
				}
			}
		}

		// Otherwise, show as a normal global dialog
		if msg.Type == PromptTypeConfirm {
			return m, func() tea.Msg {
				return ShowConfirmDialogMsg{
					Title:      msg.Title,
					Question:   msg.Question,
					DefaultYes: msg.DefaultYes,
					ResultChan: msg.ResultChan.(chan bool),
				}
			}
		}
		return m, func() tea.Msg {
			return ShowPromptDialogMsg{
				Title:      msg.Title,
				Question:   msg.Question,
				Sensitive:  msg.Sensitive,
				Value:      msg.Value,
				ResultChan: msg.ResultChan.(chan promptResultMsg),
			}
		}

	case SubDialogResultMsg:
		// Forward result to the active dialog (likely a ProgramBox)
		if m.dialog != nil {
			var cmd tea.Cmd
			m.dialog, cmd = m.dialog.Update(msg)
			return m, logger.BatchRecoverTUI(m.ctx, cmd)
		}
		return m, nil

	case FinalizeSelectionMsg:
		// Atomically clear/navigate and show dialog to avoid race conditions in batches
		if len(m.screenStack) > 0 {
			m.activeScreen = m.screenStack[len(m.screenStack)-1]
			m.screenStack = m.screenStack[:len(m.screenStack)-1]
		} else {
			m.activeScreen = nil
		}

		// Show the new dialog
		if msg.Dialog != nil && msg.Dialog != m.activeScreen {
			m.dialog = msg.Dialog
			dW, dH := m.getDialogArea(m.dialog)
			if sizable, ok := m.dialog.(interface{ SetSize(int, int) }); ok {
				sizable.SetSize(dW, dH)
			}
			m.updateComponentFocus()
			cmds = append(cmds, logger.BatchRecoverTUI(m.ctx, m.dialog.Init()))
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmds...)

	case displayengine.CloseDialogMsg:
		m.originSpin = nil
		onResult := m.pendingConfirmOnResult
		m.pendingConfirmOnResult = nil
		var confirmed bool
		if b, ok := msg.Result.(bool); ok {
			confirmed = b
		}
		newModel, cmd := m.handleCloseDialog(msg)
		if onResult != nil {
			return newModel, tea.Batch(cmd, onResult(confirmed))
		}
		return newModel, cmd

	case UpdateHeaderMsg:
		m.backdrop.Header.SyncFlags()
		// SyncFlags only refreshes the header's own flag cache -- the
		// backdrop's cached rendered frame also needs invalidating, or
		// state that only the header reads at render time (e.g.
		// update.RestartPending) won't visibly appear until something else
		// happens to invalidate it later (a resize, a real ConfigChangedMsg).
		m.backdrop.InvalidateBackdropCache()
		return m, nil

	case displayengine.ConfigChangedMsg:
		m.config = msg.Config
		msg.Config.Appearance.ApplyToConsole()
		_, _ = theme.Load(m.config.Appearance.Local.Theme, "")
		RegisterConnTypeTints(m.ctx, m.connType, m.config.Appearance.ForConnType(m.connType).AnsiColors)
		RegisterConnTypeTheme(m.ctx, m.connType, m.config)
		m.invalidateAllCaches()
		m.backdrop.Header.SyncFlags()
		updated, _ := m.panel.Update(msg)
		m.panel = updated.(displayengine.PanelModel)

		// Manually trigger sizing to avoid the complexities of tea.WindowSizeMsg re-triggering
		m.backdrop.SetSize(m.width, m.backdropHeight())
		caW, caH := m.getContentArea()
		// Screens under the top one restyle too, e.g. an editor left open
		// while Options was opened from the status bar icon.
		for i, s := range m.screenStack {
			updated, cmd := s.Update(msg)
			if sm, ok := updated.(ScreenModel); ok {
				m.screenStack[i] = sm
			}
			cmds = append(cmds, cmd)
		}
		if m.activeScreen != nil {
			m.activeScreen.SetSize(caW, caH)
			// Forward so screens like DisplayOptionsScreen can reload preview-namespace styles
			// that were cleared by displayengine.InitStyles → displayengine.ClearSemanticCache above.
			_, cmd := m.activeScreen.Update(msg)
			cmds = append(cmds, cmd)
		}
		return m, logger.BatchRecoverTUI(m.ctx, cmds...)

	case QuitMsg:
		return m, tea.Quit

	case displayengine.ConsoleLockMsg:
		// remote.lock never locks the local console bar (it just indicates session presence)
		if msg.ID == "remote.lock" {
			return m, nil
		}

		// edit.lock state sync
		if msg.ID == "edit.lock" {
			// Only lock menu items when a genuinely external session holds the lock.
			lockedByOthers := msg.Locked && !sessionlocks.Sessions.HoldEditLockAs(m.sessionKey)
			if lockedByOthers != m.lockedByOthers {
				m.lockedByOthers = lockedByOthers
				cmds = append(cmds, func() tea.Msg { return displayengine.LockStateChangedMsg{LockedByOthers: lockedByOthers} })
			}
			return m, logger.BatchRecoverTUI(m.ctx, cmds...)
		}

		return m, nil
	}

	backdropMsg := msg
	if m.dialog != nil {
		if _, ok := msg.(tea.KeyPressMsg); ok {
			backdropMsg = nil
		}
	}

	if backdropMsg != nil {
		var backdropCmd tea.Cmd
		backdropModel, backdropCmd := m.backdrop.Update(backdropMsg)
		m.backdrop = backdropModel.(*displayengine.BackdropModel)
		if backdropCmd != nil {
			cmds = append(cmds, backdropCmd)
		}
	}

	// Update dialog if present
	if m.dialog != nil {
		var dialogCmd tea.Cmd
		m.dialog, dialogCmd = m.dialog.Update(msg)
		if dialogCmd != nil {
			cmds = append(cmds, logger.BatchRecoverTUI(m.ctx, dialogCmd))
		}
		// If dialog supports help text, update backdrop
		if h, ok := m.dialog.(interface{ HelpText() string }); ok {
			m.backdrop.SetHelpText(h.HelpText())
		}
	} else if m.activeScreen != nil {
		var screenCmd tea.Cmd
		updated, screenCmd := m.activeScreen.Update(msg)
		if screen, ok := updated.(ScreenModel); ok {
			m.activeScreen = screen
		}
		if screenCmd != nil {
			cmds = append(cmds, logger.BatchRecoverTUI(m.ctx, screenCmd))
		}
		// Update helpline from screen
		m.backdrop.SetHelpText(m.activeScreen.HelpText())
	}

	// Check for application exit when both activeScreen and dialog are nil
	// This happens when NavigateBack is used on the "root" screen.
	// We wait until the end of Update to handle batches (e.g. ShowDialog + NavigateBack)
	if m.ready && m.activeScreen == nil && m.dialog == nil {
		allCmds := make([]tea.Cmd, 0, len(cmds)+1)
		allCmds = append(allCmds, m.exitOrWarn())
		allCmds = append(allCmds, cmds...)
		return m, logger.BatchRecoverTUI(m.ctx, allCmds...)
	}

	m.updateExitLocked()
	return m, logger.BatchRecoverTUI(m.ctx, cmds...)
}

// handleCloseDialog is CloseDialogMsg's handler, extracted from Update so its
// result can be wrapped with ShowConfirmDialogMsg.OnResult's follow-up Cmd
// (see the CloseDialogMsg case in Update) without touching every internal
// return point below.
func (m *AppModel) handleCloseDialog(msg displayengine.CloseDialogMsg) (tea.Model, tea.Cmd) {
	// If we're waiting for a confirmation, send the result
	if m.pendingConfirm != nil {
		if b, ok := msg.Result.(bool); ok {
			m.pendingConfirm <- b
		} else {
			m.pendingConfirm <- false
		}
		m.pendingConfirm = nil
	}

	// If we're waiting for a prompt, send the result
	if m.pendingPrompt != nil {
		if r, ok := msg.Result.(promptResultMsg); ok {
			m.pendingPrompt <- r
		} else {
			m.pendingPrompt <- promptResultMsg{confirmed: false}
		}
		m.pendingPrompt = nil
	}

	// If the dialog handles its own sub-dialogs (e.g. ProgramBox), forward it
	// and return instead of clearing the main dialog.
	if pb, ok := m.dialog.(*ProgramBoxModel); ok && pb.subDialog != nil {
		var cmd tea.Cmd
		m.dialog, cmd = m.dialog.Update(msg)
		return m, logger.BatchRecoverTUI(m.ctx, cmd)
	}

	// Revert lock ConnType to the parent dialog+screen context (or just screen if no parent dialog).
	if m.activeScreen != nil && m.activeScreen.IsDestructive() {
		connType := m.activeScreen.Title()
		if len(m.dialogStack) > 0 {
			parent := m.dialogStack[len(m.dialogStack)-1]
			if titled, ok := parent.(interface{ Title() string }); ok {
				if t := titled.Title(); t != "" {
					connType += "|" + t
				}
			}
		}
		sessionlocks.Sessions.UpdateEditLockConnType(connType)
	}

	// Capture whether the closing dialog was a context menu before clearing
	_, closingContextMenu := m.dialog.(*displayengine.ContextMenuModel)

	// Clear current dialog and try to pop from stack
	m.dialog = nil
	if len(m.dialogStack) > 0 {
		if shouldForwardResult(msg.Result) && !msg.ForwardToParent {
			// Result targets the active screen (e.g. ApplyVarValueMsg from a context
			// submenu): drain the entire stack so all menus close, then forward.
			m.dialogStack = nil
			m.stopScreenSpinner()
			m.updateComponentFocus()
			if m.activeScreen != nil {
				fwd := msg.Result
				return m, func() tea.Msg { return fwd }
			}
			return m, nil
		}

		m.restoreParentDialog()

		// ForwardToParent: deliver Result to the restored parent dialog.
		if msg.ForwardToParent && shouldForwardResult(msg.Result) {
			fwd := msg.Result
			return m, (func() tea.Msg { return fwd })
		}
		return m, nil
	}

	// Fallback: if stack is empty and no screen, we quit.
	if m.activeScreen == nil {
		// If the dialog signaled success (e.g. "OK" button pressed), skip confirmation and quit immediately.
		// Do NOT set m.dialog = nil yet, so the caller can still inspect the final state (errors, etc).
		if result, ok := msg.Result.(bool); ok && result {
			return m, tea.Quit
		}
		return m, m.exitOrWarn()
	}

	// When returning to screen: restore focus to the active screen.
	// Clear header focus so version numbers don't stay selected after a dialog closes.
	// Exception: context menu opened from a header widget — preserve focus so ESC
	// closes the menu first; a second ESC then unfocuses the widget.
	// Blur any title bar that may have been focused before the dialog opened.
	// The dialog has resolved, so the screen's spinner stops -- a context
	// menu too (a dropdown opened by a list action spins it while open).
	m.stopScreenSpinner()
	if !closingContextMenu {
		m.setHeaderFocus(displayengine.HeaderFocusNone)
		if m.activeScreen != nil {
			if tb, ok := m.activeScreen.(displayengine.TitleBarFocusable); ok {
				tb.BlurTitleBar()
			}
		}
		m.updateComponentFocus()
	}
	// Forward any followup message or command piggybacked on Result (e.g. from context menus).
	// Skip the known confirm (bool) and prompt (promptResultMsg) types already handled above.
	if msg.Result != nil && m.activeScreen != nil {
		fwd := msg.Result
		if cmd, ok := fwd.(tea.Cmd); ok {
			return m, cmd
		}
		if _, isBool := fwd.(bool); !isBool {
			if _, isPrompt := fwd.(promptResultMsg); !isPrompt {
				return m, func() tea.Msg { return fwd }
			}
		}
	}
	return m, nil
}

// restoreParentDialog pops the dialog under the one that closed and gives it
// back the focus.
func (m *AppModel) restoreParentDialog() {
	m.dialog = m.dialogStack[len(m.dialogStack)-1]
	m.dialogStack = m.dialogStack[:len(m.dialogStack)-1]

	// Re-focus and re-size the popped dialog
	if m.dialog != nil {
		dW, dH := m.getDialogArea(m.dialog)
		if sizable, ok := m.dialog.(interface{ SetSize(int, int) }); ok {
			sizable.SetSize(dW, dH)
		}
		if focusable, ok := m.dialog.(interface{ SetFocused(bool) }); ok {
			focusable.SetFocused(true)
		}
		// Blur the title bar of the restored dialog so widgets don't stay focused.
		if tb, ok := m.dialog.(displayengine.TitleBarFocusable); ok {
			tb.BlurTitleBar()
		}
		// The dialog on top has resolved, so stop the spinner of the
		// button whose action opened it (e.g. Exit, answered No), as
		// handleCloseDialog does on returning to the screen. It spins
		// while that dialog is open.
		if cp, ok := m.dialog.(interface{ ClearProcessingState() }); ok {
			cp.ClearProcessingState()
		}
	}
	m.stopClosedHeaderSpin()
}

// setPanelFocus updates panelFocused and tells the active screen to
// unfocus/refocus its border accordingly (if it supports the interface).
func (m *AppModel) setPanelFocus(focused bool) {
	m.panelFocused = focused
	m.panelTitleFocused = false
	m.panel.Focused = focused
	m.panel.BlurTitleBar()
	if focused {
		// Must invalidate here too (setHeaderFocus's own SetFocus calls always do) --
		// otherwise the header's rendered cache keeps showing whatever was focused
		// before, even though the focus state itself moved to the panel.
		m.backdrop.Header.SetFocus(displayengine.HeaderFocusNone)
		m.backdrop.InvalidateBackdropCache()
	} else {
		m.panel.Input.Blur()
		m.panel.InputFocused = false
	}
	m.updateComponentFocus()
}

func (m *AppModel) setPanelTitleFocus(focused bool) {
	m.panelTitleFocused = focused
	if focused {
		m.panel.FocusTitleBar()
		m.panel.SetWidget(displayengine.PanelWidgetUp) // default to [▲]
		m.panelFocused = false
		m.panel.Focused = false
		m.panel.Input.Blur()
		m.panel.InputFocused = false
		m.backdrop.Header.SetFocus(displayengine.HeaderFocusNone)
	} else {
		m.panel.BlurTitleBar()
	}
	m.updateComponentFocus()
}

// headerEntryFocus returns the first stop when tabbing into the header from
// the screen or panel (see FirstHeaderFocus).
func (m *AppModel) headerEntryFocus() displayengine.HeaderFocus {
	return displayengine.FirstHeaderFocus()
}

func (m *AppModel) setHeaderFocus(focus displayengine.HeaderFocus) {
	m.backdrop.Header.SetFocus(focus)
	m.backdrop.InvalidateBackdropCache()
	if focus != displayengine.HeaderFocusNone {
		m.panelFocused = false
		m.panel.Focused = false
		m.panelTitleFocused = false
		m.panel.BlurTitleBar()
		m.panel.Input.Blur()
		m.panel.InputFocused = false
	}
	m.updateComponentFocus()
}

func (m *AppModel) updateComponentFocus() {
	dialogOpen := m.dialog != nil
	headerFocused := m.backdrop.Header.GetFocus() != displayengine.HeaderFocusNone

	_, dialogIsProgramBox := m.dialog.(*ProgramBoxModel)
	panelBlockedByDialog := dialogOpen && !dialogIsProgramBox

	// Log panel only keeps its "internal" focus state if no modal dialog is blocking it.
	// Program boxes are non-modal — the panel can be focused alongside them.
	m.panel.Focused = m.panelFocused && !panelBlockedByDialog
	if m.panelTitleFocused && !panelBlockedByDialog {
		if !m.panel.TitleBarFocused() {
			m.panel.FocusTitleBar()
		}
	} else if !m.panelTitleFocused || panelBlockedByDialog {
		if m.panel.TitleBarFocused() {
			m.panel.BlurTitleBar()
		}
	}

	// Screen is focused only if no dialog is open AND neither panel nor header have focus.
	// Exception: context menus are lightweight overlays — keep the screen focused so the
	// selected item stays highlighted while the context menu is visible.
	_, dialogIsContextMenu := m.dialog.(*displayengine.ContextMenuModel)
	_, dialogIsMessage := m.dialog.(*messageDialogModel)
	if m.activeScreen != nil {
		if focusable, ok := m.activeScreen.(interface{ SetFocused(bool) }); ok {
			focusable.SetFocused((!dialogOpen || dialogIsContextMenu) && !m.panelFocused && !m.panelTitleFocused && !headerFocused)
		}
		// Plain message dialogs shouldn't make the screen's own title claim focus
		// (that's genuinely on the dialog now), but the underlying list's own
		// selection highlighting should still read clearly underneath it.
		if lister, ok := m.activeScreen.(interface{ SetListFocusOverride(bool) }); ok {
			lister.SetListFocusOverride(dialogIsMessage && !m.panelFocused && !m.panelTitleFocused && !headerFocused)
		}
	}

	// Dialog focus: modal dialogs are always focused; program boxes yield to the panel.
	if m.dialog != nil {
		if focusable, ok := m.dialog.(interface{ SetFocused(bool) }); ok {
			_, isProgramBox := m.dialog.(*ProgramBoxModel)
			if isProgramBox {
				focusable.SetFocused(!m.panelFocused && !m.panelTitleFocused)
			} else {
				focusable.SetFocused(true)
			}
		}
	}
}

// invalidateAllCaches clears every render cache in the TUI so a full redraw
// occurs on the next frame. Call this before displayengine.InitStyles on any config change.
func (m *AppModel) invalidateAllCaches() {
	displayengine.InitStyles(m.config)
	invalidateShadowCache()
	m.backdrop.InvalidateBackdropCache()
}

// applyPanelMax computes the maximum log panel height for the current active screen,
// updates the log panel's ceiling, and snaps the log panel down if it now exceeds the new max.
// Returns true if the log panel height changed (caller should resize the active screen/dialog).
func (m *AppModel) applyPanelMax() bool {
	layout := displayengine.GetLayout()
	hasShadow := displayengine.ActiveAppearance().Shadow
	headerH := 1
	if m.backdrop != nil {
		headerH = m.backdrop.Header.Height()
	}
	shadowH := 0
	if hasShadow {
		shadowH = layout.ShadowHeight
	}

	// Ask the active screen for its minimum height requirement (optional interface).
	minContentH := displayengine.MinDialogHeight
	if m.activeScreen != nil {
		if mh, ok := m.activeScreen.(interface{ MinHeight() int }); ok {
			if h := mh.MinHeight(); h > minContentH {
				minContentH = h
			}
		}
	}

	maxLogH := m.height - layout.ChromeHeight(headerH) - layout.BottomChrome(layout.HelplineHeight) - shadowH - minContentH
	if maxLogH < 2 {
		maxLogH = 2
	}

	m.panel.SetMaxHeight(maxLogH)

	// Snap down if the current height exceeds the new ceiling.
	if m.panel.Expanded && m.panel.PanelHeight > maxLogH {
		m.panel.PanelHeight = maxLogH
		m.panel.SetSize(m.width, m.height)
		return true
	}
	return false
}

// backdropHeight returns the height available for the backdrop (terminal minus log panel).
func (m AppModel) backdropHeight() int {
	return m.height - m.panel.Height()
}

// updateExitLocked pushes the current panel command-in-progress state to the active screen's menu.
func (m *AppModel) updateExitLocked() {
	m.updateExitLockedState(m.panel.CommandInProgress())
}

// updateExitLockedState pushes an explicit locked state to the active screen's menu.
// Use this when you have the authoritative state from the message rather than re-querying
// the panel (which may have already been updated by a subsequent unlock).
func (m *AppModel) updateExitLockedState(locked bool) {
	if screen, ok := m.activeScreen.(interface{ SetCommandLocked(bool) }); ok {
		screen.SetCommandLocked(locked)
	} else if screen, ok := m.activeScreen.(interface{ SetExitLocked(bool) }); ok {
		screen.SetExitLocked(locked)
	}
	if screen, ok := m.activeScreen.(interface{ SetExitAction(func() tea.Cmd) }); ok {
		screen.SetExitAction(m.exitOrWarn)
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
	if m.backdrop != nil && m.backdrop.Header.ProcessingPending() {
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
	if m.backdrop == nil || !m.backdrop.Header.ProcessingBound() || m.dialogDepth() > m.headerOriginDepth {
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

// exitOrWarn returns ConfirmExitAction normally, but blocks exit with a warning
// when a destructive console command is in progress to prevent data corruption.
func (m *AppModel) exitOrWarn() tea.Cmd {
	if m.panel.CommandInProgress() {
		return func() tea.Msg {
			return ShowMessageDialogMsg{
				Title:   "Cannot Exit",
				Message: "A command is currently running.\nPlease wait for it to finish before exiting.",
				Type:    MessageInfo,
			}
		}
	}
	return ConfirmExitAction()
}

// refreshPanelLayout updates the backdrop and active screen/dialog after the panel height changes.
// Call this after any ResizeBy() + applyPanelMax() sequence.
func (m *AppModel) refreshPanelLayout() {
	m.panel.SetSize(m.width, m.height)
	m.backdrop.SetSize(m.width, m.backdropHeight())
	caW, caH := m.getContentArea()
	if m.dialog != nil {
		if sizable, ok := m.dialog.(interface{ SetSize(int, int) }); ok {
			dW, dH := m.getDialogArea(m.dialog)
			sizable.SetSize(dW, dH)
		}
	} else if m.activeScreen != nil {
		m.activeScreen.SetSize(caW, caH)
	}
}

// getContentArea returns the dimensions available for screens and dialogs.
func (m AppModel) getContentArea() (int, int) {
	// Use backdropHeight() to account for log panel
	bh := m.backdropHeight()
	layout := displayengine.GetLayout()
	hasShadow := displayengine.ActiveAppearance().Shadow
	headerH := 1
	helplineH := layout.HelplineHeight
	if m.backdrop != nil {
		headerH = m.backdrop.Header.Height()
		helplineH = m.backdrop.HelplineActualHeight()
	}

	return layout.ContentArea(m.width, bh, hasShadow, false, headerH, helplineH)
}

// getDialogArea returns the dimensions available for a specific dialog.
// Help dialog uses the full terminal height, other dialogs use the backdrop's content area.
func (m AppModel) getDialogArea(d tea.Model) (int, int) {
	if _, isHelp := d.(*HelpDialogModel); isHelp {
		// Use displayengine.Layout helpers directly to get full-screen content area for help
		layout := displayengine.GetLayout()
		headerH := 1
		helplineH := layout.HelplineHeight
		if m.backdrop != nil {
			headerH = m.backdrop.ChromeHeight() - 1
			helplineH = m.backdrop.HelplineActualHeight()
		}
		return layout.ContentArea(m.width, m.height, m.config.Appearance.ForConnType(m.connType).Shadow, true, headerH, helplineH)
	}
	return m.getContentArea()
}

// handleKeyMsg processes keyboard input.
// Returns (model, cmd, handled) where handled indicates if the key was consumed.
