package commands

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var updateUsageGolden = flag.Bool("update-usage", false, "rewrite testdata/usage.golden")

// usageGoldenTargets returns every flag help knows or Registry has, sorted, plus one
// unknown flag.
func usageGoldenTargets() []string {
	src, _ := os.ReadFile("usage.go")
	seen := map[string]bool{"--no-such-flag": true}
	for _, m := range regexp.MustCompile(`(?s)match\((.*?)\)\s*\{`).FindAllSubmatch(src, -1) {
		for _, f := range regexp.MustCompile(`"([^"]+)"`).FindAllSubmatch(m[1], -1) {
			seen[string(f[1])] = true
		}
	}
	for f := range Registry {
		seen[f] = true
	}
	out := make([]string, 0, len(seen))
	for f := range seen {
		out = append(out, f)
	}
	slices.Sort(out)
	return out
}

// usageGolden returns the full help from its Usage line on, and -h of every target,
// at 80 columns, tags kept.
func usageGolden() string {
	saved := usageTermWidth
	usageTermWidth = func() int { return 80 }
	defer func() { usageTermWidth = saved }()

	var sb strings.Builder
	full := GetUsage("", false)
	sb.WriteString("=== -h\n" + full[strings.Index(full, "Usage:"):] + "\n")
	for _, target := range usageGoldenTargets() {
		sb.WriteString("=== -h " + target + "\n" + GetUsage(target, true) + "\n")
	}
	return sb.String()
}

func TestUsageGolden(t *testing.T) {
	path := filepath.Join("testdata", "usage.golden")
	got := usageGolden()
	if *updateUsageGolden {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		gl, wl := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := range max(len(gl), len(wl)) {
			g, w := "", ""
			if i < len(gl) {
				g = gl[i]
			}
			if i < len(wl) {
				w = wl[i]
			}
			if g != w {
				t.Fatalf("help differs from %s at line %d:\n got: %q\nwant: %q\n(go test -run TestUsageGolden -update-usage rewrites it)", path, i+1, g, w)
			}
		}
	}
}
