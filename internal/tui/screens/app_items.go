package screens

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
)

// notListed returns a command that shows err, the reason why the apps can't be
// listed, or nil without one.
func notListed(err error) tea.Cmd {
	if err == nil {
		return nil
	}
	return showError("Not Loaded", "The applications could not be listed:\n"+console.Literal(err.Error()))
}

// listDescription returns desc as a list shows it beside app: plain, in the color
// for the kind of app it is.
func listDescription(ctx context.Context, app, desc string, userDefined bool) string {
	base := appenv.AppNameToBaseAppName(app)
	tag := "ItemList"
	switch {
	case userDefined:
		tag = "ItemListUserDefined"
	case appenv.IsAppDeprecated(ctx, base):
		tag = "ItemListDeprecated"
	case appenv.IsUserTemplate(base):
		tag = "ItemListUserTemplate"
	}
	return "{{|" + tag + "|}}" + displayengine.GetPlainText(desc)
}

// commandNameHelp tells the name of app in commands, if that isn't the one shown.
func commandNameHelp(ctx context.Context, app string) string {
	name := appenv.GetNiceName(ctx, app)
	if name == appenv.GetDisplayName(ctx, app) {
		return ""
	}
	return "Its name in commands is " + name + "."
}

// appHelp returns what help tells about app, a paragraph each: what its template
// has for it, its name in commands, its website, and whether it's deprecated.
func appHelp(ctx context.Context, app string) []string {
	var parts []string
	meta, err := appenv.LoadAppMeta(ctx, app)
	if err == nil && meta != nil && meta.App.HelpText != "" {
		parts = append(parts, meta.App.HelpText)
	} else if desc := appenv.GetDescriptionFromTemplate(ctx, app); desc != "" {
		parts = append(parts, desc)
	}
	if name := commandNameHelp(ctx, app); name != "" {
		parts = append(parts, name)
	}
	if err == nil && meta != nil && meta.App.Website != "" {
		parts = append(parts, "Website: {{|URL|}}"+meta.App.Website+"{{[-]}}")
	}
	if appenv.IsAppDeprecated(ctx, app) {
		parts = append(parts, "{{|TitleError|}}⚠ This app is deprecated.{{[-]}}")
	}
	return parts
}

// appItemHelp is appHelp for the app of a list's item. A row without one has none.
func appItemHelp(item displayengine.MenuItem) (title, text string) {
	if item.BaseApp == "" {
		return "", ""
	}
	if item.IsUserDefined {
		return displayengine.GetPlainText(item.Tag), "{{|UserApp|}}" + item.Tag + "{{[-]}} is a user defined application"
	}
	return displayengine.GetPlainText(item.Tag), strings.Join(appHelp(context.Background(), item.BaseApp), "\n\n")
}

// appItemDoc returns the documentation page of the app of a list's item, for help.
func appItemDoc(item displayengine.MenuItem) (markdown, appName string) {
	if item.BaseApp == "" || item.IsUserDefined {
		return "", ""
	}
	doc, err := appenv.GetAppMarkdown(context.Background(), item.BaseApp)
	if err != nil {
		return "", ""
	}
	return doc, item.Tag
}
