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
// changes the folder. With no record yet, the last merge counts as the default
// image, the only one before image sources.
func NoteImageSource(ctx context.Context, appName, source string, conf config.AppConfig) {
	marker := filepath.Join(paths.GetInstanceDir(strings.ToLower(appName)), imageSourceFile)
	previous, err := os.ReadFile(marker)
	if string(previous) != source {
		if folder, used := usedConfigFolder(appName, conf); used {
			where := "its config folder"
			if folder != "" {
				where = "'" + console.FormatFolderPath(folder) + "'"
			}
			logger.Warn(ctx, []string{
				"'{{|App|}}%s{{[-]}}' now runs %s instead of %s.",
				"Each image may keep its settings in a different place in %s, so they may not carry over.",
				"Back up that folder before using the app, and see the app's README for anything else to change.",
			}, GetNiceName(ctx, appName), imageName(source), imageName(string(previous)), where)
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

// usedConfigFolder returns appName's folder in ConfigFolder, blank if that isn't known, and
// reports whether it holds files. One that can't be read counts as used; one that doesn't
// exist doesn't.
func usedConfigFolder(appName string, conf config.AppConfig) (string, bool) {
	folder, err := ConfigFolder(conf)
	if err != nil {
		return "", true
	}
	folder = filepath.Join(folder, strings.ToLower(appName))
	entries, err := os.ReadDir(folder)
	return folder, err != nil && !os.IsNotExist(err) || len(entries) > 0
}
