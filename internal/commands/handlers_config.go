package commands

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/version"
)

// HandleConfigFolder implements --config-folder and --config-compose-folder: without an
// argument it shows the folder, otherwise it sets it.
func HandleConfigFolder(ctx context.Context, group *CommandGroup) error {
	name, folder := "Config folder", func(p *config.PathConfig) *string { return &p.ConfigFolder }
	if group.Command == "--config-compose-folder" {
		name, folder = "Compose folder", func(p *config.PathConfig) *string { return &p.ComposeFolder }
	}
	if len(group.Args) == 0 || group.Args[0] == "" {
		conf := config.LoadAppConfig()
		if conf.PathsErr != nil {
			return conf.PathsErr
		}
		logger.Display(ctx, "%s: %s", name, console.FormatFolderPath(*folder(&conf.Paths)))
		return nil
	}
	path, err := filepath.Abs(config.ExpandVariables(group.Args[0]))
	if err != nil {
		return err
	}
	if _, err := config.UpdateAppConfig(func(conf *config.AppConfig) { *folder(&conf.Paths) = path }); err != nil {
		return fmt.Errorf("Failed to save the setting: %w", err)
	}
	logger.Notice(ctx, "%s set to: %s", name, console.FormatFolderPath(path))
	return nil
}

// webNames is a list of names in the web server's settings that a command shows or
// sets.
type webNames struct {
	title string
	list  func(*config.WebConfig) *[]string
	valid func(name string) error
	show  func(names []string) string
}

var webAncestors = webNames{
	title: "Web frame ancestors",
	list:  func(web *config.WebConfig) *[]string { return &web.FrameAncestors },
	valid: config.ValidFrameAncestor,
	show: func(names []string) string {
		if len(names) == 0 {
			return "none (only the web server's own site may embed it)"
		}
		return strings.Join(names, " ")
	},
}

var webHosts = webNames{
	title: "Web allowed hosts",
	list:  func(web *config.WebConfig) *[]string { return &web.AllowedHosts },
	valid: config.ValidAllowedHost,
	show: func(names []string) string {
		for _, name := range names {
			if name == "*" {
				return "* (any host name)"
			}
		}
		if len(names) == 0 {
			return "none (IP addresses, localhost and this machine's hostname only)"
		}
		return strings.Join(names, " ")
	},
}

// handle shows the names, or replaces them with a command's arguments: "none" clears
// them.
func (w webNames) handle(ctx context.Context, group *CommandGroup) error {
	if len(group.Args) == 0 {
		conf := config.LoadAppConfig()
		logger.Notice(ctx, "%s: {{|Var|}}%s{{[-]}}", w.title, console.Literal(w.show(*w.list(&conf.Server.Web))))
		return nil
	}
	names := group.Args
	if len(names) == 1 && strings.EqualFold(names[0], "none") {
		names = []string{}
	}
	for _, name := range names {
		if err := w.valid(name); err != nil {
			return err
		}
	}
	if _, err := config.UpdateAppConfig(func(conf *config.AppConfig) { *w.list(&conf.Server.Web) = names }); err != nil {
		return fmt.Errorf("Failed to save the setting: %w", err)
	}
	logger.Notice(ctx, "%s set to: {{|Var|}}%s{{[-]}}", w.title, console.Literal(w.show(names)))
	logger.Notice(ctx, "Run '{{|UserCommand|}}%s --server restart{{[-]}}' to apply it to a running web server.", version.CommandName)
	return nil
}

func init() {
	Handle(withGroup(HandleConfigFolder), "--config-folder", "--config-compose-folder")
	Handle(withGroup(webAncestors.handle), "--config-web-ancestors", "--config-web-frame-ancestors")
	Handle(withGroup(webHosts.handle), "--config-web-hosts", "--config-web-allowed-hosts")
}
