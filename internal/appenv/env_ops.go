package appenv

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/adrg/xdg"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/system"
	"DockSTARTer2/internal/version"
)

// EnvCreate initializes the DockSTARTer environment file, mirroring
// env_create.sh: creates the compose folder if missing, backs up and
// sanitizes an existing .env (or creates one from the default template),
// and on a new .env enables WATCHTOWER if no apps are referenced and the
// override defines no services. Sanitization sets platform-specific defaults
// for PUID, PGID, TZ, HOME, and Docker paths.
func EnvCreate(ctx context.Context, conf config.AppConfig) error {
	if system.MakeFolder(ctx, conf.ComposeDir, 0o755) {
		system.SetPermissions(ctx, conf.ComposeDir)
	}

	mainEnvPath := filepath.Join(conf.ComposeDir, constants.EnvFileName)

	// 2. Backup pre-existing state (smartly)
	if err := BackupEnv(ctx, mainEnvPath, conf); err != nil {
		logger.Warn(ctx, "Failed to backup environment: %v", err)
	}

	// 3. Initialize .env file if missing
	created := false
	if _, err := os.Stat(mainEnvPath); os.IsNotExist(err) {
		created = true
		logger.Notice(ctx, "File '"+console.FormatFilePath(mainEnvPath)+"' not found. Copying example template.")

		defaultContent, err := os.ReadFile(paths.GetTemplatesEnvFile())
		if err != nil {
			logger.Fatal(ctx, "Global .env template '"+console.FormatFilePath(paths.GetTemplatesEnvFile())+"' not found. Run '{{|UserCommand|}}"+version.CommandName+" -u{{[-]}}' to update {{|ApplicationName|}}DockSTARTer-Templates{{[-]}}.")
		}

		if err := os.WriteFile(mainEnvPath, defaultContent, 0644); err != nil {
			logger.FatalWithStack(ctx, []string{
				"Failed to create '%s'.",
				"Error: %v",
			}, console.FormatFilePath(mainEnvPath), err)
		}
		system.SetPermissions(ctx, mainEnvPath)
	}

	// 4. Sanitize (ensures required variables like HOME, Docker paths, etc. are set)
	if err := SanitizeEnv(ctx, mainEnvPath, conf); err != nil {
		logger.Warn(ctx, "Failed to sanitize .env: %v", err)
	}

	// 5. On a new .env, enable the default apps if none are referenced. An
	// override with its own services is a setup of its own, so it gets none.
	if created && !OverrideHasServices(conf) {
		referenced, err := ListReferencedApps(ctx, conf)
		if err != nil {
			return err
		}
		if len(referenced) == 0 {
			logger.Notice(ctx, "Installing default applications.")
			// Add Watchtower
			if err := Enable(ctx, []string{"WATCHTOWER"}, conf); err != nil {
				return err
			}
		}
	}

	return nil
}

// homeFolder returns the user's home folder, or the one in vars if it isn't known.
func homeFolder(vars map[string]string) string {
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return vars["HOME"]
}

// folderValues returns the values of DOCKER_CONFIG_FOLDER and DOCKER_COMPOSE_FOLDER for the
// folders in the settings, and the folders of the variables that values are written with.
func folderValues(home string, conf config.AppConfig) (configFolder, composeFolder string, folders map[string]string) {
	clean := func(folder string) string { return filepath.ToSlash(filepath.Clean(folder)) }
	folders = map[string]string{"HOME": clean(home)}
	configFolder = ReplaceWithVars(clean(conf.ConfigDir), folders)
	folders["DOCKER_CONFIG_FOLDER"] = clean(conf.ConfigDir)
	return configFolder, ReplaceWithVars(clean(conf.ComposeDir), folders), folders
}

// foldersChanged reports whether envFile, the .env file, has other folders than the settings.
func foldersChanged(envFile string, conf config.AppConfig) bool {
	vars, err := ListVars(envFile)
	if err != nil {
		return true
	}
	configFolder, composeFolder, _ := folderValues(homeFolder(vars), conf)
	return vars["DOCKER_CONFIG_FOLDER"] != ParseValue(configFolder) || vars["DOCKER_COMPOSE_FOLDER"] != ParseValue(composeFolder)
}

// SanitizeEnv adds the global variables that file, the .env file, doesn't have, corrects
// those that depend on the system, and removes the apps' files that aren't used any more.
// It mirrors env_sanitize.sh.
func SanitizeEnv(ctx context.Context, file string, conf config.AppConfig) error {
	template := paths.GetTemplatesEnvFile()
	if _, err := os.Stat(template); err != nil {
		return fmt.Errorf("failed to load the default variables: %w", err)
	}
	if _, err := MergeNewOnly(ctx, file, template); err != nil {
		return fmt.Errorf("failed to add the default variables: %w", err)
	}
	vars, err := ListVars(file)
	if err != nil {
		return fmt.Errorf("failed to read the variables: %w", err)
	}

	type change struct{ name, literal string }
	var changes []change
	set := func(name, literal string) {
		changes = append(changes, change{name, literal})
		vars[name] = ParseValue(literal)
	}

	home := homeFolder(vars)
	if vars["HOME"] != home {
		set("HOME", home)
	}
	configFolder, composeFolder, folders := folderValues(home, conf)
	if vars["DOCKER_CONFIG_FOLDER"] != configFolder {
		set("DOCKER_CONFIG_FOLDER", configFolder)
	}
	if vars["DOCKER_COMPOSE_FOLDER"] != composeFolder {
		set("DOCKER_COMPOSE_FOLDER", composeFolder)
	}

	for _, name := range []string{"DOCKER_HOSTNAME", "TZ"} {
		if vars[name] == "" {
			set(name, VarDefaultValue(ctx, name, conf))
		}
	}
	// The template's values of these have an "x" in them.
	for _, name := range []string{"GLOBAL_LAN_NETWORK", "DOCKER_GID", "PGID", "PUID"} {
		if vars[name] == "" || strings.Contains(vars[name], "x") {
			set(name, VarDefaultValue(ctx, name, conf))
		}
	}

	// The volumes' folders are written with the variables for the folders they're in.
	known := map[string]string{
		"XDG_CONFIG_HOME": xdg.ConfigHome,
		"XDG_DATA_HOME":   xdg.DataHome,
		"XDG_CACHE_HOME":  xdg.CacheHome,
		"XDG_STATE_HOME":  xdg.StateHome,
	}
	for _, entry := range os.Environ() {
		if name, value, _ := strings.Cut(entry, "="); name != "" {
			known[name] = value
		}
	}
	maps.Copy(known, vars)
	for _, name := range []string{"DOCKER_VOLUME_CONFIG", "DOCKER_VOLUME_STORAGE", "DOCKER_VOLUME_STORAGE2", "DOCKER_VOLUME_STORAGE3", "DOCKER_VOLUME_STORAGE4"} {
		folder := ExpandVars(sanitizePath(vars[name]), known)
		if folder == "" {
			continue
		}
		folder = ReplaceWithVars(filepath.ToSlash(filepath.Clean(folder)), folders)
		if vars[name] != folder {
			set(name, `"`+folder+`"`)
		}
	}

	if len(changes) > 0 {
		logger.Notice(ctx, "Setting variables in '"+console.FormatFilePath(file)+"':")
		for _, c := range changes {
			logger.Notice(ctx, "\t{{|Var|}}%s=%s{{[-]}}", c.name, console.Literal(c.literal))
		}
		err := editLines(ctx, file, func(lines []string) []string {
			for _, c := range changes {
				lines = setLine(lines, c.name, c.literal)
			}
			return lines
		})
		if err != nil {
			return err
		}
	}

	if err := CleanupOrphanedEnvFiles(ctx, conf); err != nil {
		logger.Warn(ctx, "Failed to cleanup orphaned env files: %v", err)
	}
	return nil
}

// CleanupOrphanedEnvFiles removes .env.app.* files that are no longer referenced.
func CleanupOrphanedEnvFiles(ctx context.Context, conf config.AppConfig) error {
	entries, err := os.ReadDir(conf.ComposeDir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), constants.AppEnvFileNamePrefix) {
			appName := strings.TrimPrefix(entry.Name(), constants.AppEnvFileNamePrefix)
			// The file of a service goes with its app.
			baseApp := stripServiceSuffix(strings.ToUpper(appName))
			if !IsAppReferenced(ctx, baseApp, conf) {
				targetFile := filepath.Join(conf.ComposeDir, entry.Name())
				system.SetPermissions(ctx, targetFile)
				logger.Notice(ctx, "Deleting '"+console.FormatFilePath(targetFile)+"'.")
				if err := os.Remove(targetFile); err != nil {
					logger.Warn(ctx, "Failed to remove '%s': %v", console.FormatFilePath(targetFile), err)
				}
			}
		}
	}
	return nil
}
