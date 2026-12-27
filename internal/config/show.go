package config

import (
	"context"
	"fmt"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/version"
)

// ShowAppConfig prints conf's settings: the general ones, then a table comparing
// each connection type's appearance.
func ShowAppConfig(ctx context.Context, conf *AppConfig) {
	for _, table := range settingTables(conf, "", nil) {
		logger.Display(ctx, table.title)
		logger.DisplayTable(ctx, table.headers, table.cells)
		logger.Display(ctx, "")
	}
}

// logSettings logs what ShowAppConfig prints. title is the first table's, "" for the
// usual one. present, when not nil, limits it to the settings a DockSTARTer config
// file has (see settingKeys).
func logSettings(ctx context.Context, title string, conf *AppConfig, present map[string]bool) {
	logger.Notice(ctx, " ")
	for _, table := range settingTables(conf, title, present) {
		logger.Notice(ctx, table.title)
		logger.Table(ctx, logger.LevelNotice, table.headers, table.cells)
		logger.Notice(ctx, " ")
	}
}

type settingTable struct {
	title          string
	headers, cells []string
}

// settingTables returns conf's settings as tables. See logSettings for title and
// present.
func settingTables(conf *AppConfig, title string, present map[string]bool) []settingTable {
	value := func(text string) string { return "{{|Var|}}" + console.Literal(text) + "{{[-]}}" }
	port := func(n int) string {
		if n > 0 {
			return value(fmt.Sprint(n))
		}
		return value("not set")
	}

	if title == "" {
		title = "Configuration options stored in '" + console.FormatFilePath(paths.GetConfigFilePath()) + "':"
	}
	general := settingTable{title: title, headers: []string{"Option", "Value", "Expanded Value"}}
	for _, row := range []struct{ key, name, value, expanded string }{
		// No link on the first one: it can start with a variable.
		{"paths.config_folder", "Config Folder", console.Literal(conf.RawPaths.ConfigFolder), console.FormatFolderPath(conf.ConfigDir)},
		{"paths.compose_folder", "Compose Folder", console.Literal(conf.RawPaths.ComposeFolder), console.FormatFolderPath(conf.ComposeDir)},
		{"server.ssh.port", "SSH Port", port(conf.Server.SSH.Port), ""},
		{"server.web.port", "Web Port", port(conf.Server.Web.Port), ""},
		{"server.auth.mode", "Auth Mode", value(conf.Server.Auth.Mode), ""},
	} {
		if present == nil || present[row.key] {
			general.cells = append(general.cells, row.name, row.value, row.expanded)
		}
	}

	names := []string{"Option"}
	for _, ct := range ConnTypes {
		names = append(names, ConnTypeLabel(ct))
	}
	appearance := settingTable{
		title:   "Appearance options for each connection type (see '{{|UserCommand|}}" + version.CommandName + " --tint{{[-]}}' for tint details):",
		headers: names,
	}
	addRow := func(name string, text func(ct string, a Appearance) string) {
		appearance.cells = append(appearance.cells, name)
		for _, ct := range ConnTypes {
			appearance.cells = append(appearance.cells, value(text(ct, conf.Appearance.ForConnType(ct))))
		}
	}
	for _, setting := range AppearanceSettings {
		key := setting.Key
		if present == nil || present["ui."+key] || key == "panel" && (present["ui.panel_local"] || present["ui.panel_remote"]) {
			addRow(setting.Name, func(_ string, a Appearance) string { return a.Text(key) })
		}
	}
	if present == nil {
		for _, element := range []struct{ key, name string }{{"menu", "Menu"}, {"programbox", "ProgramBox"}, {"cli", "CLI"}} {
			summary := func(text func(AnsiElementColors) string) func(string, Appearance) string {
				return func(ct string, a Appearance) string {
					if element.key == "cli" && ct != "local" {
						return "n/a"
					}
					return text(a.AnsiColors.Element(element.key))
				}
			}
			addRow(element.name+" Tint", summary(tintSummary))
			addRow(element.name+" Color Overrides", summary(overrideSummary))
		}
	}

	var tables []settingTable
	for _, table := range []settingTable{general, appearance} {
		if len(table.cells) > 0 {
			tables = append(tables, table)
		}
	}
	return tables
}

// tintSummary is an element's tint: its reference, or "none", marked "(off)" when
// disabled.
func tintSummary(e AnsiElementColors) string {
	text := e.Tint
	if text == "" {
		text = "none"
	}
	if !e.TintEnabled {
		text += " (off)"
	}
	return text
}

// overrideSummary is how many of an element's colors are set, marked "(off)" when
// disabled.
func overrideSummary(e AnsiElementColors) string {
	n := 0
	for _, slot := range e.Colors() {
		if slot != "" {
			n++
		}
	}
	text := "none"
	if n > 0 {
		text = fmt.Sprintf("%d set", n)
	}
	if !e.OverrideEnabled {
		text += " (off)"
	}
	return text
}
