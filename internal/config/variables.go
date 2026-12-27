package config

import (
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/adrg/xdg"

	"DockSTARTer2/internal/paths"
)

// requiredVariable matches a variable the way DockSTARTer's own files can have it,
// ${VAR?}.
var requiredVariable = regexp.MustCompile(`\$\{([^}]+)\?\}`)

// ExpandVariables expands environment variables in the config values.
// It supports:
// - ${XDG_CONFIG_HOME} -> xdg.ConfigHome
// - ${XDG_DATA_HOME}   -> xdg.DataHome
// - ${XDG_STATE_HOME}  -> xdg.StateHome
// - ${XDG_CACHE_HOME}  -> xdg.CacheHome
// - ${HOME}            -> os.UserHomeDir()
// - ${USER}            -> Current username
// - ~/...              -> home-relative path (tilde expansion)
// - ${ANY}             -> os.Getenv("ANY") fallback for unrecognized variables
func ExpandVariables(val string) string {
	val = requiredVariable.ReplaceAllString(val, `${$1}`)

	// Tilde expansion: ~/... or bare ~
	if val == "~" || strings.HasPrefix(val, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			val = home + val[1:]
		}
	}

	mapper := func(varName string) string {
		switch varName {
		case "XDG_CONFIG_HOME":
			return xdg.ConfigHome
		case "XDG_DATA_HOME":
			return xdg.DataHome
		case "XDG_STATE_HOME":
			return xdg.StateHome
		case "XDG_CACHE_HOME":
			return xdg.CacheHome
		case "HOME":
			home, err := os.UserHomeDir()
			if err != nil {
				return ""
			}
			return home
		case "USER":
			u, err := user.Current()
			if err != nil {
				return os.Getenv("USERNAME") // Fallback for Windows
			}
			return u.Username
		case "ScriptFolder":
			return paths.GetBashScriptFolder()
		}
		// Fall back to the real environment for any unrecognized variable
		return os.Getenv(varName)
	}
	return os.Expand(val, mapper)
}

// CollapseVariables replaces absolute paths with their environment variable equivalents.
// It specifically EXCLUDES ${ScriptFolder} from reverse resolution.
func CollapseVariables(path string) string {
	if path == "" {
		return ""
	}

	// Order matters: more specific paths first
	path = filepath.Clean(path)
	home, _ := os.UserHomeDir()
	home = filepath.Clean(home)

	// Use a slice of pairs to ensure deterministic order
	type pair struct {
		abs    string
		envVar string
	}
	vars := []pair{
		{filepath.Clean(xdg.ConfigHome), "${XDG_CONFIG_HOME}"},
		{filepath.Clean(xdg.DataHome), "${XDG_DATA_HOME}"},
		{filepath.Clean(xdg.StateHome), "${XDG_STATE_HOME}"},
		{filepath.Clean(xdg.CacheHome), "${XDG_CACHE_HOME}"},
		{home, "${HOME}"},
	}

	for _, v := range vars {
		if v.abs != "" {
			// Check if the path is exactly the variable's value or if it's a sub-path
			if path == v.abs {
				return v.envVar
			}
			if strings.HasPrefix(path, v.abs+string(os.PathSeparator)) {
				return v.envVar + strings.TrimPrefix(path, v.abs)
			}
		}
	}

	return path
}
