package update

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/go-git/go-git/v5"
	gitConfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/dockercheck"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/version"
)

// CheckCurrentStatus verifies if the current channel still exists on GitHub.
func CheckCurrentStatus(ctx context.Context) error {
	requestedVersion := GetCurrentChannel()

	// This is a simplified check that just ensures we can reach GitHub
	// and verifies the current version is still conceptually valid for the channel.
	if requestedVersion == "dev" {
		// Log a warning if 'dev' is used, as it might no longer exist in some contexts
		msg := []string{
			fmt.Sprintf("{{|ApplicationName|}}%s{{[-]}} channel '{{|Branch|}}%s{{[-]}}' appears to no longer exist.", version.ApplicationName, requestedVersion),
			fmt.Sprintf("{{|ApplicationName|}}%s{{[-]}} is currently on version '%s'.", version.ApplicationName, AppVersionLink(version.Version)),
			fmt.Sprintf("Run '{{|UserCommand|}}%s -u main{{[-]}}' to update to the latest stable release.", version.CommandName),
		}
		logger.Warn(ctx, msg)
	}

	return nil
}

// CheckAppUpdate checks for an application update and updates the
// AppUpdateAvailable/LatestAppVersion/AppUpdateCheckError globals.
func CheckAppUpdate(ctx context.Context) (updateAvailable bool) {
	updateAvailable, ver, hadError := checkAppUpdate(ctx)
	AppUpdateAvailable = updateAvailable
	LatestAppVersion = ver
	AppUpdateCheckError = hadError
	return updateAvailable
}

// CheckTmplUpdate checks for a templates update and updates the
// TmplUpdateAvailable/LatestTmplVersion/TmplUpdateCheckError globals.
func CheckTmplUpdate(ctx context.Context) (updateAvailable bool) {
	updateAvailable, ver, hadError := checkTmplUpdate(ctx)
	TmplUpdateAvailable = updateAvailable
	LatestTmplVersion = ver
	TmplUpdateCheckError = hadError
	return updateAvailable
}

const updateCheckCacheFile = "update_check"
const updateCheckCacheDuration = 15 * time.Minute

func updateCheckTimestampPath() string {
	return filepath.Join(paths.GetTimestampsDir(), updateCheckCacheFile)
}

// updateCheckFresh returns true if the update check timestamp is less than
// updateCheckCacheDuration old, meaning we can skip the network check.
func updateCheckFresh() bool {
	info, err := os.Stat(updateCheckTimestampPath())
	return err == nil && time.Since(info.ModTime()) < updateCheckCacheDuration
}

// touchUpdateCheckTimestamp updates the mtime of the update check timestamp
// file to now, creating it if it doesn't exist.
func touchUpdateCheckTimestamp() {
	_ = os.MkdirAll(paths.GetTimestampsDir(), 0755)
	path := updateCheckTimestampPath()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		_ = os.WriteFile(path, []byte{}, 0644)
	} else {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
}

// CheckUpdatesIfDue runs CheckAppUpdate/CheckTmplUpdate only if the shared
// updateCheckCacheDuration cache has expired, touching the shared timestamp
// on completion so this and CheckUpdates never both fire within the window.
// Reports whether a check actually ran. Callers that already hold onto the
// pre-call AppUpdateAvailable/TmplUpdateAvailable values can diff them
// against the post-call globals to detect a state change worth acting on.
func CheckUpdatesIfDue(ctx context.Context) (ran bool) {
	if updateCheckFresh() {
		return false
	}
	CheckAppUpdate(ctx)
	CheckTmplUpdate(ctx)
	touchUpdateCheckTimestamp()
	return true
}

// CheckUpdates performs a startup update check and notifies the user if updates
// are available. Skipped if the check was performed within
// updateCheckCacheDuration, unless --force is set.
func CheckUpdates(ctx context.Context) {
	if !console.ForceFor(ctx) && updateCheckFresh() {
		return
	}

	// Create a timeout context for the update check (3 seconds max)
	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	// Run update checks synchronously (before user command executes).
	CheckAppUpdate(checkCtx)
	CheckTmplUpdate(checkCtx)

	if AppUpdateCheckError && TmplUpdateCheckError {
		logger.Warn(ctx, "Failed to check for updates (network timeout or error).")
		return
	}

	touchUpdateCheckTimestamp()

	if AppUpdateCheckError {
		logger.Warn(ctx, fmt.Sprintf("Failed to check for {{|ApplicationName|}}%s{{[-]}} updates (network timeout or error).", version.ApplicationName))
	} else if AppUpdateAvailable {
		logger.Warn(ctx, []string{
			GetAppVersionDisplay(),
			fmt.Sprintf("An update to {{|ApplicationName|}}%s{{[-]}} is available.", version.ApplicationName),
			fmt.Sprintf("Run '{{|UserCommand|}}%s -u{{[-]}}' to update to version '%s'.", version.CommandName, AppVersionLink(LatestAppVersion)),
		})
	} else {
		logger.Info(ctx, GetAppVersionDisplay())
	}
	if TmplUpdateCheckError {
		logger.Warn(ctx, "Failed to check for {{|ApplicationName|}}DockSTARTer-Templates{{[-]}} updates (network timeout or error).")
	} else if TmplUpdateAvailable {
		logger.Warn(ctx, []string{
			GetTmplVersionDisplay(),
			fmt.Sprintf("An update to {{|ApplicationName|}}%s{{[-]}} is available.", "DockSTARTer-Templates"),
			fmt.Sprintf("Run '{{|UserCommand|}}%s -u{{[-]}}' to update to version '%s'.", version.CommandName, TmplVersionLinkForRepo(LatestTmplVersion, CurrentTemplatesRepoSlug())),
		})
	} else {
		logger.Info(ctx, GetTmplVersionDisplay())
	}
	logger.Info(ctx, GetComposeSdkVersionDisplay())
}

// versionTag wraps a version string in a semstyle Version hyperlink tag pointing at the
// given URL. Used so version numbers in CLI/log output are clickable links to their source.
// An empty url renders the version as plain styled text with no link.
func versionTag(ver, url string) string {
	return console.FormatLink("Version", ver, url)
}

// AppVersionLink wraps a DockSTARTer2 version string as a link to its GitHub release tag.
func AppVersionLink(ver string) string {
	return versionTag(ver, "https://github.com/"+defaultAppRepo+"/releases/tag/"+ver)
}

// AppVersionLinkForRepo is AppVersionLink, but for a version being fetched
// from repoSlug (see ParseRepoAndRef) rather than the canonical DockSTARTer2
// repo: the link points at repoSlug's own release page, and the display
// text is prefixed (see repoDisplayPrefix) so a fork version never looks
// identical to an official one. Falls back to AppVersionLink for an empty
// or default repoSlug.
func AppVersionLinkForRepo(ver, repoSlug string) string {
	if repoSlug == "" || repoSlug == defaultAppRepo {
		return AppVersionLink(ver)
	}
	display := repoDisplayPrefix(repoSlug, appRepoName) + ver
	return versionTag(display, "https://github.com/"+repoSlug+"/releases/tag/"+ver)
}

// TmplVersionLink wraps a DockSTARTer-Templates version string as a link to its source on
// GitHub. Tagged versions link to the release tag; the "branch commit hash" fallback form
// links to that commit.
func TmplVersionLink(ver string) string {
	if _, hash, ok := strings.Cut(ver, " commit "); ok {
		return versionTag(ver, "https://github.com/"+defaultTemplatesRepo+"/commit/"+hash)
	}
	if ver == "" || ver == "Unknown Version" {
		return versionTag(ver, "")
	}
	return versionTag(ver, "https://github.com/"+defaultTemplatesRepo+"/releases/tag/"+ver)
}

// TmplVersionLinkForRepo is TmplVersionLink, but for a version fetched from
// repoSlug (see ParseRepoAndRef) rather than the canonical
// DockSTARTer-Templates repo: links point at repoSlug's own commit/release
// page, and the display text is prefixed (see repoDisplayPrefix) so a fork
// version never looks identical to an official one. Falls back to
// TmplVersionLink for an empty or default repoSlug.
func TmplVersionLinkForRepo(ver, repoSlug string) string {
	if repoSlug == "" || repoSlug == defaultTemplatesRepo {
		return TmplVersionLink(ver)
	}
	display := repoDisplayPrefix(repoSlug, templatesRepoName) + ver
	if _, hash, ok := strings.Cut(ver, " commit "); ok {
		return versionTag(display, "https://github.com/"+repoSlug+"/commit/"+hash)
	}
	if ver == "" || ver == "Unknown Version" {
		return versionTag(display, "")
	}
	return versionTag(display, "https://github.com/"+repoSlug+"/releases/tag/"+ver)
}

// ComposeSdkVersionLink wraps a Docker Compose SDK version string as a link to its GitHub tag.
func ComposeSdkVersionLink(ver string) string {
	if ver == "" || ver == "unknown" {
		return versionTag(ver, "")
	}
	return versionTag(ver, "https://github.com/docker/compose/releases/tag/"+ver)
}

// branchTag wraps a branch/channel name in a semstyle Branch hyperlink tag pointing at the
// given URL. An empty url renders the name as plain styled text with no link.
func branchTag(name, url string) string {
	return console.FormatLink("Branch", name, url)
}

// AppBranchLink wraps a DockSTARTer2 channel name as a link to the matching branch on GitHub.
// The release workflow names channel branches to match the channel (e.g. "Prerelease"),
// except "stable", which is released from "main".
func AppBranchLink(name string) string {
	branch := name
	if branch == "stable" {
		branch = "main"
	}
	return branchTag(name, "https://github.com/"+defaultAppRepo+"/tree/"+branch)
}

// AppBranchLinkForRepo is AppBranchLink, but for a channel being checked
// against repoSlug (see ParseRepoAndRef) rather than the canonical
// DockSTARTer2 repo: the link points at repoSlug's own branch, and the
// display text is prefixed (see repoDisplayPrefix) so a fork channel never
// looks identical to an official one. Falls back to AppBranchLink for an
// empty or default repoSlug. Assumes the fork mirrors the official repo's
// "stable" channel is released from "main" convention (a reasonable
// assumption for a repo that's an actual fork, including its release
// workflow, but not guaranteed for an unrelated repo reusing this feature).
func AppBranchLinkForRepo(name, repoSlug string) string {
	if repoSlug == "" || repoSlug == defaultAppRepo {
		return AppBranchLink(name)
	}
	branch := name
	if branch == "stable" {
		branch = "main"
	}
	display := repoDisplayPrefix(repoSlug, appRepoName) + name
	return branchTag(display, "https://github.com/"+repoSlug+"/tree/"+branch)
}

// TmplBranchLink wraps a DockSTARTer-Templates branch name as a link to that branch on GitHub.
func TmplBranchLink(name string) string {
	return branchTag(name, "https://github.com/"+defaultTemplatesRepo+"/tree/"+name)
}

// TmplBranchLinkForRepo is TmplBranchLink, but for a branch tracked from
// repoSlug (see ParseRepoAndRef) rather than the canonical
// DockSTARTer-Templates repo: the link points at repoSlug's own branch, and
// the display text is prefixed (see repoDisplayPrefix) so a fork branch
// never looks identical to an official one. Falls back to TmplBranchLink
// for an empty or default repoSlug.
func TmplBranchLinkForRepo(name, repoSlug string) string {
	if repoSlug == "" || repoSlug == defaultTemplatesRepo {
		return TmplBranchLink(name)
	}
	display := repoDisplayPrefix(repoSlug, templatesRepoName) + name
	return branchTag(display, "https://github.com/"+repoSlug+"/tree/"+name)
}

// GetAppVersionDisplay returns a formatted version string for the application,
// optionally including an update indicator.
func GetAppVersionDisplay() string {
	return fmt.Sprintf("{{|ApplicationName|}}%s{{[-]}} [%s]", version.ApplicationName, AppVersionLink(version.Version))
}

// GetTmplVersionDisplay returns a formatted version string for the templates,
// optionally including an update indicator.
func GetTmplVersionDisplay() string {
	return fmt.Sprintf("{{|ApplicationName|}}DockSTARTer-Templates{{[-]}} [%s]", TmplVersionLinkForRepo(paths.GetTemplatesVersion(), CurrentTemplatesRepoSlug()))
}

// GetComposeSdkVersionDisplay returns a formatted version string for the Docker Compose SDK.
func GetComposeSdkVersionDisplay() string {
	return fmt.Sprintf("{{|ApplicationName|}}Docker Compose SDK{{[-]}} [%s]", ComposeSdkVersionLink(version.GetComposeSdkVersion()))
}

// GetDockerDaemonVersionDisplay returns a formatted version string for the
// Docker daemon DS2 talks to. Uses the startup probe's cached result when
// available, probing fresh otherwise (e.g. when the startup check was
// skipped this invocation). The daemon is the one piece DS2 doesn't ship,
// hence the "external dependency" label.
func GetDockerDaemonVersionDisplay(ctx context.Context) string {
	return formatDockerDaemonVersion(dockerStatus(ctx))
}

// GetDockerAPIVersionDisplay returns a formatted version string for the
// Docker daemon's API version, shown alongside GetDockerDaemonVersionDisplay.
// Normally this is just the daemon's max API version. If the client
// negotiated down to something lower (e.g. DOCKER_API_VERSION pinning an
// older version), shows both as [max/negotiated], the negotiated value in
// Error style to flag it's not using the daemon's full capability.
func GetDockerAPIVersionDisplay(ctx context.Context) string {
	return formatDockerAPIVersion(dockerStatus(ctx))
}

func formatDockerDaemonVersion(st dockercheck.Status) string {
	if !st.Reachable || st.ServerVersion == "" {
		notDetected := console.FormatLink("Error", "not detected", dockercheck.SetupURL)
		return fmt.Sprintf("{{|ApplicationName|}}Docker Engine{{[-]}} [%s] (external dependency)", notDetected)
	}
	ver := versionTag("v"+st.ServerVersion, "https://github.com/moby/moby/releases/tag/docker-v"+st.ServerVersion)
	return fmt.Sprintf("{{|ApplicationName|}}Docker Engine{{[-]}} [%s] (external dependency)", ver)
}

func formatDockerAPIVersion(st dockercheck.Status) string {
	if !st.Reachable || st.APIVersion == "" {
		notDetected := console.FormatLink("Error", "not detected", dockercheck.SetupURL)
		return fmt.Sprintf("{{|ApplicationName|}}Docker API{{[-]}} [%s] (external dependency)", notDetected)
	}
	maxVer := versionTag("v"+st.APIVersion, "https://docs.docker.com/reference/api/engine/version/v"+st.APIVersion+"/")
	if st.NegotiatedAPIVersion == "" || st.NegotiatedAPIVersion == st.APIVersion {
		return fmt.Sprintf("{{|ApplicationName|}}Docker API{{[-]}} [%s] (external dependency)", maxVer)
	}
	negotiated := console.FormatLink("Error", "v"+st.NegotiatedAPIVersion, "https://docs.docker.com/reference/api/engine/version/v"+st.NegotiatedAPIVersion+"/")
	return fmt.Sprintf("{{|ApplicationName|}}Docker API{{[-]}} [%s/%s {{|Error|}}negotiated{{[-]}}] (external dependency)", maxVer, negotiated)
}

// fatalSystemInfo builds the extra diagnostic lines (Compose SDK, Docker
// Engine, Docker API) appended to logger's fatal-crash system info. The
// Docker lines use only the startup probe's cached status (dockercheck.Last)
// -- never a fresh probe -- since a fatal handler must not block on a
// network/socket call while the process is already crashing; if no check
// has run yet, those lines are simply omitted rather than shown as
// misleadingly "not detected".
func fatalSystemInfo() []string {
	lines := []string{GetComposeSdkVersionDisplay()}
	if st := dockercheck.Last(); st != nil {
		lines = append(lines, formatDockerDaemonVersion(*st), formatDockerAPIVersion(*st))
	}
	return lines
}

// fatalPathsInfo builds the extra path lines (the user's compose/config app
// folders) appended to logger's fatal-crash Paths section. Loading the
// config here is just a local TOML read, safe for a fatal handler.
func fatalPathsInfo() []string {
	conf := config.LoadAppConfig()
	return []string{
		fmt.Sprintf("%-21s %s", "App Config Folder:", console.FormatFolderPath(conf.ConfigDir)),
		fmt.Sprintf("%-21s %s", "Compose Folder:", console.FormatFolderPath(conf.ComposeDir)),
	}
}

func init() {
	logger.ExtraSystemInfo = fatalSystemInfo
	logger.ExtraPathsInfo = fatalPathsInfo
	logger.CurrentTemplatesRepoSlug = CurrentTemplatesRepoSlug
}

// dockerStatus always re-probes (and re-caches via StartupCheck), backing
// the -V version display -- a one-shot user-initiated command, not a hot
// loop, so a live check is cheap. This keeps reachability and version
// current even on a long-running --server-daemon, where Docker may not have
// been up at startup, or may have been updated since.
func dockerStatus(ctx context.Context) dockercheck.Status {
	return dockercheck.StartupCheck(ctx)
}

// maxChannelTagFallbacks bounds how many recent tags checkAppUpdate will try
// before giving up (a freshly pushed tag can briefly have no release yet).
const maxChannelTagFallbacks = 3

func checkAppUpdate(ctx context.Context) (updateAvailable bool, ver string, hadError bool) {
	channel := GetCurrentChannel()

	// Quick check using git ls-remote to see if tags for this channel exist.
	// This avoids hitting the GitHub releases API unnecessarily.
	channelTags, err := channelTagsDescending(channel, defaultAppRepo)
	if err != nil {
		return false, "", true
	}
	if len(channelTags) == 0 {
		return false, "", false
	}

	// Try newest tag first, falling back to older tags with a published
	// release. Uses a HEAD request against the release asset's direct
	// download URL (assetExistsForTag) rather than go-selfupdate's
	// DetectVersion, so this check never touches the GitHub REST API at
	// all -- only SelfUpdate, when an update is actually applied, does.
	attempts := len(channelTags)
	if attempts > maxChannelTagFallbacks {
		attempts = maxChannelTagFallbacks
	}
	for _, tag := range channelTags[:attempts] {
		if !assetExistsForTag(ctx, tag, defaultAppRepo) {
			continue
		}
		if compareVersions(tag, version.Version) > 0 {
			return true, tag, false
		}
		return false, version.Version, false
	}

	return false, "", true
}

// assetExistsForTag reports whether the release asset for this platform
// exists for the given tag, via a HEAD request against its direct download
// URL -- github.com's release-download path isn't subject to the REST API's
// rate limits, unlike go-selfupdate's DetectVersion. Asset name must match
// .goreleaser.yaml's archive name_template
// ({{.ProjectName}}_{{.Version}}_{{.Os}}_{{.Arch}}.tar.gz).
func assetExistsForTag(ctx context.Context, tag, repoSlug string) bool {
	assetVersion := strings.TrimPrefix(tag, "v")
	assetName := fmt.Sprintf("ds2_%s_%s_%s.tar.gz", assetVersion, runtime.GOOS, runtime.GOARCH)
	url := fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", repoSlug, tag, assetName)

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, url, nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func checkTmplUpdate(_ context.Context) (updateAvailable bool, ver string, hadError bool) {
	templatesDir := paths.GetTemplatesDir()
	if _, err := os.Stat(templatesDir); os.IsNotExist(err) {
		return false, "", false // Not an error - just no templates dir yet
	}

	repo, err := git.PlainOpen(templatesDir)
	if err != nil {
		return false, "", false // Not an error - just no git repo yet
	}

	head, err := repo.Head()
	if err != nil {
		return false, "", false // Repo issue, not network error
	}

	// Determine which remote branch to compare against (stay on current branch)
	currentBranch := "main"
	if head.Name().IsBranch() {
		currentBranch = head.Name().Short()
	}

	// Compare against whatever remote this branch actually tracks (set by a
	// prior explicit "owner/repo@branch" update, see ApplyTemplatesUpdate),
	// not always origin -- otherwise a fork-tracking install would either
	// nag about a nonexistent "update" back to the official repo, or miss
	// real updates actually available on the fork.
	remoteName := "origin"
	if tracked, _, ok := trackedRemoteFor(repo, currentBranch); ok {
		remoteName = tracked
	}

	// remoteBranchUnchanged does a cheap ref listing (git ls-remote, not a
	// fetch -- no objects downloaded) and skips the real fetch below when the
	// remote branch tip's hash matches what the last real fetch already
	// cached in refs/remotes/<remoteName>/<branch>, since that's the only ref
	// resolveTemplatesTarget's reachable-tag search can walk from.
	if unchanged, err := remoteBranchUnchanged(repo, currentBranch, remoteName); err == nil && unchanged {
		return false, paths.GetTemplatesVersion(), false
	}

	// Fetch updates with timeout
	fetchCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err = repo.FetchContext(fetchCtx, &git.FetchOptions{
		RemoteName: remoteName,
		Tags:       git.AllTags,
	})
	if err != nil && err != git.NoErrAlreadyUpToDate {
		// Timeout or network error - this IS an error
		return false, "", true
	}

	// resolveTemplatesTarget applies the same main-means-latest-reachable-tag
	// policy as the real update flow in update_templates.go, so this
	// indicator never disagrees with it.
	remoteHead, _, err := resolveTemplatesTarget(repo, head, currentBranch, currentBranch, remoteName)
	if err != nil {
		return false, "", false // Remote branch not found — not an error
	}

	if head.Hash() != remoteHead.Hash() {
		return true, templatesRefDisplay(repo, currentBranch, remoteHead), false
	}

	return false, paths.GetTemplatesVersion(), false
}

// remoteBranchUnchanged reports whether remoteName/branch's tip AND its tag
// set on the remote still match local state, via a single git ls-remote-equivalent
// ref listing (no objects downloaded, unlike FetchContext). Checking tags too
// (not just the branch tip) matters because a release can add a new tag
// pointing at a commit that's already the local tip -- e.g. re-releasing
// unchanged content -- which a branch-hash-only comparison would miss
// entirely. A cache miss (ref doesn't exist locally yet) or list error is
// reported as changed/unknown so the caller falls through to a real fetch.
func remoteBranchUnchanged(repo *git.Repository, branch, remoteName string) (bool, error) {
	cachedBranch, err := repo.Reference(plumbing.ReferenceName("refs/remotes/"+remoteName+"/"+branch), true)
	if err != nil {
		return false, err
	}

	remoteURLs, err := remoteURLsFor(repo, remoteName)
	if err != nil {
		return false, err
	}
	remote := git.NewRemote(nil, &gitConfig.RemoteConfig{Name: remoteName, URLs: remoteURLs})
	refs, err := remote.List(&git.ListOptions{})
	if err != nil {
		return false, err
	}

	branchRefName := plumbing.NewBranchReferenceName(branch)
	branchFound := false
	for _, ref := range refs {
		if ref.Name() == branchRefName {
			branchFound = true
			if ref.Hash() != cachedBranch.Hash() {
				return false, nil
			}
		} else if ref.Name().IsTag() {
			localTag, err := repo.Reference(ref.Name(), true)
			if err != nil || localTag.Hash() != ref.Hash() {
				return false, nil // missing or stale local tag
			}
		}
	}
	if !branchFound {
		return false, fmt.Errorf("remote branch %s not found", branch)
	}
	return true, nil
}

// remoteURLsFor returns the configured URLs for the given remote name.
func remoteURLsFor(repo *git.Repository, name string) ([]string, error) {
	cfg, err := repo.Config()
	if err != nil {
		return nil, err
	}
	remoteCfg, ok := cfg.Remotes[name]
	if !ok {
		return nil, fmt.Errorf("remote %s not configured", name)
	}
	return remoteCfg.URLs, nil
}

// compareVersions compares two version strings and returns:
// -1 if v1 < v2
//
//	0 if v1 == v2
//	1 if v1 > v2
func compareVersions(v1, v2 string) int {
	v1 = strings.TrimPrefix(v1, "v")
	v2 = strings.TrimPrefix(v2, "v")

	// First try strictly semantic versioning
	sv1, err1 := semver.NewVersion(v1)
	sv2, err2 := semver.NewVersion(v2)
	if err1 == nil && err2 == nil {
		return sv1.Compare(sv2)
	}

	// Fallback for custom versioning (e.g. 2024.01.01.1)
	// Split by dots and compare parts
	p1 := strings.Split(v1, ".")
	p2 := strings.Split(v2, ".")

	for i := 0; i < len(p1) && i < len(p2); i++ {
		s1 := p1[i]
		s2 := p2[i]

		if s1 == s2 {
			continue
		}

		// Handle suffixes (e.g. "9-Prerelease" vs "13-Prerelease")
		// Split off the suffix and compare the numeric part first.
		h1 := strings.Contains(s1, "-")
		h2 := strings.Contains(s2, "-")
		if h1 || h2 {
			n1str, sfx1, _ := strings.Cut(s1, "-")
			n2str, sfx2, _ := strings.Cut(s2, "-")
			n1, e1 := strconv.Atoi(n1str)
			n2, e2 := strconv.Atoi(n2str)
			if e1 == nil && e2 == nil && n1 != n2 {
				if n1 > n2 {
					return 1
				}
				return -1
			}
			// Numeric parts equal (or non-numeric): compare suffixes.
			// No suffix > has suffix (stable > pre-release).
			if sfx1 == "" && sfx2 != "" {
				return 1
			}
			if sfx1 != "" && sfx2 == "" {
				return -1
			}
			if sfx1 > sfx2 {
				return 1
			}
			if sfx1 < sfx2 {
				return -1
			}
			continue
		}

		// Try numeric comparison
		n1, e1 := strconv.Atoi(s1)
		n2, e2 := strconv.Atoi(s2)

		if e1 == nil && e2 == nil {
			if n1 > n2 {
				return 1
			}
			return -1
		}

		// Fallback to string comparison
		if s1 > s2 {
			return 1
		}
		return -1
	}

	if len(p1) > len(p2) {
		// 1.0.0.1 > 1.0.0
		// But check if the extra part is a suffix
		if strings.Contains(p1[len(p2)], "-") {
			return -1
		}
		return 1
	}

	// Lengths are different, but no dash in the longer part
	// 1.0.1 > 1.0
	if len(p1) > len(p2) {
		return 1
	}
	if len(p2) > len(p1) {
		return -1
	}
	return 0
}

// channelTagsDescending lists remote tags for the given channel, newest
// first, from repoSlug ("owner/repo").
func channelTagsDescending(channel, repoSlug string) ([]string, error) {
	remote := git.NewRemote(nil, &gitConfig.RemoteConfig{
		Name: "origin",
		URLs: []string{"https://github.com/" + repoSlug + ".git"},
	})

	refs, err := remote.List(&git.ListOptions{})
	if err != nil {
		return nil, err
	}

	var tags []string
	for _, ref := range refs {
		if !ref.Name().IsTag() {
			continue
		}
		tagName := ref.Name().Short()
		if GetChannelFromVersion(tagName) != channel {
			continue
		}
		tags = append(tags, tagName)
	}
	sort.Slice(tags, func(i, j int) bool {
		return compareVersions(tags[i], tags[j]) > 0
	})
	return tags, nil
}

// GetCurrentChannel returns the update channel based on the current version string.
// v1.YYYYMMDD.N is stable, v0.0.0.0-dev is dev, -Prerelease is prerelease, -rc1 is rc1, etc.
func GetCurrentChannel() string {
	return GetChannelFromVersion(version.Version)
}

// GetChannelFromVersion extracts the channel (suffix) from a version string.
func GetChannelFromVersion(v string) string {
	parts := strings.SplitN(v, "-", 2)
	if len(parts) > 1 {
		return parts[1]
	}
	return "stable"
}
