package classic

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/version"
)

// TestHeaderFocusOrder checks the status bar's stops run left to right,
// from the System Menu icon, and stay put at either end.
func TestHeaderFocusOrder(t *testing.T) {
	want := []HeaderFocus{HeaderFocusSettings, HeaderFocusHostname, HeaderFocusFlags, HeaderFocusTitle, HeaderFocusApp, HeaderFocusTmpl}
	if got := FirstHeaderFocus(); got != want[0] {
		t.Fatalf("first stop %v; want %v", got, want[0])
	}
	f := FirstHeaderFocus()
	for i := 1; i < len(want); i++ {
		if f = NextHeaderFocus(f, 1); f != want[i] {
			t.Fatalf("stop %d is %v; want %v", i, f, want[i])
		}
	}
	if NextHeaderFocus(f, 1) != f {
		t.Error("moved past the last stop")
	}
	if NextHeaderFocus(want[0], -1) != want[0] {
		t.Error("moved before the first stop")
	}
	if NextHeaderFocus(HeaderFocusNone, 1) != want[0] {
		t.Error("from no focus, not the first stop")
	}
}

// TestHeaderFocusBrackets checks the icon, hostname and title show menu brackets
// in their own columns while focused, moving nothing.
func TestHeaderFocusBrackets(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	cfg := currentConfig
	cfg.Appearance.Local.MenuBrackets = true
	cfg.Appearance.Local.Logo = LogoText
	InitStyles(cfg)
	open, closeCh := bracketGlyphs(GetActiveContext())

	h := NewHeaderModel()
	h.SetWidth(120)
	before := ansi.Strip(h.ViewString())
	for _, c := range []struct {
		focus HeaderFocus
		want  string
	}{
		{HeaderFocusSettings, open + "["},
		{HeaderFocusHostname, open + h.hostname + closeCh},
		{HeaderFocusTitle, open + version.ApplicationName + closeCh},
	} {
		h.SetFocus(c.focus)
		got := ansi.Strip(h.ViewString())
		if !strings.Contains(got, c.want) {
			t.Errorf("focus %v: no %q in:\n%s", c.focus, c.want, got)
		}
		if ansi.StringWidth(got) != ansi.StringWidth(before) {
			t.Errorf("focus %v: header %d wide; %d unfocused", c.focus, ansi.StringWidth(got), ansi.StringWidth(before))
		}
		if strings.Index(got, version.ApplicationName) != strings.Index(before, version.ApplicationName) {
			t.Errorf("focus %v: the title moved:\n%s\n%s", c.focus, before, got)
		}
	}
}

// TestHeaderSpinBesideFocus checks the hostname and the flags, side by
// side, each draw their own spinner while the other has focus.
func TestHeaderSpinBesideFocus(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	cfg := currentConfig
	cfg.Appearance.Local.MenuBrackets = true
	InitStyles(cfg)
	spinnersOn(t)
	open, closeCh := bracketGlyphs(GetActiveContext())
	for _, c := range []struct{ focus, spin HeaderFocus }{
		{HeaderFocusHostname, HeaderFocusFlags},
		{HeaderFocusFlags, HeaderFocusHostname},
	} {
		h := NewHeaderModel()
		h.SetWidth(120)
		h.SetFocus(c.focus)
		h.StartProcessing(c.spin)
		h.BindProcessing()
		l, r := console.TitleSpinnerFrames(h.spinnerFrame, GetStyles().LineCharacters)
		got := ansi.Strip(h.renderLeft())
		host := open + h.hostname + closeCh
		if c.spin == HeaderFocusHostname {
			host = l + h.hostname + r
		}
		flags := open + "||" + closeCh
		if c.spin == HeaderFocusFlags {
			flags = l + "||" + r
		}
		if !strings.Contains(got, host+flags) {
			t.Errorf("%v focused, %v spinning: %q; want %q", c.focus, c.spin, got, host+flags)
		}
	}
}
