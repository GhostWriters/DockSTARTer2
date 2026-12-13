package screens

import (
	"fmt"
	"image/color"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
)

// headerPictures is the status bar's pictures, nil when the terminal draws
// them as text.
type headerPictures struct {
	logo     *displayengine.LogoArt
	logoCols int
	icon     *displayengine.LogoArt
	termBG   color.Color
}

// shown reports whether the preview's bar shows the icon and the wordmark
// as pictures in logo mode.
func (p headerPictures) shown(mode string) (icon, logo bool) {
	if mode == displayengine.LogoText {
		return false, false
	}
	return p.icon != nil, p.logo != nil && p.logoCols > 0
}

// key is the part of the preview's cache key the pictures change.
func (p headerPictures) key() string {
	return fmt.Sprint(p.logo != nil, p.logoCols, p.icon != nil)
}

// UseHeaderPictures takes the session's status bar pictures for the
// preview's bar.
func (s *DisplayOptionsScreen) UseHeaderPictures(h *displayengine.HeaderModel) {
	if h == nil {
		s.headerPics = headerPictures{}
		return
	}
	logo, cols, icon := h.Pictures()
	s.headerPics = headerPictures{logo: logo, logoCols: cols, icon: icon, termBG: h.TerminalBackground()}
}

// HeaderPictures returns the preview bar's pictures placed on screen, in the
// edited logo mode and the preview theme's colors, for the frame just
// rendered: none when the preview wasn't drawn or its bar is scrolled away.
func (s *DisplayOptionsScreen) HeaderPictures() []tea.Image {
	at := s.previewAt
	s.previewAt = nil
	pc := s.computePreviewContent()
	if at == nil || pc.invalid || pc.bare {
		return nil
	}
	mode := s.config.Appearance.Ptr(s.editType).Logo
	iconShown, logoShown := s.headerPics.shown(mode)
	iconShown = iconShown && pc.iconPicture
	logoShown = logoShown && pc.logoY >= 0
	if !iconShown && !logoShown {
		return nil
	}

	resolve := func(c color.Color) color.Color {
		c = semstyle.ResolveColorWithDefault(c, s.previewTintKey)
		if _, unset := c.(lipgloss.NoColor); unset {
			return nil
		}
		return c
	}
	// Looked up under the preview's tint, as the preview renders.
	var bg, letters, fill color.Color
	console.ActivateTintKey(s.previewTintKey, func() {
		bg = resolve(displayengine.SemanticRawStyleWithPrefix("StatusBar", "Preview_").GetBackground())
		letters = resolve(displayengine.SemanticRawStyleWithPrefix("StatusLogo", "Preview_").GetForeground())
		fill = resolve(displayengine.SemanticRawStyleWithPrefix("StatusLogoFill", "Preview_").GetForeground())
	})
	if bg == nil {
		bg = s.headerPics.termBG
	}

	top, rows := s.previewViewport.YOffset(), s.previewViewport.VisibleLineCount()
	var pics []tea.Image
	place := func(art *displayengine.LogoArt, x, y, cols int) {
		if y < top || y >= top+rows {
			return
		}
		img, key := displayengine.LogoPicture(art, mode, bg, letters, fill)
		pics = append(pics, tea.Image{Image: img, Key: key, X: at[0] + x, Y: at[1] + y - top, Width: cols, Height: 1})
	}
	if iconShown {
		// After the bar's left border and the spinner's column.
		place(s.headerPics.icon, 2, 0, displayengine.SettingsIconWidth)
	}
	if logoShown {
		place(s.headerPics.logo, pc.logoX, pc.logoY, s.headerPics.logoCols)
	}
	return pics
}

// previewTitle is the Preview box's title: the previewed theme, and the
// shown element's tint when it has one.
func (s *DisplayOptionsScreen) previewTitle() string {
	name := s.previewTheme
	for _, t := range s.themes {
		if t.ConfigValue == s.previewTheme {
			name = t.Name
			break
		}
	}
	title := "Preview: " + name
	if el := s.config.Appearance.Ptr(s.editType).AnsiColors.ElementPtr(s.previewElement()); el.TintEnabled && el.Tint != "" {
		title += " / " + commands.TintRefSlug(el.Tint)
	}
	return title
}
