package appenv

import (
	"context"
	"maps"
	"slices"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
)

// SyncVariables changes file by what changed from before to after, which have the
// literals of the variables being edited. What it has besides those stays.
func SyncVariables(ctx context.Context, file string, before, after map[string]string) error {
	var added, updated, removed []string
	for _, name := range slices.Sorted(maps.Keys(after)) {
		if old, known := before[name]; !known {
			added = append(added, name)
		} else if old != after[name] {
			updated = append(updated, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(before)) {
		if _, kept := after[name]; !kept {
			removed = append(removed, name)
		}
	}

	list := func(heading string, names []string) {
		if len(names) == 0 {
			return
		}
		logger.Notice(ctx, heading+" '%s':", console.FormatFilePath(file))
		for _, name := range names {
			line := "\t{{|Var|}}" + console.Literal(name) + "{{[-]}}"
			if literal, kept := after[name]; kept {
				line += "={{|Highlight|}}" + console.Literal(literal) + "{{[-]}}"
			}
			logger.Notice(ctx, "%s", line)
		}
	}
	list("Adding variables to", added)
	list("Updating variables in", updated)
	list("Removing variables from", removed)

	return editLines(ctx, file, func(lines []string) []string {
		lines = dropVars(lines, removed...)
		for _, name := range slices.Concat(updated, added) {
			lines = setLine(lines, name, after[name])
		}
		return lines
	})
}
