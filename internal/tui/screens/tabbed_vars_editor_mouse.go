package screens

import (
	"context"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/clip"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/version"
)

func (m *TabbedVarsEditorModel) GetHitRegions(offsetX, offsetY int) []displayengine.HitRegion {
	var regions []displayengine.HitRegion

	m.dialogOffsetX = offsetX
	m.dialogOffsetY = offsetY

	layout := displayengine.GetLayout()

	if len(m.tabs) > 0 {
		x, avail := m.tabStripPlace()
		boxX := offsetX + 1 + layout.ContentSideMargin
		boxY := offsetY + 1 + m.largeTitleOverhead + m.subtitleHeight
		regions = append(regions, m.tabStrip().HitRegions(boxX+x, boxY, avail, displayengine.ZDialog+10, displayengine.GetActiveContext(), func(i int) *displayengine.HelpContext {
			title := m.tabs[i].spec.Title
			return &displayengine.HelpContext{ScreenName: m.title, ItemTitle: title, ItemText: "Tab: " + title + ". Click to switch to this category of variables."}
		})...)
	}

	// Editor hit region (active pane only -- every other visible pane, when
	// tiled, is covered by its own click-to-focus background region below
	// instead). Editor content is inside nesting (outer border + margin +
	// inner border). Skipped entirely if the active tab is a Ctrl+Left/
	// Right-selected-but-still-closed one (tiled mode only) -- nothing is
	// rendered there to click until Space opens it.
	if activeSlot, ok := m.paneSlotFor(m.activeTab); ok || !m.splitMode {
		textX, textY := m.editorOrigin(m.activeTab)
		regions = append(regions, displayengine.HitRegion{
			ID:     "tabbed_vars.editor",
			X:      textX,
			Y:      textY,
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
			lx, lw := displayengine.LabeledBottomBorderSpan("INS")
			regions = append(regions, displayengine.HitRegion{
				ID:     "tabbed_vars." + displayengine.IDInsOvr,
				X:      textX - 1 + lx, // from the box's corner
				Y:      textY + m.paneEditorHeight[activeSlot],
				Width:  lw,
				Height: 1,
				ZOrder: displayengine.ZDialog + 15,
				Label:  "INS/OVR",
				Help:   &displayengine.HelpContext{ScreenName: m.title, PageTitle: "Insert/Overwrite", PageText: "Toggle between insert and overwrite mode."},
			})
		}
	}

	// Each pane, below its text's region: a click makes its tab the active one, and a
	// double-click on its border maximizes it.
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

	_, editorTopY := m.editorOrigin(m.activeTab)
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
		varName = editor.VariableNameAt(clickedRow)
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

		items = append(items, displayengine.ContextMenuItem{
			Label: "Edit Value",
			Help:  "Open the value editor for this variable.",
			Action: func() tea.Msg {
				return displayengine.CloseDialogMsg{Result: displayengine.Do(func() tea.Cmd { return m.editValue(varName) })}
			},
		})
	}

	// Copy / Cut / Paste / Delete variables
	selectedText := editor.SelectedText()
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
				return displayengine.CloseDialogMsg{Result: clip.Copy(ct)}
			},
		})
		if isVarLine || selectedText != "" {
			cutVarName := varName
			hasSelection := selectedText != ""
			clipItems = append(clipItems, displayengine.ContextMenuItem{
				Label: cutLabel,
				Help:  cutHelp,
				Action: func() tea.Msg {
					var cut tea.Msg = deleteVarMsg{VarName: cutVarName}
					if hasSelection {
						cut = cutSelectionMsg{}
					}
					return displayengine.CloseDialogMsg{Result: tea.Batch(clip.Copy(ct), func() tea.Msg { return cut })}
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

	items = append(items, displayengine.ContextMenuItem{
		Label: "Add Variable",
		Help:  "Add a new variable to this file.",
		Action: func() tea.Msg {
			return displayengine.CloseDialogMsg{Result: displayengine.Do(m.showAddVarDialog)}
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
// Other tabs ask for a name.
func (m *TabbedVarsEditorModel) showAddVarDialog() tea.Cmd {
	if len(m.tabs) == 0 {
		return nil
	}
	tab := &m.tabs[m.activeTab]

	if tab.spec.App == "" || !tab.spec.IsGlobal {
		return func() tea.Msg {
			return tui.ShowPromptDialogMsg{
				Title:    "Add Variable",
				Question: "Enter new variable name:",
				OnResult: func(name string, confirmed bool) tea.Cmd {
					if !confirmed {
						return nil
					}
					return m.addNamed(strings.TrimSpace(name))
				},
			}
		}
	}

	appUpper := strings.ToUpper(tab.spec.App)
	editor := tab.editor

	templates := []struct{ prefix, label, tag, help string }{
		{appUpper + "__", appUpper + "__", "Generic", "Complete this with any variable name you want."},
		{appUpper + "__ENVIRONMENT_", appUpper + "__ENVIRONMENT_", "Environment", "Complete with a var for the environment: section of your override."},
		{appUpper + "__IP_", appUpper + "__IP_", "IP Address", "Complete with a port number or a name, for the address that a port is open on in the ports: section of your override."},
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

	dlg := newAddVarDialog(tab.spec.App, tab.displayName, tab.description, templates, stockItems, addAllVars)
	dlg.exists = editor.HasKeptVariable // the editor can't change while the dialog is open
	dlg.validName = editor.ValidVarName
	return func() tea.Msg {
		return displayengine.ShowDialogMsg{Dialog: dlg}
	}
}

// showSetValueDialog opens the Set Value dialog for the variable with the cursor.
func (m *TabbedVarsEditorModel) showSetValueDialog() tea.Cmd {
	return m.editValue(m.tabs[m.activeTab].editor.CurrentVariableName())
}

// editValue opens the Set Value dialog for the active tab's variable name.
func (m *TabbedVarsEditorModel) editValue(name string) tea.Cmd {
	if name == "" {
		return nil
	}
	tab := &m.tabs[m.activeTab]
	value := tab.editor.GetVariableValue(name)
	opts := append([]appenv.VarOption{{
		Display: "Original Value",
		Value:   value,
		Help:    "Restore the value from before editing.",
	}}, appenv.GetVarOptions(name, strings.ToUpper(tab.spec.App), tab.defaultVal(name), tab.appMeta)...)

	help := appenv.GetVarHelpText(name)
	if vm, ok := tab.appMeta.GetVarMeta(name, tab.spec.App); ok && help == "" {
		help = vm.HelpText
	}
	doc, docApp := "", ""
	ctx := context.Background()
	if tab.spec.App != "" && !appenv.IsAppUserDefined(ctx, tab.spec.App, tab.composeEnvPath) {
		if text, err := appenv.GetAppMarkdown(ctx, tab.spec.App); err == nil {
			doc, docApp = text, tab.displayName
		}
	}

	dlg := newSetValueDialog(name, tab.displayName, tab.description, tab.envFilePath, value, opts, help, doc, docApp, nil, nil)
	dlg.restores = !tab.editor.HasKeptVariable(name)
	return func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: dlg} }
}
