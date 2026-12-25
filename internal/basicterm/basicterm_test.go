package basicterm

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// as makes this process's own terminal a k for the length of a test.
func as(t *testing.T, k Kind, font string) {
	t.Helper()
	before := own.Load()
	t.Cleanup(func() { own.Store(before) })
	now := terminal{kind: k}
	if font != "" {
		now.font = map[rune]bool{}
		for _, r := range font {
			now.font[r] = true
		}
	}
	own.Store(&now)
}

func TestConvert(t *testing.T) {
	as(t, Vncterm, "")
	tests := []struct{ name, in, want string }{
		{"text", "plain ╭─╮", "plain ╭─╮"},
		{"known", "\x1b[H\x1b[2J\x1b[5;7H\x1b[3X\x1b(B\x1b7\x1b8", "\x1b[H\x1b[2J\x1b[5;7H\x1b[3X\x1b(B\x1b7\x1b8"},
		{"hyperlink", "\x1b]8;id=1;https://x.org\x1b\\link\x1b]8;;\x07", "link"},
		{"title", "\x1b]2;title\x07a", "a"},
		{"kitty image", "a\x1b_Gi=31,a=q;AAAA\x1b\\b", "ab"},
		{"sixel", "a\x1bPq#0~~\x1b\\b", "ab"},
		{"prefixed", "\x1b[>4;2ma\x1b[>1ub\x1b[=1;1uc\x1b[<ud\x1b[>q", "abcd"},
		{"intermediate", "\x1b[?2026$pa\x1b[2 qb\x1b[!pc", "abc"},
		{"private", "\x1b[?5Wa\x1b[?ub", "ab"},
		{"unknown", "\x1b[Za\x1b[3Ib\x1b[16tc\x1b[cd\x1b[6ne\x1b=f\x1bcg", "abcdefg"},
		{"modes", "\x1b[?25l\x1b[?1049h", "\x1b[?25l\x1b[?1049h"},
		{"mouse on", "\x1b[?1002h\x1b[?1006h", "\x1b[?1002;1000h\x1b[?1006h"},
		{"mouse off", "\x1b[?1003;1006l\x1b[?1000l", "\x1b[?1003;1006;1000l\x1b[?1000l"},
		{"unfinished string", "\x1b]8;;x\x1b[Ha", "\x1b[Ha"},
		{"unfinished CSI", "\x1b[12\x1b[Ha\x1b[1\nb", "\x1b[Ha\nb"},
		{"escape twice", "\x1b\x1b[H", "\x1b[H"},
		{"icon beyond 16 bits", "a🖥b", "a b"},
		{"wide icon beyond 16 bits", "a🚀b", "a  b"},
		{"tab", "a\tb", "a\tb"},
	}
	for _, tt := range tests {
		if got := Convert(tt.in); got != tt.want {
			t.Errorf("%s: Convert(%q) = %q; want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestStyles(t *testing.T) {
	as(t, Vncterm, "")
	tests := []struct{ name, in, want string }{
		{"basic", "\x1b[31;44m", "\x1b[0;31;44m"},
		{"reset", "\x1b[m", "\x1b[0m"},
		{"attributes", "\x1b[1;4;5;8m", "\x1b[0;1;4;5;8m"},
		{"dim, italic and struck are left out", "\x1b[2;3;9;32m", "\x1b[0;32m"},
		{"dim black on a color", "\x1b[2;30;46m", "\x1b[0;30;46m"},
		{"bright text", "\x1b[94m", "\x1b[0;1;34m"},
		{"bright background", "\x1b[30;106m", "\x1b[0;30;46m"},
		{"reversed", "\x1b[7m", "\x1b[0;30;47m"},
		{"reversed bright text", "\x1b[7;96;40m", "\x1b[0;30;46m"},
		{"bold black", "\x1b[1;30;46m", "\x1b[0;30;46m"},
		{"white on bright white", "\x1b[37;107m", "\x1b[0;30;47m"},
		{"black on dark gray", "\x1b[30;100m", "\x1b[0;1m"},
		{"the same color stays hidden", "\x1b[31;41m", "\x1b[0;31;41m"},
		{"256 colors", "\x1b[38;5;196;48;5;4m", "\x1b[0;1;31;44m"},
		{"true color", "\x1b[38;2;0;205;205;1m", "\x1b[0;1;36m"},
		{"true color with colons", "\x1b[48:2::205:0:0m", "\x1b[0;41m"},
		{"curly underline", "\x1b[4:3;58;5;9;32m", "\x1b[0;4;32m"},
		{"no underline", "\x1b[4m\x1b[4:0m", "\x1b[0;4m\x1b[0m"},
		{"incomplete color", "\x1b[38m\x1b[48;2m", "\x1b[0m\x1b[0m"},
		{"kept until reset", "\x1b[33m\x1b[1m\x1b[39;22m", "\x1b[0;33m\x1b[0;1;33m\x1b[0m"},
	}
	for _, tt := range tests {
		if got := Convert(tt.in); got != tt.want {
			t.Errorf("%s: Convert(%q) = %q; want %q", tt.name, tt.in, got, tt.want)
		}
		if got := Convert(tt.want); got != tt.want {
			t.Errorf("%s: converted again, %q became %q", tt.name, tt.want, got)
		}
	}
}

// Wherever a write ends, what comes out is the same.
func TestSplitWrites(t *testing.T) {
	in := "a\x1b[93m╭🚀\t\x1b]8;;x\x1b\\b\x1b_Gq\x1b\\\x1b[?1002h\x1b(B\x1b[H"
	raw := filter{raw: true}
	want := string(raw.convert([]byte(in)))
	for i := 1; i < len(in); i++ {
		f := filter{raw: true}
		got := string(f.convert([]byte(in[:i]))) + string(f.convert([]byte(in[i:])))
		if got != want {
			t.Errorf("split at %d: %q; want %q", i, got, want)
		}
	}
}

// Tabs move on a screen without the wrap that vncterm has at its end.
func TestTabs(t *testing.T) {
	tests := []struct{ in, want string }{
		{"\t", "\x1b[8C"},
		{"abc\t", "abc\x1b[5C"},
		{"\x1b[4;91H\t", "\x1b[4;91H\x1b[6C"},
		{"\x1b[91G\x1b[2D\t", "\x1b[91G\x1b[2D\x1b[8C"},
		{"\x1b[91G\r\x1b[C\t", "\x1b[91G\r\x1b[C\x1b[7C"},
		{"╭🚀\b\t", "╭  \b\x1b[6C"},
		{"\x1b[4G\x1b7\x1b[H\x1b8\t", "\x1b[4G\x1b7\x1b[H\x1b8\x1b[5C"},
	}
	for _, tt := range tests {
		f := filter{raw: true}
		if got := string(f.convert([]byte(tt.in))); got != tt.want {
			t.Errorf("%q became %q; want %q", tt.in, got, tt.want)
		}
	}
}

func TestWriters(t *testing.T) {
	const in, out = "\x1b[91mred\x1b]8;;x\x07", "\x1b[0;1;31mred"
	for _, tt := range []struct {
		kind Kind
		want string
	}{{None, in}, {Vncterm, out}} {
		as(t, tt.kind, "")
		var b strings.Builder
		if n, err := (Lines{&b}).Write([]byte(in)); n != len(in) || err != nil || b.String() != tt.want {
			t.Errorf("Lines, %q: %d, %v, %q; want %q", tt.kind, n, err, b.String(), tt.want)
		}
	}

	path := filepath.Join(t.TempDir(), "out")
	to, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	f := NewFile(to)
	if f.Fd() != to.Fd() {
		t.Error("File has another descriptor")
	}
	if n, err := f.Write([]byte(in)); n != len(in) || err != nil {
		t.Errorf("File: %d, %v", n, err)
	}
	if err := f.Close(); err != nil {
		t.Error(err)
	}
	if got, _ := os.ReadFile(path); string(got) != out {
		t.Errorf("File wrote %q; want %q", got, out)
	}
}

// A character that the font has stays, and one that it hasn't becomes the best
// that it has.
func TestGlyphs(t *testing.T) {
	const box = "─│┌┐└┘├┤━┃┏┓┗┛▴▾◂▸•«»↑√¯░▒█"
	tests := []struct{ name, font, in, want string }{
		{"logo", box, "┏▁▁┓┗▔▔┛", "┏__┓┗¯¯┛"},
		{"shadow", box, "┃▓▓", "┃▒▒"},
		{"half blocks", box, "▀▄", "▒▒"},
		{"cursor", box, "❮Update❯", "«Update»"},
		{"widgets", box, "[↺] [□] [▥] [▤]", "[R] [+] [|] [-]"},
		{"keys", box, "⌃⇧x", "^↑x"},
		{"check mark", box, "[✓]", "[√]"},
		{"arrow corners", box, "◢━◣◥━◤", "┌━┐└━┘"},
		{"spinners", box, "⣷⣯⣟⡿⢿ ⠋⠙⠹⠸⠼ ⣀", `|/-\| |/-\| ▒`},
		{"no width", box, "a\u2060b", "ab"},
		{"no substitute", box, "日", "日"},
		{"only ASCII", "x", "┏━┓❮✓❯▓•", "+-+<x>#*"},
		{"font not known", "", "┏━▴❮✓❯▓\u2060é", "┏━▴«√»▒\u2060é"},
	}
	for _, tt := range tests {
		as(t, LinuxConsole, tt.font)
		if got := Convert(tt.in); got != tt.want {
			t.Errorf("%s: %q became %q; want %q", tt.name, tt.in, got, tt.want)
		}
	}
	as(t, Vncterm, "")
	if got := Convert("❮▓❯"); got != "❮▓❯" {
		t.Errorf("vncterm: got %q", got)
	}
}

func TestLinuxConsole(t *testing.T) {
	as(t, LinuxConsole, "")
	tests := []struct{ name, in, want string }{
		{"bright, then not", "\x1b[97;104ma\x1b[30;106mb", "\x1b[0;1;44ma\x1b[0;30;46mb"},
		{"underlined", "\x1b[4;31ma", "\x1b[0;31ma"},
		{"shadow", "\x1b[2;30;107m▓", "\x1b[0;1;30;47m▒"},
		{"mouse", "\x1b[?1002;1006h", "\x1b[?1002;1006;1000h"},
	}
	for _, tt := range tests {
		if got := Convert(tt.in); got != tt.want {
			t.Errorf("%s: Convert(%q) = %q; want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestEnviron(t *testing.T) {
	got := Environ([]string{"TERM=xterm", "HOME=/root", "COLORTERM=truecolor"})
	if want := []string{"HOME=/root", "COLORTERM=truecolor", "TERM=linux"}; !slices.Equal(got, want) {
		t.Errorf("Environ = %q; want %q", got, want)
	}
}
