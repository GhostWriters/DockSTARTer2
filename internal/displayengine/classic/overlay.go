package classic

import (
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/strutil"
)

var (
	widthCacheMu sync.RWMutex
	widthCache   = make(map[string]int)
)

// widthCacheLimit is how many widths are kept.
const widthCacheLimit = 1000

// CellWidth returns lipgloss.Width of s, remembering it: most text drawn is the same as
// in the last frame.
func CellWidth(s string) int {
	if s == "" {
		return 0
	}
	widthCacheMu.RLock()
	w, ok := widthCache[s]
	widthCacheMu.RUnlock()
	if ok {
		return w
	}

	w = lipgloss.Width(s)
	widthCacheMu.Lock()
	defer widthCacheMu.Unlock()
	if len(widthCache) >= widthCacheLimit {
		clear(widthCache)
	}
	widthCache[s] = w
	return w
}

// OverlayCentered draws foreground over the middle of background. What doesn't fit on
// background's rows is cut off, and one that's wider widens it.
func OverlayCentered(foreground, background string) string {
	if foreground == "" {
		return background
	}
	if background == "" {
		return foreground
	}
	x := (lipgloss.Width(background) - lipgloss.Width(foreground)) / 2
	y := (lipgloss.Height(background) - lipgloss.Height(foreground)) / 2
	return overlay(foreground, background, max(x, 0), max(y, 0))
}

// overlay draws foreground over background from column x of row y on.
func overlay(foreground, background string, x, y int) string {
	lines := strings.Split(background, "\n")
	for i, line := range strings.Split(foreground, "\n") {
		if y+i >= len(lines) {
			break
		}
		under := lines[y+i]
		left := TruncateRight(under, x)
		left += strutil.Repeat(" ", x-lipgloss.Width(left))
		end := x + lipgloss.Width(line)
		right := ansi.TruncateLeft(under, end, "")
		if lipgloss.Width(right) > max(lipgloss.Width(under)-end, 0) {
			// Half of a wide character is left.
			right = " " + ansi.TruncateLeft(under, end+1, "")
		}
		lines[y+i] = left + line + right
	}
	return strings.Join(lines, "\n")
}

// TruncateRight returns s cut to width terminal cells, with all of its styles and links.
func TruncateRight(s string, width int) string { return ansi.Truncate(s, max(width, 0), "") }
