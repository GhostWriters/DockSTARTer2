package classic

import (
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// IsScrollbarEnabled reports whether the scrollbar is enabled in the current config.
func IsScrollbarEnabled() bool { return ActiveAppearance().Scrollbar }

// ScrollbarInfo describes the geometry of a scrollbar drawn on a border (see
// ComputeScrollbarInfo and ScrollbarOnBorder), so callers can compute hit
// regions.
type ScrollbarInfo struct {
	Needed     bool // true when total > visible and height >= 2 (2 rows: arrows only)
	Height     int  // total column height (== number of lines in content)
	ThumbStart int  // row index of thumb top (>= 1 because row 0 is the up arrow)
	ThumbEnd   int  // exclusive row index of thumb bottom (<= Height-1 because last row is down arrow)
	// TotalItems and VisibleItems are the original values passed to the scrollbar compute.
	TotalItems   int
	VisibleItems int
}

// ComputeScrollbarInfo computes scrollbar geometry without rendering anything.
// Two rows hold just the up and down arrows, with no track or thumb.
func ComputeScrollbarInfo(total, visible, offset, height int) ScrollbarInfo {
	if total <= visible || height < 2 {
		return ScrollbarInfo{Height: height}
	}
	if height == 2 {
		return ScrollbarInfo{
			Needed:       true,
			Height:       height,
			ThumbStart:   1,
			ThumbEnd:     1,
			TotalItems:   total,
			VisibleItems: visible,
		}
	}
	trackH := height - 2 // rows 1..height-2 are the track; row 0 and height-1 are arrows
	thumbH := max(1, trackH*visible/total)
	// The thumb goes from the track's top at offset 0 to its bottom at the
	// last one. Rounded to the nearest row, as ScrollOffset is, so a dragged
	// thumb stays under the mouse.
	maxOff := total - visible
	thumbStart := 1 + min(max(((trackH-thumbH)*offset+maxOff/2)/maxOff, 0), trackH-thumbH)
	return ScrollbarInfo{
		Needed:       true,
		Height:       height,
		ThumbStart:   thumbStart,
		ThumbEnd:     thumbStart + thumbH,
		TotalItems:   total,
		VisibleItems: visible,
	}
}

// ScrollbarOnBorder draws the scrollbar on the right border of rendered, a box
// drawn with a border: arrows on its first and last content rows, the thumb
// between, and the border line itself as the track. hasTop and hasBottom say
// whether rendered includes those border rows; the rows between are the
// content. borderBG is the border's background, used where the scrollbar
// styles leave theirs unset. With nothing to scroll, or scrollbars off,
// rendered comes back unchanged.
func ScrollbarOnBorder(sb *Scrollbar, rendered string, hasTop, hasBottom bool, total, visible, offset int, lineChars bool, borderBG color.Color) string {
	rows := strings.Count(strings.TrimSuffix(rendered, "\n"), "\n") + 1
	first, last := 0, rows
	if hasTop {
		first++
	}
	if hasBottom {
		last--
	}
	return ScrollbarOnBorderAt(sb, rendered, first, max(0, last-first), total, visible, offset, lineChars, borderBG)
}

// ScrollbarOnBorderAt is ScrollbarOnBorder for a box whose scrolled content
// takes only some of its rows: height rows starting at row first, counting
// the top border as row 0. The rest of the right border is left alone.
func ScrollbarOnBorderAt(sb *Scrollbar, rendered string, first, height, total, visible, offset int, lineChars bool, borderBG color.Color) string {
	lines := strings.Split(strings.TrimSuffix(rendered, "\n"), "\n")
	if first < 0 || first+height > len(lines) {
		height = max(0, min(height, len(lines)-max(first, 0)))
		first = max(first, 0)
	}
	info := ComputeScrollbarInfo(total, visible, offset, height)
	if sb != nil {
		sb.Info = info
	}
	if !info.Needed || !IsScrollbarEnabled() {
		return rendered
	}

	withBG := func(name string) lipgloss.Style {
		s := SemanticRawStyle(name)
		if _, noBG := s.GetBackground().(lipgloss.NoColor); noBG {
			s = s.Background(borderBG)
		}
		return s
	}
	thumbStyle, arrowStyle := withBG("ScrollbarThumb"), withBG("ScrollbarArrows")
	thumbChar, upArrow, downArrow := "▓", "▴", "▾"
	if !lineChars {
		thumbChar, upArrow, downArrow = "#", "^", "v"
	}

	for i := 0; i < height; i++ {
		var cell string
		switch {
		case i == 0:
			cell = arrowStyle.Render(upArrow)
		case i == height-1:
			cell = arrowStyle.Render(downArrow)
		case i >= info.ThumbStart && i < info.ThumbEnd:
			cell = thumbStyle.Render(thumbChar)
		default:
			continue // the border line is the track
		}
		row := lines[first+i]
		// ansi.Truncate keeps every escape sequence intact, hyperlinks
		// included (links end before the border). The reset keeps the
		// border's own attributes (see InjectBorderFlags) off the cell. No
		// other sequences go in: an OSC 8 close added here made the composed
		// screen rows come out 3 columns short per cell.
		lines[first+i] = ansi.Truncate(row, lipgloss.Width(row)-1, "") + "\x1b[m" + cell
	}
	return strings.Join(lines, "\n")
}

// ScrollbarDragState is a scrollbar thumb being dragged.
type ScrollbarDragState struct {
	Dragging      bool
	StartMouseY   int // absolute mouse Y when drag started
	StartThumbTop int // absolute screen Y of thumb top when drag started
}

// StartDrag starts a drag with a click at the absolute row clickY, on the
// scrollbar whose up arrow is at sbAbsTopY.
func (s *ScrollbarDragState) StartDrag(clickY, sbAbsTopY int, info ScrollbarInfo) {
	s.Dragging = true
	s.StartMouseY = clickY
	s.StartThumbTop = sbAbsTopY + info.ThumbStart
}

// StopDrag ends the drag.
func (s *ScrollbarDragState) StopDrag() {
	s.Dragging = false
}

// ScrollOffset returns the scroll offset, 0 to maxOff, that a drag to the
// absolute row mouseY gives; ok is false for a scrollbar without a track.
func (s *ScrollbarDragState) ScrollOffset(mouseY, sbAbsTopY, maxOff int, info ScrollbarInfo) (offset int, ok bool) {
	trackH := info.Height - 2
	if trackH < 1 {
		return 0, false
	}
	thumbTravel := max(trackH-(info.ThumbEnd-info.ThumbStart), 1)
	thumbTop := s.StartThumbTop + (mouseY - s.StartMouseY) - (sbAbsTopY + 1)
	thumbTop = min(max(thumbTop, 0), thumbTravel)
	// Round to nearest (see ComputeScrollbarInfo) rather than floor.
	return min(max((thumbTop*maxOff+thumbTravel/2)/thumbTravel, 0), maxOff), true
}

// ScrollbarHitRegions returns the hit regions of a scrollbar's arrows, thumb
// and track, with IDs starting with baseID. sbX and sbAbsTopY are the screen
// position of its up arrow. With scrollbars off none is drawn, so there are
// no regions.
func ScrollbarHitRegions(baseID string, sbX, sbAbsTopY int, info ScrollbarInfo, baseZ int, label string) []HitRegion {
	if !info.Needed || info.Height < 1 || !IsScrollbarEnabled() {
		return nil
	}
	var regions []HitRegion
	add := func(part, name string, from, to, z int) {
		if to > from {
			regions = append(regions, HitRegion{
				ID: baseID + ".sb." + part, Label: label + " " + name,
				X: sbX, Y: sbAbsTopY + from, Width: 1, Height: to - from, ZOrder: baseZ + z,
			})
		}
	}
	last := info.Height - 1
	add("up", "Scroll Up", 0, 1, 10)
	add("above", "Page Up", 1, info.ThumbStart, 10)
	add("thumb", "Scroll Thumb", info.ThumbStart, info.ThumbEnd, 11)
	add("below", "Page Down", info.ThumbEnd, last, 10)
	add("down", "Scroll Down", last, info.Height, 10)
	return regions
}

// Scrollbar is a vertical scrollbar's state.
type Scrollbar struct {
	ID string

	// Geometry and state
	Info    ScrollbarInfo
	Drag    ScrollbarDragState
	Pending bool // true while a wheel scroll is queued but not yet rendered

	AbsTopY int // screen row of the up arrow, set by HitRegions
}

// Update handles the clicks, drags and wheel turns that move the scrollbar.
// changed reports whether anything did, the offset or a drag's state.
func (s *Scrollbar) Update(msg tea.Msg, currentOffset, totalItems, visibleItems int) (newOffset int, cmd tea.Cmd, changed bool) {
	// Also for a list that no longer needs a scrollbar.
	if done, ok := msg.(ScrollDoneMsg); ok {
		if done.ID == s.ID {
			s.Pending = false
		}
		return currentOffset, nil, false
	}
	if !IsScrollbarEnabled() || totalItems <= visibleItems {
		return currentOffset, nil, false
	}
	maxOff := totalItems - visibleItems

	switch msg := msg.(type) {
	case LayerHitMsg:
		if newOff, changed := HandleScrollbarLayerHit(s.ID, msg, currentOffset, totalItems, visibleItems); changed {
			return newOff, nil, true
		}
		if msg.ID == s.ID+".sb.thumb" && msg.Button == tea.MouseLeft {
			s.Drag.StartDrag(msg.Y, s.AbsTopY, s.Info)
			return currentOffset, nil, true
		}

	case tea.MouseWheelMsg:
		if s.Pending {
			return currentOffset, nil, false
		}
		newOff := currentOffset
		switch msg.Button {
		case tea.MouseWheelUp:
			newOff = max(currentOffset-1, 0)
		case tea.MouseWheelDown:
			newOff = min(currentOffset+1, maxOff)
		}
		if newOff != currentOffset {
			s.Pending = true
			return newOff, scrollDoneCmd(s.ID), true
		}

	case tea.MouseMotionMsg:
		// Every event counts; AppModel skips drawing some of them during a
		// fast drag.
		if s.Drag.Dragging {
			if newOff, ok := s.Drag.ScrollOffset(msg.Y, s.AbsTopY, maxOff, s.Info); ok {
				return newOff, nil, true
			}
		}

	case tea.MouseReleaseMsg:
		if s.Drag.Dragging {
			s.Drag.StopDrag()
			return currentOffset, nil, true
		}
	}

	return currentOffset, nil, false
}

// HitRegions returns the scrollbar's hit regions, its up arrow at the screen
// position (x, y).
func (s *Scrollbar) HitRegions(x, y int, baseZ int, label string) []HitRegion {
	if !IsScrollbarEnabled() {
		return nil
	}
	s.AbsTopY = y
	return ScrollbarHitRegions(s.ID, x, y, s.Info, baseZ, label)
}

// HandleScrollbarLayerHit returns the offset that a click on the scrollbar
// baseID gives: a line for its arrows, a page for its track. changed is false
// for any other hit.
func HandleScrollbarLayerHit(baseID string, msg LayerHitMsg, currentOffset, totalItems, visibleItems int) (newOffset int, changed bool) {
	part, ok := strings.CutPrefix(msg.ID, baseID+".sb.")
	if !ok || msg.Button == HoverButton {
		return currentOffset, false
	}
	step := map[string]int{"up": -1, "down": 1, "above": -visibleItems, "below": visibleItems}[part]
	if step == 0 {
		return currentOffset, false
	}
	return min(max(currentOffset+step, 0), max(totalItems-visibleItems, 0)), true
}
