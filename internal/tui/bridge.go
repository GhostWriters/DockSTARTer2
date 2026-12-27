package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"DockSTARTer2/internal/commands"
	"DockSTARTer2/internal/console"
)

// bridge has console commands open their screens and program boxes in the session
// that their ctx is from.
type bridge struct{}

func init() {
	commands.SetUIProvider(bridge{})
}

// open opens the screen that create makes, over the one that's shown.
func open(ctx context.Context, create func(m *AppModel) ScreenModel) error {
	m := sessionFrom(ctx)
	if m == nil {
		return errors.New("the menus are not running")
	}
	m.Send(openScreenMsg{create: create})
	return nil
}

// AppSelect opens the App Selection screen.
func (b bridge) AppSelect(ctx context.Context) error { return b.Navigate(ctx, "app-select") }

// EditVars opens the variable editor on appName's variables, or on the global ones
// for "".
func (bridge) EditVars(ctx context.Context, appName string) error {
	return open(ctx, func(m *AppModel) ScreenModel {
		return editorFactory(appName, navigateBack, true, m.connType)
	})
}

// EditValue opens the Set Value screen for varName in file.
func (bridge) EditValue(ctx context.Context, appName, varName, file string) error {
	return open(ctx, func(m *AppModel) ScreenModel {
		return newVarValueScreen(m.ctx, appName, varName, file, navigateBack)
	})
}

// RunCommand runs task in a program box.
func (bridge) RunCommand(ctx context.Context, title, subtitle, command string, task func(context.Context) error) error {
	return RunCommand(ctx, title, subtitle, command, task)
}

// Navigate opens the page that target names, unless it's shown already.
func (bridge) Navigate(ctx context.Context, target string) error {
	page, _ := resolveMenuTarget(target)
	entry, ok := screenRegistry[page]
	if !ok {
		return fmt.Errorf("screen '%s' not found", target)
	}
	return open(ctx, func(m *AppModel) ScreenModel {
		if m.page() == page {
			return nil
		}
		return entry.create(false, m.connType)
	})
}

// ReExecArgs runs the commands left to run, then opens the page shown now. A server
// only starts again.
func (bridge) ReExecArgs(ctx context.Context, rest []string) []string {
	if console.IsDaemon {
		return reExecArgs()
	}
	var page []string
	if m := sessionFrom(ctx); m != nil {
		page = m.navArgs()
	}
	return slices.Concat(rest, reExecArgs(page...))
}
