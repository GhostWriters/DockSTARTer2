package appenv

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/system"
)

// AppFolder is one line of an app's .folders file: as written, and expanded.
type AppFolder struct {
	Line, Path string
}

// AppFolders returns the folders in appName's .folders file, in file order,
// expanded with the variables of its .env and .env.app files.
func AppFolders(ctx context.Context, appNameRaw string, conf config.AppConfig) ([]AppFolder, error) {
	appName := strings.ToLower(appNameRaw)
	foldersFile, err := AppInstanceFile(ctx, appName, "*.folders")
	if err != nil {
		return nil, fmt.Errorf("failed to get folders template for %s: %w", appName, err)
	}
	if foldersFile == "" || !fileExists(foldersFile) {
		return nil, nil
	}

	// Load environment variables for expansion context
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)

	vars, err := ListVars(envFile)
	if err != nil {
		logger.Debug(ctx, "Failed to list global vars for expansion: %v", err)
	}

	// Combine vars from every one of the app's .env.app.* files -- the
	// plain file, plus (for a multi-service app) any per-service or
	// shared/virtual files -- so a .folders line referencing a
	// service-scoped var (e.g. a database path built from a per-service
	// var) still expands correctly.
	baseApp := strings.ToLower(AppNameToBaseAppName(strings.ToUpper(appName)))
	for _, pattern := range TemplateAppVarFileSuffixes(baseApp) {
		appEnvFile := filepath.Join(conf.ComposeDir, strings.ReplaceAll(pattern, "*", appName))
		appVars, err := ListVars(appEnvFile)
		if err != nil {
			logger.Debug(ctx, "Failed to list app vars for expansion from %s: %v", appEnvFile, err)
			continue
		}
		for k, v := range appVars {
			vars[k] = v
		}
	}

	f, err := os.Open(foldersFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var folders []AppFolder
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if expanded := ExpandVars(line, vars); expanded != "" {
			folders = append(folders, AppFolder{line, filepath.Clean(expanded)})
		}
	}
	return folders, scanner.Err()
}

// CreateAppFolders creates the folders in appName's .folders file that don't
// exist yet. Mirrors appfolders_create.sh
func CreateAppFolders(ctx context.Context, appNameRaw string, conf config.AppConfig) error {
	niceName := GetNiceName(ctx, strings.ToLower(appNameRaw))
	folders, err := AppFolders(ctx, appNameRaw, conf)
	if err != nil {
		return err
	}
	var foldersToCreate []string
	for _, folder := range folders {
		if _, err := os.Stat(folder.Path); os.IsNotExist(err) {
			foldersToCreate = append(foldersToCreate, folder.Path)
		}
	}

	// Create folders and log
	if len(foldersToCreate) > 0 {
		logger.Notice(ctx, "Creating config folders for '{{|App|}}%s{{[-]}}'.", niceName)
		for _, folder := range foldersToCreate {
			logger.Notice(ctx, "Creating folder '"+console.FormatFolderPath(folder)+"'")
			if err := os.MkdirAll(folder, 0755); err != nil {
				logger.Warn(ctx, []string{
					"Could not create folder '%s'",
					"Failing command: {{|FailingCommand|}}mkdir -p \"%s\"{{[-]}}",
				}, console.FormatFolderPath(folder), folder)
			}
			system.SetPermissions(ctx, folder)
		}
	}

	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
