package screens

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/tui/glyphs"
)

// minSettingsWidth is what the settings need at least, for the preview to show beside
// them.
const minSettingsWidth = 40

// IDs of the row's own hit regions: what's not on a list or the preview's contents, and
// the glyph that brings the hidden preview back.
const (
	settingsPanelBGID         = "appearance_settings_panelbg"
	previewPanelBGID          = "appearance_preview_panelbg"
	appearanceExpandPreviewID = "appearance_expand_preview"
)

// appearanceLayoutRow is the settings with the preview beside them, a gutter between
// them. The preview has a fixed width, and only shows where there's room for it.
type appearanceLayoutRow struct {
	settings *displayengine.ContentColumn
	preview  *displayengine.MenuModel

	// subFocus is the side that has the focus when the row does: 0 the settings, 1 the
	// preview.
	subFocus int
	focused  bool
	isDialog bool

	previewHidden bool // by the user

	// From the last SetSize. glyphShown is set when the preview is hidden, and a glyph in
	// the gutter brings it back.
	width, height int
	settingsWidth int
	previewShown  bool
	glyphShown    bool

	settingsView string // the settings as last drawn, which GetHitRegions measures
}

// appearancePreviewHideMsg hides the preview. Its Close widget sends it.
type appearancePreviewHideMsg struct{}

var (
	_ displayengine.Content               = (*appearanceLayoutRow)(nil)
	_ displayengine.SubFocusable          = (*appearanceLayoutRow)(nil)
	_ displayengine.ComfortableMinHeight  = (*appearanceLayoutRow)(nil)
	_ displayengine.RightMarginSuppressor = (*appearanceLayoutRow)(nil)
)

// split returns how much of width the settings get, and whether that leaves room for the
// preview or, when it's hidden, for its glyph.
func (r *appearanceLayoutRow) split(width int) (settings int, preview, glyph bool) {
	rest := width - displayengine.GetLayout().GutterWidth
	switch {
	case r.previewHidden && rest >= minSettingsWidth:
		return rest, false, true
	case !r.previewHidden && rest-previewSectionWidth() >= minSettingsWidth:
		return rest - previewSectionWidth(), true, false
	}
	return max(width, minSettingsWidth), false, false
}

// SectionHeight returns the height of the higher of the two sides.
func (r *appearanceLayoutRow) SectionHeight(width int) int {
	settings, preview, _ := r.split(width)
	height := r.settings.SectionHeight(settings)
	if preview {
		height = max(height, previewNaturalHeight(r.preview))
	}
	return height
}

// SectionNaturalWidth takes all there is, as the preview shows if it's enough.
func (r *appearanceLayoutRow) SectionNaturalWidth(maxWidth int) int { return maxWidth }

// SetSize gives both sides the full height.
func (r *appearanceLayoutRow) SetSize(width, height int) {
	r.width, r.height = width, height
	if height <= 0 {
		height = r.SectionHeight(width)
	}
	r.settingsWidth, r.previewShown, r.glyphShown = r.split(width)
	r.settings.SetSize(r.settingsWidth, height)
	if r.previewShown {
		r.preview.SetSize(previewSectionWidth(), height)
	} else if r.subFocus == 1 {
		r.subFocus = 0
		r.SetSubFocused(r.focused)
	}
}

// setSettings has the row show other settings.
func (r *appearanceLayoutRow) setSettings(settings *displayengine.ContentColumn) {
	r.settings, r.settingsView = settings, ""
	r.settings.SetIsDialog(r.isDialog)
}

// ViewString draws the row.
func (r *appearanceLayoutRow) ViewString() string {
	r.settingsView = r.settings.ViewString()
	switch {
	case r.previewShown:
		preview := r.preview.ViewString()
		height := max(lipgloss.Height(r.settingsView), lipgloss.Height(preview))
		return lipgloss.JoinHorizontal(lipgloss.Top, r.settingsView, r.gutterView(height), preview)
	case r.glyphShown:
		return lipgloss.JoinHorizontal(lipgloss.Top, r.settingsView, r.gutterView(lipgloss.Height(r.settingsView)))
	}
	return r.settingsView
}

// gutterView draws the gutter, with the glyph on its first line if that shows.
func (r *appearanceLayoutRow) gutterView(height int) string {
	style := displayengine.GetStyles().Dialog
	blank := lipgloss.NewStyle().Background(style.GetBackground()).Render(strutil.Repeat(" ", displayengine.GetLayout().GutterWidth))
	lines := make([]string, max(height, 1))
	for i := range lines {
		lines[i] = blank
	}
	if r.glyphShown {
		glyph := glyphs.SubMenuCollapsed
		if !displayengine.GetActiveContext().LineCharacters {
			glyph = glyphs.SubMenuCollapsedAscii
		}
		lines[0] = displayengine.SemanticRawStyle("IconRefreshInactive").Render(glyph)
	}
	return strings.Join(lines, "\n")
}

// GetHitRegions returns the regions of both sides, and under them one for all of each
// side, so that a click beside a list gives the focus to its side.
func (r *appearanceLayoutRow) GetHitRegions(offsetX, offsetY int) []displayengine.HitRegion {
	z := displayengine.ZScreen
	if r.isDialog {
		z = displayengine.ZDialog
	}
	z -= 2 // below what a MenuModel has on that layer
	if r.settingsView == "" {
		r.settingsView = r.settings.ViewString()
	}
	regions := []displayengine.HitRegion{{
		ID: settingsPanelBGID, X: offsetX, Y: offsetY,
		Width: r.settingsWidth, Height: lipgloss.Height(r.settingsView), ZOrder: z,
	}}
	regions = append(regions, r.settings.GetHitRegions(offsetX, offsetY)...)

	gutterX, gutter := offsetX+lipgloss.Width(r.settingsView), displayengine.GetLayout().GutterWidth
	switch {
	case r.glyphShown:
		regions = append(regions, displayengine.HitRegion{
			ID: appearanceExpandPreviewID, X: gutterX, Y: offsetY, Width: gutter, Height: 1, ZOrder: z + 1,
			Label: "Show Preview",
			Help: &displayengine.HelpContext{
				ScreenName: "Appearance Settings",
				PageTitle:  "Show Preview",
				PageText:   "Restore the hidden preview panel.",
			},
		})
	case r.previewShown:
		x := gutterX + gutter
		regions = append(regions, displayengine.HitRegion{
			ID: previewPanelBGID, X: x, Y: offsetY,
			Width: previewSectionWidth(), Height: r.preview.Height(), ZOrder: z,
		})
		regions = append(regions, r.preview.GetHitRegions(x, offsetY)...)
	}
	return regions
}

// SubFocusable: Tab goes through the lists of the settings, or stays on the preview while
// that has the focus. Alt+PgUp and Alt+PgDn go from one to the other (see Update).

func (r *appearanceLayoutRow) NumTabStops() int {
	if r.subFocus == 1 {
		return 1
	}
	return r.settings.NumTabStops()
}

func (r *appearanceLayoutRow) SubFocusIndex() int {
	if r.subFocus == 1 {
		return 0
	}
	return r.settings.SubFocusIndex()
}

func (r *appearanceLayoutRow) SetSubFocusIndex(i int) {
	if r.subFocus == 0 {
		r.settings.SetSubFocusIndex(i)
	}
}

func (r *appearanceLayoutRow) NextFocusableSub(from int) (int, bool) {
	if r.subFocus == 1 {
		return -1, false
	}
	return r.settings.NextFocusableSub(from)
}

func (r *appearanceLayoutRow) PrevFocusableSub(from int) (int, bool) {
	if r.subFocus == 1 {
		return -1, false
	}
	return r.settings.PrevFocusableSub(from)
}

func (r *appearanceLayoutRow) Items() []displayengine.Content {
	if r.subFocus == 1 {
		return []displayengine.Content{r.preview}
	}
	return r.settings.Items()
}

// SetPreviewHidden hides the preview or brings it back. The focus goes to the settings.
func (r *appearanceLayoutRow) SetPreviewHidden(hidden bool) tea.Cmd {
	if hidden == r.previewHidden {
		return nil
	}
	r.previewHidden = hidden
	r.subFocus = 0
	r.SetSize(r.width, r.height)
	return r.SetSubFocused(true)
}

// Update passes msg on to the side it's for, which gets the focus if msg is from the
// mouse. The keys and clicks that hide, show and focus the preview are handled here.
func (r *appearanceLayoutRow) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var focusCmd tea.Cmd
	focus := func(side int) {
		r.subFocus = side
		focusCmd = r.SetSubFocused(true)
	}
	switch msg := msg.(type) {
	case appearancePreviewHideMsg:
		return r, r.SetPreviewHidden(true)
	case displayengine.ScrollDoneMsg, displayengine.WidgetClearPressMsg:
		// For the one it comes from, which may be a preview that's hidden by now.
		return r, tea.Batch(r.updateSettings(msg), r.updatePreview(msg))
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, displayengine.Keys.PreviewForward):
			if r.previewHidden {
				return r, r.SetPreviewHidden(false)
			}
			if r.previewShown && r.subFocus == 0 {
				focus(1)
			}
			return r, focusCmd
		case key.Matches(msg, displayengine.Keys.PreviewBack):
			switch {
			case r.subFocus == 1:
				focus(0)
				return r, focusCmd
			case r.previewShown:
				return r, r.SetPreviewHidden(true)
			}
			return r, nil
		}
	case displayengine.LayerHitMsg:
		switch {
		case msg.ID == appearanceExpandPreviewID:
			if msg.Button == tea.MouseLeft {
				return r, r.SetPreviewHidden(false)
			}
			return r, nil
		case msg.ID == previewPanelBGID && r.previewShown:
			focus(1)
			return r, focusCmd
		case msg.ID == settingsPanelBGID:
			focus(0)
			return r, focusCmd
		case r.previewShown && r.preview.MatchesID(msg.ID):
			focus(1)
		case r.settings.MatchesID(msg.ID):
			focus(0)
		}
	case displayengine.LayerWheelMsg:
		if r.previewShown && r.preview.MatchesID(msg.ID) {
			focus(1)
		} else if r.settings.MatchesID(msg.ID) {
			focus(0)
		}
	}
	if r.subFocus == 1 {
		return r, tea.Batch(focusCmd, r.updatePreview(msg))
	}
	return r, tea.Batch(focusCmd, r.updateSettings(msg))
}

func (r *appearanceLayoutRow) updateSettings(msg tea.Msg) tea.Cmd {
	updated, cmd := r.settings.Update(msg)
	if column, ok := updated.(*displayengine.ContentColumn); ok {
		r.settings = column
	}
	return cmd
}

func (r *appearanceLayoutRow) updatePreview(msg tea.Msg) tea.Cmd {
	updated, cmd := r.preview.Update(msg)
	if preview, ok := updated.(*displayengine.MenuModel); ok {
		r.preview = preview
	}
	return cmd
}

// SetSubFocused gives the focus to the side that has it in the row, or takes it away.
func (r *appearanceLayoutRow) SetSubFocused(focused bool) tea.Cmd {
	r.focused = focused
	if r.subFocus == 1 {
		r.settings.SetSubFocused(false)
		return r.preview.SetSubFocused(focused)
	}
	r.preview.SetSubFocused(false)
	return r.settings.SetSubFocused(focused)
}

func (r *appearanceLayoutRow) SetIsDialog(isDialog bool) {
	r.isDialog = isDialog
	r.settings.SetIsDialog(isDialog)
	r.preview.SetIsDialog(isDialog)
}

func (r *appearanceLayoutRow) SetLockedByOthers(locked bool) {
	r.settings.SetLockedByOthers(locked)
	r.preview.SetLockedByOthers(locked)
}

func (r *appearanceLayoutRow) SetCommandLocked(locked bool) {
	r.settings.SetCommandLocked(locked)
	r.preview.SetCommandLocked(locked)
}

// IsVariableHeight is true, as the theme list's height is.
func (r *appearanceLayoutRow) IsVariableHeight() bool { return true }

func (r *appearanceLayoutRow) Height() int {
	if r.previewShown {
		return max(r.settings.Height(), r.preview.Height())
	}
	return r.settings.Height()
}

func (r *appearanceLayoutRow) ID() string { return "row-" + r.settings.ID() + "-" + r.preview.ID() }

func (r *appearanceLayoutRow) MatchesID(id string) bool {
	switch id {
	case settingsPanelBGID:
		return true
	case previewPanelBGID:
		return r.previewShown
	case appearanceExpandPreviewID:
		return r.glyphShown
	}
	return r.settings.MatchesID(id) || r.previewShown && r.preview.MatchesID(id)
}

func (r *appearanceLayoutRow) AbsorbMessage(msg tea.Msg) tea.Cmd {
	if cmd := r.settings.AbsorbMessage(msg); cmd != nil {
		return cmd
	}
	if r.previewShown {
		return r.preview.AbsorbMessage(msg)
	}
	return nil
}

func (r *appearanceLayoutRow) IsProcessing() bool {
	return r.settings.IsProcessing() || r.previewShown && r.preview.IsProcessing()
}

func (r *appearanceLayoutRow) IsDragging() bool { return r.settings.IsDragging() }

func (r *appearanceLayoutRow) WantsHorizontalKeys() bool {
	return r.subFocus == 0 && r.settings.WantsHorizontalKeys()
}

func (r *appearanceLayoutRow) WantsAllMessages() bool { return r.subFocus == 1 }
func (r *appearanceLayoutRow) Focusable() bool        { return true }

// ComfortableMinHeight is enough for a short theme list and a few rows of the options.
func (r *appearanceLayoutRow) ComfortableMinHeight() int {
	const themeRows, optionRows = 8, 6
	return themeRows + optionRows
}

// SuppressRightMargin has the glyph take the place of the page's right margin.
func (r *appearanceLayoutRow) SuppressRightMargin() bool { return r.glyphShown }

func (r *appearanceLayoutRow) ClearProcessingState() {
	r.settings.ClearProcessingState()
	r.preview.ClearProcessingState()
}

func (r *appearanceLayoutRow) AdvanceSpinners(now time.Time) bool {
	settings := displayengine.AdvanceContentSpinners(r.settings, now)
	return r.preview.AdvanceSpinners(now) || settings
}

func (r *appearanceLayoutRow) Init() tea.Cmd  { return nil }
func (r *appearanceLayoutRow) View() tea.View { return tea.View{Content: r.ViewString()} }
