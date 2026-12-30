package compose

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/system"
	"DockSTARTer2/internal/version"
)

// startsContainers reports whether command starts containers, or makes ones to start.
// Docker then creates the folders they mount that don't exist, and gives them to root.
func startsContainers(command string) bool {
	switch command {
	case "create", "restart", "run", "start", "up", "update":
		return true
	}
	return false
}

// prepareFolders creates the folders that project's services need and that don't exist
// yet, and copies the config files that the apps' templates have to those without them. It
// returns false if the user is asked about a folder, and doesn't want to continue.
func prepareFolders(ctx context.Context, conf config.AppConfig, project *types.Project, yes bool) (bool, error) {
	folders, files, err := neededFolders(ctx, conf, project)
	if err != nil {
		return false, fmt.Errorf("failed to get the folders that the apps need: %w", err)
	}
	folders, ok, err := checkFolders(ctx, folders, conf, yes)
	if err != nil || !ok {
		return false, err
	}
	if err := appenv.CreateFolders(ctx, folders, conf); err != nil {
		return false, fmt.Errorf("failed to create the folders that the apps need: %w", err)
	}
	appenv.CopyStarterFiles(ctx, files)
	return true, nil
}

// neededFolders returns the folders in the .folders files of project's apps, the ones that
// its services mount, and those of files, the apps' starter files. The system's own are
// left to Docker, and so is what looks like a file.
func neededFolders(ctx context.Context, conf config.AppConfig, project *types.Project) (folders []appenv.AppFolder, files []appenv.StarterFile, err error) {
	apps, err := projectApps(conf, project)
	if err != nil {
		return nil, nil, err
	}
	known := map[string]bool{}
	for _, app := range apps {
		appFolders, err := appenv.AppFolders(ctx, app, conf)
		if err != nil {
			logger.Warn(ctx, "Failed to get the config folders of %s: %v", app, err)
		}
		for _, folder := range appFolders {
			known[folder.Path] = true
		}
		folders = append(folders, appFolders...)

		appFiles, err := appenv.StarterFiles(app, appFolders, conf)
		if err != nil {
			logger.Warn(ctx, "Failed to get the config files of %s: %v", app, err)
		}
		files = append(files, appFiles...)
	}
	for _, file := range files {
		known[file.Path] = true
		if folder := file.Folder(); !known[folder.Path] {
			known[folder.Path] = true
			folders = append(folders, folder)
		}
	}

	mounted, mountedFiles, err := mounts(ctx, conf, project)
	if err != nil {
		return nil, nil, err
	}
	for _, path := range mountedFiles {
		if _, isMissing := findMissingFolder(path); isMissing && !known[path] {
			logger.Warn(ctx, []string{
				"'%s' doesn't exist. It looks like a file, but Docker will create a folder with that name.",
				"If an app needs that file, delete the folder, create the file, and start the app again.",
			}, console.FormatFilePath(path))
		}
	}
	uid, gid, err := appenv.DefaultOwner(conf)
	if err != nil {
		return nil, nil, err
	}
	appdata, noAppdata := appenv.ConfigFolder(conf)
	for _, path := range mounted {
		if !known[path] && !system.IsSystemFolder(path) {
			onlyApps := noAppdata == nil && system.IsInside(path, appdata)
			folders = append(folders, appenv.AppFolder{Path: path, UID: uid, GID: gid, OnlyApps: onlyApps})
		}
	}
	return folders, files, nil
}

// fileExtensions are those of files that apps are often configured with.
var fileExtensions = []string{
	".cert", ".cfg", ".cnf", ".conf", ".crt", ".css", ".db", ".env", ".html", ".ini", ".js", ".json", ".key",
	".log", ".pem", ".properties", ".sh", ".sock", ".sqlite", ".toml", ".txt", ".xml", ".yaml", ".yml",
}

// looksLikeFile reports whether path, and target, where a container mounts it, are named as
// a file is.
func looksLikeFile(path, target string) bool {
	extension := strings.ToLower(filepath.Ext(path))
	return slices.Contains(fileExtensions, extension) && strings.EqualFold(filepath.Ext(target), extension)
}

// mounts returns the folders that project's services mount, and what they mount that looks
// like a file. A folder that only the override file has is left out, as it may be something
// that isn't DS2's to create.
func mounts(ctx context.Context, conf config.AppConfig, project *types.Project) (folders, files []string, err error) {
	templates := project
	if fileExists(filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName)) {
		if templates, err = loadProject(ctx, conf, []string{filepath.Join(conf.ComposeDir, constants.ComposeFileName)}); err != nil {
			return nil, nil, err
		}
	}
	// binds returns the paths on this computer, and whether each looks like a file.
	binds := func(services ...types.Services) map[string]bool {
		sources := map[string]bool{}
		for _, some := range services {
			for _, service := range some {
				for _, volume := range service.Volumes {
					if volume.Type == types.VolumeTypeBind {
						source := filepath.Clean(volume.Source)
						sources[source] = sources[source] || looksLikeFile(source, volume.Target)
					}
				}
			}
		}
		return sources
	}
	inTemplates := binds(templates.Services, templates.DisabledServices)
	sources := binds(project.Services)
	for _, source := range slices.Sorted(maps.Keys(sources)) {
		if sources[source] {
			files = append(files, source)
		} else if _, ok := inTemplates[source]; ok {
			folders = append(folders, source)
		}
	}
	return folders, files, nil
}

// findMissingFolder is system.FindMissingFolder. Tests replace it.
var findMissingFolder = system.FindMissingFolder

// checkFolders returns folders, without the ones that aren't to be created. It asks about
// those that may be on a disk that isn't mounted, and ok is false if they aren't wanted.
// With yes, it warns about them instead, and leaves them out.
func checkFolders(ctx context.Context, folders []appenv.AppFolder, conf config.AppConfig, yes bool) (checked []appenv.AppFolder, ok bool, err error) {
	var unsure []appenv.AppFolder
	var names []string
	for _, folder := range folders {
		missing, isMissing := findMissingFolder(folder.Path)
		if isMissing && missing.Unsure {
			unsure = append(unsure, folder)
			if name := "'" + console.FormatFolderPath(missing.First) + "'"; !slices.Contains(names, name) {
				names = append(names, name)
			}
			continue
		}
		checked = append(checked, folder)
		if !isMissing && folder.IsClosed() && !folder.IsUnused(conf) {
			logger.Warn(ctx, []string{
				"The folder '%s' is empty and belongs to root, so your apps may not be able to write to it.",
				"If a disk or a network share belongs there, it may not be mounted.",
				"If not, run '{{|UserCommand|}}sudo chown %d:%d \"%s\"{{[-]}}' to let them write to it.",
			}, console.FormatFolderPath(folder.Path), folder.UID, folder.GID, console.Literal(folder.Path))
		}
	}
	if len(unsure) == 0 {
		return checked, true, nil
	}

	subject, object := "The folder "+names[0]+" doesn't exist.", "it"
	if len(names) > 1 {
		subject, object = "The folders "+strings.Join(names, ", ")+" don't exist.", "them"
	}
	const reason = "If a disk or a network share belongs there, it may not be mounted."
	if yes || console.AssumeYesFor(ctx) {
		logger.Warn(ctx, []string{
			"%s",
			reason,
			"{{|ApplicationName|}}%s{{[-]}} doesn't create %s, so Docker will, and your apps may not be able to write there.",
		}, subject, version.ApplicationName, object)
		return checked, true, nil
	}
	answer, err := console.QuestionPrompt(ctx, logger.Notice, "Missing Folders",
		subject+"\n"+reason+"\n\nCreate "+object+" on the system disk and continue?", "N", false)
	return append(checked, unsure...), answer, err
}

// projectApps returns the enabled apps that project has services of.
func projectApps(conf config.AppConfig, project *types.Project) ([]string, error) {
	apps, err := appenv.ListEnabledApps(conf)
	return slices.DeleteFunc(apps, func(app string) bool {
		for name := range project.Services {
			// An app's other services are named "app-service".
			if service, _, _ := strings.Cut(name, "-"); strings.EqualFold(service, app) {
				return false
			}
		}
		return true
	}), err
}
