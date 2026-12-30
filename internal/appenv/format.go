package appenv

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/GhostWriters/semstyle"

	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/strutil"
)

// Heading and tag strings used in formatted env output.
const (
	globalVarsHeading        = "Global Variables"
	appDeprecatedTag         = " [*DEPRECATED*]"
	appDisabledTag           = " (Disabled)"
	appUserDefinedTag        = " (User Defined)"
	appUserTemplateTag       = " (User Template)"
	appUserDefinedVarsTag    = " (User Defined Variables)"
	userDefinedGlobalVarsTag = " (User Defined)"
)

// FormatLinesCore returns the lines of a .env file, or of an app's section of the main
// one, with headings and in the order of its template. It mirrors env_format_lines.sh.
//
// currentLines has the variables to put in it, and defaultLines the template's lines, nil
// for none. envLines has those of the main .env file, which tell whether the app is added
// and enabled; if it's nil, they're read from composeEnvFile. No appName is for the global
// variables.
//
// fileLabel, unless it's empty, goes in a "File:" line at the top, and lastWritten, unless
// it's zero, in one below that. varFileSuffix is the name of the file's template, as
// AppInstanceFile takes it: the heading says when that one changed.
func FormatLinesCore(ctx context.Context, currentLines, defaultLines, envLines []string, appName, composeEnvFile string, fileLabel string, lastWritten time.Time, varFileSuffix string) []string {
	app := strings.ToUpper(appName)
	if envLines == nil {
		envLines, _ = ReadLines(composeEnvFile)
	}
	userDefined := app != "" && IsAppUserDefinedFromLines(ctx, app, envLines)

	var lines []string
	if fileLabel != "" {
		lines = append(fileHeaderLines(fileLabel, lastWritten), "")
	}
	if app != "" {
		lines = append(lines, appHeading(ctx, app, userDefined, currentLines, envLines, varFileSuffix)...)
	}
	if defaultLines != nil && !userDefined {
		lines = append(append(lines, defaultLines...), "")
	}

	// The variables that the template has go in its lines, and the others below those.
	index := make(map[string]int)
	for i, line := range lines {
		if name, _, ok := lineVar(line); ok {
			index[name] = i
		}
	}
	templateVars := len(index)
	var others []string
	for _, line := range currentLines {
		name, _, ok := lineVar(line)
		if !ok {
			continue
		}
		if i, known := index[name]; !known {
			index[name] = len(others) + len(lines)
			others = append(others, line)
		} else if i >= len(lines) {
			others[i-len(lines)] = line
		} else {
			lines[i] = line
		}
	}
	if len(index) > templateVars {
		if app == "" {
			lines = append(lines, heading(globalVarsHeading+userDefinedGlobalVarsTag)...)
		} else if !userDefined {
			lines = append(lines, heading(GetDisplayName(ctx, app)+appUserDefinedVarsTag)...)
		}
		lines = append(lines, others...)
	}

	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// heading returns a heading's lines.
func heading(title string) []string { return []string{"###", "### " + title, "###"} }

// appHeading returns the lines above an app's variables: its names and what it is, and for
// one that's added, its images and when its template changed.
func appHeading(ctx context.Context, app string, userDefined bool, currentLines, envLines []string, varFileSuffix string) []string {
	niceName, displayName := GetNiceName(ctx, app), GetDisplayName(ctx, app)
	if userDefined {
		displayName = niceName
	}
	title := displayName
	if userDefined {
		title += appUserDefinedTag
	} else {
		if IsUserTemplate(app) {
			title += appUserTemplateTag
		}
		if IsAppDeprecated(ctx, app) {
			title += appDeprecatedTag
		}
		if !IsAppEnabledFromLines(app, envLines) {
			title += appDisabledTag
		}
	}
	lines := heading(title)
	if displayName != niceName {
		lines = slices.Insert(lines, 2, "### Name in commands: "+niceName)
	}
	for _, line := range strutil.Wrap(semstyle.StripTags(GetDescriptionFromLines(ctx, app, envLines)), 75) {
		lines = append(lines, strings.TrimRight("### "+line, " \r\t"))
	}
	lines = append(lines, "###")
	if userDefined {
		return lines
	}

	// An edit that isn't saved yet can pick another image source.
	source, found := GetFromLines(ImageSourceVar(app), currentLines)
	if !found {
		source, _ = GetFromLines(ImageSourceVar(app), envLines)
	}
	if images := imageHeaderLines(ctx, app, NormalizeImageSource(source), imageHeaderService(app, varFileSuffix)); len(images) > 0 {
		lines = append(append(lines, images...), "###")
	}
	if times := templateTimestampLines(app, varFileSuffix); len(times) > 0 {
		lines = append(append(lines, times...), "###")
	}
	return lines
}

// headingTime is how the headings show times.
const headingTime = "2006-01-02 15:04:05"

// templateTimestampLines returns the heading's lines that say when the app's template last
// changed, and when the file in it that varFileSuffix names did. There are none if that
// isn't known.
func templateTimestampLines(appUpper, varFileSuffix string) []string {
	var templateUpdated, varsUpdated time.Time
	if IsUserTemplate(appUpper) {
		// It has no git history.
		varFileName := strings.ReplaceAll(varFileSuffix, "*", strings.ToLower(AppNameToBaseAppName(appUpper)))
		templateUpdated, varsUpdated = userTemplateTimestamps(TemplateFolder(appUpper), varFileName)
	} else {
		templateUpdated, varsUpdated = paths.GetAppTemplateTimestamps(AppNameToBaseAppName(appUpper), varFileSuffix)
	}
	if templateUpdated.IsZero() {
		return nil
	}
	pairs := [][2]string{{"Template updated:", templateUpdated.Format(headingTime)}}
	if !varsUpdated.IsZero() {
		pairs = append(pairs, [2]string{"Vars updated:", varsUpdated.Format(headingTime)})
	}
	return formatAlignedHeadingLines(pairs)
}

// fileHeaderLines returns the "File:" line, and the "Last written:" one below it unless
// lastWritten is zero.
func fileHeaderLines(fileLabel string, lastWritten time.Time) []string {
	pairs := [][2]string{{"File:", fileLabel}}
	if lastWritten.IsZero() {
		pairs = append(pairs, [2]string{"Last written:", ""})
		return formatAlignedHeadingLines(pairs)[:1]
	}
	pairs = append(pairs, [2]string{"Last written:", lastWritten.Format(headingTime)})
	return formatAlignedHeadingLines(pairs)
}

// formatAlignedHeadingLines renders label/value pairs as "### <label> <value>"
// heading lines, padding every label to the width of the longest one so the
// values line up in a column regardless of label length.
func formatAlignedHeadingLines(pairs [][2]string) []string {
	maxLabel := 0
	for _, p := range pairs {
		if len(p[0]) > maxLabel {
			maxLabel = len(p[0])
		}
	}
	lines := make([]string, len(pairs))
	for i, p := range pairs {
		lines[i] = fmt.Sprintf("### %-*s%s", maxLabel+1, p[0], p[1])
	}
	return lines
}

// userTemplateTimestamps returns the most recent mtime among all files
// under dir (templateUpdated), and separately the mtime of the one file
// named varFileName within it (varsUpdated, zero if varFileName is "" or
// not found). Either is the zero Time if dir doesn't exist either.
func userTemplateTimestamps(dir, varFileName string) (templateUpdated, varsUpdated time.Time) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.ModTime().After(templateUpdated) {
			templateUpdated = info.ModTime()
		}
		if varFileName != "" && d.Name() == varFileName {
			varsUpdated = info.ModTime()
		}
		return nil
	})
	return
}

// ReadDefaultLines returns the lines of a template, nil if it can't be read.
func ReadDefaultLines(file string) []string {
	if !fileExists(file) {
		return nil
	}
	lines, err := ReadLines(file)
	if err == nil && lines == nil {
		return []string{}
	}
	return lines
}
