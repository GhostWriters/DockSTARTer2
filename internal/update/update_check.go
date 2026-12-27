package update

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/dockercheck"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/version"
)

// CheckCurrentStatus warns when this is a build of the "dev" channel, which has
// no releases.
func CheckCurrentStatus(ctx context.Context) {
	if channel := channelOf(version.Version); channel == "dev" {
		warnNoChannel(ctx, channel, sourceRepo())
	}
}

// warnNoChannel tells that repoSlug has no releases on channel, and how to get
// back to the stable ones.
func warnNoChannel(ctx context.Context, channel, repoSlug string) {
	logger.Warn(ctx, []string{
		fmt.Sprintf("{{|ApplicationName|}}%s{{[-]}} channel '%s' appears to no longer exist.", version.ApplicationName, branchTag(repoDisplayPrefix(repoSlug, appRepoName)+channel, "")),
		fmt.Sprintf("{{|ApplicationName|}}%s{{[-]}} is currently on version '%s'.", version.ApplicationName, AppVersionLink(version.Version)),
		fmt.Sprintf("Run '{{|UserCommand|}}%s -u main{{[-]}}' to update to the latest stable release.", version.CommandName),
	})
}

const updateCheckCacheFile = "update_check"
const updateCheckCacheDuration = 15 * time.Minute

// startupCheckTimeout bounds how long looking for updates can hold up a
// command.
const startupCheckTimeout = 5 * time.Second

func updateCheckTimestampPath() string {
	return filepath.Join(paths.GetTimestampsDir(), updateCheckCacheFile)
}

// updateCheckFresh reports whether the last check, by any process, is recent
// enough to not check again.
func updateCheckFresh() bool {
	info, err := os.Stat(updateCheckTimestampPath())
	return err == nil && time.Since(info.ModTime()) < updateCheckCacheDuration
}

// touchUpdateCheckTimestamp marks now as the time of the last check.
func touchUpdateCheckTimestamp() {
	path := updateCheckTimestampPath()
	now := time.Now()
	if err := os.Chtimes(path, now, now); os.IsNotExist(err) {
		_ = os.MkdirAll(paths.GetTimestampsDir(), 0755)
		_ = os.WriteFile(path, nil, 0644)
	}
}

// CheckNow looks for new versions of the program and the templates, for App and
// Templates to return.
func CheckNow(ctx context.Context) (app, templates Check) {
	var wg sync.WaitGroup
	wg.Go(func() {
		defer logger.Recover(ctx)
		app = checkApp(ctx)
		setApp(app)
	})
	templates = checkTemplates(ctx)
	setTemplates(templates)
	wg.Wait()
	if !app.Failed || !templates.Failed {
		touchUpdateCheckTimestamp()
	}
	return app, templates
}

// CheckIfDue is CheckNow once the last check is no longer recent. It reports
// whether what App or Templates returns has changed.
func CheckIfDue(ctx context.Context) (changed bool) {
	if updateCheckFresh() {
		return false
	}
	oldApp, oldTemplates := App(), Templates()
	app, templates := CheckNow(ctx)
	return app != oldApp || templates != oldTemplates
}

// CheckUpdates looks for updates when a command starts, unless that was done
// recently, and tells which there are. --force always looks.
func CheckUpdates(ctx context.Context) {
	if !console.ForceFor(ctx) && updateCheckFresh() {
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, startupCheckTimeout)
	defer cancel()
	app, templates := CheckNow(checkCtx)
	if ctx.Err() != nil {
		return
	}
	if app.Failed && templates.Failed {
		logger.Warn(ctx, "Failed to check for updates (network timeout or error).")
		return
	}
	logCheck(ctx, app, version.ApplicationName, GetAppVersionDisplay(), AppVersionLinkForRepo(app.Version, sourceRepo()))
	logCheck(ctx, templates, templatesRepoName, GetTmplVersionDisplay(), TmplVersionLinkForRepo(templates.Version, CurrentTemplatesRepoSlug()))
	logger.Info(ctx, GetComposeSdkVersionDisplay())
}

// logCheck tells what the check of name found. current and newest are the
// versions, ready to show.
func logCheck(ctx context.Context, check Check, name, current, newest string) {
	switch {
	case check.Failed:
		logger.Warn(ctx, "Failed to check for {{|ApplicationName|}}%s{{[-]}} updates (network timeout or error).", name)
	case check.Available:
		logger.Warn(ctx, []string{
			current,
			fmt.Sprintf("An update to {{|ApplicationName|}}%s{{[-]}} is available.", name),
			fmt.Sprintf("Run '{{|UserCommand|}}%s -u{{[-]}}' to update to version '%s'.", version.CommandName, newest),
		})
	default:
		logger.Info(ctx, current)
	}
}

// versionTag wraps a version string in a semstyle Version hyperlink tag pointing at the
// given URL. Used so version numbers in CLI/log output are clickable links to their source.
// An empty url renders the version as plain styled text with no link.
func versionTag(ver, url string) string {
	return console.FormatLink("Version", ver, url)
}

// AppVersionLinkForRepo wraps a version of the program as a link to its release
// in repoSlug, "" for the official repo. One of a fork shows whose it is (see
// repoDisplayPrefix).
func AppVersionLinkForRepo(ver, repoSlug string) string {
	repoSlug = cmp.Or(repoSlug, defaultAppRepo)
	return versionTag(repoDisplayPrefix(repoSlug, appRepoName)+ver, repoURL(repoSlug)+"/releases/tag/"+ver)
}

// AppVersionLink is AppVersionLinkForRepo for the repo this binary is from.
func AppVersionLink(ver string) string {
	return AppVersionLinkForRepo(ver, sourceRepo())
}

// TmplVersionLinkForRepo wraps a version of the templates (see
// paths.GetTemplatesVersion) as a link to its release or commit in repoSlug, ""
// for the official repo. One of a fork shows whose it is.
func TmplVersionLinkForRepo(ver, repoSlug string) string {
	repoSlug = cmp.Or(repoSlug, defaultTemplatesRepo)
	url := repoURL(repoSlug) + "/releases/tag/" + ver
	if _, hash, ok := strings.Cut(ver, " commit "); ok {
		url = repoURL(repoSlug) + "/commit/" + hash
	} else if ver == "" || ver == "Unknown Version" {
		url = ""
	}
	return versionTag(repoDisplayPrefix(repoSlug, templatesRepoName)+ver, url)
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

// AppBranchLinkForRepo wraps a channel of the program as a link to the branch of
// repoSlug that it's released from, "" for the official repo: the one it's
// named after, main for "stable". One of a fork shows whose it is.
func AppBranchLinkForRepo(channel, repoSlug string) string {
	repoSlug = cmp.Or(repoSlug, defaultAppRepo)
	branch := channel
	if branch == "stable" {
		branch = "main"
	}
	return branchTag(repoDisplayPrefix(repoSlug, appRepoName)+channel, repoURL(repoSlug)+"/tree/"+branch)
}

// TmplBranchLinkForRepo wraps a branch of the templates as a link to it in
// repoSlug, "" for the official repo. One of a fork shows whose it is.
func TmplBranchLinkForRepo(name, repoSlug string) string {
	repoSlug = cmp.Or(repoSlug, defaultTemplatesRepo)
	return branchTag(repoDisplayPrefix(repoSlug, templatesRepoName)+name, repoURL(repoSlug)+"/tree/"+name)
}

// versionDisplay returns a line about the version of something, link being the version.
func versionDisplay(name, link string) string {
	return fmt.Sprintf("{{|ApplicationName|}}%s{{[-]}} [%s]", name, link)
}

// GetAppVersionDisplay returns a line about the version of the program.
func GetAppVersionDisplay() string {
	return versionDisplay(version.ApplicationName, AppVersionLink(version.Version))
}

// FindAppVersionDisplay returns that line for the version spec stands for (see
// SelfUpdate).
func FindAppVersionDisplay(ctx context.Context, spec string) (string, error) {
	repoSlug, _, target, err := findVersion(ctx, spec)
	return versionDisplay(version.ApplicationName, AppVersionLinkForRepo(target, repoSlug)), err
}

// GetTmplVersionDisplay returns a line about the version of the templates.
func GetTmplVersionDisplay() string {
	return versionDisplay(templatesRepoName, TmplVersionLinkForRepo(paths.GetTemplatesVersion(), CurrentTemplatesRepoSlug()))
}

// FindTmplVersionDisplay returns that line for the version spec stands for (see
// findTemplatesUpdate).
func FindTmplVersionDisplay(ctx context.Context, spec string) (string, error) {
	u, err := findTemplatesUpdate(ctx, spec, func(string, ...any) {})
	if err != nil {
		return "", err
	}
	return versionDisplay(templatesRepoName, TmplVersionLinkForRepo(u.target, u.targetSource.slug)), nil
}

// GetComposeSdkVersionDisplay returns a formatted version string for the Docker Compose SDK.
func GetComposeSdkVersionDisplay() string {
	return versionDisplay("Docker Compose SDK", ComposeSdkVersionLink(version.GetComposeSdkVersion()))
}

// GetDockerDaemonVersionDisplay returns a line about the version of the Docker Engine,
// the one program DS2 needs that doesn't come with it.
func GetDockerDaemonVersionDisplay(ctx context.Context) string {
	return formatDockerDaemonVersion(dockerStatus(ctx))
}

// GetDockerAPIVersionDisplay returns a line about the newest version of the API that the
// Docker Engine has. If DS2 uses an older one, as DOCKER_API_VERSION can have it do, the
// line has that too, marked.
func GetDockerAPIVersionDisplay(ctx context.Context) string {
	return formatDockerAPIVersion(dockerStatus(ctx))
}

const externalDependency = " (external dependency)"

func formatDockerDaemonVersion(st dockercheck.Status) string {
	link := console.FormatLink("Error", "not detected", dockercheck.SetupURL)
	if st.Reachable && st.ServerVersion != "" {
		link = versionTag("v"+st.ServerVersion, engineURL(st.ServerVersion))
	}
	return versionDisplay("Docker Engine", link) + externalDependency
}

// engineURL returns the page of a Docker Engine release. The tags of those before 29
// don't start with "docker-", and there can be something after the number in the version
// of a build that isn't Docker's own.
func engineURL(ver string) string {
	if end := strings.IndexFunc(ver, func(r rune) bool { return r != '.' && (r < '0' || r > '9') }); end >= 0 {
		ver = ver[:end]
	}
	tag := "docker-v" + ver
	if version.Compare("v"+ver, "v29") < 0 {
		tag = "v" + ver
	}
	return "https://github.com/moby/moby/releases/tag/" + tag
}

func formatDockerAPIVersion(st dockercheck.Status) string {
	const page = "https://docs.docker.com/reference/api/engine/version/v"
	link := console.FormatLink("Error", "not detected", dockercheck.SetupURL)
	if st.Reachable && st.APIVersion != "" {
		link = versionTag("v"+st.APIVersion, page+st.APIVersion+"/")
		if used := st.NegotiatedAPIVersion; used != "" && used != st.APIVersion {
			link += "/" + console.FormatLink("Error", "v"+used, page+used+"/") + " {{|Error|}}negotiated{{[-]}}"
		}
	}
	return versionDisplay("Docker API", link) + externalDependency
}

// fatalSystemInfo returns lines about the versions of what DS2 works with, for the report
// of a fatal error. Those of the Docker Engine are as of the last check: the program is
// ending, which asking Docker now could hold up.
func fatalSystemInfo() []string {
	lines := []string{GetComposeSdkVersionDisplay()}
	if st := dockercheck.Last(); st != nil {
		lines = append(lines, formatDockerDaemonVersion(*st), formatDockerAPIVersion(*st))
	}
	return lines
}

// fatalPathsInfo returns lines about the folders in the settings, for the same. It
// leaves a missing config file alone: making it can be what failed.
func fatalPathsInfo() []string {
	conf, err := config.TryLoadAppConfig()
	if err != nil {
		return nil
	}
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

// dockerStatus returns what's known about the Docker Engine after asking it again: it can
// have been started or updated since the program was.
func dockerStatus(ctx context.Context) dockercheck.Status {
	return dockercheck.StartupCheck(ctx)
}

// maxPublishedChecks bounds how many of a channel's newest versions are tried
// for a download.
const maxPublishedChecks = 3

// errNotPublished tells that the newest versions of a channel have no download
// for this system.
var errNotPublished = fmt.Errorf("no download for %s/%s", runtime.GOOS, runtime.GOARCH)

// checkApp looks for a newer version on this build's channel, in the repo it's
// from.
func checkApp(ctx context.Context) Check {
	tag, err := newestVersion(ctx, channelOf(version.Version), sourceRepo())
	switch {
	case errors.Is(err, errNotPublished):
		return Check{Version: version.Version}
	case err != nil:
		logger.Debug(ctx, "Checking for {{|ApplicationName|}}%s{{[-]}} updates failed: %v", version.ApplicationName, err)
		return Check{Failed: true}
	case tag != "" && version.Compare(tag, version.Version) > 0:
		return Check{Available: true, Version: tag}
	}
	return Check{Version: version.Version}
}

// findVersion returns the version of the program that spec stands for: a version or
// channel, after "[<owner>[/<repo>]@]" to take it from a fork (see ParseRepoAndRef). For
// "" that's the newest version on this one's channel, from the repo it was built in, and
// target is "" if there isn't any. wanted is the version or channel looked for.
func findVersion(ctx context.Context, spec string) (repoSlug, wanted, target string, err error) {
	repoSlug, wanted = ParseRepoAndRef(spec, appRepoName)
	repoSlug = cmp.Or(repoSlug, defaultAppRepo)
	if spec == "" {
		repoSlug = sourceRepo()
	}
	wanted = cmp.Or(wanted, channelOf(version.Version))
	if strings.EqualFold(wanted, "main") {
		wanted = "stable"
	}
	if !isVersion(wanted) {
		target, err = newestVersion(ctx, wanted, repoSlug)
		if err == nil && target == "" && spec != "" {
			err = logger.Errorf("channel '%s' does not exist", AppBranchLinkForRepo(wanted, repoSlug))
		}
		return repoSlug, wanted, target, err
	}
	published, err := isPublished(ctx, wanted, repoSlug)
	if err == nil && !published {
		err = logger.Errorf("version '%s' has no download for %s/%s", AppVersionLinkForRepo(wanted, repoSlug), runtime.GOOS, runtime.GOARCH)
	}
	return repoSlug, wanted, wanted, err
}

// newestVersion returns the newest version of channel that repoSlug has a
// download of, "" when it has no such channel. A version is tagged some minutes
// before it's published, so the ones before it are tried too.
func newestVersion(ctx context.Context, channel, repoSlug string) (string, error) {
	refs, err := listRemote(ctx, repoURL(repoSlug))
	if err != nil {
		return "", err
	}
	tags := channelVersions(refs, channel)
	if len(tags) == 0 {
		return "", nil
	}
	for _, tag := range tags[:min(len(tags), maxPublishedChecks)] {
		if ok, err := isPublished(ctx, tag, repoSlug); err != nil || ok {
			return tag, err
		}
	}
	return "", errNotPublished
}

// channelVersions returns the versions of channel among the tags refs lists,
// newest first.
func channelVersions(refs remoteRefs, channel string) []string {
	var tags []string
	for tag := range refs.tags {
		if isVersion(tag) && strings.EqualFold(channelOf(tag), channel) {
			tags = append(tags, tag)
		}
	}
	slices.SortFunc(tags, func(a, b string) int { return version.Compare(b, a) })
	return tags
}

// isVersion reports whether name is a version, such as "v2.20261225.0", rather
// than a channel.
func isVersion(name string) bool {
	return len(name) > 1 && name[0] == 'v' && name[1] >= '0' && name[1] <= '9'
}

// archiveURL returns where repoSlug has version tag for this system, by the
// name .goreleaser.yaml gives it.
func archiveURL(tag, repoSlug string) string {
	return fmt.Sprintf("%s/releases/download/%s/ds2_%s_%s_%s.tar.gz",
		repoURL(repoSlug), tag, strings.TrimPrefix(tag, "v"), runtime.GOOS, runtime.GOARCH)
}

// isPublished reports whether repoSlug has version tag for this system. It asks
// for the file itself: GitHub limits how often its API can be asked.
func isPublished(ctx context.Context, tag, repoSlug string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	url := archiveURL(tag, repoSlug)
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return false, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	_ = resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("%s: %s", url, resp.Status)
}

// channelOf returns the update channel of version v: its suffix, or "stable"
// without one.
func channelOf(v string) string {
	if _, suffix, ok := strings.Cut(v, "-"); ok {
		return suffix
	}
	return "stable"
}
