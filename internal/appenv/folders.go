package appenv

import (
	"context"
	"fmt"
	"maps"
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

	vars, err := ListVars(filepath.Join(conf.ComposeDir, constants.EnvFileName))
	if err != nil {
		return nil, err
	}
	for _, file := range appVarFiles(appName, conf) {
		appVars, err := ListVars(file.path)
		if err != nil {
			return nil, err
		}
		maps.Copy(vars, appVars)
	}

	lines, err := ReadLines(foldersFile)
	if err != nil {
		return nil, err
	}
	var folders []AppFolder
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		path := ExpandVars(line, vars)
		if strings.Contains(path, "${") {
			logger.Warn(ctx, "The folder '%s' of '{{|App|}}%s{{[-]}}' uses a variable that isn't set.", console.Literal(line), GetNiceName(ctx, appName))
			continue
		}
		folders = append(folders, AppFolder{line, filepath.Clean(path)})
	}
	return folders, nil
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

	if len(foldersToCreate) > 0 {
		logger.Notice(ctx, "Creating config folders for '{{|App|}}%s{{[-]}}'.", niceName)
		for _, folder := range foldersToCreate {
			logger.Notice(ctx, "Creating folder '"+console.FormatFolderPath(folder)+"'")
			if err := os.MkdirAll(folder, 0755); err != nil {
				logger.Warn(ctx, []string{
					"Could not create folder '%s'",
					"Failing command: {{|FailingCommand|}}mkdir -p \"%s\"{{[-]}}",
				}, console.FormatFolderPath(folder), console.Literal(folder))
				continue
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
