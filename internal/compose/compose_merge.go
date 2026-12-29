package compose

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/atomicfile"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/version"
)

// MergeYML merges enabled app templates into docker-compose.yml
func MergeYML(ctx context.Context, force bool) error {
	conf := config.LoadAppConfig()
	composeFile := filepath.Join(conf.ComposeDir, constants.ComposeFileName)

	// 1. Check if merge is needed (Mirror Bash which checks this BEFORE setup tasks)
	if !force && !NeedsYMLMerge(ctx, false) {
		logger.Notice(ctx, "Enabled app templates already merged to '"+console.FormatFilePath(composeFile)+"'.")
		return nil
	}

	// 2. Ensure appvars are created first
	if err := appenv.CreateAll(ctx, force, conf); err != nil {
		return err
	}

	// 3. Dual Check (CreateAll might have modified files)
	if !force && !NeedsYMLMerge(ctx, false) {
		logger.Notice(ctx, "Enabled app templates already merged to '"+console.FormatFilePath(composeFile)+"'.")
		return nil
	}

	logger.Notice(ctx, "Adding enabled app templates to merge '"+console.FormatFilePath(composeFile)+"'.")

	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	enabledApps, err := appenv.ListEnabledApps(conf)
	if err != nil {
		return fmt.Errorf("failed to get enabled apps: %w", err)
	}

	if len(enabledApps) == 0 {
		return mergeNoApps(ctx, conf, composeFile)
	}

	var composeFiles []string
	// The image source each app is merged with, recorded once the merge succeeds.
	mergedSources := make(map[string]string, len(enabledApps))
	for _, appName := range enabledApps {
		niceName := appenv.GetNiceName(ctx, appName)
		appenv.LogAppTemplateOverride(ctx, appName)

		// Check if app is deprecated
		if appenv.IsAppDeprecated(ctx, appName) {
			logger.Warn(ctx,
				"'{{|App|}}%s{{[-]}}' IS DEPRECATED!",
				niceName)
			logger.Warn(ctx,
				"Please run '{{|UserCommand|}}%s --status-disable %s{{[-]}}' to disable it.",
				version.CommandName, niceName)
		}

		source := appenv.ImageSource(appName, envFile)
		files, err := appTemplateFiles(ctx, conf.Arch, appName, envFile, source, true)
		if err != nil {
			return err
		}
		mergedSources[appName] = source
		composeFiles = append(composeFiles, files...)

		// Create config folders (mirrors yml_merge.sh logic)
		if err := appenv.CreateAppFolders(ctx, appName, conf); err != nil {
			logger.Warn(ctx, "Failed to create config folders for %s: %v", appName, err)
		}
	}

	// Use SDK to load and merge all compose files
	project, err := loadProject(ctx, conf, composeFiles, func(options *loader.Options) {
		options.SkipValidation = true
		// Match `docker compose config`'s own CLI behavior (and DS1's
		// output, which shells out to that CLI): drop top-level
		// networks/volumes/secrets/configs/models that no active service
		// actually references, rather than leaving orphaned declarations
		// (e.g. a named volume block for a mount a service defines as a
		// bind mount instead) in the merged docker-compose.yml.
		options.PruneUnnecessaryResources = true
	})
	if err != nil {
		return fmt.Errorf("Failed to merge the app templates: %w", err)
	}

	for i, service := range project.Services {
		service.EnvFiles = nil
		project.Services[i] = service
	}

	marshaledProject, err := mergedYAML(project)
	if err != nil {
		return fmt.Errorf("Failed to write the merged app templates as YAML: %w", err)
	}

	writeComposeFile(ctx, composeFile, marshaledProject)

	// Mark YML merge as complete
	UnsetNeedsYMLMerge(ctx)

	// Warns for each app whose image source changed since its last merge.
	for _, appName := range enabledApps {
		appenv.NoteImageSource(ctx, appName, mergedSources[appName], conf)
	}

	return nil
}

// mergedYAML returns project as the content of docker-compose.yml. Loading that file
// expands its variables again, so a literal $ is written as $$, as `docker compose
// config` does.
func mergedYAML(project *types.Project) ([]byte, error) {
	data, err := project.MarshalYAML()
	if err != nil {
		return nil, err
	}
	return bytes.ReplaceAll(data, []byte("$"), []byte("$$")), nil
}

// writeComposeFile makes data the content of docker-compose.yml, unless it is already.
func writeComposeFile(ctx context.Context, file string, data []byte) {
	if existing, err := os.ReadFile(file); err == nil && bytes.Equal(existing, data) {
		return
	}
	if err := atomicfile.Write(file, data, 0o644); err != nil {
		logger.FatalWithStack(ctx, "Failed to write '%s': %v", console.FormatFilePath(file), err)
	}
}

// mergeNoApps writes composeFile as an empty project, so only the override's services
// run. When the override defines no services either, it fails and leaves the merge
// marked as needed, so the next run checks the override again.
func mergeNoApps(ctx context.Context, conf config.AppConfig, composeFile string) error {
	logger.Notice(ctx, "No enabled apps. '%s' has no services.", console.FormatFilePath(composeFile))
	writeComposeFile(ctx, composeFile, []byte("services: {}\n"))
	overrideFile := console.FormatFilePath(filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName))
	if !appenv.OverrideHasServices(conf) {
		return logger.Errorf("No enabled apps, and '%s' has no services.", overrideFile)
	}
	logger.Notice(ctx, "Using only the services in '%s'.", overrideFile)
	UnsetNeedsYMLMerge(ctx)
	return nil
}

// appTemplateFiles returns the template files that make up appName in the merged
// compose file, in merge order: its arch file, its hostname and ports files or its
// netmode file, its storage and devices files, then its main file, each image
// source source's variant where it has one (see appenv.VariantSuffix). With report, it
// checks the app's instance folder and logs what's missing, as the merge does; without
// it, it does neither, for a preview before anything is merged.
func appTemplateFiles(ctx context.Context, arch, appName, envFile, source string, report bool) ([]string, error) {
	appNameLower := strings.ToLower(appName)
	instanceFolder := paths.GetInstanceDir(appNameLower)
	if report && !dirExists(instanceFolder) {
		return nil, logger.Errorf("Folder '%s/' does not exist.", console.FormatFolderPath(instanceFolder))
	}
	info := func(file string) {
		if report {
			logger.Info(ctx, "File '"+console.FormatFilePath(file)+"' does not exist.")
		}
	}
	// The image source picks each file's variant: <name>-<source>.yml.
	if source != "" && !appenv.HasImageSource(appName, source) {
		return nil, logger.Errorf("'{{|Var|}}%s{{[-]}}' is '%s', but {{|App|}}%s{{[-]}} has no '%s' image.",
			appenv.ImageSourceVar(appName), console.Literal(source), appNameLower, console.Literal(source))
	}
	var files []string
	// optional adds the instance file for suffix when it exists, or its variant's.
	optional := func(suffix string) error {
		suffix, skip, err := appenv.VariantSuffix(appName, suffix, source, false)
		if err != nil || skip {
			return err
		}
		file, err := appenv.AppInstanceFile(ctx, appName, suffix)
		if err != nil {
			return err
		}
		if file != "" && fileExists(file) {
			files = append(files, file)
		} else if file != "" {
			info(file)
		}
		return nil
	}

	// Get architecture-specific file
	archSuffix, _, err := appenv.VariantSuffix(appName, fmt.Sprintf("*.%s.yml", arch), source, true)
	if errors.Is(err, appenv.ErrImageNotForArch) {
		return nil, logger.Errorf("The '%s' image of {{|App|}}%s{{[-]}} isn't available on %s.", console.Literal(source), appNameLower, arch)
	}
	if err != nil {
		return nil, err
	}
	archFile, err := appenv.AppInstanceFile(ctx, appName, archSuffix)
	if err != nil {
		return nil, fmt.Errorf("failed to get arch file for %s: %w", appName, err)
	}
	if archFile == "" {
		archFile = filepath.Join(instanceFolder, fmt.Sprintf("%s.%s.yml", appNameLower, arch))
	}
	if !fileExists(archFile) {
		return nil, logger.Errorf("File '%s' does not exist.", console.FormatFilePath(archFile))
	}
	files = append(files, archFile)

	// Network mode specific files
	netMode, _ := appenv.Get(fmt.Sprintf("%s__NETWORK_MODE", appName), envFile)
	if netMode == "" || netMode == "bridge" {
		if err := optional("*.hostname.yml"); err != nil {
			return nil, err
		}
		if err := optional("*.ports.yml"); err != nil {
			return nil, err
		}
	} else if err := optional("*.netmode.yml"); err != nil {
		return nil, err
	}

	// Storage files
	multipleStorage, _ := appenv.Get("DOCKER_MULTIPLE_STORAGE", envFile)
	storageNumbers := []string{""}
	if appenv.IsTrue(multipleStorage) {
		storageNumbers = append(storageNumbers, "2", "3", "4")
	}
	for _, num := range storageNumbers {
		storageOn, _ := appenv.Get(fmt.Sprintf("%s__STORAGE%s_ON", appName, num), envFile)
		if storageOn == "" {
			storageOn, _ = appenv.Get(fmt.Sprintf("DOCKER_STORAGE%s_ON", num), envFile)
		}
		if appenv.IsTrue(storageOn) {
			if storageVolume, _ := appenv.Get(fmt.Sprintf("DOCKER_VOLUME_STORAGE%s", num), envFile); storageVolume != "" {
				if err := optional(fmt.Sprintf("*.storage%s.yml", num)); err != nil {
					return nil, err
				}
			}
		}
	}

	// Devices file
	if appDevices, _ := appenv.Get(fmt.Sprintf("%s__DEVICES", appName), envFile); appenv.IsTrue(appDevices) {
		if err := optional("*.devices.yml"); err != nil {
			return nil, err
		}
	}

	// Main file (always last)
	mainSuffix, skip, err := appenv.VariantSuffix(appName, "*.yml", source, false)
	if err != nil {
		return nil, err
	}
	if skip {
		return nil, logger.Errorf("The '%s' image of {{|App|}}%s{{[-]}} has an empty main file.", console.Literal(source), appNameLower)
	}
	mainFile, err := appenv.AppInstanceFile(ctx, appName, mainSuffix)
	if err != nil {
		return nil, err
	}
	if mainFile == "" || !fileExists(mainFile) {
		expectedMain := filepath.Join(instanceFolder, fmt.Sprintf("%s.yml", appNameLower))
		return nil, logger.Errorf("File '%s' does not exist.", console.FormatFilePath(expectedMain))
	}
	return append(files, mainFile), nil
}
