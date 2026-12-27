package compose

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/compose-spec/compose-go/v2/dotenv"
	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
)

// projectVars returns the variables of the global .env file, read as compose reads them.
func projectVars(conf config.AppConfig) (map[string]string, error) {
	file := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	vars, err := dotenv.GetEnvFromFile(map[string]string{}, []string{file})
	if err != nil {
		return nil, fmt.Errorf("compose can't read '%s': %w", file, err)
	}
	return vars, nil
}

// projectName returns the compose project's name, as compose picks it: vars'
// COMPOSE_PROJECT_NAME (set is then true), or else the compose folder's name.
func projectName(conf config.AppConfig, vars map[string]string) (name string, set bool) {
	if name := vars["COMPOSE_PROJECT_NAME"]; name != "" {
		return name, true
	}
	return loader.NormalizeProjectName(filepath.Base(conf.ComposeDir)), false
}

// ProjectName returns the compose project's name, which compose labels containers with.
func ProjectName() string {
	conf := config.LoadAppConfig()
	vars, _ := projectVars(conf) // without them, compose's default name
	name, _ := projectName(conf, vars)
	return name
}

// loadProject loads files as one compose project, with the variables of the global .env
// file filled in.
func loadProject(ctx context.Context, conf config.AppConfig, files []string, options ...func(*loader.Options)) (*types.Project, error) {
	vars, err := projectVars(conf)
	if err != nil {
		return nil, err
	}
	name, set := projectName(conf, vars)
	details := types.ConfigDetails{WorkingDir: conf.ComposeDir, Environment: vars}
	for _, file := range files {
		details.ConfigFiles = append(details.ConfigFiles, types.ConfigFile{Filename: file})
	}
	options = append(options, func(o *loader.Options) { o.SetProjectName(name, set) })
	return loader.LoadWithContext(ctx, details, options...)
}

// loadMergedProject loads docker-compose.yml, and the override file if there is one, as
// they are on disk.
func loadMergedProject(ctx context.Context, conf config.AppConfig) (*types.Project, error) {
	files := []string{filepath.Join(conf.ComposeDir, constants.ComposeFileName)}
	if override := filepath.Join(conf.ComposeDir, constants.ComposeOverrideFileName); fileExists(override) {
		files = append(files, override)
	}
	project, err := loadProject(ctx, conf, files)
	if err != nil {
		return nil, err
	}
	// The loader leaves the file list empty; the CLI fills it, and compose labels each
	// container and job with it. The engine refuses a job whose spec, labels included,
	// differs from the one registered, so it must match what the CLI sends.
	project.ComposeFiles = files
	return project, nil
}

// LoadImageServices returns the services that use each image, none when the compose
// files can't be read.
func LoadImageServices(ctx context.Context) map[string][]string {
	services := map[string][]string{}
	project, err := loadMergedProject(ctx, config.LoadAppConfig())
	if err != nil {
		return services
	}
	for name, svc := range project.Services {
		if svc.Image != "" {
			services[svc.Image] = append(services[svc.Image], name)
		}
	}
	for _, names := range services {
		sort.Strings(names)
	}
	return services
}
