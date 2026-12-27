package compose

import (
	"context"
	"os"
	"path/filepath"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/paths"
)

// mergeState has the files that docker-compose.yml was made from as they were then.
func mergeState() appenv.StateFolder {
	return appenv.StateFolder(filepath.Join(paths.GetTimestampsDir(), "yml_merge"))
}

// mergedFiles returns the files, besides the templates, that docker-compose.yml depends
// on, itself being the first, and the apps in it.
func mergedFiles(conf config.AppConfig) (files, apps []string) {
	files = []string{
		filepath.Join(conf.ComposeDir, constants.ComposeFileName),
		filepath.Join(conf.ComposeDir, constants.EnvFileName),
	}
	apps, _ = appenv.ListEnabledApps(conf)
	for _, app := range apps {
		files = append(files, appenv.AppVarFilePaths(app, conf)...)
	}
	return files, apps
}

// NeedsYMLMerge reports whether something that docker-compose.yml depends on changed since
// it was made.
func NeedsYMLMerge(ctx context.Context, force bool) bool {
	if force {
		return true
	}
	state := mergeState()
	files, apps := mergedFiles(config.LoadAppConfig())
	for _, file := range files {
		if state.Changed(file, filepath.Base(file)) {
			return true
		}
	}
	made, err := os.Stat(files[0])
	if err != nil {
		return true
	}
	for _, app := range apps {
		if appenv.TemplateSourceChanged(string(state), app) || appenv.AppTemplateChangedSince(app, made.ModTime()) {
			return true
		}
	}
	return false
}

// UnsetNeedsYMLMerge records what docker-compose.yml was made from.
func UnsetNeedsYMLMerge(ctx context.Context) {
	state := mergeState()
	_ = os.RemoveAll(string(state))
	_ = os.MkdirAll(string(state), 0o755)
	files, apps := mergedFiles(config.LoadAppConfig())
	for _, file := range files {
		state.Record(file, filepath.Base(file))
	}
	for _, app := range apps {
		appenv.RecordTemplateSource(string(state), app)
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
