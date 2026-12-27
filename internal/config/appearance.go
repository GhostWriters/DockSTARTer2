package config

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"DockSTARTer2/internal/console"
)

// ConnTypes lists every connection type a session can have, in display order:
// "local" is DS2 run directly in any terminal on this machine (including one
// reached through a real SSH login), "ssh" and "web" are sessions through
// DS2's own SSH and web servers.
var ConnTypes = []string{"local", "ssh", "web"}

// ConnTypeLabel returns connType's user-facing name.
func ConnTypeLabel(connType string) string {
	switch connType {
	case "ssh":
		return "SSH Server"
	case "web":
		return "Web Server"
	default:
		return "Local"
	}
}

// ConnTypeLabels returns the user-facing names of connTypes, comma-separated.
func ConnTypeLabels(connTypes []string) string {
	labels := make([]string, len(connTypes))
	for i, ct := range connTypes {
		labels[i] = ConnTypeLabel(ct)
	}
	return strings.Join(labels, ", ")
}

// AppearanceConfig is the [appearance] table: each connection type's own
// Appearance as a sub-table ([appearance.local], [appearance.ssh],
// [appearance.web]).
type AppearanceConfig struct {
	Local Appearance `toml:"local"`
	SSH   Appearance `toml:"ssh"`
	Web   Appearance `toml:"web"`
}

// Appearance holds one connection type's theme, other display settings (see
// AppearanceSettings for the values they can have) and ANSI tint.
type Appearance struct {
	SpinnerSpeed       int    `toml:"spinner_speed"`       // milliseconds per frame, default 120
	RefreshRate        int    `toml:"refresh_rate"`        // screen repaint interval in milliseconds, default 60
	Panel              string `toml:"panel"`               // "log", "console", "system", or "none"
	ShowPreview        bool   `toml:"show_preview"`        // default visibility of the Appearance Settings preview panel
	PaneLayout         string `toml:"pane_layout"`         // "maximized", "sidebyside", or "stacked" -- default layout of Appearance Settings' Theme/Tint/Overrides panes
	MarkdownHyperlinks string `toml:"markdown_hyperlinks"` // "off", "inline", or "auto" -- OSC8 hyperlink rendering for markdown (help dialog doc page, --man)
	Hyperlinks         string `toml:"hyperlinks"`          // "off", "inline", or "auto" -- OSC8 hyperlink rendering for DS2's own console/path/link tags (semstyle.HyperlinkModeFunc)

	Theme              string `toml:"theme"`
	Borders            bool   `toml:"borders"`
	LargeButtons       bool   `toml:"large_buttons"`
	LargeTitleBars     bool   `toml:"large_title_bars"`
	LineCharacters     bool   `toml:"line_characters"`
	Shadow             bool   `toml:"shadow"`
	ShadowLevel        int    `toml:"shadow_level"` // 0=off, 1=light(░), 2=medium(▒), 3=dark(▓), 4=solid(█)
	Scrollbar          bool   `toml:"scrollbar"`
	Spinner            bool   `toml:"spinner"`
	BorderColor        int    `toml:"border_color"`         // 1=Border, 2=Border2, 3=Both
	DialogTitleAlign   string `toml:"dialog_title_align"`   // "center" or "left"
	SubmenuTitleAlign  string `toml:"submenu_title_align"`  // "center" or "left"
	PanelTitleAlign    string `toml:"panel_title_align"`    // "center" or "left"
	CheckboxBrackets   string `toml:"checkbox_brackets"`    // "never", "selected", or "always" -- the focused row's brackets always show regardless
	RadioBrackets      string `toml:"radio_brackets"`       // "never", "selected", or "always" -- the focused row's brackets always show regardless
	MenuBrackets       bool   `toml:"menu_brackets"`        // wrap the focused menu item's tag in [brackets]
	LineNumberBrackets bool   `toml:"line_number_brackets"` // wrap the focused line's number in [brackets] in the env editor
	TabLayout          string `toml:"tab_layout"`           // "maximized", "sidebyside", or "stacked" -- default view when the tabbed vars editor has 2 tabs open
	Logo               string `toml:"logo"`                 // "text", "original", "autocolor", or "theme" -- the application name in the status bar
	StatusBarSize      string `toml:"status_bar_size"`      // "small", "medium", or "large" -- the status bar's fewest rows: 1, 2, or 3

	AnsiColors AnsiColors `toml:"ansi_palette"`
}

// ForConnType returns connType's Appearance; an unrecognized connType gets
// local's.
func (c AppearanceConfig) ForConnType(connType string) Appearance {
	return *c.Ptr(connType)
}

// Ptr returns a pointer to connType's Appearance, for writing; an
// unrecognized connType gets local's.
func (c *AppearanceConfig) Ptr(connType string) *Appearance {
	switch connType {
	case "ssh":
		return &c.SSH
	case "web":
		return &c.Web
	default:
		return &c.Local
	}
}

// CopySettingsFrom copies src's theme and settings onto a, leaving a's
// ANSI palette untouched.
func (a *Appearance) CopySettingsFrom(src Appearance) {
	palette := a.AnsiColors
	*a = src
	a.AnsiColors = palette
}

// ApplyToConsole records every connection type's runtime display settings
// with the console package (see console.SetConnTypeDisplay).
func (c AppearanceConfig) ApplyToConsole() {
	for _, ct := range ConnTypes {
		a := c.ForConnType(ct)
		console.SetConnTypeDisplay(ct, console.ConnTypeDisplay{
			LineCharacters: a.LineCharacters,
			Spinner:        a.Spinner,
			SpinnerSpeed:   a.SpinnerSpeed,
			RefreshRate:    a.RefreshRate,
			Hyperlinks:     a.Hyperlinks,
		})
	}
}

// AppearanceSetting is one of the settings in an Appearance: each except its colors.
type AppearanceSetting struct {
	Key      string   // its name in the config file
	Name     string   // its name as it's shown
	Choices  []string // the values it can have, if it's one of a few
	Min, Max int      // its lowest and highest value, if it's a number
	Unit     string   // the number's unit
	Themed   bool     // a theme can have a default for it
}

var (
	alignments   = []string{"left", "center"}
	bracketModes = []string{"never", "selected", "always"}
	paneLayouts  = []string{"maximized", "sidebyside", "stacked"}
	linkModes    = []string{"off", "inline", "auto"}
)

// AppearanceSettings has the settings in the order they're shown.
var AppearanceSettings = []AppearanceSetting{
	{Key: "theme", Name: "Theme"},
	{Key: "borders", Name: "Borders", Themed: true},
	{Key: "large_buttons", Name: "Large Buttons", Themed: true},
	{Key: "large_title_bars", Name: "Large Title Bars", Themed: true},
	{Key: "line_characters", Name: "Line Characters", Themed: true},
	{Key: "scrollbar", Name: "Scrollbar", Themed: true},
	{Key: "spinner", Name: "Spinner", Themed: true},
	{Key: "shadow", Name: "Shadow", Themed: true},
	{Key: "shadow_level", Name: "Shadow Level", Min: 0, Max: 4, Themed: true},
	{Key: "border_color", Name: "Border Color", Min: 1, Max: 3, Themed: true},
	{Key: "dialog_title_align", Name: "Dialog Title Align", Choices: alignments, Themed: true},
	{Key: "submenu_title_align", Name: "Submenu Title Align", Choices: alignments, Themed: true},
	{Key: "panel_title_align", Name: "Panel Title Align", Choices: alignments, Themed: true},
	{Key: "checkbox_brackets", Name: "Checkbox Brackets", Choices: bracketModes, Themed: true},
	{Key: "radio_brackets", Name: "Radio Brackets", Choices: bracketModes, Themed: true},
	{Key: "menu_brackets", Name: "Menu Brackets", Themed: true},
	{Key: "line_number_brackets", Name: "Line Number Brackets", Themed: true},
	{Key: "tab_layout", Name: "Tab Layout", Choices: paneLayouts, Themed: true},
	{Key: "logo", Name: "Logo", Choices: []string{"text", "original", "autocolor", "theme"}, Themed: true},
	{Key: "status_bar_size", Name: "Status Bar Size", Choices: []string{"small", "medium", "large"}, Themed: true},
	{Key: "panel", Name: "Panel", Choices: []string{"log", "console", "none", "system"}},
	{Key: "show_preview", Name: "Show Preview"},
	{Key: "pane_layout", Name: "Theme/Tint Layout", Choices: paneLayouts},
	{Key: "hyperlinks", Name: "Hyperlinks", Choices: linkModes},
	{Key: "markdown_hyperlinks", Name: "Markdown Hyperlinks", Choices: linkModes},
	{Key: "refresh_rate", Name: "Refresh Rate", Min: 16, Max: 1000, Unit: "ms"},
	{Key: "spinner_speed", Name: "Spinner Speed", Min: 50, Max: 5000, Unit: "ms"},
}

// FindAppearanceSetting returns the setting with the given key.
func FindAppearanceSetting(key string) (setting AppearanceSetting, ok bool) {
	i := slices.IndexFunc(AppearanceSettings, func(s AppearanceSetting) bool { return s.Key == key })
	if i < 0 {
		return AppearanceSetting{}, false
	}
	return AppearanceSettings[i], true
}

// Values tells what values the setting can have, such as "left or center".
func (s AppearanceSetting) Values() string {
	switch last := len(s.Choices) - 1; {
	case last == 1:
		return s.Choices[0] + " or " + s.Choices[1]
	case last > 1:
		return strings.Join(s.Choices[:last], ", ") + ", or " + s.Choices[last]
	case s.Max > 0:
		return strings.TrimSpace(fmt.Sprintf("%d to %d %s", s.Min, s.Max, s.Unit))
	}
	return "true or false"
}

// valid reports whether the setting's value in a is one it can have.
func (s AppearanceSetting) valid(a *Appearance) bool {
	switch field := a.field(s.Key); {
	case s.Choices != nil:
		return slices.Contains(s.Choices, field.String())
	case s.Max > 0:
		return field.Int() >= int64(s.Min) && field.Int() <= int64(s.Max)
	}
	return true
}

// field returns the setting with the given key, to read or change. It panics for a key
// that there is no setting for.
func (a *Appearance) field(key string) reflect.Value {
	v := reflect.ValueOf(a).Elem()
	for i := range v.NumField() {
		if v.Type().Field(i).Tag.Get("toml") == key {
			return v.Field(i)
		}
	}
	panic("config: no appearance setting " + key)
}

// Get returns the value of the setting with the given key: a bool, int or string.
func (a Appearance) Get(key string) any { return a.field(key).Interface() }

// Text returns the value of the setting with the given key as it's shown.
func (a Appearance) Text(key string) string {
	switch v := a.Get(key).(type) {
	case bool:
		if v {
			return "yes"
		}
		return "no"
	case int:
		setting, _ := FindAppearanceSetting(key)
		return fmt.Sprint(v, setting.Unit)
	default:
		return fmt.Sprint(v)
	}
}

// Set changes the setting with the given key, converting value from a string where
// needed. It returns an error, such as "must be left or center", when the setting
// can't have that value.
func (a *Appearance) Set(key string, value any) error {
	setting, ok := FindAppearanceSetting(key)
	if !ok {
		return errors.New("is no setting")
	}
	changed := *a
	if err := decodeWeak(map[string]any{key: value}, &changed); err != nil || !setting.valid(&changed) {
		return errors.New("must be " + setting.Values())
	}
	*a = changed
	return nil
}

// Sanitize gives the settings that have a value they can't have the one in def, calling
// report for each with the value it had.
func (a *Appearance) Sanitize(def Appearance, report func(setting AppearanceSetting, bad string)) {
	for _, setting := range AppearanceSettings {
		if !setting.valid(a) {
			report(setting, fmt.Sprint(a.Get(setting.Key)))
			a.field(setting.Key).Set(def.field(setting.Key))
		}
	}
}
