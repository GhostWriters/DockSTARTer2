package appenv

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/system"
)

// StarterFile is a file that an app needs in a config folder to start: its template's
// copy, its path, and the user and group that own it.
type StarterFile struct {
	Source, Path string
	UID, GID     int
}

// StarterFiles returns the files that the template of appName has for its config folders:
// those in its config folder, or in config-<source> if another image than the default is
// chosen. In there, <app> stands for the app's own config folder, and <app>-<name> for the
// one that its container <name> has. The one of folders that a file is in has its owner. An
// error about files in other folders comes with the files that are right.
func StarterFiles(appName string, folders []AppFolder, conf config.AppConfig) ([]StarterFile, error) {
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	name := "config"
	if source := ImageSource(appName, envFile); source != "" {
		if !validImageSource.MatchString(source) {
			return nil, nil
		}
		name += "-" + source
	}
	template := TemplateFile(appName, name)
	if !system.IsFolder(template) {
		return nil, nil
	}
	vars, err := ListVars(envFile)
	if err != nil {
		return nil, err
	}
	configFolder := ExpandVars("${DOCKER_VOLUME_CONFIG}", vars)
	if !filepath.IsAbs(configFolder) {
		return nil, errors.New("DOCKER_VOLUME_CONFIG isn't a full path")
	}
	uid, gid := defaultOwner(vars)

	base := strings.ToLower(AppNameToBaseAppName(appName))
	var files []StarterFile
	var misplaced error
	err = filepath.WalkDir(template, func(source string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		name, err := filepath.Rel(template, source)
		if err != nil {
			return err
		}
		top, rest, inFolder := strings.Cut(filepath.ToSlash(name), "/")
		container, isOwn := strings.CutPrefix(top, base)
		if !inFolder || !isOwn || container != "" && container[0] != '-' {
			misplaced = errors.Join(misplaced, fmt.Errorf("'%s' isn't in a folder named '%s' or '%s-<name>', so it isn't copied", source, base, base))
			return nil
		}
		file := StarterFile{
			Source: source,
			Path:   filepath.Join(configFolder, strings.ToLower(appName)+container, filepath.FromSlash(rest)),
			UID:    uid, GID: gid,
		}
		nearest := ""
		for _, folder := range folders {
			if len(folder.Path) > len(nearest) && system.IsInside(file.Path, folder.Path) {
				nearest, file.UID, file.GID = folder.Path, folder.UID, folder.GID
			}
		}
		files = append(files, file)
		return nil
	})
	return files, errors.Join(err, misplaced)
}

// Folder returns the folder that f is in.
func (f StarterFile) Folder() AppFolder {
	return AppFolder{Path: filepath.Dir(f.Path), UID: f.UID, GID: f.GID}
}

// CopyStarterFiles copies those of files that don't exist yet. One whose folder doesn't
// exist, or isn't its owner's (IsClosed), is left out: a disk may belong there.
func CopyStarterFiles(ctx context.Context, files []StarterFile) {
	var missing []StarterFile
	for _, file := range files {
		if _, err := os.Lstat(file.Path); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if folder := file.Folder(); !system.IsFolder(folder.Path) || folder.IsClosed() {
			continue
		}
		missing = append(missing, file)
	}
	if len(missing) == 0 {
		return
	}
	logger.Notice(ctx, "Copying the config files that the apps need to start:")
	for _, file := range missing {
		logger.Notice(ctx, "\t"+console.FormatFilePath(file.Path))
	}
	for _, file := range missing {
		if err := system.CopyNewFile(ctx, file.Source, file.Path); err != nil {
			logger.Warn(ctx, []string{
				"Could not copy config file to '%s'",
				"Failing command: {{|FailingCommand|}}cp \"%s\" \"%s\"{{[-]}}",
			}, console.FormatFilePath(file.Path), console.Literal(file.Source), console.Literal(file.Path))
			continue
		}
		if err := system.SetOwner(ctx, file.Path, file.UID, file.GID); err != nil {
			logger.Warn(ctx, "Could not set the owner of file '%s' to user '{{|User|}}%d{{[-]}}' and group '{{|User|}}%d{{[-]}}': %v",
				console.FormatFilePath(file.Path), file.UID, file.GID, err)
		}
	}
}
