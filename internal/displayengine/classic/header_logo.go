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

// ProjectURL is where the application name in the header links to.
const ProjectURL = projectURL

// minLogoDistance is the OKLab distance between the logo's letters and the
// status bar below which the logo gets an outline. Hue counts, so blue
// letters read on black but not on another blue.
const minLogoDistance = 0.2

// minOutlineContrast is the WCAG contrast ratio of the outline against the
// letters: just enough to separate them, kept subtle.
const minOutlineContrast = 2.0

// minRecolourDistance is the OKLab distance from the status bar that
// recoloured letters are moved to when they would blend in.
const minRecolourDistance = 0.3

// fillTint is how much of the target colour's chroma the recoloured fill of
// the "2" takes, so it reads as a light (or dark) shade of the letters.
const fillTint = 0.3

// The logo modes of the appearance setting "logo".
const (
	LogoText      = "text"      // the application name as text
	LogoOriginal  = "original"  // the logo's own colours, outlined on a clashing bar
	LogoAutocolor = "autocolor" // the logo's hue, made lighter or darker to stand out
	LogoTheme     = "theme"     // the theme's StatusLogo and StatusLogoFill colours
)

// The status bar sizes of the appearance setting "status_bar_size": the
// fewest rows the status bar takes.
const (
	StatusBarSmall  = "small"  // one row when it fits
	StatusBarMedium = "medium" // the wrapped layout's two rows
	StatusBarLarge  = "large"  // the titled layout's three rows
)

// logoArtGen numbers each LogoArt, so a new one is a new picture to the terminal.
var logoArtGen atomic.Int64

// LogoArt is a logo prepared for the header at its size on screen, so the
// terminal draws it pixel for pixel. It leaves room for the outline on every
// side, so it keeps one size with or without it.
type LogoArt struct {
	base     *image.NRGBA
	cover    []float32  // outline coverage per pixel, 0 to 1
	fillPart []float32  // how much of each pixel is the fill of the "2", 0 to 1
	letter   color.RGBA // the average colour of the coloured letters
	fill     color.RGBA // the average colour of the fill of the "2"
	gen      int64
	cache    map[color.RGBA]*image.NRGBA    // outlined pictures by outline colour
	recolour map[[2]color.RGBA]*image.NRGBA // recoloured pictures by letter and fill colour
}

// NewLogoArt prepares img to be drawn one row tall in cells of cellW×cellH
// pixels, with room for a one-pixel outline (two from 40-pixel cells up). The
// outline is added at screen size, so shrinking the picture can't blend it
// into the letters.
func NewLogoArt(img image.Image, cellW, cellH int) *LogoArt {
	return newLogoArt(img, cellW, cellH, 0, 1)
}

// NewIconArt is NewLogoArt for a picture exactly cols cells wide, centred,
// and shrunk when it is wider.
func NewIconArt(img image.Image, cellW, cellH, cols int) *LogoArt {
	return newLogoArt(img, cellW, cellH, cols, 1)
}

// NewTallIconArt is NewIconArt for a picture rows cells tall.
func NewTallIconArt(img image.Image, cellW, cellH, cols, rows int) *LogoArt {
	return newLogoArt(img, cellW, cellH, cols, rows)
}

// newLogoArt prepares img as NewLogoArt does, fixedCols cells wide when not
// 0, and rows cells tall.
func newLogoArt(img image.Image, cellW, cellH, fixedCols, rows int) *LogoArt {
	cellW, cellH, pad, vpad := logoCell(cellW, cellH)
	src := img.Bounds()
	h := rows*cellH - 2*vpad
	w := (src.Dx()*h + src.Dy()/2) / src.Dy()
	// Whole cells wide, so the terminal doesn't scale the picture.
	cols := (w + 2*pad + cellW - 1) / cellW
	if fixedCols > 0 {
		cols = fixedCols
		if maxW := cols*cellW - 2*pad; w > maxW {
			h = (h*maxW + w/2) / w
			w = maxW
		}
	}

	return drawLogoArt(img, cols*cellW, rows*cellH, w, h, (rows*cellH-h)/2, pad)
}

// logoCell returns the cell size, cellW×cellH pixels or 10×20 when unknown,
// and the margins a picture keeps beside and above and below it in its
// cells: room for its outline, and to keep it inside its rows.
func logoCell(cellW, cellH int) (w, h, pad, vpad int) {
	if cellW < 2 || cellH < 6 {
		cellW, cellH = 10, 20
	}
	pad = max(1, cellH/40)
	return cellW, cellH, pad, max(pad, cellH/8)
}

// drawLogoArt prepares img drawn w×h pixels, centred across a picture
// boxW×boxH and y0 from its top, with an outline pad pixels wide.
func drawLogoArt(img image.Image, boxW, boxH, w, h, y0, pad int) *LogoArt {
	a := &LogoArt{
		base:     image.NewNRGBA(image.Rect(0, 0, boxW, boxH)),
		gen:      logoArtGen.Add(1),
		cache:    map[color.RGBA]*image.NRGBA{},
		recolour: map[[2]color.RGBA]*image.NRGBA{},
	}
	x0 := (boxW - w) / 2
	xdraw.CatmullRom.Scale(a.base, image.Rect(x0, y0, x0+w, y0+h), img, img.Bounds(), draw.Src, nil)
	a.letter, a.fill = logoColours(img)
	a.cover = outlineCover(a.base, float64(pad))
	a.fillPart = fillParts(a.base)
	return a
}

// MaxTitleRows is the most rows the title's picture takes.
const MaxTitleRows = 3

// logoFit is a size of the title's picture: its width and rows in cells,
// and its height in pixels.
type logoFit struct {
	cols, rows, h int
}

// logoFits lists the title picture's sizes, widest first, for a source
// src.Dx()×src.Dy() pixels in cells cellW×cellH: from MaxTitleRows full rows
// tall down to one, each width in cells at its tallest, and again at the
// tallest that takes a row fewer, down to the one-row picture.
func logoFits(src image.Rectangle, cellW, cellH int) []logoFit {
	if src.Dx() <= 0 || src.Dy() <= 0 {
		return nil
	}
	cellW, cellH, pad, vpad := logoCell(cellW, cellH)
	var fits []logoFit
	for h := MaxTitleRows*cellH - 2*vpad; h >= cellH-2*vpad; h-- {
		w := (src.Dx()*h + src.Dy()/2) / src.Dy()
		f := logoFit{cols: (w + 2*pad + cellW - 1) / cellW, rows: (h + 2*vpad + cellH - 1) / cellH, h: h}
		if n := len(fits); n == 0 || fits[n-1].cols != f.cols || fits[n-1].rows != f.rows {
			fits = append(fits, f)
		}
	}
	return fits
}

// newFitLogoArt prepares img drawn as f, top-aligned in its rows, so its
// top edge stays put whatever its size.
func newFitLogoArt(img image.Image, cellW, cellH int, f logoFit) *LogoArt {
	cellW, cellH, pad, vpad := logoCell(cellW, cellH)
	src := img.Bounds()
	w := (src.Dx()*f.h + src.Dy()/2) / src.Dy()
	return drawLogoArt(img, f.cols*cellW, f.rows*cellH, w, f.h, vpad, pad)
}

// Image returns the logo without an outline, which has the size of every
// variant.
func (a *LogoArt) Image() image.Image {
	return a.base
}

// letterBlue is how much bluer than red a pixel is from where it counts as
// all letter: the letters' gradient sits above it, the white fill of the "2"
// near zero, and the soft edge between them in between.
const letterBlue = 80

// logoColours averages the opaque letter pixels and the opaque pixels of the
// fill of the "2".
func logoColours(img image.Image) (letter, fill color.RGBA) {
	var lr, lg, lb, ln, fr, fg, fb, fn int
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			p := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if p.A < 255 {
				continue
			}
			switch blue := int(p.B) - int(p.R); {
			case blue >= letterBlue:
				lr, lg, lb, ln = lr+int(p.R), lg+int(p.G), lb+int(p.B), ln+1
			case blue < 10:
				fr, fg, fb, fn = fr+int(p.R), fg+int(p.G), fb+int(p.B), fn+1
			}
		}
	}
	letter, fill = color.RGBA{0x80, 0x80, 0x80, 0xff}, color.RGBA{0xff, 0xff, 0xff, 0xff}
	if ln > 0 {
		letter = color.RGBA{uint8(lr / ln), uint8(lg / ln), uint8(lb / ln), 0xff}
	}
	if fn > 0 {
		fill = color.RGBA{uint8(fr / fn), uint8(fg / fn), uint8(fb / fn), 0xff}
	}
	return letter, fill
}

// fillParts gives how much of each pixel of img is the fill of the "2"
// rather than letter, from how blue it is.
func fillParts(img *image.NRGBA) []float32 {
	parts := make([]float32, len(img.Pix)/4)
	for i := range parts {
		p := img.Pix[i*4 : i*4+4]
		if p[3] == 0 {
			continue
		}
		blue := float32(int(p[2]) - int(p[0]))
		parts[i] = min(1, max(0, (letterBlue-blue)/letterBlue))
	}
	return parts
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

// forMode returns the logo in mode for a status bar of colour bg, and the
// picture's key. A nil bg is unknown. themeLetters and themeFill are the
// theme's StatusLogo and StatusLogoFill colours, used as they are by
// LogoTheme; nil when the theme leaves them unset, where unset letters fall
// back to LogoAutocolor and an unset fill to a shade of the letters.
func (a *LogoArt) forMode(mode string, bg, themeLetters, themeFill color.Color) (image.Image, string) {
	switch mode {
	case LogoAutocolor:
		return a.recoloured(standOut(a.letter, darkIfUnknown(bg)), nil)
	case LogoTheme:
		if themeLetters == nil {
			return a.recoloured(standOut(a.letter, darkIfUnknown(bg)), nil)
		}
		return a.recoloured(toRGBA(themeLetters), themeFill)
	}
	return a.forBackground(bg)
}

// darkIfUnknown returns bg, or black when bg is unknown, as most terminals
// have a dark background.
func darkIfUnknown(bg color.Color) color.Color {
	if bg == nil {
		return color.Black
	}
	return bg
}

// standOut returns c, or c made lighter or darker, whichever needs the
// smaller change, until it is minRecolourDistance from bg. Hue and chroma are
// kept; when no lightness gets far enough, the farthest one wins.
func standOut(c color.RGBA, bg color.Color) color.RGBA {
	if oklabDistance(c, bg) >= minRecolourDistance {
		return c
	}
	l, ch, h := toOklch(c)
	best, bestDist := c, oklabDistance(c, bg)
	for d := 0.02; d <= 1; d += 0.02 {
		for _, nl := range []float64{l + d, l - d} {
			if nl < 0 || nl > 1 {
				continue
			}
			n := fromOklch(nl, ch, h)
			dist := oklabDistance(n, bg)
			if dist >= minRecolourDistance {
				return n
			}
			if dist > bestDist {
				best, bestDist = n, dist
			}
		}
	}
	return best
}

// recoloured returns the logo with its letters moved to target and the fill
// of the "2" to fill, and the picture's key. Every letter pixel keeps its
// lightness, chroma and hue offsets from the average letter colour, so the
// gradient carries over, and its chroma scales by target's against the
// letters'. A nil fill is a shade of target: the original's lightness gap
// from the letters as far as it fits, on the lighter side like the
// original's white unless less than half the gap fits there, with fillTint
// of target's chroma. Soft edges between the two mix the two new colours.
func (a *LogoArt) recoloured(target color.RGBA, fill color.Color) (image.Image, string) {
	bl, bc, bh := toOklch(a.letter)
	tl, tc, th := toOklch(target)
	var newFill color.RGBA
	if fill != nil {
		newFill = toRGBA(fill)
	} else {
		fl, _, _ := toOklch(a.fill)
		gap := fl - bl
		newFillL := min(0.97, tl+gap)
		if newFillL-tl < gap/2 {
			newFillL = max(0.03, tl-gap)
		}
		newFill = fromOklch(newFillL, tc*fillTint, th)
	}
	key := fmt.Sprintf("ds2-header-logo-%d-c%02x%02x%02x-f%02x%02x%02x", a.gen,
		target.R, target.G, target.B, newFill.R, newFill.G, newFill.B)
	colours := [2]color.RGBA{target, newFill}
	if img, ok := a.recolour[colours]; ok {
		return img, key
	}
	scale := 0.0
	if bc > 1e-6 {
		scale = tc / bc
	}

	img := image.NewNRGBA(a.base.Rect)
	copy(img.Pix, a.base.Pix)
	for i, part := range a.fillPart {
		p := img.Pix[i*4 : i*4+4]
		if p[3] == 0 {
			continue
		}
		letter := target
		if part == 0 {
			l, c, h := toOklch(color.RGBA{p[0], p[1], p[2], 0xff})
			letter = fromOklch(min(1, max(0, tl+l-bl)), c*scale, th+h-bh)
		}
		mix := func(x, y uint8) uint8 {
			return uint8(float32(x)*(1-part) + float32(y)*part + 0.5)
		}
		p[0], p[1], p[2] = mix(letter.R, newFill.R), mix(letter.G, newFill.G), mix(letter.B, newFill.B)
	}
	a.recolour[colours] = img
	return img, key
}

// toRGBA converts c to an opaque color.RGBA.
func toRGBA(c color.Color) color.RGBA {
	r, g, b, _ := c.RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 0xff}
}

// toOklch converts c to OKLCh: lightness, chroma and hue in radians.
func toOklch(c color.Color) (l, ch, h float64) {
	l, a, b := toOklab(c)
	return l, math.Hypot(a, b), math.Atan2(b, a)
}

// fromOklch converts an OKLCh colour to sRGB, lowering its chroma until it
// fits, so the hue and lightness hold.
func fromOklch(l, ch, h float64) color.RGBA {
	if c, ok := oklabToRGB(l, ch*math.Cos(h), ch*math.Sin(h)); ok {
		return c
	}
	lo, hi := 0.0, ch
	for range 12 {
		mid := (lo + hi) / 2
		if _, ok := oklabToRGB(l, mid*math.Cos(h), mid*math.Sin(h)); ok {
			lo = mid
		} else {
			hi = mid
		}
	}
	c, _ := oklabToRGB(l, lo*math.Cos(h), lo*math.Sin(h))
	return c
}

// oklabToRGB converts an OKLab colour to sRGB, clamped, and reports whether
// it was inside the sRGB gamut.
func oklabToRGB(l, a, b float64) (color.RGBA, bool) {
	lc := l + 0.3963377774*a + 0.2158037573*b
	mc := l - 0.1055613458*a - 0.0638541728*b
	sc := l - 0.0894841775*a - 1.2914855480*b
	lc, mc, sc = lc*lc*lc, mc*mc*mc, sc*sc*sc
	r := 4.0767416621*lc - 3.3077115913*mc + 0.2309699292*sc
	g := -1.2684380046*lc + 2.6097574011*mc - 0.3413193965*sc
	bl := -0.0041960863*lc - 0.7034186147*mc + 1.7076147010*sc
	const eps = 1e-4
	ok := r >= -eps && r <= 1+eps && g >= -eps && g <= 1+eps && bl >= -eps && bl <= 1+eps
	enc := func(v float64) uint8 {
		v = min(1, max(0, v))
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		return uint8(v*255 + 0.5)
	}
	return color.RGBA{enc(r), enc(g), enc(bl), 0xff}, ok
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
	cols   int // width of the blank, in cells; 0 shows the name as text
	src    image.Image
	cellW  int
	cellH  int
	fits   []logoFit     // the sizes taller than one row can take, widest first
	built  *logoFitCache // the pictures at those sizes, as shown
	fit    logoFit       // the size shown; zero: the one-row picture
	shown  bool          // the logo fits the header's width, set by ViewString
	rows   int           // the rows it takes, set by ViewString
	x, y   int           // the blank's cell in the header content, set by ViewString
	termBG color.Color   // the terminal's own background, or nil when unknown
}

// logoFitCache keeps the last few pictures shown at a size taller than one
// row, so dragging the width back and forth reuses them.
type logoFitCache struct {
	keys []logoFit
	art  map[logoFit]*LogoArt
}

// logoFitCacheSize is how many sizes logoFitCache keeps.
const logoFitCacheSize = 8

// shownArt returns the logo's picture and width at the size it is shown.
func (l headerLogo) shownArt() (*LogoArt, int) {
	if l.fit.rows <= 1 || l.src == nil || l.built == nil {
		return l.art, l.cols
	}
	c := l.built
	if a := c.art[l.fit]; a != nil {
		return a, l.fit.cols
	}
	if len(c.keys) >= logoFitCacheSize {
		delete(c.art, c.keys[0])
		c.keys = c.keys[1:]
	}
	a := newFitLogoArt(l.src, l.cellW, l.cellH, l.fit)
	c.keys = append(c.keys, l.fit)
	c.art[l.fit] = a
	return a, l.fit.cols
}

// shownCols returns the logo's width at the size it is shown.
func (l headerLogo) shownCols() int {
	if l.fit.rows > 1 {
		return l.fit.cols
	}
	return l.cols
}

// SetIcon shows art in place of the settings icon's text, which it matches
// in width. A nil art keeps the text.
func (m *HeaderModel) SetIcon(art *LogoArt) {
	m.icon = art
}

// SetTallIcon sets the icon's picture TallIconWidth cells wide and
// TallIconRows tall, shown where the icon has rows to itself. A nil art
// keeps the one-row picture there.
func (m *HeaderModel) SetTallIcon(art *LogoArt) {
	m.iconTall = art
}

// SetLargeIcon sets the icon's picture LargeIconWidth cells wide and
// LargeIconRows tall, shown where the titled layout gives it all three rows.
// A nil art keeps the two-row picture there.
func (m *HeaderModel) SetLargeIcon(art *LogoArt) {
	m.iconLarge = art
}

// iconShown reports whether the settings icon is a picture.
func (m *HeaderModel) iconShown() bool {
	return m.icon != nil && ActiveAppearance().Logo != LogoText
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

// SetLogoSource sets the picture the logo is drawn from where the layout
// gives it more than one row, in cells cellW×cellH pixels: it grows into
// them a column at a time, top-aligned. A nil img keeps it one row tall.
func (m *HeaderModel) SetLogoSource(img image.Image, cellW, cellH int) {
	m.logo.src, m.logo.cellW, m.logo.cellH = img, cellW, cellH
	m.logo.fits, m.logo.built, m.logo.fit = nil, nil, logoFit{}
	if img == nil {
		return
	}
	for _, f := range logoFits(img.Bounds(), cellW, cellH) {
		if f.rows > 1 {
			m.logo.fits = append(m.logo.fits, f)
		}
	}
	m.logo.built = &logoFitCache{art: map[logoFit]*LogoArt{}}
}

// Pictures returns the header's logo, its width in cells, and the settings
// icon, each nil when the terminal draws it as text.
func (m *HeaderModel) Pictures() (logo *LogoArt, logoCols int, icon *LogoArt) {
	return m.logo.art, m.logo.cols, m.icon
}

// TerminalBackground returns the terminal's own background, or nil when
// unknown.
func (m *HeaderModel) TerminalBackground() color.Color {
	return m.logo.termBG
}

// LogoPicture returns art as a status bar of colour bg shows it in logo
// mode; letters and fill are the theme's StatusLogo colours, used by
// LogoTheme, nil when unset.
func LogoPicture(art *LogoArt, mode string, bg, letters, fill color.Color) (image.Image, string) {
	return art.forMode(mode, bg, letters, fill)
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
	art, cols := l.shownArt()
	img, key := m.logoPicture(art, m.logoBackground())
	// The header content starts one cell in, after the left border.
	return tea.Image{Image: img, Key: key, X: 1 + l.x, Y: l.y, Width: cols, Height: max(l.rows, 1)}, true
}

// HeaderIcon returns the header's settings icon placed on screen, or false
// when the header shows it as text. Valid after the header has rendered.
func (m *BackdropModel) HeaderIcon() (tea.Image, bool) {
	if m.Header == nil || !m.Header.iconShown() {
		return tea.Image{}, false
	}
	h := m.Header
	art := h.icon
	switch h.iconRows() {
	case LargeIconRows:
		art = h.iconLarge
	case TallIconRows:
		art = h.iconTall
	}
	img, key := m.logoPicture(art, m.logoBackground())
	// After the left border and the spinner's column, from the icon's top row.
	return tea.Image{Image: img, Key: key, X: 2, Y: h.iconTop(), Width: h.iconCols(), Height: h.iconRows()}, true
}

// logoPicture returns art in the logo mode for a status bar of colour bg.
func (m *BackdropModel) logoPicture(art *LogoArt, bg color.Color) (image.Image, string) {
	var letters, fill color.Color
	mode := ActiveAppearance().Logo
	if mode == LogoTheme {
		letters, fill = m.themeColour("StatusLogo"), m.themeColour("StatusLogoFill")
	}
	return art.forMode(mode, bg, letters, fill)
}

// logoBackground returns the status bar's colour behind the pictures, or the
// terminal's own when the theme leaves it unset.
func (m *BackdropModel) logoBackground() color.Color {
	// Rendered colours may be tint placeholders, filled in only once the frame is done.
	bg := console.ResolveSessionColor(GetStyles().StatusBar.GetBackground(), m.Header.ConnType)
	if _, unset := bg.(lipgloss.NoColor); unset {
		return m.Header.logo.termBG
	}
	return bg
}

// themeColour returns the foreground colour of the theme tag, resolved for
// the header's session, or nil when the theme leaves it unset.
func (m *BackdropModel) themeColour(tag string) color.Color {
	c := console.ResolveSessionColor(SemanticRawStyle(tag).GetForeground(), m.Header.ConnType)
	if _, unset := c.(lipgloss.NoColor); unset || c == nil {
		return nil
	}
	return c
}
