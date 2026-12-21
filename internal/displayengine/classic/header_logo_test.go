package classic

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

// testWordmark is letters in the real wordmark's average blue, with a white mark beside them.
func testWordmark() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 80, 20))
	for y := 4; y < 16; y++ {
		for x := 4; x < 60; x++ {
			img.Set(x, y, color.NRGBA{0x20, 0x49, 0x8d, 0xff})
		}
		for x := 64; x < 76; x++ {
			img.Set(x, y, color.White)
		}
	}
	return img
}

func TestLogoArtRecolour(t *testing.T) {
	art := NewLogoArt(testWordmark(), 10, 20)
	at := func(img image.Image, x, y int) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	}
	near := func(a, b uint8) bool { return a-b < 3 || b-a < 3 }
	// Mid-letter and mid-fill pixels of the shrunk picture.
	const letterX, fillX, y = 31, 67, 10
	tests := []struct {
		name      string
		target    color.RGBA
		fillLight bool // the fill lighter than the letters
	}{
		{"red", color.RGBA{0xc0, 0x20, 0x20, 0xff}, true},
		{"light pink", color.RGBA{0xf0, 0xd0, 0xd0, 0xff}, false},
		{"grey", color.RGBA{0x60, 0x60, 0x60, 0xff}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, key := art.recoloured(tt.target, nil)
			if !strings.Contains(key, "-c"+strings.TrimPrefix(colourHex(tt.target), "#")+"-f") {
				t.Errorf("key %q doesn't name the target", key)
			}
			l := at(img, letterX, y)
			if !near(l.R, tt.target.R) || !near(l.G, tt.target.G) || !near(l.B, tt.target.B) {
				t.Errorf("letters %v, want the target %v", l, tt.target)
			}
			f := at(img, fillX, y)
			if f.A != 0xff {
				t.Fatalf("fill alpha %d, want opaque", f.A)
			}
			if isLight := luminance(f) > luminance(l); isLight != tt.fillLight {
				t.Errorf("fill %v next to letters %v: lighter %v, want %v", f, l, isLight, tt.fillLight)
			}
			if contrast(f, l) < 2 {
				t.Errorf("fill %v hardly differs from letters %v", f, l)
			}
			// The fill takes the target's hue: red leads in a red target, none in a grey one.
			if tt.target.R > tt.target.G && f.R <= f.G {
				t.Errorf("fill %v lost the target's red hue", f)
			}
			if tt.target.R == tt.target.G && (!near(f.R, f.G) || !near(f.G, f.B)) {
				t.Errorf("fill %v has a hue, want grey", f)
			}
		})
	}
}

func colourHex(c color.RGBA) string {
	const digits = "0123456789abcdef"
	b := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, v := range []uint8{c.R, c.G, c.B} {
		b[1+i*2], b[2+i*2] = digits[v>>4], digits[v&15]
	}
	return string(b)
}

func TestLogoModes(t *testing.T) {
	art := NewLogoArt(testWordmark(), 10, 20)
	navy := color.RGBA{0x00, 0x00, 0x80, 0xff}
	green, black := color.RGBA{0x20, 0xc0, 0x20, 0xff}, color.RGBA{0, 0, 0, 0xff}
	tests := []struct {
		name          string
		mode          string
		bg            color.Color
		letters, fill color.Color
		check         func(t *testing.T, img image.Image, key string)
	}{
		{"original keeps the picture", LogoOriginal, color.Black, nil, nil, func(t *testing.T, img image.Image, key string) {
			if img != art.Image() {
				t.Errorf("key %q, want the plain picture", key)
			}
		}},
		{"autocolor keeps fitting colours", LogoAutocolor, color.Black, nil, nil, func(t *testing.T, img image.Image, key string) {
			if !strings.Contains(key, "-c20498d-") {
				t.Errorf("key %q, want the letters' own colour", key)
			}
		}},
		{"autocolor lightens on navy", LogoAutocolor, navy, nil, nil, func(t *testing.T, img image.Image, key string) {
			c := color.NRGBAModel.Convert(img.At(31, 10)).(color.NRGBA)
			if d := oklabDistance(c, navy); d < minRecolourDistance-0.01 {
				t.Errorf("letters %v only %.2f from the navy bar", c, d)
			}
			if luminance(c) <= luminance(art.letter) {
				t.Errorf("letters %v, want lighter than %v", c, art.letter)
			}
		}},
		{"theme uses its colours as they are", LogoTheme, black, green, black, func(t *testing.T, img image.Image, key string) {
			if !strings.HasSuffix(key, "-c20c020-f000000") {
				t.Errorf("key %q, want the theme's green letters and black fill", key)
			}
			if f := color.NRGBAModel.Convert(img.At(67, 10)).(color.NRGBA); f != (color.NRGBA{0, 0, 0, 0xff}) {
				t.Errorf("fill %v, want the theme's black", f)
			}
		}},
		{"theme keeps a clashing colour", LogoTheme, navy, color.RGBA{0x00, 0x00, 0x90, 0xff}, nil, func(t *testing.T, img image.Image, key string) {
			if !strings.Contains(key, "-c000090-") {
				t.Errorf("key %q, want the theme's own navy", key)
			}
		}},
		{"theme without colours is autocolor", LogoTheme, navy, nil, nil, func(t *testing.T, img image.Image, key string) {
			if _, auto := art.forMode(LogoAutocolor, navy, nil, nil); key != auto {
				t.Errorf("key %q, want autocolor's %q", key, auto)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, key := art.forMode(tt.mode, tt.bg, tt.letters, tt.fill)
			tt.check(t, img, key)
		})
	}
}

func TestLogoArtOutline(t *testing.T) {
	art := NewLogoArt(testWordmark(), 10, 20)
	if b := art.Image().Bounds(); b.Dy() != 20 || b.Dx()%10 != 0 {
		t.Fatalf("size %v, want 20 high and whole 10-pixel cells wide", b.Size())
	}
	// outX is the last mostly clear pixel before the letters on row outY.
	const outY = 10
	alpha := func(img image.Image, x int) uint8 {
		return color.NRGBAModel.Convert(img.At(x, outY)).(color.NRGBA).A
	}
	outX := 0
	for alpha(art.Image(), outX+1) < 128 {
		outX++
	}
	if a := alpha(art.Image(), outX); a >= 128 {
		t.Fatalf("plain logo has paint beside the letters at x=%d: alpha %d", outX, a)
	}
	const (
		none = iota
		dark // the letters' blue darkened
		light
	)
	tests := []struct {
		name    string
		bg      color.Color
		outline int
	}{
		{"bright blue bar", color.RGBA{0x00, 0x00, 0xee, 0xff}, dark},
		{"navy bar", color.RGBA{0x00, 0x00, 0x80, 0xff}, light},
		{"unknown bar", nil, light},
		{"white bar", color.White, none},
		{"black bar", color.Black, none},
		{"dark grey bar", color.RGBA{0x1e, 0x1e, 0x1e, 0xff}, none},
		{"cyan bar", color.RGBA{0x01, 0xc1, 0xe4, 0xff}, none},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, key := art.forBackground(tt.bg)
			if tt.outline == none {
				if img != art.Image() || strings.Count(key, "-") != 3 {
					t.Errorf("got an outline (key %q), want none", key)
				}
				return
			}
			if strings.Count(key, "-") != 4 {
				t.Fatalf("key %q, want an outline", key)
			}
			// A pixel just outside the letters takes the outline colour.
			c := color.NRGBAModel.Convert(img.At(outX, outY)).(color.NRGBA)
			if c.A < 192 {
				t.Fatalf("no outline beside the letters at x=%d: alpha %d", outX, c.A)
			}
			if isDark := luminance(c) < luminance(art.letter); isDark != (tt.outline == dark) {
				t.Errorf("outline %v next to letters %v: dark %v, want %v", c, art.letter, isDark, tt.outline == dark)
			}
		})
	}
}
