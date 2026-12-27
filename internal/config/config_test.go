package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"DockSTARTer2/internal/paths"
)

// writeConfigFile makes a config file with the given content in a new folder, "" for
// no file, and returns its path.
func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	prevConfig, prevState := paths.ConfigHomeOverride, paths.StateHomeOverride
	paths.ConfigHomeOverride, paths.StateHomeOverride = dir, dir
	lastPaths.Store(nil)
	t.Cleanup(func() { paths.ConfigHomeOverride, paths.StateHomeOverride = prevConfig, prevState })

	path := paths.GetConfigFilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestUpdateAppConfig(t *testing.T) {
	writeConfigFile(t, "[appearance.web]\ntheme = 'Murica'\n")
	if _, err := UpdateAppConfig(func(conf *AppConfig) {
		conf.Appearance.Web.Borders = false
	}); err != nil {
		t.Fatal(err)
	}
	conf := LoadAppConfig()
	if conf.Appearance.Web.Theme != "Murica" || conf.Appearance.Web.Borders {
		t.Errorf("web theme %q, borders %v; want Murica, false", conf.Appearance.Web.Theme, conf.Appearance.Web.Borders)
	}
}

// TestUpdateAppConfigAtOnce checks that changes made at the same time all stay.
func TestUpdateAppConfigAtOnce(t *testing.T) {
	writeConfigFile(t, "[server.web]\nframe_ancestors = []\n")
	const changes = 20
	var wg sync.WaitGroup
	for range changes {
		wg.Go(func() {
			if _, err := UpdateAppConfig(func(conf *AppConfig) {
				conf.Server.Web.FrameAncestors = append(conf.Server.Web.FrameAncestors, "https://example.com")
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := len(LoadAppConfig().Server.Web.FrameAncestors); got != changes {
		t.Errorf("%d of %d changes are left", got, changes)
	}
}

// TestLoadKeepsComments checks that loading a file that has every setting doesn't
// write it.
func TestLoadKeepsComments(t *testing.T) {
	path := writeConfigFile(t, string(defaultConfigBytes()))
	LoadAppConfig()
	if data, err := os.ReadFile(path); err != nil || string(data) != string(defaultConfigBytes()) {
		t.Errorf("the file changed (%v)", err)
	}
}

func fullPath(t *testing.T, elem ...string) string {
	t.Helper()
	return filepath.Join(append([]string{t.TempDir()}, elem...)...)
}

func TestFolders(t *testing.T) {
	folder := fullPath(t, "compose")
	writeConfigFile(t, "[paths]\nconfig_folder = '${XDG_CONFIG_HOME}'\ncompose_folder = '${XDG_CONFIG_HOME}/compose'\n")

	conf := LoadAppConfig()
	if conf.PathsErr != nil {
		t.Fatal(conf.PathsErr)
	}
	if conf.RawPaths.ConfigFolder != "${XDG_CONFIG_HOME}" || !filepath.IsAbs(conf.ConfigDir) {
		t.Errorf("config folder %q, as written %q", conf.ConfigDir, conf.RawPaths.ConfigFolder)
	}

	saved, err := UpdateAppConfig(func(conf *AppConfig) { conf.Paths.ComposeFolder = folder })
	if err != nil {
		t.Fatal(err)
	}
	for name, conf := range map[string]AppConfig{"returned": saved, "loaded": LoadAppConfig()} {
		if conf.ComposeDir != folder || conf.Paths.ComposeFolder != folder {
			t.Errorf("%s: compose folder %q, want %q", name, conf.ComposeDir, folder)
		}
		if conf.RawPaths.ConfigFolder != "${XDG_CONFIG_HOME}" {
			t.Errorf("%s: config folder written as %q", name, conf.RawPaths.ConfigFolder)
		}
	}
}

func TestLoadSkipsBadLines(t *testing.T) {
	folder := fullPath(t)
	good := "[paths]\nconfig_folder = '" + folder + "'\ncompose_folder = '" + folder + "'\n"
	for name, tt := range map[string]struct {
		content string
		bad     []string
	}{
		"no value":           {good + "[appearance.local]\nborders =\ntheme = 'Murica'\n", []string{"Line 5:"}},
		"no closing quote":   {good + "[appearance.local]\npanel = 'none\ntheme = 'Murica'\n", []string{"Line 5:"}},
		"text without a key": {good + "[appearance.local]\nhello there\ntheme = 'Murica'\n", []string{"Line 5:"}},
		"setting twice":      {good + "[appearance.local]\nborders = true\nborders = false\ntheme = 'Murica'\n", []string{"Line 6:"}},
		"table twice":        {good + "[appearance.local]\ntheme = 'Murica'\n[paths]\nconfig_folder = '/'\n", []string{"Lines 6 to 7:"}},
		"heading":            {good + "[server.ssh\nport = 1\n[appearance.local]\ntheme = 'Murica'\n", []string{"Lines 4 to 5:"}},
		"two":                {good + "x\n[appearance.local]\ny\ntheme = 'Murica'\n", []string{"Line 4:", "Line 6:"}},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeConfigFile(t, tt.content)
			_, found := parse([]byte(tt.content))
			ok := len(found.lines) == len(tt.bad)
			for i := range min(len(found.lines), len(tt.bad)) {
				ok = ok && strings.HasPrefix(found.lines[i], tt.bad[i])
			}
			if !ok {
				t.Errorf("bad lines %q, want %q", found.lines, tt.bad)
			}
			if _, err := TryLoadAppConfig(); err == nil {
				t.Error("TryLoadAppConfig accepts it")
			}

			conf := LoadAppConfig()
			if conf.Appearance.Local.Theme != "Murica" || !conf.Appearance.Local.Borders || conf.ComposeDir != folder || conf.PathsErr != nil {
				t.Errorf("theme %q, borders %v, compose folder %q (%v)", conf.Appearance.Local.Theme, conf.Appearance.Local.Borders, conf.ComposeDir, conf.PathsErr)
			}
			if data, _ := os.ReadFile(path); string(data) != tt.content {
				t.Errorf("loading changed the file to %q", data)
			}

			if _, err := UpdateAppConfig(func(conf *AppConfig) { conf.Appearance.Local.Shadow = false }); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(path + ".broken"); string(data) != tt.content {
				t.Errorf("the copy of the file has %q", data)
			}
			if conf, err := TryLoadAppConfig(); err != nil || conf.Appearance.Local.Theme != "Murica" {
				t.Errorf("after saving: theme %q (%v)", conf.Appearance.Local.Theme, err)
			}
		})
	}
}

func TestLoadGarbage(t *testing.T) {
	writeConfigFile(t, strings.Repeat("\x00\xff[[\n", 200))
	conf := LoadAppConfig()
	if conf.PathsErr == nil || conf.Appearance.Local.Theme != DefaultConfig().Appearance.Local.Theme {
		t.Errorf("theme %q, PathsErr %v", conf.Appearance.Local.Theme, conf.PathsErr)
	}
}

func TestLoadWrongValues(t *testing.T) {
	folder := fullPath(t)
	content := "[paths]\nconfig_folder = '" + folder + "'\ncompose_folder = '" + folder + `'
[server.ssh]
port = "many"
[appearance.web]
shadow = "false"
shadow_level = 9
border_color = 2
spinner_speed = 0
tab_layout = "diagonal"
theme = "Murica"
`
	path := writeConfigFile(t, content)
	conf := LoadAppConfig()
	def := DefaultConfig()
	web, defWeb := conf.Appearance.Web, def.Appearance.Web
	if web.Theme != "Murica" || web.Shadow || web.BorderColor != 2 {
		t.Errorf("theme %q, shadow %v, border color %d; want those of the file", web.Theme, web.Shadow, web.BorderColor)
	}
	if web.ShadowLevel != defWeb.ShadowLevel || web.SpinnerSpeed != defWeb.SpinnerSpeed || web.TabLayout != defWeb.TabLayout || conf.Server.SSH.Port != def.Server.SSH.Port {
		t.Errorf("shadow level %d, spinner speed %d, tab layout %q, port %d; want the defaults", web.ShadowLevel, web.SpinnerSpeed, web.TabLayout, conf.Server.SSH.Port)
	}
	if conf.PathsErr != nil {
		t.Error(conf.PathsErr)
	}
	if _, found := parse([]byte(content)); len(found.values) != 4 {
		t.Errorf("found %q", found.values)
	}
	if data, _ := os.ReadFile(path); string(data) != content {
		t.Errorf("loading changed the file to %q", data)
	}
}

// TestLoadUnknownFolders checks that a file with something wrong with its folders
// gets no other ones, and isn't changed.
func TestLoadUnknownFolders(t *testing.T) {
	folder := fullPath(t)
	good := "[paths]\nconfig_folder = '" + folder + "'\ncompose_folder = '" + folder + "'\n"
	for name, content := range map[string]string{
		"bad line":        "[paths]\nconfig_folder = '" + folder + "'\ncompose_folder = '" + folder + "\n",
		"bad heading":     "[paths\nconfig_folder = '" + folder + "'\ncompose_folder = '" + folder + "'\n",
		"not a full path": "[paths]\nconfig_folder = '" + folder + "'\ncompose_folder = 'compose'\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeConfigFile(t, content)
			if conf := LoadAppConfig(); conf.PathsErr == nil {
				t.Errorf("no PathsErr, compose folder %q", conf.ComposeDir)
			}
			if _, err := TryLoadAppConfig(); err == nil {
				t.Error("TryLoadAppConfig accepts it")
			}
			if _, err := UpdateAppConfig(func(conf *AppConfig) { conf.Appearance.Local.Shadow = false }); err == nil {
				t.Error("saved over it")
			}
			if data, _ := os.ReadFile(path); string(data) != content {
				t.Errorf("the file changed to %q", data)
			}

			// A session goes on with the folders it had.
			writeConfigFile(t, good)
			LoadAppConfig()
			if err := os.WriteFile(paths.GetConfigFilePath(), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if conf := LoadAppConfig(); conf.PathsErr != nil || conf.ComposeDir != folder {
				t.Errorf("compose folder %q (%v), want the one from before, %q", conf.ComposeDir, conf.PathsErr, folder)
			}
		})
	}
}

func TestLoadUnreadable(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("everything can be read here")
	}
	path := writeConfigFile(t, "[appearance.local]\ntheme = 'Murica'\n")
	if err := os.Chmod(path, 0o200); err != nil {
		t.Fatal(err)
	}
	if conf := LoadAppConfig(); !errors.Is(conf.PathsErr, os.ErrPermission) {
		t.Errorf("PathsErr = %v, want a permission error", conf.PathsErr)
	}
	if _, err := UpdateAppConfig(func(*AppConfig) {}); !errors.Is(err, os.ErrPermission) {
		t.Errorf("saving gives %v, want a permission error", err)
	}
}

func TestDecodeLegacyIni(t *testing.T) {
	for name, tt := range map[string]struct {
		data                               string
		borders, lines, shadow, scrollbar  bool
		hasBorders, hasLines, hasScrollbar bool
	}{
		"both":     {"Borders='off'\nLineCharacters=on\nScrollbars=no\n", false, true, true, false, true, true, true},
		"old name": {"LineCharacters='false'\n", false, true, true, true, true, false, false},
		"comments": {"# Borders=off\n\nShadow = 0\n", true, true, false, true, false, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			conf := DefaultConfig()
			present := decodeLegacyIni([]byte(tt.data), &conf)
			a := conf.Appearance.SSH
			if a.Borders != tt.borders || a.LineCharacters != tt.lines || a.Shadow != tt.shadow || a.Scrollbar != tt.scrollbar {
				t.Errorf("borders %v, line characters %v, shadow %v, scrollbar %v", a.Borders, a.LineCharacters, a.Shadow, a.Scrollbar)
			}
			if present["ui.borders"] != tt.hasBorders || present["ui.line_characters"] != tt.hasLines || present["ui.scrollbar"] != tt.hasScrollbar {
				t.Errorf("present: %v", present)
			}
		})
	}
}

func TestSettingTables(t *testing.T) {
	conf := DefaultConfig()
	conf.setPaths(conf.Paths)
	for _, table := range settingTables(&conf, "", nil) {
		if len(table.cells) == 0 || len(table.cells)%len(table.headers) != 0 {
			t.Errorf("%d cells in %d columns", len(table.cells), len(table.headers))
		}
	}
	tables := settingTables(&conf, "Legacy", map[string]bool{"ui.theme": true, "ui.panel_local": true})
	if len(tables) != 1 || len(tables[0].cells) != 2*(1+len(ConnTypes)) {
		t.Errorf("got %+v, want the theme and the panel", tables)
	}
}
