package appenv

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/system"
)

// walkUserAppFolders calls fn with the upper-case name and the path of each app template
// in the user's apps folder. A folder with "<its name>.yml" in it is an app; one whose
// name ends in ".d" has more folders in it; others are skipped, and so are those starting
// with a dot, which switches an app or a group off.
//
// In each folder the apps come first, then the ".d" folders, both by name, so for an app
// that's there twice the one outside of a ".d" folder counts.
func walkUserAppFolders(fn func(name, dir string) error) error {
	return scanUserAppFolderLevel(paths.GetUserAppsDir(), fn)
}

// scanUserAppFolderLevel implements one level of walkUserAppFolders' two-phase
// scan; see its doc comment for the ordering rules.
func scanUserAppFolderLevel(dir string, fn func(name, path string) error) error {
	entries, err := os.ReadDir(dir) // sorted by filename
	if err != nil {
		return nil
	}

	var orgDirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue // disabled app or organizational group
		}
		if strings.HasSuffix(name, ".d") {
			orgDirs = append(orgDirs, filepath.Join(dir, name))
			continue
		}
		upperName := strings.ToUpper(name)
		if !IsAppNameValid(upperName) {
			continue // can't be a real app name -- skip without touching disk
		}
		path := filepath.Join(dir, name)
		if _, statErr := os.Stat(filepath.Join(path, strings.ToLower(name)+".yml")); statErr == nil {
			if err := fn(upperName, path); err != nil {
				return err
			}
		}
	}

	for _, path := range orgDirs {
		if err := scanUserAppFolderLevel(path, fn); err != nil {
			return err
		}
	}
	return nil
}

// WithDotDSuffix returns the path rel ("media/streaming") with ".d" added to each folder
// that lacks it ("media.d/streaming.d"), as folders of apps are named. One that starts
// with a dot stays switched off.
func WithDotDSuffix(rel string) string {
	if rel == "" {
		return ""
	}
	segments := strings.Split(filepath.ToSlash(rel), "/")
	for i, seg := range segments {
		if seg != "" && !strings.HasSuffix(seg, ".d") {
			segments[i] = seg + ".d"
		}
	}
	return filepath.Join(segments...)
}

// resolveAppTemplateFolder returns the template folder for a base app name,
// preferring a user-supplied override under paths.GetUserAppsDir() over the
// bundled DockSTARTer-Templates repo copy when both exist (isUser reports
// which one). Falls back to the repo path unconditionally when no user
// folder matches (callers do their own os.Stat to determine whether that
// fallback actually exists). No logging here -- called on every
// IsAppBuiltIn check, far too hot a path for that; AppInstanceFile logs
// when it actually reads a resolved user override.
func resolveAppTemplateFolder(base string) (dir string, isUser bool) {
	if found, ok := findUserAppFolder(base); ok {
		return found, true
	}
	return filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, strings.ToLower(base)), false
}

// IsUserTemplate reports whether appName's template is the user's own, not the repo's.
func IsUserTemplate(appName string) bool {
	_, isUser := resolveAppTemplateFolder(strings.ToLower(AppNameToBaseAppName(appName)))
	return isUser
}

// IsRepoTemplate reports whether appName currently resolves via the
// bundled DockSTARTer-Templates repo copy (not a user override). See
// IsUserTemplate; together IsUserTemplate(appName) || IsRepoTemplate(appName)
// is equivalent to IsAppBuiltIn(appName).
func IsRepoTemplate(appName string) bool {
	dir, isUser := resolveAppTemplateFolder(strings.ToLower(AppNameToBaseAppName(appName)))
	if isUser {
		return false
	}
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

// TemplateFolder returns the resolved template folder for appName (base or
// instance-qualified, e.g. "radarr" or "radarr__4k" -- instances don't have
// their own template, so this always resolves against the base app): a
// user app template override if one exists, otherwise the bundled
// DockSTARTer-Templates repo copy. The single entry point every call site
// that just wants "the folder", not the user/repo distinction itself,
// should use, rather than hardcoding the repo path directly or calling
// resolveAppTemplateFolder and discarding its bool.
func TemplateFolder(appName string) string {
	base := strings.ToLower(AppNameToBaseAppName(appName))
	dir, _ := resolveAppTemplateFolder(base)
	return dir
}

// TemplateAppVarFileSuffixes returns the names of the .env.app files in baseApp's
// template, services' and shared ones too, as AppInstanceFile takes them: with "*" for the
// app's name.
func TemplateAppVarFileSuffixes(baseApp string) []string {
	templateFolder := TemplateFolder(baseApp)
	entries, err := os.ReadDir(templateFolder)
	if err != nil {
		return nil
	}

	baseLower := strings.ToLower(baseApp)
	baseUpper := strings.ToUpper(baseApp)
	var patterns []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), constants.AppEnvFileNamePrefix) {
			continue
		}
		nameSuffix := strings.TrimPrefix(entry.Name(), constants.AppEnvFileNamePrefix)
		if stripServiceSuffix(strings.ToUpper(nameSuffix)) != baseUpper {
			continue
		}
		pattern := constants.AppEnvFileNamePrefix + strings.Replace(nameSuffix, baseLower, "*", 1)
		patterns = append(patterns, pattern)
	}
	sort.Strings(patterns)
	return patterns
}

// AppNameToVarFilePattern is the inverse of substituting "*" in
// TemplateAppVarFileSuffixes's patterns: given a full appName that may
// carry an instance and/or a service suffix (e.g. "IMMICH-DATABASE",
// "IMMICH__MYINSTANCE___POSTGRES"), it returns the AppInstanceFile-style
// ".env.app.*..." pattern for that exact file, with only the base app name
// portion replaced by "*" -- ready to pass straight to AppInstanceFile so
// it resolves against the matching template file instead of always the
// plain one.
func AppNameToVarFilePattern(appName string) string {
	baseApp := strings.ToLower(AppNameToBaseAppName(appName))
	lowerAppName := strings.ToLower(appName)
	return constants.AppEnvFileNamePrefix + strings.Replace(lowerAppName, baseApp, "*", 1)
}

// TemplateFile returns the resolved path to a specific file within
// appName's template folder, with "*" in fileSuffix replaced by the base
// app name -- e.g. TemplateFile("plex", "*.yml") -> ".../plex/plex.yml"
// -- matching AppInstanceFile's own fileSuffix convention. Pass a literal
// filename (no "*") for a fixed name like "README.md".
func TemplateFile(appName, fileSuffix string) string {
	base := strings.ToLower(AppNameToBaseAppName(appName))
	return filepath.Join(TemplateFolder(appName), strings.ReplaceAll(fileSuffix, "*", base))
}

// findUserAppFolder returns the folder of the user's template for base. It finds the same
// one as walkUserAppFolders, without reading every folder. A folder without its .yml file
// yet counts too: files that are missing aren't taken from the repo's template (see
// HandleAppTemplateNew).
func findUserAppFolder(base string) (string, bool) {
	return findUserAppFolderIn(paths.GetUserAppsDir(), strings.ToLower(base))
}

func findUserAppFolderIn(dir, lowerBase string) (string, bool) {
	candidate := filepath.Join(dir, lowerBase)
	if info, err := os.Stat(candidate); err == nil && info.IsDir() {
		return candidate, true
	}

	entries, err := os.ReadDir(dir) // sorted by filename
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		if e.IsDir() && strings.EqualFold(e.Name(), lowerBase) {
			return filepath.Join(dir, e.Name()), true
		}
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".d") {
			continue
		}
		if found, ok := findUserAppFolderIn(filepath.Join(dir, name), lowerBase); ok {
			return found, true
		}
	}
	return "", false
}

// SyncUserAppTemplateReference keeps the user apps folder's .TEMPLATE
// reference copy in sync with the templates repo's own .apps/.TEMPLATE --
// writing/updating only files that are missing or stale (byte comparison),
// never touching a file the user has renamed or moved out of .TEMPLATE.
// A no-op if the templates repo hasn't been cloned yet. Unlike the embedded
// theme template, this source only exists once EnsureTemplates has run, so
// callers must re-invoke this after every clone/update, not just once at
// startup.
func SyncUserAppTemplateReference(ctx context.Context) {
	srcRoot := filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, ".TEMPLATE")
	if _, err := os.Stat(srcRoot); err != nil {
		return
	}
	dstRoot := filepath.Join(paths.GetUserAppsDir(), ".TEMPLATE")

	wroteAny := false
	err := filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(srcRoot, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(dstRoot, rel)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if existing, err := os.ReadFile(dst); err == nil && bytes.Equal(existing, data) {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			return err
		}
		system.SetPermissions(ctx, dst)
		wroteAny = true
		return nil
	})
	if err != nil {
		logger.Warn(ctx, "Failed to update the app template reference: %v", err)
	}

	if wroteAny {
		logger.Notice(ctx, "App template reference updated in '"+console.FormatFolderPath(dstRoot)+"'.")
	}
}
