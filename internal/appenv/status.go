package appenv

import (
	"context"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
)

// Status returns a sentence that says what the current status of an app is.
func Status(ctx context.Context, app string, conf config.AppConfig) string {
	app = strings.ToUpper(app)
	name := "{{|App|}}" + console.Literal(GetNiceName(ctx, app)) + "{{[-]}}"
	if !IsAppNameValid(app) {
		return name + " is not a valid application name."
	}

	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	switch {
	case !IsAppReferenced(ctx, app, conf) && IsAppBuiltIn(app):
		return name + " is not added."
	case !IsAppReferenced(ctx, app, conf):
		return name + " does not exist."
	case IsAppEnabled(app, envFile):
		return name + " is enabled."
	case EnvVarExists(app+"__ENABLED", envFile):
		return name + " is disabled."
	default:
		return name + " is referenced."
	}
}
