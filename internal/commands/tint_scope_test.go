package commands

import (
	"slices"
	"testing"

	"DockSTARTer2/internal/config"
)

func TestParseConnTypes(t *testing.T) {
	for arg, want := range map[string][]string{
		"local":        {"local"},
		"web:":         {"web"},
		"web, ssh":     {"ssh", "web"},
		"all":          {"local", "ssh", "web"},
		"ssh,all":      {"local", "ssh", "web"},
		"":             nil,
		"local,":       nil,
		"telnet":       nil,
		"local,telnet": nil,
	} {
		got, err := parseConnTypes(arg)
		if !slices.Equal(got, want) || (err == nil) != (want != nil) {
			t.Errorf("parseConnTypes(%q) = %v, %v; want %v", arg, got, err, want)
		}
	}
}

func TestParseTintScope(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
		bad  int
	}{
		{nil, "Local (menu), SSH Server (menu), Web Server (menu)", -1},
		{[]string{"", ""}, "Local (menu), SSH Server (menu), Web Server (menu)", -1},
		{[]string{"cli"}, "Local (cli)", -1},
		{[]string{"cli:", "all"}, "Local (cli)", -1},
		{[]string{"web", "menu:"}, "Web Server (menu)", -1},
		{[]string{"programbox,menu", "web,local"}, "Local (menu, programbox), Web Server (menu, programbox)", -1},
		{[]string{"cli,menu,local"}, "Local (menu, cli)", -1},
		{[]string{"all", "all"}, "Local (menu), SSH Server (menu), Web Server (menu)", -1},
		{[]string{"cli", "web"}, "", 1},
		{[]string{"ssh,local", "cli"}, "", 0},
		{[]string{"menu", "tty"}, "", 1},
	} {
		scope, bad, err := parseTintScope(tt.args, []string{"menu"})
		if bad != tt.bad || (err != nil) != (bad >= 0) || scope.String() != tt.want {
			t.Errorf("parseTintScope(%q) = %s, %d, %v; want %s, %d", tt.args, scope, bad, err, tt.want, tt.bad)
		}
	}
}

func TestTintScopeUpdate(t *testing.T) {
	useTempFolders(t)
	scope, _, err := parseTintScope([]string{"cli,menu"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := scope.update(func(e *config.AnsiElementColors) { e.Base08 = "#123456" }); err != nil {
		t.Fatal(err)
	}
	appearance := config.LoadAppConfig().Appearance
	for _, ct := range config.ConnTypes {
		for _, element := range tintElements {
			want := ""
			if element == "menu" || element == "cli" && ct == "local" {
				want = "#123456"
			}
			if colors := appearance.ForConnType(ct).AnsiColors.Element(element); colors.Base08 != want {
				t.Errorf("%s %s: red is %q, want %q", ct, element, colors.Base08, want)
			}
		}
	}
}
