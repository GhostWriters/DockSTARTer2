package commands

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// TestParseTintArgCounts checks --tint parses with no args (status) and with
// a ref plus optional type/element args.
func TestParseTintArgCounts(t *testing.T) {
	for _, args := range [][]string{
		{"--tint"},
		{"--tint", "embedded:ansi"},
		{"--tint", "embedded:ansi", "web"},
		{"--tint", "embedded:ansi", "web", "menu:"},
		{"--theme-tint", "web"},
	} {
		groups, err := Parse(args)
		if err != nil {
			t.Errorf("Parse(%v): %v", args, err)
			continue
		}
		if len(groups) != 1 || len(groups[0].Args) != len(args)-1 {
			t.Errorf("Parse(%v) = %+v, want one group with %d args", args, groups, len(args)-1)
		}
	}
}

// TestParseTintRejectsExplicitRemoteCLI checks naming the cli element with a
// connection type other than local is still rejected.
func TestParseTintRejectsExplicitRemoteCLI(t *testing.T) {
	if _, err := Parse([]string{"--tint", "embedded:ansi", "web", "cli:"}); err == nil {
		t.Error("--tint embedded:ansi web cli: parsed without error")
	}
}

// A lone "-" is a word, not an option: -c passes it on with the rest of its filter;
// options around it still parse.
func TestParseLoneDashIsAWord(t *testing.T) {
	groups, err := Parse([]string{"-y", "-c", "update", "-", "sonarr", "+", "service:radarr", "-v"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(groups) != 2 || groups[0].Command != "-c" || strings.Join(groups[0].Args, " ") != "update - sonarr + service:radarr" {
		t.Errorf("groups = %+v, want -c with update - sonarr + service:radarr, then -v", groups)
	}
	if !slices.Contains(groups[0].Flags, "-y") {
		t.Errorf("-c flags = %v, want -y", groups[0].Flags)
	}
}

// Commands that take names but no filters refuse filter syntax, the caret on the word.
func TestParseRefusesFiltersElsewhere(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		index int
	}{
		{[]string{"-r", "-"}, 1},
		{[]string{"-a", "sonarr", "+"}, 2},
		{[]string{"--stop", "service:sonarr"}, 1},
		{[]string{"--logs", "service:sonarr"}, 1},
		{[]string{"-s", "radarr", "Service=sonarr"}, 2},
		{[]string{"--status-enable", "-"}, 1},
		{[]string{"--env-appvars", "radarr", "+"}, 2},
	} {
		_, err := Parse(tc.args)
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Index != tc.index || pe.Message != "%c doesn't support filters." {
			t.Errorf("Parse(%v) = %v, want the filters error at %d", tc.args, err, tc.index)
		}
	}
	// Colons that aren't filter keys are left to the commands that take them.
	for _, args := range [][]string{{"--env-set", "SONARR__TAG=develop"}, {"-a", "sonarr"}} {
		if _, err := Parse(args); err != nil {
			t.Errorf("Parse(%v): %v", args, err)
		}
	}
}

func TestVerboseLevelForms(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"-v", "-c", "up"}, 1},
		{[]string{"-vv", "-c", "up"}, 2},
		{[]string{"-v", "-v", "-c", "up"}, 2},
		{[]string{"-v=0", "-c", "up"}, 0},
		{[]string{"--verbose=0", "-c", "up"}, 0},
		{[]string{"-vv", "-v=0", "-c", "up"}, 0},
		{[]string{"-v=4", "-c", "up"}, 4},
		{[]string{"-v:4", "-c", "up"}, 4},
		{[]string{"--verbose=3", "-c", "up"}, 3},
		{[]string{"--verbose:3", "-c", "up"}, 3},
		{[]string{"-v=4", "-v", "-c", "up"}, 5},
		{[]string{"-v", "-v=4", "-c", "up"}, 4},
		{[]string{"-xv=2", "-c", "up"}, 2},
		{[]string{"-vxc", "up"}, 1},
	} {
		groups, err := Parse(tc.args)
		if err != nil {
			t.Errorf("%v: %v", tc.args, err)
			continue
		}
		got := 0
		for _, flag := range groups[0].Flags {
			got, _ = ApplyVerbose(flag, got)
		}
		if got != tc.want {
			t.Errorf("%v: level %d, want %d", tc.args, got, tc.want)
		}
	}
	for _, args := range [][]string{{"-v=x", "-c", "up"}, {"-v=-1", "-c", "up"}, {"-v=", "-c", "up"}, {"-f=2", "-c", "up"}} {
		if _, err := Parse(args); err == nil {
			t.Errorf("%v: want an invalid option error", args)
		}
	}
}

// --env-set=name,value and --env-set name=value give the handler the same name and
// value, whatever commas and = signs the value holds.
func TestParseEnvSetForms(t *testing.T) {
	for _, tc := range []struct{ arg, name, value string }{
		{"--env-set=A,1", "A", "1"},
		{"--env-set=A,=literal", "A", "=literal"},
		{`--env-set=A,"=literal"`, "A", `"=literal"`},
		{"--env-set=A,1,2", "A", "1,2"},
		{"--env-set=A,x=y", "A", "x=y"},
		{"--env-set=A,", "A", ""},
		{"--env-set-lower-literal=a,=b,c", "a", "=b,c"},
	} {
		groups, err := Parse([]string{tc.arg})
		if err != nil {
			t.Errorf("Parse(%q): %v", tc.arg, err)
			continue
		}
		if len(groups) != 1 || len(groups[0].Args) != 1 {
			t.Errorf("Parse(%q) = %+v, want one group with one argument", tc.arg, groups)
			continue
		}
		name, value, _ := strings.Cut(groups[0].Args[0], "=")
		if name != tc.name || value != tc.value {
			t.Errorf("Parse(%q): name %q value %q, want %q %q", tc.arg, name, value, tc.name, tc.value)
		}
	}
}

// --env-set=name,value refuses a name with = in it: the name=value form given to
// the comma form.
func TestParseEnvSetRefusesEqualsInName(t *testing.T) {
	for _, arg := range []string{"--env-set=A=x,y", "--env-set=A=x"} {
		if _, err := Parse([]string{arg}); err == nil {
			t.Errorf("Parse(%q) parsed, want an error", arg)
		}
	}
}
