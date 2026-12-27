package appenv

import (
	"context"
	"fmt"
	"os"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/system"
)

// Variable type strings used in VarDefaultValue.
const (
	varTypeApp    = "APP"
	varTypeAppEnv = "APPENV"
	varTypeGlobal = "GLOBAL"
)

// VarDefaultValue returns the default value for a given variable.
// It mirrors the logic of var_default_value.sh.
func VarDefaultValue(ctx context.Context, key string, conf config.AppConfig) string {
	var appName, cleanVarName, varType string

	// This has the service, as in IMMICH___ML, that the variable's name starts with.
	derivedAppName := VarNameToAppNameService(key)
	if derivedAppName != "" {
		appName = stripServiceSuffix(derivedAppName)
		if strings.Contains(key, ":") {
			varType = varTypeAppEnv
			// The app's name can have that of a service, as each has its own file.
			appName = derivedAppName
			parts := strings.SplitN(key, ":", 2)
			cleanVarName = parts[1]
		} else {
			varType = varTypeApp
			cleanVarName = key
		}
	} else {
		varType = varTypeGlobal
		cleanVarName = key
	}

	switch varType {
	case varTypeApp:
		defFile, _ := AppInstanceFile(ctx, appName, constants.EnvFileName)
		if defFile != "" {
			if EnvVarExists(cleanVarName, defFile) {
				val, _ := GetLiteral(cleanVarName, defFile)
				return val
			}
		}

		suffix := strings.TrimPrefix(cleanVarName, derivedAppName+"__")
		appNiceName := GetNiceName(ctx, appName)
		appLower := strings.ToLower(appName)

		switch suffix {
		case "CONTAINER_NAME":
			return fmt.Sprintf("'%s'", appLower)
		case "ENABLED":
			return "'false'"
		case "HOSTNAME":
			return fmt.Sprintf("'%s'", appNiceName)
		case "NETWORK_MODE":
			return "''"
		case "RESTART":
			return "'unless-stopped'"
		case "TAG":
			return "'latest'"
		case "VOLUME_DOCKER_SOCKET":
			return "\"${DOCKER_VOLUME_DOCKER_SOCKET?}\""
		default:
			if port, ok := strings.CutPrefix(suffix, "PORT_"); ok && port != "" && strings.Trim(port, "0123456789") == "" {
				return fmt.Sprintf("'%s'", port)
			}
			return "''"
		}

	case varTypeAppEnv:
		defFile, _ := AppInstanceFile(ctx, appName, AppNameToVarFilePattern(appName))
		if defFile != "" {
			if EnvVarExists(cleanVarName, defFile) {
				val, _ := GetLiteral(cleanVarName, defFile)
				return val
			}
		}
		return "''"

	case varTypeGlobal:
		switch cleanVarName {
		case "DOCKER_COMPOSE_FOLDER":
			return conf.Paths.ComposeFolder
		case "DOCKER_CONFIG_FOLDER":
			return conf.Paths.ConfigFolder
		case "DOCKER_VOLUME_DOCKER_SOCKET":
			return fmt.Sprintf("'%s'", DetectDockerSocket())
		case "DOCKER_GID":
			return fmt.Sprintf("'%s'", GroupId(ctx, "docker"))
		case "DOCKER_HOSTNAME":
			h, _ := os.Hostname()
			return fmt.Sprintf("'%s'", h)
		case "GLOBAL_LAN_NETWORK":
			return fmt.Sprintf("'%s'", DetectLANNetwork())
		case "PGID":
			_, pgid := system.GetIDs()
			return fmt.Sprintf("'%d'", pgid)
		case "PUID":
			puid, _ := system.GetIDs()
			return fmt.Sprintf("'%d'", puid)
		case "TZ":
			return fmt.Sprintf("'%s'", detectTZ())
		default:
			literal, _ := GetLiteral(cleanVarName, paths.GetTemplatesEnvFile())
			if literal == "" {
				return "''"
			}
			if strings.Contains(literal, "$") || strings.HasPrefix(literal, "'") || strings.HasPrefix(literal, "\"") {
				return literal
			}
			return fmt.Sprintf("'%s'", literal)
		}
	}
	return "''"
}

func detectTZ() string {
	if data, err := os.ReadFile("/etc/timezone"); err == nil {
		if tz := strings.TrimSpace(string(data)); tz != "" {
			return tz
		}
	}
	// It's a link to a file such as /usr/share/zoneinfo/America/New_York.
	if link, err := os.Readlink("/etc/localtime"); err == nil {
		if _, tz, ok := strings.Cut(link, "zoneinfo/"); ok {
			return tz
		}
	}
	return "Etc/UTC"
}
