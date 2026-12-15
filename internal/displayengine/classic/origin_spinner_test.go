package classic

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/console"
)

// spinnersOn turns spinners on for the active connection type for the
// test, restoring its display settings afterwards.
func spinnersOn(t *testing.T) {
	t.Helper()
	ct := console.ActiveConnType()
	was := console.DisplayFor(ct)
	on := was
	on.Spinner, on.SpinnerSpeed = true, 100
	console.SetConnTypeDisplay(ct, on)
	t.Cleanup(func() { console.SetConnTypeDisplay(ct, was) })
}

// TestFlowProcessingSpinner checks a processing flow item shows the
// spinner in its menu bracket slots without changing any row's width.
func TestFlowProcessingSpinner(t *testing.T) {
	spinnersOn(t)
	m := NewMenuModel("opts", "", "", []MenuItem{
		{Tag: "Borders", IsCheckbox: true, Checked: true, Selectable: true},
		{Tag: "Radio Brackets", Desc: "(Always)", Selectable: true},
		{Tag: "Shadows", IsCheckbox: true, Selectable: true},
	})
	m.SetFlowMode(true)
	before := ansi.Strip(m.renderFlowContent(60))
	m.processingItemIdx = 1
	m.titleSpinner.Start()
	after := ansi.Strip(m.renderFlowContent(60))
	l, r := m.titleSpinner.Indicators()
	if !strings.Contains(after, l+"Radio Brackets (Always)"+r) {
		t.Errorf("no spinner around the processing item:\n%s", after)
	}
	bl, al := strings.Split(before, "\n"), strings.Split(after, "\n")
	if len(bl) != len(al) {
		t.Fatalf("rows %d before, %d after", len(bl), len(al))
	}
	for i := range bl {
		if ansi.StringWidth(bl[i]) != ansi.StringWidth(al[i]) {
			t.Errorf("row %d width %d before, %d after", i, ansi.StringWidth(bl[i]), ansi.StringWidth(al[i]))
		}
	}
}

// TestHeaderProcessingBrackets checks a processing header item spins only
// once its dialog is bound: a version gets the spinner's frames in its
// bracket columns (same width), the flags in the space either
// side, and an unbound mark expires.
func TestHeaderProcessingBrackets(t *testing.T) {
	spinnersOn(t)
	h := NewHeaderModel()
	h.SetWidth(120)
	before := ansi.Strip(h.ViewString())
	h.StartProcessing(HeaderFocusApp)
	if ansi.Strip(h.ViewString()) != before {
		t.Error("an unbound item spins")
	}
	h.BindProcessing()
	after := ansi.Strip(h.ViewString())
	l, r := console.TitleSpinnerFrames(h.spinnerFrame, GetStyles().LineCharacters)
	if !strings.Contains(after, l+"A:[v") || !strings.Contains(after, "]"+r) {
		t.Errorf("no spinner around the app version:\n%s", after)
	}
	if ansi.StringWidth(before) != ansi.StringWidth(after) {
		t.Errorf("header width %d before, %d after", ansi.StringWidth(before), ansi.StringWidth(after))
	}
	h.StopProcessing()
	if ansi.Strip(h.ViewString()) != before {
		t.Error("the brackets didn't come back after StopProcessing")
	}

	h.StartProcessing(HeaderFocusFlags)
	h.BindProcessing()
	l, r = console.TitleSpinnerFrames(h.spinnerFrame, GetStyles().LineCharacters)
	if got := ansi.Strip(h.renderLeft()); !strings.Contains(got, l+"||"+r) {
		t.Errorf("flags %q; want a spinner either side of ||", got)
	}
	// The left spinner takes the flags' own column, after the hostname's,
	// so the flags don't move; the right one only adds the column after them.
	h.StopProcessing()
	plainBefore := []rune(ansi.Strip(h.renderLeft()))
	h.StartProcessing(HeaderFocusFlags)
	h.BindProcessing()
	plainAfter := []rune(ansi.Strip(h.renderLeft()))
	host := settingsAreaWidth + 2 + len([]rune(h.hostname))
	if plainBefore[host+1] != ' ' || plainAfter[host] != ' ' || string(plainAfter[host+1]) != l || len(plainAfter) != len(plainBefore)+1 {
		t.Errorf("flags %q -> %q; want the left spinner in the flags' column, after the hostname's", string(plainBefore), string(plainAfter))
	}
	h.StopProcessing()

	h.StartProcessing(HeaderFocusTmpl)
	if !h.ExpirePending(time.Now().Add(2*pendingTimeout)) || h.ProcessingPending() {
		t.Error("an unbound mark didn't expire")
	}
}

// TestHostnameSpinsAndHelps checks the hostname has its own help in every
// connection, and spins in the spaces either side of it without moving it
// or the flags.
func TestHostnameSpinsAndHelps(t *testing.T) {
	spinnersOn(t)
	for _, conn := range []string{"local", "ssh", "web"} {
		h := NewHeaderModel()
		h.ConnType = conn
		h.SetWidth(120)
		var host *HitRegion
		for _, r := range h.GetHitRegions(0, 0) {
			if r.ID == IDHeaderHostname {
				host = &r
			}
		}
		if host == nil || host.Help == nil || host.Help.ItemTitle != "Hostname" || host.Spin == nil {
			t.Fatalf("%s: hostname region %+v; want one with its own help that spins", conn, host)
		}
		before := []rune(ansi.Strip(h.renderLeft()))
		host.Spin()
		h.BindProcessing()
		after := []rune(ansi.Strip(h.renderLeft()))
		l, r := console.TitleSpinnerFrames(h.spinnerFrame, GetStyles().LineCharacters)
		at := host.X
		end := at + len([]rune(h.hostname))
		if len(after) != len(before) || string(after[at:end]) != h.hostname || string(after[at-1]) != l || string(after[end]) != r {
			t.Errorf("%s: %q -> %q; want the spinner either side of the hostname, nothing moved", conn, string(before), string(after))
		}
		h.StopProcessing()
	}
}
