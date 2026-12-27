package appenv

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/paths"
)

// AppVarFileNames returns the names of the ".env.app.*" files of app in the compose
// folder: its own, those of its services ("___service") and shared ones ("-suffix"). An
// instance's files are only its own, not the app's or another instance's.
func AppVarFileNames(app string, conf config.AppConfig) []string {
	entries, err := os.ReadDir(conf.ComposeDir)
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		of, ok := varFileApp(entry.Name())
		if ok && !entry.IsDir() && stripServiceSuffix(of) == strings.ToUpper(app) {
			names = append(names, entry.Name())
		}
	}
	return names
}

// appsByEnabled returns the apps with a template whose __ENABLED variable in envFile has a
// value that want likes, sorted.
func appsByEnabled(envFile string, want func(value string) bool) ([]string, error) {
	vars, err := ListVars(envFile)
	if err != nil {
		return nil, err
	}
	var apps []string
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		app, ok := strings.CutSuffix(name, "__ENABLED")
		if ok && want(vars[name]) && IsAppNameValid(app) && IsAppBuiltIn(app) {
			apps = append(apps, app)
		}
	}
	return apps, nil
}

// ListAddedApps returns the apps that are added, whether enabled or not.
func ListAddedApps(_ context.Context, envFile string) ([]string, error) {
	return appsByEnabled(envFile, func(string) bool { return true })
}

// ListDisabledApps returns the apps that are added but not enabled.
func ListDisabledApps(envFile string) ([]string, error) {
	return appsByEnabled(envFile, func(value string) bool { return !IsTrue(value) })
}

// ListEnabledApps returns the apps that are enabled.
func ListEnabledApps(conf config.AppConfig) ([]string, error) {
	return appsByEnabled(filepath.Join(conf.ComposeDir, constants.EnvFileName), IsTrue)
}

// ListBuiltinApps returns a sorted list of all builtin applications,
// merging the DockSTARTer-Templates repo copy with any user app template
// override/addition (internal/appenv/user_templates.go) -- a user-only app
// (no repo counterpart) is included too, not just resolvable once
// referenced directly.
func ListBuiltinApps() ([]string, error) {
	templatesDir := paths.GetTemplatesDir()
	appsDir := filepath.Join(templatesDir, constants.TemplatesDirName)

	seen := make(map[string]bool)
	var builtin []string

	// Repo-provided apps. A missing/uncloned templates repo isn't fatal
	// here -- user apps should still list even before EnsureTemplates runs.
	if entries, err := os.ReadDir(appsDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := strings.ToUpper(entry.Name())
			if IsAppNameValid(name) && !seen[name] {
				seen[name] = true
				builtin = append(builtin, name)
			}
		}
	}

	_ = walkUserAppFolders(func(name, _ string) error {
		if IsAppNameValid(name) && !seen[name] {
			seen[name] = true
			builtin = append(builtin, name)
		}
		return nil
	})

	slices.Sort(builtin)
	return builtin, nil
}

// ListDeprecatedApps returns the apps with a template that are deprecated.
func ListDeprecatedApps(ctx context.Context) ([]string, error) { return builtinApps(ctx, true) }

// ListNonDeprecatedApps returns the apps with a template that aren't deprecated.
func ListNonDeprecatedApps(ctx context.Context) ([]string, error) { return builtinApps(ctx, false) }

func builtinApps(ctx context.Context, deprecated bool) ([]string, error) {
	apps, err := ListBuiltinApps()
	return slices.DeleteFunc(apps, func(app string) bool { return IsAppDeprecated(ctx, app) != deprecated }), err
}

// ListReferencedApps returns the apps, with a template or not, that the .env file has
// variables of, that have a file of their own with variables in it, or whose file the
// override file uses.
func ListReferencedApps(ctx context.Context, conf config.AppConfig) ([]string, error) {
	referenced := make(map[string]bool)
	vars, err := ListVars(filepath.Join(conf.ComposeDir, constants.EnvFileName))
	if err != nil {
		return nil, err
	}
	for name := range vars {
		referenced[VarNameToAppName(name)] = true
	}

	entries, err := os.ReadDir(conf.ComposeDir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, entry := range entries {
		app, ok := varFileApp(entry.Name())
		if !ok || entry.IsDir() {
			continue
		}
		vars, err := ListVars(filepath.Join(conf.ComposeDir, entry.Name()))
		if err != nil {
			return nil, err
		}
		if len(vars) > 0 {
			referenced[stripServiceSuffix(app)] = true
		}
	}
	for _, app := range overrideVarFiles(conf) {
		referenced[stripServiceSuffix(app)] = true
	}

	maps.DeleteFunc(referenced, func(app string, _ bool) bool { return !IsAppNameValid(app) })
	return slices.Sorted(maps.Keys(referenced)), nil
}

// varFileApp returns the app, in uppercase and with its service if it has one, that a
// .env.app.* file is for.
func varFileApp(fileName string) (app string, ok bool) {
	app, ok = strings.CutPrefix(fileName, constants.AppEnvFileNamePrefix)
	return strings.ToUpper(app), ok
}

// overrideVarFiles returns the apps, as varFileApp does, whose .env.app.* files are in an
// env_file of the override file.
func overrideVarFiles(conf config.AppConfig) []string {
	content, err := os.ReadFile(filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName))
	if err != nil {
		return nil
	}
	var override struct {
		Services map[string]struct {
			EnvFile any `yaml:"env_file"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(content, &override); err != nil {
		return nil
	}
	var apps []string
	// add adds an env_file, which is a path, a mapping with one, or a list of those.
	var add func(value any)
	add = func(value any) {
		switch value := value.(type) {
		case string:
			if app, ok := varFileApp(strings.TrimPrefix(value, "./")); ok {
				apps = append(apps, app)
			}
		case map[string]any:
			add(value["path"])
		case []any:
			for _, item := range value {
				add(item)
			}
		}
	}
	for _, service := range override.Services {
		add(service.EnvFile)
	}
	return apps
}

// OverrideHasServices reports whether docker-compose.override.yml defines at
// least one service. A missing or unreadable file has none.
func OverrideHasServices(conf config.AppConfig) bool {
	content, err := os.ReadFile(filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName))
	if err != nil {
		return false
	}
	var override struct {
		Services map[string]any `yaml:"services"`
	}
	if err := yaml.Unmarshal(content, &override); err != nil {
		return false
	}
	return len(override.Services) > 0
}

// ListAppVars returns the names of the variables that ListAppVarLines returns, sorted.
func ListAppVars(ctx context.Context, appName string, conf config.AppConfig) ([]string, error) {
	lines, err := ListAppVarLines(ctx, appName, conf)
	names := make(map[string]bool)
	for _, line := range lines {
		name, _, _ := lineVar(line)
		names[name] = true
	}
	return slices.Sorted(maps.Keys(names)), err
}

// ListAppVarLines returns the lines of an app's variables, as NAME=literal: those in the
// .env file, or for a name that ends in ":", those in the app's own file. No name is for
// the global variables.
func ListAppVarLines(_ context.Context, appName string, conf config.AppConfig) ([]string, error) {
	if app, ok := strings.CutSuffix(appName, ":"); ok {
		return ReadVarLines(GetAppEnvFile(app, conf))
	}
	lines, err := ReadVarLines(filepath.Join(conf.ComposeDir, constants.EnvFileName))
	lines = AppVarsLines(strings.ToUpper(appName), lines)
	slices.Sort(lines)
	return lines, err
}

// ListVars returns the variables that file sets, and their values. There are none if it
// doesn't exist.
func ListVars(file string) (map[string]string, error) {
	lines, err := ReadLines(file)
	if err != nil {
		return nil, err
	}
	vars := listLiterals(lines)
	for name, literal := range vars {
		vars[name] = ParseValue(literal)
	}
	return vars, nil
}

// ListLiterals returns the variables that a file with text in it sets, and their
// literals, all that's after their "=".
func ListLiterals(text string) map[string]string { return listLiterals(strings.Split(text, "\n")) }

func listLiterals(lines []string) map[string]string {
	literals := make(map[string]string)
	for _, line := range lines {
		if name, literal, ok := lineVar(line); ok {
			literals[name] = literal
		}
	}
	return literals
}

// instanceLike matches the rest of a variable's name after its app's if that's not all of
// the app's name: it goes on with an instance.
var instanceLike = regexp.MustCompile(`^[A-Z0-9]+__`)

// AppVarsLines returns those of lines that set a variable of the app, or a global one if
// there's no name.
func AppVarsLines(appName string, lines []string) []string {
	var found []string
	for _, line := range lines {
		name, _, ok := lineVar(line)
		if !ok {
			continue
		}
		rest, ofApp := strings.CutPrefix(name, appName+"__")
		if appName == "" && IsGlobalVar(name) || appName != "" && ofApp && rest != "" && !instanceLike.MatchString(rest) {
			found = append(found, line)
		}
	}
	return found
}
