package colorutil

import (
	"regexp"
	"strings"

	"github.com/GhostWriters/semstyle"
)

var hexColor = regexp.MustCompile(`^#?(?:([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})|([0-9a-f])([0-9a-f])([0-9a-f]))$`)

// Hex returns a color a user names, "red", "#f80" or "ff8800", as "#rrggbb", or "" if
// there is none with that name. The names are the same color everywhere, unlike the
// terminal's colors of the same name.
func Hex(color string) string {
	color = strings.ToLower(strings.TrimSpace(color))
	if m := hexColor.FindStringSubmatch(color); m != nil {
		return "#" + m[1] + m[2] + m[3] + m[4] + m[4] + m[5] + m[5] + m[6] + m[6]
	}
	if strings.HasPrefix(color, "#") {
		return ""
	}
	return semstyle.GetHexForColor(color)
}
