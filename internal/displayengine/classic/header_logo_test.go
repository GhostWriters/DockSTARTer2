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
