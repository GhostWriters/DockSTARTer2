package theme

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	semstyle "github.com/GhostWriters/semstyle/lg"
	semtheme "github.com/GhostWriters/semstyle/theme"

	"DockSTARTer2/internal/paths"
)

// userThemes makes a folder of user themes with the given files, by their name
// without the extension, and an empty state folder.
func userThemes(t *testing.T, files map[string]string) {
	t.Helper()
	config, state := paths.ConfigHomeOverride, paths.StateHomeOverride
	t.Cleanup(func() { paths.ConfigHomeOverride, paths.StateHomeOverride = config, state })
	paths.ConfigHomeOverride, paths.StateHomeOverride = t.TempDir(), t.TempDir()
	for name, content := range files {
		file := filepath.Join(paths.GetThemesDir(), name+Ext)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

const (
	redTheme   = "[metadata]\nname = \"Red One\"\n[styles]\nDialog = \"{{[red]}}\"\n"
	greenTheme = "[styles]\nDialog = \"{{[green]}}\"\n"
	badTheme   = "[metadata]\nname = \"Bad\"\n[styles]\nDialog = \n"
	loopTheme  = "[metadata]\nname = \"Loop\"\n[styles]\nDialog = \"{{|Border|}}\"\nBorder = \"{{|Dialog|}}\"\n"
)

func dialog(prefix string) string {
	if prefix != "" {
		prefix = semtheme.PrefixTag(prefix, "")
	}
	return strings.TrimRight(semstyle.GetRawTagCodeWithPrefix("Dialog", prefix), ":")
}

// TestLoadStyles checks that a style is the one of the theme loaded last for its
// prefix, with or without the "_" that Load adds to that.
func TestLoadStyles(t *testing.T) {
	userThemes(t, map[string]string{"Red": redTheme, "Green": greenTheme})
	t.Cleanup(func() { Unload("Test3") })
	for _, name := range []string{"Red", "Green", "Red"} {
		if err := errors.Join(Load("user:"+name, "Test3"), Load("user:"+name, "")); err != nil {
			t.Fatal(err)
		}
		want := semstyle.ToColor(strings.ToLower(name))
		semstyle.SetActiveThemePrefix("Test3_")
		got := ThemeSemanticRawStyle("Dialog").GetForeground()
		semstyle.SetActiveThemePrefix("")
		if got != want {
			t.Errorf("%s with a prefix: got %v, want %v", name, got, want)
		}
		if got := ThemeSemanticRawStyle("Dialog").GetForeground(); got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestLoad(t *testing.T) {
	userThemes(t, map[string]string{"Red": redTheme, "Mine/Green": greenTheme, "Bad": badTheme, "Loop": loopTheme})
	if err := Load(DefaultName, ""); err != nil {
		t.Fatal(err)
	}
	standard := dialog("")

	if err := Load("user:Red", ""); err != nil || dialog("") != "red" {
		t.Errorf("user:Red: Dialog is %q (%v)", dialog(""), err)
	}
	if ThemeSemanticRawStyle("Dialog").GetForeground() == nil {
		t.Error("Dialog has no color")
	}
	for prefix, name := range map[string]string{"Test1_": "user:Mine/Green", "Test2": "file:" + filepath.Join(paths.GetThemesDir(), "Mine", "Green"+Ext)} {
		if err := Load(name, prefix); err != nil || dialog(prefix) != "green" {
			t.Errorf("%s with the prefix %s: Dialog is %q (%v)", name, prefix, dialog(prefix), err)
		}
	}
	if err := Load("user:Bad", "Test1_"); err == nil || !strings.Contains(err.Error(), "line 4, column") || dialog("Test1_") != "green" {
		t.Errorf("user:Bad with a prefix: Dialog is %q (%v)", dialog("Test1_"), err)
	}

	// Without its file, or with something wrong in it, something else takes its place.
	if err := os.Remove(filepath.Join(paths.GetThemesDir(), "Red"+Ext)); err != nil {
		t.Fatal(err)
	}
	if err := Load("user:Red", ""); !errors.Is(err, fs.ErrNotExist) || dialog("") != "red" {
		t.Errorf("user:Red without its file: Dialog is %q (%v)", dialog(""), err)
	}
	for _, name := range []string{"user:Bad", "user:Loop", "Red"} {
		if err := Load(name, ""); err == nil || dialog("") != standard {
			t.Errorf("%s: Dialog is %q, want %q (%v)", name, dialog(""), standard, err)
		}
	}

	// Other prefixes have kept theirs all along.
	for _, prefix := range []string{"Test1_", "Test2"} {
		if dialog(prefix) != "green" {
			t.Errorf("Dialog with the prefix %s is %q", prefix, dialog(prefix))
		}
		if Unload(prefix); dialog(prefix) == "green" {
			t.Errorf("Unload left the tags with the prefix %s", prefix)
		}
	}
	if err := Load(DefaultName, ""); err != nil || dialog("Test2") == "green" {
		t.Errorf("Dialog is back: %q (%v)", dialog("Test2"), err)
	}
}

// TestLoadKeepsCopy checks that the file with the copy of the theme always has the
// theme's own content, whatever another process left in it.
func TestLoadKeepsCopy(t *testing.T) {
	userThemes(t, map[string]string{"Red": redTheme, "Bad": badTheme})
	copied := paths.GetActiveThemeFile()
	if err := os.MkdirAll(filepath.Dir(copied), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, []byte(greenTheme), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Load("user:Red", ""); err != nil || dialog("") != "red" {
		t.Errorf("Dialog is %q (%v)", dialog(""), err)
	}
	if err := Load("user:Bad", ""); err == nil {
		t.Error("no error for user:Bad")
	}
	if data, _ := os.ReadFile(copied); string(data) != redTheme {
		t.Errorf("the copy has %q", data)
	}
	if entries, _ := os.ReadDir(filepath.Dir(copied)); len(entries) != 1 {
		t.Errorf("the state folder has %d entries, want only the copy", len(entries))
	}
}

func TestList(t *testing.T) {
	userThemes(t, map[string]string{
		"Red": redTheme, "Mine/Old/Green": greenTheme, "Mine/Red": redTheme, "Bad": badTheme, "Loop": loopTheme,
		".TEMPLATE": greenTheme, ".Trash/Red": redTheme,
	})
	list := func(current string) (names, invalid []string) {
		themes, err := List(current)
		if err != nil {
			t.Error(err)
		}
		for _, theme := range themes {
			if !theme.IsUserTheme {
				continue
			}
			names = append(names, theme.ConfigValue+" "+theme.Name)
			if theme.IsInvalid {
				invalid = append(invalid, theme.ConfigValue)
			}
		}
		return names, invalid
	}
	names, invalid := list("user:Red")
	want := []string{"user:Bad user:Bad", "user:Loop user:Loop", "user:Mine/Old/Green user:Mine/Old/Green", "user:Mine/Red user:Mine/Red One", "user:Red user:Red One"}
	if !slices.Equal(names, want) || !slices.Equal(invalid, []string{"user:Bad", "user:Loop"}) {
		t.Errorf("got %q, invalid %q; want %q", names, invalid, want)
	}
	if names, _ := list("user:.TEMPLATE"); !slices.Contains(names, "user:.TEMPLATE user:.TEMPLATE") {
		t.Errorf("the hidden theme in use isn't listed: %q", names)
	}

	userThemes(t, nil)
	if themes, err := List(""); err != nil || len(themes) == 0 {
		t.Errorf("got %d themes without a folder for user themes (%v)", len(themes), err)
	}
}

func TestFileStemFromURI(t *testing.T) {
	for uri, want := range map[string]string{
		"DockSTARTer":               "DockSTARTer",
		"DockSTARTer.ds2theme":      "DockSTARTer",
		"user:Mine/Green":           "Mine/Green",
		"user:Mine/Green.ds2theme":  "Mine/Green",
		"file:/some/Green.ds2theme": "Green",
	} {
		if got := FileStemFromURI(uri); got != want {
			t.Errorf("FileStemFromURI(%q) = %q, want %q", uri, got, want)
		}
	}
}
