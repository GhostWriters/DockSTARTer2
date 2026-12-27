package commands

import (
	"context"
	"fmt"
	"strings"

	"DockSTARTer2/internal/colorutil"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
)

// HandleAnsiOverride implements --ansi-override, which sets one of the colors of the
// elements in its scope, only the menus unless it names some. That color is used over
// the one of any tint. "none" clears it.
func HandleAnsiOverride(ctx context.Context, group *CommandGroup) error {
	name, value := group.Args[0], group.Args[1]
	scope, _, err := parseTintScope(group.Args[2:], []string{"menu"})
	if err != nil {
		return err
	}
	slot, ok := config.FindAnsiSlot(name)
	if !ok {
		var names []string
		for _, slot := range config.AnsiSlots {
			if slot.ANSI != "" {
				names = append(names, slot.ANSI)
			}
		}
		return fmt.Errorf("Unknown color '%s': it must be %s, or a base16 or base24 slot from base00 to base17", name, strings.Join(names, ", "))
	}
	color := strings.ToLower(strings.TrimSpace(value))
	if color == "none" {
		color = ""
	}
	if hex := colorutil.Hex(color); color != "" && hex == "" {
		return fmt.Errorf("Unknown color '%s': it must be a hex value such as ff8800, a color's name, or none", value)
	}

	if err := scope.update(func(e *config.AnsiElementColors) { *slot.In(e) = color }); err != nil {
		return err
	}
	if color == "" {
		logger.Notice(ctx, "ANSI color override of {{|Var|}}%s{{[-]}} cleared for: {{|Var|}}%s{{[-]}}", slot.Name, scope.String())
		return nil
	}
	logger.Notice(ctx, "ANSI color override of {{|Var|}}%s{{[-]}} set to {{|Var|}}%s{{[-]}} for: {{|Var|}}%s{{[-]}}", slot.Name, console.Literal(color), scope.String())
	return nil
}

// HandleThemeAnsiOverrideOnOff implements --theme-ansi-override and
// --theme-no-ansi-override, which turn the color overrides of the elements in its scope
// on or off, and keep them.
func HandleThemeAnsiOverrideOnOff(ctx context.Context, group *CommandGroup) error {
	return switchColors(ctx, group, "ANSI color overrides", group.Command == "--theme-ansi-override",
		func(e *config.AnsiElementColors) *bool { return &e.OverrideEnabled })
}

func init() {
	Handle(withGroup(HandleAnsiOverride), "--ansi-override")
	Handle(withGroup(HandleThemeAnsiOverrideOnOff), "--theme-ansi-override", "--theme-no-ansi-override")
}
