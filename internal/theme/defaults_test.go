package theme

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	semtheme "github.com/GhostWriters/semstyle/theme"

	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/config"
)

func TestFileDefaults(t *testing.T) {
	tf, err := semtheme.Parse([]byte(`
[defaults]
tab_layout = "stacked"
borders = false
border_color = 1
shadow_level = 9
logo = "none"
spinner = "maybe"
panel = "system"
bordres = true
`))
	if err != nil {
		t.Fatal(err)
	}
	defaults, err := FileDefaults(tf)
	if want := []string{"borders", "border_color", "tab_layout"}; !slices.Equal(defaults.Keys, want) {
		t.Errorf("got defaults for %q, want %q", defaults.Keys, want)
	}
	want := []string{
		"its default for 'spinner' must be true or false",
		"its default for 'shadow_level' must be 0 to 4",
		"its default for 'logo' must be text, original, autocolor, or theme",
		"a theme can't have a default for 'bordres'",
		"a theme can't have a default for 'panel'",
	}
	if err == nil || err.Error() != strings.Join(want, "\n") {
		t.Errorf("got the error %q, want %q", err, want)
	}

	a := config.DefaultConfig().Appearance.Web
	changed := a
	defaults.ApplyTo(&changed)
	for _, setting := range config.AppearanceSettings {
		if got := changed.Get(setting.Key) != a.Get(setting.Key); got != slices.Contains(defaults.Keys, setting.Key) {
			t.Errorf("%s: changed is %v", setting.Key, got)
		}
	}
	var shown []string
	defaults.Each(func(name, value string) { shown = append(shown, name+"="+value) })
	if got, want := fmt.Sprint(shown), "[Borders=no Border Color=1 Tab Layout=stacked]"; got != want {
		t.Errorf("shown as %s, want %s", got, want)
	}
}

// TestBuiltInThemes checks that nothing's wrong in the built-in themes, and that the
// template shows all settings a theme can have a default for.
func TestBuiltInThemes(t *testing.T) {
	names, err := assets.ListThemes()
	if err != nil || !slices.Contains(names, DefaultName) {
		t.Fatalf("got the themes %q (%v)", names, err)
	}
	for _, name := range append(names, ".TEMPLATE") {
		tf, err := GetThemeFile(name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := FileDefaults(tf); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	template, err := assets.GetTheme(".TEMPLATE")
	if err != nil {
		t.Fatal(err)
	}
	_, table, _ := strings.Cut(string(template), "\n[defaults]")
	for _, setting := range config.AppearanceSettings {
		if found := regexp.MustCompile(`(?m)^#? *` + setting.Key + ` *=`).MatchString(table); found != setting.Themed {
			t.Errorf("the template has %s: %v, want %v", setting.Key, found, setting.Themed)
		}
	}
}

func TestApplyToNewConfig(t *testing.T) {
	conf := config.DefaultConfig()
	conf.Appearance.Local.Theme = "MyOldDialogTheme"
	conf.Appearance.SSH.Theme = "Debian"
	for _, ct := range config.ConnTypes {
		conf.Appearance.Ptr(ct).MenuBrackets = false
		conf.Appearance.Ptr(ct).BorderColor = 1
	}
	applyToNewConfig(&conf, map[string]bool{"ui.theme": true, "ui.border_color": true})
	if a := conf.Appearance.Local; a.Theme != DefaultName || a.BorderColor != 1 {
		t.Errorf("Local: theme %q, border color %d", a.Theme, a.BorderColor)
	}
	if a := conf.Appearance.SSH; a.Theme != "Debian" || !a.MenuBrackets || a.BorderColor != 1 {
		t.Errorf("SSH: theme %q, menu brackets %v, border color %d", a.Theme, a.MenuBrackets, a.BorderColor)
	}
}
