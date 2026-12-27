package commands

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/atomicfile"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/theme"
	"DockSTARTer2/internal/version"
)

// splitValueArgs returns the arguments of a command that sets something for some
// connection types: a value and a list of those, both optional. Without the list it's
// for all of them. A single argument that can be such a list is one, not a value.
func splitValueArgs(args []string) (value string, connTypes []string, err error) {
	connTypes = config.ConnTypes
	switch len(args) {
	case 0:
	case 1:
		if named, err := parseConnTypes(args[0]); err == nil {
			return "", named, nil
		}
		value = args[0]
	default:
		value = args[0]
		connTypes, err = parseConnTypes(args[1])
	}
	return value, connTypes, err
}

// updateAppearance changes the appearance of some connection types in the config file.
func updateAppearance(connTypes []string, change func(*config.Appearance)) (config.AppConfig, error) {
	conf, err := config.UpdateAppConfig(func(conf *config.AppConfig) {
		for _, ct := range connTypes {
			change(conf.Appearance.Ptr(ct))
		}
	})
	if err != nil {
		err = fmt.Errorf("Failed to save the setting: %w", err)
	}
	return conf, err
}

// themeSetting returns the setting for the theme that an argument names: a built-in one,
// "user:<name>", or a file, with or without "file:".
func themeSetting(arg string) (string, error) {
	path, isFile := strings.CutPrefix(arg, "file:")
	switch {
	case strings.HasPrefix(arg, "user:"):
		return "user:" + theme.FileStemFromURI(arg), nil
	case isFile || strings.HasSuffix(arg, theme.Ext) || strings.ContainsAny(arg, `/\`):
		path, err := filepath.Abs(path)
		return "file:" + path, err
	}
	return arg, nil
}

// formatTheme shows a theme setting.
func formatTheme(setting string) string {
	if path, ok := strings.CutPrefix(setting, "file:"); ok {
		return console.FormatFilePath(path)
	}
	return "{{|Theme|}}" + console.Literal(setting) + "{{[-]}}"
}

// HandleTheme implements --theme. It gives some connection types a theme, along with
// the settings that has defaults for, or without one shows what they have.
func HandleTheme(ctx context.Context, group *CommandGroup) error {
	arg, connTypes, err := splitValueArgs(group.Args)
	if err != nil {
		return err
	}
	if arg == "" {
		conf := config.LoadAppConfig()
		for _, ct := range connTypes {
			logger.Notice(ctx, "Current %s theme is: %s", config.ConnTypeLabel(ct), formatTheme(conf.Appearance.ForConnType(ct).Theme))
		}
		logger.Notice(ctx, "Run '{{|UserCommand|}}%s --theme-list{{[-]}}' to see available themes.", version.CommandName)
		return nil
	}

	setting, err := themeSetting(arg)
	if err != nil {
		return err
	}
	tf, err := theme.GetThemeFile(setting)
	if err != nil {
		return logger.Errorf("Can't use the theme '%s': %w", formatTheme(setting), err)
	}
	defaults, err := theme.FileDefaults(tf)
	if err != nil {
		logger.Warn(ctx, "The theme '%s' has something that can't be used: %v", formatTheme(setting), err)
	}
	if _, err := updateAppearance(connTypes, func(a *config.Appearance) {
		a.Theme = setting
		defaults.ApplyTo(a)
	}); err != nil {
		return err
	}
	if len(defaults.Keys) > 0 {
		lines := []string{"Applied settings from the theme file:"}
		defaults.Each(func(name, value string) {
			lines = append(lines, fmt.Sprintf("\t- %s: {{|Var|}}%s{{[-]}}", name, value))
		})
		logger.Notice(ctx, lines)
	}
	logger.Notice(ctx, "Theme for %s set to: %s", config.ConnTypeLabels(connTypes), formatTheme(setting))
	return nil
}

// themesInUse returns the theme of each connection type, for theme.List.
func themesInUse() []string {
	appearance := config.LoadAppConfig().Appearance
	var themes []string
	for _, ct := range config.ConnTypes {
		themes = append(themes, appearance.ForConnType(ct).Theme)
	}
	return themes
}

// HandleThemeList implements --theme-list, which lists the themes by their settings.
func HandleThemeList(ctx context.Context) error {
	themes, err := theme.List(themesInUse()...)
	for _, t := range themes {
		printRaw(ctx, t.ConfigValue)
	}
	return err
}

// HandleThemeTable implements --theme-table, which lists the themes in a table.
func HandleThemeTable(ctx context.Context) error {
	themes, err := theme.List(themesInUse()...)
	var cells []string
	for _, t := range themes {
		cells = append(cells, console.Literal(t.ConfigValue), console.Literal(t.Description), console.Literal(t.Author))
	}
	logger.DisplayTable(ctx, []string{"Theme", "Description", "Author"}, cells)
	return err
}

// themeSwitch is what a command does that turns an appearance setting on or off.
type themeSwitch struct {
	key string // see config.AppearanceSettings
	on  bool
}

var themeSwitches = map[string]themeSwitch{
	"--theme-lines": {"line_characters", true}, "--theme-no-lines": {"line_characters", false},
	"--theme-line": {"line_characters", true}, "--theme-no-line": {"line_characters", false},
	"--theme-borders": {"borders", true}, "--theme-no-borders": {"borders", false},
	"--theme-border": {"borders", true}, "--theme-no-border": {"borders", false},
	"--theme-large-buttons": {"large_buttons", true}, "--theme-no-large-buttons": {"large_buttons", false},
	"--theme-large-titlebars": {"large_title_bars", true}, "--theme-no-large-titlebars": {"large_title_bars", false},
	"--theme-shadows": {"shadow", true}, "--theme-no-shadows": {"shadow", false},
	"--theme-shadow": {"shadow", true}, "--theme-no-shadow": {"shadow", false},
	"--theme-scrollbars": {"scrollbar", true}, "--theme-no-scrollbars": {"scrollbar", false},
	"--theme-scrollbar": {"scrollbar", true}, "--theme-no-scrollbar": {"scrollbar", false},
	"--theme-spinners": {"spinner", true}, "--theme-no-spinners": {"spinner", false},
	"--theme-spinner": {"spinner", true}, "--theme-no-spinner": {"spinner", false},
	"--theme-menu-brackets": {"menu_brackets", true}, "--theme-no-menu-brackets": {"menu_brackets", false},
	"--theme-show-preview": {"show_preview", true}, "--theme-no-show-preview": {"show_preview", false},
}

// HandleThemeSwitch implements the commands in themeSwitches.
func HandleThemeSwitch(ctx context.Context, group *CommandGroup) error {
	connTypes := config.ConnTypes
	if len(group.Args) > 0 && group.Args[0] != "" {
		var err error
		if connTypes, err = parseConnTypes(group.Args[0]); err != nil {
			return err
		}
	}
	setting := themeSwitches[group.Command]
	if _, err := updateAppearance(connTypes, func(a *config.Appearance) { _ = a.Set(setting.key, setting.on) }); err != nil {
		return err
	}
	logger.Notice(ctx, "%s for %s.", strings.TrimSuffix(Registry[group.Command].Title, "."), config.ConnTypeLabels(connTypes))
	return nil
}

// themeValue is what a command shows or sets that takes the value of an appearance
// setting.
type themeValue struct {
	key  string // see config.AppearanceSettings
	name string // what the value is, for messages
}

var themeValues = map[string]themeValue{
	"--config-panel":              {"panel", "panel mode"},
	"--theme-border-color":        {"border_color", "border color"},
	"--theme-checkbox-brackets":   {"checkbox_brackets", "checkbox brackets mode"},
	"--theme-dialog-title":        {"dialog_title_align", "dialog title alignment"},
	"--theme-hyperlinks":          {"hyperlinks", "hyperlinks mode"},
	"--theme-logo":                {"logo", "logo mode"},
	"--theme-markdown-hyperlinks": {"markdown_hyperlinks", "markdown hyperlinks mode"},
	"--theme-pane-layout":         {"pane_layout", "Theme/Tint layout"},
	"--theme-panel-title":         {"panel_title_align", "panel title alignment"},
	"--theme-radio-brackets":      {"radio_brackets", "radio brackets mode"},
	"--theme-refresh-rate":        {"refresh_rate", "refresh rate"},
	"--theme-shadow-level":        {"shadow_level", "shadow level"},
	"--theme-spinner-speed":       {"spinner_speed", "spinner speed"},
	"--theme-status-bar-size":     {"status_bar_size", "status bar size"},
	"--theme-submenu-title":       {"submenu_title_align", "submenu title alignment"},
	"--theme-tab-layout":          {"tab_layout", "tab layout"},
}

// HandleThemeValue implements the commands in themeValues.
func HandleThemeValue(ctx context.Context, group *CommandGroup) error {
	setting := themeValues[group.Command]
	typed, connTypes, err := splitValueArgs(group.Args)
	if err != nil {
		return err
	}
	if typed == "" {
		conf := config.LoadAppConfig()
		for _, ct := range connTypes {
			logger.Display(ctx, "Current %s %s: %s", config.ConnTypeLabel(ct), setting.name, conf.Appearance.ForConnType(ct).Text(setting.key))
		}
		return nil
	}

	value, must := strings.ToLower(typed), ""
	switch setting.key {
	case "shadow_level":
		value, must = shadowLevel(value), "must be 0 to 4, off, light, medium, dark, solid, or a percentage such as 50%"
	case "panel":
		// A command can't ask for the password that the Appearance screen does before
		// it lets a remote session have the system console.
		if value == "system" {
			return errors.New("The system console can only be turned on in the Appearance settings")
		}
		must = "must be log, console, or none"
	}
	if err := new(config.Appearance).Set(setting.key, value); err != nil {
		if must == "" {
			must = err.Error()
		}
		return fmt.Errorf("Invalid %s '%s': it %s", setting.name, typed, must)
	}
	conf, err := updateAppearance(connTypes, func(a *config.Appearance) {
		_ = a.Set(setting.key, value)
		if setting.key == "shadow_level" {
			a.Shadow = a.ShadowLevel > 0
		}
	})
	if err != nil {
		return err
	}
	logger.Notice(ctx, "%s%s for %s set to: {{|Var|}}%s{{[-]}}", strings.ToUpper(setting.name[:1]), setting.name[1:],
		config.ConnTypeLabels(connTypes), conf.Appearance.ForConnType(connTypes[0]).Text(setting.key))
	return nil
}

// shadowLevel returns the number of a shadow level that's given by its name or as a
// percentage. Anything else is returned as it is.
func shadowLevel(value string) string {
	for level, names := range [][]string{{"off", "none", "false", "no"}, {"light"}, {"medium"}, {"dark"}, {"solid", "full"}} {
		if slices.Contains(names, value) {
			return strconv.Itoa(level)
		}
	}
	if number, ok := strings.CutSuffix(value, "%"); ok {
		if percent, err := strconv.ParseUint(number, 10, 8); err == nil {
			return strconv.Itoa(min(int(percent+12)/25, 4))
		}
	}
	return value
}

// extractPath returns the file to extract a theme to. folder is an argument: a path,
// "user:<folder>" for one in the folder of user themes, or "" for the current one.
func extractPath(folder, name string) string {
	if sub, ok := strings.CutPrefix(folder, "user:"); ok {
		folder = filepath.Join(paths.GetThemesDir(), sub)
	}
	return filepath.Join(folder, strings.TrimSuffix(name, theme.Ext)+theme.Ext)
}

// extractTheme writes the content of a theme's file. exists tells that there's a file
// already, which is only replaced with --force.
func extractTheme(ctx context.Context, path string, data []byte) (exists bool, err error) {
	if _, err := os.Lstat(path); err == nil && !console.ForceFor(ctx) {
		return true, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return false, atomicfile.Write(path, data, 0o644)
}

const overwriteHint = "Use {{|UserCommand|}}-f{{[-]}}/{{|UserCommand|}}--force{{[-]}} to overwrite"

// HandleThemeExtract implements --theme-extract, which writes a theme to a file: its
// arguments are the theme, a folder, and the file's name.
func HandleThemeExtract(ctx context.Context, group *CommandGroup) error {
	args := append(slices.Clone(group.Args), "", "")
	setting, folder, name := args[0], args[1], args[2]
	data, err := theme.ResolveThemeData(setting)
	if err != nil {
		return logger.Errorf("Can't extract the theme '%s': %w", formatTheme(setting), err)
	}
	stem := theme.FileStemFromURI(setting)
	if name == "" {
		name = stem
	}
	path := extractPath(folder, name)
	exists, err := extractTheme(ctx, path, data)
	if err != nil {
		return err
	}
	file := console.FormatUserFilePath(paths.GetThemesDir(), path)
	if exists {
		return logger.Errorf("'%s' already exists. "+overwriteHint+" it.", file)
	}
	logger.Notice(ctx, "Theme '%s' extracted to: %s", formatTheme(setting), file)
	if stem == ".TEMPLATE" {
		logger.Notice(ctx, "This is a reference starter theme, not one meant to be used as-is. Rename it and edit the copy.")
	}
	return nil
}

// HandleThemeExtractAll implements --theme-extract-all, which writes the built-in themes
// to files in a folder.
func HandleThemeExtractAll(ctx context.Context, group *CommandGroup) error {
	folder := append(slices.Clone(group.Args), "")[0]
	names, err := assets.ListThemes()
	if err != nil {
		return err
	}
	var existing []string
	extracted := 0
	for _, name := range names {
		data, err := assets.GetTheme(name)
		if err != nil {
			return err
		}
		exists, err := extractTheme(ctx, extractPath(folder, name), data)
		if err != nil {
			return err
		}
		if exists {
			existing = append(existing, name)
			continue
		}
		logger.Notice(ctx, "  Extracted: {{|Theme|}}%s{{[-]}}", name+theme.Ext)
		extracted++
	}
	where := console.FormatUserFolderPath(paths.GetThemesDir(), filepath.Dir(extractPath(folder, "x")))
	logger.Notice(ctx, "%s extracted to: %s", strutil.Count(extracted, "theme"), where)
	if len(existing) > 0 {
		return logger.Errorf("These already exist: %s. "+overwriteHint+" them.", strings.Join(existing, ", "))
	}
	return nil
}

func init() {
	Handle(withGroup(HandleTheme), "-T", "--theme")
	Handle(withCtx(HandleThemeList), "--theme-list")
	Handle(withCtx(HandleThemeTable), "--theme-table")
	Handle(withGroup(HandleThemeSwitch), slices.Collect(maps.Keys(themeSwitches))...)
	Handle(withGroup(HandleThemeValue), slices.Collect(maps.Keys(themeValues))...)
	Handle(withGroup(HandleThemeExtract), "--theme-extract")
	Handle(withGroup(HandleThemeExtractAll), "--theme-extract-all")
}
