package classic

import (
	"image"
	"image/color"
	"image/draw"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/strutil"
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
// drawn, and is left off the stacked layout; with SettingsDividerShown off,
// that it is never drawn.
func TestHeaderSettingsDivider(t *testing.T) {
	statusBarSize(t, StatusBarSmall)
	h := NewHeaderModel()
	if !SettingsDividerShown {
		for width := 140; width >= 20; width-- {
			h.SetWidth(width)
			h.ViewString()
			if x := h.dividerX(); x != -1 {
				t.Errorf("width %d: divider at %d; want none", width, x)
			}
		}
		return
	}
	lineChars := GetStyles().LineCharacters
	div, _ := SettingsDividerChars(lineChars, false)
	layouts := map[int]bool{}
	for width := 140; width >= 20; width-- {
		h.SetWidth(width)
		rows := headerRows(h)
		layouts[len(rows)] = true
		x := h.dividerX()
		if len(rows) == 5 {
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
	for _, n := range []int{1, 2, 3, 5} {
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
		x := b.Header.dividerX()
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
// areas sit over what they label and reach down through blank rows below,
// on the icon's row, under the title when it has a line of its own.
func TestHeaderSettingsHitRegions(t *testing.T) {
	h := NewHeaderModel()
	for width := 140; width >= 20; width-- {
		h.SetWidth(width)
		rows := headerRows(h)
		byID := map[string]HitRegion{}
		for _, r := range h.GetHitRegions(1, 0) {
			byID[r.ID] = r
		}
		y := h.leftRow()
		// The icon's area reaches down to the flags' row at most.
		below := rows[y:min(len(rows), y+2)]
		icon, ok := byID[IDHeaderSettings]
		if !ok {
			t.Fatalf("width %d: no settings icon region", width)
		}
		if n := h.iconRows(); n > 1 {
			// As text, a taller icon is brackets with bars between.
			top := h.iconTop()
			if icon.X != 1 || icon.Y != top || icon.Width != textIconWidth(n)+2 || icon.Height != n {
				t.Errorf("width %d: icon region x %d y %d w %d h %d, want 1, %d, %d, %d", width, icon.X, icon.Y, icon.Width, icon.Height, top, textIconWidth(n)+2, n)
			}
			for r := range n {
				if got, want := string(rows[top+r][1:1+textIconWidth(n)]), textIconWant(n, r); got != want {
					t.Errorf("width %d row %d: icon %q, want %q", width, r, got, want)
				}
			}
		} else if icon.X != 1 || icon.Y != y || icon.Width != settingsAreaWidth || icon.Height != blankRows(below, 0, settingsAreaWidth) {
			t.Errorf("width %d: icon region x %d y %d w %d h %d, want 1, %d, %d, %d", width, icon.X, icon.Y, icon.Width, icon.Height, y, settingsAreaWidth, blankRows(below, 0, settingsAreaWidth))
		}
		if got := string(rows[y][1 : 1+SettingsIconWidth]); h.iconRows() == 1 && (!strings.HasPrefix(got, "[") || !strings.HasSuffix(got, "]")) {
			t.Errorf("width %d: icon region over %q, want the bracketed icon", width, got)
		}
		// The flags are on the first row, or under the hostname, wrapped.
		flags := byID[IDHeaderFlags]
		x := flags.X - 1
		if flags.Y >= len(rows) || x >= len(rows[flags.Y]) || rows[flags.Y][x] != '|' {
			t.Errorf("width %d: flags region at %d,%d over %q", width, x, flags.Y, strings.Join(rowStrings(rows), "\n"))
			continue
		}
		// Flags under the hostname have their row to themselves.
		want := blankRows(rows, x, flags.Width)
		if flags.Y > 0 {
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
	statusBarSize(t, StatusBarSmall)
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
		y := b.Header.leftRow()
		area := b.Header.iconAreaW()
		for _, x := range []int{0, area + dividerColW()} {
			if hit := regions.FindHit(x, y); hit == nil || hit.ID != IDHeaderSettings {
				t.Errorf("width %d: border column %d hit %v, want the icon", width, x, hit)
			}
		}
		if hit := regions.FindHit(1+area+dividerColW(), y); hit != nil && hit.ID == IDHeaderSettings {
			t.Errorf("width %d: the icon's area runs past its divider", width)
		}
		// The icon's area takes in the bottom border when it reaches the
		// bar's last row.
		want := IDStatusBar
		for _, r := range b.Header.GetHitRegions(1, 0) {
			if r.ID == IDHeaderSettings && r.Y+r.Height == headerH {
				want = IDHeaderSettings
			}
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

// rowStrings returns rows as strings.
func rowStrings(rows [][]rune) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = string(r)
	}
	return out
}

// statusBarSize sets the local status bar size for the test.
func statusBarSize(t *testing.T, size string) {
	t.Helper()
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	cfg := currentConfig
	cfg.Appearance.Local.StatusBarSize = size
	InitStyles(cfg)
}

// TestHeaderStatusBarStepsDown checks a short terminal takes the bar a
// size down, then another, and the width still adds rows on top.
func TestHeaderStatusBarStepsDown(t *testing.T) {
	statusBarSize(t, StatusBarLarge)
	h := NewHeaderModel()
	for _, c := range []struct{ termH, rows int }{
		{0, 3}, {40, 3}, {LargeStatusBarMinRows, 3},
		{LargeStatusBarMinRows - 1, 2}, {MediumStatusBarMinRows, 2},
		{MediumStatusBarMinRows - 1, 1}, {10, 1},
	} {
		h.SetTerminalHeight(c.termH)
		h.SetWidth(160)
		h.ViewString()
		if got := h.Height(); got != c.rows {
			t.Errorf("%d rows tall: bar %d rows; want %d", c.termH, got, c.rows)
		}
	}
	h.SetTerminalHeight(10)
	h.SetWidth(40)
	h.ViewString()
	if h.layout == headerOneLine {
		t.Errorf("40 wide and 10 tall: one line; want the width to still add rows")
	}
	for _, size := range []string{StatusBarMedium, "", "huge"} {
		statusBarSize(t, size)
		h.SetTerminalHeight(MediumStatusBarMinRows - 1)
		if got := h.statusBarSize(); got != StatusBarSmall {
			t.Errorf("%q at %d rows: %s; want small", size, MediumStatusBarMinRows-1, got)
		}
	}
}

// TestBackdropTerminalHeight checks the bar steps down when only the
// terminal's height changes, the backdrop's staying the same as the log
// panel takes the difference.
func TestBackdropTerminalHeight(t *testing.T) {
	statusBarSize(t, StatusBarLarge)
	b := NewBackdropModel("")
	b.SetSize(160, 15)
	b.SetTerminalHeight(40)
	_ = b.Layers()
	b.SetTerminalHeight(MediumStatusBarMinRows - 1)
	_ = b.Layers()
	fresh := NewBackdropModel("")
	fresh.SetSize(160, 15)
	fresh.SetTerminalHeight(MediumStatusBarMinRows - 1)
	_ = fresh.Layers()
	if got, want := b.renderHeader(), fresh.renderHeader(); got != want || fresh.Header.Height() != 1 {
		t.Errorf("terminal %d rows, backdrop unchanged: drew\n%s\nwant the one-row bar\n%s", MediumStatusBarMinRows-1, got, want)
	}
}

// TestHeaderStatusBarSize checks each status bar size starts from its own
// layout, with as many rows, and still grows when the bar is too narrow.
func TestHeaderStatusBarSize(t *testing.T) {
	for size, want := range map[string]int{StatusBarSmall: 1, StatusBarMedium: 2, StatusBarLarge: 3} {
		statusBarSize(t, size)
		h := NewHeaderModel()
		h.SetWidth(140)
		if rows := headerRows(h); len(rows) != want {
			t.Errorf("%s at 140 columns: %d rows; want %d:\n%s", size, len(rows), want, strings.Join(rowStrings(rows), "\n"))
		}
		h.SetWidth(20)
		if rows := headerRows(h); len(rows) != 5 {
			t.Errorf("%s at 20 columns: %d rows; want the stacked 5", size, len(rows))
		}
	}
}

// TestHeaderWrapsBothSides checks the bar, narrowing, goes from one line to
// two, both sides wrapped, then the title over those two, then stacked,
// never back: the title stays on the first row, the flags sit under the
// hostname and the template version under the app version, with their
// click areas over them. With no templates, the template version is wider
// than the narrowest bar, which cuts it off.
func TestHeaderWrapsBothSides(t *testing.T) {
	statusBarSize(t, StatusBarSmall)
	prevDir := paths.TemplatesDirOverride
	paths.TemplatesDirOverride = filepath.Join(t.TempDir(), "none")
	paths.InvalidateTemplatesVersionCache()
	t.Cleanup(func() {
		paths.TemplatesDirOverride = prevDir
		paths.InvalidateTemplatesVersionCache()
	})
	h := NewHeaderModel()
	h.flags = []string{"DEBUG", "FORCE"}
	stage, seen := 0, map[int]bool{}
	for width := 140; width >= 20; width-- {
		h.SetWidth(width)
		rows := headerRows(h)
		stages := map[int]int{1: 0, 2: 1, 3: 2, 5: 3}
		next, ok := stages[len(rows)]
		if !ok || next < stage {
			t.Fatalf("width %d: %d rows after stage %d:\n%s", width, len(rows), stage, strings.Join(rowStrings(rows), "\n"))
		}
		stage = next
		byID := map[string]HitRegion{}
		for _, r := range h.GetHitRegions(0, 0) {
			byID[r.ID] = r
		}
		for id, text := range map[string]string{IDAppVersion: "A:[", IDTmplVersion: "T:["} {
			r := byID[id]
			if r.Y >= len(rows) || r.X+r.Width > len(rows[r.Y]) || !strings.Contains(string(rows[r.Y][r.X:r.X+r.Width]), text) {
				t.Errorf("width %d: %s region at %d,%d not over %q:\n%s", width, id, r.X, r.Y, text, strings.Join(rowStrings(rows), "\n"))
			}
		}
		seen[stage] = true
		// From wrapped on, the title is on the first row, and the flags
		// under the hostname, on its row or the one under the title.
		title := byID[IDHeaderTitle]
		if title.Y != 0 || !strings.Contains(string(rows[0]), "DockSTARTer2") {
			t.Errorf("width %d: title region on row %d; want the first", width, title.Y)
		}
		if stage == 0 {
			continue
		}
		y := map[int]int{1: 0, 2: 1, 3: 1}[stage]
		if !strings.HasPrefix(string(rows[y][h.hostnameX():]), h.hostname) || !strings.HasPrefix(string(rows[y+1][h.hostnameX():]), "|DEBUG|FORCE|") {
			t.Errorf("width %d: flags not under the hostname:\n%s", width, strings.Join(rowStrings(rows), "\n"))
		}
		if f := byID[IDHeaderFlags]; f.X != h.hostnameX() || f.Y != y+1 {
			t.Errorf("width %d: flags region at %d,%d; want %d,%d", width, f.X, f.Y, h.hostnameX(), y+1)
		}
		if stage == 3 {
			continue
		}
		if a, tm := byID[IDAppVersion], byID[IDTmplVersion]; a.Y != y || tm.Y != y+1 || a.X+a.Width != width || tm.X+tm.Width != width {
			t.Errorf("width %d: app at %d,%d, template at %d,%d; want them beside the hostname and flags, right-aligned", width, a.X, a.Y, tm.X, tm.Y)
		}
	}
	for st := 0; st <= 3; st++ {
		if !seen[st] {
			t.Errorf("no width gave stage %d", st)
		}
	}
}

// TestHeaderIconPicture checks the settings icon's picture: one row tall on
// one line, and from wrapped on two rows tall and wider, on the icon's row,
// with its focus brackets either side on both rows, the hostname and the
// flags under it moved over to match, and its click area over all of it.
func TestHeaderIconPicture(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	cfg := currentConfig
	cfg.Appearance.Local.Logo = LogoTheme
	cfg.Appearance.Local.MenuBrackets = true
	cfg.Appearance.Local.StatusBarSize = StatusBarSmall
	InitStyles(cfg)
	open, closeCh := bracketGlyphs(GetActiveContext())
	img := image.NewRGBA(image.Rect(0, 0, 30, 30))
	b := NewBackdropModel("")
	b.Header.SetIcon(NewIconArt(img, 10, 20, SettingsIconWidth))
	b.Header.SetTallIcon(NewTallIconArt(img, 10, 20, TallIconWidth, TallIconRows))
	b.Header.SetFocus(HeaderFocusSettings)
	h := b.Header
	layouts := map[headerLayout]bool{}
	for _, width := range []int{142, 62, 47, 32} {
		b.SetSize(width, 40)
		_ = b.renderHeader()
		rows := headerRows(h)
		y := h.leftRow()
		layouts[h.layout] = true
		icon, ok := b.HeaderIcon()
		if !ok {
			t.Fatalf("width %d: no icon picture", width)
		}
		w, ht := SettingsIconWidth, 1
		if h.layout != headerOneLine {
			w, ht = TallIconWidth, TallIconRows
		}
		if icon.X != 2 || icon.Y != y || icon.Width != w || icon.Height != ht {
			t.Errorf("width %d (%v): picture at %d,%d %dx%d; want 2,%d %dx%d", width, h.layout, icon.X, icon.Y, icon.Width, icon.Height, y, w, ht)
		}
		for r := y; r < y+ht; r++ {
			if got := string(rows[r][:w+2]); got != open+strutil.Repeat(" ", w)+closeCh {
				t.Errorf("width %d (%v) row %d: %q; want brackets around the picture's blank", width, h.layout, r, got)
			}
		}
		if !strings.HasPrefix(string(rows[y][h.hostnameX():]), h.hostname) || h.hostnameX() != w+3+dividerColW() {
			t.Errorf("width %d (%v): hostname at %d:\n%s", width, h.layout, h.hostnameX(), strings.Join(rowStrings(rows), "\n"))
		}
		if h.layout != headerOneLine && !strings.HasPrefix(string(rows[y+1][h.hostnameX():]), "||") {
			t.Errorf("width %d (%v): flags not under the hostname:\n%s", width, h.layout, strings.Join(rowStrings(rows), "\n"))
		}
		for _, r := range h.GetHitRegions(0, 0) {
			if r.ID == IDHeaderSettings && (r.Y != y || r.Width != w+2 || r.Height != ht) {
				t.Errorf("width %d (%v): icon area %d,%d %dx%d; want 0,%d %dx%d", width, h.layout, r.X, r.Y, r.Width, r.Height, y, w+2, ht)
			}
		}
	}
	for _, l := range []headerLayout{headerOneLine, headerWrapped, headerTitled, headerStacked} {
		if !layouts[l] {
			t.Errorf("no width gave layout %v", l)
		}
	}
}

// TestHeaderTallIconSpinner checks the icon's picture and spinner at each
// status bar size: one row with the title spinner, two rows beside the
// hostname and the flags, and three from the top in Large, each with a
// spinner as tall.
func TestHeaderTallIconSpinner(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 30, 30))
	for size, want := range map[string]struct{ rows, cols, top int }{
		StatusBarSmall:  {1, SettingsIconWidth, 0},
		StatusBarMedium: {TallIconRows, TallIconWidth, 0},
		StatusBarLarge:  {LargeIconRows, LargeIconWidth, 0},
	} {
		prev := currentConfig
		cfg := currentConfig
		cfg.Appearance.Local.Logo = LogoTheme
		cfg.Appearance.Local.LineCharacters = true
		cfg.Appearance.Web.LineCharacters = true
		cfg.Appearance.Local.StatusBarSize = size
		InitStyles(cfg)
		spinnersOn(t)
		b := NewBackdropModel("")
		b.Header.SetIcon(NewIconArt(img, 10, 20, SettingsIconWidth))
		b.Header.SetTallIcon(NewTallIconArt(img, 10, 20, TallIconWidth, TallIconRows))
		b.Header.SetLargeIcon(NewTallIconArt(img, 10, 20, LargeIconWidth, LargeIconRows))
		b.Header.SetOptionsOpen(true)
		h := b.Header
		h.spinnerFrame = 5
		b.SetSize(142, 40)
		_ = b.renderHeader()
		rows := headerRows(h)
		icon, ok := b.HeaderIcon()
		if !ok || icon.Y != want.top || icon.Width != want.cols || icon.Height != want.rows {
			t.Errorf("%s: picture at row %d, %dx%d; want row %d, %dx%d", size, icon.Y, icon.Width, icon.Height, want.top, want.cols, want.rows)
		}
		l, r := []string{""}, []string{""}
		if want.rows == 1 {
			l[0], r[0] = console.TitleSpinnerFrames(5, true)
		} else {
			l, r = console.TallTitleSpinnerFrames(5, want.rows)
		}
		for i := range want.rows {
			if got := string(rows[want.top+i][0]) + string(rows[want.top+i][want.cols+1]); got != l[i]+r[i] {
				t.Errorf("%s row %d: %q beside the picture; want %q:\n%s", size, i, got, l[i]+r[i], strings.Join(rowStrings(rows), "\n"))
			}
		}
		for _, reg := range h.GetHitRegions(0, 0) {
			if reg.ID == IDHeaderSettings && (reg.Y != want.top || reg.Height != want.rows) {
				t.Errorf("%s: icon area rows %d-%d; want %d-%d", size, reg.Y, reg.Y+reg.Height-1, want.top, want.top+want.rows-1)
			}
		}
		if !strings.HasPrefix(string(rows[h.leftRow()][h.hostnameX():]), h.hostname) {
			t.Errorf("%s: hostname not at %d:\n%s", size, h.hostnameX(), strings.Join(rowStrings(rows), "\n"))
		}
		InitStyles(prev)
	}
}

// TestHeaderLargeIconClearsTitle checks the three-row icon takes the top
// row only where the title leaves it room there, else stays two rows.
func TestHeaderLargeIconClearsTitle(t *testing.T) {
	statusBarSize(t, StatusBarLarge)
	img := image.NewRGBA(image.Rect(0, 0, 30, 30))
	b := NewBackdropModel("")
	b.Header.SetIcon(NewIconArt(img, 10, 20, SettingsIconWidth))
	b.Header.SetTallIcon(NewTallIconArt(img, 10, 20, TallIconWidth, TallIconRows))
	b.Header.SetLargeIcon(NewTallIconArt(img, 10, 20, LargeIconWidth, LargeIconRows))
	h := b.Header
	// A short hostname keeps the titled layout down to a bar narrow enough
	// that the title crowds the icon's columns.
	h.hostname = "x"
	seen := map[int]bool{}
	for width := 120; width >= 20; width-- {
		b.SetSize(width, 40)
		b.InvalidateBackdropCache()
		_ = b.renderHeader()
		if h.layout != headerTitled {
			continue
		}
		rows := headerRows(h)
		seen[h.iconRows()] = true
		if h.iconRows() == LargeIconRows {
			// The icon's blank and markers, the divider, then a space before the title.
			area := h.iconAreaW()
			if top := string(rows[0][:area]) + string(rows[0][area+1]); strings.TrimSpace(top) != "" {
				t.Errorf("width %d: %q beside the icon on the title's row", width, string(rows[0][:area+2]))
			}
		}
	}
	if !seen[LargeIconRows] || !seen[TallIconRows] {
		t.Errorf("icon rows seen in the titled layout %v; want both 3, where the title leaves room, and 2", seen)
	}
}

// TestHeaderTitleRowsBelow checks a taller title keeps its rows down to
// where its spinner columns, with no space past them, meet the versions
// below its first row: they keep a blank column and a spinner column of
// their own.
func TestHeaderTitleRowsBelow(t *testing.T) {
	statusBarSize(t, StatusBarMedium)
	prev := currentConfig
	cfg := currentConfig
	cfg.Appearance.Local.Logo = LogoTheme
	InitStyles(cfg)
	t.Cleanup(func() { InitStyles(prev) })
	b := NewBackdropModel("")
	setTestLogo(b)
	h := b.Header
	h.hostname = "dstest"
	narrowest, gap := 0, 0
	for width := 120; width >= 40; width-- {
		b.SetSize(width, 40)
		b.InvalidateBackdropCache()
		_ = b.renderHeader()
		if h.logo.rows != 2 {
			break
		}
		logo, _ := b.HeaderLogo()
		row := []rune(rowStrings(headerRows(h))[1])
		end := logo.X - 1 + logo.Width // in the content, after the left border
		gap = len(row[end:]) - len([]rune(strings.TrimLeft(string(row[end:]), " ")))
		narrowest = width
	}
	if gap != 3 {
		t.Errorf("at %d columns, the narrowest with two rows, %d blanks between the picture and the template version; want 3: the title's spinner column, then the version's", narrowest, gap)
	}
}

// TestHeaderTitleMarkers checks a taller title has its marker columns down
// every row it takes: its spinner as tall while spinning, and its menu
// brackets on each row while focused.
func TestHeaderTitleMarkers(t *testing.T) {
	prev := currentConfig
	cfg := currentConfig
	cfg.Appearance.Local.Logo = LogoTheme
	cfg.Appearance.Local.LineCharacters = true
	cfg.Appearance.Web.LineCharacters = true
	cfg.Appearance.Local.MenuBrackets = true
	InitStyles(cfg)
	t.Cleanup(func() { InitStyles(prev) })
	spinnersOn(t)
	open, closeCh := bracketGlyphs(GetActiveContext())
	for size, rowsWant := range map[string]int{StatusBarMedium: 2, StatusBarLarge: 3} {
		statusBarSize(t, size)
		b := NewBackdropModel("")
		setTestLogo(b)
		h := b.Header
		b.SetSize(160, 40)
		h.SetFocus(HeaderFocusTitle)
		_ = b.renderHeader()
		if h.logo.rows != rowsWant {
			t.Fatalf("%s: title %d rows; want %d", size, h.logo.rows, rowsWant)
		}
		lx, rx := h.titleX, h.titleX+h.titleW-1
		rows := headerRows(h)
		for y := range rowsWant {
			if got := string(rows[y][lx]) + string(rows[y][rx]); got != open+closeCh {
				t.Errorf("%s focused row %d: %q beside the title; want %q", size, y, got, open+closeCh)
			}
		}
		h.StartProcessing(HeaderFocusTitle)
		h.BindProcessing()
		h.spinnerFrame = 5
		b.InvalidateBackdropCache()
		_ = b.renderHeader()
		rows = headerRows(h)
		l, r := console.TallTitleSpinnerFrames(5, rowsWant)
		for y := range rowsWant {
			if got := string(rows[y][lx]) + string(rows[y][rx]); got != l[y]+r[y] {
				t.Errorf("%s spinning row %d: %q beside the title; want %q:\n%s", size, y, got, l[y]+r[y], strings.Join(rowStrings(rows), "\n"))
			}
		}
	}
}

// TestLogoFitsTopAligned checks the title's sizes run widest first, a row
// fewer only as they narrow, down to the one-row picture, and that each
// keeps its top edge where the one-row picture has it.
func TestLogoFitsTopAligned(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 120, 20))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{0x20, 0x40, 0xc0, 0xff}), image.Point{}, draw.Src)
	fits := logoFits(img.Bounds(), 10, 20)
	one := NewLogoArt(img, 10, 20).Image().Bounds().Dx() / 10
	if n := len(fits); n < 10 || fits[0].rows != MaxTitleRows || fits[n-1].rows != 1 || fits[n-1].cols != one {
		t.Fatalf("sizes %v; want %d rows down to one, %d wide", fits, MaxTitleRows, one)
	}
	top := func(a *LogoArt) int {
		base := a.Image().(*image.NRGBA)
		for y := range base.Bounds().Dy() {
			for x := range base.Bounds().Dx() {
				if base.NRGBAAt(x, y).A > 0 {
					return y
				}
			}
		}
		return -1
	}
	want := top(NewLogoArt(img, 10, 20))
	for i, f := range fits {
		if i > 0 && (f.cols > fits[i-1].cols || f.rows > fits[i-1].rows) {
			t.Errorf("size %v after %v; want narrower or shorter", f, fits[i-1])
		}
		if got := top(newFitLogoArt(img, 10, 20, f)); got != want {
			t.Errorf("size %v: top edge at %d; want %d", f, got, want)
		}
	}
}

// setTestLogo gives b's header a logo from a picture six times as wide as
// it is tall, in cells 10×20 pixels.
func setTestLogo(b *BackdropModel) {
	img := image.NewRGBA(image.Rect(0, 0, 120, 20))
	art := NewLogoArt(img, 10, 20)
	b.Header.SetLogo(art, art.Image().Bounds().Dx()/10)
	b.Header.SetLogoSource(img, 10, 20)
}

// textIconWant returns row r of the text icon n rows tall: brackets with
// one bar in the middle, on the rows' join against the brackets two rows
// tall, the whole middle row three rows tall.
func textIconWant(n, r int) string {
	w := textIconWidth(n)
	if !GetStyles().LineCharacters {
		return "[" + strutil.Repeat("=", w-2) + "]"
	}
	l, bar, rt := "┃", "█", "┃"
	switch r {
	case 0:
		l, bar, rt = "┏", " ", "┓"
	case n - 1:
		l, bar, rt = "┗", " ", "┛"
	}
	if n == 2 {
		return l + strutil.Repeat([2]string{"▁", "▔"}[r], w-2) + rt
	}
	return l + " " + strutil.Repeat(bar, w-4) + " " + rt
}

// TestHeaderLargeTextIcon checks Medium and Large draw the icon as text two
// and three rows tall, its brackets and bars drawn large, with the hostname
// past it, and Small the one-row icon.
func TestHeaderLargeTextIcon(t *testing.T) {
	for _, lines := range []bool{false, true} {
		for _, size := range []string{StatusBarSmall, StatusBarMedium, StatusBarLarge} {
			testLargeTextIcon(t, lines, size)
		}
	}
}

// testLargeTextIcon checks the text icon for one status bar size, with
// line characters or without.
func testLargeTextIcon(t *testing.T, lines bool, size string) {
	t.Helper()
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	cfg := currentConfig
	cfg.Appearance.Local.LineCharacters = lines
	cfg.Appearance.Web.LineCharacters = lines
	cfg.Appearance.Local.StatusBarSize = size
	InitStyles(cfg)
	h := NewHeaderModel()
	h.SetWidth(140)
	rows := headerRows(h)
	n := map[string]int{StatusBarSmall: 1, StatusBarMedium: TallIconRows, StatusBarLarge: LargeIconRows}[size]
	if h.iconRows() != n {
		t.Errorf("%s, line characters %v: icon %d rows; want %d", size, lines, h.iconRows(), n)
	}
	if n == 1 {
		if got := string(rows[h.leftRow()][1 : 1+SettingsIconWidth]); !strings.HasPrefix(got, "[") {
			t.Errorf("%s, line characters %v: icon %q; want the bracketed one", size, lines, got)
		}
		return
	}
	for r := range n {
		if got, want := string(rows[h.iconTop()+r][1:1+textIconWidth(n)]), textIconWant(n, r); got != want {
			t.Errorf("%s, line characters %v, row %d: icon %q; want %q", size, lines, r, got, want)
		}
	}
	if h.hostnameX() != textIconWidth(n)+3+dividerColW() || !strings.HasPrefix(string(rows[h.leftRow()][h.hostnameX():]), h.hostname) {
		t.Errorf("%s: hostname at %d:\n%s", size, h.hostnameX(), strings.Join(rowStrings(rows), "\n"))
	}
}

// TestHeaderTitleGrows checks the title's picture takes as many rows as the
// bar has where its wider picture clears both sides on each, top-aligned,
// with blanks under it, and shrinks a column at a time as the bar narrows,
// giving up a row at a time, to one.
func TestHeaderTitleGrows(t *testing.T) {
	for size, most := range map[string]int{StatusBarSmall: 1, StatusBarMedium: 2, StatusBarLarge: 3} {
		prev := currentConfig
		cfg := currentConfig
		cfg.Appearance.Local.Logo = LogoTheme
		cfg.Appearance.Local.StatusBarSize = size
		InitStyles(cfg)
		b := NewBackdropModel("")
		setTestLogo(b)
		h := b.Header
		last, lastW, widths := most+1, 1<<30, map[int]bool{}
		for width := 220; width >= 30; width-- {
			b.SetSize(width, 40)
			b.InvalidateBackdropCache()
			_ = b.renderHeader()
			if h.layout != statusBarLeast(size) {
				break
			}
			rows := headerRows(h)
			logo, ok := b.HeaderLogo()
			if !ok {
				break
			}
			if logo.Y != 0 || logo.Width > lastW || logo.Height > last || (last <= most && logo.Height < last-1) {
				t.Fatalf("%s at %d: logo at row %d, %dx%d after %d wide, %d rows:\n%s", size, width, logo.Y, logo.Width, logo.Height, lastW, last, strings.Join(rowStrings(rows), "\n"))
			}
			if want := (logo.Image.Bounds().Dy() + 19) / 20; logo.Height != want || logo.Image.Bounds().Dx() != logo.Width*10 {
				t.Fatalf("%s at %d: picture %v drawn %dx%d cells", size, width, logo.Image.Bounds(), logo.Width, logo.Height)
			}
			lastW, widths[logo.Width] = logo.Width, true
			if width == 220 && logo.Height != most {
				t.Errorf("%s at %d: logo %d rows; want %d", size, width, logo.Height, most)
			}
			last = logo.Height
			for y := range logo.Height {
				if got := string(rows[y][logo.X-2 : logo.X-1+logo.Width+1]); strings.TrimSpace(got) != "" {
					t.Fatalf("%s at %d row %d: %q under the logo; want blanks", size, width, y, got)
				}
			}
			for _, reg := range h.GetHitRegions(1, 0) {
				if reg.ID == IDHeaderTitle && (reg.Y != 0 || reg.Height != logo.Height || reg.X > logo.X || reg.X+reg.Width < logo.X+logo.Width) {
					t.Errorf("%s at %d: title area %+v; want over the logo, %d rows", size, width, reg, logo.Height)
				}
			}
		}
		if last != 1 {
			t.Errorf("%s: the logo never shrank to one row, %d at the narrowest", size, last)
		}
		if most > 1 && len(widths) < 10 {
			t.Errorf("%s: the logo took %d widths; want it to shrink a column at a time", size, len(widths))
		}
		if n := len(h.logo.built.art); n > logoFitCacheSize || n != len(h.logo.built.keys) {
			t.Errorf("%s: %d pictures kept, %d keys; want at most %d", size, n, len(h.logo.built.keys), logoFitCacheSize)
		}
		InitStyles(prev)
	}
}

// TestHeaderIconPictureRow checks the settings icon's picture lands on the
// icon's row, under the title when the title has a line of its own.
func TestHeaderIconPictureRow(t *testing.T) {
	prev := currentConfig
	t.Cleanup(func() { InitStyles(prev) })
	cfg := currentConfig
	cfg.Appearance.Local.Logo = LogoTheme
	InitStyles(cfg)
	b := NewBackdropModel("")
	b.Header.SetIcon(NewIconArt(image.NewRGBA(image.Rect(0, 0, 30, 20)), 10, 20, SettingsIconWidth))
	rowsSeen := map[int]bool{}
	for _, width := range []int{142, 47} {
		b.SetSize(width, 40)
		_ = b.renderHeader()
		icon, ok := b.HeaderIcon()
		if !ok {
			t.Fatalf("width %d: no icon picture", width)
		}
		row := b.Header.leftRow()
		rowsSeen[row] = true
		if icon.Y != row {
			t.Errorf("width %d: icon picture on row %d; want the icon's, %d", width, icon.Y, row)
		}
	}
	if !rowsSeen[0] || !rowsSeen[1] {
		t.Errorf("icon rows covered %v; want the first and the one under the title", rowsSeen)
	}
}
