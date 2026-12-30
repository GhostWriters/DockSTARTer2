package appenv

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"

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
			if app := VarNameToAppName(name); app != "" && app != currentApp && !headingExists(ctx, target, app) {
				newLines = append(append(newLines, ""), heading(GetDisplayName(ctx, app))...)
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

// headingExists reports whether lines have a heading for the app, with its display name or
// the one for commands. "Organizr (Rust)" isn't one for Organizr.
func headingExists(ctx context.Context, lines []string, app string) bool {
	names := regexp.QuoteMeta(app) + "|" + regexp.QuoteMeta(GetNiceName(ctx, app)) + "|" + regexp.QuoteMeta(GetDisplayName(ctx, app))
	var tags []string
	for _, tag := range []string{appDeprecatedTag, appDisabledTag, appUserDefinedTag, appUserTemplateTag, appUserDefinedVarsTag} {
		tags = append(tags, regexp.QuoteMeta(tag))
	}
	re := regexp.MustCompile(`(?i)^###\s*(` + names + `)(` + strings.Join(tags, "|") + `)*\s*$`)
	return slices.ContainsFunc(lines, re.MatchString)
}
