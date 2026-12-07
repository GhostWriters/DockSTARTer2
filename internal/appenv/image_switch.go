package appenv

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
)

// imageSourceFile is the file in an app's instance folder holding the image
// source its last merge used.
const imageSourceFile = ".image_source"

// imageName names source for a message.
func imageName(source string) string {
	if source == "" {
		return "its default image"
	}
	return "the '" + console.Literal(source) + "' image"
}

// NoteImageSource records that appName is merged with image source source, and
// warns when that differs from its last merge and its config folder holds
// files: each image may keep the app's settings in a different place. It never
// changes the folder. The first merge only records the source.
func NoteImageSource(ctx context.Context, appName, source string, conf config.AppConfig) {
	marker := filepath.Join(paths.GetInstanceDir(strings.ToLower(appName)), imageSourceFile)
	previous, err := os.ReadFile(marker)
	if err == nil && string(previous) != source {
		if folder := usedConfigFolder(ctx, appName, conf); folder != "" {
			logger.Warn(ctx, []string{
				"'{{|App|}}%s{{[-]}}' now runs %s instead of %s.",
				"Each image may keep its settings in a different place in '%s', so they may not carry over.",
				"Back up that folder before using the app, and see the app's README for anything else to change.",
			}, GetNiceName(ctx, appName), imageName(source), imageName(string(previous)), console.FormatFolderPath(folder))
		}
	}
	if err == nil && string(previous) == source {
		return
	}
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		logger.Debug(ctx, "Failed to record the image source of %s: %v", appName, err)
		return
	}
	if err := os.WriteFile(marker, []byte(source), 0o644); err != nil {
		logger.Debug(ctx, "Failed to record the image source of %s: %v", appName, err)
	}
}

// usedConfigFolder returns appName's first config folder (a .folders entry in
// DOCKER_VOLUME_CONFIG) that holds any files, or "".
func usedConfigFolder(ctx context.Context, appName string, conf config.AppConfig) string {
	folders, _ := AppFolders(ctx, appName, conf)
	for _, f := range folders {
		if !strings.Contains(f.Line, "DOCKER_VOLUME_CONFIG") {
			continue
		}
		if entries, err := os.ReadDir(f.Path); err == nil && len(entries) > 0 {
			return f.Path
		}
	}
	return ""
}
