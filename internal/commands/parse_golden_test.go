package commands

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var updateParseGolden = flag.Bool("update-parse", false, "rewrite testdata/parse.golden")

// parseGoldenLines returns the command lines the golden test parses: each flag in
// commandTable with no to four words, with a word then a flag, and with =value, then
// the sub-commands and shapes the generated lines don't reach.
func parseGoldenLines() [][]string {
	var flags []string
	for _, e := range commandTable {
		for _, c := range e.Commands {
			flags = append(flags, c.Flags...)
		}
	}
	slices.Sort(flags)
	var lines [][]string
	for _, f := range flags {
		lines = append(lines,
			[]string{f},
			[]string{f, "a"},
			[]string{f, "a", "b"},
			[]string{f, "a", "b", "c", "d"},
			[]string{f, "a", "-l"},
			[]string{f, "-l"},
			[]string{f + "=x"},
			[]string{f + "=x,y", "b"},
			[]string{f, "service:a"},
		)
	}
	for _, sub := range []string{"pull", "up", "down", "stop", "start", "restart", "update", "create", "kill",
		"pause", "unpause", "rm", "run", "status", "generate", "merge", "nope"} {
		lines = append(lines, []string{"-c", sub, "a", "b"}, []string{"-c", sub, "-l"})
	}
	for _, sub := range []string{"main", "config", "options", "options-display", "display", "options-theme",
		"theme", "appearance", "config-app-select", "app-select", "select", "start-config", "start-nope", "nope"} {
		lines = append(lines, []string{"-M", sub, "-l"})
	}
	for _, sub := range []string{"status", "start", "start-ssh", "start-web", "stop", "restart", "disconnect",
		"install", "uninstall", "enable", "disable", "nope"} {
		lines = append(lines,
			[]string{"--server", sub, "1", "", "3", "4", "-l"},
			[]string{"--server", sub, "x", "-l"},
		)
	}
	lines = append(lines,
		[]string{"--server", "disconnect", "1", "web", "-l"},
		[]string{"-h", "-a"}, []string{"-h", "--env-get"}, []string{"-h", "-a", "-l"},
		[]string{"--server-daemon", "-a", "b", "--x"},
		[]string{"-xv=2", "-ya"}, []string{"-fyc", "up"}, []string{"-v:3", "-l"}, []string{"--verbose=2", "-l"},
		[]string{"-v=x", "-l"}, []string{"-y"}, []string{"-y", "-v"}, []string{"-l", "-y"},
		[]string{"a"}, []string{"-l", "a"}, []string{"--nope"}, []string{"-Q"}, []string{"-"},
		[]string{"--tint", "embedded:ansi", "web", "menu:"}, []string{"--tint", "embedded:ansi", "web", "cli:"},
		[]string{"--tint", "embedded:ansi", "nope"}, []string{"--theme-tint", "web", "cli:"},
		[]string{"--theme-ansi-override", "nope"},
		[]string{"--tint-list", "a:", "b", "c:", "-l"},
		[]string{"-c", "update", "-", "sonarr", "+", "service:radarr", "-v"},
		[]string{"-r", "-"}, []string{"-a", "sonarr", "+", "radarr"},
		[]string{"--env-set", "A=1", "B=2", "-l"}, []string{"--env-set=A,1,2", "-l"},
		[]string{"--env-get=A", "B", "-l"}, []string{"--env-get-lower=a"},
	)
	return lines
}

// parseGolden returns each line's groups or parse error.
func parseGolden() string {
	var sb strings.Builder
	for _, line := range parseGoldenLines() {
		fmt.Fprintf(&sb, "=== %q\n", line)
		groups, err := Parse(line)
		var pe *ParseError
		switch {
		case errors.As(err, &pe):
			fmt.Fprintf(&sb, "error at %d, command %q: %s\n", pe.Index, pe.FailingCommand, pe.message())
		case err != nil:
			sb.WriteString("error: " + err.Error() + "\n")
		}
		for _, g := range groups {
			fmt.Fprintf(&sb, "flags %q command %q args %q\n", g.Flags, g.Command, g.Args)
		}
	}
	return sb.String()
}

func TestParseGolden(t *testing.T) {
	path := filepath.Join("testdata", "parse.golden")
	got := parseGolden()
	if *updateParseGolden {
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
				t.Fatalf("parse differs from %s at line %d:\n got: %q\nwant: %q\n(go test -run TestParseGolden -update-parse rewrites it)", path, i+1, g, w)
			}
		}
	}
}
