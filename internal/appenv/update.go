package appenv

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/system"
)

// lastWrittenLineRe matches the line that stampLastWritten adds.
var lastWrittenLineRe = regexp.MustCompile(`^### Last written:\s+\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`)

// withoutLastWritten returns lines without the one that stampLastWritten added, which says
// something else each time.
func withoutLastWritten(lines []string) []string {
	if len(lines) > 1 && lastWrittenLineRe.MatchString(lines[1]) {
		return slices.Delete(slices.Clone(lines), 1, 2)
	}
	return lines
}

// stampLastWritten returns lines with one after the first, the "File:" line, that says
// when the file was written.
func stampLastWritten(lines []string, when time.Time) []string {
	if len(lines) == 0 {
		return lines
	}
	return slices.Insert(slices.Clone(lines), 1, fileHeaderLines("", when)[1])
}

// saveFormatted writes lines to file with the time in its heading, unless it has just
// those already. It reports whether it wrote them.
func saveFormatted(ctx context.Context, file string, lines []string) (written bool, err error) {
	existing, err := ReadLines(file)
	if err != nil {
		return false, err
	}
	_, statErr := os.Stat(file)
	creating := os.IsNotExist(statErr)
	if !creating && slices.Equal(withoutLastWritten(existing), lines) {
		return false, nil
	}
	if creating {
		logger.Notice(ctx, "Creating '%s'.", console.FormatFilePath(file))
	} else {
		logger.Notice(ctx, "Updating '%s'.", console.FormatFilePath(file))
	}
	now := time.Now()
	if err := writeLines(ctx, file, stampLastWritten(lines, now)); err != nil {
		return false, fmt.Errorf("Failed to write '%s': %w", file, err)
	}
	// The heading and the file system tell the same time.
	_ = os.Chtimes(file, now, now)
	return true, nil
}

// updateState has the files as Update left them.
func updateState() StateFolder {
	return StateFolder(filepath.Join(paths.GetTimestampsDir(), "env_update"))
}

// Update sorts the variables in the .env files into their sections, with headings. Files
// that are as it left them are skipped, unless force is set. It mirrors env_update.sh.
func Update(ctx context.Context, force bool) error {
	conf := config.LoadAppConfig()
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	system.MakeFolder(ctx, conf.ComposeDir, 0o755)

	if err := CleanupOrphanedEnvFiles(ctx, conf); err != nil {
		logger.Warn(ctx, "Failed to clean up the variable files that aren't used: %v", err)
	}
	// Without all of them, some variables would be taken for ones of no app.
	apps, err := ListReferencedApps(ctx, conf)
	if err != nil {
		return fmt.Errorf("Failed to list the apps in use: %w", err)
	}

	// Always shown, as looking for changes can take a while.
	logger.Notice(ctx, "Updating environment variable files.")
	if force || mainNeedsUpdate(envFile, apps) {
		lines, err := ReadVarLines(envFile)
		if err != nil {
			return fmt.Errorf("Failed to read '%s': %w", envFile, err)
		}
		written, err := saveFormatted(ctx, envFile, formatMain(ctx, envFile, lines, apps))
		if err != nil {
			return err
		}
		if !written {
			logger.Info(ctx, "File '%s' is already up to date.", console.FormatFilePath(envFile))
		}
		recordMainUpdated(envFile, apps)
	} else {
		logger.Info(ctx, "File '%s' already updated.", console.FormatFilePath(envFile))
	}

	envLines, err := ReadVarLines(envFile)
	if err != nil {
		return fmt.Errorf("Failed to read '%s': %w", envFile, err)
	}
	for _, app := range apps {
		files := appVarFiles(app, conf)
		if len(files) == 0 {
			// An app without a template can have a file of its own.
			files = []appVarFile{{path: GetAppEnvFile(app, conf), pattern: constants.AppEnvFileNamePrefix + "*"}}
		}
		for _, file := range files {
			if err := updateAppFile(ctx, force, app, file, envFile, envLines); err != nil {
				return err
			}
		}
	}
	logger.Info(ctx, "Environment variable files update complete.")
	return nil
}

// formatMain returns what the global .env file is to have in it: the global variables,
// and then those of each app. A variable of neither, as one with a name like
// PLEX__PORT__X, which no app can have, is kept with the global ones.
func formatMain(ctx context.Context, envFile string, lines, apps []string) []string {
	sections := make([][]string, len(apps))
	owned := make(map[string]bool)
	for i, app := range apps {
		sections[i] = AppVarsLines(app, lines)
		for _, line := range sections[i] {
			name, _, _ := lineVar(line)
			owned[name] = true
		}
	}
	globals := slices.DeleteFunc(slices.Clone(lines), func(line string) bool {
		name, _, _ := lineVar(line)
		return owned[name]
	})

	formatted := FormatLinesCore(ctx, globals, ReadDefaultLines(paths.GetTemplatesEnvFile()), lines, "", envFile, envFile, time.Time{}, "")
	for i, app := range apps {
		LogAppTemplateOverride(ctx, app)
		defaults := defaultLinesFor(ctx, app, constants.EnvFileName, lines)
		section := FormatLinesCore(ctx, sections[i], defaults, lines, app, envFile, "", time.Time{}, constants.EnvFileName)
		formatted = append(append(formatted, ""), section...)
	}
	return formatted
}

// defaultLinesFor returns the lines that app's template has for the file that pattern is
// for, nil if the app has no use for one, by what envLines, those of the .env file, say.
func defaultLinesFor(ctx context.Context, app, pattern string, envLines []string) []string {
	if IsAppUserDefinedFromLines(ctx, app, envLines) {
		return nil
	}
	file, err := AppInstanceFile(ctx, app, pattern)
	if err != nil {
		return nil
	}
	return ReadDefaultLines(file)
}

// updateAppFile is Update for one of app's own files.
func updateAppFile(ctx context.Context, force bool, app string, file appVarFile, envFile string, envLines []string) error {
	// The heading tells what .env has for the app, and the defaults are its template's.
	state, name := updateState(), filepath.Base(file.path)
	template := ""
	if !IsAppUserDefinedFromLines(ctx, app, envLines) {
		if template, _ = AppInstanceFile(ctx, app, file.pattern); !fileExists(template) {
			template = ""
		}
	}
	templateChanged := template != "" && state.Changed(template, name+"_template")
	if !force && !templateChanged && !state.Changed(file.path, name) && !state.Changed(envFile, name+"_"+constants.EnvFileName) {
		logger.Info(ctx, "Environment variable file '%s' already updated.", console.FormatFilePath(file.path))
		return nil
	}

	lines, err := ReadVarLines(file.path)
	if err != nil {
		return fmt.Errorf("Failed to read '%s': %w", file.path, err)
	}
	LogAppTemplateOverride(ctx, app)
	formatted := FormatLinesCore(ctx, lines, ReadDefaultLines(template), envLines, app, envFile, file.path, time.Time{}, file.pattern)
	written, err := saveFormatted(ctx, file.path, formatted)
	if err != nil {
		return err
	}
	if !written {
		logger.Info(ctx, "Environment variable file '%s' is already up to date.", console.FormatFilePath(file.path))
		system.SetPermissions(ctx, file.path)
	}
	state.Record(file.path, name)
	state.Record(envFile, name+"_"+constants.EnvFileName)
	if template != "" {
		state.Record(template, name+"_template")
	}
	return nil
}

// referencedAppsRecord is the file with the apps that Update last had in .env.
func referencedAppsRecord() string {
	return filepath.Join(string(updateState()), constants.EnvFileName+"_ReferencedApps")
}

// mainNeedsUpdate reports whether the global .env file, or which apps are in use, changed
// since the last update.
func mainNeedsUpdate(envFile string, apps []string) bool {
	recorded, err := os.ReadFile(referencedAppsRecord())
	return err != nil || strings.TrimSpace(string(recorded)) != strings.Join(apps, "\n") || updateState().Changed(envFile, constants.EnvFileName)
}

func recordMainUpdated(envFile string, apps []string) {
	updateState().Record(envFile, constants.EnvFileName)
	_ = os.WriteFile(referencedAppsRecord(), []byte(strings.Join(apps, "\n")), 0o644)
}

// GetAppEnvFile returns the absolute path to the app-specific env file (.env.app.appname).
func GetAppEnvFile(appName string, conf config.AppConfig) string {
	return filepath.Join(conf.ComposeDir, constants.AppEnvFileNamePrefix+strings.ToLower(appName))
}
