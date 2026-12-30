package appenv

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GhostWriters/semstyle"
	"github.com/compose-spec/compose-go/v2/dotenv"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/system"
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
	// Setting permissions outside of the home folder gives a warning.
	t.Setenv("HOME", filepath.Dir(dir))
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
	capture := &warnCapture{}
	prev := slog.Default()
	slog.SetDefault(slog.New(capture))
	t.Cleanup(func() { slog.SetDefault(prev) })
	f.write(f.env(".env"), "DOCKER_VOLUME_CONFIG='/my conf'\nPUID='1001'\nPGID='1002'\nEMPTY=''\nID='5050'\n")
	f.template("plex", ".env.app.plex", "OWN=''\n")
	f.write(f.env(".env.app.plex"), "OWN='/own'\n")
	f.template("plex", "plex.folders", "${DOCKER_VOLUME_CONFIG?}/plex\n/a\n${NONE?}/%d\n")
	const unset = "The folder '${NONE?}/%d' of 'Plex' uses a variable that isn't set."

	// Each .folders.toml file, the folders that it leads to, and what it warns about.
	for _, test := range []struct{ content, want, warning string }{
		{"", "/my conf/plex 1001:1002, /a 1001:1002", ""},
		{`# comment
[[folders]]
user = "5050:0" # comment
paths = [
	"/Disc #1", # comment
	"${DOCKER_VOLUME_CONFIG}/plex/",
	"/C# [x].y",
	"/ends in a=b",
]
[[folders]]
user = 5050
paths = ["/a"]`, "/my conf/plex 5050:0, /a 5050:1002, /Disc #1 5050:0, /C# [x].y 5050:0, /ends in a=b 5050:0", ""},
		{"[[folders]]\nuser = '5050'\npaths = ['/a']", "/my conf/plex 1001:1002, /a 5050:1002", ""},
		{"[[folders]]\nuser = '${ID?}:${PGID?}'\npaths = ['/a']", "/my conf/plex 1001:1002, /a 5050:1002", ""},
		{"[[folders]]\npaths = ['/a', '/b']", "/my conf/plex 1001:1002, /a 1001:1002, /b 1001:1002", ""},
		{"[[folders]]\nuser = '0:0'\npaths = ['/a']\n[[folders]]\nuser = 0\npaths = ['/b']", "/my conf/plex 1001:1002, /a 0:0, /b 0:1002", ""},

		{"[[folders]]\nuser = 'me'\npaths = ['/a']", "/my conf/plex 1001:1002, /a 1001:1002", "The user 'me' "},
		{"[[folders]]\nuser = ''\npaths = ['/a']", "/my conf/plex 1001:1002, /a 1001:1002", "The user '' "},
		{"[[folders]]\nuser = '1:'\npaths = ['/a']", "/my conf/plex 1001:1002, /a 1001:1002", "The user '1:' "},
		{"[[folders]]\nuser = -1\npaths = ['/a']", "/my conf/plex 1001:1002, /a 1001:1002", "The user '-1' "},
		{"[[folders]]\nuser = '${NONE}'\npaths = ['/a']", "/my conf/plex 1001:1002, /a 1001:1002", "The user '${NONE}' "},
		{"[[folders]]\nmode = '0700'\nuser = 5050\npaths = ['/a']", "/my conf/plex 1001:1002, /a 5050:1002", "the setting 'folders.mode'"},

		{"[[folders]]\nuser = 5050\npaths = ['${NONE?}/%d', '/a']", "/my conf/plex 1001:1002, /a 5050:1002", ""},
		{"[[folders]]\nuser = 5050\npaths = ['${EMPTY}/plex']", "/my conf/plex 1001:1002, /a 1001:1002", "'${EMPTY}/plex' of 'Plex' uses a variable that isn't set"},
		{"[[folders]]\nuser = 5050\npaths = ['${OWN}/plex']", "/my conf/plex 1001:1002, /a 1001:1002", "'${OWN}/plex' of 'Plex' uses a variable that isn't set"},
		{"[[folders]]\nuser = 5050\npaths = ['plex']", "/my conf/plex 1001:1002, /a 1001:1002", "'plex' of 'Plex' isn't a full path"},

		{"[[folder]]\npaths = ['/b']", "/my conf/plex 1001:1002, /a 1001:1002", "the setting 'folder'"},
		{"[[folders]]\nuser = 5050:0\npaths = ['/a']", "/my conf/plex 1001:1002, /a 1001:1002", "can't be used: line 2: "},
		{"[[folders]]\npaths = '/a'", "/my conf/plex 1001:1002, /a 1001:1002", "can't be used: line 2: "},
	} {
		capture.got = nil
		f.template("plex", "plex.folders.toml", test.content+"\n")
		folders, err := AppFolders(t.Context(), "PLEX", f.conf)
		var got []string
		for _, folder := range folders {
			got = append(got, fmt.Sprintf("%s %d:%d", filepath.ToSlash(folder.Path), folder.UID, folder.GID))
		}
		if got := strings.Join(got, ", "); err != nil || got != test.want {
			t.Errorf("%s\ngives %q, %v; want %q", test.content, got, err, test.want)
		}
		var warnings []string
		for _, warning := range capture.got {
			warnings = append(warnings, semstyle.StripTags(warning))
		}
		// The one about .folders is always there, and only once.
		i := slices.Index(warnings, unset)
		if i < 0 {
			t.Errorf("%s\nwarns %q, without %q", test.content, warnings, unset)
			continue
		}
		warnings = slices.Delete(warnings, i, i+1)
		if test.warning == "" && len(warnings) > 0 || test.warning != "" && (len(warnings) != 1 || !strings.Contains(warnings[0], test.warning)) {
			t.Errorf("%s\nwarns %q; want %q", test.content, warnings, test.warning)
		}
	}
}

// TestAppFoldersFile checks which of an app's two folder files are read, and that a line of
// .folders is a folder as it is.
func TestAppFoldersFile(t *testing.T) {
	f := newTestFolders(t)
	check := func(when string, want ...string) {
		t.Helper()
		folders, err := AppFolders(t.Context(), "plex__4k", f.conf)
		var got []string
		for _, folder := range folders {
			got = append(got, filepath.ToSlash(folder.Path))
		}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %q, %v; want %q", when, got, err, want)
		}
	}
	remove := func(name string) {
		t.Helper()
		if err := os.Remove(filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, "plex", name)); err != nil {
			t.Fatal(err)
		}
	}
	check("neither file")
	f.template("plex", "plex.folders", "/one<__instance>\n\n# comment\n /Disc #1 user=5050 \n")
	check("only .folders", "/one__4k", "/Disc #1 user=5050")
	f.template("plex", "plex.folders.toml", "[[folders]]\nuser = 1\npaths = ['/two<__instance>']\n")
	check("both files", "/one__4k", "/Disc #1 user=5050", "/two__4k")
	remove("plex.folders")
	check("only .folders.toml", "/two__4k")
	remove("plex.folders.toml")
	check("both are gone")
}

// TestDefaultOwner checks when an app's folders aren't given to PUID and PGID.
func TestDefaultOwner(t *testing.T) {
	uid, gid := system.GetIDs()
	for _, test := range []struct {
		puid, pgid string
		uid, gid   int
	}{
		{"1001", "1002", 1001, 1002},
		{"", "", uid, gid},
		{"1001", "", uid, gid},
		{"0", "1002", uid, gid},
		{"1001", "0", uid, gid},
		{"x1000x", "1002", uid, gid},
	} {
		if gotUID, gotGID := defaultOwner(map[string]string{"PUID": test.puid, "PGID": test.pgid}); gotUID != test.uid || gotGID != test.gid {
			t.Errorf("PUID=%q PGID=%q gives %d:%d, want %d:%d", test.puid, test.pgid, gotUID, gotGID, test.uid, test.gid)
		}
	}
}

// createAppFolders creates the folders in the .folders files of appName.
func createAppFolders(t *testing.T, f testFolders, appName string) {
	t.Helper()
	folders, err := AppFolders(t.Context(), appName, f.conf)
	if err != nil {
		t.Fatal(err)
	}
	if err := CreateFolders(t.Context(), folders, f.conf); err != nil {
		t.Fatal(err)
	}
}

func TestCreateFolders(t *testing.T) {
	f := newTestFolders(t)
	config := filepath.Join(f.dir, "app data")
	f.write(f.env(".env"), "DOCKER_VOLUME_CONFIG='"+filepath.ToSlash(config)+"'\n")
	f.template("plex", "plex.folders", "${DOCKER_VOLUME_CONFIG?}/plex/my logs\n${DOCKER_VOLUME_CONFIG?}/plex\n${NONE?}/x\n")
	for range 2 {
		createAppFolders(t, f, "PLEX")
	}
	var got []string
	err := filepath.WalkDir(config, func(path string, _ os.DirEntry, err error) error {
		rel, _ := filepath.Rel(config, path)
		got = append(got, filepath.ToSlash(rel))
		return err
	})
	if want := []string{".", "plex", "plex/my logs"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("the folders are %q, %v; want %q", got, err, want)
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

// TestCreateAllFolders checks that .env gets a folder that was changed in the settings, with
// nothing else having changed.
func TestCreateAllFolders(t *testing.T) {
	f := newTestFolders(t)
	f.template("plex", ".env", "PLEX__ENABLED='true'\n")
	f.write(f.env(".env"), "DOCKER_VOLUME_CONFIG=\"${DOCKER_CONFIG_FOLDER?}/appdata\"\nPLEX__ENABLED='true'\n")
	create := func() {
		t.Helper()
		if err := CreateAll(t.Context(), false, f.conf); err != nil {
			t.Fatal(err)
		}
		if NeedsCreateAll(t.Context(), false, []string{"PLEX"}, f.conf) {
			t.Error("the variables still need to be created")
		}
	}
	create()
	f.conf.ConfigDir = filepath.Join(f.dir, "my #1 folder")
	if !NeedsCreateAll(t.Context(), false, []string{"PLEX"}, f.conf) {
		t.Error("the changed folder isn't noticed")
	}
	create()
	if got, _ := GetLiteral("DOCKER_CONFIG_FOLDER", f.env(".env")); !strings.HasSuffix(got, "/my #1 folder") {
		t.Errorf("DOCKER_CONFIG_FOLDER=%s", got)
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
