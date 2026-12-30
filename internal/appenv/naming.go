package appenv

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"DockSTARTer2/internal/console"
)

// appURLCache caches AppURL results: app name → url string, or "" if not built-in.
var appURLCache sync.Map

// userTemplateCache caches IsUserTemplateCached results: app name → bool.
var userTemplateCache sync.Map

// IsUserTemplateCached is IsUserTemplate cached until InvalidateAppMetaCache,
// for styling paths that run on every redraw.
func IsUserTemplateCached(appName string) bool {
	if v, ok := userTemplateCache.Load(appName); ok {
		return v.(bool)
	}
	isUser := IsUserTemplate(appName)
	userTemplateCache.Store(appName, isUser)
	return isUser
}

// AppURL returns the dockstarter.com docs page for an app resolved from the
// bundled DockSTARTer-Templates repo, or "" if appName isn't a known
// built-in app (e.g. user-defined) or is a user app template override --
// dockstarter.com only documents the repo's own copy, which may not match
// (or may not even exist for) a user's local override/addition, so linking
// there would be misleading. Shared by compose/prune output styling and
// any UI that wants to link an app name to its docs.
func AppURL(appName string) string {
	if v, ok := appURLCache.Load(appName); ok {
		return v.(string)
	}
	url := ""
	if IsRepoTemplate(appName) {
		base := strings.ToLower(AppNameToBaseAppName(appName))
		url = appDocsURL + base + "/"
	}
	appURLCache.Store(appName, url)
	return url
}

// stripServiceSuffix removes a multi-service var-file marker from appName,
// if present, before any instance splitting: either a "___service" marker
// (a real per-service file, e.g. "immich___postgres") or a "-suffix" marker
// (a shared/virtual file, e.g. "immich-database"). Neither marker is ever
// part of a real base app name (app names are restricted to [A-Za-z0-9_],
// see IsAppNameValid), so stripping from the first occurrence of either is
// safe. The two forms are never combined in one name -- see
// project_multiservice_appvar_naming session notes.
func stripServiceSuffix(appName string) string {
	if idx := strings.Index(appName, "___"); idx >= 0 {
		return appName[:idx]
	}
	if idx := strings.Index(appName, "-"); idx >= 0 {
		return appName[:idx]
	}
	return appName
}

// AppNameToBaseAppName extracts the base application name.
func AppNameToBaseAppName(appName string) string {
	appName = stripServiceSuffix(appName)
	if strings.Contains(appName, "__") {
		parts := strings.Split(appName, "__")
		return parts[0]
	}
	return appName
}

// AppNameToInstanceName extracts the instance suffix from an app name.
func AppNameToInstanceName(appName string) string {
	appName = stripServiceSuffix(appName)
	if strings.Contains(appName, "__") {
		parts := strings.SplitN(appName, "__", 2)
		return parts[1]
	}
	return ""
}

// AppNameToServiceName extracts the service/shared-file suffix from an app
// name, if present -- either a "___service" marker (a real per-service
// file) or a "-suffix" marker (a shared/virtual file, e.g. "-database").
// Returns "" if appName has neither.
func AppNameToServiceName(appName string) string {
	if idx := strings.Index(appName, "___"); idx >= 0 {
		return appName[idx+3:]
	}
	if idx := strings.Index(appName, "-"); idx >= 0 {
		return appName[idx+1:]
	}
	return ""
}

// VarNameToAppName returns the DS application name based on the variable name
// passed -- always the bare app[__instance] name, with any service/shared
// qualifier (see stripServiceSuffix) stripped. Use this for anything that
// looks up or groups by the app itself: template/meta lookups, nice
// name/description, referenced-apps detection, etc. Use
// VarNameToAppNameService instead when you specifically need to preserve the
// service qualifier (e.g. to strip an "APPNAME[__INST]___SERVICE__" prefix
// back off the same var name).
func VarNameToAppName(varName string) string {
	return stripServiceSuffix(VarNameToAppNameService(varName))
}

// The names of an app's variables: APP[__INSTANCE]___SERVICE__VAR, APP__INSTANCE__VAR and
// APP__VAR.
var (
	serviceVar  = regexp.MustCompile(`^([A-Z][A-Z0-9]*)(?:__([A-Z0-9]+))?___([A-Z0-9]+)__[A-Za-z0-9_]`)
	instanceVar = regexp.MustCompile(`^([A-Z][A-Z0-9]*)__([A-Z0-9]+)__[A-Za-z0-9_]`)
	appVar      = regexp.MustCompile(`^([A-Z][A-Z0-9]*)__[A-Za-z0-9_]`)
)

// VarNameToAppNameService returns the DS application name based on the
// variable name passed, preserving any service/shared qualifier (e.g.
// "IMMICH___ML" for "IMMICH___ML__CONTAINER_NAME"). Mirrors
// varname_to_appname.sh: if the name contains ":", the part before the colon
// is the app name; otherwise the app name is extracted via the
// double-underscore pattern. Most callers want the bare app name instead --
// see VarNameToAppName.
func VarNameToAppNameService(varName string) string {
	// APPNAME:VARNAME format (used for .env.app.* vars)
	if idx := strings.Index(varName, ":"); idx > 0 {
		return strings.ToUpper(varName[:idx])
	}
	if !strings.Contains(varName, "__") {
		return ""
	}
	// The most specific one comes first: the others would take a service for part of the
	// variable's name.
	if m := serviceVar.FindStringSubmatch(varName); m != nil {
		app := m[1]
		if m[2] != "" {
			app += "__" + m[2]
		}
		return app + "___" + m[3]
	}
	if m := instanceVar.FindStringSubmatch(varName); m != nil {
		return m[1] + "__" + m[2]
	}
	if m := appVar.FindStringSubmatch(varName); m != nil {
		return m[1]
	}
	return ""
}

// CapitalizeFirstLetter lowercases s then capitalizes the first Unicode letter,
// skipping any leading digits or non-letter characters.
// Examples: "4K" → "4K", "4k" → "4K", "23kkk" → "23Kkk", "abc" → "Abc".
func CapitalizeFirstLetter(s string) string {
	s = strings.ToLower(s)
	for i, r := range s {
		if unicode.IsLetter(r) {
			return s[:i] + string(unicode.ToUpper(r)) + s[i+utf8.RuneLen(r):]
		}
	}
	return s
}

// InstanceDisplayName returns the display label for an instance sub-row.
// If appName has no instance suffix it returns baseNiceName unchanged;
// otherwise it appends "__<TitleCasedSuffix>" (e.g. "Radarr__4k").
func InstanceDisplayName(baseNiceName, appName string) string {
	suffix := AppNameToInstanceName(appName)
	if suffix == "" {
		return baseNiceName
	}
	return baseNiceName + "__" + CapitalizeFirstLetter(suffix)
}

// AppStyleTag returns "UserTemplate" for an app from a user template, "App"
// for a bundled one and "UserApp" for a user-defined app with no template.
func AppStyleTag(appName string) string {
	if IsUserTemplateCached(appName) {
		return "UserTemplate"
	}
	if IsAppBuiltIn(appName) {
		return "App"
	}
	return "UserApp"
}

// StyledAppName returns appName's nice name in its AppStyleTag style,
// hyperlinked to its docs page (AppURL) when one exists, ready to drop into
// any themed message.
// appName may be instance-qualified (e.g. "radarr__4k") -- both the nice
// name and the docs link are always resolved against the base app, since
// instances don't have their own.
func StyledAppName(ctx context.Context, appName string) string {
	base := AppNameToBaseAppName(appName)
	return console.FormatLink(AppStyleTag(base), GetNiceName(ctx, base), AppURL(base))
}

// StyledDisplayName is StyledAppName with the app's display name, for the menus.
func StyledDisplayName(ctx context.Context, appName string) string {
	base := AppNameToBaseAppName(appName)
	return console.FormatLink(AppStyleTag(base), GetDisplayName(ctx, base), AppURL(base))
}

// StyledInstanceName is StyledAppName but the visible label keeps the
// instance suffix (e.g. "Radarr__4k" instead of just "Radarr") -- the
// hyperlink still resolves to the base app's docs page, since instances
// don't have their own. Falls back to the plain base name when appName has
// no instance suffix. A multi-service app's other services keep their
// service part (e.g. "PaperlessNGX-redis" for "paperlessngx-redis").
func StyledInstanceName(ctx context.Context, appName string) string {
	base := AppNameToBaseAppName(appName)
	label := InstanceDisplayName(GetNiceName(ctx, base), appName)
	if service := AppNameToServiceName(appName); service != "" {
		label += "-" + service
	}
	return console.FormatLink(AppStyleTag(base), label, AppURL(base))
}
