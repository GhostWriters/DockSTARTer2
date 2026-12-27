package strutil

import (
	"fmt"
	"strings"
	"time"
)

// FormatDuration formats d after an example, as time.Format does with 4 for minutes and 5
// for seconds: "4m05.0s" gives "1m02.3s". A leading 0 or _ pads them, and ".0", ".00" and
// ".000" are fractions. Without minutes in the layout, the seconds are all of d: "5.0s"
// gives "62.3s".
func FormatDuration(d time.Duration, layout string) string {
	if d < 0 {
		d = 0
	}
	totalMs := int64(d.Milliseconds())
	mins := int(totalMs / 60000)
	remMs := totalMs - int64(mins)*60000
	remS := int(remMs / 1000)
	ms := int(remMs % 1000)

	hasMinutes := strings.ContainsAny(layout, "4")

	// Build fractional string and strip it from the layout, replacing with a placeholder.
	const fracPlaceholder = "\x00F"
	fracStr := ""
	if fracIdx := strings.Index(layout, "."); fracIdx >= 0 {
		j := fracIdx + 1
		for j < len(layout) && layout[j] == '0' {
			j++
		}
		if digits := j - (fracIdx + 1); digits > 0 {
			divisor := 1
			for k := digits; k < 3; k++ {
				divisor *= 10
			}
			fracStr = "." + fmt.Sprintf("%0*d", digits, ms/divisor)
			layout = layout[:fracIdx] + fracPlaceholder + layout[j:]
		}
	}

	var result string
	if hasMinutes {
		// time.Format handles 4/04 (minutes) and 5/05 (seconds) natively.
		// _4/_5 (space-pad) are not time.Format tokens — substitute them first.
		layout = strings.ReplaceAll(layout, "_4", fmt.Sprintf("%2d", mins))
		layout = strings.ReplaceAll(layout, "_5", fmt.Sprintf("%2d", remS))
		t := time.Date(0, 1, 1, 0, mins, remS, 0, time.UTC)
		result = t.Format(layout)
	} else {
		// No minutes token — use total seconds, handle all tokens ourselves.
		totalS := int(totalMs / 1000)
		layout = strings.ReplaceAll(layout, "05", fmt.Sprintf("%02d", totalS))
		layout = strings.ReplaceAll(layout, "_5", fmt.Sprintf("%2d", totalS))
		layout = strings.ReplaceAll(layout, "5", fmt.Sprintf("%d", totalS))
		result = layout
	}

	result = strings.ReplaceAll(result, fracPlaceholder, fracStr)
	return result
}
