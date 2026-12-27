package classic

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// GetHitRegions implements HitRegionProvider for mouse hit testing
func (m *MenuModel) GetHitRegions(offsetX, offsetY int) []HitRegion {
	return m.withHooks(m.hitRegions(offsetX, offsetY))
}

// withHooks completes the menu's regions. Its rows and buttons get their Spin, for the
// context menu or help opened from them (see HitRegion.Spin), and rows their help. The
// cursor's row, in App Select the active column of it, is marked Focused: F1 and the menu
// key act on that, whether the buttons have the focus or not. Other regions without help
// get the page's. Sections' regions have their own.
func (m *MenuModel) withHooks(regions []HitRegion) []HitRegion {
	buttons := map[string]int{}
	for i, b := range m.buttons {
		if b.ZoneID != "" {
			buttons[m.id+"."+b.ZoneID] = i
		}
	}
	pageHelp := func() *HelpContext {
		h := m.helpContextForIdx(-1)
		h.ItemTitle = ""
		return &h
	}
	for i := range regions {
		r := &regions[i]
		if r.Help == nil && r.HelpFunc == nil {
			r.HelpFunc = pageHelp
		}
		if bi, ok := buttons[r.ID]; ok {
			zone := m.buttons[bi].ZoneID
			r.Spin = func() {
				m.btnRow.MarkProcessing(zone)
				m.InvalidateCache()
			}
			continue
		}
		id, col := r.ID, ColName
		for _, sfx := range []string{"-add", "-enable", "-expand", "-border", "-parent"} {
			if base := strings.TrimSuffix(id, sfx); base != id {
				id = base
				switch sfx {
				case "-add":
					col = ColAdd
				case "-enable":
					col = ColEnable
				}
			}
		}
		idx, ok := ParseMenuItemIndex(id, m.id)
		if !ok || idx < 0 || idx >= len(m.items) {
			continue
		}
		r.Spin = func() {
			m.processingItemIdx, m.processingColumn = idx, col
			m.titleSpinner.Start()
			m.InvalidateCache()
		}
		r.HelpFunc = func() *HelpContext {
			h := m.helpContextForIdx(idx)
			return &h
		}
		focusedCol := ColName
		if m.id == "app-select" && (m.activeColumn == ColAdd || m.activeColumn == ColEnable) {
			focusedCol = m.activeColumn
		}
		// The name is the row's own region, or in App Select its border's.
		r.Focused = m.IsActive() && idx == m.cursor && col == focusedCol && (col != ColName || r.ID == id || r.ID == id+"-border")
	}
	return regions
}

// hitRegions returns the menu's regions, before withHooks.
func (m *MenuModel) hitRegions(offsetX, offsetY int) []HitRegion {
	var regions []HitRegion

	if m.width == 0 {
		return regions
	}

	// Plain-text kind is a read-only display line with nothing to click,
	// hover, or focus -- never in Tab-cycling (Focusable() is false) and
	// never routed through the list/subtitle/section hit-region math below,
	// which assumes the standard list rendering path.
	if m.isPlainTextKind {
		return regions
	}

	// Borderless contentRenderer sections have no border/frame for the
	// generic list-panel math below to position against -- they're fully
	// responsible for their own hit regions via extraHitRegions, offset
	// directly from offsetX/offsetY (no border inset assumed).
	if m.borderless && m.ContentRenderer != nil {
		if m.ExtraHitRegions != nil {
			baseZ := ZScreen
			if m.isDialog {
				baseZ = ZDialog
			}
			regions = append(regions, m.ExtraHitRegions(offsetX, offsetY, baseZ)...)
		}
		return regions
	}

	// Single source of truth for all layout math
	layout := GetLayout()
	styles := GetStyles()

	// 1. Vertical Positioning (Y)
	// All menus start inside an outer Top Border (1 line).
	listY := layout.SingleBorder()
	if m.Layout.LargeTitleBar {
		listY += LargeTitleBarOverhead
	}

	// Account for subtitle if present (positioned above the list content)
	subtitleH := 0
	if m.shownSubtitle() != "" {
		contentWidth := m.width
		if m.subMenuMode {
			contentWidth -= layout.BorderWidth()
		} else {
			contentWidth = m.GetInnerContentWidth()
		}

		subtitleStyle := styles.Dialog.Width(contentWidth).Padding(0, layout.ContentSideMargin).Border(lipgloss.Border{})
		subStr := RenderThemeText(m.shownSubtitle(), subtitleStyle)
		subtitleH = lipgloss.Height(subtitleStyle.Render(subStr))
		listY += subtitleH
	}

	// The header drawn above a submenu's list (see SetHeader).
	switch {
	case m.header != nil && m.subMenuMode && m.headerBottom:
		regions = append(regions, m.header.GetHitRegions(offsetX, offsetY+m.footerY)...)
		regions = append(regions, m.footerLabelRegion(offsetX, offsetY, ZDialog+15)...)
	case m.header != nil && m.subMenuMode:
		regions = append(regions, m.header.GetHitRegions(offsetX+layout.SingleBorder(), offsetY+listY)...)
		listY += m.Layout.ListHeaderHeight
	}

	// Full dialogs have a NESTED inner border around the list (1 line).
	// Sub-menus only have the one outer border.
	if !m.subMenuMode {
		listY += layout.SingleBorder()
	}

	// 2. Horizontal Positioning (X)
	// Outer Border (1) + optional Margin (1) + optional Inner Border (1)
	listX := layout.SingleBorder()
	if !m.subMenuMode {
		// Full dialogs have a 1-char content margin + 1-char inner list border
		listX += layout.ContentSideMargin + layout.SingleBorder()
	}

	baseZ := ZScreen
	if m.isDialog {
		baseZ = ZDialog
	}

	if m.footerBar != nil && m.subMenuMode {
		regions = append(regions, m.footerBarHitRegions(offsetX, offsetY, baseZ+10)...)
	}

	// Submenu frame catch-all: covers the full bordered panel including title and border chars.
	// Lets clicking the border or empty space focus the section in the parent outer dialog.
	if m.subMenuMode {
		frameH := m.height
		if frameH > 0 && m.width > 0 {
			regions = append(regions, HitRegion{
				ID:     m.id + ".frame",
				X:      offsetX,
				Y:      offsetY,
				Width:  m.width,
				Height: frameH,
				ZOrder: baseZ - 1,
				Label:  m.title,
			})
		}
	}

	// Outer frame catch-all: covers the full dialog including border, title bar, and subtitle.
	// Placed at baseZ-1 so all specific item/button/widget regions take priority via higher Z.
	// This ensures clicks on non-item areas still register as a hit, allowing header/panel focus
	// to be cleared and the dialog's previously focused items to be restored.
	if !m.subMenuMode && m.title != "" {
		frameW := m.GetInnerContentWidth() + GetLayout().BorderWidth()
		frameH := m.Layout.Height
		if frameH <= 0 {
			frameH = m.height
		}
		if frameW > 0 && frameH > 0 {
			regions = append(regions, HitRegion{
				ID:     m.id + ".frame",
				X:      offsetX,
				Y:      offsetY,
				Width:  frameW,
				Height: frameH,
				ZOrder: baseZ - 1,
				Label:  m.title,
				Help: &HelpContext{
					ScreenName: m.title,
					PageTitle:  "Description",
					PageText:   m.shownSubtitle(),
				},
			})
		}
	}

	// Calculate inner dimensions for the background list region
	maxWidth := m.list.Width()
	maxHeight := m.Layout.ViewportHeight

	// 3. List panel region (covers only the list items, for scroll focus)
	// Use m.Layout.ViewportHeight, not m.list.Height(): flow mode menus never call
	// m.list.SetSize so m.list.Height() stays at the initial item count and would
	// extend the region far below the visible section into adjacent panels.
	// Skip for contentRenderer sections — they register their own hit regions via extraHitRegions.
	if m.ContentRenderer == nil {
		regions = append(regions, HitRegion{
			ID:     m.id + "." + IDListPanel,
			X:      offsetX + listX,
			Y:      offsetY + listY,
			Width:  m.list.Width(),
			Height: m.Layout.ViewportHeight,
			ZOrder: baseZ + 7, // Below items (+10) but above backdrop (+5)
			Label:  m.title,
		})
	}

	// Background region for the whole list — allows hover+scroll over the gaps
	regions = append(regions, HitRegion{
		ID:     m.id,
		X:      offsetX + listX,
		Y:      offsetY + listY,
		Width:  maxWidth,
		Height: maxHeight,
		ZOrder: baseZ,
		Label:  m.title,
		Help: &HelpContext{
			ScreenName: m.title,
			PageTitle:  "Description",
			PageText:   m.shownSubtitle(),
		},
	})

	// flowMaxWidth is the usable content width passed to renderFlowContent — used for
	// both item wrapping and GetFlowHeight so the two stay in sync.
	var flowMaxWidth int
	if m.subMenuMode {
		// Matches viewSubMenu's flowWidth: contentWidth minus 2 (renderFlowContent's
		// own lineStyle padding compensation), clamped to 1.
		flowMaxWidth = m.width - layout.BorderWidth() - 2
		if flowMaxWidth < 1 {
			flowMaxWidth = 1
		}
	} else {
		flowMaxWidth, _ = layout.InnerContentSize(m.width, m.height)
		if flowMaxWidth > 2 {
			flowMaxWidth -= 2
		}
	}

	// Item regions: vertical list mode vs horizontal flow mode.
	if !m.flowMode {
		// All vertical lists (uniform and variable) now use our custom layout engine.
		// We use the cached lastHitRegions generated during the render pass.
		for _, r := range m.lastHitRegions {
			// Robustly identify the item index using the shared helper.
			// This handles IDs with various prefixes and suffixes (e.g. -border, -expand).
			itemID := r.ID
			for _, sfx := range []string{"-add", "-enable", "-expand", "-border", "-parent"} {
				itemID = strings.TrimSuffix(itemID, sfx)
			}

			itemIndex, ok := ParseMenuItemIndex(itemID, m.id)
			if !ok {
				continue
			}

			var label string
			if itemIndex >= 0 && itemIndex < len(m.items) {
				label = GetPlainText(m.items[itemIndex].Tag)
			}

			regions = append(regions, HitRegion{
				ID:         r.ID,
				X:          offsetX + listX + r.X,
				Y:          offsetY + listY + r.Y,
				Width:      r.Width,
				Height:     r.Height,
				ZOrder:     baseZ + 10,
				Label:      label,
				RightClick: true, // the row's menu
			})
		}
	} else if m.FlowColumns >= 2 {
		// As renderColumnContent draws them, within its left margin.
		grid := m.flowGrid(m.FlowColumns)
		startRow, endRow := flowVisibleRows(grid.rows, m.MaxFlowRows, m.ViewStartY)
		x := offsetX + listX + 1
		for i, idx := range grid.items {
			col, row := i/grid.rows, i%grid.rows
			if i > 0 && row == 0 {
				x += grid.colWidths[col-1] + flowColumnGap
			}
			if row < startRow || row >= endRow {
				continue
			}
			regions = append(regions, HitRegion{
				ID:         GetMenuItemID(m.id, idx),
				RightClick: true, // the row's menu
				X:          x,
				Y:          offsetY + listY + row - startRow,
				Width:      grid.widths[i],
				Height:     1,
				ZOrder:     baseZ + 10,
				Label:      GetPlainText(m.items[idx].Tag),
			})
		}
	} else {
		// As renderFlowContent draws them, within its left margin. A cell's gutter
		// comes before its opening bracket, which takes a column of the gap, so its
		// text starts past the gutter from where the cell does.
		gutter := m.StatusGutterWidth()
		cells, rows := m.flowCells(flowMaxWidth)
		startRow, endRow := flowVisibleRows(rows, m.MaxFlowRows, m.ViewStartY)
		for _, c := range cells {
			if c.row < startRow || c.row >= endRow {
				continue
			}
			regions = append(regions, HitRegion{
				ID:         GetMenuItemID(m.id, c.idx),
				RightClick: true, // the row's menu
				X:          offsetX + listX + 1 + c.x + gutter,
				Y:          offsetY + listY + c.row - startRow,
				Width:      c.width - gutter,
				Height:     1,
				ZOrder:     baseZ + 10,
				Label:      GetPlainText(m.items[c.idx].Tag),
			})
		}
	}

	// 3b. Scrollbar hit regions (when scrollbar is active)
	if ActiveAppearance().Scrollbar && m.Scroll.Info.Needed {
		// The scrollbar is on the right border: a submenu's own box (lists and
		// flow layouts alike, padded to its full width), or a full dialog's
		// list box.
		sbX := offsetX + listX + m.list.Width()
		if m.subMenuMode {
			sbX = offsetX + max(m.lastBoxWidth, m.width) - layout.SingleBorder()
		}
		regions = append(regions, m.Scroll.HitRegions(sbX, offsetY+listY, baseZ, m.title)...)
	}

	// 4. Button regions
	specs := m.GetButtonSpecsForState()
	if len(specs) > 0 {
		var buttonY int
		if len(m.contentSections) > 0 {
			// Use pre-computed ButtonY from calculateSectionLayout.
			buttonY = m.Layout.ButtonY
		} else {
			listHeight := m.list.Height()
			if m.flowMode {
				listHeight = m.GetFlowHeight(flowMaxWidth)
				// GetFlowHeight returns the true natural row count -- cap to
				// the actually-rendered height so buttons position right
				// after the visible (possibly scrolled) content, not where
				// the full unscrolled content would end.
				if m.MaxFlowRows > 0 && listHeight > m.MaxFlowRows {
					listHeight = m.MaxFlowRows
				}
			}
			buttonY = listY + listHeight
			if !m.subMenuMode {
				// In full dialog mode, the list has an inner border (+1 line bottom)
				// and there is no gap, so buttons start at listY + listHeight + SingleBorder
				buttonY += layout.SingleBorder()
			}
		}
		// In subMenuMode, there is no inner border around the list, so JoinVertical
		// puts buttons immediately after the last content line.

		// Calculate horizontal offset for buttons.
		// Use a precise offset that matches the padding in ViewString
		buttonX := offsetX
		contentWidth := m.GetInnerContentWidth()
		if !m.subMenuMode {
			// Matches innerBoxWidth in ViewString: outer border + margin
			buttonX += layout.ContentInset()
			contentWidth -= layout.ContentMarginWidth() // Subtract margin padding
		}

		// Background region covering the whole button row
		regions = append(regions, HitRegion{
			ID:     m.id + "." + IDButtonPanel,
			X:      buttonX,
			Y:      offsetY + buttonY,
			Width:  contentWidth,
			Height: layout.ButtonHeight,
			ZOrder: baseZ + 15,
			Label:  "Actions",
			Help: &HelpContext{
				ScreenName: m.title,
				PageTitle:  "Description",
				PageText:   m.shownSubtitle(),
			},
		})

		// Use centralized helper for button hit regions, passing the already-decided
		// border/height choice so hit regions never disagree with what rendered
		// (m.Layout.ButtonHeight may be flat-downgraded due to height, not just width).
		regions = append(regions, GetButtonHitRegionsExplicit(
			HelpContext{ScreenName: m.title, PageTitle: "Description", PageText: m.shownSubtitle()},
			m.id, buttonX, offsetY+buttonY, contentWidth, baseZ+20,
			m.Layout.ButtonHeight == DialogButtonHeight,
			specs...,
		)...)
	}

	// 4b. Section hit regions — delegate to each content section at correct Y offset.
	if len(m.contentSections) > 0 {
		secOffsetY := offsetY + layout.SingleBorder()
		if m.Layout.LargeTitleBar {
			secOffsetY += LargeTitleBarOverhead
		}
		// Sections are inset by outer left border (1) + ContentSideMargin.
		secOffsetX := offsetX + layout.ContentInset()
		for _, sec := range m.contentSections {
			regions = append(regions, sec.GetHitRegions(secOffsetX, secOffsetY)...)
			secOffsetY += sec.Height()
		}
	}

	// 5. Hyperlink hit regions
	regions = append(regions, ScanForHyperlinks(m.ViewString(), offsetX, offsetY, baseZ)...)

	// 6. Title bar widget hit regions (e.g. [?] [×], or [↺] [?] [×] when
	// ConfigureWidgets adds extras). Widgets appear at the right of the
	// title bar (row 0). Sub-menus only get them if opted in (see
	// SetSubmenuWidgetsEnabled) -- most never do.
	if m.frameTitle != nil {
		// An enclosing frame's title and widgets (see SetFrameTitle).
		ctx := GetActiveContext()
		dialogWidth := m.GetInnerContentWidth() + GetLayout().BorderWidth()
		x, avail, widgets := m.frameTitleLayout(dialogWidth-GetLayout().BorderWidth(), ctx)
		regions = append(regions, m.frameTitle.HitRegions(offsetX+x, offsetY, avail, ctx)...)
		regions = append(regions, m.titleWidgetRegions(m.frameTitle.WidgetID, offsetX, offsetY, dialogWidth, widgets, baseZ, ctx)...)
	} else if icons := m.ownTitleIcons(); len(icons) > 0 {
		dialogWidth := m.GetInnerContentWidth() + GetLayout().BorderWidth()
		regions = append(regions, m.titleWidgetRegions("", offsetX, offsetY, dialogWidth, icons, baseZ, GetActiveContext())...)
	} else if m.title != "" && (!m.subMenuMode || m.submenuWidgets) {
		// Use actual rendered dialog width, not m.width — non-maximized menus render
		// narrower than m.width based on content, so the widget X must match.
		dialogWidth := m.GetInnerContentWidth() + GetLayout().BorderWidth()
		regions = append(regions, TitleBarHitRegionsFor(m.id, offsetX, offsetY, dialogWidth, m.Layout.LargeTitleBar, m.ActiveWidgets(), baseZ)...)
	}

	if len(m.titleControls) > 0 {
		regions = append(regions, m.titleControlRegions(offsetX, offsetY, baseZ+10)...)
	}

	// Extra hit regions from section helpers (e.g. sinput text area).
	if m.ExtraHitRegions != nil {
		regions = append(regions, m.ExtraHitRegions(offsetX, offsetY, baseZ)...)
	}

	return regions
}
