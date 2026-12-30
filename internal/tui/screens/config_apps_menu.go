package screens

import (
	"context"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// configAppsMenuModel is the "Configure Applications" menu. It lists the apps when
// it's shown, and again when they may have changed.
type configAppsMenuModel struct {
	*displayengine.MenuModel
	list          *displayengine.MenuModel
	connType      string
	width, height int // the room for the page, which takes what its list needs
}

// NewConfigAppsMenuScreen creates the "Configure Applications" menu.
func NewConfigAppsMenuScreen(connType string) tui.ScreenModel {
	m := &configAppsMenuModel{connType: connType}
	m.MenuModel, m.list = newMenuPage(menuPage{
		id:       "config_apps_outer",
		title:    "Configure Applications",
		prompt:   "Select the application to configure",
		help:     "Select an application to browse and edit its environment variables. Each application's settings are stored in your .env file.",
		itemKind: "App",
	}, connType)
	m.list.SetItemHelpFunc(appItemHelp)
	m.list.SetItemDocFunc(appItemDoc)
	return m
}

func (m *configAppsMenuModel) Init() tea.Cmd {
	return tea.Batch(m.MenuModel.Init(), m.refresh())
}

func (m *configAppsMenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tui.RefreshAppsListMsg); ok {
		return m, m.refresh()
	}
	_, cmd := m.MenuModel.Update(msg)
	return m, cmd
}

func (m *configAppsMenuModel) SetSize(width, height int) {
	m.width, m.height = width, height
	m.MenuModel.SetSize(width, height)
}

// refresh lists the apps as they are in the files now, with the same one selected.
func (m *configAppsMenuModel) refresh() tea.Cmd {
	items, err := configAppItems(context.Background(), m.connType)
	selected := m.list.SelectedItem().Tag
	m.list.SetItems(items)
	if !m.list.SelectTag(selected) {
		m.list.Select(min(m.list.Index(), len(items)-1))
	}
	m.SetSize(m.width, m.height) // the list needs another size now
	return notListed(err)
}

// configAppItems returns an item for each app that has variables, opening them.
func configAppItems(ctx context.Context, connType string) ([]displayengine.MenuItem, error) {
	conf := config.LoadAppConfig()
	apps, err := appenv.ListReferencedApps(ctx, conf)
	if err != nil {
		return nil, err
	}
	envFile := filepath.Join(conf.ComposeDir, constants.EnvFileName)
	var items []displayengine.MenuItem
	for _, app := range apps {
		name := appenv.GetDisplayName(ctx, app)
		userDefined := appenv.IsAppUserDefined(ctx, app, envFile)
		items = append(items, displayengine.MenuItem{
			Tag:           name,
			ActivateLabel: "Configure " + name,
			Desc:          listDescription(ctx, app, appenv.GetDescription(ctx, app, envFile), userDefined),
			Help:          "Configure environment variables for " + name,
			Action:        navigateToAppConfigEditorWithRefresh(app, connType),
			BaseApp:       appenv.AppNameToBaseAppName(app),
			IsUserDefined: userDefined,
			IsDestructive: true,
		})
	}
	return items, nil
}
