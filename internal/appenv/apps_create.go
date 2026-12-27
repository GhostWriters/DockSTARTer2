package appenv

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
)

// CreateAll generates environment variables for all added applications,
// mirroring appvars_create_all.sh: checks timestamp tracking for whether an
// update is needed, ensures .env exists via EnvCreate, then creates
// variables for each "added" app (those with __ENABLED) via CreateApp.
// Logs and continues past a single app's failure; returns an error only if
// critical initialization (EnvCreate or ListAdded) fails.
func CreateAll(ctx context.Context, force bool, conf config.AppConfig) error {
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)

	// 1. Check if update is needed BEFORE doing setup tasks like EnvCreate (which triggers backups)
	// Get currently added apps from .env if it exists
	var added []string
	if _, err := os.Stat(envFile); err == nil {
		added, _ = ListAddedApps(ctx, envFile)
		if !NeedsCreateAll(ctx, force, added, conf) {
			logger.Notice(ctx, "Environment variables already created for all added apps.")
			return nil
		}
	}

	// 2. Ensure main env exists (and is sanitized/backed up) only now that we know we need it
	if err := EnvCreate(ctx, conf); err != nil {
		return err
	}

	// 3. Migrate old-style APPNAME_ENABLED vars to APPNAME__ENABLED (parity with appvars_migrate_enabled_lines.sh)
	if err := MigrateEnabledLines(ctx, conf); err != nil {
		return err
	}

	// Re-verify added apps after EnvCreate (which might have sanitized it)
	added, err := ListAddedApps(ctx, envFile)
	if err != nil {
		return err
	}

	if len(added) == 0 {
		logger.Notice(ctx, "File '"+console.FormatFilePath(envFile)+"' does not contain any added apps.")
	} else {
		logger.Notice(ctx, "Creating environment variables for added apps.")

		for _, appNameUpper := range added {
			if err := CreateApp(ctx, appNameUpper, force, conf); err != nil {
				_ = logger.Report(ctx, fmt.Errorf("Failed to create variables for %s: %w", appNameUpper, err))
			}
		}
	}

	// Format and sort all environment files
	if err := Update(ctx, force); err != nil {
		return err
	}

	// Mark as complete by updating timestamps
	UnsetNeedsCreateAll(ctx, added, conf)

	return nil
}

// EnsureEnv is for what works with conf's folders: it returns an error if they aren't
// known (see config.AppConfig's PathsErr), and runs CreateAll, as -e does, if there's no
// .env yet, as on a fresh install.
func EnsureEnv(ctx context.Context, conf config.AppConfig) error {
	if conf.PathsErr != nil {
		return conf.PathsErr
	}
	if _, err := os.Stat(filepath.Join(conf.ComposeDir, constants.EnvFileName)); !os.IsNotExist(err) {
		return nil
	}
	if err := CreateAll(ctx, false, conf); err != nil {
		_ = logger.Report(ctx, fmt.Errorf("Failed to create the environment file: %w", err))
	}
	return nil
}

// CreateApp generates environment variables for a single application.
// Mirrors appvars_create.sh
func CreateApp(ctx context.Context, appNameRaw string, force bool, conf config.AppConfig) error {
	appNameUpper := strings.TrimSpace(strings.ToUpper(appNameRaw))
	// Strip colons
	if strings.HasSuffix(appNameUpper, ":") {
		appNameUpper = appNameUpper[:len(appNameUpper)-1]
	} else if strings.HasPrefix(appNameUpper, ":") {
		appNameUpper = appNameUpper[1:]
	}

	if !IsAppNameValid(appNameUpper) {
		return logger.Report(ctx, logger.Errorf("'{{|App|}}%s{{[-]}}' is not a valid application name.", console.Literal(appNameRaw)))
	}
	niceName := GetNiceName(ctx, appNameUpper)

	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	appName := strings.ToLower(appNameUpper)

	if IsAppBuiltIn(appName) {
		// Check if update is needed for this app.
		if !NeedsCreateAll(ctx, force, []string{appNameUpper}, conf) {
			logger.Notice(ctx, "Environment variables already created for '{{|App|}}%s{{[-]}}'.", niceName)
			return nil
		}

		logger.Info(ctx, "Creating environment variables for '{{|App|}}%s{{[-]}}'.", niceName)
		LogAppTemplateOverride(ctx, appName)

		// 1. Migrate any old-named variables (per the app's .migrate file)
		// forward to their new names, before merging in defaults for the
		// new names -- mirrors appvars_create.sh's ordering (appvars_migrate
		// runs before either env_merge_newonly call), so a migrated value
		// is picked up instead of getting overwritten by a fresh default.
		if err := MigrateAppVars(ctx, appNameUpper, conf); err != nil {
			logger.Warn(ctx, "Failed to migrate variables for %s: %v", appNameUpper, err)
		}

		// 2. Get path to Global .env instance file
		processedGlobalEnv, err := AppInstanceFile(ctx, appName, constants.EnvFileName)
		if err != nil {
			logger.Debug(ctx, "No global .env template for %s: %v", appNameUpper, err)
		} else if processedGlobalEnv != "" {
			if _, err := MergeNewOnly(ctx, envFile, processedGlobalEnv); err != nil {
				return fmt.Errorf("failed to merge global env for %s: %w", appNameUpper, err)
			}
		}

		// 3. Do the same for the files of its own.
		for _, file := range appVarFiles(appName, conf) {
			template, err := AppInstanceFile(ctx, appName, file.pattern)
			if err != nil {
				logger.Debug(ctx, "No app-specific .env template for %s (%s): %v", appNameUpper, file.pattern, err)
			} else if template != "" {
				if _, err := MergeNewOnly(ctx, file.path, template); err != nil {
					return fmt.Errorf("failed to merge app env for %s (%s): %w", appNameUpper, file.pattern, err)
				}
			}
		}

		logger.Info(ctx, "Environment variables created for '{{|App|}}%s{{[-]}}'.", niceName)
		return nil
	} else {
		logger.Warn(ctx, "Application '{{|App|}}%s{{[-]}}' does not exist.", niceName)
		return nil
	}
}
