package commands

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/version"
)

// templateArgs returns the app that the arguments of --app-template-extract or
// --app-template-new name, as it's typed, and the folder for its template: one in the
// folder of the user's templates, or in a subfolder of that, given as "user:<folder>".
// DS2 doesn't look for templates anywhere else.
func templateArgs(args []string) (app, folder string, err error) {
	app = strings.Trim(strings.TrimSpace(args[0]), ":")
	if !appenv.IsAppNameValid(app) || strings.Contains(app, "__") {
		return "", "", logger.Errorf("'{{|UserApp|}}%s{{[-]}}' is not a valid app name.", console.Literal(args[0]))
	}
	folder = paths.GetUserAppsDir()
	for _, arg := range args[1:] {
		if arg == "" {
			continue
		}
		sub, ok := strings.CutPrefix(arg, "user:")
		if parts := strings.Split(filepath.ToSlash(sub), "/"); !ok || slices.Contains(parts, "..") || slices.Contains(parts, ".") {
			return "", "", logger.Errorf("'%s' must be '{{|UsageOption|}}user:<subfolder>{{[-]}}', a folder for apps in '%s'.", console.Literal(arg), console.FormatFolderPath(paths.GetUserAppsDir()))
		}
		folder = filepath.Join(paths.GetUserAppsDir(), appenv.WithDotDSuffix(sub))
	}
	return app, filepath.Join(folder, strings.ToLower(app)), nil
}

// copyTemplate copies the files of an app template to a folder, with their names changed
// by rename and their text by edit, and returns how many there are. It replaces a folder
// that's there already, but not before it has read all the files.
func copyTemplate(from, to string, rename, edit func(string) string) (int, error) {
	files := map[string]string{}
	if err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(from, path)
		files[rename(name)] = edit(string(data))
		return err
	}); err != nil {
		return 0, err
	}
	if err := os.RemoveAll(to); err != nil {
		return 0, err
	}
	for name, text := range files {
		path := filepath.Join(to, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return 0, err
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return 0, err
		}
	}
	return len(files), nil
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// HandleAppTemplateExtract implements --app-template-extract, which copies the template
// of an app from the templates repo to the user's own, to change it there. The
// .TEMPLATE folder isn't one: a copy of it is kept up to date there anyway.
func HandleAppTemplateExtract(ctx context.Context, group *CommandGroup) error {
	if strings.EqualFold(group.Args[0], ".TEMPLATE") {
		return logger.Errorf("The '{{|Folder|}}.TEMPLATE{{[-]}}' reference can't be extracted.\n"+
			"It is kept up to date in '%s'.\n"+
			"Use '{{|UserCommand|}}%s --app-template-new <appname>{{[-]}}' to start a new template from it.",
			console.FormatFolderPath(filepath.Join(paths.GetUserAppsDir(), ".TEMPLATE")), version.CommandName)
	}
	app, folder, err := templateArgs(group.Args)
	if err != nil {
		return err
	}
	source := filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, strings.ToLower(app))
	if !isFolder(source) {
		return logger.Errorf("App template '%s' not found.", appenv.StyledAppName(ctx, app))
	}
	if isFolder(folder) && !console.ForceFor(ctx) {
		return logger.Errorf("'%s' already exists. "+overwriteHint+" it.", console.FormatFolderPath(folder))
	}
	same := func(s string) string { return s }
	count, err := copyTemplate(source, folder, same, same)
	appenv.InvalidateAppMetaCache()
	if err != nil {
		return fmt.Errorf("Failed to copy the app template: %w", err)
	}
	logger.Notice(ctx, "App template '%s' extracted to '%s' (%s).", appenv.StyledAppName(ctx, app), console.FormatFolderPath(folder), strutil.Count(count, "file"))
	logger.Notice(ctx, "Enable and edit this copy to test your changes -- it takes precedence over the bundled template while it exists.")
	return nil
}

// HandleAppTemplateNew implements --app-template-new, which starts a user template for a
// new app from the .TEMPLATE folder. The app's name takes the place of "<APPNAME>",
// "<appname>" and "<AppName>", which is as it's typed, in the files, and of the same
// without brackets, which not every system allows there, in their names. "<App Name>"
// becomes the display name, given as "name:<App Name>", or else also the name as typed.
// The placeholders for an instance's name stay: those are for the files of each instance.
func HandleAppTemplateNew(ctx context.Context, group *CommandGroup) error {
	args, display := group.Args[:1:1], ""
	for _, arg := range group.Args[1:] {
		name, ok := strings.CutPrefix(arg, "name:")
		switch {
		case !ok && arg != "" && !strings.HasPrefix(arg, "user:"):
			return logger.Errorf("'%s' must be '{{|UsageOption|}}\"name:<display name>\"{{[-]}}' or '{{|UsageOption|}}user:<subfolder>{{[-]}}'.", console.Literal(arg))
		case !ok:
			args = append(args, arg)
			continue
		}
		if display = strings.TrimSpace(name); !appenv.ValidDisplayName(display) {
			return logger.Errorf("'{{|UserApp|}}%s{{[-]}}' can't be the display name of an app.", console.Literal(name))
		}
	}
	app, folder, err := templateArgs(args)
	if err != nil {
		return err
	}
	if display == "" {
		display = app
	}
	source := filepath.Join(paths.GetUserAppsDir(), ".TEMPLATE")
	if !isFolder(source) {
		source = filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, ".TEMPLATE")
	}
	if !isFolder(source) {
		return logger.Errorf("App template reference (.TEMPLATE) not found -- run {{|UserCommand|}}--update-templates{{[-]}} first.")
	}
	if isFolder(folder) {
		return logger.Errorf("'%s' already exists.", console.FormatFolderPath(folder))
	}
	lower, upper := strings.ToLower(app), strings.ToUpper(app)
	count, err := copyTemplate(source, folder,
		strings.NewReplacer("APPNAME", upper, "AppName", app, "appname", lower).Replace,
		strings.NewReplacer("<APPNAME>", upper, "<AppName>", app, "<appname>", lower, "<App Name>", display).Replace)
	appenv.InvalidateAppMetaCache()
	if err != nil {
		return fmt.Errorf("Failed to create the app template: %w", err)
	}
	logger.Notice(ctx, "New app template '%s' created in '%s' (%s).", appenv.StyledAppName(ctx, app), console.FormatFolderPath(folder), strutil.Count(count, "file"))
	logger.Notice(ctx, "Fill in the compose snippet and defaults, then enable '%s' to test it.", appenv.StyledAppName(ctx, app))
	return nil
}

func init() {
	Handle(withGroup(HandleAppTemplateExtract), "--app-template-extract")
	Handle(withGroup(HandleAppTemplateNew), "--app-template-new")
}
