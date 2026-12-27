package config

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/adrg/xdg"
	toml "github.com/pelletier/go-toml/v2"

	"DockSTARTer2/internal/atomicfile"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/system"
	"DockSTARTer2/internal/version"
)

// createConfig makes the config file at path: with the settings of an existing
// DockSTARTer configuration, or as the built-in defaults, comments included.
func createConfig(path string) AppConfig {
	ctx := context.Background()
	logger.Notice(ctx, "No {{|ApplicationName|}}%s{{[-]}} config file detected. Performing initial configuration.", version.ApplicationName)
	migrated, found := migrateFromLegacy(ctx)
	system.MakeFolder(ctx, filepath.Dir(path), 0700)

	content := defaultConfigBytes()
	if !reflect.DeepEqual(migrated, DefaultConfig()) {
		if data, err := toml.Marshal(migrated); err == nil {
			content = data
			logger.Notice(ctx, "Writing migrated configuration to '"+console.FormatFilePath(path)+"'.")
		}
	}
	if err := atomicfile.Write(path, content, 0600); err != nil {
		logger.Warn(ctx, "Could not write '%s': %v. Using this configuration without saving it.", console.FormatFilePath(path), err)
		conf, _ := parse(content)
		paths.SetComposeDir(conf.ComposeDir)
		return conf
	}
	conf, _ := load()
	if found {
		logSettings(ctx, "", &conf, nil)
	}
	return conf
}

// migrateFromLegacy returns the settings for a first run: the built-in defaults,
// with those of a DockSTARTer config file over them, the compose folder that's
// there, and what the theme suggests for the rest. found tells that any of it comes
// from an existing installation.
func migrateFromLegacy(ctx context.Context) (conf AppConfig, found bool) {
	conf = DefaultConfig()
	var present map[string]bool

	// DS1's .toml format is newer than its .ini one.
	files := append([]string{filepath.Join(xdg.ConfigHome, "dockstarter", "dockstarter.toml")}, paths.GetLegacyIniPaths()...)
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		decode := decodeLegacyIni
		if strings.HasSuffix(path, ".toml") {
			decode = decodeLegacyTOML
		}
		var legacy AppConfig
		if present = decode(data, &legacy); len(present) == 0 {
			continue
		}
		legacy.setPaths(legacy.Paths)
		logger.Notice(ctx, "Detected legacy {{|ApplicationName|}}DockSTARTer{{[-]}} config file at '"+console.FormatFilePath(path)+"'.")
		logSettings(ctx, "Configuration options in legacy {{|ApplicationName|}}DockSTARTer{{[-]}} config file '"+console.FormatFilePath(path)+"':", &legacy, present)
		logger.Notice(ctx, "Migrating '"+console.FormatFilePath(path)+"' to '"+console.FormatFilePath(paths.GetConfigFilePath())+"'.")

		decode(data, &conf)
		conf.Paths.ConfigFolder = migrateLegacyPathValue(conf.Paths.ConfigFolder)
		conf.Paths.ComposeFolder = migrateLegacyPathValue(conf.Paths.ComposeFolder)
		found = true
		break
	}

	// One that the DockSTARTer config file names needs no looking for.
	if !present["paths.compose_folder"] {
		before := conf.Paths.ComposeFolder
		resolveComposeFolder(ctx, &conf)
		found = found || conf.Paths.ComposeFolder != before
	}
	if ThemeDefaultsOverlayHook != nil {
		ThemeDefaultsOverlayHook(&conf, present)
	}
	return conf, found
}

// decodeLegacyTOML decodes the content of a dockstarter.toml onto conf, and returns
// the keys it has (see settingKeys).
func decodeLegacyTOML(data []byte, conf *AppConfig) map[string]bool {
	var raw map[string]any
	if toml.Unmarshal(data, &raw) != nil {
		return nil
	}
	_ = decodeWeak(raw, conf)
	migrateToAppearance(raw, conf)
	return settingKeys(raw)
}

// decodeLegacyIni decodes the content of a dockstarter.ini or menu.ini onto conf,
// and returns the keys it has, as a dockstarter.toml names them.
func decodeLegacyIni(data []byte, conf *AppConfig) map[string]bool {
	raw := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if key, value, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			raw[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), "'\"")
		}
	}

	present := map[string]bool{}
	value := func(key string, names ...string) (string, bool) {
		for _, name := range names {
			if v, ok := raw[name]; ok {
				present[key] = true
				return v, true
			}
		}
		return "", false
	}
	if v, ok := value("paths.config_folder", "ConfigFolder"); ok {
		conf.Paths.ConfigFolder = v
	}
	if v, ok := value("paths.compose_folder", "ComposeFolder"); ok {
		conf.Paths.ComposeFolder = v
	}

	settings := []struct {
		key   string
		names []string
	}{
		{"theme", []string{"Theme"}},
		// The oldest files call the borders LineCharacters.
		{"borders", []string{"Borders", "LineCharacters"}},
		{"scrollbar", []string{"Scrollbar", "Scrollbars"}},
		{"shadow", []string{"Shadow", "Shadows"}},
		{"line_characters", []string{"LineCharacters"}},
	}
	for _, setting := range settings {
		if _, has := raw["Borders"]; setting.key == "line_characters" && !has {
			continue
		}
		v, ok := value("ui."+setting.key, setting.names...)
		if !ok {
			continue
		}
		for _, ct := range ConnTypes {
			if setting.key == "theme" {
				conf.Appearance.Ptr(ct).Theme = v
			} else {
				on := slices.Contains([]string{"TRUE", "1", "ON", "YES"}, strings.ToUpper(v))
				_ = conf.Appearance.Ptr(ct).Set(setting.key, on)
			}
		}
	}
	return present
}

// migrateLegacyPathValue returns a folder from a DockSTARTer config file as it is,
// except for one named with DockSTARTer's own ${ScriptFolder} variable, which DS2's
// config file doesn't have. That's resolved.
func migrateLegacyPathValue(val string) string {
	normalized := strings.ReplaceAll(val, "${ScriptFolder?}", "${ScriptFolder}")
	if !strings.Contains(normalized, "${ScriptFolder}") {
		return val
	}
	return CollapseVariables(paths.ResolvePath(normalized))
}

// resolveComposeFolder sets conf's compose folder to the one there is, asking when
// there are both a DockSTARTer one and one in the default place.
func resolveComposeFolder(ctx context.Context, conf *AppConfig) {
	detection := paths.DetectComposeFolder(conf.Paths.ComposeFolder)

	if detection.LegacyExists {
		if scriptFolder := paths.GetBashScriptFolder(); paths.DetectLegacyTemplatesInScriptFolder(scriptFolder) {
			skipOldInstall(ctx, scriptFolder, detection.CurrentPath)
			detection.LegacyExists = false
		}
	}

	if detection.LegacyExists && detection.CurrentExists && detection.LegacyPath != detection.CurrentPath {
		legacy, current := console.FormatFolderPath(detection.LegacyPath), console.FormatFolderPath(detection.CurrentPath)
		useLegacy, err := console.QuestionPrompt(ctx, logger.Notice, "Multiple Compose Folders Detected",
			"Detected compose folders in multiple locations.\n   Legacy:  '"+legacy+"'\n   Default: '"+current+"'\n\nWould you like to use the Legacy location?", "Y", false)
		if err != nil {
			return
		}
		if useLegacy {
			logger.Notice(ctx, "Chose the Legacy compose folder location:\n   '"+legacy+"'")
			conf.Paths.ComposeFolder = detection.LegacyPath
		} else {
			logger.Notice(ctx, "Chose the Default compose folder location:\n   '"+current+"'")
			conf.Paths.ComposeFolder = detection.CurrentPath
		}
	} else if detection.LegacyExists && !detection.CurrentExists {
		logger.Notice(ctx, "Detected compose folder at '"+console.FormatFolderPath(detection.LegacyPath)+"'.")
		conf.Paths.ComposeFolder = detection.LegacyPath
	} else if detection.CurrentExists {
		conf.Paths.ComposeFolder = detection.CurrentPath
	}
}

// skipOldInstall asks what to do about a DockSTARTer installation so old that its
// app templates are in its script folder: its own update has to move them before DS2
// can take it over. It ends the program, for the user to do that, or returns to go
// on without that installation's compose folder.
func skipOldInstall(ctx context.Context, scriptFolder, defaultPath string) {
	logger.Warn(ctx, "\nDetected a very old {{|ApplicationName|}}DockSTARTer{{[-]}} install where app templates are still\n"+
		"stored in the script folder ('"+console.FormatFolderPath(scriptFolder)+"'), instead of\n"+
		"their own templates location. This {{|ApplicationName|}}DockSTARTer{{[-]}} install needs to be\n"+
		"updated before migrating to {{|ApplicationName|}}DockSTARTer2{{[-]}}.\n\n"+
		"We recommend aborting and running '{{|UserCommand|}}ds -u{{[-]}}' to update the old\n"+
		"{{|ApplicationName|}}DockSTARTer{{[-]}} install, then running {{|ApplicationName|}}DockSTARTer2{{[-]}} again to retry migration.\n")

	promptMsg := "Abort migration to run '{{|UserCommand|}}ds -u{{[-]}}'? Answering No skips the legacy compose\n" +
		"folder and uses the new default location instead, without migrating\n" +
		"this install's existing app configuration."
	abort, err := console.QuestionPrompt(ctx, logger.Notice, "Old DockSTARTer Install Detected", promptMsg, "Y", false)
	if err != nil || abort {
		logger.Error(ctx, "Aborting migration. Run '{{|UserCommand|}}ds -u{{[-]}}' to update your existing {{|ApplicationName|}}DockSTARTer{{[-]}} install, then run {{|ApplicationName|}}DockSTARTer2{{[-]}} again.")
		// This ends the program before main's own closing lines, so it has them too.
		logger.Display(ctx, "{{|ApplicationName|}}%s{{[-]}} did not finish running successfully.", version.ApplicationName)
		logger.Display(ctx, "Check logs in '"+console.FormatFilePath(logger.GetLogFilePath())+"'.")
		// Let the output get out.
		time.Sleep(100 * time.Millisecond)
		logger.ExitCleanup()
		os.Exit(1)
	}
	logger.Warn(ctx, "Skipping legacy compose folder; using the new default location:\n   '"+console.FormatFolderPath(defaultPath)+"'")
}
