package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/paths"
)

// readFile returns a file's content, or "" when it can't be read.
func readFile(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

func TestAppTemplateExtract(t *testing.T) {
	useTempFolders(t)
	config.LoadAppConfig() // has the user's templates be in the compose folder
	writeFile(t, filepath.Join(paths.GetTemplatesDir(), ".apps", "radarr", "radarr.yml"), "new")
	writeFile(t, filepath.Join(paths.GetTemplatesDir(), ".apps", "radarr", "more", "a.txt"), "a")
	folder := filepath.Join(paths.GetUserAppsDir(), "mine.d", "radarr")

	if out, err := runLine(t, "--app-template-extract", "Radarr", "user:mine"); err != nil || !strings.Contains(out, "(2 files)") {
		t.Fatalf("extract: %q, %v", out, err)
	}
	if got := readFile(filepath.Join(folder, "radarr.yml")) + readFile(filepath.Join(folder, "more", "a.txt")); got != "newa" {
		t.Errorf("the copied files have %q, want %q", got, "newa")
	}

	mine := filepath.Join(folder, "mine.txt")
	writeFile(t, mine, "mine")
	if _, err := runLine(t, "--app-template-extract", "radarr", "user:mine"); err == nil || readFile(mine) == "" {
		t.Errorf("without -f, an existing template was replaced (%v)", err)
	}
	if _, err := runLine(t, "-f", "--app-template-extract", "radarr", "user:mine.d"); err != nil || readFile(mine) != "" {
		t.Errorf("with -f, the existing template wasn't replaced (%v)", err)
	}
}

func TestAppTemplateNew(t *testing.T) {
	useTempFolders(t)
	config.LoadAppConfig()
	writeFile(t, filepath.Join(paths.GetTemplatesDir(), ".apps", ".TEMPLATE", "appname.yml"), "<appname> <APPNAME> <AppName> <__instance> appname")
	if _, err := runLine(t, "--app-template-new", "MyApp"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(paths.GetUserAppsDir(), "myapp", "myapp.yml")
	if got, want := readFile(file), "myapp MYAPP MyApp <__instance> appname"; got != want {
		t.Errorf("%s has %q, want %q", file, got, want)
	}
	if _, err := runLine(t, "-f", "--app-template-new", "myapp"); err == nil {
		t.Error("an existing template was replaced")
	}
}

func TestAppTemplateNewDisplayName(t *testing.T) {
	useTempFolders(t)
	config.LoadAppConfig()
	writeFile(t, filepath.Join(paths.GetTemplatesDir(), ".apps", ".TEMPLATE", "README.md"), "# <App Name> (<AppName>)")
	for _, tt := range []struct {
		args         []string
		folder, want string
	}{
		{[]string{"One"}, "one", "# One (One)"},
		{[]string{"TwoPlus", "name:Two+"}, "twoplus", "# Two+ (TwoPlus)"},
		{[]string{"Three", "name:Number Three", "user:mine"}, "mine.d/three", "# Number Three (Three)"},
		{[]string{"Four", "user:mine", "name:Number Four"}, "mine.d/four", "# Number Four (Four)"},
	} {
		if _, err := runLine(t, append([]string{"--app-template-new"}, tt.args...)...); err != nil {
			t.Errorf("%q: %v", tt.args, err)
		}
		if got := readFile(filepath.Join(paths.GetUserAppsDir(), filepath.FromSlash(tt.folder), "README.md")); got != tt.want {
			t.Errorf("%q: the file has %q, want %q", tt.args, got, tt.want)
		}
	}
	for _, args := range [][]string{{"Five", "name:"}, {"Five", `name:a"b`}, {"Five", "name:{{|App|}}x"}, {"Five", "Number Five"}} {
		if _, err := runLine(t, append([]string{"--app-template-new"}, args...)...); err == nil {
			t.Errorf("%q wasn't refused", args)
		}
	}
}

func TestAppTemplateRefusals(t *testing.T) {
	useTempFolders(t)
	for _, command := range []string{"--app-template-extract", "--app-template-new"} {
		for _, args := range [][]string{{"radarr__4k"}, {"bad-name"}, {"4radarr"}, {".TEMPLATE"}, {"radarr", "folder"}, {"radarr", "user:../x"}, {"radarr", `user:x\..`}} {
			if filepath.Separator == '/' && strings.Contains(args[len(args)-1], `\`) {
				continue
			}
			out, err := runLine(t, append([]string{command}, args...)...)
			if err == nil || strings.Contains(err.Error(), "not found") {
				t.Errorf("%s %q: %q, %v; want it refused", command, args, out, err)
			}
		}
	}
}
