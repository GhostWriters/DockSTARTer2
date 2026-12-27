package screens

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/tui"
)

// optionRow is a row of the options list, for one of config.AppearanceSettings: a checkbox
// with desc beside it, a list of choices, or a number that desc asks for.
type optionRow struct {
	key, tag, desc, help string
	title                string // the picker's, if it isn't tag
	choices              *optionChoices
}

// optionChoices is what the picker of an option offers.
type optionChoices struct {
	subtitle, noun string
	list           func(a config.Appearance) []optionChoice
}

// optionChoice is one of them. Its row shows it as shown, or name if that's empty; help is
// desc if it's empty.
type optionChoice struct {
	value                   any
	name, shown, desc, help string
}

// optionRows are the options list's rows, in order.
var optionRows = []optionRow{
	// What's shown.
	{key: "borders", tag: "Borders", desc: "Show borders on all dialogs", help: "Toggle border visibility"},
	{key: "large_buttons", tag: "Large Buttons", desc: "Show large (bordered) buttons", help: "Toggle large (bordered) vs flat button style"},
	{key: "large_title_bars", tag: "Large Title Bars", desc: "Show title in a separate row above content", help: "Toggle large title bar style"},
	{key: "line_characters", tag: "Line Characters", desc: "Use unicode line drawing characters", help: "Use Unicode characters for borders, arrows and key hints, instead of plain ASCII"},
	{key: "logo", tag: "Logo", help: "How the status bar shows the application name; the logo needs a terminal that shows images",
		choices: &optionChoices{"Select mode", "mode", always(
			optionChoice{value: "text", name: "Text", desc: "The application name as text"},
			optionChoice{value: "original", name: "Original", desc: "The logo's own colors, outlined when the bar clashes"},
			optionChoice{value: "autocolor", name: "Autocolor", desc: "The logo's colors, made lighter or darker to stand out"},
			optionChoice{value: "theme", name: "Theme", desc: "The theme's logo colors", help: "The theme's logo colors, or autocolor when the theme has none"},
		)}},
	{key: "status_bar_size", tag: "Status Bar Size", help: "The status bar's fewest rows; a narrow terminal adds more",
		choices: &optionChoices{"Select size", "size", always(
			optionChoice{value: "small", name: "Small", desc: "One row when it fits"},
			optionChoice{value: "medium", name: "Medium", desc: "Two rows: the flags and the template version on the second"},
			optionChoice{value: "large", name: "Large", desc: "Three rows: the title on a row of its own"},
		)}},
	{key: "shadow", tag: "Shadows", desc: "Enable drop shadows", help: "Toggle drop shadow effect"},
	{key: "shadow_level", tag: "Shadow Level", help: "Adjust the density of the shadow",
		choices: &optionChoices{"Select shadow fill pattern", "shadow level", shadowChoices}},
	{key: "border_color", tag: "Border Color", title: "Border Coloring", help: "Choose theme colors for borders",
		choices: &optionChoices{"Select which theme colors highlight borders", "border coloring", always(
			borderColorChoice(1, "Border 1 (Theme Focus)", "1"),
			borderColorChoice(2, "Border 2 (Theme Accent)", "2"),
			borderColorChoice(3, "Both (3D Effect)", "3D"),
		)}},
	{key: "scrollbar", tag: "Scrollbars", desc: "Show scrollbar in lists", help: "Toggle scrollbar in scrollable lists"},
	{key: "spinner", tag: "Spinners", desc: "Show loading spinner animations", help: "Toggle spinner animations during loading"},
	{key: "show_preview", tag: "Show Preview", desc: "Show the preview panel by default (some prefer a less busy screen)", help: "Default visibility of this preview panel"},
	{key: "pane_layout", tag: "Theme/Tint Layout", help: "Default layout of the Theme and Tint panes; alt+w switches it while here", choices: layoutChoices},
	{key: "menu_brackets", tag: "Menu Brackets", desc: "Wrap the focused menu item in [brackets]", help: "Bracket the focused row's tag"},
	{key: "line_number_brackets", tag: "Line Number Brackets", desc: "Wrap the focused line number in [brackets]", help: "Bracket the focused line's number in the env editor"},
	{key: "tab_layout", tag: "Tab Layout", help: "Default view when the vars editor has 2 tabs open", choices: layoutChoices},

	// Brackets.
	{key: "checkbox_brackets", tag: "Checkbox Brackets", help: "When checkbox brackets are shown in lists", choices: bracketChoices},
	{key: "radio_brackets", tag: "Radio Brackets", help: "When radio button brackets are shown in lists", choices: bracketChoices},

	// Titles.
	{key: "dialog_title_align", tag: "Dialog Title", title: "Dialog Title Align", help: "Alignment of titles in dialog borders", choices: alignChoices},
	{key: "submenu_title_align", tag: "Submenu Title", title: "Submenu Title Align", help: "Alignment of subtitle rows inside menus", choices: alignChoices},
	{key: "panel_title_align", tag: "Panel Title", title: "Panel Title Align", help: "Alignment of the panel strip label", choices: alignChoices},

	// The panel, links and timing.
	{key: "panel", tag: "Panel Mode", help: "Choose the panel shown below the menus",
		choices: &optionChoices{"Choose layout", "layout", always(
			optionChoice{value: "none", name: "None", desc: "Hide the panel entirely", help: "Removes the panel and stretches content to the bottom of the screen."},
			optionChoice{value: "log", name: "Log", desc: "Show read-only log viewer", help: "Displays application logs but hides the command input bar."},
			optionChoice{value: "console", name: "Console", desc: "ds2 commands only", help: "Accepts ds2 subcommands only. Safe for remote sessions."},
			optionChoice{value: "system", name: "System Console", desc: "Full shell access", help: "Passes commands directly to the OS shell. Use with caution for remote sessions."},
		)}},
	{key: "hyperlinks", tag: "Hyperlinks", help: "OSC8 hyperlink rendering for DS2's own console/path/link tags", choices: linkChoices},
	{key: "markdown_hyperlinks", tag: "Markdown Hyperlinks", help: "OSC8 hyperlink rendering for markdown, e.g. the help dialog doc page and --man", choices: linkChoices},
	{key: "refresh_rate", tag: "Refresh Rate", desc: "Enter screen repaint interval in milliseconds", help: "Screen repaint interval in milliseconds, applied on restart"},
	{key: "spinner_speed", tag: "Spinner Speed", desc: "Enter frame speed in milliseconds", help: "Spinner frame speed in milliseconds"},
}

// The choices that several options share.
var (
	layoutChoices = &optionChoices{"Select layout", "layout", always(
		optionChoice{value: "maximized", name: "Maximized", desc: "Show one tab at a time"},
		optionChoice{value: "sidebyside", name: "Side by side", desc: "Show tabs side by side"},
		optionChoice{value: "stacked", name: "Stacked", desc: "Show tabs stacked vertically"},
	)}
	bracketChoices = &optionChoices{"Select mode", "mode", always(
		optionChoice{value: "never", name: "Never", desc: "Only the focused row is bracketed"},
		optionChoice{value: "selected", name: "Selected", desc: "Bracketed when focused or checked"},
		optionChoice{value: "always", name: "Always", desc: "Every row is bracketed"},
	)}
	alignChoices = &optionChoices{"Select alignment", "alignment", always(
		optionChoice{value: "left", name: "Left", help: "Align title to the left"},
		optionChoice{value: "center", name: "Center", help: "Center the title"},
	)}
	linkChoices = &optionChoices{"Select mode", "mode", always(
		optionChoice{value: "off", name: "Off", desc: "Plain text, no hyperlinks"},
		optionChoice{value: "inline", name: "Inline", desc: "Underlined clickable text, URL hidden"},
		optionChoice{value: "auto", name: "Auto", desc: "Clickable text plus visible URL"},
	)}
)

// always returns a list of the same choices for all settings.
func always(choices ...optionChoice) func(config.Appearance) []optionChoice {
	return func(config.Appearance) []optionChoice { return choices }
}

// borderColorChoice is a way to color borders, which its row shows as sample.
func borderColorChoice(value int, name, sample string) optionChoice {
	return optionChoice{value: value, name: name, shown: sample, desc: sampleMarkup(sample), help: "Set border coloring to " + name}
}

// shadowChoices returns the shadow levels, each with a sample of its pattern.
func shadowChoices(a config.Appearance) []optionChoice {
	choices := []optionChoice{{value: 0, name: "Off", help: "Set shadow to Off"}}
	for i, name := range []string{"Light", "Medium", "Dark", "Solid"} {
		sample := []string{"░", "▒", "▓", "█"}[i]
		if !a.LineCharacters {
			sample = "{{|Shadow|}}" + []string{".", ":", "#", "█"}[i] + "{{|OptionValue|}}"
		}
		choices = append(choices, optionChoice{value: i + 1, name: name, shown: sample, desc: sampleMarkup(sample), help: "Set shadow to " + name})
	}
	return choices
}

// sampleMarkup returns a sample as a picker shows it beside its choice.
func sampleMarkup(sample string) string { return "{{|OptionValue|}}(" + sample + "){{[-]}}" }

// newOptionsList creates the options list.
func (s *DisplayOptionsScreen) newOptionsList() {
	menu := newList(displayengine.IDOptionsPanel, "Option", s.optionsChanged)
	menu.SetFlowMode(true)
	menu.SetChangeMarks(true)
	menu.SetTitleChanged(s.optionsChanged)
	s.optionsMenu = menu
}

// optionItems returns the rows of the options list for the shown tab.
func (s *DisplayOptionsScreen) optionItems() []displayengine.MenuItem {
	staged, saved := *s.tab(), s.savedTab()
	items := make([]displayengine.MenuItem, len(optionRows))
	for i, row := range optionRows {
		value := staged.Get(row.key)
		item := displayengine.MenuItem{Tag: row.tag, Help: row.help, Selectable: true,
			Changed: value != saved.Get(row.key), IsNew: slices.Contains(s.suggested, row.key)}
		checked, isCheckbox := value.(bool)
		switch {
		case isCheckbox:
			item.Desc, item.Help = row.desc, row.help+" (Space to toggle)"
			item.IsCheckbox, item.Checked = true, checked
			item.SpaceAction = s.staging(func(a *config.Appearance) { _ = a.Set(row.key, !a.Get(row.key).(bool)) })
		case row.choices != nil:
			item.Help = row.help + " (Space for list)"
			list := row.choices.list(staged)
			choice := list[choiceIndex(list, value)]
			item.Desc = displayengine.DropdownValueMarkup(cmp.Or(choice.shown, choice.name))
			item = tui.WithRadioPicker(item, s.optionPicker(row))
		default:
			item.Desc, item.Help = displayengine.InputValueMarkup(staged.Text(row.key)), row.help+" (Space to change)"
			item.SpaceOnly, item.Action = true, s.promptNumber(row)
		}
		items[i] = item
	}
	return items
}

// choiceIndex returns the index of the choice with the given value, or -1.
func choiceIndex(choices []optionChoice, value any) int {
	return slices.IndexFunc(choices, func(c optionChoice) bool { return c.value == value })
}

// optionPicker is the picker of a row with choices.
func (s *DisplayOptionsScreen) optionPicker(row optionRow) tui.RadioPicker {
	title := cmp.Or(row.title, row.tag)
	if row.key == "panel" {
		title = config.ConnTypeLabel(s.editType) + " " + title
	}
	return tui.RadioPicker{
		ID: "option_" + row.key, Title: title, Subtitle: row.choices.subtitle, Done: "Confirm the marked " + row.choices.noun + ".",
		Saved: func() int {
			saved := s.savedTab()
			return choiceIndex(row.choices.list(saved), saved.Get(row.key))
		},
		Choices: func() tui.RadioChoices {
			var c tui.RadioChoices
			staged := *s.tab()
			for _, choice := range row.choices.list(staged) {
				c.Add(displayengine.MenuItem{Tag: choice.name, Desc: choice.desc, Help: cmp.Or(choice.help, choice.desc),
					Checked: choice.value == staged.Get(row.key)}, s.pickOption(row.key, choice.value))
			}
			return c
		},
	}
}

// pickOption returns a command that gives the option with the given key a value. The system
// console for other people's sessions takes a confirmation and the sudo password, except
// from the computer's own terminal.
func (s *DisplayOptionsScreen) pickOption(key string, value any) tea.Cmd {
	set := s.staging(func(a *config.Appearance) { _ = a.Set(key, value) })
	if key != "panel" || value != "system" || s.connType == "local" || s.editType == "local" {
		return set
	}
	question := tui.ShowConfirmDialogMsg{
		Title: "Enable Remote System Console?",
		Question: "System Console grants full interactive shell access to all authenticated " + config.ConnTypeLabel(s.editType) +
			" users. Any command, including destructive ones, can be run.\n\nAre you sure you want to proceed?",
		OnResult: func(yes bool) tea.Cmd {
			if !yes {
				return nil
			}
			return askSudo("Password required to enable System Console:", func() tea.Cmd { return set })
		},
	}
	return func() tea.Msg { return question }
}

// promptNumber returns a command that asks for the number of an option.
func (s *DisplayOptionsScreen) promptNumber(row optionRow) tea.Cmd {
	return displayengine.Do(func() tea.Cmd {
		setting, _ := config.FindAppearanceSetting(row.key)
		prompt := tui.ShowPromptDialogMsg{
			Title:    row.tag,
			Question: fmt.Sprintf("%s (%d-%d)", row.desc, setting.Min, setting.Max),
			Value:    console.PromptValue{Initial: fmt.Sprint(s.tab().Get(row.key)), Saved: fmt.Sprint(s.savedTab().Get(row.key))},
			OnResult: func(value string, confirmed bool) tea.Cmd {
				if !confirmed {
					return nil
				}
				if err := s.tab().Set(row.key, strings.TrimSpace(value)); err != nil {
					return showError("Invalid "+row.tag, row.tag+" "+err.Error()+".")
				}
				s.sync()
				return nil
			},
		}
		return func() tea.Msg { return prompt }
	})
}
