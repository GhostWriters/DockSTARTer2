package appenv

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
)

// Remove removes the variables that the apps have from their templates, once the user
// agrees: those of all disabled apps if there are no names. It mirrors appvars_purge.sh and
// appvars_purge_all.sh.
func Remove(ctx context.Context, appNames []string, conf config.AppConfig, assumeYes bool) error {
	if len(appNames) == 0 {
		envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
		disabled, err := ListDisabledApps(envFile)
		if err != nil {
			return err
		}
		if len(disabled) == 0 {
			logger.Notice(ctx, "File '%s' does not contain any disabled apps.", console.FormatFilePath(envFile))
			return nil
		}
		yes, err := console.QuestionPrompt(ctx, logger.Notice, "Remove", "Would you like to purge variables for all disabled apps?", "Y", assumeYes)
		if err != nil || !yes {
			return err
		}
		logger.Info(ctx, "Purging disabled app variables.")
		appNames, assumeYes = disabled, true
	}
	for _, app := range appNames {
		if err := removeApp(ctx, strings.ToUpper(strings.TrimSpace(app)), conf, assumeYes); err != nil {
			return err
		}
	}
	return nil
}

// removal is what's to be removed from a file.
type removal struct {
	file         string
	names, lines []string
}

// removalFrom returns what file has of the variables in the template that pattern is for,
// of those whose names start with prefix.
func removalFrom(ctx context.Context, app, file, pattern, prefix string) (removal, error) {
	r := removal{file: file}
	template, err := AppInstanceFile(ctx, app, pattern)
	if err != nil {
		return r, err
	}
	defaults, err := ListVars(template)
	if err != nil {
		return r, err
	}
	lines, err := ReadLines(file)
	if err != nil {
		return r, err
	}
	for _, line := range lines {
		name, _, _ := lineVar(line)
		if _, isDefault := defaults[name]; isDefault && strings.HasPrefix(name, prefix) {
			r.names = append(r.names, name)
			r.lines = append(r.lines, line)
		}
	}
	return r, nil
}

// list returns the lines under the name of their file, styled for a message, each
// starting with indent.
func (r removal) list(indent string) string {
	text := ""
	for _, line := range r.lines {
		text += "\n" + indent + "{{|Var|}}" + console.Literal(line) + "{{[-]}}"
	}
	return text
}

func removeApp(ctx context.Context, app string, conf config.AppConfig, assumeYes bool) error {
	if !IsAppNameValid(app) {
		return logger.Errorf("'{{|App|}}%s{{[-]}}' is not a valid application name.", console.Literal(app))
	}
	// All of them are gathered first, for the question to list them.
	removals := make([]removal, 1)
	var err error
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	if removals[0], err = removalFrom(ctx, app, envFile, constants.EnvFileName, app+"__"); err != nil {
		return err
	}
	for _, file := range appVarFiles(app, conf) {
		r, err := removalFrom(ctx, app, file.path, file.pattern, "")
		if err != nil {
			return err
		}
		removals = append(removals, r)
	}
	removals = slices.DeleteFunc(removals, func(r removal) bool { return len(r.names) == 0 })

	niceName := "'{{|App|}}" + console.Literal(GetNiceName(ctx, app)) + "{{[-]}}'"
	if len(removals) == 0 {
		logger.Warn(ctx, "%s has no variables to remove.", niceName)
		return nil
	}
	question := "Would you like to purge these settings for " + niceName + "?\n"
	for _, r := range removals {
		question += "\t" + console.FormatFilePath(r.file) + ":" + r.list("\t\t") + "\n"
	}
	yes, err := console.QuestionPrompt(ctx, logger.Notice, "Remove", question, "Y", assumeYes)
	if err != nil {
		return err
	}
	if !yes {
		logger.Info(ctx, "Keeping %s variables.", niceName)
		return nil
	}

	logger.Info(ctx, "Purging %s variables.", niceName)
	for _, r := range removals {
		logger.Notice(ctx, "Removing variables from '%s':%s", console.FormatFilePath(r.file), r.list("\t"))
		err := editLines(ctx, r.file, func(lines []string) []string { return dropVars(lines, r.names...) })
		if err != nil {
			return fmt.Errorf("Failed to remove variables from '%s': %w", r.file, err)
		}
	}
	return nil
}
