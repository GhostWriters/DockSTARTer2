package tui

import (
	"context"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/theme"
)

// loadThemes loads the theme that connType's sessions use, which is the Local one or
// one of their own beside it, and returns the settings to use: conf, or the ones that a
// theme with a mistake in it was replaced in. One that's missing is only stood in for:
// the own one by Local's, and Local's as theme.Load says.
func loadThemes(ctx context.Context, connType string, conf config.AppConfig) config.AppConfig {
	local, own := conf.Appearance.Local.Theme, conf.Appearance.ForConnType(connType).Theme
	if err := theme.Load(local, ""); err != nil {
		if fixed, ok := themeFailed(ctx, local, err); ok {
			return loadThemes(ctx, connType, fixed)
		}
	}
	prefix := ""
	if own != local {
		prefix = "ct-" + connType + "_"
		if err := theme.Load(own, prefix); err != nil {
			if fixed, ok := themeFailed(ctx, own, err); ok {
				return loadThemes(ctx, connType, fixed)
			}
			prefix = ""
		}
	}
	console.SetThemePrefixForConnType(connType, prefix)
	return conf
}

// themeFailed reports that the theme name from the settings can't be loaded. One that's
// there, but has a mistake in it, is replaced in the settings, which it returns then. One
// that's missing may come back, as when it's on a disk that isn't there right now.
func themeFailed(ctx context.Context, name string, err error) (fixed config.AppConfig, ok bool) {
	if _, readErr := theme.ResolveThemeData(name); readErr != nil {
		warnOnce(ctx, "Cannot use the theme '{{|Theme|}}%s{{[-]}}': %v", console.Literal(name), err)
		return fixed, false
	}
	logger.Warn(ctx, "Cannot use the theme '{{|Theme|}}%s{{[-]}}': %v", console.Literal(name), err)
	if name == theme.DefaultName {
		return fixed, false
	}
	fixed, err = config.UpdateAppConfig(func(conf *config.AppConfig) {
		for _, connType := range config.ConnTypes {
			if appearance := conf.Appearance.Ptr(connType); appearance.Theme == name {
				appearance.Theme = theme.DefaultName
			}
		}
	})
	if err != nil {
		logger.Error(ctx, "Failed to replace it in the settings: %v", err)
		return fixed, false
	}
	logger.Warn(ctx, "The settings now have the theme '{{|Theme|}}%s{{[-]}}' instead.", theme.DefaultName)
	return fixed, true
}
