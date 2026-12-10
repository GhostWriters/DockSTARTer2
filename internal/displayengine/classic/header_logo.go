package classic

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xdraw "golang.org/x/image/draw"

	"DockSTARTer2/internal/console"
)

// projectURL is where the application name in the header links to.
const projectURL = "https://dockstarter.com"

// minLogoDistance is the OKLab distance between the logo's letters and the
// status bar below which the logo gets an outline. Hue counts, so blue
// letters read on black but not on another blue.
const minLogoDistance = 0.2

// minOutlineContrast is the WCAG contrast ratio of the outline against the
// letters: just enough to separate them, kept subtle.
const minOutlineContrast = 2.0

// logoArtGen numbers each LogoArt, so a new one is a new picture to the terminal.
var logoArtGen atomic.Int64

// LogoArt is a logo prepared for the header at its size on screen, so the
// terminal draws it pixel for pixel. It leaves room for the outline on every
// side, so it keeps one size with or without it.
type LogoArt struct {
	base   *image.NRGBA
	cover  []float32  // outline coverage per pixel, 0 to 1
	letter color.RGBA // the average colour of the coloured letters
	gen    int64
	cache  map[color.RGBA]*image.NRGBA
}

// NewLogoArt prepares img to be drawn one row tall in cells of cellW×cellH
// pixels, with room for a one-pixel outline (two from 40-pixel cells up). The
// outline is added at screen size, so shrinking the picture can't blend it
// into the letters.
func NewLogoArt(img image.Image, cellW, cellH int) *LogoArt {
	if cellW < 2 || cellH < 6 {
		cellW, cellH = 10, 20
	}
	pad := max(1, cellH/40)
	src := img.Bounds()
	h := cellH - 2*pad
	w := (src.Dx()*h + src.Dy()/2) / src.Dy()
	// Whole cells wide, so the terminal doesn't scale the picture.
	cols := (w + 2*pad + cellW - 1) / cellW

	a := &LogoArt{
		base:  image.NewNRGBA(image.Rect(0, 0, cols*cellW, cellH)),
		gen:   logoArtGen.Add(1),
		cache: map[color.RGBA]*image.NRGBA{},
	}
	x0 := (cols*cellW - w) / 2
	xdraw.CatmullRom.Scale(a.base, image.Rect(x0, pad, x0+w, pad+h), img, src, draw.Src, nil)
	a.letter = letterColour(img)
	a.cover = outlineCover(a.base, float64(pad))
	return a
}

// Image returns the logo without an outline, which has the size of every
// variant.
func (a *LogoArt) Image() image.Image {
	return a.base
}

// letterColour averages the clearly blue opaque pixels: the wordmark's
// letters, leaving out the white "2".
func letterColour(img image.Image) color.RGBA {
	var r, g, b, n int
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			p := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if p.A == 255 && int(p.B)-int(p.R) > 40 {
				r, g, b, n = r+int(p.R), g+int(p.G), b+int(p.B), n+1
			}
		}
	}
	if n == 0 {
		return color.RGBA{0x80, 0x80, 0x80, 0xff}
	}
	return color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), 0xff}
}

// outlineCover gives each pixel's coverage by a ring r pixels wide around the
// outside of the shapes: full beside them, partial on the diagonals. The ring
// starts halfway through the letters' soft edge, so it closes up to them
// without showing through their mostly opaque pixels.
func outlineCover(img *image.NRGBA, r float64) []float32 {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	solid := func(x, y int) bool {
		return x >= 0 && y >= 0 && x < w && y < h && img.Pix[(y*w+x)*4+3] >= 128
	}
	// Only clear pixels reachable from the picture's edge are outside: the
	// holes in letters such as o and e stay clear.
	outside := make([]bool, w*h)
	var stack []int
	for x := 0; x < w; x++ {
		stack = append(stack, x, (h-1)*w+x)
	}
	for y := 0; y < h; y++ {
		stack = append(stack, y*w, y*w+w-1)
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x, y := i%w, i/w
		if outside[i] || solid(x, y) {
			continue
		}
		outside[i] = true
		if x > 0 {
			stack = append(stack, i-1)
		}
		if x < w-1 {
			stack = append(stack, i+1)
		}
		if y > 0 {
			stack = append(stack, i-w)
		}
		if y < h-1 {
			stack = append(stack, i+w)
		}
	}
	cover := make([]float32, w*h)
	reach := int(math.Ceil(r + 1))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !solid(x, y) || (solid(x-1, y) && solid(x+1, y) && solid(x, y-1) && solid(x, y+1)) {
				continue
			}
			for dy := -reach; dy <= reach; dy++ {
				ty := y + dy
				if ty < 0 || ty >= h {
					continue
				}
				for dx := -reach; dx <= reach; dx++ {
					tx := x + dx
					if tx < 0 || tx >= w {
						continue
					}
					c := float32(math.Min(1, r+1-math.Hypot(float64(dx), float64(dy))))
					if i := ty*w + tx; outside[i] && c > cover[i] {
						cover[i] = c
					}
				}
			}
		}
	}
	return cover
}

// outlined returns the logo drawn over an outline of colour c.
func (a *LogoArt) outlined(c color.RGBA) *image.NRGBA {
	if img, ok := a.cache[c]; ok {
		return img
	}
	img := image.NewNRGBA(a.base.Rect)
	copy(img.Pix, a.base.Pix)
	for i, cov := range a.cover {
		if cov <= 0 {
			continue
		}
		p := img.Pix[i*4 : i*4+4]
		sa := float32(p[3]) / 255
		da := cov * (1 - sa)
		oa := sa + da
		mix := func(s, d uint8) uint8 {
			return uint8((float32(s)*sa + float32(d)*da) / oa)
		}
		p[0], p[1], p[2], p[3] = mix(p[0], c.R), mix(p[1], c.G), mix(p[2], c.B), uint8(oa*255)
	}
	a.cache[c] = img
	return img
}

// forBackground returns the logo for a status bar of colour bg, outlined when
// its letters don't stand out from bg, and the picture's key. The outline is
// the letters' blue made darker or lighter, whichever stands out more from
// bg. A nil bg is unknown and gets the lighter outline, as most terminals
// have a dark background.
func (a *LogoArt) forBackground(bg color.Color) (image.Image, string) {
	if bg != nil && oklabDistance(a.letter, bg) >= minLogoDistance {
		return a.base, fmt.Sprintf("ds2-header-logo-%d", a.gen)
	}
	best := softest(a.letter, color.RGBA{0xff, 0xff, 0xff, 0xff})
	if dark := softest(a.letter, color.RGBA{0, 0, 0, 0xff}); bg != nil && oklabDistance(dark, bg) > oklabDistance(best, bg) {
		best = dark
	}
	key := fmt.Sprintf("ds2-header-logo-%d-%02x%02x%02x", a.gen, best.R, best.G, best.B)
	return a.outlined(best), key
}

// softest mixes the letters' colour towards c just far enough to reach
// minOutlineContrast against them, so the outline reads as a lighter or
// darker edge of the letters.
func softest(letter, c color.RGBA) color.RGBA {
	mix := func(t float64) color.RGBA {
		m := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
		return color.RGBA{m(letter.R, c.R), m(letter.G, c.G), m(letter.B, c.B), 0xff}
	}
	for t := 0.05; t < 1; t += 0.05 {
		if m := mix(t); contrast(m, letter) >= minOutlineContrast {
			return m
		}
	}
	return c
}

// toOklab converts c to the OKLab colour space.
func toOklab(c color.Color) (l, a, b float64) {
	r, g, bl := linearRGB(c)
	lc := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*bl)
	mc := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*bl)
	sc := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*bl)
	return 0.2104542553*lc + 0.7936177850*mc - 0.0040720468*sc,
		1.9779984951*lc - 2.4285922050*mc + 0.4505937099*sc,
		0.0259040371*lc + 0.7827717662*mc - 0.8086757660*sc
}

// linearRGB returns c's channels as linear light, 0 to 1.
func linearRGB(c color.Color) (r, g, b float64) {
	cr, cg, cb, _ := c.RGBA()
	lin := func(v uint32) float64 {
		s := float64(v) / 0xffff
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return lin(cr), lin(cg), lin(cb)
}

// luminance is the WCAG relative luminance of c.
func luminance(c color.Color) float64 {
	r, g, b := linearRGB(c)
	return 0.2126*r + 0.7152*g + 0.0722*b
}

// oklabDistance is how different two colours look, as the distance between
// them in the OKLab colour space: about 0.1 is a close match, 0.4 far apart.
func oklabDistance(x, y color.Color) float64 {
	l1, a1, b1 := toOklab(x)
	l2, a2, b2 := toOklab(y)
	return math.Sqrt((l1-l2)*(l1-l2) + (a1-a2)*(a1-a2) + (b1-b2)*(b1-b2))
}

// contrast is the WCAG contrast ratio of two colours, from 1 to 21.
func contrast(a, b color.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// headerLogo is the picture shown in place of the application name, and its
// place in the header content: the name is left blank for the view to draw
// the picture over (see BackdropModel.HeaderLogo).
type headerLogo struct {
	art    *LogoArt
	cols   int         // width of the blank, in cells; 0 shows the name as text
	shown  bool        // the logo fits the header's width, set by ViewString
	x, y   int         // the blank's cell in the header content, set by ViewString
	termBG color.Color // the terminal's own background, or nil when unknown
}

// SetLogo shows art, cols cells wide and one row tall, in place of the
// application name. A nil art or zero cols shows the name as text.
func (m *HeaderModel) SetLogo(art *LogoArt, cols int) {
	if art == nil || cols <= 0 {
		m.logo.art, m.logo.cols = nil, 0
		return
	}
	m.logo.art, m.logo.cols = art, cols
}

// SetTerminalBackground records the terminal's own background, which shows
// behind the logo when the theme leaves the status bar's background unset.
func (m *HeaderModel) SetTerminalBackground(c color.Color) {
	m.logo.termBG = c
}

// HeaderLogo returns the header's logo placed on screen, or false when the
// header shows the name as text. Valid after the header has rendered.
func (m *BackdropModel) HeaderLogo() (tea.Image, bool) {
	if m.Header == nil || !m.Header.logo.shown {
		return tea.Image{}, false
	}
	l := m.Header.logo
	styles := GetStyles()
	// Rendered colours may be tint placeholders, filled in only once the frame is done.
	bg := console.ResolveSessionColor(styles.StatusBar.GetBackground(), m.Header.ConnType)
	if _, unset := bg.(lipgloss.NoColor); unset {
		bg = l.termBG
	}
	img, key := l.art.forBackground(bg)
	// The header content starts one cell in, after the left border.
	return tea.Image{Image: img, Key: key, X: 1 + l.x, Y: l.y, Width: l.cols, Height: 1}, true
}
