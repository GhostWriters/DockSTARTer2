package screens

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// appState is how the files have an app.
type appState struct {
	added, enabled bool
	referenced     bool // has variables without being added
}

// appSelectLoadedMsg brings the list from loadApps.
type appSelectLoadedMsg struct {
	apps map[string]appState
	rows []displayengine.MenuItem
	err  error
}

// appSelectSlowMsg comes when loading takes long enough to say so.
type appSelectSlowMsg struct{}

// noticeSlowLoad returns a command that sends appSelectSlowMsg after a while.
func (s *AppSelectionScreen) noticeSlowLoad() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
		return tui.ScreenMsg{Screen: s, Msg: appSelectSlowMsg{}}
	})
}

// loadApps returns a command that makes the list from the files.
func (s *AppSelectionScreen) loadApps() tea.Cmd {
	conf := s.conf
	return func() tea.Msg {
		ctx := context.Background()
		apps, bases, err := readApps(ctx, conf)
		return tui.ScreenMsg{Screen: s, Msg: appSelectLoadedMsg{apps: apps, rows: appRows(ctx, apps, bases), err: err}}
	}
}

// readApps returns how the files have the apps, instances apart, and the names
// without instances of those that can be selected: any app with a template that
// isn't deprecated, and what's added.
func readApps(ctx context.Context, conf config.AppConfig) (apps map[string]appState, bases []string, err error) {
	templates, err := appenv.ListNonDeprecatedApps(ctx)
	if err != nil {
		return nil, nil, err
	}
	added, err := appenv.ListAddedApps(ctx, filepath.Join(conf.ComposeDir, constants.EnvFileName))
	if err != nil {
		return nil, nil, err
	}
	enabled, err := appenv.ListEnabledApps(conf)
	if err != nil {
		return nil, nil, err
	}
	referenced, err := appenv.ListReferencedApps(ctx, conf)
	if err != nil {
		return nil, nil, err
	}

	apps = make(map[string]appState)
	selectable := make(map[string]bool)
	for _, app := range templates {
		selectable[app] = true
	}
	for _, app := range added {
		apps[app] = appState{added: true, enabled: slices.Contains(enabled, app)}
		selectable[appenv.AppNameToBaseAppName(app)] = true
	}
	for _, app := range referenced {
		if !apps[app].added {
			apps[app] = appState{referenced: true}
		}
	}
	return apps, slices.Sorted(maps.Keys(selectable)), nil
}

// appRows makes the rows of the apps in bases, with a line between first letters.
// An app with instances has a group: a header, a row for each, and one to add
// another.
func appRows(ctx context.Context, apps map[string]appState, bases []string) []displayengine.MenuItem {
	instances := make(map[string][]string)
	for _, app := range slices.Sorted(maps.Keys(apps)) {
		base := appenv.AppNameToBaseAppName(app)
		instances[base] = append(instances[base], app)
	}

	var rows []displayengine.MenuItem
	for i, base := range bases {
		if i > 0 && base[0] != bases[i-1][0] {
			rows = append(rows, displayengine.MenuItem{IsSeparator: true})
		}
		if !slices.ContainsFunc(instances[base], isInstance) {
			rows = append(rows, soleRow(ctx, apps, base))
			continue
		}
		rows = append(rows, headerRow(ctx, base))
		for _, app := range instances[base] {
			rows = append(rows, instanceRow(ctx, apps, app))
		}
		rows = append(rows, addInstanceRow(base))
	}
	return rows
}

// isInstance reports whether app is a named instance, such as RADARR__4K.
func isInstance(app string) bool { return appenv.AppNameToInstanceName(app) != "" }

// appRow is the part that the rows of app have in common, as the files have it.
func appRow(apps map[string]appState, app string) displayengine.MenuItem {
	was := apps[app]
	base := appenv.AppNameToBaseAppName(app)
	return displayengine.MenuItem{
		Selectable:    true,
		IsCheckbox:    true,
		Checked:       was.added,
		WasAdded:      was.added,
		Enabled:       was.enabled,
		WasEnabled:    was.enabled,
		IsReferenced:  was.referenced,
		IsDestructive: true,
		BaseApp:       base,
		Metadata:      map[string]string{"appName": app, "docsURL": appenv.AppURL(base)},
	}
}

// soleRow is the row of an app without instances.
func soleRow(ctx context.Context, apps map[string]appState, base string) displayengine.MenuItem {
	row := appRow(apps, base)
	row.Tag = appenv.GetDisplayName(ctx, base)
	row.Desc = listDescription(ctx, base, appenv.GetDescriptionFromTemplate(ctx, base), false)
	return row
}

// instanceRow is a row in a group: a named instance's, or the app's own.
func instanceRow(ctx context.Context, apps map[string]appState, app string) displayengine.MenuItem {
	row := appRow(apps, app)
	row.Tag = appenv.InstanceDisplayName(appenv.GetNiceName(ctx, row.BaseApp), app)
	row.IsSubItem = true
	return row
}

// headerRow is the row above a group's, which has nothing to tick itself.
func headerRow(ctx context.Context, base string) displayengine.MenuItem {
	row := soleRow(ctx, nil, base)
	row.IsCheckbox, row.IsGroupHeader = false, true
	row.Help = fmt.Sprintf("Press alt+→ to manage %s instances.", row.Tag)
	return row
}

// addInstanceRow is the last row of a group.
func addInstanceRow(base string) displayengine.MenuItem {
	return displayengine.MenuItem{
		Tag:           "+ Add instance…",
		Selectable:    true,
		IsAddInstance: true,
		IsDestructive: true,
		BaseApp:       base,
	}
}

// isMainRow reports whether it is an app's own row or its group's header, between
// which up and down move.
func isMainRow(it displayengine.MenuItem) bool { return !it.IsSeparator && !isGroupRow(it) }

// isGroupRow reports whether it is a row under a group's header.
func isGroupRow(it displayengine.MenuItem) bool {
	return it.IsSubItem || it.IsAddInstance || it.IsEditing
}

// isUnadded reports whether it is an instance that was added here and unticked
// again, so nothing has it.
func isUnadded(it displayengine.MenuItem) bool {
	return it.IsSubItem && !it.IsEditing && isInstance(it.Metadata["appName"]) &&
		!it.Checked && !it.WasAdded && !it.IsReferenced
}

// expand gives base a group, its own row the first in it, and selects that.
func (s *AppSelectionScreen) expand(base string) {
	rows := slices.Clone(s.GetItems())
	i := slices.IndexFunc(rows, func(it displayengine.MenuItem) bool {
		return it.BaseApp == base && it.IsCheckbox && !isGroupRow(it)
	})
	if i < 0 {
		return
	}
	ctx := context.Background()
	own := instanceRow(ctx, s.apps, base)
	own.Checked, own.Enabled = rows[i].Checked, rows[i].Enabled
	s.SetItems(slices.Replace(rows, i, i+1, headerRow(ctx, base), own, addInstanceRow(base)))
	s.Select(i + 1)
}

// tidy takes out the instances that isUnadded, and gives an app whose group has no
// other left its own row back, except keep. The selection stays where it is.
func (s *AppSelectionScreen) tidy(keep string) {
	rows := s.GetItems()
	var tidied []displayengine.MenuItem
	for i := 0; i < len(rows); i++ {
		if !rows[i].IsGroupHeader {
			tidied = append(tidied, rows[i])
			continue
		}
		base := rows[i].BaseApp
		group := []displayengine.MenuItem{rows[i]}
		needed := base == keep
		var checked, enabled bool // the app's own row
		for ; i+1 < len(rows) && rows[i+1].BaseApp == base; i++ {
			row := rows[i+1]
			if isUnadded(row) {
				continue
			}
			group = append(group, row)
			switch {
			case row.IsEditing || isInstance(row.Metadata["appName"]):
				needed = true
			case row.IsSubItem:
				checked, enabled = row.Checked, row.Enabled
			}
		}
		if needed {
			tidied = append(tidied, group...)
			continue
		}
		own := soleRow(context.Background(), s.apps, base)
		own.Checked, own.Enabled = checked, enabled
		tidied = append(tidied, own)
	}
	if len(tidied) == len(rows) {
		return
	}
	selected := s.SelectedItem()
	s.SetItems(tidied)
	s.selectLike(selected)
}

// selectLike selects the row that row was: the same one, or else the nearest to it
// of its app.
func (s *AppSelectionScreen) selectLike(row displayengine.MenuItem) {
	if row.BaseApp == "" {
		return
	}
	sameKind := func(it displayengine.MenuItem) bool {
		return it.IsGroupHeader == row.IsGroupHeader && it.IsAddInstance == row.IsAddInstance && it.IsEditing == row.IsEditing
	}
	for _, like := range []func(it displayengine.MenuItem) bool{
		func(it displayengine.MenuItem) bool {
			return sameKind(it) && it.Metadata["appName"] == row.Metadata["appName"]
		},
		sameKind,
		func(displayengine.MenuItem) bool { return true },
	} {
		i := slices.IndexFunc(s.GetItems(), func(it displayengine.MenuItem) bool {
			return it.BaseApp == row.BaseApp && like(it)
		})
		if i >= 0 {
			s.Select(i)
			return
		}
	}
}
