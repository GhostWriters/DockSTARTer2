package appenv

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
	"go.yaml.in/yaml/v4"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
)

var validAppName = regexp.MustCompile(`^[A-Z][A-Z0-9]*(__[A-Z0-9]+)?$`)

// IsAppNameValid checks if an app name is valid according to DS rules.
func IsAppNameValid(appName string) bool {
	name := strings.ToUpper(strings.TrimSpace(appName))
	if strings.HasSuffix(name, ":") {
		name = name[:len(name)-1]
	} else if strings.HasPrefix(name, ":") {
		name = name[1:]
	}

	return validAppName.MatchString(name) && InstanceNameIsValid(AppNameToInstanceName(name))
}

// IsAppBuiltIn checks if the application has a corresponding template
// folder, either a user override (internal/appenv/user_templates.go) or
// the bundled DockSTARTer-Templates repo copy.
func IsAppBuiltIn(appName string) bool {
	info, err := os.Stat(TemplateFolder(appName))
	return err == nil && info.IsDir()
}

// IsAppUserDefined checks if an app is user-defined (not built-in OR missing ENABLED var).
func IsAppUserDefined(ctx context.Context, appName string, envFile string) bool {
	if !IsAppBuiltIn(appName) {
		return true
	}
	return !EnvVarExists(strings.ToUpper(appName)+"__ENABLED", envFile)
}

// IsAppAdded checks if an app is both builtin and has an __ENABLED variable.
func IsAppAdded(ctx context.Context, appName string, envFile string) bool {
	return IsAppBuiltIn(appName) && EnvVarExists(strings.ToUpper(appName)+"__ENABLED", envFile)
}

// IsAppDisabled checks if an app is builtin, added (has an __ENABLED
// variable), and that variable is not true -- i.e. explicitly disabled, as
// opposed to a user-defined app or one never given an __ENABLED value at
// all (see IsAppUserDefined, which covers both of those instead).
func IsAppDisabled(ctx context.Context, appName string, envFile string) bool {
	if !IsAppAdded(ctx, appName, envFile) {
		return false
	}
	return !IsAppEnabled(appName, envFile)
}

// IsAppEnabled checks if an app is enabled (ENABLED=true).
func IsAppEnabled(app, envFile string) bool {
	if !IsAppBuiltIn(app) {
		return false
	}
	val, _ := Get(strings.ToUpper(app)+"__ENABLED", envFile)
	return IsTrue(val)
}

// IsAppReferenced reports whether an app has variables in the .env file or in one of its
// own, or the override file uses one of those. A file that can't be read counts as one
// with variables.
func IsAppReferenced(ctx context.Context, app string, conf config.AppConfig) bool {
	app = strings.ToUpper(app)
	if vars, err := ListAppVars(ctx, app, conf); err != nil || len(vars) > 0 {
		return true
	}
	for _, name := range AppVarFileNames(app, conf) {
		if vars, err := ListVars(filepath.Join(conf.ComposeDir, name)); err != nil || len(vars) > 0 {
			return true
		}
	}
	return slices.ContainsFunc(overrideVarFiles(conf), func(name string) bool { return stripServiceSuffix(name) == app })
}

// IsTrue checks if a string value represents true.
func IsTrue(val string) bool {
	val = strings.ToLower(strings.TrimSpace(val))
	return val == "true" || val == "yes" || val == "1" || val == "on"
}

// GetFromLines returns the value that lines give the variable, the last one if there are
// more, and whether there's one.
func GetFromLines(key string, lines []string) (value string, found bool) {
	key = strings.TrimSpace(key)
	for _, line := range slices.Backward(lines) {
		if name, literal, ok := lineVar(line); ok && name == key {
			return ParseValue(literal), true
		}
	}
	return "", false
}

// IsAppUserDefinedFromLines reports whether the app is user-defined according to the
// provided staged env lines (instead of reading from disk).
// An app is user-defined when it is not built-in, or when APPNAME__ENABLED is absent.
func IsAppUserDefinedFromLines(ctx context.Context, appName string, lines []string) bool {
	if !IsAppBuiltIn(appName) {
		return true
	}
	appUpper := strings.ToUpper(appName)
	_, exists := GetFromLines(appUpper+"__ENABLED", lines)
	return !exists
}

// IsAppEnabledFromLines reports whether the app is enabled according to the
// provided staged env lines (instead of reading from disk).
func IsAppEnabledFromLines(appName string, lines []string) bool {
	appUpper := strings.ToUpper(appName)
	if !IsAppBuiltIn(appUpper) {
		return false
	}
	val, exists := GetFromLines(appUpper+"__ENABLED", lines)
	return exists && IsTrue(val)
}

// IsAppDisabledFromLines reports whether the app is builtin, has an
// __ENABLED variable in the provided staged lines, and it's not true --
// i.e. explicitly disabled. See IsAppDisabled's doc comment for how this
// differs from IsAppUserDefinedFromLines.
func IsAppDisabledFromLines(appName string, lines []string) bool {
	appUpper := strings.ToUpper(appName)
	if !IsAppBuiltIn(appUpper) {
		return false
	}
	_, exists := GetFromLines(appUpper+"__ENABLED", lines)
	if !exists {
		return false
	}
	return !IsAppEnabledFromLines(appUpper, lines)
}

// reservedInstances can't be the names of instances, as they're the start of the names of
// apps' variables.
var reservedInstances = []string{
	"CONTAINER", "DEVICE", "DEVICES", "ENABLED", "ENVIRONMENT", "HOSTNAME", "IP", "PORT",
	"NETWORK", "RESTART", "STORAGE", "STORAGE2", "STORAGE3", "STORAGE4", "TAG",
}

// InstanceNameIsValid checks if an instance name is allowed.
func InstanceNameIsValid(name string) bool {
	return !slices.Contains(reservedInstances, strings.ToUpper(name))
}

// IsGlobalVar checks if a variable name is a global variable.
func IsGlobalVar(varName string) bool {
	return VarNameToAppName(varName) == ""
}

var validVarName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// VarNameIsValid validates if a variable name is valid.
func VarNameIsValid(varName string, varType string) bool {
	varType = strings.ToUpper(varType)
	switch varType {
	case "":
		return VarNameIsValid(varName, "_BARE_") || VarNameIsValid(varName, "_APPNAME_:") || VarNameIsValid(varName, "_APPNAME_")
	case "_BARE_":
		return validVarName.MatchString(varName)
	case "_GLOBAL_":
		if !VarNameIsValid(varName, "_BARE_") {
			return false
		}
		return VarNameToAppName(varName) == ""
	case "_APPNAME_":
		if !VarNameIsValid(varName, "_BARE_") {
			return false
		}
		return VarNameToAppName(varName) != ""
	case "_APPNAME_:":
		if !strings.Contains(varName, ":") {
			return false
		}
		parts := strings.SplitN(varName, ":", 2)
		// The colon prefix may carry a service qualifier (e.g.
		// "immich-database", "immich___postgres") identifying which
		// .env.app.* file it targets; IsAppNameValid only recognizes real
		// app[__instance] names, so validate against the app name with
		// that qualifier stripped.
		baseAppPart := stripServiceSuffix(strings.ToUpper(parts[0]))
		return IsAppNameValid(baseAppPart) && VarNameIsValid(parts[1], "_BARE_")
	default:
		if strings.HasSuffix(varType, ":") {
			if !strings.Contains(varName, ":") {
				return false
			}
			parts := strings.SplitN(varName, ":", 2)
			return strings.EqualFold(parts[0], strings.TrimSuffix(varType, ":")) && VarNameIsValid(parts[1], "_BARE_")
		}
		if !VarNameIsValid(varName, "_BARE_") {
			return false
		}
		return strings.EqualFold(VarNameToAppName(varName), varType)
	}
}

// EnvVarExists reports whether file sets the variable. It mirrors env_var_exists.sh.
func EnvVarExists(name, file string) bool {
	line, _ := GetLine(name, file)
	return line != ""
}

// ValidateComposeOverride checks if the docker-compose.override.yml file is valid YAML.
// It logs a warning if the file contains syntax errors.
func ValidateComposeOverride(ctx context.Context, conf config.AppConfig) {
	overrideFile := filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName)

	if _, err := os.Stat(overrideFile); os.IsNotExist(err) {
		return
	}

	content, err := os.ReadFile(overrideFile)
	if err != nil {
		logger.Warn(ctx, "Failed to read '%s': %v", console.FormatFilePath(overrideFile), err)
		return
	}

	var dst map[string]any
	if err := yaml.Unmarshal(content, &dst); err != nil {
		logger.Warn(ctx, "Failed to validate '%s': %v", console.FormatFilePath(overrideFile), err)
		logger.Warn(ctx, "Please fix the syntax in your override file.")
	}
}

// ValidateComposeOverrideStrict checks if the docker-compose.override.yml file is valid using the Docker Compose SDK.
// This is a stricter check that validates against the Compose schema.
// It is currently unused but kept for potential future use (e.g. before 'compose up').
func ValidateComposeOverrideStrict(ctx context.Context, conf config.AppConfig) {
	overrideFile := filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName)

	if _, err := os.Stat(overrideFile); os.IsNotExist(err) {
		return
	}

	configDetails := types.ConfigDetails{
		WorkingDir: conf.ComposeDir,
		ConfigFiles: []types.ConfigFile{
			{
				Filename: overrideFile,
			},
		},
	}

	_, err := loader.LoadWithContext(ctx, configDetails, func(options *loader.Options) {
		options.SetProjectName("dockstarter", true)
		options.SkipInterpolation = true
		options.SkipValidation = false
		options.SkipConsistencyCheck = true
	})

	if err != nil {
		logger.Warn(ctx, "Strict validation failed for '%s': %v", console.FormatFilePath(overrideFile), err)
	}
}
