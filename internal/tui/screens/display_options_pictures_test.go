package screens

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/displayengine/classic"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/version"
)

// picturePreview returns an Appearance screen in logo mode, given a status
// bar with a wordmark and an icon picture, and its rendered rows.
func picturePreview(t *testing.T, mode string) (*DisplayOptionsScreen, [][]rune) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 80, 20))
	for x := 10; x < 70; x++ {
		for y := 4; y < 16; y++ {
			img.Set(x, y, color.RGBA{0x20, 0x60, 0xc0, 0xff})
		}
	}
	h := displayengine.NewHeaderModel()
	h.SetLogo(classic.NewLogoArt(img, 10, 20), 5)
	h.SetIcon(classic.NewIconArt(img, 10, 20, classic.SettingsIconWidth))

	s := newDisplayOptionsScreen(false, "local", false)
	s.config.Appearance.Ptr(s.editType).Logo = mode
	s.UseHeaderPictures(h)
	s.SetSize(200, 60)
	var rows [][]rune
	for _, line := range strings.Split(ansi.Strip(s.ViewString()), "\n") {
		rows = append(rows, []rune(line))
	}
	s.GetHitRegions(0, 0)
	return s, rows
}

// TestPreviewPictures checks the preview's bar leaves blanks for the
// icon and wordmark, and its pictures land on them.
func TestPreviewPictures(t *testing.T) {
	s, rows := picturePreview(t, "autocolor")
	pics := s.HeaderPictures()
	if len(pics) != 2 {
		t.Fatalf("%d pictures; want the icon and the wordmark", len(pics))
	}
	for _, p := range pics {
		row := rows[p.Y]
		if got := string(row[p.X : p.X+p.Width]); strings.TrimSpace(got) != "" {
			t.Errorf("picture at %d,%d over %q; want blanks", p.X, p.Y, got)
		}
		if !strings.Contains(string(row), "HOST") {
			t.Errorf("picture on row %q; want the preview's bar", string(row))
		}
		if strings.Contains(string(row), version.ApplicationName) {
			t.Errorf("bar %q shows the name under its wordmark", string(row))
		}
	}
	if s.HeaderPictures() != nil {
		t.Error("pictures again with no new frame")
	}

	// In text mode the icon's text sits where its picture would.
	text, rows := picturePreview(t, displayengine.LogoText)
	if text.HeaderPictures() != nil {
		t.Error("pictures in text mode")
	}
	icon := pics[0]
	if got := string(rows[icon.Y][icon.X : icon.X+icon.Width]); got != "[≡]" && got != "[*]" {
		t.Errorf("text icon %q where the picture goes", got)
	}
	if !strings.Contains(string(rows[icon.Y]), version.ApplicationName) {
		t.Errorf("bar %q; want the app name in text mode", string(rows[icon.Y]))
	}
}

// TestPreviewTitle checks the Preview box names the theme, and the tint
// when one is on.
func TestPreviewTitle(t *testing.T) {
	s := newDisplayOptionsScreen(false, "local", false)
	el := s.config.Appearance.Ptr(s.editType).AnsiColors.ElementPtr(s.previewElement())
	el.TintEnabled, el.Tint = false, ""
	title := s.previewTitle()
	if !strings.HasPrefix(title, "Preview: ") || strings.Contains(title, " / ") {
		t.Errorf("title %q; want the theme alone", title)
	}
	el.TintEnabled, el.Tint = true, "repo:base24-alien-blood"
	if got := s.previewTitle(); got != title+" / alien-blood" {
		t.Errorf("title %q; want %q", got, title+" / alien-blood")
	}
}

// TestPreviewPicturesStagedTint checks the preview's wordmark is recolored
// in the edited logo mode with the staged tint: the DockSTARTer theme's blue
// StatusLogo, with blue tinted, colors it in theme mode only.
func TestPreviewPicturesStagedTint(t *testing.T) {
	reader := theme.EmbeddedThemeReader
	theme.EmbeddedThemeReader = assets.GetTheme
	t.Cleanup(func() { theme.EmbeddedThemeReader = reader })
	keys := map[string]string{}
	for _, mode := range []string{"original", "autocolor", "theme"} {
		s, _ := picturePreview(t, mode)
		s.previewTheme = "DockSTARTer"
		if _, err := theme.Load(s.previewTheme, "Preview"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { theme.Unload("Preview") })
		el := s.config.Appearance.Ptr(s.editType).AnsiColors.ElementPtr("menu")
		el.OverrideEnabled, el.Base0D = true, "#123456"
		s.refreshPreviewTint()
		s.previewCacheKey = ""
		s.ViewString()
		s.GetHitRegions(0, 0)
		pics := s.HeaderPictures()
		if len(pics) != 2 {
			t.Fatalf("%s: %d pictures", mode, len(pics))
		}
		keys[mode] = pics[1].Key
	}
	if !strings.Contains(keys["theme"], "123456") {
		t.Errorf("theme mode key %q; want the tinted blue 123456", keys["theme"])
	}
	for _, mode := range []string{"original", "autocolor"} {
		if strings.Contains(keys[mode], "123456") || keys[mode] == keys["theme"] {
			t.Errorf("%s mode key %q; want its own recolor, not the theme's", mode, keys[mode])
		}
	}
}
