package update

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"DockSTARTer2/internal/paths"
)

const forkSlug = "someuser/DockSTARTer-Templates"

// templatesRepo is a repo of templates to update from.
type templatesRepo struct {
	t    *testing.T
	repo *git.Repository
	dir  string
	when *time.Time // the last commit's date; each is a day later
}

// commit adds a commit to branch, and returns it.
func (r templatesRepo) commit(branch string) plumbing.Hash {
	r.t.Helper()
	worktree, err := r.repo.Worktree()
	if err != nil {
		r.t.Fatal(err)
	}
	name := plumbing.NewBranchReferenceName(branch)
	if _, err := r.repo.Reference(name, false); err == nil {
		err = worktree.Checkout(&git.CheckoutOptions{Branch: name})
		if err != nil {
			r.t.Fatal(err)
		}
	} else if _, err := r.repo.Head(); err == nil {
		if err := worktree.Checkout(&git.CheckoutOptions{Branch: name, Create: true}); err != nil {
			r.t.Fatal(err)
		}
	}
	*r.when = r.when.Add(24 * time.Hour)
	text := branch + " " + r.when.Format(time.DateOnly)
	if err := os.WriteFile(filepath.Join(r.dir, "file"), []byte(text), 0644); err != nil {
		r.t.Fatal(err)
	}
	if _, err := worktree.Add("file"); err != nil {
		r.t.Fatal(err)
	}
	hash, err := worktree.Commit(text, &git.CommitOptions{Author: &object.Signature{Name: "Someone", Email: "someone@example.com", When: *r.when}})
	if err != nil {
		r.t.Fatal(err)
	}
	return hash
}

// tag names commit, with a tag object of its own when annotated.
func (r templatesRepo) tag(name string, commit plumbing.Hash, annotated bool) {
	r.t.Helper()
	var options *git.CreateTagOptions
	if annotated {
		options = &git.CreateTagOptions{Message: name, Tagger: &object.Signature{Name: "Someone", Email: "someone@example.com", When: *r.when}}
	}
	if _, err := r.repo.CreateTag(name, commit, options); err != nil {
		r.t.Fatal(err)
	}
}

// setUpTemplates makes an official repo with one release, v1.1, and a commit
// after it, a fork of it with a release of its own, fork-1, and the program's
// clone of the official one, at v1.1.
func setUpTemplates(t *testing.T) (ctx context.Context, official, fork templatesRepo) {
	t.Helper()
	// go-git reads a repo in a folder through git's own programs.
	if _, err := exec.LookPath("git-upload-pack"); err != nil {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git isn't installed")
		}
	}
	ctx = t.Context()
	dir := t.TempDir()

	oldURL, oldTemplates, oldState, oldConfig, oldXDG := githubURL, paths.TemplatesDirOverride, paths.StateHomeOverride, paths.ConfigHomeOverride, xdg.ConfigHome
	t.Cleanup(func() {
		githubURL, paths.TemplatesDirOverride, paths.StateHomeOverride, paths.ConfigHomeOverride, xdg.ConfigHome = oldURL, oldTemplates, oldState, oldConfig, oldXDG
		paths.InvalidateTemplatesVersionCache()
		setTemplates(Check{})
	})
	githubURL = filepath.ToSlash(dir) + "/"
	paths.TemplatesDirOverride = filepath.Join(dir, "state", "templates", templatesRepoName)
	paths.StateHomeOverride = filepath.Join(dir, "state")
	paths.ConfigHomeOverride = filepath.Join(dir, "config")
	xdg.ConfigHome = filepath.Join(dir, "config")
	paths.InvalidateTemplatesVersionCache()

	newRepo := func(slug string) templatesRepo {
		repoDir := filepath.Join(dir, filepath.FromSlash(slug))
		repo, err := git.PlainInitWithOptions(repoDir, &git.PlainInitOptions{
			InitOptions: git.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName(defaultBranch)},
		})
		if err != nil {
			t.Fatal(err)
		}
		when := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		return templatesRepo{t, repo, repoDir, &when}
	}
	official, fork = newRepo(defaultTemplatesRepo), newRepo(forkSlug)
	official.tag("v1.1", official.commit(defaultBranch), false)
	official.commit(defaultBranch)
	*fork.when = fork.when.Add(time.Hour)
	fork.tag("fork-1", fork.commit(defaultBranch), false)

	if err := CloneRepo(ctx, repoURL(defaultTemplatesRepo), defaultBranch, paths.TemplatesDirOverride); err != nil {
		t.Fatal(err)
	}
	if err := checkOutNewestRelease(ctx, paths.TemplatesDirOverride); err != nil {
		t.Fatal(err)
	}
	wantTemplates(t, "v1.1", "")
	return ctx, official, fork
}

// wantTemplates checks the version and the fork that the templates in use are of.
func wantTemplates(t *testing.T, version, slug string) {
	t.Helper()
	paths.InvalidateTemplatesVersionCache()
	if got := paths.GetTemplatesVersion(); got != version {
		t.Errorf("templates are at %q, want %q", got, version)
	}
	if got := CurrentTemplatesRepoSlug(); got != slug {
		t.Errorf("templates come from %q, want %q", got, slug)
	}
}

// wantCheck checks what checking for a new version finds.
func wantCheck(ctx context.Context, t *testing.T, want Check) {
	t.Helper()
	if got := checkTemplates(ctx); got != want {
		t.Errorf("checkTemplates() = %+v, want %+v", got, want)
	}
}

func TestTemplatesFollowReleases(t *testing.T) {
	ctx, official, _ := setUpTemplates(t)

	// A commit after the last release is no update.
	wantCheck(ctx, t, Check{Version: "v1.1"})

	official.tag("v1.2", official.commit(defaultBranch), true)
	official.commit(defaultBranch)
	// Still one after it has been fetched.
	for range 2 {
		wantCheck(ctx, t, Check{Available: true, Version: "v1.2"})
	}
	if err := UpdateTemplates(ctx, false, true, ""); err != nil {
		t.Fatal(err)
	}
	wantTemplates(t, "v1.2", "")
	if got := Templates(); got != (Check{Version: "v1.2"}) {
		t.Errorf("after the update Templates() = %+v", got)
	}
	wantCheck(ctx, t, Check{Version: "v1.2"})
}

func TestTemplatesVersionByName(t *testing.T) {
	ctx, official, _ := setUpTemplates(t)
	commit := official.commit(defaultBranch)
	official.tag("v1.2", official.commit(defaultBranch), true)
	feature := official.commit("feature")

	short := func(hash plumbing.Hash) string { return hash.String()[:7] }
	for _, tt := range []struct{ spec, want string }{
		{"v1.2", "v1.2"},
		{short(commit), "HEAD commit " + short(commit)},
		{"v1.1", "v1.1"},
		{"feature", "feature commit " + short(feature)},
		{"main", "v1.2"},
	} {
		if err := UpdateTemplates(ctx, false, true, tt.spec); err != nil {
			t.Fatalf("%s: %v", tt.spec, err)
		}
		wantTemplates(t, tt.want, "")
	}

	if err := UpdateTemplates(ctx, false, true, "typo"); !errors.Is(err, errNoSuchVersion) {
		t.Errorf("updating to a version that doesn't exist: %v", err)
	}
	wantTemplates(t, "v1.2", "")
}

func TestTemplatesFromFork(t *testing.T) {
	ctx, _, fork := setUpTemplates(t)
	if err := UpdateTemplates(ctx, false, true, "main"); err != nil {
		t.Fatal(err)
	}

	// Looking at a fork changes nothing yet, nor does one that doesn't exist.
	if u, err := findTemplatesUpdate(ctx, "someuser@", func(string, ...any) {}); err != nil || !u.available || u.target != "fork-1" {
		t.Fatalf("the fork's version: %+v, %v", u, err)
	}
	if err := UpdateTemplates(ctx, false, true, "nobody@"); err == nil {
		t.Error("updating from a fork that doesn't exist succeeded")
	}
	wantTemplates(t, "v1.1", "")
	wantCheck(ctx, t, Check{Version: "v1.1"})

	if err := UpdateTemplates(ctx, false, true, "someuser@"); err != nil {
		t.Fatal(err)
	}
	wantTemplates(t, "fork-1", forkSlug)

	// An update that names no repo stays with the fork.
	fork.tag("fork-2", fork.commit(defaultBranch), false)
	wantCheck(ctx, t, Check{Available: true, Version: "fork-2"})
	if err := UpdateTemplates(ctx, false, true, ""); err != nil {
		t.Fatal(err)
	}
	wantTemplates(t, "fork-2", forkSlug)

	if err := UpdateTemplates(ctx, false, true, "@"); err != nil {
		t.Fatal(err)
	}
	wantTemplates(t, "v1.1", "")
}
