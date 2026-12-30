package appenv

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/paths"
)

// TestDisplayName checks the name shown for an app, and where a .meta.toml file has a
// placeholder for it.
func TestDisplayName(t *testing.T) {
	state, templates := paths.StateHomeOverride, paths.TemplatesDirOverride
	paths.StateHomeOverride, paths.TemplatesDirOverride = t.TempDir(), t.TempDir()
	t.Cleanup(func() {
		paths.StateHomeOverride, paths.TemplatesDirOverride = state, templates
		InvalidateAppMetaCache()
	})
	write := func(app, label, meta string) {
		t.Helper()
		folder := filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, app)
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		labels := "services:\n  " + app + "<__instance>:\n    labels:\n      com.dockstarter.appinfo.nicename: \"" + CapitalizeFirstLetter(app) + "<__Instance>\"\n"
		if label != "" {
			labels += "      com.dockstarter.appinfo.displayname: \"" + label + "\"\n"
		}
		for name, text := range map[string]string{".labels.yml": labels, ".meta.toml": meta} {
			if err := os.WriteFile(filepath.Join(folder, app+name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	texts := `description = "Runs <App Name>"
["PLUS<__INSTANCE>__PORT"]
helpline = "Port of <App Name>"
[["PLUS<__INSTANCE>__PORT".options]]
value = "'1'"
label = "<App Name>'s"
help = "As <App Name> has it"
`
	for _, tt := range []struct{ label, meta, app, display, inTexts string }{
		{"", `displayname = "Plus+"`, "PLUS", "Plus+", "Plus+"},
		{"Plus+", "", "PLUS", "Plus+", "Plus+"},
		{"Plus+", "", "PLUS__4K", "Plus__4K", "Plus+"},
		{"{{|App|}}Plus+", "", "PLUS", "Plus", "Plus"},
		{"Plus Old", `displayname = "Plus+"`, "PLUS", "Plus+", "Plus+"},
		{"", `displayname = "Plus+"`, "PLUS__4K", "Plus__4K", "Plus+"},
		{"", "", "PLUS", "Plus", "Plus"},
		{"", "", "PLUS__4K", "Plus__4K", "Plus"},
		{"", `displayname = ""`, "PLUS", "Plus", "Plus"},
		{"", `displayname = "{{|App|}}Plus+"`, "PLUS", "Plus", "Plus"},
		{"", `displayname = "Plus\nmore"`, "PLUS", "Plus", "Plus"},
	} {
		InvalidateAppMetaCache()
		write("plus", tt.label, "[app]\n"+tt.meta+"\n"+texts)
		if got := GetDisplayName(t.Context(), tt.app); got != tt.display {
			t.Errorf("%s with %s is shown as %q, want %q", tt.app, tt.meta, got, tt.display)
		}
		meta, err := LoadAppMeta(t.Context(), tt.app)
		if err != nil || meta == nil {
			t.Fatalf("%s: %v, %v", tt.app, meta, err)
		}
		v := meta.Variables[tt.app+"__PORT"]
		if len(v.Options) != 1 {
			t.Fatalf("%s: options %v", tt.app, v.Options)
		}
		got := []string{meta.App.Description, v.HelpLine, v.Options[0].Display, v.Options[0].Help}
		for i, want := range []string{"Runs " + tt.inTexts, "Port of " + tt.inTexts, tt.inTexts + "'s", "As " + tt.inTexts + " has it"} {
			if got[i] != want {
				t.Errorf("%s with %s: %q, want %q", tt.app, tt.meta, got[i], want)
			}
		}
	}
	write("plus", "Plus+", "")
	if err := os.Remove(filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, "plus", "plus.meta.toml")); err != nil {
		t.Fatal(err)
	}
	InvalidateAppMetaCache()
	if got := GetDisplayName(t.Context(), "PLUS"); got != "Plus+" {
		t.Errorf("without a .meta.toml file it's shown as %q, want the label's %q", got, "Plus+")
	}
	if got := GetNiceName(t.Context(), "PLUS"); got != "Plus" {
		t.Errorf("the nice name is %q, want %q", got, "Plus")
	}
}

// TestDisplayNameInHeadings checks the headings of an app's variables have its display name,
// while those of its instances, and of an app that the user defines, have the nice name.
func TestDisplayNameInHeadings(t *testing.T) {
	f := newTestFolders(t)
	f.template("home", "home.labels.yml", "services:\n  home<__instance>:\n    labels:\n      com.dockstarter.appinfo.displayname: \"Home (New)\"\n      com.dockstarter.appinfo.nicename: \"Home<__Instance>\"\n")
	f.template("home", "home.yml", "services:\n")
	InvalidateAppMetaCache()
	t.Cleanup(InvalidateAppMetaCache)
	titles := func(lines []string) (titles []string) {
		for _, part := range strings.Split("\n"+strings.Join(lines, "\n")+"\n", "\n###\n") {
			titles = append(titles, strings.ReplaceAll(strings.TrimPrefix(part, "### "), "\n### ", " | "))
		}
		return titles[1:]
	}
	for _, tt := range []struct{ app, enabled, want string }{
		{"HOME", "HOME__ENABLED='true'", "Home (New) | Name in commands: Home"},
		{"HOME", "HOME__ENABLED='false'", "Home (New) (Disabled) | Name in commands: Home"},
		{"HOME__4K", "HOME__4K__ENABLED='true'", "Home__4K"},
		{"HOME", "", "Home (User Defined)"},
	} {
		got := titles(FormatLinesCore(t.Context(), nil, nil, []string{tt.enabled}, tt.app, "", "", time.Time{}, ".env"))
		if len(got) == 0 || got[0] != tt.want {
			t.Errorf("%s with %q has the headings %q, want %q", tt.app, tt.enabled, got, tt.want)
		}
	}
	got := titles(FormatLinesCore(t.Context(), []string{"HOME__MINE='1'"}, []string{}, []string{"HOME__ENABLED='true'"}, "HOME", "", "", time.Time{}, ".env"))
	if want := "Home (New) (User Defined Variables)"; !slices.Contains(got, want) {
		t.Errorf("the headings are %q, want %q", got, want)
	}

	for heading, want := range map[string]bool{
		"### Home (New)":                          true,
		"### Home (New) (Disabled)":               true,
		"### Home (New) (User Defined Variables)": true,
		"### Home":                           true,
		"### HOME [*DEPRECATED*] (Disabled)": true,
		"### Home (Newer)":                   false,
		"### Home Assistant":                 false,
		"### Home__4K":                       false,
	} {
		if got := headingExists(t.Context(), []string{"###", heading, "###"}, "HOME"); got != want {
			t.Errorf("%q is a heading for the app: %v, want %v", heading, got, want)
		}
	}
	if headingExists(t.Context(), []string{"### Home (New)"}, "HOME__4K") {
		t.Error("the app's heading counts for its instance")
	}
}
