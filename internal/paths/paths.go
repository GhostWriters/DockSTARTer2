package paths

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/adrg/xdg"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	// The blank boot import is deliberate and load-bearing: boot's init()
	// drops sudo privileges (and corrects HOME/XDG) BEFORE this package --
	// and therefore before every filesystem-touching package that imports
	// it -- can compute a path or write anything from root's environment.
	_ "DockSTARTer2/internal/boot"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/version"
)

var (
	// StateHomeOverride allows overriding the state home for tests.
	StateHomeOverride string
	// TemplatesDirOverride allows overriding the templates directory for tests.
	TemplatesDirOverride string
	// ConfigHomeOverride allows overriding the config home for tests.
	ConfigHomeOverride string
	// CacheDirOverride allows overriding the cache directory for tests.
	CacheDirOverride string

	// Version caching
	versionCacheMu sync.RWMutex
	lastTmplVer    string
	lastTmplCheck  time.Time

	appTimestampCacheMu sync.Mutex

	composeDirMu sync.RWMutex
	composeDir   string
)

// SetComposeDir records the expanded compose folder from the loaded config,
// for paths that live under it (see GetUserAppsDir).
func SetComposeDir(dir string) {
	composeDirMu.Lock()
	composeDir = dir
	composeDirMu.Unlock()
}

// GetComposeDir returns the compose folder set by SetComposeDir, or "" before
// the first config load.
func GetComposeDir() string {
	composeDirMu.RLock()
	defer composeDirMu.RUnlock()
	return composeDir
}

// appTimestampCacheDir returns the folder holding one touch file per
// (app, template|vars) pair -- same convention as appenv's env_update
// markers (see internal/appenv/update.go's updateFileChanged): the file's
// own mtime *is* the cached value (set via os.Chtimes), so a cache hit is
// just an os.Stat, no read/parse needed. A sibling "_head_hash" file (whose
// *content*, not mtime, is the templates repo's HEAD hash) pins the whole
// folder to the repo state it was computed against; a mismatch means the
// templates repo moved (e.g. `ds2 -u`) and every touch file here is stale.
func appTimestampCacheDir() string {
	return filepath.Join(GetTimestampsDir(), "app_templates")
}

// varsCacheFileName builds the touch-file name for a specific var file's
// cached timestamp, following the same "append the filename to the
// existing marker name" convention appenv's env_update markers use (see
// updateFileChanged in internal/appenv/update.go) -- e.g. "immich.vars.env"
// or "immich.vars.env.app.immich-database". varFileName's own leading "."
// is trimmed first so this doesn't produce a confusing double dot.
func varsCacheFileName(appKey, varFileName string) string {
	return appKey + ".vars." + strings.TrimPrefix(varFileName, ".")
}

// getCachedAppTimestamps returns the cached timestamps for appKey (vars
// scoped to varFileName) if the on-disk cache is still current for
// headHash. Also handles invalidating a stale cache (wiping the folder) so
// callers don't need to.
func getCachedAppTimestamps(headHash, appKey, varFileName string) (templateUpdated, varsUpdated time.Time, ok bool) {
	appTimestampCacheMu.Lock()
	defer appTimestampCacheMu.Unlock()

	dir := appTimestampCacheDir()
	hashFile := filepath.Join(dir, "_head_hash")
	storedHash, err := os.ReadFile(hashFile)
	if err != nil || string(storedHash) != headHash {
		// Stale or never-populated -- wipe so old entries can't leak
		// through once a new one is written for the same appKey.
		_ = os.RemoveAll(dir)
		if mkErr := os.MkdirAll(dir, 0755); mkErr != nil {
			return time.Time{}, time.Time{}, false
		}
		_ = os.WriteFile(hashFile, []byte(headHash), 0644)
		return time.Time{}, time.Time{}, false
	}

	// Both must actually be present (or not requested, for varFileName) --
	// unlike a simple "either one is enough" check, this avoids a false
	// cache hit: the template entry can exist from an earlier call for a
	// *different* varFileName (same app, different tab), while this
	// specific varFileName's entry was never computed at all.
	templateInfo, tErr := os.Stat(filepath.Join(dir, appKey+".template"))
	if tErr != nil {
		return time.Time{}, time.Time{}, false
	}
	templateUpdated = templateInfo.ModTime()
	if varFileName == "" {
		return templateUpdated, time.Time{}, true
	}
	varsInfo, vErr := os.Stat(filepath.Join(dir, varsCacheFileName(appKey, varFileName)))
	if vErr != nil {
		return time.Time{}, time.Time{}, false
	}
	return templateUpdated, varsInfo.ModTime(), true
}

// setCachedAppTimestamps writes a touch file per non-zero timestamp,
// encoding the value as the file's mtime. Assumes the cache folder (and its
// _head_hash marker) is already current -- getCachedAppTimestamps always
// runs first and creates/wipes it as needed.
func setCachedAppTimestamps(appKey, varFileName string, templateUpdated, varsUpdated time.Time) {
	appTimestampCacheMu.Lock()
	defer appTimestampCacheMu.Unlock()

	dir := appTimestampCacheDir()
	touch := func(name string, when time.Time) {
		if when.IsZero() {
			return
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0644); err != nil {
			return
		}
		_ = os.Chtimes(path, when, when)
	}
	touch(appKey+".template", templateUpdated)
	if varFileName != "" {
		touch(varsCacheFileName(appKey, varFileName), varsUpdated)
	}
}

// GetConfigFilePath returns the absolute path to the dockstarter2.toml file.
// It places it in a subdirectory named after the application (e.g., ~/.config/dockstarter2/dockstarter2.toml).
func GetConfigFilePath() string {
	appName := strings.ToLower(version.ApplicationName)
	// Checked first so a test's override holds on macOS too.
	if ConfigHomeOverride != "" {
		return filepath.Join(ConfigHomeOverride, appName, constants.AppConfigFileName)
	}
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".config", appName, constants.AppConfigFileName)
	}
	return filepath.Join(xdg.ConfigHome, appName, constants.AppConfigFileName)
}

// GetTemplatesDir returns the absolute path to the DockSTARTer-Templates repository.
// It uses xdg.StateHome (e.g., %LOCALAPPDATA% on Windows) with a dockstarter subfolder (SHARED WITH BASH).
func GetTemplatesDir() string {
	if TemplatesDirOverride != "" {
		return TemplatesDirOverride
	}
	appName := constants.LegacyApplicationName
	return filepath.Join(xdg.StateHome, appName, "templates", "DockSTARTer-Templates")
}

// GetTintedThemingSchemesDir returns the absolute path to a local clone of
// the tinted-theming/schemes repo (github.com/tinted-theming/schemes),
// used by --tint's "repo:" reference (and its default) to resolve a scheme
// name to its YAML file without a network round-trip on every call.
func GetTintedThemingSchemesDir() string {
	return filepath.Join(GetStateDir(), "tinted-theming-schemes")
}

// GetTemplatesEnvFile returns the absolute path to the global .env template
// at the DockSTARTer-Templates repo root -- fetched/cached the same way as
// every per-app template file, so DS1 and DS2 read the exact same file.
func GetTemplatesEnvFile() string {
	return filepath.Join(GetTemplatesDir(), ".env")
}

// GetLegacyStateDir returns the state folder for the legacy DockSTARTer
// install -- the parent of GetTemplatesDir(), which is shared with that
// install, so it shouldn't be removed while it's still present.
func GetLegacyStateDir() string {
	return filepath.Join(xdg.StateHome, constants.LegacyApplicationName)
}

// GetLegacyConfigDir returns the config folder for the legacy DockSTARTer
// install (holding dockstarter.toml) -- never touched by DS2, only
// referenced for display when reporting what's being left alone.
func GetLegacyConfigDir() string {
	return filepath.Join(xdg.ConfigHome, constants.LegacyApplicationName)
}

// InvalidateTemplatesVersionCache forces the next GetTemplatesVersion call to
// re-read the repository instead of returning a cached value up to 60
// seconds stale. Callers that just changed the templates repo's HEAD (e.g.
// after applying an update) must call this, or the immediately-following
// "updated to X" display can show the pre-update version.
func InvalidateTemplatesVersionCache() {
	versionCacheMu.Lock()
	lastTmplCheck = time.Time{}
	versionCacheMu.Unlock()
}

// GetTemplatesVersion returns the version of the templates in use: their tag,
// or "<branch> commit <hash>" without one.
func GetTemplatesVersion() string {
	versionCacheMu.RLock()
	if time.Since(lastTmplCheck) < 60*time.Second {
		v := lastTmplVer
		versionCacheMu.RUnlock()
		return v
	}
	versionCacheMu.RUnlock()

	repo, err := git.PlainOpen(GetTemplatesDir())
	if err != nil {
		return "Unknown Version"
	}
	head, err := repo.Head()
	if err != nil {
		return "Unknown Version"
	}
	result := NewestTagAt(TagCommits(repo), head.Hash())
	if result == "" {
		branch := "HEAD"
		if head.Name().IsBranch() {
			branch = head.Name().Short()
		}
		result = fmt.Sprintf("%s commit %s", branch, head.Hash().String()[:7])
	}

	versionCacheMu.Lock()
	lastTmplVer = result
	lastTmplCheck = time.Now()
	versionCacheMu.Unlock()
	return result
}

// TagCommits returns the commit each of repo's tags points at, by tag name.
func TagCommits(repo *git.Repository) map[string]plumbing.Hash {
	commits := make(map[string]plumbing.Hash)
	tags, err := repo.Tags()
	if err != nil {
		return commits
	}
	_ = tags.ForEach(func(ref *plumbing.Reference) error {
		hash := ref.Hash()
		if annotated, err := repo.TagObject(hash); err == nil {
			hash = annotated.Target
		}
		commits[ref.Name().Short()] = hash
		return nil
	})
	return commits
}

// NewestTagAt returns the newest of tags (see TagCommits) that points at
// commit, "" when none does.
func NewestTagAt(tags map[string]plumbing.Hash, commit plumbing.Hash) string {
	newest := ""
	for name, hash := range tags {
		if hash == commit && (newest == "" || version.Compare(name, newest) > 0) {
			newest = name
		}
	}
	return newest
}

// GetAppTemplateTimestamps returns the time of the last commit that changed something in
// an app's template folder, and of the last that changed one of its files: varFileSuffix,
// as AppInstanceFile takes it (".env.app.*"). Zero for what isn't there, or without a git
// checkout.
//
// It follows the first parents, comparing the folder's and the file's hashes. go-git's Log
// with a PathFilter makes a diff of every commit, which takes minutes.
func GetAppTemplateTimestamps(baseAppName, varFileSuffix string) (templateUpdated, varsUpdated time.Time) {
	r, err := git.PlainOpen(GetTemplatesDir())
	if err != nil {
		return
	}
	head, err := r.Head()
	if err != nil {
		return
	}
	headHash := head.Hash().String()
	appKey := strings.ToLower(baseAppName)
	varFileName := strings.ReplaceAll(varFileSuffix, "*", appKey)

	if tmpl, vars, ok := getCachedAppTimestamps(headHash, appKey, varFileName); ok {
		return tmpl, vars
	}
	defer func() {
		setCachedAppTimestamps(appKey, varFileName, templateUpdated, varsUpdated)
	}()

	headCommit, err := r.CommitObject(head.Hash())
	if err != nil {
		return
	}

	appDirPath := constants.TemplatesDirName + "/" + appKey

	var foundTemplate, foundVars bool
	commit := headCommit
	prevSnap := appTemplateSnapshot(r, commit, appDirPath, varFileName)
	if !prevSnap.exists {
		// App has no template folder at HEAD -- nothing to report.
		return
	}
	for {
		var parent *object.Commit
		if commit.NumParents() > 0 {
			parent, err = commit.Parent(0)
		}
		var curSnap appDirSnapshot
		if parent != nil && err == nil {
			curSnap = appTemplateSnapshot(r, parent, appDirPath, varFileName)
		}
		// curSnap zero value (exists=false) correctly signals "changed" if
		// there's no parent (root commit) or the folder didn't exist yet.
		if !foundTemplate && curSnap.wholeHash != prevSnap.wholeHash {
			templateUpdated = commit.Author.When.Local()
			foundTemplate = true
		}
		if !foundVars && curSnap.varHash != prevSnap.varHash {
			varsUpdated = commit.Author.When.Local()
			foundVars = true
		}
		if foundTemplate && foundVars {
			return
		}
		if parent == nil {
			return
		}
		commit, prevSnap = parent, curSnap
	}
}

// appDirSnapshot captures an app's template folder contents at one commit,
// cheaply enough to compare across commits without diffing file contents.
type appDirSnapshot struct {
	exists    bool
	wholeHash plumbing.Hash // the subtree's own hash -- changes if anything under it changes
	varHash   plumbing.Hash // the one matching var file's own blob hash (zero if absent/not requested)
}

// appTemplateSnapshot resolves appDirPath (e.g. ".apps/audiobookshelf") within
// commit's tree. Returns the zero value (exists=false) if the path doesn't
// exist at this commit. varFileName, if non-empty, is the exact entry name
// (within appDirPath) to also capture the blob hash of, for vars-only
// comparison; "" means "don't track any specific var file".
func appTemplateSnapshot(r *git.Repository, commit *object.Commit, appDirPath, varFileName string) appDirSnapshot {
	tree, err := commit.Tree()
	if err != nil {
		return appDirSnapshot{}
	}
	entry, err := tree.FindEntry(appDirPath)
	if err != nil {
		return appDirSnapshot{}
	}
	subtree, err := r.TreeObject(entry.Hash)
	if err != nil {
		// Path exists but isn't resolvable as a tree -- treat as opaque,
		// still comparable via its own hash for the "whole" signature.
		return appDirSnapshot{exists: true, wholeHash: entry.Hash}
	}

	snap := appDirSnapshot{exists: true, wholeHash: entry.Hash}
	if varFileName != "" {
		for _, e := range subtree.Entries {
			if e.Name == varFileName {
				snap.varHash = e.Hash
				break
			}
		}
	}
	return snap
}

// GetCacheDir returns the absolute path to the dockstarter2 cache directory.
func GetCacheDir() string {
	if CacheDirOverride != "" {
		return CacheDirOverride
	}
	appName := strings.ToLower(version.ApplicationName)
	return filepath.Join(xdg.CacheHome, appName)
}

// GetConfigDir returns the absolute path to the dockstarter2 configuration directory.
func GetConfigDir() string {
	return filepath.Dir(GetConfigFilePath())
}

// GetThemesDir returns the absolute path to the user themes directory,
// under the config dir's user-content folder (see constants.UserDirName).
func GetThemesDir() string {
	return filepath.Join(GetConfigDir(), constants.UserDirName, constants.ThemesDirName)
}

// GetTintsDir returns the absolute path to the user ANSI palette tint
// (tinted-theming base16/base24 scheme YAML) directory, under the
// user-content folder alongside GetThemesDir. A scheme file dropped here is
// selectable by bare name from ansi_palette.<connType>.tint, the same way
// GetThemesDir's files are selectable via "user:<name>" for ui.theme -- see
// resolveTintData.
func GetTintsDir() string {
	return filepath.Join(GetConfigDir(), constants.UserDirName, constants.TintsDirName)
}

// GetUserAppsDir returns the absolute path to the user app templates
// directory, under the compose folder's user-content folder. Lets a user add
// an app template DS2 doesn't ship, or locally override a built-in one,
// without editing the cloned DockSTARTer-Templates repo directly (see
// internal/appenv/user_templates.go). Before the first config load it falls
// back to GetLegacyUserAppsDir.
func GetUserAppsDir() string {
	dir := GetComposeDir()
	if dir == "" {
		return GetLegacyUserAppsDir()
	}
	return filepath.Join(dir, constants.UserDirName, constants.AppsDirName)
}

// GetLegacyUserAppsDir returns the user app templates folder's location
// under the config dir, kept only so startup can migrate it into the
// compose folder (see GetUserAppsDir).
func GetLegacyUserAppsDir() string {
	return filepath.Join(GetConfigDir(), constants.UserDirName, constants.AppsDirName)
}

// GetLegacyThemesDir returns the pre-user-folder location of the themes
// directory (directly under the config dir, no "user" subfolder) -- kept
// only so callers can detect and migrate an install that predates
// GetThemesDir's move into constants.UserDirName.
func GetLegacyThemesDir() string {
	return filepath.Join(GetConfigDir(), constants.ThemesDirName)
}

// GetStateDir returns the absolute path to the dockstarter2 state directory.
func GetStateDir() string {
	if StateHomeOverride != "" {
		return StateHomeOverride
	}
	appName := strings.ToLower(version.ApplicationName)
	return filepath.Join(xdg.StateHome, appName)
}

// GetLocksDir returns the absolute path to the dockstarter2 locks directory.
func GetLocksDir() string {
	return filepath.Join(GetStateDir(), "locks")
}

// GetInstancesDir returns the absolute path to the dockstarter2 instances directory.
func GetInstancesDir() string {
	return filepath.Join(GetStateDir(), constants.InstancesDirName)
}

// GetTimestampsDir returns the absolute path to the dockstarter2 timestamps directory.
func GetTimestampsDir() string {
	return filepath.Join(GetStateDir(), constants.TimestampsDirName)
}

// GetActiveThemeFile returns the path to the copy of the theme used last, which takes
// the place of one that can't be read any more (see theme.Load).
func GetActiveThemeFile() string {
	return filepath.Join(GetStateDir(), "theme.ds2theme")
}

// GetInstanceDir returns the absolute path to the folder for a specific app instance.
func GetInstanceDir(appName string) string {
	return filepath.Join(GetInstancesDir(), appName)
}

// ResetNeeds deletes the timestamps directory, mirroring reset_needs.sh.
func ResetNeeds() error {
	timestampDir := GetTimestampsDir()
	if _, err := os.Stat(timestampDir); err == nil {
		return os.RemoveAll(timestampDir)
	}
	return nil
}

// legacyFolders returns where DockSTARTer (DS1) can be: the folder of its script, which
// the "ds" command is a link to, then the usual places. Not all of them exist, and
// ~/.docker also is where the Docker client has its settings.
func legacyFolders() []string {
	var folders []string
	if ds, err := exec.LookPath("ds"); err == nil {
		if file, err := filepath.EvalSymlinks(ds); err == nil && filepath.Base(file) == legacyScript {
			folders = append(folders, filepath.Dir(file))
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		folders = append(folders, filepath.Join(home, ".dockstarter"), filepath.Join(home, ".docker"))
	}
	return folders
}

// legacyScript is the name of DockSTARTer's (DS1) script in its folder.
const legacyScript = "main.sh"

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// IsLegacyInstalled reports whether DockSTARTer (DS1) is installed.
func IsLegacyInstalled() bool {
	return slices.ContainsFunc(legacyFolders(), func(folder string) bool {
		return exists(filepath.Join(folder, legacyScript))
	})
}

// GetBashScriptFolder returns the folder that DockSTARTer (DS1) is installed in. Without
// its script, that's one that still has a compose folder, which stays when it's
// uninstalled, or else one that's there. It's "" without any.
func GetBashScriptFolder() string {
	folders := legacyFolders()
	for _, content := range []string{legacyScript, "compose", "."} {
		for _, folder := range folders {
			if exists(filepath.Join(folder, content)) {
				return folder
			}
		}
	}
	return ""
}

// GetLegacyIniPaths returns a slice of potential paths for legacy .ini configuration files.
func GetLegacyIniPaths() []string {
	var paths []string

	// 1. Check XDG Config Home (Modern nested first, then older root)
	paths = append(paths, filepath.Join(xdg.ConfigHome, "dockstarter", "dockstarter.ini"))
	paths = append(paths, filepath.Join(xdg.ConfigHome, "dockstarter.ini"))

	// 2. Check Legacy Script Folder locations
	if bashFolder := GetBashScriptFolder(); bashFolder != "" {
		paths = append(paths, filepath.Join(bashFolder, "dockstarter.ini"))
		paths = append(paths, filepath.Join(bashFolder, "menu.ini"))
	}

	// Return only paths that actually exist
	var existing []string
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			existing = append(existing, p)
		}
	}

	return existing
}

// ResolvePath resolves legacy variables like ${ScriptFolder}, ${HOME}, and ${XDG_CONFIG_HOME}.
func ResolvePath(path string) string {
	bashFolder := GetBashScriptFolder()
	if bashFolder == "" {
		bashFolder = xdg.ConfigHome
	}
	home, _ := os.UserHomeDir()

	r := strings.NewReplacer(
		"${ScriptFolder}", bashFolder,
		"${HOME}", home,
		"${XDG_CONFIG_HOME}", xdg.ConfigHome,
	)
	return r.Replace(path)
}

// DetectComposeFolderResult holds the results of the compose folder detection.
type DetectComposeFolderResult struct {
	LegacyPath    string
	CurrentPath   string
	LegacyExists  bool
	CurrentExists bool
}

// DetectComposeFolder replicates the detection logic from config_create.sh.
func DetectComposeFolder(currentConfiguredPath string) DetectComposeFolderResult {
	res := DetectComposeFolderResult{}

	// 1. Resolve Legacy Path (${ScriptFolder}/compose)
	res.LegacyPath = ResolvePath("${ScriptFolder}/compose")
	if res.LegacyPath != "" {
		if info, err := os.Stat(res.LegacyPath); err == nil && info.IsDir() {
			// A folder exists, now check if it's not empty (matches bash folder_is_empty)
			if entries, err := os.ReadDir(res.LegacyPath); err == nil && len(entries) > 0 {
				res.LegacyExists = true
			}
		}
	}

	// 2. Resolve Current Configured Path (e.g. from TOML)
	res.CurrentPath = ResolvePath(currentConfiguredPath)
	if res.CurrentPath != "" {
		if info, err := os.Stat(res.CurrentPath); err == nil && info.IsDir() {
			if entries, err := os.ReadDir(res.CurrentPath); err == nil && len(entries) > 0 {
				res.CurrentExists = true
			}
		}
	}

	return res
}

// DetectLegacyTemplatesInScriptFolder reports whether app templates are still
// stored inside the DS1 script folder itself, rather than their own separate
// templates location -- the layout used by very old DS1 installs, before
// templates moved into their own repo. Signaled by a ".apps" folder directly
// in scriptFolder or in scriptFolder/compose.
func DetectLegacyTemplatesInScriptFolder(scriptFolder string) bool {
	if scriptFolder == "" {
		return false
	}
	for _, candidate := range []string{
		filepath.Join(scriptFolder, ".apps"),
		filepath.Join(scriptFolder, "compose", ".apps"),
	} {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}
