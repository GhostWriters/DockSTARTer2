package version

import "testing"

func TestCompare(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"v1.0.0", "1.0.0", 0},
		{"1.0.0", "v1.0.0", 0},
		{"2024.01.01", "2024.01.01", 0},
		{"1.0", "1.0.0", 0},

		{"1.0.1", "1.0.0", 1},
		{"2.0.0", "1.9.9", 1},
		{"1.10.0", "1.9.0", 1},
		{"2024.01.20.1", "2024.01.20", 1},
		{"2024.01.20.2", "2024.01.20.1", 1},
		{"v1.20261224.10", "v1.20261224.9", 1},

		// A suffix is older than none.
		{"1.0.0", "1.0.0-beta", 1},
		{"1.0.0-rc", "1.0.0-beta", 1},
		{"1.0.0-rc.10", "1.0.0-rc.9", 1},
		{"1.0.0-rc.1", "1.0.0-rc", 1},
		{"2024.01.20.1", "2024.01.20.1-feat", 1},

		// The numbers before a suffix compare as numbers.
		{"v2.20260419.13-Prerelease", "v2.20260419.9-Prerelease", 1},
		{"v2.20260419.13-Prerelease", "v2.20260419.13-Prerelease", 0},
	}
	for _, tt := range tests {
		if got := Compare(tt.a, tt.b); got != tt.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
		if got := Compare(tt.b, tt.a); got != -tt.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tt.b, tt.a, got, -tt.want)
		}
	}
}
