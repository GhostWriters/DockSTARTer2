package appenv

import (
	"context"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
)

// Enable sets the apps' __ENABLED variables to 'true'. It mirrors enable_app.sh.
func Enable(ctx context.Context, appNames []string, conf config.AppConfig) error {
	return setEnabled(ctx, appNames, "Enabling", "true", conf)
}

// Disable sets the apps' __ENABLED variables to 'false'. It mirrors disable_app.sh.
func Disable(ctx context.Context, appNames []string, conf config.AppConfig) error {
	return setEnabled(ctx, appNames, "Disabling", "false", conf)
}

func setEnabled(ctx context.Context, appNames []string, doing, value string, conf config.AppConfig) error {
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	for _, app := range appNames {
		app = strings.ToUpper(strings.TrimSpace(app))
		niceName := console.Literal(GetNiceName(ctx, app))
		if !IsAppNameValid(app) || !IsAppBuiltIn(app) {
			logger.Warn(ctx, "Application '{{|App|}}%s{{[-]}}' does not exist.", niceName)
			continue
		}
		logger.Info(ctx, doing+" application '{{|App|}}%s{{[-]}}'", niceName)
		logger.Notice(ctx, "Setting variable in '%s':", console.FormatFilePath(envFile))
		logger.Notice(ctx, "\t{{|Var|}}%s='%s'{{[-]}}", app+"__ENABLED", value)
		if err := Set(ctx, app+"__ENABLED", value, envFile); err != nil {
			return err
		}
	}
	return nil
}
