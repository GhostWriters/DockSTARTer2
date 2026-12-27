package screens

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/GhostWriters/semstyle"
	"github.com/charmbracelet/x/ansi"

	"DockSTARTer2/internal/colorutil"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/strutil"
	"DockSTARTer2/internal/tui"
)

// overrideSlot is a color that can have an override, with what it's called in a group.
type overrideSlot struct{ slot, label string }

// overrideGroups are the rows of the Overrides list: the 16 ANSI colors, the grays from the
// darkest to the lightest, and the others. A slot can be in two groups, which show the same
// color.
var overrideGroups = []struct {
	label string
	slots []overrideSlot
}{
	{"Standard colors", []overrideSlot{
		{"base00", "black"}, {"base08", "red"}, {"base0b", "green"}, {"base0a", "yellow"},
		{"base0d", "blue"}, {"base0e", "magenta"}, {"base0c", "cyan"}, {"base05", "white"},
		{"base03", "bright black"}, {"base12", "bright red"}, {"base14", "bright green"}, {"base13", "bright yellow"},
		{"base16", "bright blue"}, {"base17", "bright magenta"}, {"base15", "bright cyan"}, {"base07", "bright white"},
	}},
	{"Grayscale, darkest to lightest", []overrideSlot{
		{"base11", "gray 0"}, {"base10", "gray 1"}, {"base00", "gray 2"}, {"base01", "gray 3"}, {"base02", "gray 4"},
		{"base03", "gray 5"}, {"base04", "gray 6"}, {"base05", "gray 7"}, {"base06", "gray 8"}, {"base07", "gray 9"},
	}},
	{"Other colors", []overrideSlot{
		{"base09", "orange"}, {"base0f", "brown"},
	}},
}

// overrideUsage is what the base16 and base24 styling guidelines have a slot for.
var overrideUsage = map[string]string{
	"base11": "darkest background",
	"base10": "darker background",
	"base00": "default background",
	"base01": "lighter background",
	"base02": "selection background",
	"base03": "comments",
	"base04": "dark foreground",
	"base05": "default foreground",
	"base06": "light foreground",
	"base07": "light background",
}

// newOverrideList creates the Overrides list.
func (s *DisplayOptionsScreen) newOverrideList() {
	menu := newList(displayengine.IDOverridePanel, "Override", func() bool { return overridePart(*s.colors()) != overridePart(s.savedColors()) })
	menu.SetHelpPageText("Set individual colors for this element, applied on top of its tint. Each row shows the color without an override (the tint's, or the terminal's own without a tint), then the override that replaces it. Space to edit a color; clear it for no override.")
	menu.SetVariableHeight(true)
	menu.SetNoLeftMargin(true)
	menu.SetTitleCheckbox("Enabled", 'e', func() bool { return s.colors().OverrideEnabled },
		func() bool { return s.colors().OverrideEnabled != s.savedColors().OverrideEnabled })
	menu.SetTitleChanged(func() bool {
		staged, saved := overridePart(*s.colors()), overridePart(s.savedColors())
		staged.OverrideEnabled = saved.OverrideEnabled // that's on its checkbox
		return staged != saved
	})
	s.overrideMenu = menu
}

// overrideItems returns the rows of the Overrides list, for the shown element.
func (s *DisplayOptionsScreen) overrideItems() []displayengine.MenuItem {
	var items []displayengine.MenuItem
	for g, group := range overrideGroups {
		items = append(items, displayengine.MenuItem{Tag: group.label, IsSeparator: true, IsCategory: true})
		for _, slot := range group.slots {
			also := ""
			for i, other := range overrideGroups {
				for _, o := range other.slots {
					if i != g && o.slot == slot.slot {
						also = o.label
					}
				}
			}
			items = append(items, s.overrideItem(slot, also))
		}
	}
	return items
}

// overrideItem returns the row of a slot, which another group calls also: the color it has
// without an override, then the staged override.
func (s *DisplayOptionsScreen) overrideItem(o overrideSlot, also string) displayengine.MenuItem {
	slot, _ := config.FindAnsiSlot(o.slot)
	savedColors := s.savedColors()
	value, saved := *slot.In(s.colors()), *slot.In(&savedColors)

	before, beforeSwatch := slotColor(s.schemeKey(), o.slot)
	after, afterSwatch := value, colorSwatch(value)
	if value == "" {
		after, afterSwatch = "(none)", beforeSwatch
	}
	// The mark of a change goes around the value, not the label.
	markLeft, markRight := " ", " "
	if value != saved {
		left, right := displayengine.ChangedIndicatorChars(s.saved.ForConnType(s.connType).LineCharacters)
		markLeft = "{{|PanelTitleChangedIndicator|}}" + left + "{{[-]}}{{|ItemList|}}"
		markRight = "{{|PanelTitleChangedIndicator|}}" + right + "{{[-]}}{{|ItemList|}}"
	}
	// The longest name of a terminal color, "bright-magenta", has the swatches still below
	// each other.
	padding := func(text string) string { return strutil.Repeat(" ", 14-lipgloss.Width(text)) }
	desc := "{{|ItemList|}}" + o.slot + "  " + before + padding(before) + beforeSwatch + "  → " +
		markLeft + console.Literal(after) + markRight + padding(after+" ") + afterSwatch

	usage := overrideUsage[o.slot]
	notes, help := also, "Override the "+o.label+" color ("+o.slot+")"
	if also != "" {
		help += ", also " + also
	}
	if usage != "" {
		help += ", usually the " + usage
		if notes != "" {
			notes += "; "
		}
		notes += usage
	}
	if notes != "" {
		desc += "  " + notes
	}
	return displayengine.MenuItem{
		Tag: o.label, Desc: desc, Help: help + "; Space to edit, empty for no override",
		Selectable: true, SpaceOnly: true, Action: s.promptOverride(o),
	}
}

// schemeKey returns the tint key with the colors of the shown element's staged tint alone,
// "" without one.
func (s *DisplayOptionsScreen) schemeKey() string {
	c := s.colors()
	if !c.TintEnabled || c.Tint == "" {
		return ""
	}
	key := s.previewTintKey + "-scheme"
	if s.schemeTint != c.Tint {
		s.schemeTint = c.Tint
		tui.RegisterTintKey(context.Background(), key, config.AnsiElementColors{Tint: c.Tint, TintEnabled: true})
	}
	return key
}

// slotColor returns the color that a slot has in the palette registered with key, or for ""
// in the terminal itself: "#rrggbb", or the name of the terminal's color, and a swatch.
func slotColor(key, slot string) (name, swatch string) {
	c := semstyle.ToColorCtx(semstyle.WithTint(context.Background(), key), slot)
	c = semstyle.ResolveColorWithDefault(c, key)
	basic, ok := c.(ansi.BasicColor)
	if !ok {
		hex := semstyle.ToColorStr(c)
		return hex, colorSwatch(hex)
	}
	name = semstyle.BasicColors[basic%8]
	if basic >= 8 {
		name = "bright-" + name
	}
	// Not a style tag, which would get the color of the session's own tint.
	return name, ansi.NewStyle().ForegroundColor(basic).String() + "███\x1b[39m"
}

// colorSwatch returns a swatch of a color, or as much space if value isn't one.
func colorSwatch(value string) string {
	if hex := colorutil.Hex(value); value != "" && hex != "" {
		return "{{[" + hex + "]}}███{{[-]}}"
	}
	return "   "
}

// promptOverride returns a command that asks for the override of a slot.
func (s *DisplayOptionsScreen) promptOverride(o overrideSlot) tea.Cmd {
	return displayengine.Do(func() tea.Cmd {
		slot, _ := config.FindAnsiSlot(o.slot)
		saved := s.savedColors()
		prompt := tui.ShowPromptDialogMsg{
			Title:    "Override " + o.label,
			Question: "Enter a hex value (#rrggbb) or color name for " + o.label + " (" + o.slot + "); leave empty for no override",
			Value:    console.PromptValue{Initial: *slot.In(s.colors()), Saved: *slot.In(&saved)},
			OnResult: func(value string, confirmed bool) tea.Cmd {
				value = strings.TrimSpace(value)
				if strings.EqualFold(value, "none") {
					value = ""
				}
				switch {
				case !confirmed:
					return nil
				case value != "" && colorutil.Hex(value) == "":
					return showError("Invalid Color", "\""+console.Literal(value)+"\" isn't a color: use a hex value like #ff8800 or a color name.")
				}
				c := s.colors()
				*slot.In(c) = value
				c.OverrideEnabled = c.OverrideEnabled || value != ""
				s.sync()
				return nil
			},
		}
		return func() tea.Msg { return prompt }
	})
}
