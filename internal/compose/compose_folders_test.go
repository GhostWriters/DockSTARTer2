package compose

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/GhostWriters/semstyle"
	"github.com/compose-spec/compose-go/v2/types"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/system"
)

// folderSetup returns a config whose .env has the lines env, in a new home folder.
func folderSetup(t *testing.T, env ...string) (conf config.AppConfig, home string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for override, folder := range map[*string]string{
		&paths.ConfigHomeOverride:   "config",
		&paths.StateHomeOverride:    "state",
		&paths.TemplatesDirOverride: "templates",
	} {
		prev := *override
		*override = filepath.Join(home, folder)
		t.Cleanup(func() { *override = prev })
	}
	conf.ComposeDir = filepath.Join(home, "compose")
	text := strings.Join(env, "\n") + "\n"
	writeTestFile(t, filepath.Join(conf.ComposeDir, constants.EnvFileName), strings.ReplaceAll(text, "HOME/", filepath.ToSlash(home)+"/"))
	return conf, home
}

func writeTestFile(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// folderProject returns a project with services that each mount the folders given.
func folderProject(services map[string][]string) *types.Project {
	project := &types.Project{Services: types.Services{}}
	for name, folders := range services {
		service := types.ServiceConfig{Name: name}
		for _, folder := range folders {
			service.Volumes = append(service.Volumes, types.ServiceVolumeConfig{Type: types.VolumeTypeBind, Source: folder})
		}
		project.Services[name] = service
	}
	return project
}

// noQuestions returns a context that fails the test when something is asked.
func noQuestions(t *testing.T) context.Context {
	return console.WithConfirmFunc(t.Context(), func(_, question string, _ bool) bool {
		t.Errorf("asked %q", question)
		return false
	})
}

// existing returns those of folders that are in home.
func existing(home string, folders ...string) (got []string) {
	for _, folder := range folders {
		if dirExists(filepath.Join(home, folder)) {
			got = append(got, folder)
		}
	}
	return got
}

func TestPrepareFolders(t *testing.T) {
	conf, home := folderSetup(t,
		"HOME='HOME/'",
		"DOCKER_VOLUME_CONFIG='HOME/appdata'",
		"PLEX__ENABLED='true'",
		"SONARR__4K__ENABLED='true'",
		"RADARR__ENABLED='true'",
	)
	for _, app := range []string{"plex", "sonarr", "radarr"} {
		writeTestFile(t, filepath.Join(home, "templates", ".apps", app, app+".folders"), "${DOCKER_VOLUME_CONFIG?}/"+app+"<__instance>\n")
		writeTestFile(t, filepath.Join(home, "templates", ".apps", app, ".env"), "")
	}
	// A file is there already.
	writeTestFile(t, filepath.Join(home, "file"), "text")
	project := folderProject(map[string][]string{
		"plex":              {filepath.Join(home, "storage"), filepath.Join(home, "file")},
		"sonarr__4k-helper": {filepath.Join(home, "storage3", "tv") + "/"},
	})
	for range 2 {
		if ok, err := prepareFolders(noQuestions(t), conf, project, false); !ok || err != nil {
			t.Fatalf("got %v, %v", ok, err)
		}
	}
	got := existing(home, "appdata/plex", "appdata/sonarr__4k", "appdata/radarr", "storage", "storage3/tv", "file")
	if want := []string{"appdata/plex", "appdata/sonarr__4k", "storage", "storage3/tv"}; !slices.Equal(got, want) {
		t.Errorf("the folders are %q, want %q", got, want)
	}
}

// TestPrepareFoldersOverride checks that the folders that only the override file mounts
// aren't created, nor the ones it replaces, and that the names in the file are read right.
func TestPrepareFoldersOverride(t *testing.T) {
	conf, home := folderSetup(t, "DOCKER_VOLUME_CONFIG='HOME/appdata'")
	slash := filepath.ToSlash(home)
	writeTestFile(t, filepath.Join(conf.ComposeDir, constants.ComposeFileName), `services:
  plex:
    image: plex
    volumes:
      - {type: bind, source: '`+slash+`/two words #1', target: /a}
      - {type: bind, source: '`+slash+`/cash$$', target: /b}
      - {type: bind, source: '`+slash+`/replaced', target: /c}
      - {type: volume, source: named, target: /d}
  sonarr:
    image: sonarr
    volumes:
      - {type: bind, source: '`+slash+`/sonarr', target: /a}
volumes:
  named:
`)
	writeTestFile(t, filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName), `services:
  plex:
    volumes:
      - {type: bind, source: '`+slash+`/new', target: /c}
  own:
    image: own
    volumes:
      - {type: bind, source: '`+slash+`/own', target: /a}
`)
	project, err := loadMergedProject(t.Context(), conf)
	if err != nil {
		t.Fatal(err)
	}
	if project, err = project.WithSelectedServices([]string{"plex", "own"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := prepareFolders(noQuestions(t), conf, project, false); !ok || err != nil {
		t.Fatalf("got %v, %v", ok, err)
	}
	got := existing(home, "two words #1", "cash$", "replaced", "new", "own", "sonarr", "named")
	if want := []string{"two words #1", "cash$"}; !slices.Equal(got, want) {
		t.Errorf("the folders are %q, want %q", got, want)
	}
}

// TestCheckFoldersAsks checks the question about folders that may be on a disk that isn't
// mounted, which also covers those of the .folders files.
func TestCheckFoldersAsks(t *testing.T) {
	conf, home := folderSetup(t, "DISK='HOME/disk'", "PLEX__ENABLED='true'")
	writeTestFile(t, filepath.Join(home, "templates", ".apps", "plex", "plex.folders"), "${DISK?}/config/plex\n")
	writeTestFile(t, filepath.Join(home, "templates", ".apps", "plex", ".env"), "")
	disk := filepath.Join(home, "disk")
	findMissingFolder = func(path string) (system.MissingFolder, bool) {
		missing, ok := system.FindMissingFolder(path)
		missing.Unsure = ok && system.IsInside(path, disk)
		return missing, ok
	}
	t.Cleanup(func() { findMissingFolder = system.FindMissingFolder })
	if err := os.Mkdir(disk, 0o755); err != nil {
		t.Fatal(err)
	}

	project := folderProject(map[string][]string{"plex": {
		filepath.Join(home, "storage"), filepath.Join(disk, "media", "tv"), filepath.Join(disk, "media", "films"), filepath.Join(disk, "config", "plex"),
	}})
	var asked []string
	run := func(answer, yes bool) bool {
		t.Helper()
		ctx := console.WithConfirmFunc(context.Background(), func(_, question string, defaultYes bool) bool {
			asked = append(asked, semstyle.StripTags(question))
			if defaultYes {
				t.Error("the default answer is yes")
			}
			return answer
		})
		ok, err := prepareFolders(ctx, conf, project, yes)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	folders := func() []string {
		return existing(home, "storage", "disk/media", "disk/media/films", "disk/config/plex")
	}

	if run(false, false) || len(asked) != 1 {
		t.Errorf("answered no: went on, or asked %q", asked)
	} else if strings.Count(asked[0], "media") != 1 || !strings.Contains(asked[0], "config") || !strings.Contains(asked[0], "Create them on the system disk") {
		t.Errorf("asked %q", asked[0])
	}
	if got := folders(); got != nil {
		t.Errorf("answered no: created %q", got)
	}
	if !run(false, true) || len(asked) != 1 {
		t.Errorf("with yes: stopped, or asked %q", asked)
	}
	if got := folders(); !slices.Equal(got, []string{"storage"}) {
		t.Errorf("with yes: created %q, want only the one that isn't on the disk", got)
	}
	if !run(true, false) || len(asked) != 2 || len(folders()) != 4 {
		t.Errorf("answered yes: stopped, asked %q, or created only %q", asked, folders())
	}
	if !run(false, false) || len(asked) != 2 {
		t.Errorf("once they're there: stopped, or asked %q", asked)
	}
}

// TestPrepareFoldersStarterFiles checks that a template's config files are copied where
// there are none yet, for the app that's started and the image that it uses.
func TestPrepareFoldersStarterFiles(t *testing.T) {
	conf, home := folderSetup(t,
		"HOME='HOME/'",
		"DOCKER_VOLUME_CONFIG=\"${HOME?}appdata\"",
		"PLEX__ENABLED='true'",
		"PLEX__4K__ENABLED='true'",
		"PLEX__4K__IMAGE_SOURCE='Other'",
		"PLEX__HD__ENABLED='true'",
		"PLEX__HD__IMAGE_SOURCE='third'",
		"SONARR__ENABLED='true'",
	)
	templates := filepath.Join(home, "templates", ".apps")
	for name, text := range map[string]string{
		"plex/.env":                           "",
		"plex/config/plex/etc/plex.yml":       "a: ${b}\n",
		"plex/config/plex/plex.conf":          "conf\n",
		"plex/config-other/plex/config.toml":  "other\n",
		"plex/config-other/plex-db/db/my.cnf": "db\n",
		// These aren't in a folder of the app's.
		"plex/config-other/plexus/config.toml": "plexus\n",
		"plex/config-other/sonarr/config.toml": "sonarr\n",
		"plex/config-other/plex.toml":          "plex\n",
		"sonarr/.env":                          "",
		"sonarr/config/sonarr/config.xml":      "sonarr\n",
	} {
		writeTestFile(t, filepath.Join(templates, filepath.FromSlash(name)), text)
	}
	appdata := filepath.Join(home, "appdata")
	writeTestFile(t, filepath.Join(appdata, "plex", "plex.conf"), "mine\n")
	project := folderProject(map[string][]string{
		// The second one is copied, so it's no folder.
		"plex":     {filepath.Join(appdata, "plex", "etc"), filepath.Join(appdata, "plex", "etc", "plex.yml")},
		"plex__4k": {filepath.Join(appdata, "plex__4k")},
		"plex__hd": {filepath.Join(appdata, "plex__hd")},
	})
	start := func() {
		t.Helper()
		if ok, err := prepareFolders(noQuestions(t), conf, project, false); !ok || err != nil {
			t.Fatalf("got %v, %v", ok, err)
		}
	}
	files := func() string {
		var got []string
		if err := filepath.WalkDir(appdata, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			name, _ := filepath.Rel(appdata, path)
			text, err := os.ReadFile(path)
			got = append(got, filepath.ToSlash(name)+"="+strings.TrimSpace(string(text)))
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return strings.Join(got, "; ")
	}

	start()
	const want = "plex/etc/plex.yml=a: ${b}; plex/plex.conf=mine; plex__4k/config.toml=other; plex__4k-db/db/my.cnf=db"
	if got := files(); got != want {
		t.Errorf("the files are %q, want %q", got, want)
	}
	if !dirExists(filepath.Join(appdata, "plex__hd")) {
		t.Error("the folder of the app without config files wasn't created")
	}

	// A file that was changed stays, and one that was deleted comes back.
	writeTestFile(t, filepath.Join(appdata, "plex__4k", "config.toml"), "changed\n")
	if err := os.Remove(filepath.Join(appdata, "plex", "etc", "plex.yml")); err != nil {
		t.Fatal(err)
	}
	start()
	if got, want := files(), strings.Replace(want, "other", "changed", 1); got != want {
		t.Errorf("the second time, the files are %q, want %q", got, want)
	}

	_, err := appenv.StarterFiles("PLEX__4K", nil, conf)
	if err == nil {
		t.Fatal("no error about the files that aren't in a folder of the app's")
	}
	for _, name := range []string{"plexus", "sonarr", "plex.toml"} {
		if !strings.Contains(err.Error(), filepath.Join("config-other", name)) {
			t.Errorf("the error doesn't name %s: %v", name, err)
		}
	}
}

// TestNeededFoldersOnlyApps checks which mounted folders are only for apps, rather than the
// user's own.
func TestNeededFoldersOnlyApps(t *testing.T) {
	for config, want := range map[string]string{"HOME/appdata": "appdata/plex", "./appdata": ""} {
		conf, home := folderSetup(t, "DOCKER_VOLUME_CONFIG='"+config+"'")
		project := folderProject(map[string][]string{
			"plex": {filepath.Join(home, "appdata", "plex"), filepath.Join(home, "appdata2"), filepath.Join(home, "storage")},
		})
		folders, _, err := neededFolders(t.Context(), conf, project)
		if err != nil || len(folders) != 3 {
			t.Fatalf("got %v, %v", folders, err)
		}
		var got []string
		for _, folder := range folders {
			if name, _ := filepath.Rel(home, folder.Path); folder.OnlyApps {
				got = append(got, filepath.ToSlash(name))
			}
		}
		if strings.Join(got, ",") != want {
			t.Errorf("DOCKER_VOLUME_CONFIG='%s': only for apps are %q, want %q", config, got, want)
		}
	}
}

// TestPrepareFoldersMountedFile checks that no folder is created for what looks like a file.
func TestPrepareFoldersMountedFile(t *testing.T) {
	conf, home := folderSetup(t, "DOCKER_VOLUME_CONFIG='HOME/appdata'")
	project := folderProject(nil)
	service := types.ServiceConfig{Name: "plex"}
	for source, target := range map[string]string{
		"plex.toml":   "/config/plex.toml",
		"server.yml":  "/etc/server.YML",
		"folder.conf": "/config",
		"conf.d":      "/etc/conf.d",
		".metadata":   "/.metadata",
	} {
		service.Volumes = append(service.Volumes, types.ServiceVolumeConfig{
			Type: types.VolumeTypeBind, Source: filepath.Join(home, source), Target: target,
		})
	}
	project.Services["plex"] = service
	if ok, err := prepareFolders(noQuestions(t), conf, project, false); !ok || err != nil {
		t.Fatalf("got %v, %v", ok, err)
	}
	got := existing(home, "plex.toml", "server.yml", "folder.conf", "conf.d", ".metadata")
	if want := []string{"folder.conf", "conf.d", ".metadata"}; !slices.Equal(got, want) {
		t.Errorf("the folders are %q, want %q", got, want)
	}
}
