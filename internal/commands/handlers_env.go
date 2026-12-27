package commands

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
)

// EnvEditArgs returns the app, variable and file that the argument of --env-edit names:
// the app only when it's APP:VAR.
func EnvEditArgs(group *CommandGroup, conf config.AppConfig) (appName, varName, file string, err error) {
	varName, file, err = envVar(group, group.Args[0], conf)
	if err != nil {
		return "", "", "", err
	}
	if app, _, ok := strings.Cut(group.Args[0], ":"); ok {
		appName = strings.ToUpper(app)
	}
	return appName, varName, file, nil
}

// envVar returns the variable arg names for group's command, and its file: .env for
// VAR, the app's own for APP:VAR. The variable is upper-cased unless the command is
// a -lower form.
func envVar(group *CommandGroup, arg string, conf config.AppConfig) (varName, file string, err error) {
	if !appenv.VarNameIsValid(arg, "") {
		return "", "", logger.Errorf("'{{|Var|}}%s{{[-]}}' is an invalid variable name.", console.Literal(arg))
	}
	varName, file = arg, constants.EnvFileName
	if app, v, ok := strings.Cut(arg, ":"); ok {
		varName, file = v, constants.AppEnvFileNamePrefix+strings.ToLower(app)
	}
	if !strings.Contains(group.Command, "-lower") {
		varName = strings.ToUpper(varName)
	}
	return varName, filepath.Join(conf.ComposeDir, file), nil
}

// HandleEnvGet prints the value, line or literal value of each variable, one line
// each: an empty one for a variable that isn't set.
func HandleEnvGet(ctx context.Context, group *CommandGroup) error {
	conf := config.LoadAppConfig()

	get := appenv.Get
	switch {
	case strings.HasSuffix(group.Command, "-line"):
		get = appenv.GetLine
	case strings.HasSuffix(group.Command, "-literal"):
		get = appenv.GetLiteral
	}

	var errs []error
	for _, arg := range group.Args {
		varName, file, err := envVar(group, arg, conf)
		if err != nil {
			errs = append(errs, logger.Report(ctx, err))
			continue
		}
		if _, err := os.Stat(file); os.IsNotExist(err) {
			logger.Warn(ctx, "File '"+console.FormatFilePath(file)+"' does not exist.")
		}
		val, err := get(varName, file)
		if err != nil {
			logger.Error(ctx, "Failed to read '{{|Var|}}%s{{[-]}}': %v", console.Literal(arg), err)
			errs = append(errs, err)
			continue
		}
		printRaw(ctx, val)
	}
	return logger.Reported(errors.Join(errs...))
}

// HandleEnvSet sets each VAR=value or APP:VAR=value, then updates the env files, so
// a new variable gets its place in them.
func HandleEnvSet(ctx context.Context, group *CommandGroup) error {
	conf := config.LoadAppConfig()

	set := appenv.Set
	if strings.HasSuffix(group.Command, "-literal") {
		set = appenv.SetLiteral
	}

	var errs []error
	changed := false
	for _, arg := range group.Args {
		name, val, _ := strings.Cut(arg, "=")
		varName, file, err := envVar(group, name, conf)
		if err != nil {
			errs = append(errs, logger.Report(ctx, err))
			continue
		}
		if err := set(ctx, varName, val, file); err != nil {
			logger.Error(ctx, "Failed to set '{{|Var|}}%s{{[-]}}': %v", console.Literal(name), err)
			errs = append(errs, err)
			continue
		}
		logger.Debug(ctx, "Set %s=%s in %s", varName, console.Literal(val), console.Literal(file))
		changed = true
	}
	if changed {
		if err := appenv.Update(ctx, false); err != nil {
			logger.Warn(ctx, "Failed to update env usage: %v", err)
		}
	}
	return logger.Reported(errors.Join(errs...))
}

// HandleEnvAppVars implements --env-appvars, which lists the variables of apps, and
// --env-appvars-lines, which lists their lines.
func HandleEnvAppVars(ctx context.Context, group *CommandGroup) error {
	conf := config.LoadAppConfig()
	what, list := "variables", appenv.ListAppVars
	if group.Command == "--env-appvars-lines" {
		what, list = "variable lines", appenv.ListAppVarLines
	}
	for _, app := range group.Args {
		found, err := list(ctx, app, conf)
		if err != nil {
			return logger.Errorf("Failed to list the %s of '{{|App|}}%s{{[-]}}': %w", what, console.Literal(app), err)
		}
		for _, line := range found {
			printRaw(ctx, line)
		}
	}
	return nil
}

// HandleEnvAppFiles implements --env-appfiles, which lists an app's variable files: more
// than one for an app with several services.
func HandleEnvAppFiles(ctx context.Context, group *CommandGroup) error {
	shown := console.Literal(group.Args[0])
	files := appenv.AppVarFileNames(group.Args[0], config.LoadAppConfig())
	if len(files) == 0 {
		logger.Notice(ctx, "No .env.app.* files found for '{{|App|}}%s{{[-]}}'.", shown)
		return nil
	}
	slices.Sort(files)
	logger.Notice(ctx, "'{{|App|}}%s{{[-]}}' var files:", shown)
	for _, file := range files {
		printRaw(ctx, file)
	}
	return nil
}

func init() {
	Handle(withGroup(HandleEnvAppVars), "--env-appvars", "--env-appvars-lines")
	Handle(withGroup(HandleEnvAppFiles), "--env-appfiles")
	Handle(withGroup(HandleEnvGet), "--env-get", "--env-get-line", "--env-get-literal", "--env-get-lower", "--env-get-lower-line", "--env-get-lower-literal")
	Handle(withGroup(HandleEnvSet), "--env-set", "--env-set-lower", "--env-set-literal", "--env-set-lower-literal")
}
