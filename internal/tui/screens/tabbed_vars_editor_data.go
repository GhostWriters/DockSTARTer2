package screens

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/tui"
)

// envLoadedMsg carries what the files have, a tab for each of the editor's.
type envLoadedMsg struct {
	tabs []envTabData
	err  error
}

// envTabData is what a tab shows, read from its file and its app's template.
type envTabData struct {
	content        string
	defaultLines   []string
	composeEnvPath string
	readOnlyVars   []string
	initialVars    map[string]string
	displayName    string
	description    string
	envFilePath    string
	defaultFunc    func(string) string
	addPrefix      string
	validationType string
	validationApp  string
	appMeta        *appenv.AppMeta
}

// load returns a command that reads the files, whose answer is an envLoadedMsg.
func (m *TabbedVarsEditorModel) load() tea.Cmd {
	m.loading = true
	m.titleSpinner.Start()
	specs := make([]EnvTabSpec, len(m.tabs))
	for i := range m.tabs {
		specs[i] = m.tabs[i].spec
	}
	return func() tea.Msg {
		tabs, err := readTabs(context.Background(), specs)
		return tui.ScreenMsg{Screen: m, Msg: envLoadedMsg{tabs: tabs, err: err}}
	}
}

// readTabs reads what the tabs of specs show.
func readTabs(ctx context.Context, specs []EnvTabSpec) ([]envTabData, error) {
	cfg := config.LoadAppConfig()
	envPath := filepath.Join(cfg.ComposeDir, constants.EnvFileName)
	envLines, err := appenv.ReadVarLines(envPath)
	failed := []error{err}

	tabs := make([]envTabData, len(specs))
	for i, spec := range specs {
		tab, err := readTab(ctx, spec, cfg, envPath, envLines)
		tabs[i] = tab
		failed = append(failed, err)
	}
	return tabs, errors.Join(failed...)
}

// readTab reads what the tab of spec shows. envLines are the lines of the global .env
// file, envPath.
func readTab(ctx context.Context, spec EnvTabSpec, cfg config.AppConfig, envPath string, envLines []string) (envTabData, error) {
	tab := envTabData{composeEnvPath: envPath, envFilePath: envPath}
	fileApp := spec.fileApp()
	template := varFileSuffix(spec)
	var templateFile string
	var templateErr error
	if spec.App == "" {
		templateFile = paths.GetTemplatesEnvFile()
	} else if !appenv.IsAppUserDefined(ctx, spec.App, envPath) {
		templateFile, templateErr = appenv.AppInstanceFile(ctx, fileApp, template)
	}

	// The time shown in the heading is that of an app's own file. The global one is
	// everyone's, so its time says nothing about one app's variables.
	var lastWritten time.Time
	linesOf := spec.App
	if !spec.IsGlobal {
		linesOf = fileApp + ":"
		tab.envFilePath = appenv.GetAppEnvFile(fileApp, cfg)
		if info, err := os.Stat(tab.envFilePath); err == nil {
			lastWritten = info.ModTime()
		}
	}
	lines, linesErr := appenv.ListAppVarLines(ctx, linesOf, cfg)
	tab.defaultLines = appenv.ReadDefaultLines(templateFile)
	tab.content = strings.Join(appenv.FormatLinesCore(ctx, lines, tab.defaultLines, envLines, spec.App, envPath, tab.envFilePath, lastWritten, template), "\n")
	tab.initialVars = appenv.ListLiterals(tab.content)

	// APP:VAR finds the default in the template of the app's own file.
	defaultPrefix := ""
	if !spec.IsGlobal {
		defaultPrefix = strings.ToUpper(fileApp) + ":"
	}
	tab.defaultFunc = func(name string) string {
		return appenv.VarDefaultValue(context.Background(), defaultPrefix+name, cfg)
	}

	switch {
	case spec.App == "":
		tab.readOnlyVars = []string{"HOME", "DOCKER_CONFIG_FOLDER", "DOCKER_COMPOSE_FOLDER"}
		tab.validationType = "_GLOBAL_"
	case spec.IsGlobal:
		// Only these names start with the app's.
		tab.addPrefix = spec.App + "__"
		tab.validationType, tab.validationApp = spec.App, spec.App
	default:
		tab.validationType, tab.validationApp = fileApp+":", fileApp
	}

	if spec.App != "" {
		tab.displayName = appenv.GetDisplayName(ctx, spec.App)
		if desc := appenv.GetDescription(ctx, spec.App, envPath); desc != appenv.MissingDescription {
			tab.description = desc
		}
		if !spec.IsGlobal {
			var err error
			if tab.appMeta, err = appenv.LoadAppMeta(ctx, spec.App); err != nil {
				logger.Error(ctx, "Failed to load metadata for {{|App|}}%s{{[-]}}: %v", appenv.GetNiceName(ctx, spec.App), err)
			}
		}
	}
	return tab, errors.Join(templateErr, linesErr)
}

// varFileSuffix returns the name of the template of spec's file, "" when that isn't an
// app's.
func varFileSuffix(spec EnvTabSpec) string {
	switch {
	case spec.App == "":
		return ""
	case spec.IsGlobal:
		return constants.EnvFileName
	default:
		return appenv.AppNameToVarFilePattern(spec.fileApp())
	}
}

// showLoaded puts what the files have into the tabs.
func (m *TabbedVarsEditorModel) showLoaded(msg envLoadedMsg) tea.Cmd {
	m.loading = false
	m.titleSpinner.Stop()
	// Without knowing what the files have, saving could change what's in them.
	m.loadFailed = msg.err != nil
	var cmds []tea.Cmd
	if m.loadFailed {
		cmds = append(cmds, showError("Can't Read the Variables", console.Literal(msg.err.Error())+"\n\nNothing can be saved here until that's fixed."))
	}
	for i := range min(len(msg.tabs), len(m.tabs)) {
		data, tab := msg.tabs[i], &m.tabs[i]
		tab.editor.DefaultValueFunc = data.defaultFunc
		tab.editor.AddPrefix = data.addPrefix
		tab.editor.ValidationType = data.validationType
		tab.editor.ValidationAppName = data.validationApp
		tab.editor.ValidationIsGlobal = tab.spec.IsGlobal
		tab.editor.ValidateFunc = appenv.VarNameIsValid
		tab.editor.ParseEnv(data.content, data.defaultFunc, data.readOnlyVars)
		if m.focused && m.activeTab == i && m.focus == envFocusEditor {
			cmds = append(cmds, tab.editor.Focus())
		} else {
			tab.editor.Blur()
		}
		applyEditorTheme(&tab.editor)
		tab.initialVars = data.initialVars
		tab.defaultLines = data.defaultLines
		tab.composeEnvPath = data.composeEnvPath
		tab.readOnlyVars = data.readOnlyVars
		tab.displayName = data.displayName
		tab.description = data.description
		tab.envFilePath = data.envFilePath
		tab.appMeta = data.appMeta
		tab.editor.ClearUndo()
		if tab.spec.IsGlobal && tab.spec.App != "" {
			tab.lastEnabledState = m.enabledStateForApp(strings.ToUpper(tab.spec.App))
		}
	}
	m.SetSize(m.width, m.height)
	return tea.Batch(cmds...)
}

// save writes the tabs' changes to their files in a program box.
func (m *TabbedVarsEditorModel) save() tea.Cmd {
	type change struct {
		file   string
		before map[string]string
		after  map[string]string
	}
	changes := make([]change, len(m.tabs))
	for i := range m.tabs {
		tab := &m.tabs[i]
		changes[i] = change{file: tab.envFilePath, before: tab.initialVars, after: appenv.ListLiterals(tab.editor.GetContent())}
	}

	box := tui.NewProgramBoxModel("Saving Environment Variables", tui.CmdLine("--env"), "").WithDialogType(displayengine.DialogTypeSuccess)
	box.SuccessMsg = envSaveSuccessMsg{}
	box.SetTask(func(ctx context.Context) error {
		for _, c := range changes {
			if err := appenv.SyncVariables(ctx, c.file, c.before, c.after); err != nil {
				return fmt.Errorf("Failed to save the variables: %w", err)
			}
		}
		cfg := config.LoadAppConfig()
		if err := appenv.MigrateEnabledLines(ctx, cfg); err != nil {
			return fmt.Errorf("Failed to migrate the enabled variables: %w", err)
		}
		if err := appenv.SanitizeEnv(ctx, filepath.Join(cfg.ComposeDir, constants.EnvFileName), cfg); err != nil {
			return err
		}
		return appenv.CreateAll(ctx, false, cfg)
	})
	return func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: box} }
}
