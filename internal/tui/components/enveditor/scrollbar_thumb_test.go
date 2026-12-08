package enveditor

import (
	"testing"

	"DockSTARTer2/internal/displayengine/classic"
)

func TestScrollbarThumbStartMatchesTheDrawnThumb(t *testing.T) {
	for _, c := range []struct{ total, visible int }{{20, 5}, {100, 7}, {13, 12}, {50, 3}} {
		trackH := c.visible - 2
		thumbH := max(1, trackH*c.visible/c.total)
		maxOff := c.total - c.visible
		for off := 0; off <= maxOff; off++ {
			info := classic.ComputeScrollbarInfo(c.total, c.visible, off, c.visible)
			if got, want := 1+scrollbarThumbStart(trackH, thumbH, off, maxOff), info.ThumbStart; got != want {
				t.Errorf("total %d visible %d offset %d: thumb at row %d, drawn at %d", c.total, c.visible, off, got, want)
			}
		}
	}
}
