package compose

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/compose-spec/compose-go/v2/dotenv"
	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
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

	envFile := filepath.Join(conf.ComposeDir, ".env")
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
				"Please run '{{|UserCommand|}}ds2 --status-disable %s{{[-]}}' to disable it.",
				niceName)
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

	composePath := filepath.Join(conf.ComposeDir, "docker-compose.yml")

	// Load environment variables for interpolation from .env
	envMap := make(map[string]string)
	if vars, err := dotenv.GetEnvFromFile(make(map[string]string), []string{envFile}); err == nil {
		for k, v := range vars {
			envMap[strings.Clone(k)] = strings.Clone(v)
		}
	}

	configFiles := make([]types.ConfigFile, len(composeFiles))
	for i, f := range composeFiles {
		configFiles[i] = types.ConfigFile{Filename: f}
	}

	configDetails := types.ConfigDetails{
		WorkingDir:  conf.ComposeDir,
		ConfigFiles: configFiles,
		Environment: envMap,
	}

	projectName := envMap["COMPOSE_PROJECT_NAME"]
	override := true
	if projectName == "" {
		projectName = loader.NormalizeProjectName(filepath.Base(conf.ComposeDir))
		override = false
	}

	project, err := loader.LoadWithContext(ctx, configDetails, func(options *loader.Options) {
		options.SetProjectName(projectName, override)
		options.SkipInterpolation = false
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
		logger.Error(ctx, "Failed to load compose configurations: %v", err)
		return fmt.Errorf("failed to load compose configurations: %w", err)
	}

	for i, service := range project.Services {
		service.EnvFiles = nil
		project.Services[i] = service
	}

	marshaledProject, err := project.MarshalYAML()
	if err != nil {
		logger.Error(ctx, "Failed to marshal merged compose configuration: %v", err)
		return fmt.Errorf("failed to marshal merged compose configuration: %w", err)
	}

	existing, _ := os.ReadFile(composePath)
	if !bytes.Equal(existing, marshaledProject) {
		if err := os.WriteFile(composePath, marshaledProject, 0644); err != nil {
			logger.FatalWithStack(ctx, []string{
				"Failed to copy file.",
				"Failing command: {{|FailingCommand|}}cp -f \"<tmp>\" \"" + composePath + "\"{{[-]}}",
			})
		}
	}

	// Mark YML merge as complete
	UnsetNeedsYMLMerge(ctx)

	// Warns for each app whose image source changed since its last merge.
	for _, appName := range enabledApps {
		appenv.NoteImageSource(ctx, appName, mergedSources[appName], conf)
	}

	return nil
}

// mergeNoApps writes composeFile as an empty project, so only the override's services
// run. When the override defines no services either, it fails and leaves the merge
// marked as needed, so the next run checks the override again.
func mergeNoApps(ctx context.Context, conf config.AppConfig, composeFile string) error {
	logger.Notice(ctx, "No enabled apps. '"+console.FormatFilePath(composeFile)+"' has no services.")
	empty := []byte("services: {}\n")
	if existing, _ := os.ReadFile(composeFile); !bytes.Equal(existing, empty) {
		if err := os.WriteFile(composeFile, empty, 0644); err != nil {
			logger.FatalWithStack(ctx, []string{
				"Failed to copy file.",
				"Failing command: {{|FailingCommand|}}cp -f \"<tmp>\" \"" + composeFile + "\"{{[-]}}",
			})
		}
	}
	overrideFile := filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName)
	if !appenv.OverrideHasServices(conf) {
		logger.Error(ctx, "No enabled apps, and '"+console.FormatFilePath(overrideFile)+"' has no services.")
		return reportedError{fmt.Errorf("no enabled apps, and %s has no services", constants.ComposeOverrideFileName)}
	}
	logger.Notice(ctx, "Using only the services in '"+console.FormatFilePath(overrideFile)+"'.")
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
		logger.Error(ctx, "Folder '"+console.FormatFolderPath(instanceFolder)+"/' does not exist.")
		return nil, fmt.Errorf("folder %s does not exist", instanceFolder)
	}
	info := func(file string) {
		if report {
			logger.Info(ctx, "File '"+console.FormatFilePath(file)+"' does not exist.")
		}
	}
	// The image source picks each file's variant: <name>-<source>.yml.
	if source != "" && !appenv.HasImageSource(appName, source) {
		if report {
			logger.Error(ctx, "'{{|Var|}}%s{{[-]}}' is '%s', but {{|App|}}%s{{[-]}} has no '%s' image.",
				appenv.ImageSourceVar(appName), console.Literal(source), appNameLower, console.Literal(source))
		}
		return nil, fmt.Errorf("%s has no %s image", appNameLower, source)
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
		if report {
			logger.Error(ctx, "The '%s' image of {{|App|}}%s{{[-]}} isn't available on %s.", console.Literal(source), appNameLower, arch)
		}
		return nil, fmt.Errorf("%s's %s image isn't available on %s", appNameLower, source, arch)
	}
	if err != nil {
		return nil, err
	}
	archFile, err := appenv.AppInstanceFile(ctx, appName, archSuffix)
	if err != nil {
		return nil, fmt.Errorf("failed to get arch file for %s: %w", appName, err)
	}
	if archFile == "" || !fileExists(archFile) {
		if report {
			logger.Error(ctx, "File '"+console.FormatFilePath(archFile)+"' does not exist.")
		}
		return nil, fmt.Errorf("file %s does not exist", archFile)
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
		if report {
			logger.Error(ctx, "The '%s' image of {{|App|}}%s{{[-]}} has an empty main file.", console.Literal(source), appNameLower)
		}
		return nil, fmt.Errorf("%s's %s main file is empty", appNameLower, source)
	}
	mainFile, err := appenv.AppInstanceFile(ctx, appName, mainSuffix)
	if err != nil {
		return nil, err
	}
	if mainFile == "" || !fileExists(mainFile) {
		expectedMain := filepath.Join(instanceFolder, fmt.Sprintf("%s.yml", appNameLower))
		if report {
			logger.Error(ctx, "File '"+console.FormatFilePath(expectedMain)+"' does not exist.")
		}
		return nil, fmt.Errorf("file %s does not exist", expectedMain)
	}
	return append(files, mainFile), nil
}
