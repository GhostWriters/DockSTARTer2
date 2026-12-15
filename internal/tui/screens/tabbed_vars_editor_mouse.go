package screens

import (
	"context"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/version"
)

func (m *TabbedVarsEditorModel) GetHitRegions(offsetX, offsetY int) []displayengine.HitRegion {
	var regions []displayengine.HitRegion

	// lastOffsetX/Y is the active pane's own origin (dialog origin + its pane
	// offset when split) -- every formula below and elsewhere measuring from
	// it stays correct for whichever pane is active. dialogOffsetX/Y keeps
	// the raw origin too, for paneBoxAt/editorRelCoords.
	m.dialogOffsetX = offsetX
	m.dialogOffsetY = offsetY
	m.lastOffsetX = offsetX + m.activePaneOffsetX
	m.lastOffsetY = offsetY + m.activePaneOffsetY

	layout := displayengine.GetLayout()

	// Tabs hit regions. In Maximized mode, the tab strip lives in the single
	// pane's own top border row. When tiled, it's the middle "tab list"
	// box's own title, on that box's top border row -- clicking a tab
	// there jumps focus to that pane, same as clicking the pane itself.
	if len(m.tabs) > 0 {
		ctx := displayengine.GetActiveContext()
		availWidth := m.tabStripAvailWidth()
		fit := m.tabStripFit(availWidth)

		// Total rendered width of the visible window (arrows + tab segments),
		// for the same RenderBorderedBoxCtx centering replication as before --
		// now over just what's actually shown, matching renderTabs exactly.
		totalTitleWidth := 0
		for i := fit.first; i <= fit.last; i++ {
			totalTitleWidth += displayengine.WidthOfTitleSegment(m.tabs[i].spec.Title, true, ctx)
		}
		if fit.showLeftArrow {
			totalTitleWidth += fit.arrowWidth
		}
		if fit.showRightArrow {
			totalTitleWidth += fit.arrowWidth
		}

		actualWidth := availWidth
		if totalTitleWidth > actualWidth {
			actualWidth = totalTitleWidth
		}

		leftPad := 0
		if ctx.SubmenuTitleAlign != "left" {
			leftPad = (actualWidth - totalTitleWidth) / 2
		}

		tabY := offsetY + 1 + m.largeTitleOverhead + m.subtitleHeight // outer border + large title + subtitle
		// Tabs are in the top border of whichever box owns them -- +1 to
		// skip that box's own inner TopLeft corner, whether that's the
		// single pane (Maximized) or the middle box (tiled). Same formula
		// either way: outer border + margin + leftPad + corner.
		stripX := offsetX + 1 + layout.ContentSideMargin + leftPad + 1

		x := stripX
		if fit.showLeftArrow {
			regions = append(regions, displayengine.HitRegion{
				ID:     "tabbed_vars.tabscroll-left",
				X:      x,
				Y:      tabY,
				Width:  fit.arrowWidth,
				Height: 1,
				ZOrder: displayengine.ZDialog + 10,
				Label:  "Scroll tabs left",
				Help: &displayengine.HelpContext{
					ScreenName: m.title,
					ItemTitle:  "Scroll tabs left",
					ItemText:   "Click to scroll the tab strip left by one tab.",
				},
			})
			x += fit.arrowWidth
		}
		for i := fit.first; i <= fit.last; i++ {
			tabWidth := displayengine.WidthOfTitleSegment(m.tabs[i].spec.Title, true, ctx)
			regions = append(regions, displayengine.HitRegion{
				ID:     "tabbed_vars.tab-" + strconv.Itoa(i),
				X:      x,
				Y:      tabY,
				Width:  tabWidth,
				Height: 1,
				ZOrder: displayengine.ZDialog + 10,
				Label:  m.tabs[i].spec.Title,
				Help: &displayengine.HelpContext{
					ScreenName: m.title,
					ItemTitle:  m.tabs[i].spec.Title,
					ItemText:   "Tab: " + m.tabs[i].spec.Title + ". Click to switch to this category of variables.",
				},
			})
			x += tabWidth
		}
		if fit.showRightArrow {
			regions = append(regions, displayengine.HitRegion{
				ID:     "tabbed_vars.tabscroll-right",
				X:      x,
				Y:      tabY,
				Width:  fit.arrowWidth,
				Height: 1,
				ZOrder: displayengine.ZDialog + 10,
				Label:  "Scroll tabs right",
				Help: &displayengine.HelpContext{
					ScreenName: m.title,
					ItemTitle:  "Scroll tabs right",
					ItemText:   "Click to scroll the tab strip right by one tab.",
				},
			})
		}
	}

	// Editor hit region (active pane only -- every other visible pane, when
	// tiled, is covered by its own click-to-focus background region below
	// instead). Editor content is inside nesting (outer border + margin +
	// inner border). Skipped entirely if the active tab is a Ctrl+Left/
	// Right-selected-but-still-closed one (tiled mode only) -- nothing is
	// rendered there to click until Space opens it.
	if activeSlot, ok := m.paneSlotFor(m.activeTab); ok || !m.splitMode {
		if !ok {
			activeSlot = 0 // uniform array when !splitMode -- see SetSize
		}
		regions = append(regions, displayengine.HitRegion{
			ID:     "tabbed_vars.editor",
			X:      m.lastOffsetX + layout.NestedLeftOffset(),
			Y:      m.lastOffsetY + layout.NestedTopOffset() + m.largeTitleOverhead + m.subtitleHeight,
			Width:  m.paneContentWidth[activeSlot] - layout.BorderWidth(), // inner box content width
			Height: m.paneEditorHeight[activeSlot],
			ZOrder: displayengine.ZDialog + 5,
			Label:  "Variables Editor",
			Help: &displayengine.HelpContext{
				ScreenName: m.title,
				PageTitle:  "Variables Editor",
				PageText:   "Grouped environment variable editor. Right-click any row for specific options.",
			},
			RightClick: true, // the row's menu
		})

		// INS/OVR hit region — bottom-left of the inner editor box border.
		// Only when Maximized -- when tiled, INS/OVR moved to the middle
		// "tab list" box's own bottom border (see the m.splitMode block
		// below), since it's now global rather than repeated per pane.
		// Inner editor box bottom border = NestedTopOffset + largeTitleOverhead + subtitleHeight + editorHeight
		// (NestedTopOffset already accounts for outer border + inner top border/tab row)
		if !m.splitMode {
			insOvrY := m.lastOffsetY + layout.NestedTopOffset() + m.largeTitleOverhead + m.subtitleHeight + m.paneEditorHeight[activeSlot]
			lx, lw := displayengine.LabeledBottomBorderSpan("INS")
			regions = append(regions, displayengine.HitRegion{
				ID:     "tabbed_vars." + displayengine.IDInsOvr,
				X:      m.lastOffsetX + layout.NestedLeftOffset() - 1 + lx, // from the inner box's corner
				Y:      insOvrY,
				Width:  lw,
				Height: 1,
				ZOrder: displayengine.ZDialog + 15,
				Label:  "INS/OVR",
				Help:   &displayengine.HelpContext{ScreenName: m.title, PageTitle: "Insert/Overwrite", PageText: "Toggle between insert and overwrite mode."},
			})
		}
	}

	// Click-to-focus background for every visible pane, when tiled -- a
	// click anywhere in one switches which tab is active (see Update's
	// "tabbed_vars.pane-" case). Registered for the active pane too, not
	// just the unfocused ones: its content is already claimed by the
	// higher-Z "tabbed_vars.editor" region above, but nothing else covers
	// its own border, which is where this region's double-click-to-maximize
	// handling lives -- omitting it here would leave the active pane as the
	// one pane whose border can never be double-clicked. X/Y match every
	// other pane-box formula in this file (boxX/boxTop below, paneBoxAt in
	// tabbed_vars_editor.go): outer border + margin for X, m.paneBoxTop for
	// Y, before the pane's own box begins.
	if m.splitMode {
		paneLeft := m.paneBoxLeft(offsetX)
		paneTop := m.paneBoxTop(offsetY)
		for slot, i := range m.openTabIndices() {
			offX, offY := m.paneOffsetFor(i)
			paneHeight := m.paneEditorHeight[slot] + layout.BorderHeight()
			regions = append(regions, displayengine.HitRegion{
				ID:     "tabbed_vars.pane-" + strconv.Itoa(i),
				X:      paneLeft + offX,
				Y:      paneTop + offY,
				Width:  m.paneContentWidth[slot],
				Height: paneHeight,
				ZOrder: displayengine.ZDialog - 1,
				Label:  m.tabs[i].spec.Title,
				Help: &displayengine.HelpContext{
					ScreenName: m.title,
					ItemTitle:  m.tabs[i].spec.Title,
					ItemText:   "Click to switch editing focus to this file.",
				},
			})
		}
	}

	// Gutter hit regions -- the 1-col/1-row blank strips between adjacent
	// panes, each draggable to resize the boundary between them. boxTop
	// matches paneBoxAt's own formula (tabbed_vars_editor.go) for where a
	// pane's outer box begins.
	if m.splitMode {
		paneLeft := m.paneBoxLeft(offsetX)
		boxTop := m.paneBoxTop(offsetY)
		openIdx := m.openTabIndices()
		gutterHelp := &displayengine.HelpContext{
			ScreenName: m.title,
			PageTitle:  "Resize Split",
			PageText:   "Drag to resize, or press alt+s then Tab to pick a boundary and use arrow keys. Space resets all panes to equal size.",
		}
		for g := 0; g < len(openIdx)-1; g++ {
			// The boundary sits flush against pane g+1's own offset --
			// exactly the 1-col/1-row visual gutter, no padding into the
			// neighboring panes, since their own border is its own click
			// target and must not be stolen by the resize handle.
			nextOffX, nextOffY := m.paneOffsetFor(openIdx[g+1])
			if m.layoutMode == envLayoutSideBySide {
				boxHeight := m.paneEditorHeight[0] + layout.BorderHeight()
				regions = append(regions, displayengine.HitRegion{
					ID:     "tabbed_vars.gutter-" + strconv.Itoa(g),
					X:      paneLeft + nextOffX - splitGutter,
					Y:      boxTop,
					Width:  splitGutter,
					Height: boxHeight,
					ZOrder: displayengine.ZDialog + 6,
					Label:  "Resize split",
					Help:   gutterHelp,
				})
			} else {
				regions = append(regions, displayengine.HitRegion{
					ID:     "tabbed_vars.gutter-" + strconv.Itoa(g),
					X:      paneLeft,
					Y:      boxTop + nextOffY - splitGutter,
					Width:  m.fullContentWidth,
					Height: splitGutter,
					ZOrder: displayengine.ZDialog + 6,
					Label:  "Resize split",
					Help:   gutterHelp,
				})
			}
		}
	}

	// Layout-control widgets. Maximized mode's single pane carries them on
	// its own border; when tiled they live on the middle "tab list" box
	// instead (see paneLayoutWidgets), and each pane instead gets its own
	// Close (see closeWidget), when there's more than one open pane.
	widgets := m.paneLayoutWidgets()
	if m.splitMode {
		boxX := m.paneBoxLeft(offsetX)
		boxY := m.paneBoxTop(offsetY) - m.tiledTabStripHeight
		middleContentWidth := m.fullContentWidth - layout.BorderWidth()
		regions = append(regions, displayengine.TitleBarHitRegionsFor(
			"tabbed_vars.middle", boxX, boxY, middleContentWidth, false,
			widgets, displayengine.ZDialog,
		)...)

		if m.openCount() > 1 {
			closeWidgets := []displayengine.WidgetDef{closeWidget()}
			paneLeft := m.paneBoxLeft(offsetX)
			paneTop := m.paneBoxTop(offsetY)
			for slot, i := range m.openTabIndices() {
				offX, offY := m.paneOffsetFor(i)
				regions = append(regions, displayengine.TitleBarHitRegionsFor(
					"tabbed_vars.pane"+strconv.Itoa(i), paneLeft+offX, paneTop+offY, m.paneContentWidth[slot], false,
					closeWidgets, displayengine.ZDialog,
				)...)
			}
		}

		// INS/OVR hit region -- bottom-left of the middle "tab list" box's
		// own bottom border, now that it's global rather than repeated per
		// pane (see ViewString/renderPane). bodyHeight mirrors ViewString's
		// own joined-panes height computation: one shared row of full pane
		// boxes (side by side) or the last pane's cumulative offset + its
		// own box height (stacked).
		bodyHeight := m.paneEditorHeight[0] + layout.BorderHeight()
		if m.layoutMode == envLayoutStacked {
			last := len(m.paneEditorHeight) - 1
			bodyHeight = m.paneOffsetYs[last] + m.paneEditorHeight[last] + layout.BorderHeight()
		}
		insOvrY := boxY + bodyHeight + layout.BorderHeight() - 1
		lx, lw := displayengine.LabeledBottomBorderSpan("INS")
		regions = append(regions, displayengine.HitRegion{
			ID:     "tabbed_vars." + displayengine.IDInsOvr,
			X:      boxX - 1 + lx, // from the middle box's corner, left of the panes
			Y:      insOvrY,
			Width:  lw,
			Height: 1,
			ZOrder: displayengine.ZDialog + 15,
			Label:  "INS/OVR",
			Help:   &displayengine.HelpContext{ScreenName: m.title, PageTitle: "Insert/Overwrite", PageText: "Toggle between insert and overwrite mode."},
		})
	} else if len(widgets) > 0 {
		idx := m.activeTab
		slot, _ := m.paneSlotFor(idx) // uniform array when !splitMode -- see SetSize
		paneOffX, paneOffY := m.paneOffsetFor(idx)
		boxX := offsetX + paneOffX + 1 + layout.ContentSideMargin
		boxY := m.paneBoxTop(offsetY) + paneOffY
		regions = append(regions, displayengine.TitleBarHitRegionsFor(
			"tabbed_vars.pane"+strconv.Itoa(idx), boxX, boxY, m.paneContentWidth[slot], false,
			widgets, displayengine.ZDialog,
		)...)
	}

	// Button regions (full dialog width, shared below both panes)
	btnY := m.height - m.buttonHeight - 1
	regions = append(regions, displayengine.GetButtonHitRegions(
		displayengine.HelpContext{
			ScreenName: m.title,
			PageTitle:  "Variables Editor",
			PageText:   "Grouped environment variable editor. Right-click any row for specific options.",
		},
		"tabbed_vars", offsetX+1+layout.ContentSideMargin, offsetY+btnY, m.fullContentWidth, displayengine.ZDialog+20,
		m.getButtonSpecs()...,
	)...)

	// Title widget regions — widgets are on the title row (row 1) for large titlebars,
	// or on the top border (row 0) for small titlebars.
	regions = append(regions, displayengine.TitleBarHitRegionsFor("tabbed_vars", offsetX, offsetY, m.width, m.largeTitleOverhead > 0, m.ActiveWidgets(), displayengine.ZDialog)...)

	return regions
}

// showContextMenuForClick builds and shows a right-click context menu at screen
// position (x, y).  Returns nil only when the click is outside any editor line.
// Variable-specific options are omitted when the clicked line is not a variable.
func (m *TabbedVarsEditorModel) showContextMenuForClick(x, y int) tea.Cmd {
	if len(m.tabs) == 0 {
		return nil
	}
	tab := &m.tabs[m.activeTab]
	editor := tab.editor

	layout := displayengine.GetLayout()
	// Compute which editor row was clicked.
	// Editor content starts at: lastOffsetY + layout.NestedTopOffset() + largeTitleOverhead + m.subtitleHeight
	editorTopY := m.lastOffsetY + layout.NestedTopOffset() + m.largeTitleOverhead + m.subtitleHeight
	clickedVisualRow := (y - editorTopY) + editor.YOffset()

	// Convert visual (screen) row to logical line index to handle wrapped lines correctly.
	clickedRow := editor.VisualRowToLogical(clickedVisualRow)
	if clickedRow < 0 {
		return nil
	}

	meta, ok := editor.LineMetaAt(clickedRow)
	if !ok {
		return nil // click is outside all editor lines
	}

	// Determine whether we are on a well-formed variable row.
	isVarLine := meta.IsVariable
	var varName, currentVal string
	var opts []appenv.VarOption
	if isVarLine {
		varName = meta.Text
		if idx := strings.Index(varName, "="); idx > 0 {
			varName = strings.TrimSpace(varName[:idx])
		}
		if varName == "" {
			isVarLine = false
		} else {
			currentVal = editor.GetVariableValue(varName)
			opts = appenv.GetVarOptions(varName, strings.ToUpper(tab.spec.App), tab.defaultVal(varName), tab.appMeta)
		}
	}

	var items []displayengine.ContextMenuItem

	if isVarLine {
		items = append(items, displayengine.ContextMenuItem{IsHeader: true, Label: varName})
		items = append(items, displayengine.ContextMenuItem{IsSeparator: true})
	}

	if isVarLine {
		// Set Value ▶ (most-used — first)
		var subItems []displayengine.ContextMenuItem
		origVn, origV := varName, currentVal
		subItems = append(subItems, displayengine.ContextMenuItem{
			Label:    "Original Value",
			SubLabel: origV,
			Help:     "Keep the current value as-is.",
			Action: func() tea.Msg {
				return displayengine.CloseDialogMsg{Result: ApplyVarValueMsg{VarName: origVn, Value: origV}}
			},
		})
		for _, opt := range opts {
			opt := opt
			vn := varName
			subItems = append(subItems, displayengine.ContextMenuItem{
				Label:    opt.Display,
				SubLabel: opt.Value,
				Help:     opt.Help,
				Action: func() tea.Msg {
					return displayengine.CloseDialogMsg{Result: ApplyVarValueMsg{VarName: vn, Value: opt.Value}}
				},
			})
		}
		items = append(items, displayengine.ContextMenuItem{
			Label:    "Set Value",
			Help:     "Choose or reset this variable's value.",
			SubItems: subItems,
		})

		// Edit Value
		evVarName := varName
		evOrigVal := currentVal
		evOpts := make([]appenv.VarOption, len(opts)+1)
		evOpts[0] = appenv.VarOption{Display: "Original Value", Value: evOrigVal, Help: "Restore the value from before editing."}
		copy(evOpts[1:], opts)
		evTab := tab

		varHelp := ""
		if desc := appenv.GetVarHelpText(evVarName); desc != "" {
			varHelp = desc
		} else if vm, ok := evTab.appMeta.GetVarMeta(evVarName, evTab.spec.App); ok && vm.HelpText != "" {
			varHelp = vm.HelpText
		}

		items = append(items, displayengine.ContextMenuItem{
			Label: "Edit Value",
			Help:  "Open the value editor for this variable.",
			Action: func() tea.Msg {
				docMarkdown, docAppName := "", ""
				if evTab.spec.App != "" {
					ctx := context.Background()
					if !appenv.IsAppUserDefined(ctx, evTab.spec.App, evTab.composeEnvPath) {
						doc, err := appenv.GetAppMarkdown(ctx, evTab.spec.App)
						if err == nil {
							docMarkdown = doc
							docAppName = evTab.niceName
						}
					}
				}
				dlg := newSetValueDialog(evVarName, evTab.niceName, evTab.description, evTab.envFilePath, evOrigVal, evOpts, varHelp, docMarkdown, docAppName, nil, nil)
				dlg.exitAction = m.confirmExitAction
				dlg.restores = !evTab.editor.HasKeptVariable(evVarName)
				return displayengine.CloseDialogMsg{Result: displayengine.ShowDialogMsg{Dialog: dlg}}
			},
		})
	}

	// Copy / Cut / Paste / Delete variables
	selectedText := editor.GetSelectedText()
	copyText := selectedText
	if copyText == "" && isVarLine {
		copyText = currentVal
	}

	// Build Clipboard Submenu items
	var clipItems []displayengine.ContextMenuItem
	if copyText != "" {
		copyLabel := "Copy Value"
		cutLabel := "Cut Value"
		cutHelp := "Copy this variable's value to the clipboard and delete the variable."
		if selectedText != "" {
			copyLabel = "Copy Selection"
			cutLabel = "Cut Selection"
			cutHelp = "Copy selected text to clipboard and delete the selection."
		}
		ct := copyText
		clipItems = append(clipItems, displayengine.ContextMenuItem{
			Label: copyLabel,
			Help:  "Copy to clipboard.",
			Action: func() tea.Msg {
				_ = clipboard.WriteAll(ct)
				return displayengine.CloseDialogMsg{}
			},
		})
		if isVarLine || selectedText != "" {
			cutVarName := varName
			hasSelection := selectedText != ""
			clipItems = append(clipItems, displayengine.ContextMenuItem{
				Label: cutLabel,
				Help:  cutHelp,
				Action: func() tea.Msg {
					_ = clipboard.WriteAll(ct)
					if hasSelection {
						return displayengine.CloseDialogMsg{Result: cutSelectionMsg{}}
					}
					return displayengine.CloseDialogMsg{Result: deleteVarMsg{VarName: cutVarName}}
				},
			})
		}
	}

	if isVarLine {
		vn2 := varName
		clipItems = append(clipItems, displayengine.ContextMenuItem{
			Label: "Paste Value",
			Help:  "Replace the entire variable value with clipboard text.",
			Action: func() tea.Msg {
				text, err := clipboard.ReadAll()
				if err != nil || text == "" {
					return displayengine.CloseDialogMsg{}
				}
				return displayengine.CloseDialogMsg{Result: ApplyVarValueMsg{VarName: vn2, Value: text}}
			},
		})
	}

	addM := m
	items = append(items, displayengine.ContextMenuItem{
		Label: "Add Variable",
		Help:  "Add a new variable to this file.",
		Action: func() tea.Msg {
			cmd := addM.showAddVarDialog()
			if cmd == nil {
				return displayengine.CloseDialogMsg{}
			}
			msg := cmd()
			if msg == nil {
				return displayengine.CloseDialogMsg{}
			}
			return displayengine.CloseDialogMsg{Result: msg}
		},
	})

	// Delete / Restore — only on a variable line, grouped with Add Variable.
	if isVarLine {
		if meta.PendingDelete {
			restVarName := varName
			items = append(items, displayengine.ContextMenuItem{
				Label: "Restore Variable",
				Help:  "Cancel the pending deletion of this variable (same as alt+d).",
				Action: func() tea.Msg {
					return displayengine.CloseDialogMsg{Result: restoreVarMsg{VarName: restVarName}}
				},
			})
		} else {
			delVarName := varName
			items = append(items, displayengine.ContextMenuItem{
				Label: "Delete Variable",
				Help:  "Remove this variable from the file (same as alt+d).",
				Action: func() tea.Msg {
					return displayengine.CloseDialogMsg{Result: deleteVarMsg{VarName: delVarName}}
				},
			})
		}
	}

	// Refresh (separator added here; AppendContextMenuTail won't double it since Refresh is last)
	items = append(items, displayengine.ContextMenuItem{IsSeparator: true})
	items = append(items, displayengine.ContextMenuItem{
		Label: "Refresh",
		Help:  "Reformat all variables based on current staged state (same as F5).",
		Action: func() tea.Msg {
			return displayengine.CloseDialogMsg{Result: envRefreshMsg{}}
		},
	})

	// Build captured help context for this specific variable.
	// Use the same width calculation as showHelpCmd so pre-wrapped text matches the dialog.
	helpW := displayengine.HelpContextWidth(m.width, m.height)
	capturedCtx := m.getVariableHelpContext(varName, tab, helpW)

	// Final tail (Clipboard submenu + Help)
	items = displayengine.AppendContextMenuTail(items, clipItems, capturedCtx)

	// The line spins while its menu, or help from it, is up.
	m.spinTab, m.spinLine = m.activeTab, clickedRow
	m.lineSpinner.Start()

	return func() tea.Msg {
		return displayengine.ShowDialogMsg{Dialog: displayengine.NewContextMenuModel(x, y, m.width, m.height, items)}
	}
}

// showAddVarDialog opens the Add Variable dialog (ctrl+a) for the active app tab.
// Falls back to the free-form PromptText for non-app tabs.
func (m *TabbedVarsEditorModel) showAddVarDialog() tea.Cmd {
	if len(m.tabs) == 0 {
		return nil
	}
	tab := &m.tabs[m.activeTab]

	// Non-app tabs: free-form name prompt.
	if tab.spec.App == "" || !tab.spec.IsGlobal {
		return func() tea.Msg {
			keyName, err := tui.PromptText("Add Variable", "Enter new variable name:", false, console.PromptValue{})
			if err == nil && keyName != "" {
				return envAddVarMsg{key: strings.TrimSpace(keyName)}
			}
			return nil
		}
	}

	appUpper := strings.ToUpper(tab.spec.App)
	editor := tab.editor

	templates := []struct{ prefix, label, tag, help string }{
		{appUpper + "__", appUpper + "__", "Generic", "Complete this with any variable name you want."},
		{appUpper + "__ENVIRONMENT_", appUpper + "__ENVIRONMENT_", "Environment", "Complete with a var for the environment: section of your override."},
		{appUpper + "__PORT_", appUpper + "__PORT_", "Port", "Complete with a port number for the ports: section of your override."},
		{appUpper + "__VOLUME_", appUpper + "__VOLUME_", "Volume", "Complete with a path for the volumes: section of your override."},
	}

	type stockDef struct {
		name string
		help string
		// alone: left out of the All row, with this note.
		alone string
	}
	allStock := []stockDef{
		{appUpper + "__CONTAINER_NAME", "Used in the container_name: section of your override.", ""},
		{appUpper + "__HOSTNAME", "Used in the hostname: section of your override.", ""},
		{appUpper + "__NETWORK_MODE", "Used in the network_mode: section of your override.", ""},
		{appUpper + "__RESTART", "Used in the restart: section of your override.", ""},
		{appUpper + "__TAG", "Used in the image: tag section of your override.", ""},
	}
	// ENABLED turns a user-defined app with a template into one DS2
	// manages, so the All row leaves it out (see newAddVarDialog).
	if appenv.IsAppBuiltIn(appUpper) {
		allStock = append(allStock, stockDef{appUpper + "__ENABLED",
			"Creating this variable causes " + version.ApplicationName + " to manage this app with no override needed.",
			"makes " + version.ApplicationName + " manage this app"})
	}

	// The variables the app's template has: checking ENABLED checks those
	// stock variables, as saving a managed app would add them anyway.
	templateVars := map[string]string{}
	if defFile, err := appenv.AppInstanceFile(context.Background(), tab.spec.App, constants.EnvFileName); err == nil && defFile != "" {
		if vars, err := appenv.ListVars(defFile); err == nil {
			templateVars = vars
		}
	}

	var stockItems []addVarItem
	addAllVars := make([]string, 0)
	// A stock variable staged for deletion is listed too; adding it brings
	// its line back with the default (see envAddVarMsg).
	for _, s := range allStock {
		if editor.HasKeptVariable(s.name) {
			continue
		}
		defVal := tab.defaultVal(s.name)
		var notes []string
		if old, deleted := editor.DeletedVariableValue(s.name); deleted {
			if old != defVal {
				notes = append(notes, "deleted, was "+old)
			} else {
				notes = append(notes, "deleted")
			}
		}
		if s.alone != "" {
			notes = append(notes, s.alone)
		}
		note := ""
		if len(notes) > 0 {
			note = "(" + strings.Join(notes, ", ") + ")"
		}
		_, inTemplate := templateVars[s.name]
		stockItems = append(stockItems, addVarItem{
			kind:       addVarKindStock,
			name:       s.name,
			label:      s.name,
			subLabel:   defVal,
			note:       note,
			help:       s.help,
			inTemplate: inTemplate,
		})
		if s.alone == "" {
			addAllVars = append(addAllVars, s.name)
		}
	}

	dlg := newAddVarDialog(tab.niceName, tab.description, templates, stockItems, addAllVars)
	dlg.exists = editor.HasKeptVariable // the editor can't change while the dialog is open
	dlg.validName = editor.ValidVarName
	dlg.exitAction = m.confirmExitAction
	return func() tea.Msg {
		return displayengine.ShowDialogMsg{Dialog: dlg}
	}
}

// showSetValueDialog opens the Set Value dialog (F2) for the current variable row.
func (m *TabbedVarsEditorModel) showSetValueDialog() tea.Cmd {
	if len(m.tabs) == 0 {
		return nil
	}
	tab := &m.tabs[m.activeTab]
	editor := tab.editor
	meta, ok := editor.CurrentLineMeta()
	if !ok || !meta.IsVariable {
		return nil
	}
	varName := meta.Text
	if idx := strings.Index(varName, "="); idx > 0 {
		varName = strings.TrimSpace(varName[:idx])
	}
	if varName == "" {
		return nil
	}
	origVal := editor.GetVariableValue(varName)
	appUpper := strings.ToUpper(tab.spec.App)
	opts := appenv.GetVarOptions(varName, appUpper, tab.defaultVal(varName), tab.appMeta)
	// Always offer "Original Value" first so the user can revert.
	opts = append([]appenv.VarOption{{
		Display: "Original Value",
		Value:   origVal,
		Help:    "Restore the value from before editing.",
	}}, opts...)
	varHelp := ""
	if desc := appenv.GetVarHelpText(varName); desc != "" {
		varHelp = desc
	} else if vm, ok := tab.appMeta.GetVarMeta(varName, tab.spec.App); ok && vm.HelpText != "" {
		varHelp = vm.HelpText
	}

	docMarkdown, docAppName := "", ""
	if tab.spec.App != "" {
		ctx := context.Background()
		if !appenv.IsAppUserDefined(ctx, tab.spec.App, tab.composeEnvPath) {
			doc, err := appenv.GetAppMarkdown(ctx, tab.spec.App)
			if err == nil {
				docMarkdown = doc
				docAppName = tab.niceName
			}
		}
	}

	dlg := newSetValueDialog(varName, tab.niceName, tab.description, tab.envFilePath, origVal, opts, varHelp, docMarkdown, docAppName, nil, nil)
	dlg.exitAction = m.confirmExitAction
	dlg.restores = !tab.editor.HasKeptVariable(varName)
	return func() tea.Msg {
		return displayengine.ShowDialogMsg{Dialog: dlg}
	}
}
