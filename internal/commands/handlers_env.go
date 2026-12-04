package commands

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
)

// EnvEditArgs returns the app, variable and file group's --env-edit argument names:
// the variable upper-cased unless the command is the -lower form, and the app when
// the argument is APP:VAR. A missing or invalid name is logged and returned as an
// error.
func EnvEditArgs(ctx context.Context, group *CommandGroup, conf config.AppConfig) (appName, varName, file string, err error) {
	if len(group.Args) == 0 {
		logger.Error(ctx, "The '{{|UserCommand|}}%s{{[-]}}' command requires a variable name.", group.Command)
		return "", "", "", fmt.Errorf("no variable name provided")
	}
	arg := group.Args[0]
	if !strings.Contains(group.Command, "-lower") {
		if app, v, ok := strings.Cut(arg, ":"); ok {
			arg = app + ":" + strings.ToUpper(v)
		} else {
			arg = strings.ToUpper(arg)
		}
	}
	varName, file = ResolveEnvVar(arg, conf)
	if !appenv.VarNameIsValid(varName, "") {
		logger.Error(ctx, "'{{|Var|}}%s{{[-]}}' is an invalid variable name.", varName)
		return "", "", "", fmt.Errorf("invalid variable name: %s", varName)
	}
	if app, _, ok := strings.Cut(arg, ":"); ok {
		appName = strings.ToUpper(app)
	}
	return appName, varName, file, nil
}

// ResolveEnvVar resolves VAR and FILE from an argument.
// Arg can be "VAR" (uses default file) or "APP:VAR" (uses app file).
func ResolveEnvVar(arg string, conf config.AppConfig) (string, string) {
	if strings.Contains(arg, ":") {
		parts := strings.SplitN(arg, ":", 2)
		appName := strings.ToLower(parts[0])
		varName := parts[1]
		filename := fmt.Sprintf("%s%s", constants.AppEnvFileNamePrefix, appName)
		return varName, filepath.Join(conf.ComposeDir, filename)
	}
	return arg, filepath.Join(conf.ComposeDir, constants.EnvFileName)
}

func HandleEnvGet(ctx context.Context, group *CommandGroup) error {
	conf := config.LoadAppConfig()

	var args []string
	baseCmd := group.Command
	if idx := strings.Index(baseCmd, "="); idx != -1 {
		args = []string{baseCmd[idx+1:]}
		baseCmd = baseCmd[:idx]
	} else {
		args = group.Args
	}

	upperCase := !strings.Contains(baseCmd, "-lower")

	for _, arg := range args {
		if !appenv.VarNameIsValid(arg, "") {
			logger.Error(ctx, "'{{|Var|}}%s{{[-]}}' is an invalid variable name.", arg)
			continue
		}
		key, file := ResolveEnvVar(arg, conf)
		if upperCase && !strings.Contains(arg, ":") {
			key = strings.ToUpper(key)
		}

		var val string
		var err error

		switch {
		case strings.HasPrefix(baseCmd, "--env-get-literal"):
			val, err = appenv.GetLiteral(key, file)
		case strings.HasPrefix(baseCmd, "--env-get-line"):
			val, err = appenv.GetLine(key, file)
		case strings.HasPrefix(baseCmd, "--env-get-line-regex"):
			var lines []string
			lines, err = appenv.GetLineRegex(key, file)
			if err == nil {
				val = strings.Join(lines, "\n")
			}
		case strings.HasPrefix(baseCmd, "--env-get"):
			val, err = appenv.Get(key, file)
		}

		if err != nil {
			logger.Error(ctx, "Error getting %s: %v", arg, err)
			continue
		}

		if val != "" {
			console.Println(val)
		}
	}
	return nil
}

func HandleEnvSet(ctx context.Context, group *CommandGroup) error {
	conf := config.LoadAppConfig()

	type kv struct {
		key string
		val string
	}
	var pairs []kv
	var retErr error

	baseCmd := group.Command
	if idx := strings.Index(baseCmd, "="); idx != -1 {
		param := baseCmd[idx+1:]
		baseCmd = baseCmd[:idx]
		parts := strings.Split(param, ",")
		if len(parts) >= 2 {
			pairs = append(pairs, kv{parts[0], strings.Join(parts[1:], ",")})
		} else {
			logger.Error(ctx, "Command %s requires a variable name and a value (separated by comma).", group.Command)
			return fmt.Errorf("invalid command format")
		}
	} else {
		for _, arg := range group.Args {
			if strings.Contains(arg, "=") {
				parts := strings.SplitN(arg, "=", 2)
				pairs = append(pairs, kv{parts[0], parts[1]})
			} else {
				logger.Error(ctx, "Argument %s missing '='", arg)
			}
		}
	}

	upperCase := !strings.Contains(baseCmd, "-lower")
	isLiteral := strings.Contains(baseCmd, "-literal")

	for _, p := range pairs {
		if !appenv.VarNameIsValid(p.key, "") {
			logger.Error(ctx, "'{{|Var|}}%s{{[-]}}' is an invalid variable name.", p.key)
			continue
		}
		varName, file := ResolveEnvVar(p.key, conf)
		if upperCase && !strings.Contains(p.key, ":") {
			varName = strings.ToUpper(varName)
		}

		if err := appenv.Create(ctx, file); err != nil {
			logger.Debug(ctx, "Ensure env file error: %v", err)
		}

		var err error
		if isLiteral {
			err = appenv.SetLiteral(ctx, varName, p.val, file)
		} else {
			err = appenv.Set(ctx, varName, p.val, file)
		}

		if err != nil {
			logger.Error(ctx, "Error setting %s: %v", p.key, err)
			retErr = err
		} else {
			logger.Debug(ctx, "Set %s=%s in %s", varName, p.val, file)
		}
	}
	return retErr
}

func HandleEnvAppVars(ctx context.Context, group *CommandGroup) error {
	conf := config.LoadAppConfig()
	args := group.Args
	if len(args) == 0 {
		// The command-line check rejects this first; reaching it is a bug.
		logger.FatalWithStack(ctx, "Command --env-appvars got no application names past the command-line check.")
		return fmt.Errorf("no application name provided")
	}

	for _, appName := range args {
		vars, err := appenv.ListAppVars(ctx, appName, conf)
		if err != nil {
			logger.Error(ctx, "Failed to list variables for %s: %v", appName, err)
			return err
		}
		for _, v := range vars {
			logger.Display(ctx, v)
		}
	}
	return nil
}

func HandleEnvAppVarsLines(ctx context.Context, group *CommandGroup) error {
	conf := config.LoadAppConfig()
	args := group.Args
	if len(args) == 0 {
		// The command-line check rejects this first; reaching it is a bug.
		logger.FatalWithStack(ctx, "Command --env-appvars-lines got no application names past the command-line check.")
		return fmt.Errorf("no application name provided")
	}

	for _, appName := range args {
		lines, err := appenv.ListAppVarLines(ctx, appName, conf)
		if err != nil {
			logger.Error(ctx, "Failed to list variable lines for %s: %v", appName, err)
			return err
		}
		for _, l := range lines {
			logger.Display(ctx, l)
		}
	}
	return nil
}

func init() {
	Handle(withGroup(HandleEnvAppVars), "--env-appvars")
	Handle(withGroup(HandleEnvAppVarsLines), "--env-appvars-lines")
	Handle(withGroup(HandleEnvGet), "--env-get", "--env-get-line", "--env-get-literal", "--env-get-lower", "--env-get-lower-line", "--env-get-lower-literal")
	Handle(withGroup(HandleEnvSet), "--env-set", "--env-set-lower", "--env-set-literal", "--env-set-lower-literal")
}
