package update

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	gitConfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"

	"DockSTARTer2/internal/version"
)

const (
	defaultOwner         = "GhostWriters"
	templatesRepoName    = "DockSTARTer-Templates"
	appRepoName          = "DockSTARTer2"
	defaultTemplatesRepo = defaultOwner + "/" + templatesRepoName
	defaultAppRepo       = defaultOwner + "/" + appRepoName
)

// requestTimeout bounds one question to GitHub, such as which tags a repo has.
const requestTimeout = 10 * time.Second

// githubURL is where repos are; tests have theirs in a folder.
var githubURL = "https://github.com/"

// repoURL returns the address of the GitHub repo slug ("owner/repo").
func repoURL(slug string) string {
	return githubURL + slug
}

// repoSlugFromURL extracts "owner/repo" from a GitHub HTTPS remote URL.
func repoSlugFromURL(url string) string {
	return strings.TrimSuffix(strings.TrimPrefix(url, repoURL("")), ".git")
}

// sourceRepo returns the repo this binary was built from, the official one for
// a local build.
func sourceRepo() string {
	return cmp.Or(version.SourceRepo, defaultAppRepo)
}

// repoDisplayPrefix returns what marks a version or branch as one of the fork
// repoSlug: "owner@", or "owner/repo@" for a fork that isn't named
// defaultRepoName. It's "" for the official repo, also given as "".
func repoDisplayPrefix(repoSlug, defaultRepoName string) string {
	owner, name, ok := strings.Cut(repoSlug, "/")
	switch {
	case !ok || repoSlug == defaultOwner+"/"+defaultRepoName:
		return ""
	case name == defaultRepoName:
		return owner + "@"
	}
	return repoSlug + "@"
}

// ParseRepoAndRef splits a typed update target, "[<owner>[/<repo>]@]<ref>",
// into the repo ("owner/repo") and the ref. defaultRepoName is the repo when
// only its owner is given.
//
// Without an "@", or with nothing before it, the repo is "", the official one;
// with nothing after it, the ref is "". A caller for which nothing typed at all
// means "from where it came last" has to look at spec itself: a lone "@" asks
// for the official repo.
func ParseRepoAndRef(spec, defaultRepoName string) (repoSlug string, ref string) {
	at := strings.LastIndex(spec, "@")
	if at < 0 || strings.HasPrefix(spec[at:], "@{") {
		// "@{" is part of a git revision, such as "HEAD@{2}".
		return "", spec
	}
	repoSlug, ref = spec[:at], spec[at+1:]
	if repoSlug != "" && !strings.Contains(repoSlug, "/") {
		repoSlug += "/" + defaultRepoName
	}
	return repoSlug, ref
}

// remoteRefs is what a git remote lists.
type remoteRefs struct {
	branches map[string]plumbing.Hash
	tags     map[string]plumbing.Hash // the commit each tag points at
	tagRefs  map[string]plumbing.Hash // each tag itself: not its commit when it's annotated
}

// listRemote asks the git remote at url for its branches and tags.
func listRemote(ctx context.Context, url string) (remoteRefs, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	refs := remoteRefs{
		branches: make(map[string]plumbing.Hash),
		tags:     make(map[string]plumbing.Hash),
		tagRefs:  make(map[string]plumbing.Hash),
	}
	remote := git.NewRemote(nil, &gitConfig.RemoteConfig{Name: "origin", URLs: []string{url}})
	list, err := remote.ListContext(ctx, &git.ListOptions{PeelingOption: git.AppendPeeled})
	if err != nil {
		return refs, err
	}
	annotated := make(map[string]plumbing.Hash)
	for _, ref := range list {
		switch name := ref.Name(); {
		case name.IsBranch():
			refs.branches[name.Short()] = ref.Hash()
		case name.IsTag():
			if tag, ok := strings.CutSuffix(name.Short(), "^{}"); ok {
				annotated[tag] = ref.Hash()
			} else {
				refs.tags[tag] = ref.Hash()
				refs.tagRefs[tag] = ref.Hash()
			}
		}
	}
	for tag, commit := range annotated {
		refs.tags[tag] = commit
	}
	return refs, nil
}
