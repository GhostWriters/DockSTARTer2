package appenv

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/envutil"
	"DockSTARTer2/internal/paths"
)

// AppVarFileNames returns the base filenames (not full paths, e.g.
// ".env.app.immich___postgres") of every ".env.app.*" file in
// conf.ComposeDir that belongs to app -- the plain file, any real
// per-service file ("___service"), and any shared/virtual file
// ("-suffix"). app may itself be instance-qualified (e.g.
// "IMMICH__MYINSTANCE"); only that exact app+instance's files match, not a
// different instance of the same app. Matching strips only a service/shared
// marker from each candidate (via stripServiceSuffix), never an instance,
// so this stays a narrower, more precise match than AppNameToBaseAppName.
func AppVarFileNames(app string, conf config.AppConfig) []string {
	entries, err := os.ReadDir(conf.ComposeDir)
	if err != nil {
		return nil
	}
	appUpper := strings.ToUpper(app)
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), constants.AppEnvFileNamePrefix) {
			continue
		}
		suffix := strings.ToUpper(strings.TrimPrefix(entry.Name(), constants.AppEnvFileNamePrefix))
		if stripServiceSuffix(suffix) == appUpper {
			names = append(names, entry.Name())
		}
	}
	return names
}

// ListAddedApps returns a sorted list of all added applications (those with __ENABLED variables).
func ListAddedApps(ctx context.Context, envFile string) ([]string, error) {
	vars, err := ListVars(envFile)
	if err != nil {
		return nil, err
	}

	var added []string
	for key := range vars {
		// key: APPNAME__ENABLED
		if strings.HasSuffix(key, "__ENABLED") {
			appName := strings.TrimSuffix(key, "__ENABLED")
			if IsAppNameValid(appName) && IsAppBuiltIn(appName) {
				added = append(added, appName)
			}
		}
	}

	slices.Sort(added)
	return added, nil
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

	// Repo-provided apps. A missing/unclonned templates repo isn't fatal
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

// ListDeprecatedApps returns a sorted list of all deprecated applications.
func ListDeprecatedApps(ctx context.Context) ([]string, error) {
	builtin, err := ListBuiltinApps()
	if err != nil {
		return nil, err
	}

	var deprecated []string
	for _, appName := range builtin {
		if IsAppDeprecated(ctx, appName) {
			deprecated = append(deprecated, appName)
		}
	}

	slices.Sort(deprecated)
	return deprecated, nil
}

// ListDisabledApps returns a sorted list of disabled applications.
func ListDisabledApps(envFile string) ([]string, error) {
	vars, err := ListVars(envFile)
	if err != nil {
		return nil, err
	}

	var disabled []string
	for key, val := range vars {
		if strings.HasSuffix(key, "__ENABLED") && !IsTrue(val) {
			appName := strings.TrimSuffix(key, "__ENABLED")
			if IsAppNameValid(appName) && IsAppBuiltIn(appName) {
				disabled = append(disabled, appName)
			}
		}
	}

	slices.Sort(disabled)
	return disabled, nil
}

// ListNonDeprecatedApps returns all builtin applications that are NOT deprecated.
func ListNonDeprecatedApps(ctx context.Context) ([]string, error) {
	builtin, err := ListBuiltinApps()
	if err != nil {
		return nil, err
	}

	var nonDeprecated []string
	for _, app := range builtin {
		if !IsAppDeprecated(ctx, app) {
			nonDeprecated = append(nonDeprecated, app)
		}
	}

	slices.Sort(nonDeprecated)
	return nonDeprecated, nil
}

// ListReferencedApps returns all applications mentioned in .env, app-specific envs, or override file.
func ListReferencedApps(ctx context.Context, conf config.AppConfig) ([]string, error) {
	referenced := make(map[string]bool)

	// 1. Scan global .env for all app variables
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	vars, _ := ListVars(envFile)
	for key := range vars {
		if !IsGlobalVar(key) {
			appName := VarNameToAppName(key)
			if appName != "" {
				referenced[strings.ToUpper(appName)] = true
			}
		}
	}

	// 2. Scan for app-specific env files with variables. A file's suffix
	// may itself be service/shared-qualified (e.g. "immich___postgres",
	// "immich-database") -- strip that marker so the discovery credits the
	// app the file actually belongs to, not the raw qualified string
	// (which would just fail IsAppNameValid below and be dropped silently).
	entries, _ := os.ReadDir(conf.ComposeDir)
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), constants.AppEnvFileNamePrefix) {
			suffix := strings.ToUpper(strings.TrimPrefix(entry.Name(), constants.AppEnvFileNamePrefix))
			appUpper := stripServiceSuffix(suffix)
			// Check if the file has any variables
			vars, _ := ListVars(filepath.Join(conf.ComposeDir, entry.Name()))
			if len(vars) > 0 {
				referenced[appUpper] = true
			}
		}
	}

	// 3. Scan override file
	overrideFile := filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName)
	if _, err := os.Stat(overrideFile); err == nil {
		content, err := os.ReadFile(overrideFile)
		if err == nil {
			var override struct {
				Services map[string]struct {
					EnvFile interface{} `yaml:"env_file"`
				} `yaml:"services"`
			}
			if err := yaml.Unmarshal(content, &override); err == nil {
				for _, service := range override.Services {
					checkEnvFile := func(v interface{}) {
						switch val := v.(type) {
						case string:
							clean := strings.TrimPrefix(val, "./")
							if strings.HasPrefix(clean, constants.AppEnvFileNamePrefix) {
								suffix := strings.ToUpper(strings.TrimPrefix(clean, constants.AppEnvFileNamePrefix))
								referenced[stripServiceSuffix(suffix)] = true
							}
						case []interface{}:
							for _, item := range val {
								if s, ok := item.(string); ok {
									clean := strings.TrimPrefix(s, "./")
									if strings.HasPrefix(clean, constants.AppEnvFileNamePrefix) {
										suffix := strings.ToUpper(strings.TrimPrefix(clean, constants.AppEnvFileNamePrefix))
										referenced[stripServiceSuffix(suffix)] = true
									}
								}
							}
						}
					}
					checkEnvFile(service.EnvFile)
				}
			}
		}
	}

	var result []string
	for app := range referenced {
		// Validating names keeps results clean
		if IsAppNameValid(app) {
			result = append(result, app)
		}
	}
	slices.Sort(result)
	return result, nil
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

// ListEnabledApps returns a sorted list of enabled applications.
func ListEnabledApps(conf config.AppConfig) ([]string, error) {
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	vars, err := ListVars(envFile)
	if err != nil {
		return nil, err
	}

	var enabled []string
	for key, val := range vars {
		if strings.HasSuffix(key, "__ENABLED") && IsTrue(val) {
			appName := strings.TrimSuffix(key, "__ENABLED")
			if IsAppNameValid(appName) && IsAppBuiltIn(appName) {
				enabled = append(enabled, appName)
			}
		}
	}

	slices.Sort(enabled)
	return enabled, nil
}

// ListAppVars returns a list of variable names for the specified app.
func ListAppVars(ctx context.Context, appName string, conf config.AppConfig) ([]string, error) {
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)

	// If appName ends with ":", use app-specific env file
	if strings.HasSuffix(appName, ":") {
		baseApp := strings.TrimSuffix(appName, ":")
		targetFile := filepath.Join(conf.ComposeDir, constants.AppEnvFileNamePrefix+strings.ToLower(baseApp))
		varsMap, err := ListVars(targetFile)
		if err != nil {
			return nil, err
		}
		var result []string
		for k := range varsMap {
			result = append(result, k)
		}
		slices.Sort(result)
		return result, nil
	}

	// Otherwise, use AppVarsLines to filter from global .env
	content, err := os.ReadFile(envFile)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(content), "\n")
	appVarLines := AppVarsLines(strings.ToUpper(appName), lines)

	var result []string
	for _, line := range appVarLines {
		// Extract variable name from line
		idx := strings.Index(line, "=")
		if idx > 0 {
			varName := strings.TrimSpace(line[:idx])
			result = append(result, varName)
		}
	}
	slices.Sort(result)
	return result, nil
}

// ListVars returns a map of all variable keys and values found in the file.
func ListVars(file string) (map[string]string, error) {
	f, err := os.Open(file)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]string), nil
		}
		return nil, err
	}
	defer f.Close()

	return ListVarsFromReader(f)
}

// ListVarsData returns a map of all variable keys and values found in the data string.
func ListVarsData(data string) (map[string]string, error) {
	return ListVarsFromReader(strings.NewReader(data))
}

// ListVarsLiteralsData returns a map of all variable keys and literal values from the data string.
func ListVarsLiteralsData(data string) (map[string]string, error) {
	return ListVarsLiteralsFromReader(strings.NewReader(data))
}

// ListVarsFromReader returns a map of all variable keys and values (trimmed) from an io.Reader.
func ListVarsFromReader(r io.Reader) (map[string]string, error) {
	return listVars(r, true)
}

// ListVarsLiteralsFromReader returns a map of all variable keys and literal values (raw) from an io.Reader.
func ListVarsLiteralsFromReader(r io.Reader) (map[string]string, error) {
	return listVars(r, false)
}

func listVars(r io.Reader, trim bool) (map[string]string, error) {
	vars := make(map[string]string)
	re := regexp.MustCompile(`^\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*=(.*)`)

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		matches := re.FindStringSubmatch(line)
		if matches != nil {
			key := matches[1]
			val := matches[2]
			if trim {
				val = strings.Trim(val, `"' `)
			}
			vars[key] = val
		}
	}
	return vars, scanner.Err()
}

// AppVarsLines filters environment variable lines to only those belonging to the specified app.
func AppVarsLines(appName string, lines []string) []string {
	if appName == "" {
		var globals []string
		// Search for all variables not for an app
		// Exclude empty lines and comments
		reEmpty := regexp.MustCompile(`^\s*$`)
		reComment := regexp.MustCompile(`^\s*#`)

		for _, line := range lines {
			if reEmpty.MatchString(line) || reComment.MatchString(line) {
				continue
			}

			// Check if line contains a variable assignment
			if idx := strings.Index(line, "="); idx > 0 {
				varName := strings.TrimSpace(line[:idx])
				if IsGlobalVar(varName) {
					globals = append(globals, line)
				}
			}
		}
		return globals
	}

	// Search for all variables for app "appName"
	// Match lines starting with appName__
	pattern := fmt.Sprintf(`^\s*%s__([A-Za-z0-9_]+)\s*=`, regexp.QuoteMeta(appName))
	re := regexp.MustCompile(pattern)

	var appVars []string
	for _, line := range lines {
		matches := re.FindStringSubmatch(line)
		if len(matches) > 1 {
			suffix := matches[1]
			// Bash: APPNAME__(?![A-Za-z0-9]+__)\w+
			// Use a regex that checks if the suffix starts with another instance-like segment
			reNext := regexp.MustCompile(`^([A-Z0-9]+)__`)
			if !reNext.MatchString(suffix) {
				// No next segment, appName owns it
				appVars = append(appVars, line)
			}
		}
	}

	return appVars
}

// ListAppVarLines returns a list of variable lines (KEY=VALUE) for the specified app.
func ListAppVarLines(ctx context.Context, appName string, conf config.AppConfig) ([]string, error) {
	appName = strings.ToUpper(appName)
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)

	// If appName ends with ":", use app-specific env file
	if strings.HasSuffix(appName, ":") {
		baseApp := strings.TrimSuffix(appName, ":")
		targetFile := filepath.Join(conf.ComposeDir, constants.AppEnvFileNamePrefix+strings.ToLower(baseApp))
		return envutil.ReadLines(targetFile)
	}

	// Otherwise, use AppVarsLines to filter from global .env
	content, err := os.ReadFile(envFile)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}

	lines := strings.Split(string(content), "\n")
	result := AppVarsLines(appName, lines)
	slices.Sort(result)
	return result, nil
}
