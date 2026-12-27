package commands

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
)

// HandleTint implements --tint. It gives the elements in its scope (see tintScope) the
// tint its first argument refers to (see findTint), or none for "" or "none:". Without
// arguments it shows what each has now.
func HandleTint(ctx context.Context, group *CommandGroup) error {
	if len(group.Args) == 0 {
		showTints(ctx, config.LoadAppConfig().Appearance)
		return nil
	}
	arg := group.Args[0]
	scope, _, err := parseTintScope(group.Args[1:], tintElements)
	if err != nil {
		return err
	}
	if arg == "" || arg == "none:" {
		if err := scope.update(func(e *config.AnsiElementColors) { e.Tint = "" }); err != nil {
			return err
		}
		logger.Notice(ctx, "ANSI palette tint cleared for: {{|Var|}}%s{{[-]}}", scope.String())
		return nil
	}

	ref, data, err := findTint(ctx, arg)
	if err != nil {
		return fmt.Errorf("Can't use the tint '%s': %w", arg, err)
	}
	if _, err := config.ParseBase16Scheme(data); err != nil {
		return fmt.Errorf("Can't use the tint '%s', which isn't a base16 or base24 scheme: %w", ref, err)
	}
	if err := scope.update(func(e *config.AnsiElementColors) { e.Tint, e.TintEnabled = ref, true }); err != nil {
		return err
	}
	logger.Notice(ctx, "ANSI palette tint set for {{|Var|}}%s{{[-]}} to:", scope.String())
	showTint(ctx, ref, "\t")
	return nil
}

// showTints shows the tint and the color overrides of each connection type's elements,
// which together make its colors.
func showTints(ctx context.Context, appearance config.AppearanceConfig) {
	state := func(enabled bool) string {
		if enabled {
			return "{{|Yes|}}enabled{{[-]}}"
		}
		return "{{|No|}}disabled{{[-]}}"
	}
	for _, ct := range config.ConnTypes {
		logger.Notice(ctx, "{{|Var|}}%s:{{[-]}}", config.ConnTypeLabel(ct))
		for _, element := range (tintScope{elements: tintElements}).elementsOf(ct) {
			colors := appearance.ForConnType(ct).AnsiColors.Element(element)
			logger.Notice(ctx, "\t{{|Var|}}%s{{[-]}}:", element)
			logger.Notice(ctx, "\t\tTint (%s):", state(colors.TintEnabled))
			if colors.Tint == "" {
				logger.Notice(ctx, "\t\t\t{{|Var|}}(none){{[-]}}")
			} else {
				showTint(ctx, colors.Tint, "\t\t\t")
			}
			overrides := []string{}
			for _, slot := range config.AnsiSlots {
				if color := *slot.In(&colors); color != "" {
					overrides = append(overrides, slot.Name+"="+console.Literal(color))
				}
			}
			if len(overrides) == 0 {
				overrides = []string{"(none set)"}
			}
			logger.Notice(ctx, "\t\tOverrides (%s):", state(colors.OverrideEnabled))
			logger.Notice(ctx, "\t\t\t{{|Var|}}%s{{[-]}}", strings.Join(overrides, ", "))
		}
	}
}

// showTint shows where a tint's scheme comes from and what its file says, each line
// starting with indent.
func showTint(ctx context.Context, ref, indent string) {
	logger.Notice(ctx, "%sSource:  %s", indent, formatTintRef(ref))
	data, err := ReadTint(ctx, ref)
	var meta config.Base16SchemeMeta
	if err == nil {
		meta, err = config.ParseBase16SchemeMeta(data)
	}
	if err != nil {
		logger.Notice(ctx, "%s{{|No|}}can't be read{{[-]}}: %v", indent, err)
		return
	}
	for _, line := range []struct{ label, text string }{
		{"Slug:    ", meta.System + "-" + meta.Slug},
		{"Scheme:  ", meta.Name},
		{"Author:  ", meta.Author},
		{"Variant: ", meta.Variant},
	} {
		if line.text != "" {
			logger.Notice(ctx, "%s%s{{|Var|}}%s{{[-]}}", indent, line.label, console.Literal(line.text))
		}
	}
}

// HandleThemeTintOnOff implements --theme-tint and --theme-no-tint, which turn the
// tint of the elements in its scope on or off, and keep it.
func HandleThemeTintOnOff(ctx context.Context, group *CommandGroup) error {
	return switchColors(ctx, group, "ANSI palette tint", group.Command == "--theme-tint",
		func(e *config.AnsiElementColors) *bool { return &e.TintEnabled })
}

// switchColors turns one part of the colors of the elements in a command's scope on or
// off.
func switchColors(ctx context.Context, group *CommandGroup, what string, on bool, part func(*config.AnsiElementColors) *bool) error {
	scope, _, err := parseTintScope(group.Args, tintElements)
	if err != nil {
		return err
	}
	if err := scope.update(func(e *config.AnsiElementColors) { *part(e) = on }); err != nil {
		return err
	}
	state := "disabled"
	if on {
		state = "enabled"
	}
	logger.Notice(ctx, "%s %s for: {{|Var|}}%s{{[-]}}", what, state, scope.String())
	return nil
}

// HandleTintList implements --tint-list, which lists the schemes of some sources by
// their names in references, such as "base24-dracula". The words it's given are
// searched for in the slugs only (see parseTintQuery).
func HandleTintList(ctx context.Context, group *CommandGroup) error {
	sources, search, err := parseTintQuery(group.Args)
	if err != nil {
		return err
	}
	words, wanted, err := search.split()
	if err != nil {
		return err
	}
	var names []string
	entries, problems := tintsOf(ctx, sources, false)
	for _, e := range entries {
		if !words.matches(e.Slug) {
			continue
		}
		prefix := ""
		if len(sources) > 1 {
			prefix = e.Source + ":"
		}
		for _, system := range []string{"base16", "base24"} {
			if e.has(system) && (wanted == "" || wanted == system) {
				names = append(names, prefix+system+"-"+e.Slug)
			}
		}
	}
	slices.Sort(names)
	for _, name := range names {
		printRaw(ctx, name)
	}
	return noneFound(len(names), sources, problems)
}

// HandleTintTable implements --tint-table, which lists schemes in a table. The words
// it's given are searched for in everything known about a scheme, also what's too long
// for the table (see parseTintQuery).
func HandleTintTable(ctx context.Context, group *CommandGroup) error {
	sources, search, err := parseTintQuery(group.Args)
	if err != nil {
		return err
	}
	matches, err := search.Matcher()
	if err != nil {
		return err
	}
	headers := []string{"Slug", "Scheme", "Variant", "base16", "base24"}
	if len(sources) > 1 {
		headers = append([]string{"Source"}, headers...)
	}
	system := func(name string, has bool) string {
		if has {
			return name
		}
		return ""
	}
	var cells []string
	entries, problems := tintsOf(ctx, sources, true)
	for _, e := range entries {
		if !matches(e) {
			continue
		}
		if len(sources) > 1 {
			cells = append(cells, e.Source)
		}
		cells = append(cells, console.Literal(e.Slug), console.Literal(e.Name), console.Literal(e.Variant),
			system("base16", e.HasBase16), system("base24", e.HasBase24))
	}
	if len(cells) > 0 {
		logger.DisplayTable(ctx, headers, cells)
	}
	return noneFound(len(cells), sources, problems)
}

// noneFound returns the error of a list of n schemes: problems, or that it's empty.
func noneFound(n int, sources []string, problems error) error {
	if n == 0 && problems == nil {
		return fmt.Errorf("No schemes found in: %s", strings.Join(sources, ", "))
	}
	return problems
}

func init() {
	Handle(withGroup(HandleTint), "--tint")
	Handle(withGroup(HandleTintList), "--tint-list")
	Handle(withGroup(HandleTintTable), "--tint-table")
	Handle(withGroup(HandleThemeTintOnOff), "--theme-tint", "--theme-no-tint")
}
