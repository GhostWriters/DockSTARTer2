package colorutil

import "testing"

func TestHex(t *testing.T) {
	for color, want := range map[string]string{
		"#FF8800": "#ff8800", "ff8800": "#ff8800", " #f80 ": "#ff8800", "f80": "#ff8800",
		"red": "#ff0000", "Red": "#ff0000", "bright-black": "#808080", "grey": "#808080",
		"": "", "#12": "", "#zzz": "", "nosuch": "", "base08": "", "7": "", "default": "",
	} {
		if got := Hex(color); got != want {
			t.Errorf("Hex(%q) = %q, want %q", color, got, want)
		}
	}
}
