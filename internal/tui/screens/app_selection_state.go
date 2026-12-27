package screens

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/tui"
	"DockSTARTer2/internal/version"
)

// appChanges is what applying the list does, each app's name with its label.
type appChanges struct{ remove, disable, enable []changedApp }

type changedApp struct{ name, label string }

func (c appChanges) empty() bool { return len(c.remove)+len(c.disable)+len(c.enable) == 0 }

// changes returns what was ticked and unticked since the list loaded. It runs on
// every redraw.
func (s *AppSelectionScreen) changes() appChanges {
	var c appChanges
	for _, it := range s.GetItems() {
		if !it.IsCheckbox || it.IsEditing {
			continue
		}
		name := it.Metadata["appName"]
		app := changedApp{name: name, label: it.Tag}
		switch was := s.apps[name]; {
		case !it.Checked:
			if was.added {
				c.remove = append(c.remove, app)
			}
		case was.added && it.Enabled == was.enabled:
		case it.Enabled:
			c.enable = append(c.enable, app)
		default:
			c.disable = append(c.disable, app)
		}
	}
	return c
}

// HasUnsavedChanges reports whether leaving loses something.
func (s *AppSelectionScreen) HasUnsavedChanges() bool { return s.edit != nil || !s.changes().empty() }

// summary lists the changes, a line for each app.
func (c appChanges) summary() string {
	var lines []string
	for _, kind := range []struct {
		label string
		apps  []changedApp
	}{{"Remove:  ", c.remove}, {"Disable: ", c.disable}, {"Enable:  ", c.enable}} {
		for i, app := range kind.apps {
			label := kind.label
			if i > 0 {
				label = strutil.Repeat(" ", len(kind.label))
			}
			lines = append(lines, "{{|ProgressWaiting|}}"+label+app.label+"{{[-]}}")
		}
	}
	return strings.Join(lines, "\n")
}

// leave asks whether to go back, telling what that loses.
func (s *AppSelectionScreen) leave() tea.Cmd {
	question := "Go back?"
	if c := s.changes(); !c.empty() {
		question = c.summary() + "\n\nGo back and discard these changes?"
	}
	return func() tea.Msg {
		return tui.ShowConfirmDialogMsg{
			Title:    "Go Back",
			Question: question,
			OnResult: func(yes bool) tea.Cmd {
				if yes {
					return navigateBack()
				}
				return nil
			},
		}
	}
}

// apply makes the changes in a program box, which goes back once that worked. If
// something didn't, the list shows what the files have now.
func (s *AppSelectionScreen) apply() tea.Cmd {
	c := s.changes()
	if c.empty() {
		return navigateBack()
	}

	conf := s.conf
	type step struct {
		label, option string
		apps          []changedApp
		do            func(ctx context.Context, app string) error
	}
	steps := slices.DeleteFunc([]step{
		{"Removing applications", "--remove", c.remove, func(ctx context.Context, app string) error {
			return appenv.Remove(ctx, []string{app}, conf, true)
		}},
		{"Disabling applications", "--disable", c.disable, func(ctx context.Context, app string) error {
			return appenv.Disable(ctx, []string{app}, conf)
		}},
		{"Enabling applications", "--enable", c.enable, func(ctx context.Context, app string) error {
			return appenv.Enable(ctx, []string{app}, conf)
		}},
	}, func(st step) bool { return len(st.apps) == 0 })
	const updating = "Updating variable files"

	box := tui.NewProgramBoxModel("Applying Changes", "Applying the application changes.\n"+tui.CmdLine("--select"), "").
		WithDialogType(displayengine.DialogTypeSuccess)
	box.SuccessMsg = tui.NavigateBackMsg{Refresh: true}
	box.FailureMsg = displayengine.DoMsg(s.loadApps)
	total := 1 // the variable files
	for _, st := range steps {
		var labels []string
		for _, app := range st.apps {
			labels = append(labels, app.label)
		}
		box.AddTask(st.label, version.CommandName+" "+st.option, labels)
		total += len(st.apps)
	}
	box.AddTask(updating, "", nil)

	box.SetTask(func(ctx context.Context) error {
		done := 0
		finished := func() {
			done++
			box.Send(tui.UpdatePercentMsg{Percent: float64(done) / float64(total)})
		}
		var failed []error
		for _, st := range steps {
			for _, app := range st.apps {
				box.Send(tui.UpdateTaskMsg{Label: st.label, Status: tui.StatusInProgress, ActiveApp: app.label})
				// One that fails doesn't keep the others from being done.
				if err := st.do(ctx, app.name); err != nil {
					failed = append(failed, logger.Report(ctx, err))
				}
				if ctx.Err() != nil {
					return errors.Join(append(failed, console.ErrUserAborted)...)
				}
				finished()
			}
			box.Send(tui.UpdateTaskMsg{Label: st.label, Status: tui.StatusCompleted})
		}
		box.Send(tui.UpdateTaskMsg{Label: updating, Status: tui.StatusInProgress})
		failed = append(failed, logger.Report(ctx, appenv.CreateAll(ctx, console.ForceFor(ctx), conf)))
		box.Send(tui.UpdateTaskMsg{Label: updating, Status: tui.StatusCompleted})
		finished()
		return errors.Join(failed...)
	})
	return func() tea.Msg { return displayengine.ShowDialogMsg{Dialog: box} }
}
