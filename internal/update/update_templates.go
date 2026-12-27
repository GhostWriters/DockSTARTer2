package update

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/go-git/go-git/v5"
	gitConfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"

	"DockSTARTer2/internal/appenv"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/system"
)

const (
	officialRemote = "origin"
	// forkRemote is the git remote for whichever fork the templates come from.
	forkRemote = "ds2-update-source"
	// defaultBranch is the branch of the templates that releases are made from.
	defaultBranch = "main"
)

// errNoSuchVersion tells that where the templates come from doesn't have the
// branch, tag or commit asked for.
var errNoSuchVersion = errors.New("no such branch, tag or commit")

// templatesMu keeps a check in the background and an update from changing the
// templates' repo at the same time.
var templatesMu sync.Mutex

// templatesSource is a repo the templates can come from.
type templatesSource struct {
	remote string // the git remote it's fetched as
	url    string
	slug   string // "owner/repo", "" for the official repo
}

// newTemplatesSource returns the fork slug as a source, or the official repo
// for its own slug or "".
func newTemplatesSource(repo *git.Repository, slug string) templatesSource {
	if slug != "" && !strings.EqualFold(slug, defaultTemplatesRepo) {
		return templatesSource{forkRemote, repoURL(slug), slug}
	}
	url := repoURL(defaultTemplatesRepo)
	if remote, err := repo.Remote(officialRemote); err == nil && len(remote.Config().URLs) > 0 {
		url = remote.Config().URLs[0]
	}
	return templatesSource{officialRemote, url, ""}
}

// currentTemplatesSource returns where the templates in use came from: what the
// branch checked out follows (see follow). At a tag or commit that's not
// recorded, and it's the official repo.
func currentTemplatesSource(repo *git.Repository, branch string) templatesSource {
	if branch != "" {
		if cfg, err := repo.Branch(branch); err == nil && cfg.Remote != "" && cfg.Remote != officialRemote {
			if remote, err := repo.Remote(cfg.Remote); err == nil && len(remote.Config().URLs) > 0 {
				url := remote.Config().URLs[0]
				return templatesSource{cfg.Remote, url, repoSlugFromURL(url)}
			}
		}
	}
	return newTemplatesSource(repo, "")
}

// follow records that branch comes from s, for an update that names no repo to
// stay with it.
func (s templatesSource) follow(repo *git.Repository, branch string) error {
	cfg, err := repo.Config()
	if err != nil {
		return err
	}
	if _, ok := cfg.Remotes[s.remote]; !ok || s.remote != officialRemote {
		cfg.Remotes[s.remote] = &gitConfig.RemoteConfig{Name: s.remote, URLs: []string{s.url}}
	}
	cfg.Branches[branch] = &gitConfig.Branch{
		Name:   branch,
		Remote: s.remote,
		Merge:  plumbing.NewBranchReferenceName(branch),
	}
	return repo.SetConfig(cfg)
}

// fetch gets s's branches and tags. It leaves the repo's configuration alone:
// see follow.
func (s templatesSource) fetch(ctx context.Context, repo *git.Repository) error {
	remote := git.NewRemote(repo.Storer, &gitConfig.RemoteConfig{Name: s.remote, URLs: []string{s.url}})
	if err := remote.Config().Validate(); err != nil {
		return err
	}
	err := remote.FetchContext(ctx, &git.FetchOptions{RemoteName: s.remote, Tags: git.AllTags, Prune: true})
	if errors.Is(err, git.NoErrAlreadyUpToDate) {
		return nil
	}
	return err
}

// branchTip returns the commit that branch of s was at when last fetched.
func (s templatesSource) branchTip(repo *git.Repository, branch string) (plumbing.Hash, bool) {
	ref, err := repo.Reference(plumbing.NewRemoteReferenceName(s.remote, branch), true)
	if err != nil {
		return plumbing.ZeroHash, false
	}
	return ref.Hash(), true
}

// fetched reports whether repo has what s lists in refs of the branch, tag or
// commit wanted, and all of its tags.
func (s templatesSource) fetched(repo *git.Repository, refs remoteRefs, wanted string) bool {
	for name, hash := range refs.tagRefs {
		if tag, err := repo.Reference(plumbing.NewTagReferenceName(name), false); err != nil || tag.Hash() != hash {
			return false
		}
	}
	if listed, ok := refs.branches[wanted]; ok {
		tip, ok := s.branchTip(repo, wanted)
		return ok && tip == listed
	}
	if _, ok := refs.tags[wanted]; ok {
		return true
	}
	_, err := repo.ResolveRevision(plumbing.Revision(wanted))
	return err == nil
}

// checkedOutBranch returns the branch head is on, "" at a tag or commit.
func checkedOutBranch(head *plumbing.Reference) string {
	if head.Name().IsBranch() {
		return head.Name().Short()
	}
	return ""
}

// CurrentTemplatesRepoSlug returns the fork ("owner/repo") the templates in use
// came from, "" for the official repo.
func CurrentTemplatesRepoSlug() string {
	repo, err := git.PlainOpen(paths.GetTemplatesDir())
	if err != nil {
		return ""
	}
	head, err := repo.Head()
	if err != nil {
		return ""
	}
	return currentTemplatesSource(repo, checkedOutBranch(head)).slug
}

// templatesUpdate is what an update of the templates changes them to.
type templatesUpdate struct {
	repo      *git.Repository
	available bool // it differs from what's in use

	current, target             string // versions, as paths.GetTemplatesVersion gives them
	currentSource, targetSource templatesSource

	name     string // the branch, tag or commit asked for
	isBranch bool
	commit   plumbing.Hash
	tags     map[string]plumbing.Hash // of the target's repo; nil to keep those there are
}

// findTemplatesUpdate looks up what spec stands for now: a branch, tag or
// commit, after "[<owner>[/<repo>]@]" to take it from a fork (see
// ParseRepoAndRef). For "" that's the newest version of what's in use, from the
// repo it came from. log tells about each step.
func findTemplatesUpdate(ctx context.Context, spec string, log func(msg string, args ...any)) (*templatesUpdate, error) {
	templatesMu.Lock()
	defer templatesMu.Unlock()

	repo, err := git.PlainOpen(paths.GetTemplatesDir())
	if err != nil {
		return nil, fmt.Errorf("can't open '%s': %w", paths.GetTemplatesDir(), err)
	}
	head, err := repo.Head()
	if err != nil {
		return nil, fmt.Errorf("can't read '%s': %w", paths.GetTemplatesDir(), err)
	}
	branch := checkedOutBranch(head)
	u := &templatesUpdate{
		repo:          repo,
		current:       paths.GetTemplatesVersion(),
		currentSource: currentTemplatesSource(repo, branch),
	}
	u.targetSource = u.currentSource
	if spec != "" {
		var slug string
		slug, u.name = ParseRepoAndRef(spec, templatesRepoName)
		u.targetSource = newTemplatesSource(repo, slug)
	}

	refs, err := listRemote(ctx, u.targetSource.url)
	if err != nil {
		return nil, fmt.Errorf("can't read %s: %w", u.targetSource.url, err)
	}
	if u.name == "" {
		// A release is checked out as a tag, but it's a branch that has newer ones.
		u.name = cmp.Or(branch, branchOf(repo, head.Hash()))
		if _, ok := refs.branches[u.name]; !ok && spec != "" {
			u.name = defaultBranch
		}
	}

	from := u.targetSource.remote
	if u.targetSource.slug != "" {
		from = u.targetSource.url
	}
	log("Fetching recent changes from git.")
	log("Running: {{|RunningCommand|}}git fetch --prune --tags %s{{[-]}}", from)
	old, had := u.targetSource.branchTip(repo, u.name)
	if !u.targetSource.fetched(repo, refs, u.name) {
		if err := u.targetSource.fetch(ctx, repo); err != nil {
			return nil, fmt.Errorf("can't fetch from %s: %w", u.targetSource.url, err)
		}
		paths.InvalidateTemplatesVersionCache()
	}
	log("\t{{|RunningCommand|}}git:{{[-]}} From %s", u.targetSource.url)
	if tip, ok := refs.branches[u.name]; ok {
		change := "[new branch]"
		if had && old == tip {
			change = "[up to date]"
		} else if had {
			change = shortHash(old) + ".." + shortHash(tip)
		}
		log("\t{{|RunningCommand|}}git:{{[-]}}  %-18s %s -> %s/%s", change, u.name, u.targetSource.remote, u.name)
	}

	if err := u.resolve(head, refs); err != nil {
		return nil, err
	}
	u.available = u.commit != head.Hash() || u.targetSource != u.currentSource
	if u.targetSource != u.currentSource {
		u.tags = refs.tags
	}
	return u, nil
}

// resolve finds the commit and version that u.name stands for among refs.
//
// Main stands for the newest release made from it, not for its last commit. When
// it's checked out and already at or past that release, it stands for itself.
func (u *templatesUpdate) resolve(head *plumbing.Reference, refs remoteRefs) error {
	if tip, ok := refs.branches[u.name]; ok {
		u.isBranch = true
		u.commit = tip
		if u.name == defaultBranch {
			if release, ok := newestTagged(u.repo, tip, refs.tags); ok {
				u.commit = release
			}
			if checkedOutBranch(head) == u.name && u.targetSource == u.currentSource && isAncestorOrEqual(u.repo, u.commit, head.Hash()) {
				u.commit, u.target = head.Hash(), paths.GetTemplatesVersion()
				return nil
			}
		}
		u.target = paths.NewestTagAt(refs.tags, u.commit)
	} else if commit, ok := refs.tags[u.name]; ok {
		u.commit, u.target = commit, u.name
	} else if commit, err := u.repo.ResolveRevision(plumbing.Revision(u.name)); err == nil {
		u.commit = *commit
		u.isBranch = u.name == checkedOutBranch(head)
		u.target = paths.NewestTagAt(refs.tags, u.commit)
	} else {
		return fmt.Errorf("%w '%s' in %s", errNoSuchVersion, u.name, u.targetSource.url)
	}
	if u.target == "" {
		u.target = u.name + " commit " + shortHash(u.commit)
	}
	return nil
}

// shortHash returns the start of hash, as git shows a commit.
func shortHash(hash plumbing.Hash) string {
	return hash.String()[:7]
}

// newestTagged returns the newest commit up to tip that one of tags points at.
//
// Going by the commits' dates finds the newest release whatever its name: how
// they're named has changed ("v2026.01.19-1", now "v1.20260628.1").
func newestTagged(repo *git.Repository, tip plumbing.Hash, tags map[string]plumbing.Hash) (plumbing.Hash, bool) {
	tagged := make(map[plumbing.Hash]bool, len(tags))
	for _, commit := range tags {
		tagged[commit] = true
	}
	commits, err := repo.Log(&git.LogOptions{From: tip, Order: git.LogOrderCommitterTime})
	if err != nil {
		return plumbing.ZeroHash, false
	}
	defer commits.Close()
	var found plumbing.Hash
	_ = commits.ForEach(func(c *object.Commit) error {
		if tagged[c.Hash] {
			found = c.Hash
			return storer.ErrStop
		}
		return nil
	})
	return found, !found.IsZero()
}

// isAncestorOrEqual reports whether commit is descendant or in its history.
func isAncestorOrEqual(repo *git.Repository, commit, descendant plumbing.Hash) bool {
	if commit == descendant {
		return true
	}
	ancestor, err := repo.CommitObject(commit)
	if err != nil {
		return false
	}
	from, err := repo.CommitObject(descendant)
	if err != nil {
		return false
	}
	ok, err := ancestor.IsAncestor(from)
	return err == nil && ok
}

// branchOf returns the official branch that commit was released from: main when
// it has it, else the only one that does, or main when that can't be told.
func branchOf(repo *git.Repository, commit plumbing.Hash) string {
	const prefix = "refs/remotes/" + officialRemote + "/"
	refs, err := repo.References()
	if err != nil {
		return defaultBranch
	}
	var branches []string
	_ = refs.ForEach(func(ref *plumbing.Reference) error {
		name, ok := strings.CutPrefix(ref.Name().String(), prefix)
		if ok && name != "HEAD" && isAncestorOrEqual(repo, commit, ref.Hash()) {
			branches = append(branches, name)
			if name == defaultBranch {
				branches = branches[len(branches)-1:]
				return storer.ErrStop
			}
		}
		return nil
	})
	if len(branches) != 1 {
		return defaultBranch
	}
	return branches[0]
}

// checkTemplates looks for a newer version of the templates in use.
func checkTemplates(ctx context.Context) Check {
	if _, err := git.PlainOpen(paths.GetTemplatesDir()); err != nil {
		return Check{}
	}
	u, err := findTemplatesUpdate(ctx, "", func(string, ...any) {})
	switch {
	case errors.Is(err, errNoSuchVersion):
		return Check{Version: paths.GetTemplatesVersion()}
	case err != nil:
		logger.Debug(ctx, "Checking for {{|ApplicationName|}}%s{{[-]}} updates failed: %v", templatesRepoName, err)
		return Check{Failed: true}
	}
	return Check{Available: u.available, Version: u.target}
}

// UpdateTemplates updates the templates to what spec stands for (see
// findTemplatesUpdate) once the user agrees, or yes is set. It doesn't while the
// configuration is being edited. force applies what's in use again.
func UpdateTemplates(ctx context.Context, force, yes bool, spec string) error {
	logger.Info(ctx, "Setting file ownership on current repository files")
	system.SetPermissions(ctx, paths.GetTemplatesDir())
	u, err := findTemplatesUpdate(ctx, spec, func(msg string, args ...any) { logger.Info(ctx, msg, args...) })
	if err != nil {
		return err
	}
	if !u.available && !force {
		u.logUpToDate(ctx)
		return nil
	}

	from := TmplVersionLinkForRepo(u.current, u.currentSource.slug)
	to := TmplVersionLinkForRepo(u.target, u.targetSource.slug)
	if sessionlocks.Sessions.IsEditLocked() {
		closing := fmt.Sprintf("Skipping template update from '%s' to '%s' while configuration is being edited.", from, to)
		logger.Warn(ctx, sessionlocks.EditLockLines(sessionlocks.Sessions.ReadEditInfo(), closing))
		return nil
	}
	question := fmt.Sprintf("Would you like to update {{|ApplicationName|}}%s{{[-]}} from '%s' to '%s' now?", templatesRepoName, from, to)
	notice := fmt.Sprintf("Updating {{|ApplicationName|}}%s{{[-]}} from '%s' to '%s'", templatesRepoName, from, to)
	if !u.available {
		question = fmt.Sprintf("Would you like to forcefully re-apply {{|ApplicationName|}}%s{{[-]}} update '%s'?", templatesRepoName, from)
		notice = fmt.Sprintf("Forcefully re-applying {{|ApplicationName|}}%s{{[-]}} update '%s'", templatesRepoName, to)
	}
	answer, err := console.QuestionPrompt(ctx, logger.Notice, "Update", question, "Y", yes)
	if err != nil {
		return err
	}
	if !answer {
		logger.Notice(ctx, "{{|ApplicationName|}}%s{{[-]}} will not be updated.", templatesRepoName)
		return nil
	}
	logger.Notice(ctx, notice)
	return u.apply(ctx)
}

// logUpToDate tells that there's nothing to update.
func (u *templatesUpdate) logUpToDate(ctx context.Context) {
	upToDate := fmt.Sprintf("{{|ApplicationName|}}%s{{[-]}} is already up to date", templatesRepoName)
	if u.isBranch {
		upToDate += fmt.Sprintf(" on branch '%s'", TmplBranchLinkForRepo(u.name, u.targetSource.slug))
	}
	logger.Notice(ctx, upToDate+".")
	if u.name != u.current {
		logger.Notice(ctx, "Current version is '%s'", TmplVersionLinkForRepo(u.current, u.currentSource.slug))
	}
}

// apply puts u in place, and brings what's made from the templates up to date.
func (u *templatesUpdate) apply(ctx context.Context) error {
	if err := u.checkOut(ctx); err != nil {
		return fmt.Errorf("can't switch to '%s': %w", u.target, err)
	}

	logger.Info(ctx, "Cleaning up unnecessary files and optimizing the local repository.")
	if gitPath, err := exec.LookPath("git"); err == nil {
		logger.Info(ctx, "Running: {{|RunningCommand|}}git maintenance run{{[-]}}")
		_ = exec.CommandContext(ctx, gitPath, "-C", paths.GetTemplatesDir(), "maintenance", "run").Run()
	}
	logger.Info(ctx, "Setting file ownership on new repository files")
	system.SetPermissions(ctx, paths.GetTemplatesDir())

	paths.InvalidateTemplatesVersionCache()
	setTemplates(Check{Version: paths.GetTemplatesVersion()})
	logger.Notice(ctx, "Updated {{|ApplicationName|}}%s{{[-]}} to '%s'", templatesRepoName, TmplVersionLinkForRepo(paths.GetTemplatesVersion(), u.targetSource.slug))
	appenv.InvalidateAppMetaCache()
	system.SetPermissions(ctx, paths.GetTimestampsDir())

	// The env files take over what changed in their templates. Without a .env
	// there's nothing to update, and making one here would hide from
	// appenv.EnvCreate that this is a new install.
	envFile := filepath.Join(config.LoadAppConfig().ComposeDir, constants.EnvFileName)
	if _, err := os.Stat(envFile); err == nil {
		if err := appenv.Update(ctx, false); err != nil {
			logger.Warn(ctx, "Failed to update environment variable files after templates update: %v", err)
		}
	}
	appenv.SyncUserAppTemplateReference(ctx)
	return nil
}

// checkOut makes the templates' files those of u: on its branch, or at its
// commit for a tag or commit.
func (u *templatesUpdate) checkOut(ctx context.Context) error {
	templatesMu.Lock()
	defer templatesMu.Unlock()

	if u.tags != nil {
		// Git keeps the tags of all repos in one list. One that isn't the new
		// repo's would name its versions wrongly.
		for name := range paths.TagCommits(u.repo) {
			if _, ok := u.tags[name]; !ok {
				if err := u.repo.DeleteTag(name); err != nil {
					logger.Debug(ctx, "Failed to remove tag '%s': %v", name, err)
				}
			}
		}
	}

	worktree, err := u.repo.Worktree()
	if err != nil {
		return err
	}
	logger.Info(ctx, "Running: {{|RunningCommand|}}git checkout --force %s{{[-]}}", u.name)
	options := &git.CheckoutOptions{Hash: u.commit, Force: true}
	if u.isBranch {
		logger.Info(ctx, "Pulling recent changes from git.")
		logger.Info(ctx, "Running: {{|RunningCommand|}}git reset --hard %s{{[-]}}", shortHash(u.commit))
		branch := plumbing.NewBranchReferenceName(u.name)
		if err := u.repo.Storer.SetReference(plumbing.NewHashReference(branch, u.commit)); err != nil {
			return err
		}
		options = &git.CheckoutOptions{Branch: branch, Force: true}
	}
	if err := worktree.Checkout(options); err != nil {
		return err
	}
	if commit, err := u.repo.CommitObject(u.commit); err == nil {
		subject, _, _ := strings.Cut(commit.Message, "\n")
		logger.Info(ctx, "\t{{|RunningCommand|}}git:{{[-]}} HEAD is now at %s %s", shortHash(u.commit), console.Literal(subject))
	}
	if u.isBranch {
		if err := u.targetSource.follow(u.repo, u.name); err != nil {
			return fmt.Errorf("can't record where they come from: %w", err)
		}
	}
	return nil
}

// EnsureTemplates clones the templates when they're missing, at their newest
// release.
func EnsureTemplates(ctx context.Context) error {
	dir := paths.GetTemplatesDir()
	if repo, err := git.PlainOpen(dir); err == nil {
		if _, err := repo.Head(); err == nil {
			return nil
		}
	}
	logger.Warn(ctx, "Attempting to clone {{|ApplicationName|}}%s{{[-]}} repo to '%s' location.", templatesRepoName, console.FormatFolderPath(dir))
	if err := CloneRepo(ctx, repoURL(defaultTemplatesRepo), defaultBranch, dir); err != nil {
		return err
	}
	paths.InvalidateTemplatesVersionCache()
	logger.Notice(ctx, "Cloned {{|ApplicationName|}}%s{{[-]}} at '%s'.", templatesRepoName, TmplVersionLinkForRepo(paths.GetTemplatesVersion(), ""))
	if err := checkOutNewestRelease(ctx, dir); err != nil {
		// The last commit of main works too.
		logger.Warn(ctx, "Failed to switch {{|ApplicationName|}}%s{{[-]}} to the latest release: %v", templatesRepoName, err)
		appenv.SyncUserAppTemplateReference(ctx)
	}
	return nil
}

// checkOutNewestRelease moves the clone of the templates at dir from the last
// commit of main to the newest release.
func checkOutNewestRelease(ctx context.Context, dir string) error {
	repo, err := git.PlainOpen(dir)
	if err != nil {
		return err
	}
	head, err := repo.Head()
	if err != nil {
		return err
	}
	tags := paths.TagCommits(repo)
	commit, ok := newestTagged(repo, head.Hash(), tags)
	if !ok {
		return errors.New("there is none")
	}
	source := newTemplatesSource(repo, "")
	version := paths.NewestTagAt(tags, commit)
	return (&templatesUpdate{
		repo:          repo,
		current:       paths.GetTemplatesVersion(),
		target:        version,
		currentSource: source,
		targetSource:  source,
		name:          version,
		commit:        commit,
	}).apply(ctx)
}

// CloneRepo clones branch of the git repo at url to dir. What's there now is
// replaced once the clone is complete.
func CloneRepo(ctx context.Context, url, branch, dir string) error {
	logger.Notice(ctx, "Running: {{|RunningCommand|}}git clone -b %s %s %s{{[-]}}", branch, url, dir)
	logger.Notice(ctx, "\t{{|RunningCommand|}}git:{{[-]}} Cloning into '%s'.", dir)

	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, "."+filepath.Base(dir)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := os.Chmod(tmp, 0755); err != nil {
		return err
	}
	if _, err := git.PlainCloneContext(ctx, tmp, false, &git.CloneOptions{
		URL:           url,
		ReferenceName: plumbing.NewBranchReferenceName(branch),
	}); err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.Rename(tmp, dir)
}
