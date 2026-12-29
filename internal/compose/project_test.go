package compose

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
)

// A .env file that compose can't parse is an error, not a project with empty variables.
func TestLoadProjectVars(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My Compose")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	conf := config.AppConfig{ComposeDir: dir}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(constants.ComposeFileName, "services:\n  app:\n    image: app:${TAG?}\n")
	write(constants.ComposeOverrideFileName, "services:\n  extra:\n    image: extra\n")

	write(constants.EnvFileName, "TAG='1'\n")
	project, err := loadMergedProject(context.Background(), conf)
	if err != nil {
		t.Fatal(err)
	}
	if got := project.Services["app"].Image; got != "app:1" {
		t.Errorf("app's image is %q", got)
	}
	if len(project.Services) != 2 || len(project.ComposeFiles) != 2 {
		t.Errorf("got services %v from files %v", project.ServiceNames(), project.ComposeFiles)
	}
	if project.Name != "mycompose" {
		t.Errorf("the project's name is %q", project.Name)
	}

	write(constants.EnvFileName, "TAG='1'\nCOMPOSE_PROJECT_NAME=other\n")
	if project, err = loadMergedProject(context.Background(), conf); err != nil || project.Name != "other" {
		t.Errorf("the project's name isn't the one that was set: %v", err)
	}

	write(constants.EnvFileName, "TAG='it'\"'\"'s'\n")
	if _, err := loadMergedProject(context.Background(), conf); err == nil || !strings.Contains(err.Error(), constants.EnvFileName) {
		t.Errorf("got error %v for a .env file that can't be read", err)
	}
}

// A literal $ in a template or a variable file survives the merge into docker-compose.yml.
func TestMergedYAMLKeepsDollarSigns(t *testing.T) {
	conf := config.AppConfig{ComposeDir: t.TempDir()}
	file := func(name, text string) string {
		t.Helper()
		path := filepath.Join(conf.ComposeDir, name)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	file(constants.EnvFileName, "NAME='a$b'\n")
	file(".env.app.app", "PASSWORD='pa$word$$1'\nHASH='$2y$10$abc'\n")
	template := file("app.yml", "services:\n  app:\n    image: app\n    command: echo $$HOME $${HOME}\n    env_file: .env.app.app\n    environment:\n      - NAME=${NAME?}\n")

	project, err := loadProject(context.Background(), conf, []string{template})
	if err != nil {
		t.Fatal(err)
	}
	data, err := mergedYAML(project)
	if err != nil {
		t.Fatal(err)
	}
	file(constants.ComposeFileName, string(data))
	if project, err = loadMergedProject(context.Background(), conf); err != nil {
		t.Fatalf("%v in\n%s", err, data)
	}
	app := project.Services["app"]
	if got := strings.Join(app.Command, " "); got != "echo $HOME ${HOME}" {
		t.Errorf("the command is %q", got)
	}
	for name, want := range map[string]string{"NAME": "a$b", "PASSWORD": "pa$word$$1", "HASH": "$2y$10$abc"} {
		if got := app.Environment[name]; got == nil || *got != want {
			t.Errorf("%s isn't %q in\n%s", name, want, data)
		}
	}
}

func TestCommandTexts(t *testing.T) {
	for _, tt := range []struct{ command, apps, question, yes, no string }{
		{"up", "", "Start containers for all enabled services?", "Starting containers for all enabled services.", "Not starting containers for all enabled services."},
		{"up", "Plex", "Start: Plex?", "Starting: Plex.", "Not starting: Plex."},
		{"pull", "Plex, Sonarr", "Pull the latest images for: Plex, Sonarr?", "Pulling the latest images for: Plex, Sonarr.", "Not pulling the latest images for: Plex, Sonarr."},
		{"rm", "", "Remove stopped containers?", "Removing stopped containers.", "Not removing stopped containers."},
		{"run", "backup", "Run job: backup?", "Running job: backup.", "Not running job: backup."},
		{"generate", "", "Merge enabled app templates to 'x.yml'?", "Merging enabled app templates to 'x.yml'.", "Not merging enabled app templates to 'x.yml'."},
	} {
		question, yes, no := commandTextFor(tt.command, tt.apps, "x.yml")
		if question != tt.question || yes != tt.yes || no != tt.no {
			t.Errorf("%s %s: got %q, %q, %q", tt.command, tt.apps, question, yes, no)
		}
	}
	for command := range commandTexts {
		if text := semstyle.ToPlain(YesNotice(command, "Plex")); strings.Contains(text, "%") {
			t.Errorf("%s: %q", command, text)
		}
	}
}
