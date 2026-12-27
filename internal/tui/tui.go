package tui

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/compose"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/docker"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/update"
	"DockSTARTer2/internal/version"
	"DockSTARTer2/internal/webmsg"
)

func init() {
	// The display engine knows neither the app's navigation nor its actions: a
	// menu without a way out asks whether to exit, and the status bar's items
	// open the app's dialogs.
	displayengine.SetConfirmExitFallback(ConfirmExitAction)
	displayengine.SetHeaderUpdateHook(headerUpdate)
}

// refreshRate returns how often connType's sessions are redrawn, in ms.
func refreshRate(connType string) int {
	if rate := displayengine.CurrentConfig().Appearance.ForConnType(connType).RefreshRate; rate > 0 {
		return rate
	}
	return config.DefaultConfig().Appearance.ForConnType(connType).RefreshRate
}

// refreshRateLimits returns the lowest and highest refresh rate that can be set.
func refreshRateLimits() (lowest, highest int) {
	setting, _ := config.FindAppearanceSetting("refresh_rate")
	return setting.Min, setting.Max
}

// resolveRefreshRate is refreshRate for a session, whose browser may have one of its
// own.
func resolveRefreshRate(connType, webToken string) int {
	if connType == "web" {
		if rate := webmsg.GetDisplaySettings(webToken).RefreshRate; rate > 0 {
			lowest, highest := refreshRateLimits()
			return min(max(rate, lowest), highest)
		}
	}
	return refreshRate(connType)
}

// globalTickCmd returns a tea.Cmd that fires a globalTickMsg after the session's
// refresh interval (see resolveRefreshRate). This single ticker drives all
// spinner advances and the periodic repaint, ensuring spinners are updated before
// each frame.
func globalTickCmd(connType, webToken string) tea.Cmd {
	interval := time.Duration(max(resolveRefreshRate(connType, webToken), 1)) * time.Millisecond
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return globalTickMsg{time: t}
	})
}

// localShellIsRemote reports whether this process's own terminal was reached
// through a real SSH login (not DS2's own SSH server) -- a local session
// there has no display on this machine. Telnet and other remote-shell
// protocols have no equivalent de facto standard env var, so they can't be
// detected this way.
func localShellIsRemote() bool {
	return os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" || os.Getenv("SSH_CLIENT") != ""
}

// EditorFactory creates a tabbed vars editor screen.
// appName is empty for the global vars editor, or an app name for the app-specific editor.
// onClose is the Cmd to fire when the user navigates back/exits the editor.
// showBack controls whether the Back button is shown (false when launched as root session).
type EditorFactory func(appName string, onClose tea.Cmd, showBack bool, connType string) ScreenModel

// editorFactory is registered by the screens package to avoid a circular import.
var editorFactory EditorFactory

// optionsFromIcon creates the Options menu the status bar icon opens, and
// optionsIconItems its items for the icon's right-click menu.
var (
	optionsFromIcon  func(connType string) ScreenModel
	optionsIconItems func(connType string) []displayengine.MenuItem
)

// RegisterOptionsFromIcon stores the factories for the Options menu the
// status bar icon opens and for its items. Called from screens/init.go
// during package initialization.
func RegisterOptionsFromIcon(menu func(connType string) ScreenModel, items func(connType string) []displayengine.MenuItem) {
	optionsFromIcon, optionsIconItems = menu, items
}

// RegisterEditorFactory stores the factory function for use by StartEditor.
// Called from screens/init.go during package initialization.
func RegisterEditorFactory(f EditorFactory) {
	editorFactory = f
}

// VarEditorFactory creates a standalone Set Value screen for a single variable.
// Called by screens/init.go to avoid a circular import.
type VarEditorFactory func(
	varName, appName, appDesc, filePath, origVal string,
	opts []appenv.VarOption,
	helpText, docMarkdown, docAppName string,
	onSave func(string) tea.Cmd,
	onCancel tea.Cmd,
) ScreenModel

var varEditorFactory VarEditorFactory

// RegisterVarEditorFactory stores the factory for use by StartVarEditor.
// Called from screens/init.go during package initialization.
func RegisterVarEditorFactory(f VarEditorFactory) {
	varEditorFactory = f
}

// newVarValueScreen returns the Set Value screen for varName in file, appName being
// the app of an APP:VAR name ("" otherwise). Saving writes the value; saving or
// canceling then runs done.
func newVarValueScreen(ctx context.Context, appName, varName, file string, done tea.Cmd) ScreenModel {
	// file is pre-resolved by the caller (commands.EnvEditArgs).
	// Derive app name for metadata/display from APP:VAR syntax or APPNAME__ prefix.
	metaAppName := appName
	if metaAppName == "" {
		metaAppName = appenv.VarNameToAppName(varName)
	}

	// Get current value (preserve literal quotes/spacing)
	origVal, _ := appenv.GetLiteral(varName, file)

	// Load app metadata for description and preset options
	var meta *appenv.AppMeta
	if metaAppName != "" {
		if m, err := appenv.LoadAppMeta(ctx, metaAppName); err == nil {
			meta = m
		}
	}

	appDesc := ""
	if metaAppName != "" {
		if desc := appenv.GetDescription(ctx, metaAppName, file); desc != appenv.MissingDescription {
			appDesc = desc
		}
	}

	opts := varValueOptions(ctx, appName, metaAppName, varName, origVal, meta)

	helpText := ""
	if desc := appenv.GetVarHelpText(varName); desc != "" {
		helpText = desc
	} else if meta != nil {
		if vm, ok := meta.GetVarMeta(varName, strings.ToUpper(metaAppName)); ok && vm.HelpText != "" {
			helpText = vm.HelpText
		}
	}

	onSave := func(val string) tea.Cmd {
		if err := appenv.SetLiteral(ctx, varName, val, file); err != nil {
			logger.Error(ctx, "Failed to set %s: %v", varName, err)
			return func() tea.Msg {
				return ShowMessageDialogMsg{Title: "Not Saved", Message: "Failed to set " + varName + ":\n" + console.Literal(err.Error()), Type: MessageError}
			}
		}
		return done
	}

	// Use the display-friendly app name (e.g. "Plex" not "PLEX") to match the tabbed editor
	displayAppName := appenv.GetNiceName(ctx, metaAppName)

	// Fetch documentation if manageable
	docMarkdown, docAppName := "", ""
	if metaAppName != "" {
		if !appenv.IsAppUserDefined(ctx, metaAppName, file) {
			doc, err := appenv.GetAppMarkdown(ctx, metaAppName)
			if err == nil {
				docMarkdown = doc
				docAppName = displayAppName
			}
		}
	}

	return varEditorFactory(varName, displayAppName, appDesc, file, origVal, opts, helpText, docMarkdown, docAppName, onSave, done)
}

// varValueOptions returns Set Value's presets: the original value, then the
// variable's default (or system-detected value) and its curated choices.
// appName is the app of an APP:VAR name, whose default comes from the app's
// template.
func varValueOptions(ctx context.Context, appName, metaAppName, varName, origVal string, meta *appenv.AppMeta) []appenv.VarOption {
	key := varName
	if appName != "" {
		key = appName + ":" + varName
	}
	def := appenv.VarDefaultValue(ctx, key, config.LoadAppConfig())
	opts := appenv.GetVarOptions(varName, strings.ToUpper(metaAppName), def, meta)
	return append([]appenv.VarOption{{
		Display: "Original Value",
		Value:   origVal,
		Help:    "Restore the value that was set before editing.",
	}}, opts...)
}

// screenEntry holds a screen's creator function and its canonical parent stack.
// parents is ordered outermost-first (e.g. ["main", "options"] for the appearance screen).
// item is the tag of the row in its parent menu that opens it.
type screenEntry struct {
	create  func(isRoot bool, connType string) ScreenModel
	item    string
	parents []string
}

// screenRegistry maps canonical page names to their screen entries.
// Populated by RegisterScreen calls from the screens package.
var screenRegistry = map[string]*screenEntry{}

// screenAliases maps alternate -M sub-command names to their canonical page name.
var screenAliases = map[string]string{
	"display":           "appearance",
	"options-display":   "appearance",
	"theme":             "appearance",
	"options-theme":     "appearance",
	"theme-select":      "appearance",
	"display-options":   "appearance",
	"display_options":   "appearance",
	"select":            "app-select",
	"config-app-select": "app-select",
}

// RegisterScreen registers a screen with its canonical page name, a creator function
// that accepts isRoot and connType, the tag of the row in its parent menu that
// opens it, and an optional ordered list of parent page names.
// parents should be outermost-first; they are pushed onto the navigation stack
// when the screen is started via "-M start-<name>" so that Back navigates naturally.
func RegisterScreen(name string, create func(isRoot bool, connType string) ScreenModel, item string, parents []string) {
	screenRegistry[name] = &screenEntry{create: create, item: item, parents: parents}
}

// pageForItem returns the page a parent menu's row tagged tag opens.
func pageForItem(tag string) string {
	for name, e := range screenRegistry {
		if e.item == tag {
			return name
		}
	}
	return ""
}

// RegisteredPages returns the canonical names of the registered screens.
func RegisteredPages() []string {
	return slices.Sorted(maps.Keys(screenRegistry))
}

// ParentStack builds the screens under page, as starting on page builds them.
func ParentStack(page, connType string) []ScreenModel {
	entry, ok := screenRegistry[page]
	if !ok {
		return nil
	}
	return parentStack(entry, connType)
}

// parentStack builds entry's parent screens, outermost first, each on the row
// that opens the next screen down to entry's own.
func parentStack(entry *screenEntry, connType string) []ScreenModel {
	var stack []ScreenModel
	for i, name := range entry.parents {
		parent, ok := screenRegistry[name]
		if !ok {
			continue
		}
		screen := parent.create(false, connType)
		next := entry
		if i+1 < len(entry.parents) {
			if e, ok := screenRegistry[entry.parents[i+1]]; ok {
				next = e
			}
		}
		if s, ok := screen.(interface{ SelectTag(string) bool }); ok && next.item != "" {
			s.SelectTag(next.item)
		}
		stack = append(stack, screen)
	}
	return stack
}

// resolveMenuTarget normalizes a -M sub-command value into a canonical page name
// and determines whether this should be a root session (no Back button on entry screen).
//   - ""                                 → page "main", isRoot false (normal start)
//   - "config"                           → page "config", isRoot true
//   - "start-config"                     → page "config", isRoot false (pre-populated stack)
func resolveMenuTarget(startMenu string) (pageName string, isRoot bool) {
	if startMenu == "" {
		return "main", false
	}
	isRoot = true
	pageName = startMenu
	if strings.HasPrefix(startMenu, "start-") {
		isRoot = false
		pageName = strings.TrimPrefix(startMenu, "start-")
	}
	if canonical, ok := screenAliases[pageName]; ok {
		pageName = canonical
	}
	return pageName, isRoot
}

// CmdLine builds a styled command string for program box subtitles. Its
// flags are a console.FlagsMark, which the program box fills in with the
// flags of the session it runs in, so the line shows flags toggled in that
// session's flags dialog, not just how the process was started.
func CmdLine(args ...string) string {
	parts := []string{version.CommandName + console.FlagsMark}
	if console.GlobalGUI {
		parts = append(parts, "--gui")
	}
	parts = append(parts, args...)
	return "{{[-]}} {{|CommandLine|}}" + strings.Join(parts, " ") + "{{[-]}}"
}

// newTaskBox makes a program box that runs task and shows its output.
func newTaskBox(title, subtitle, command string, task func(context.Context) error) *ProgramBoxModel {
	box := NewProgramBoxModel(title, subtitle, command).WithDialogType(displayengine.DialogTypeSuccess)
	box.SetTask(task)
	return box
}

// showTaskBox returns a command that opens newTaskBox's box.
func showTaskBox(title, subtitle, command string, task func(context.Context) error) tea.Cmd {
	return func() tea.Msg {
		return displayengine.ShowDialogMsg{Dialog: newTaskBox(title, subtitle, command, task)}
	}
}

// TriggerAppUpdate returns a command that updates the application, which then
// restarts on the page shown now.
func TriggerAppUpdate() tea.Cmd {
	return showTaskBox("Updating App", "Updating "+version.ApplicationName+".", CmdLine("--update-app"), updateApp)
}

// TriggerTemplateUpdate returns a command that updates the templates.
func TriggerTemplateUpdate() tea.Cmd {
	return showTaskBox("Updating Templates", "Updating app templates.", CmdLine("--update-templates"), updateTemplates)
}

// TriggerUpdate returns a command that updates the templates and the application.
func TriggerUpdate() tea.Cmd {
	return showTaskBox("Updating "+version.ApplicationName, "Updating "+version.ApplicationName+" and Templates to the latest versions.", CmdLine("--update"),
		func(ctx context.Context) error {
			return errors.Join(updateTemplates(ctx), updateApp(ctx))
		})
}

// updateApp is the task that updates the application.
func updateApp(ctx context.Context) error {
	var nav []string
	if m := sessionFrom(ctx); m != nil {
		nav = m.navArgs()
	}
	err := update.SelfUpdate(ctx, console.ForceFor(ctx), console.AssumeYesFor(ctx), "", reExecArgs(nav...))
	sendAll(UpdateHeaderMsg{})
	if err != nil {
		return logger.Report(ctx, fmt.Errorf("Failed to update %s: %w", version.ApplicationName, err))
	}
	return nil
}

// updateTemplates is the task that updates the templates.
func updateTemplates(ctx context.Context) error {
	err := update.UpdateTemplates(ctx, console.ForceFor(ctx), console.AssumeYesFor(ctx), "")
	sendAll(UpdateHeaderMsg{})
	if err != nil {
		return logger.Report(ctx, fmt.Errorf("Failed to update the templates: %w", err))
	}
	return nil
}

// editLockBusyMsg builds the "Resource Busy" dialog message from the current lock info.
// attempted is the action that was blocked (command or screen title); empty string omits it.
func editLockBusyMsg(info sessionlocks.SessionInfo, attempted string) string {
	detailLines, hint := sessionlocks.EditLockDetail(info)
	var msg string
	for i, line := range detailLines {
		if i > 0 {
			msg += "\n"
		}
		msg += line
	}
	closing := "Configuration is currently being edited."
	if attempted != "" {
		closing = fmt.Sprintf("Cannot open '{{|UserCommand|}}%s{{[-]}}' while the configuration is being edited.", console.Literal(attempted))
	}
	if msg != "" {
		msg += "\n\n"
	}
	msg += closing
	if hint != "" {
		msg += "\n" + hint
	}
	return msg
}

// openLockedBox opens box, whose task runs with the edit lock held. title and
// action tell other sessions what for. If one of those has the lock, it tells
// which one does instead.
func (m *AppModel) openLockedBox(title, action string, box *ProgramBoxModel) tea.Cmd {
	source := sessionlocks.SourceMenu + ":" + action
	if !sessionlocks.Sessions.AcquireEditLock(m.clientIP, title, source, m.connType, m.sessionKey) {
		busy := editLockBusyMsg(sessionlocks.Sessions.ReadEditInfo(), "")
		return m.openDialog(newMessageDialog("Resource Busy", busy, MessageError), nil)
	}
	box.whenOver(func() { sessionlocks.Sessions.ReleaseEditHold(m.sessionKey, source) })
	return m.openDialog(box, nil)
}

// The Config menu's buttons, made once for every session, only ask for these;
// AppModel.Update has the session whose edit lock they take.
type (
	triggerComposeUpdateMsg struct{}
	triggerComposeStopMsg   struct{}
	triggerDockerPruneMsg   struct{}
)

// TriggerComposeUpdate returns a tea.Cmd that requests starting all enabled apps via docker compose update.
func TriggerComposeUpdate() tea.Cmd {
	return func() tea.Msg { return triggerComposeUpdateMsg{} }
}

// TriggerComposeStop returns a tea.Cmd that requests prompting Stop/Down/Cancel then running the chosen compose op.
func TriggerComposeStop() tea.Cmd {
	return func() tea.Msg { return triggerComposeStopMsg{} }
}

// TriggerDockerPrune returns a tea.Cmd that requests running docker system prune.
func TriggerDockerPrune() tea.Cmd {
	return func() tea.Msg { return triggerDockerPruneMsg{} }
}

// newComposeUpdateBox starts all enabled apps.
func newComposeUpdateBox() *ProgramBoxModel {
	return newTaskBox("Docker Compose", compose.YesNotice("update", ""), CmdLine("--compose", "update"), func(ctx context.Context) error {
		return compose.ExecuteCompose(ctx, console.AssumeYesFor(ctx), console.ForceFor(ctx), compose.DepsDefault, "update")
	})
}

// newComposeStopBox asks whether to stop all apps or bring them down, and does.
// Its command line shows once that's known.
func newComposeStopBox() *ProgramBoxModel {
	const question = "Would you like to {{|Highlight|}}Stop{{[-]}} all containers, or bring all containers {{|Highlight|}}Down{{[-]}}?\n\n{{|Highlight|}}Stop{{[-]}} will stop them, {{|Highlight|}}Down{{[-]}} will stop and remove them."
	box := NewProgramBoxModel("Docker Compose", "Stopping or removing running containers.", "").WithDialogType(displayengine.DialogTypeSuccess)
	box.SetTask(func(ctx context.Context) error {
		var action string
		switch box.Choice("Docker Compose", question, "Stop", "Down", "Cancel") {
		case 0:
			action = "stop"
		case 1:
			action = "down"
		default:
			return nil
		}
		box.Send(SetProgramBoxHeaderMsg{Subtitle: compose.YesNotice(action, ""), Command: CmdLine("--compose", action)})
		return compose.ExecuteCompose(ctx, true, console.ForceFor(ctx), compose.DepsDefault, action)
	})
	return box
}

// newDockerPruneBox removes what docker has unused.
func newDockerPruneBox() *ProgramBoxModel {
	return newTaskBox("Docker Prune", "Removing unused docker resources.", CmdLine("--prune"), func(ctx context.Context) error {
		return docker.Prune(ctx, console.AssumeYesFor(ctx))
	})
}

// CloseDialog returns a command to close the current modal dialog
func CloseDialog() tea.Cmd {
	return func() tea.Msg {
		return displayengine.CloseDialogMsg{}
	}
}

// CloseDialogThen closes the current modal dialog, then runs cmd, so a
// message meant for what's underneath arrives after the dialog is gone.
// Batched with the close, it can arrive first and go to the dialog, which
// drops it.
func CloseDialogThen(cmd tea.Cmd) tea.Cmd {
	return tea.Sequence(CloseDialog(), cmd)
}
