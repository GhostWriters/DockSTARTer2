package classic

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/console"
)

// headerRows returns the header's rows as plain runes.
func headerRows(h *HeaderModel) [][]rune {
	var rows [][]rune
	for _, line := range strings.Split(ansi.Strip(h.ViewString()), "\n") {
		rows = append(rows, []rune(line))
	}
	return rows
}

// blankRows returns how many rows a click area over columns x to x+w-1
// should span: the first, and each row below that is blank there.
func blankRows(rows [][]rune, x, w int) int {
	n := 1
	for _, row := range rows[1:] {
		for c := x; c < x+w; c++ {
			if c < len(row) && row[c] != ' ' {
				return n
			}
		}
		n++
	}
	return n
}

// TestHeaderSettingsDivider checks, at every width, that the divider after
// the settings icon runs down every row to the bottom border whenever it is
// drawn, and is left off the stacked layout.
func TestHeaderSettingsDivider(t *testing.T) {
	h := NewHeaderModel()
	lineChars := GetStyles().LineCharacters
	div, _ := SettingsDividerChars(lineChars, false)
	layouts := map[int]bool{}
	for width := 140; width >= 20; width-- {
		h.SetWidth(width)
		rows := headerRows(h)
		layouts[len(rows)] = true
		x := h.SettingsDividerX()
		if len(rows) == 4 {
			if x != -1 {
				t.Errorf("width %d: divider at %d on the stacked layout", width, x)
			}
			continue
		}
		if len(rows) == 1 && x != settingsAreaWidth {
			t.Errorf("width %d: divider at %d on one row, want %d", width, x, settingsAreaWidth)
		}
		if x < 0 {
			continue
		}
		for i, row := range rows {
			if x >= len(row) || string(row[x]) != div {
				t.Errorf("width %d row %d: %q, want %q in column %d", width, i, string(row), div, x)
			}
		}
	}
	for _, n := range []int{1, 4} {
		if !layouts[n] {
			t.Errorf("no width gave the %d-row layout", n)
		}
	}
}

// TestHeaderSettingsTee checks the bar's bottom border meets the divider
// with a tee under it, and has none when there is no divider.
func TestHeaderSettingsTee(t *testing.T) {
	lineChars := GetStyles().LineCharacters
	_, tee := SettingsDividerChars(lineChars, false)
	b := NewBackdropModel("")
	for _, width := range []int{142, 22} {
		b.SetSize(width, 40)
		lines := strings.Split(ansi.Strip(b.renderHeader()), "\n")
		bottom := []rune(lines[len(lines)-1])
		x := b.Header.SettingsDividerX()
		got := strings.Count(string(bottom), tee)
		switch {
		case x >= 0 && (got != 1 || string(bottom[1+x]) != tee):
			t.Errorf("width %d: bottom %q, want %q under the divider at %d", width, string(bottom), tee, x)
		case x < 0 && got != 0:
			t.Errorf("width %d: bottom %q has a tee with no divider", width, string(bottom))
		}
	}
}

// TestHeaderSettingsHitRegions checks the icon, hostname and flags click
// areas sit over what they label and reach down through blank rows below.
func TestHeaderSettingsHitRegions(t *testing.T) {
	h := NewHeaderModel()
	for width := 140; width >= 20; width-- {
		h.SetWidth(width)
		rows := headerRows(h)
		byID := map[string]HitRegion{}
		for _, r := range h.GetHitRegions(1, 0) {
			byID[r.ID] = r
		}
		icon, ok := byID[IDHeaderSettings]
		if !ok {
			t.Fatalf("width %d: no settings icon region", width)
		}
		if icon.X != 1 || icon.Width != settingsAreaWidth || icon.Height != blankRows(rows, 0, settingsAreaWidth) {
			t.Errorf("width %d: icon region x %d w %d h %d, want 1, %d, %d", width, icon.X, icon.Width, icon.Height, settingsAreaWidth, blankRows(rows, 0, settingsAreaWidth))
		}
		if got := string(rows[0][1 : 1+SettingsIconWidth]); !strings.HasPrefix(got, "[") || !strings.HasSuffix(got, "]") {
			t.Errorf("width %d: icon region over %q, want the bracketed icon", width, got)
		}
		flags := byID[IDHeaderFlags]
		x := flags.X - 1
		if x >= len(rows[0]) || rows[0][x] != '|' {
			t.Errorf("width %d: flags region at %d over %q", width, x, string(rows[0]))
		}
		// The stacked layout's name row, where a logo picture can be wider
		// than the text, stops every click area at the first row.
		want := blankRows(rows, x, flags.Width)
		if len(rows) == 4 {
			want = 1
		}
		if flags.Height != want {
			t.Errorf("width %d: flags region height %d, want %d", width, flags.Height, want)
		}
	}
}

// TestHeaderSettingsSpinner checks the icon's spinner takes the columns
// either side of it while Options is open, without moving anything.
func TestHeaderSettingsSpinner(t *testing.T) {
	spinnersOn(t)
	h := NewHeaderModel()
	h.SetWidth(140)
	before := ansi.Strip(h.ViewString())
	if h.AdvanceSpinner(time.Now().Add(time.Hour)) {
		t.Error("the spinner turns with Options closed")
	}
	if !h.SetOptionsOpen(true) || h.SetOptionsOpen(true) {
		t.Error("SetOptionsOpen doesn't report only a change")
	}
	after := []rune(ansi.Strip(h.ViewString()))
	l, r := console.TitleSpinnerFrames(h.spinnerFrame, GetStyles().LineCharacters)
	if string(after[0]) != l || string(after[settingsAreaWidth-1]) != r {
		t.Errorf("%q: want %q and %q either side of the icon", string(after[:settingsAreaWidth]), l, r)
	}
	if ansi.StringWidth(before) != ansi.StringWidth(string(after)) {
		t.Errorf("header width %d before, %d after", ansi.StringWidth(before), ansi.StringWidth(string(after)))
	}
	if !h.AdvanceSpinner(time.Now().Add(time.Hour)) {
		t.Error("the spinner doesn't turn with Options open")
	}
	h.SetOptionsOpen(false)
	if ansi.Strip(h.ViewString()) != before {
		t.Error("the icon's spaces didn't come back after Options closed")
	}
}

// TestBackdropSettingsBox checks clicks on the left border, the divider and
// the bottom border around the icon land on the icon, and that the bottom
// border stays the status bar's when something sits below the icon.
func TestBackdropSettingsBox(t *testing.T) {
	b := NewBackdropModel("")
	seen := map[string]bool{}
	for _, width := range []int{142, 60, 22} {
		b.SetSize(width, 40)
		regions := HitRegions(b.GetHitRegions(0, 0))
		sort.SliceStable(regions, func(i, j int) bool { return regions[i].ZOrder < regions[j].ZOrder })
		headerH := b.Header.Height()
		for _, x := range []int{0, 1 + settingsAreaWidth} {
			if hit := regions.FindHit(x, 0); hit == nil || hit.ID != IDHeaderSettings {
				t.Errorf("width %d: border column %d hit %v, want the icon", width, x, hit)
			}
		}
		if hit := regions.FindHit(2+settingsAreaWidth, 0); hit != nil && hit.ID == IDHeaderSettings {
			t.Errorf("width %d: the icon's area runs past its divider", width)
		}
		want := IDStatusBar
		if b.Header.SettingsDividerX() >= 0 {
			want = IDHeaderSettings
		}
		seen[want] = true
		if hit := regions.FindHit(2, headerH); hit == nil || hit.ID != want {
			t.Errorf("width %d: bottom border under the icon hit %v, want %s", width, hit, want)
		}
	}
	if !seen[IDHeaderSettings] || !seen[IDStatusBar] {
		t.Errorf("widths covered %v; want a bar with and without a row under the icon", seen)
	}
}
