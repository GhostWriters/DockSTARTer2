package theme

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/config"
)

// Defaults are the settings a theme suggests for the rest of the appearance, in its
// [defaults] table.
type Defaults struct {
	Keys   []string          // the settings (see config.AppearanceSettings)
	Values config.Appearance // has their values
}

// FileDefaults returns the defaults in tf. The error is about what it has there that
// can't be used, which is left out.
func FileDefaults(tf ThemeFile) (Defaults, error) {
	var d Defaults
	var problems []error
	for _, setting := range config.AppearanceSettings {
		value, ok := tf.Defaults[setting.Key]
		if !ok || !setting.Themed {
			continue
		}
		if err := d.Values.Set(setting.Key, value); err != nil {
			problems = append(problems, fmt.Errorf("its default for '%s' %w", setting.Key, err))
			continue
		}
		d.Keys = append(d.Keys, setting.Key)
	}
	for _, key := range slices.Sorted(maps.Keys(tf.Defaults)) {
		if setting, ok := config.FindAppearanceSetting(key); !ok || !setting.Themed {
			problems = append(problems, fmt.Errorf("a theme can't have a default for '%s'", key))
		}
	}
	return d, errors.Join(problems...)
}

// ApplyTo gives a the defaults.
func (d Defaults) ApplyTo(a *config.Appearance) {
	for _, key := range d.Keys {
		_ = a.Set(key, d.Values.Get(key))
	}
}

// Each calls show with the name and the value of each default, as they're shown.
func (d Defaults) Each(show func(name, value string)) {
	for _, key := range d.Keys {
		setting, _ := config.FindAppearanceSetting(key)
		show(setting.Name, d.Values.Text(key))
	}
}

func init() {
	config.ThemeDefaultsOverlayHook = applyToNewConfig
}

// applyToNewConfig gives conf the defaults of its theme, except for the settings a
// DockSTARTer config file had, those in present. A theme that only DockSTARTer has
// becomes the default one.
func applyToNewConfig(conf *config.AppConfig, present map[string]bool) {
	for _, ct := range config.ConnTypes {
		a := conf.Appearance.Ptr(ct)
		if builtIn, err := assets.ListThemes(); err == nil && !slices.Contains(builtIn, a.Theme) {
			a.Theme = DefaultName
		}
		tf, err := GetThemeFile(a.Theme)
		if err != nil {
			continue
		}
		defaults, _ := FileDefaults(tf)
		defaults.Keys = slices.DeleteFunc(defaults.Keys, func(key string) bool { return present["ui."+key] })
		defaults.ApplyTo(a)
	}
}
