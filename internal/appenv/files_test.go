package appenv

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/dotenv"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/paths"
)

// testFolders is where a test's program keeps its files.
type testFolders struct {
	t    *testing.T
	dir  string
	conf config.AppConfig
}

// newTestFolders makes DS2 use new folders until the test ends, which have a templates
// repo with the global variables in it.
func newTestFolders(t *testing.T) testFolders {
	t.Helper()
	dir := t.TempDir()
	for override, path := range map[*string]string{
		&paths.ConfigHomeOverride:   dir,
		&paths.StateHomeOverride:    filepath.Join(dir, "state"),
		&paths.TemplatesDirOverride: filepath.Join(dir, "templates"),
	} {
		prev := *override
		*override = path
		t.Cleanup(func() { *override = prev })
	}
	prev := paths.GetComposeDir()
	t.Cleanup(func() { paths.SetComposeDir(prev) })

	f := testFolders{t: t, dir: dir}
	f.write(paths.GetConfigFilePath(), "[paths]\nconfig_folder = '"+dir+"'\ncompose_folder = '"+filepath.Join(dir, "compose")+"'\n")
	f.write(paths.GetTemplatesEnvFile(), "HOME=''\nPUID='x1000x'\nTZ=''\nDOCKER_VOLUME_STORAGE=\"${HOME?}/storage\"\nDOCKER_VOLUME_STORAGE2=''\n")
	f.conf = config.LoadAppConfig()
	if f.conf.PathsErr != nil {
		t.Fatal(f.conf.PathsErr)
	}
	return f
}

func (f testFolders) write(file, text string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// template writes a file of an app's template.
func (f testFolders) template(app, name, text string) {
	f.t.Helper()
	f.write(filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, app, name), text)
}

// env returns the path of a file in the compose folder.
func (f testFolders) env(name string) string { return filepath.Join(f.conf.ComposeDir, name) }

func (f testFolders) read(file string) string {
	f.t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

func (f testFolders) update() {
	f.t.Helper()
	if err := Update(context.Background(), false); err != nil {
		f.t.Fatal(err)
	}
}

// TestInstanceFileStaysInside checks that a name with a path in it, as one from the
// command line can be, doesn't lead to a folder that isn't an app's.
func TestInstanceFileStaysInside(t *testing.T) {
	f := newTestFolders(t)
	outside := filepath.Join(paths.GetInstancesDir(), "..", "precious", "file")
	f.write(outside, "keep")
	for _, name := range []string{"../precious", `..\precious`, "", ".", "a/b"} {
		if _, err := AppInstanceFile(t.Context(), name, constants.EnvFileName); err == nil {
			t.Errorf("AppInstanceFile(%q) gave no error", name)
		}
		_ = CreateApp(t.Context(), name, false, f.conf)
		_ = Remove(t.Context(), []string{name + "x"}, f.conf, true)
		_ = Status(t.Context(), name, f.conf)
		_ = GetNiceName(t.Context(), name)
	}
	f.read(outside)
}

func TestSetIsReadByCompose(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	for _, value := range []string{
		"", "plain", "two words", "it's", `it's $5`, `say "hi"`, `it's "$X"`, "a # b", `C:\dir`, `C:\`, `C:\my dir\`, `it's \`, "${HOME}/x",
	} {
		if err := Set(t.Context(), "VALUE", value, file); err != nil {
			t.Fatal(err)
		}
		if err := Set(t.Context(), "AFTER", "ok", file); err != nil {
			t.Fatal(err)
		}
		vars, err := dotenv.Read(file)
		if err != nil {
			t.Errorf("%q makes the file unreadable: %v", value, err)
			continue
		}
		if vars["VALUE"] != value || vars["AFTER"] != "ok" {
			line, _ := GetLine("VALUE", file)
			t.Errorf("%q is read as %q from %s", value, vars["VALUE"], line)
		}
	}
	if err := SetLiteral(t.Context(), "VALUE", "a\nB=c", file); err == nil {
		t.Error("a value with a line break gave no error")
	}
}

func TestEditLines(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	text := "# A=0\nA=1\nB=2\n  A = 3\nAB=4\n"
	if err := os.WriteFile(file, []byte(strings.ReplaceAll(text, "\n", "\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetLiteral(t.Context(), "A", "9 # new", file); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, file), "# A=0\nA=9 # new\nB=2\nAB=4\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if err := SyncVariables(t.Context(), file, map[string]string{"A": "9 # new", "B": "2"}, map[string]string{"A": "9 # new", "C": "'c'"}); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, file), "# A=0\nA=9 # new\nAB=4\nC='c'\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func readFile(t *testing.T, file string) string {
	t.Helper()
	return testFolders{t: t}.read(file)
}

func TestUpdate(t *testing.T) {
	f := newTestFolders(t)
	f.template("plex", ".env", "PLEX__ENABLED='false'\nPLEX__TAG='latest'\n")
	f.template("plex", ".env.app.plex", "CLAIM=''\n")
	f.write(f.env(".env"), "PLEX__TAG='beta' # mine\nPLEX__PORT__X='kept'\nTZ='Etc/UTC'\nPLEX__ENABLED='true'\nMINE=1\nPLEX__EXTRA=2\n")
	f.write(f.env(".env.app.plex"), "OWN='1'\nCLAIM='abc'\n")
	want, _ := ListVars(f.env(".env"))
	f.update()

	got, err := ListVars(f.env(".env"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s is %q, want %q", name, got[name], value)
		}
	}
	text := f.read(f.env(".env"))
	last := -1
	for _, part := range []string{"\nTZ=", "\nMINE=", "\n### Plex\n", "\nPLEX__ENABLED=", "\nPLEX__TAG='beta' # mine\n", "\nPLEX__EXTRA="} {
		at := strings.Index(text, part)
		if at <= last {
			t.Errorf("%q isn't where it has to be in:\n%s", part, text)
		}
		last = at
	}
	if own := f.read(f.env(".env.app.plex")); !strings.Contains(own, "CLAIM='abc'") || strings.Index(own, "OWN='1'") < strings.Index(own, "CLAIM=") {
		t.Errorf("the app's own file is\n%s", own)
	}

	// A second time changes nothing, with force neither.
	before := f.read(f.env(".env"))
	f.update()
	if err := Update(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if after := f.read(f.env(".env")); after != before {
		t.Errorf("updating again gives\n%s\ninstead of\n%s", after, before)
	}
}

// TestUpdateServiceFile checks that a changed template of a service's file gets into it.
func TestUpdateServiceFile(t *testing.T) {
	f := newTestFolders(t)
	f.template("immich", ".env", "IMMICH__ENABLED='false'\n")
	f.template("immich", ".env.app.immich-database", "### Old comment\nDB='x'\n")
	f.write(f.env(".env"), "IMMICH__ENABLED='true'\n")
	f.write(f.env(".env.app.immich-database"), "DB='mine'\n")
	f.update()
	f.template("immich", ".env.app.immich-database", "### New comment\nDB='x'\n")
	f.update()
	if text := f.read(f.env(".env.app.immich-database")); !strings.Contains(text, "### New comment\nDB='mine'\n") {
		t.Errorf("the service's file is\n%s", text)
	}
}

// TestUpdateUnreadable checks that nothing is written when a file can't be read, as what
// it has would be lost.
func TestUpdateUnreadable(t *testing.T) {
	f := newTestFolders(t)
	if err := os.MkdirAll(f.env(".env"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Update(t.Context(), true); err == nil {
		t.Error("no error for a .env that can't be read")
	}
	if _, err := AppFolders(t.Context(), "plex", f.conf); err != nil {
		t.Errorf("an app without folders: %v", err)
	}
	f.template("plex", "plex.folders", "${DOCKER_VOLUME_CONFIG?}/plex\n")
	if _, err := AppFolders(t.Context(), "plex", f.conf); err == nil {
		t.Error("no error for folders whose variables can't be read")
	}
}

func TestAppFolders(t *testing.T) {
	f := newTestFolders(t)
	f.template("plex", "plex.folders", "# comment\n${DOCKER_VOLUME_CONFIG?}/plex\n\n${UNKNOWN?}/plex\n${OWN}/x\n")
	f.template("plex", ".env.app.plex", "OWN=''\n")
	f.write(f.env(".env"), "DOCKER_VOLUME_CONFIG='/conf'\n")
	f.write(f.env(".env.app.plex"), "OWN='/own'\n")
	folders, err := AppFolders(t.Context(), "plex", f.conf)
	want := []AppFolder{
		{"${DOCKER_VOLUME_CONFIG?}/plex", filepath.Clean("/conf/plex")},
		{"${OWN}/x", filepath.Clean("/own/x")},
	}
	if err != nil || !slices.Equal(folders, want) {
		t.Errorf("got %v, %v; want %v", folders, err, want)
	}
}

func TestMigrateKeepsQuotes(t *testing.T) {
	f := newTestFolders(t)
	f.write(f.env(".env"), "PLEX_ENABLED='true' # on\nOLD='a # b'\n")
	if err := EnvMigrate(t.Context(), "OLD", "NEW", f.conf); err != nil {
		t.Fatal(err)
	}
	if err := MigrateEnabledLines(t.Context(), f.conf); err != nil {
		t.Fatal(err)
	}
	if got, want := f.read(f.env(".env")), "NEW='a # b'\nPLEX__ENABLED='true' # on\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSanitizeEnv(t *testing.T) {
	f := newTestFolders(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	home = filepath.ToSlash(home)
	f.write(f.env(".env"), "DOCKER_VOLUME_STORAGE=~/media\nDOCKER_VOLUME_STORAGE3="+home+"2/x\nTZ='Here'\n")
	if err := SanitizeEnv(t.Context(), f.env(".env"), f.conf); err != nil {
		t.Fatal(err)
	}
	got := ListLiterals(f.read(f.env(".env")))
	for name, want := range map[string]string{
		"DOCKER_VOLUME_STORAGE":  `"${HOME?}/media"`,
		"DOCKER_VOLUME_STORAGE2": "''",
		"DOCKER_VOLUME_STORAGE3": home + "2/x",
		"TZ":                     "'Here'",
	} {
		if got[name] != want {
			t.Errorf("%s=%s, want %s", name, got[name], want)
		}
	}
	if strings.Contains(got["PUID"], "x") || got["PUID"] == "" {
		t.Errorf("PUID=%s", got["PUID"])
	}
	before := f.read(f.env(".env"))
	if err := SanitizeEnv(t.Context(), f.env(".env"), f.conf); err != nil {
		t.Fatal(err)
	}
	if after := f.read(f.env(".env")); after != before {
		t.Errorf("the second time gives\n%s\ninstead of\n%s", after, before)
	}
}

func TestRemove(t *testing.T) {
	f := newTestFolders(t)
	f.template("plex", ".env", "PLEX__ENABLED='false'\nPLEX__TAG=''\n")
	f.template("plex", ".env.app.plex", "CLAIM=''\n")
	f.write(f.env(".env"), "PLEX__ENABLED='false'\nPLEX__TAG='x'\nPLEX__MINE='1'\nPLEX__TWO__TAG='y'\nTZ=''\n")
	f.write(f.env(".env.app.plex"), "CLAIM='abc'\nOWN='1'\n")
	if err := Remove(t.Context(), nil, f.conf, true); err != nil {
		t.Fatal(err)
	}
	if got, want := f.read(f.env(".env")), "PLEX__MINE='1'\nPLEX__TWO__TAG='y'\nTZ=''\n"; got != want {
		t.Errorf(".env has %q, want %q", got, want)
	}
	if got, want := f.read(f.env(".env.app.plex")), "OWN='1'\n"; got != want {
		t.Errorf("the app's own file has %q, want %q", got, want)
	}
}

func TestStateFolder(t *testing.T) {
	dir := t.TempDir()
	file, state := filepath.Join(dir, "file"), StateFolder(filepath.Join(dir, "state"))
	change := func(text string, when time.Time) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, when, when); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what string, want bool) {
		t.Helper()
		if got := state.Changed(file, "name"); got != want {
			t.Errorf("%s: changed is %v", what, got)
		}
	}
	now := time.Now().Truncate(time.Second)
	check("no file", true)
	change("one", now)
	check("not recorded", true)
	state.Record(file, "name")
	check("recorded", false)
	change("one", now.Add(time.Minute))
	check("only a new time", false)
	change("two", now.Add(2*time.Minute))
	check("new text", true)
}

func TestListApps(t *testing.T) {
	f := newTestFolders(t)
	for _, app := range []string{"plex", "sonarr", "radarr"} {
		f.template(app, app+".yml", "")
	}
	f.write(f.env(".env"), "SONARR__ENABLED='true' # note\nRADARR__ENABLED=off\nPLEX__TAG=x\nOTHER__ENABLED='true'\nTZ=''\n")
	f.write(f.env(".env.app.own"), "A=1\n")
	f.write(f.env(".env.app.empty"), "# A=1\n")
	f.write(f.env(constants.ComposeOverrideFileName), `services:
  one:
    env_file: .env.app.string
  two:
    env_file:
      - ./.env.app.list-database
      - path: .env.app.mapping
        required: false
`)
	enabled, _ := ListEnabledApps(f.conf)
	disabled, _ := ListDisabledApps(f.env(".env"))
	added, _ := ListAddedApps(t.Context(), f.env(".env"))
	referenced, err := ListReferencedApps(t.Context(), f.conf)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name      string
		got, want []string
	}{
		{"enabled", enabled, []string{"SONARR"}},
		{"disabled", disabled, []string{"RADARR"}},
		{"added", added, []string{"RADARR", "SONARR"}},
		{"referenced", referenced, []string{"LIST", "MAPPING", "OTHER", "OWN", "PLEX", "RADARR", "SONARR", "STRING"}},
	} {
		if !slices.Equal(tt.got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, tt.got, tt.want)
		}
	}
	for _, app := range []string{"mapping", "string", "list", "own"} {
		if !IsAppReferenced(t.Context(), app, f.conf) {
			t.Errorf("%s isn't referenced", app)
		}
	}
	if IsAppReferenced(t.Context(), "empty", f.conf) {
		t.Error("an app with an empty file is referenced")
	}
}

func TestReplaceWithVars(t *testing.T) {
	vars := map[string]string{"HOME": "/home/me", "CONF": "/home/me/.config", "ROOT": "/", "NONE": ""}
	for path, want := range map[string]string{
		"/home/me":              "${HOME?}",
		"/home/me/x":            "${HOME?}/x",
		"/home/me/.config/x":    "${CONF?}/x",
		"/home/me/.configs":     "${HOME?}/.configs",
		"/home/me2/x":           "/home/me2/x",
		"/mnt/home/me/x":        "/mnt/home/me/x",
		"/srv":                  "/srv",
		"${HOME?}/home/me/data": "${HOME?}/home/me/data",
	} {
		if got := ReplaceWithVars(path, maps.Clone(vars)); got != want {
			t.Errorf("ReplaceWithVars(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestMergeNewOnly_KeepsLines(t *testing.T) {
	f := newTestFolders(t)
	source := filepath.Join(f.dir, "source")
	f.write(source, "### One\nA='1'\n\n### Two\nB='2'\n")
	f.write(f.env(".env"), "A='mine'")
	added, err := MergeNewOnly(t.Context(), f.env(".env"), source)
	if err != nil || !slices.Equal(added, []string{"B"}) {
		t.Errorf("added %v, %v", added, err)
	}
	if got, want := f.read(f.env(".env")), "A='mine'\n\n\n### Two\nB='2'\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBackupEnv(t *testing.T) {
	f := newTestFolders(t)
	conf := filepath.ToSlash(filepath.Join(f.dir, "appdata"))
	backups := filepath.Join(conf, ".compose.backups")
	f.write(f.env(".env"), "DOCKER_VOLUME_CONFIG='"+conf+"'\n")
	f.write(f.env(".env.app.plex"), "A=1\n")
	f.write(f.env(filepath.Join(constants.EnvFilesDirName, "old.env")), "B=1\n")
	if err := BackupEnv(t.Context(), f.env(".env"), f.conf); err != nil {
		t.Fatal(err)
	}
	made, _ := filepath.Glob(filepath.Join(backups, "compose.*"))
	if len(made) != 1 {
		t.Fatalf("made %v", made)
	}
	for _, name := range []string{".env", ".env.app.plex", constants.EnvFilesDirName + "/old.env"} {
		if got, want := f.read(filepath.Join(made[0], name)), f.read(f.env(name)); got != want {
			t.Errorf("the backup of %s has %q, want %q", name, got, want)
		}
	}
}
