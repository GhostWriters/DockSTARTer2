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
// yet. It returns false if the user is asked about one, and doesn't want to continue.
func prepareFolders(ctx context.Context, conf config.AppConfig, project *types.Project, yes bool) (bool, error) {
	folders, err := neededFolders(ctx, conf, project)
	if err != nil {
		return false, fmt.Errorf("failed to get the folders that the apps need: %w", err)
	}
	folders, ok, err := checkFolders(ctx, folders, yes)
	if err != nil || !ok {
		return false, err
	}
	if err := appenv.CreateFolders(ctx, folders, conf); err != nil {
		return false, fmt.Errorf("failed to create the folders that the apps need: %w", err)
	}
	return true, nil
}

// neededFolders returns the folders in the .folders files of project's apps, and the ones
// that its services mount. The system's own are left to Docker.
func neededFolders(ctx context.Context, conf config.AppConfig, project *types.Project) ([]appenv.AppFolder, error) {
	apps, err := projectApps(conf, project)
	if err != nil {
		return nil, err
	}
	var folders []appenv.AppFolder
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
	}

	mounted, err := mountedFolders(ctx, conf, project)
	if err != nil {
		return nil, err
	}
	uid, gid, err := appenv.DefaultOwner(conf)
	if err != nil {
		return nil, err
	}
	for _, path := range mounted {
		if !known[path] && !system.IsSystemFolder(path) {
			folders = append(folders, appenv.AppFolder{Path: path, UID: uid, GID: gid})
		}
	}
	return folders, nil
}

// mountedFolders returns what project's services mount, except for what only the override
// file has, as that may be something that isn't DS2's to create.
func mountedFolders(ctx context.Context, conf config.AppConfig, project *types.Project) ([]string, error) {
	templates := project
	if fileExists(filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName)) {
		var err error
		if templates, err = loadProject(ctx, conf, []string{filepath.Join(conf.ComposeDir, constants.ComposeFileName)}); err != nil {
			return nil, err
		}
	}
	mounts := func(services ...types.Services) map[string]bool {
		sources := map[string]bool{}
		for _, some := range services {
			for _, service := range some {
				for _, volume := range service.Volumes {
					if volume.Type == types.VolumeTypeBind {
						sources[filepath.Clean(volume.Source)] = true
					}
				}
			}
		}
		return sources
	}
	inTemplates := mounts(templates.Services, templates.DisabledServices)
	sources := mounts(project.Services)
	maps.DeleteFunc(sources, func(source string, _ bool) bool { return !inTemplates[source] })
	return slices.Sorted(maps.Keys(sources)), nil
}

// findMissingFolder is system.FindMissingFolder. Tests replace it.
var findMissingFolder = system.FindMissingFolder

// checkFolders returns folders, without the ones that aren't to be created. It asks about
// those that may be on a disk that isn't mounted, and ok is false if they aren't wanted.
// With yes, it warns about them instead, and leaves them out.
func checkFolders(ctx context.Context, folders []appenv.AppFolder, yes bool) (checked []appenv.AppFolder, ok bool, err error) {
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
		if !isMissing && folder.Name == "" && folder.IsClosed() {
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
