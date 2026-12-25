package basicterm

import (
	"bytes"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/strutil"
)

const (
	esc = 0x1b
	bel = 0x07
	bs  = 0x08
	// tabWidth is the distance between the tab stops.
	tabWidth = 8
	// wideRune is the first character neither terminal can show.
	wideRune = 0x10000
)

// knownCSI are the final characters of the CSI sequences vncterm knows,
// without a prefix or intermediate characters.
const knownCSI = "@ABCDGHJKLMPSTX`adefhlmrsu"

// filter converts a stream of output. A sequence or character that is split
// between two writes is held back until it's complete.
type filter struct {
	terminal
	// raw is set for a terminal in raw mode, where tabs only move the cursor.
	raw   bool
	held  []byte
	style style
	// col is the column of the cursor, and saved the one that was saved last.
	col, saved int
}

func (f *filter) convert(p []byte) []byte {
	in := append(f.held, p...)
	f.held = nil
	var out bytes.Buffer
	for len(in) > 0 {
		if in[0] == esc {
			n := sequence(in)
			if n == 0 {
				break
			}
			f.escape(&out, in[:n])
			in = in[n:]
			continue
		}
		if !utf8.FullRune(in) {
			break
		}
		r, n := utf8.DecodeRune(in)
		f.char(&out, r, in[:n])
		in = in[n:]
	}
	f.held = bytes.Clone(in)
	return out.Bytes()
}

// sequence returns the length of the escape sequence at the start of b, or 0
// if it isn't complete. A control character ends it early, as does another
// sequence.
func sequence(b []byte) int {
	if len(b) < 2 {
		return 0
	}
	// Where the final character may be, and the first one that can be it.
	from, final := 1, byte(0x30)
	switch b[1] {
	case '[':
		from, final = 2, 0x40
	case ']', 'P', '_', '^', 'X':
		for i := 2; i < len(b); i++ {
			switch {
			case b[i] == bel && b[1] == ']':
				return i + 1
			case b[i] == esc && i+1 == len(b):
				return 0
			case b[i] == esc && b[i+1] == '\\':
				return i + 2
			case b[i] == esc:
				return i
			}
		}
		return 0
	}
	for i := from; i < len(b); i++ {
		if b[i] < 0x20 {
			return i
		}
		if b[i] >= final {
			return i + 1
		}
	}
	return 0
}

func (f *filter) escape(out *bytes.Buffer, seq []byte) {
	if len(seq) < 2 {
		return
	}
	switch seq[1] {
	case '[':
		f.csi(out, seq)
	case '7':
		f.saved = f.col
		out.Write(seq)
	case '8':
		f.col = f.saved
		out.Write(seq)
	case 'M', '(', ')', '%':
		out.Write(seq)
	}
}

func (f *filter) csi(out *bytes.Buffer, seq []byte) {
	if len(seq) < 3 {
		return
	}
	params, final := string(seq[2:len(seq)-1]), seq[len(seq)-1]
	modes, private := strings.CutPrefix(params, "?")
	switch {
	case strings.Trim(modes, "0123456789;:") != "":
		return
	case private:
		if final == 'h' || final == 'l' {
			out.WriteString("\x1b[?" + mouseModes(modes) + string(final))
		}
		return
	case final == 'm':
		f.style.apply(params)
		out.WriteString(f.style.sequence(f.kind))
		return
	case !strings.ContainsRune(knownCSI, rune(final)):
		return
	}
	first, second, _ := strings.Cut(params, ";")
	n, _ := strconv.Atoi(first)
	switch final {
	case 'C', 'a':
		f.col += max(n, 1)
	case 'D':
		f.col = max(f.col-max(n, 1), 0)
	case 'G', '`':
		f.col = max(n-1, 0)
	case 'H', 'f':
		n, _ = strconv.Atoi(second)
		f.col = max(n-1, 0)
	case 'r':
		f.col = 0
	case 's':
		f.saved = f.col
	case 'u':
		f.col = f.saved
	}
	out.Write(seq)
}

// mouseModes adds mode 1000, the only one that clicks are reported in, to those
// that stand for more than clicks.
func mouseModes(modes string) string {
	list := strings.Split(modes, ";")
	if !slices.Contains(list, "1000") && (slices.Contains(list, "1002") || slices.Contains(list, "1003")) {
		list = append(list, "1000")
	}
	return strings.Join(list, ";")
}

func (f *filter) char(out *bytes.Buffer, r rune, b []byte) {
	switch {
	case r == '\r':
		f.col = 0
	case r == bs:
		f.col = max(f.col-1, 0)
	case r == '\t' && f.raw:
		// vncterm goes to the next line with one that reaches the last column.
		n := tabWidth - f.col%tabWidth
		f.col += n
		out.WriteString(ansi.CursorForward(n))
		return
	case r >= wideRune:
		// Left out, it would move the rest of the line.
		w := ansi.StringWidthWc(string(r))
		f.col += w
		out.WriteString(strutil.Repeat(" ", w))
		return
	case r >= ' ':
		w := ansi.StringWidthWc(string(r))
		f.col += w
		if r > '~' && f.kind == LinuxConsole {
			if w > 0 || f.shows(r) {
				out.WriteRune(f.glyph(r))
			}
			return
		}
	}
	out.Write(b)
}

// style is what text is drawn with. The colors are 1 more than their numbers,
// 0 to 15, or 0 for the terminal's own.
type style struct {
	fg, bg                                   int
	bold, dim, underline, blink, rev, hidden bool
}

// apply changes s as the parameters of an SGR sequence say.
func (s *style) apply(params string) {
	list := strings.Split(params, ";")
	for i := 0; i < len(list); i++ {
		code, sub, hasSub := strings.Cut(list[i], ":")
		n, _ := strconv.Atoi(code)
		switch {
		case n == 0:
			*s = style{}
		case n == 1:
			s.bold = true
		case n == 2:
			s.dim = true
		case n == 4:
			s.underline = !hasSub || sub != "0"
		case n == 5 || n == 6:
			s.blink = true
		case n == 7:
			s.rev = true
		case n == 8:
			s.hidden = true
		case n == 21:
			s.underline = true
		case n == 22:
			s.bold, s.dim = false, false
		case n == 24:
			s.underline = false
		case n == 25:
			s.blink = false
		case n == 27:
			s.rev = false
		case n == 28:
			s.hidden = false
		case n >= 30 && n <= 37:
			s.fg = 1 + n - 30
		case n == 39:
			s.fg = 0
		case n >= 40 && n <= 47:
			s.bg = 1 + n - 40
		case n == 49:
			s.bg = 0
		case n >= 90 && n <= 97:
			s.fg = 1 + n - 90 + 8
		case n >= 100 && n <= 107:
			s.bg = 1 + n - 100 + 8
		case n == 38 || n == 48 || n == 58:
			var spec []string
			if hasSub {
				spec = strings.Split(sub, ":")
			} else {
				spec = list[i+1:]
			}
			c, used := extended(spec)
			if !hasSub {
				i += used
			}
			switch n {
			case 38:
				s.fg = c
			case 48:
				s.bg = c
			}
		}
	}
}

// extended returns the color that the parameters after a 38 or 48 stand for,
// as in style, and how many of them that takes.
func extended(p []string) (c, used int) {
	at := func(i int) uint8 {
		if i >= len(p) {
			return 0
		}
		n, _ := strconv.Atoi(p[i])
		return uint8(n)
	}
	switch at(0) {
	case 5:
		return 1 + int(ansi.Convert16(ansi.IndexedColor(at(1)))), 2
	case 2:
		i := 1
		if len(p) > 4 && p[1] == "" {
			// 2::r:g:b, with an empty color space.
			i = 2
		}
		return 1 + int(ansi.Convert16(color.RGBA{R: at(i), G: at(i + 1), B: at(i + 2), A: 0xff})), 4
	}
	return 0, 1
}

// The colors of the terminal's own text and background.
const (
	black = 0
	white = 7
)

// sequence returns the escape sequence that sets all of s on a k.
func (s style) sequence(k Kind) string {
	fg, bg, bold := white, black, s.bold
	if s.fg > 0 {
		fg = s.fg - 1
	}
	if s.bg > 0 {
		bg = s.bg - 1
	}
	if s.rev {
		// Its own reversing would make the background's shade the text's.
		fg, bg = bg, fg
	}
	differ := fg != bg
	switch {
	case fg >= 8:
		fg, bold = fg-8, true
	case fg == black:
		// Bold black is dark gray, which is hard to read on most colors.
		bold = s.dim && bg&7 == white
	}
	bg &= 7
	// Two shades of a color that are left with the same one.
	if differ && fg == bg && !bold {
		switch bg {
		case 2, 3, 6, white:
			fg = black
		default:
			fg, bold = white, true
		}
	}
	// A Linux console shows underlined text in another color instead.
	underline := s.underline && k != LinuxConsole
	var b strings.Builder
	b.WriteString("\x1b[0")
	for _, a := range []struct {
		on   bool
		code string
	}{{bold, ";1"}, {underline, ";4"}, {s.blink, ";5"}, {s.hidden, ";8"}} {
		if a.on {
			b.WriteString(a.code)
		}
	}
	if fg != white {
		b.WriteString(";3" + strconv.Itoa(fg))
	}
	if bg != black {
		b.WriteString(";4" + strconv.Itoa(bg))
	}
	b.WriteByte('m')
	return b.String()
}
