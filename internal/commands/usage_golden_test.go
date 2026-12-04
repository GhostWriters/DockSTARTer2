package commands

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"DockSTARTer2/internal/version"
)

var updateUsageGolden = flag.Bool("update-usage", false, "rewrite testdata/usage.golden")

// usageGoldenTargets returns every flag in commandTable and Registry, sorted, plus one
// unknown flag.
func usageGoldenTargets() []string {
	seen := map[string]bool{"--no-such-flag": true}
	for _, e := range commandTable {
		for _, c := range e.Commands {
			for _, f := range c.Flags {
				seen[f] = true
			}
		}
		for _, f := range e.Also {
			seen[f] = true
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
// at 80 columns, as ds2, tags kept.
func usageGolden() string {
	saved, savedCmd := usageTermWidth, version.CommandName
	usageTermWidth = func() int { return 80 }
	version.CommandName = "ds2"
	defer func() { usageTermWidth, version.CommandName = saved, savedCmd }()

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
