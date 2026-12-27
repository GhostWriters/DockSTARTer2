package screens

import (
	"image/color"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/theme"
)

// headerPictures is what the session's status bar has for the terminal to draw pictures
// with, nil for what it draws as text.
type headerPictures struct {
	logo, icon *displayengine.LogoArt
	logoCols   int
	termBG     color.Color // the terminal's own background, if it's known
}

// shown reports which pictures a status bar with the given Logo setting has.
func (p headerPictures) shown(setting string) (icon, logo bool) {
	if setting == displayengine.LogoText {
		return false, false
	}
	return p.icon != nil, p.logo != nil && p.logoCols > 0
}

// UseHeaderPictures takes what the session's status bar has for its pictures.
func (s *DisplayOptionsScreen) UseHeaderPictures(h *displayengine.HeaderModel) {
	logo, cols, icon := h.Pictures()
	s.headerPics = headerPictures{logo: logo, logoCols: cols, icon: icon, termBG: h.TerminalBackground()}
}

// HeaderPictures returns the pictures of the preview's status bar for the frame just drawn,
// where they are on the screen: none if that part of the preview doesn't show.
func (s *DisplayOptionsScreen) HeaderPictures() []tea.Image {
	at := s.previewAt
	s.previewAt = nil
	p := s.preview()
	if at == nil || p.icon == nil && p.logo == nil {
		return nil
	}

	var background, letters, fill color.Color
	s.inPreview(func() {
		background = s.previewColor(displayengine.SemanticRawStyle("StatusBar").GetBackground())
		letters = s.previewColor(displayengine.SemanticRawStyle("StatusLogo").GetForeground())
		fill = s.previewColor(displayengine.SemanticRawStyle("StatusLogoFill").GetForeground())
	})
	if background == nil {
		background = s.headerPics.termBG
	}

	top, rows := s.previewViewport.YOffset(), s.previewViewport.VisibleLineCount()
	var pictures []tea.Image
	place := func(art *displayengine.LogoArt, cell *previewCell, cols int) {
		if cell == nil || cell.y < top || cell.y >= top+rows {
			return
		}
		img, key := displayengine.LogoPicture(art, s.tab().Logo, background, letters, fill)
		pictures = append(pictures, tea.Image{Image: img, Key: key, X: at.x + cell.x, Y: at.y + cell.y - top, Width: cols, Height: 1})
	}
	place(s.headerPics.icon, p.icon, displayengine.SettingsIconWidth)
	place(s.headerPics.logo, p.logo, s.headerPics.logoCols)
	return pictures
}

// previewColor returns the color that c is with the previewed tint, nil if it isn't set.
func (s *DisplayOptionsScreen) previewColor(c color.Color) color.Color {
	c = semstyle.ResolveColorWithDefault(c, s.previewTintKey)
	if _, unset := c.(lipgloss.NoColor); unset {
		return nil
	}
	return c
}

// previewTitle names the previewed theme and tint.
func (s *DisplayOptionsScreen) previewTitle() string {
	setting := s.tab().Theme
	name := theme.FileStemFromURI(setting)
	for _, t := range s.themes {
		if t.ConfigValue == setting {
			name = t.Name
		}
	}
	title := "Preview: "
	if s.previewMissing {
		title += "(missing) "
	}
	title += console.Literal(name)
	if colors := s.colors(); colors.TintEnabled && colors.Tint != "" {
		title += " / " + console.Literal(commands.TintRefSlug(colors.Tint))
	}
	return title
}
