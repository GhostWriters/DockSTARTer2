package appenv

import (
	"context"
	"os"
	"regexp"
	"slices"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/logger"
)

// MergeNewOnly adds the variables of sourceFile that targetFile doesn't have to it, with
// the comments above them and a heading for each app, and returns their names. It mirrors
// env_merge_newonly.sh.
func MergeNewOnly(ctx context.Context, targetFile, sourceFile string) ([]string, error) {
	if _, err := os.Stat(sourceFile); os.IsNotExist(err) {
		logger.Warn(ctx, "File '"+console.FormatFilePath(sourceFile)+"' does not exist.")
		return nil, nil
	}
	source, err := ReadLines(sourceFile)
	if err != nil {
		return nil, err
	}
	target, err := ReadLines(targetFile)
	if err != nil {
		return nil, err
	}

	have := listLiterals(target)
	var added, newVars, newLines, comments []string
	currentApp := ""
	for _, line := range source {
		name, literal, ok := lineVar(line)
		if !ok {
			comments = append(comments, line)
			continue
		}
		if _, exists := have[name]; !exists {
			if app := VarNameToAppName(name); app != "" && app != currentApp && !headingExists(target, app) {
				newLines = append(append(newLines, ""), heading(GetNiceName(ctx, app))...)
				if desc := GetDescriptionFromLines(ctx, app, target); desc != MissingDescription {
					newLines = append(newLines, "### "+semstyle.StripTags(desc), "###")
				}
				currentApp = app
			}
			newLines = append(append(newLines, comments...), line)
			newVars = append(newVars, line)
			added = append(added, name)
			have[name] = literal
		}
		comments = nil
	}

	if len(newLines) == 0 && fileExists(targetFile) {
		return nil, nil
	}
	if len(newVars) > 0 {
		logger.Notice(ctx, "Adding variables to "+console.FormatFilePath(targetFile)+":")
		for _, line := range newVars {
			logger.Notice(ctx, "\t{{|Var|}}%s{{[-]}}", console.Literal(line))
		}
	}
	if len(target) > 0 {
		target = append(target, "")
	}
	return added, writeLines(ctx, targetFile, append(target, newLines...))
}

// headingExists reports whether lines have a heading for the app.
func headingExists(lines []string, app string) bool {
	re := regexp.MustCompile(`(?i)^###\s*` + regexp.QuoteMeta(app) + `(\s|$)`)
	return slices.ContainsFunc(lines, re.MatchString)
}
