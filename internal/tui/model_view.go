package tui

import (
	"cmp"
	"image"
	"image/color"
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
)

// shadowBoxes has the shadows that were drawn. One depends on these only, not on what
// casts it.
var shadowBoxes = theme.Cache[shadowKey, string]{Limit: 32} // far more than one frame has

type shadowKey struct {
	width, height int
	styles        displayengine.StylesKey
}

// ViewStringer is an interface for models that provide string content for compositing
type ViewStringer interface {
	ViewString() string
}

// InputCursorProvider is implemented by dialog models that contain a sinput field.
// AppModel.View() calls this on the topmost dialog to position the hardware cursor.
type InputCursorProvider interface {
	// GetInputCursor returns the cursor position relative to the dialog's top-left
	// corner, the desired cursor shape, and whether to show the cursor at all.
	GetInputCursor() (relX, relY int, shape tea.CursorShape, ok bool)
}

// TextInputFocuser reports whether a text field has focus, for a model that
// draws its own cursor and so never shows one through InputCursorProvider.
type TextInputFocuser interface {
	TextInputFocused() bool
}

// frameLayout is where the last View put things on screen.
type frameLayout struct {
	contentY      int // the first row under the status bar
	width, height int
	topX, topY    int // the top dialog, or the screen when none is open
	topZ          int // the lowest z of the top dialog's items, 0 when none is open
}

// activate has what draws or opens something by that place use f. It's a setting of
// the whole process, and each session has its own.
func (f frameLayout) activate() {
	displayengine.SetActiveContentStartY(f.contentY)
	displayengine.SetActiveScreenSize(f.width, f.height)
	displayengine.SetActiveDialogOffset(f.topX, f.topY)
}

// View implements tea.Model.
func (m *AppModel) View() tea.View {
	if console.IsTUIDying() {
		// The terminal has been restored: a last frame would hide its cursor
		// again. Not with ActivateSessionRenderContext's lock, which every other
		// session would then wait for.
		select {}
	}
	if m.renderSkipped && m.haveCachedView && !m.suppressRender {
		return m.cachedView
	}
	var v tea.View
	console.ActivateSessionRenderContext(m.connType, m.colorProfile, func() { v = m.view() })
	v.AltScreen = true
	// From the first frame on: the terminal drops clicks until it's asked for them.
	v.MouseMode = tea.MouseModeCellMotion
	// Key event types tell held keys from presses (see AppModel.keys).
	v.KeyboardEnhancements.ReportEventTypes = true
	v.Content = console.ResolveSessionTints(v.Content, m.connType)
	if v.Cursor != nil {
		v.Cursor.Color = console.ResolveSessionColor(v.Cursor.Color, m.connType)
	}
	if m.ready && !m.suppressRender {
		m.cachedView, m.haveCachedView = v, true
		m.renderPending = false
	}
	return v
}

// view draws the frame: the status bar and help line, the log panel, the active
// screen and the open dialogs, each on top of the ones before. It also collects what
// can be clicked where.
func (m *AppModel) view() (v tea.View) {
	defer func() {
		if r := recover(); r != nil {
			// Restore terminal immediately
			EmergencyShutdown()

			// Log and exit
			logger.FatalWithStackSkip(m.ctx, 2, "TUI View Panic: %v", r)
		}
	}()

	if m.suppressRender {
		// Blank, in the screen's color, so that every cell changes.
		row := displayengine.GetStyles().Screen.Render(strutil.Repeat(" ", m.width))
		return tea.NewView(strutil.Repeat(row+"\n", m.height))
	}
	if !m.ready {
		return tea.NewView("Initializing.")
	}

	m.panel.SyncInputPrompt() // before it draws, or tells where its cursor is
	pictureUser, _ := m.activeScreen.(HeaderPictureUser)
	if pictureUser != nil {
		pictureUser.UseHeaderPictures(m.backdrop.Header)
	}

	layout := displayengine.GetLayout()
	shadow := displayengine.ActiveAppearance().Shadow
	headerH := m.backdrop.ChromeHeight() - 1
	m.frame = frameLayout{contentY: layout.ContentStartY(headerH), width: m.width, height: m.height}
	m.frame.activate()

	comp := lipgloss.NewCompositor(m.backdrop.Layers()...)
	m.hitRegions = append(displayengine.HitRegions{}, m.backdrop.GetHitRegions(0, 0)...)

	panelY := m.height - m.panel.Height()
	for _, l := range m.panel.Layers() {
		comp.AddLayers(l.Y(l.GetY() + panelY))
	}
	m.hitRegions = append(m.hitRegions, m.panel.GetHitRegions(0, panelY)...)

	// Only the active screen: the ones under it are just the way back.
	maxZ := displayengine.ZScreen
	if content := viewString(m.activeScreen); content != "" {
		x, y := layout.EdgeIndent, m.frame.contentY
		if !m.activeScreen.IsMaximized() {
			w, h := m.getContentArea()
			x += max((w-displayengine.CellWidth(content))/2, 0)
			y += max((h-lipgloss.Height(content))/2, 0)
		}
		m.frame.topX, m.frame.topY = x, y
		for _, l := range layersOf(m.activeScreen, content) {
			l = l.X(l.GetX() + x).Y(l.GetY() + y)
			maxZ = max(maxZ, l.GetZ())
			compositorAddShadow(comp, l, displayengine.ZScreen, shadow)
			comp.AddLayers(l)
		}
		if s, ok := m.activeScreen.(displayengine.HitRegionProvider); ok {
			m.hitRegions = append(m.hitRegions, s.GetHitRegions(x, y)...)
		}
	}

	var dialogAreas []image.Rectangle
	for i, d := range m.openDialogs() {
		content := viewString(d)
		if content == "" {
			continue
		}
		var haloColor color.Color
		if h, ok := d.(HaloProvider); ok && h.HasHalo() {
			haloColor = h.HaloColor()
		}
		mode, areaH := displayengine.DialogAbsoluteCentered, m.backdropHeight()
		if s, ok := d.(interface{ IsMaximized() bool }); ok && s.IsMaximized() {
			mode = displayengine.DialogMaximized
		} else if _, help := d.(*HelpDialogModel); help {
			areaH = m.height // it covers the log panel too
		}
		w, h := displayengine.CellWidth(content), lipgloss.Height(content)
		x, y := layout.DialogPosition(mode, w, h, m.width, areaH, shadow, haloColor != nil, headerH)
		m.frame.topX, m.frame.topY = x, y
		dialogAreas = append(dialogAreas, dialogArea(x, y, w, h))

		_, menu := d.(*displayengine.ContextMenuModel)
		baseZ := maxZ + displayengine.ZModalBaseOffset + i*displayengine.ZModalStackStep
		m.frame.topZ = baseZ
		raise := baseZ - displayengine.ZScreen
		for _, l := range layersOf(d, content) {
			l = l.X(l.GetX() + x).Y(l.GetY() + y).Z(l.GetZ() + raise)
			switch {
			case menu:
				// Its submenu is a layer above it, with a shadow of its own.
				compositorAddShadow(comp, l, l.GetZ(), shadow)
			case haloColor != nil:
				compositorAddHalo(comp, l, baseZ, haloColor)
			default:
				compositorAddShadow(comp, l, baseZ, shadow)
			}
			comp.AddLayers(l)
		}
		if s, ok := d.(displayengine.HitRegionProvider); ok {
			regions := s.GetHitRegions(x, y)
			for j := range regions {
				regions[j].ZOrder += raise
			}
			m.hitRegions = append(m.hitRegions, regions...)
		}
	}
	m.frame.activate()

	// FindHit looks from the end. Of two at the same height, the one added last is
	// the more specific.
	slices.SortStableFunc(m.hitRegions, func(a, b displayengine.HitRegion) int { return cmp.Compare(a.ZOrder, b.ZOrder) })

	v = tea.NewView(comp.Render())
	v.Images = m.pictures(pictureUser, dialogAreas)
	v.Cursor = m.textCursor(panelY)
	if typing := m.isTextInputActive(); typing != m.lastTextInputActive {
		// The browser shows a phone's keyboard by it.
		m.lastTextInputActive = typing
		m.sendWeb(map[string]any{"type": "text-input-focus", "active": typing})
	}
	return v
}

// viewString returns what model draws, "" for none.
func viewString(model tea.Model) string {
	if model == nil {
		return ""
	}
	if s, ok := model.(ViewStringer); ok {
		return s.ViewString()
	}
	return model.View().Content
}

// layersOf returns model's layers, or content, what it draws, as its only one.
func layersOf(model tea.Model, content string) []*lipgloss.Layer {
	if l, ok := model.(LayeredView); ok {
		return l.Layers()
	}
	return []*lipgloss.Layer{lipgloss.NewLayer(content).Z(displayengine.ZScreen)}
}

// pictures returns the status bar's pictures, and those of the active screen if it
// shows them too. They're drawn over all text, so those that are under a dialog are
// left out.
func (m *AppModel) pictures(user HeaderPictureUser, dialogs []image.Rectangle) []tea.Image {
	var pictures []tea.Image
	if logo, ok := m.backdrop.HeaderLogo(); ok {
		pictures = append(pictures, logo)
	}
	if icon, ok := m.backdrop.HeaderIcon(); ok {
		pictures = append(pictures, icon)
	}
	if user != nil {
		pictures = append(pictures, user.HeaderPictures()...)
	}
	return slices.DeleteFunc(pictures, func(p tea.Image) bool { return underDialog(p, dialogs) })
}

// textCursor returns the terminal's cursor in the text field that has the focus, nil
// when none does or it draws its own. panelY is the log panel's first row.
func (m *AppModel) textCursor(panelY int) *tea.Cursor {
	find := func(model any, x, y int) *tea.Cursor {
		p, ok := model.(InputCursorProvider)
		if !ok {
			return nil
		}
		relX, relY, shape, show := p.GetInputCursor()
		if !show {
			return nil
		}
		c := tea.NewCursor(x+relX, y+relY)
		c.Shape = shape
		// The bar, for typing, blinks. The block, for overwriting, and the
		// underline, where nothing can be typed, don't.
		c.Blink = shape == tea.CursorBar
		c.Color = displayengine.TextCursorColor()
		return c
	}
	if m.dialog != nil {
		if c := find(m.dialog, m.frame.topX, m.frame.topY); c != nil {
			return c
		}
	} else if c := find(m.activeScreen, m.frame.topX, m.frame.topY); c != nil {
		return c
	}
	if m.dialogOverPanel() {
		return nil
	}
	return find(m.panel, 0, panelY)
}

// dialogArea returns the cells a dialog at x, y, w by h cells covers,
// with room for its shadow or halo.
func dialogArea(x, y, w, h int) image.Rectangle {
	layout := displayengine.GetLayout()
	return image.Rect(
		x-layout.HaloWidth/2, y-layout.HaloHeight/2,
		x+w+max(displayengine.DialogShadowWidth, layout.HaloWidth/2), y+h+max(displayengine.DialogShadowHeight, layout.HaloHeight/2))
}

// underDialog reports whether any of picture p's cells is in one of areas.
func underDialog(p tea.Image, areas []image.Rectangle) bool {
	r := image.Rect(p.X, p.Y, p.X+p.Width, p.Y+p.Height)
	for _, a := range areas {
		if r.Overlaps(a) {
			return true
		}
	}
	return false
}

// compositorAddShadow adds a drop-shadow layer behind l, if enabled and l is at baseZ,
// where a model's own content is.
func compositorAddShadow(comp *lipgloss.Compositor, l *lipgloss.Layer, baseZ int, enabled bool) {
	if !enabled || l.GetZ() != baseZ {
		return
	}
	content := l.GetContent()
	w, h := displayengine.CellWidth(content), lipgloss.Height(content)
	if w <= 0 || h <= 0 {
		return
	}
	box := shadowBoxes.Get(shadowKey{w, h, displayengine.ActiveStylesKey()}, func() string {
		return displayengine.GetShadowBoxCtx(content, displayengine.GetActiveContext())
	})
	if box != "" {
		comp.AddLayers(lipgloss.NewLayer(box).
			X(l.GetX() + displayengine.DialogShadowWidth).
			Y(l.GetY() + displayengine.DialogShadowHeight).
			Z(l.GetZ() - 1))
	}
}

// compositorAddHalo adds a border of haloColor behind l, if l is at baseZ, where a
// model's own content is.
func compositorAddHalo(comp *lipgloss.Compositor, l *lipgloss.Layer, baseZ int, haloColor color.Color) {
	if l.GetZ() != baseZ {
		return
	}
	content := l.GetContent()
	w, h := displayengine.CellWidth(content), lipgloss.Height(content)
	if w <= 0 || h <= 0 {
		return
	}
	layout := displayengine.GetLayout()
	if box := displayengine.GetSolidBoxCtx(w+layout.HaloWidth, h+layout.HaloHeight, haloColor); box != "" {
		comp.AddLayers(lipgloss.NewLayer(box).
			X(l.GetX() - layout.HaloWidth/2).
			Y(l.GetY() - layout.HaloHeight/2).
			Z(l.GetZ() - 2)) // below a shadow
	}
}
