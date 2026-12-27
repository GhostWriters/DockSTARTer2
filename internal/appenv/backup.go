package appenv

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/adrg/xdg"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/system"
)

// ResolveDockerVolumeConfig reads DOCKER_CONFIG_FOLDER and DOCKER_VOLUME_CONFIG
// from envFile (falling back to each variable's template default when unset)
// and returns DOCKER_VOLUME_CONFIG fully expanded to an absolute path.
func ResolveDockerVolumeConfig(ctx context.Context, envFile string, conf config.AppConfig) (string, error) {
	// 1. Get DOCKER_CONFIG_FOLDER
	dockerConfigFolder, _ := Get("DOCKER_CONFIG_FOLDER", envFile)
	if dockerConfigFolder == "" {
		dockerConfigFolder = VarDefaultValue(ctx, "DOCKER_CONFIG_FOLDER", conf)
	}
	home, _ := os.UserHomeDir()
	vars := map[string]string{"HOME": home, "XDG_CONFIG_HOME": xdg.ConfigHome}
	vars["DOCKER_CONFIG_FOLDER"] = filepath.Clean(shellExpand(sanitizePath(dockerConfigFolder), vars))

	volumeConfig, _ := Get("DOCKER_VOLUME_CONFIG", envFile)
	if volumeConfig == "" {
		volumeConfig, _ = Get("DOCKERCONFDIR", envFile)
	}
	if volumeConfig == "" {
		volumeConfig = ParseValue(VarDefaultValue(ctx, "DOCKER_VOLUME_CONFIG", conf))
	}
	folder := sanitizePath(shellExpand(volumeConfig, vars))
	if folder == "" {
		return "", logger.Errorf("Variable '{{|Var|}}DOCKER_VOLUME_CONFIG{{[-]}}' is not set.")
	}
	return filepath.Clean(folder), nil
}

// BackupEnv creates a timestamped backup of the environment files.
func BackupEnv(ctx context.Context, envFile string, conf config.AppConfig) error {
	composeFolder := filepath.Dir(envFile)

	// Check if we should backup at all
	_, err := os.Stat(envFile)
	hasEnv := err == nil

	expandedVolumeConfig, err := ResolveDockerVolumeConfig(ctx, envFile, conf)
	if err != nil {
		return err
	}

	system.TakeOwnership(ctx, expandedVolumeConfig)

	// 3. Setup backup paths
	composeBackupsFolder := filepath.Join(expandedVolumeConfig, ".compose.backups")
	composeFolderName := filepath.Base(composeFolder)

	// What's in it has the right permissions already, so this is quick.
	system.MakeFolder(ctx, composeBackupsFolder, 0o755)
	system.SetPermissions(ctx, composeBackupsFolder)

	// Retry until we find a folder name that doesn't already exist.
	var backupFolder string
	for {
		backupFolder = filepath.Join(composeBackupsFolder, fmt.Sprintf("%s.%s", composeFolderName, time.Now().Format("20060102.15.04.05")))
		if _, err := os.Stat(backupFolder); os.IsNotExist(err) {
			break
		}
		time.Sleep(time.Second)
	}

	// 4. Gather and Copy files
	var backupList []string

	// Main .env
	if hasEnv {
		backupList = append(backupList, envFile)
	}

	// .env.app.*
	files, _ := os.ReadDir(composeFolder)
	for _, f := range files {
		if !f.IsDir() && strings.HasPrefix(f.Name(), constants.AppEnvFileNamePrefix) {
			backupList = append(backupList, filepath.Join(composeFolder, f.Name()))
		}
	}

	// legacy application env folder (env_files)
	appEnvFolder := filepath.Join(composeFolder, constants.EnvFilesDirName)
	if info, err := os.Stat(appEnvFolder); err == nil && info.IsDir() {
		backupList = append(backupList, appEnvFolder)
	}

	// docker-compose.override.yml
	composeOverride := filepath.Join(composeFolder, constants.ComposeOverrideFileName)
	if _, err := os.Stat(composeOverride); err == nil {
		backupList = append(backupList, composeOverride)
	}

	sort.Strings(backupList)

	if len(backupList) > 0 {
		logger.Notice(ctx, "Backing up user files to folder:")
		logger.Notice(ctx, "\t'"+console.FormatFolderPath(backupFolder)+"'")
		system.MakeFolder(ctx, backupFolder, 0o755)
		logger.Info(ctx, "Backing up files:")
		for _, item := range backupList {
			logger.Info(ctx, "\t'"+console.FormatFilePath(item)+"'")
			dst := filepath.Join(backupFolder, filepath.Base(item))
			if info, err := os.Stat(item); err == nil && info.IsDir() {
				if err := os.CopyFS(dst, os.DirFS(item)); err != nil {
					return fmt.Errorf("Failed to copy folder: %w", err)
				}
			} else {
				if err := CopyFile(item, dst); err != nil {
					return fmt.Errorf("Failed to copy file: %w", err)
				}
			}
		}
	} else {
		logger.Info(ctx, "No files to backup.")
	}

	// Only the new one: the older ones have had this done to them.
	if len(backupList) > 0 {
		system.SetPermissions(ctx, backupFolder)
	}

	logger.Info(ctx, "Removing old compose backups.")
	pruneOldBackups(ctx, composeBackupsFolder, composeFolderName)

	legacyBackupDir := filepath.Join(expandedVolumeConfig, ".env.backups")
	if _, err := os.Stat(legacyBackupDir); err == nil {
		logger.Info(ctx, "Removing old backup location.")
		if err := os.RemoveAll(legacyBackupDir); err != nil {
			return fmt.Errorf("Failed to remove folder: %w", err)
		}
	}

	return nil
}

// shellExpand mimics a single-pass shell expansion like 'eval echo'
func shellExpand(val string, ctx map[string]string) string {
	return os.Expand(val, func(varName string) string {
		// Strip ? suffix used in `${VAR?}`
		// In bash, ${VAR?} means "error if not set", but we treat it as a normal expansion for intent
		cleanName := strings.TrimSuffix(varName, "?")

		// Handle fallback like `${VAR:-DEFAULT}`
		if strings.Contains(cleanName, ":-") {
			parts := strings.SplitN(cleanName, ":-", 2)
			name := parts[0]
			fallback := parts[1]
			if v, ok := ctx[name]; ok && v != "" {
				return v
			}
			if v := os.Getenv(name); v != "" {
				return v
			}
			return fallback
		}

		if v, ok := ctx[cleanName]; ok {
			return v
		}
		return os.Getenv(cleanName)
	})
}

// sanitizePath returns path with a "~" that it starts with replaced by the home folder.
func sanitizePath(path string) string {
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/') {
		home, _ := os.UserHomeDir()
		return home + rest
	}
	return path
}

func pruneOldBackups(ctx context.Context, backupsFolder, prefix string) {
	files, err := os.ReadDir(backupsFolder)
	if err != nil {
		return
	}

	threshold := time.Now().AddDate(0, 0, -3)
	envPruneOk := true
	composePruneOk := true

	for _, f := range files {
		fullPath := filepath.Join(backupsFolder, f.Name())
		info, err := f.Info()
		if err != nil {
			continue
		}

		// find "${COMPOSE_BACKUPS_FOLDER}" -type f -name ".env.*" -mtime +3 -delete
		if !f.IsDir() && strings.HasPrefix(f.Name(), ".env.") {
			if info.ModTime().Before(threshold) {
				if err := os.Remove(fullPath); err != nil {
					envPruneOk = false
				}
			}
		}

		// find "${COMPOSE_BACKUPS_FOLDER}" -type d -name "${COMPOSE_FOLDER_NAME}.*" -mtime +3 -prune -exec rm -rf {} +
		if f.IsDir() && strings.HasPrefix(f.Name(), prefix+".") {
			if info.ModTime().Before(threshold) {
				if err := os.RemoveAll(fullPath); err != nil {
					composePruneOk = false
				}
			}
		}
	}

	if !envPruneOk {
		logger.Warn(ctx, "Old .env backups not removed.")
	}
	if !composePruneOk {
		logger.Warn(ctx, "Old compose backups not removed.")
	}
}
