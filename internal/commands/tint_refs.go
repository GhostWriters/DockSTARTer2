package commands

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/console"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/update"
)

// The tinted-theming project's repo with the schemes of "repo:" references. A clone of
// it is made when one is first needed, and then never updated: to have newer schemes,
// remove its folder.
const (
	tintRepo       = "tinted-theming/schemes"
	tintRepoBranch = "spec-0.11"
	tintRepoURL    = "https://github.com/" + tintRepo
)

// TintRepoCloned reports whether there is a clone of the schemes repo.
func TintRepoCloned() bool {
	_, err := os.Stat(paths.GetTintedThemingSchemesDir())
	return err == nil
}

// DownloadTintRepo makes the clone of the schemes repo, unless there is one.
func DownloadTintRepo(ctx context.Context) error {
	if TintRepoCloned() {
		return nil
	}
	if err := update.CloneRepo(ctx, tintRepoURL, tintRepoBranch, paths.GetTintedThemingSchemesDir()); err != nil {
		return fmt.Errorf("Failed to download %s: %w", tintRepoURL, err)
	}
	return nil
}

// tintedThemingLink names the project the schemes come from, with a link to its repo.
func tintedThemingLink() string {
	return console.FormatLink("ApplicationName", "tinted-theming", tintRepoURL)
}

// repoTintFile returns the file of a scheme in the clone of the schemes repo.
func repoTintFile(system, slug string) string {
	return filepath.Join(paths.GetTintedThemingSchemesDir(), system, slug+".yaml")
}

// repoTintURL returns the page of a scheme's file in the schemes repo.
func repoTintURL(system, slug string) string {
	return tintRepoURL + "/blob/" + tintRepoBranch + "/" + system + "/" + slug + ".yaml"
}

// localTints are the sources besides the schemes repo that have schemes by name, in
// the order they're searched.
var localTints = []struct {
	source string
	read   func(slug string) ([]byte, error)
}{
	{"user", func(slug string) ([]byte, error) {
		return os.ReadFile(filepath.Join(paths.GetTintsDir(), slug+".yaml"))
	}},
	{"embedded", assets.GetTintTheme},
}

// splitTintName returns a scheme's slug, and the systems it's looked for in: the one
// its name starts with, as in tinty's "base16-mocha", or else base24, which has bright
// colors of its own, then base16.
func splitTintName(name string) (slug string, systems []string) {
	for _, system := range []string{"base24", "base16"} {
		if slug, ok := strings.CutPrefix(name, system+"-"); ok {
			return slug, []string{system}
		}
	}
	return name, []string{"base24", "base16"}
}

// readLocalTint reads the scheme with the given name, or, for one that starts with a
// system, the rest of it: the files are named by the slug alone.
func readLocalTint(read func(slug string) ([]byte, error), name string) ([]byte, error) {
	data, err := read(name)
	if slug, _ := splitTintName(name); errors.Is(err, fs.ErrNotExist) && slug != name {
		return read(slug)
	}
	return data, err
}

// readRepoTint reads a scheme from the schemes repo, downloading that first if needed.
func readRepoTint(ctx context.Context, name string) ([]byte, error) {
	if err := DownloadTintRepo(ctx); err != nil {
		return nil, err
	}
	slug, systems := splitTintName(name)
	for _, system := range systems {
		data, err := os.ReadFile(repoTintFile(system, slug))
		if !errors.Is(err, fs.ErrNotExist) {
			return data, err
		}
	}
	return nil, fmt.Errorf("there's no scheme '%s' in %s/tree/%s", name, tintRepoURL, tintRepoBranch)
}

// ReadTint returns the content of the scheme file a tint setting refers to (see
// config.AnsiElementColors).
func ReadTint(ctx context.Context, ref string) ([]byte, error) {
	source, name, ok := strings.Cut(ref, ":")
	switch {
	case !ok: // from before references had sources
		return readRepoTint(ctx, ref)
	case source == "repo":
		return readRepoTint(ctx, name)
	case source == "file":
		return os.ReadFile(name)
	}
	for _, local := range localTints {
		if local.source == source {
			data, err := readLocalTint(local.read, name)
			if source == "embedded" && err != nil {
				names, _ := assets.ListTintThemes()
				err = fmt.Errorf("the only built-in schemes are: %s", strings.Join(names, ", "))
			}
			return data, err
		}
	}
	return nil, fmt.Errorf("unknown source '%s:': it must be file:, user:, embedded:, or repo:", source)
}

// findTint returns the reference to save for a --tint argument, with the content of
// its scheme file. Whatever happens later, that keeps its meaning: it has the full path
// of a file, or else its source and system. An argument without a source is searched
// for in the user's schemes, the built-in ones, then the schemes repo.
func findTint(ctx context.Context, arg string) (ref string, data []byte, err error) {
	ref = arg
	source, name, ok := strings.Cut(arg, ":")
	switch {
	case !ok:
		ref = "repo:" + arg
		for _, local := range localTints {
			data, err := readLocalTint(local.read, arg)
			if err == nil {
				return CanonicalTintRef(local.source + ":" + arg), data, nil
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return "", nil, err
			}
		}
	case source == "file":
		if name, err = filepath.Abs(name); err != nil {
			return "", nil, err
		}
		ref = "file:" + name
	}
	if data, err = ReadTint(ctx, ref); err != nil {
		return "", nil, err
	}
	return CanonicalTintRef(ref), data, nil
}

func init() {
	config.TintRefMigrationHook = CanonicalTintRef
}

// CanonicalTintRef returns ref as it's saved, with the scheme's system before its name:
// "embedded:base24-ansi" for "embedded:ansi", "repo:base24-dracula" for "repo:dracula",
// or for a "dracula" from before references had sources. That only takes files that are
// here already. Without the scheme's, and for a "file:" reference, it's ref itself.
func CanonicalTintRef(ref string) string {
	source, name, ok := strings.Cut(ref, ":")
	if !ok {
		source, name = "repo", ref
	}
	slug, systems := splitTintName(name)
	switch {
	case source == "file":
		return ref
	case len(systems) == 1:
		return source + ":" + name
	case source == "repo":
		for _, system := range systems {
			if _, err := os.Stat(repoTintFile(system, slug)); err == nil {
				return source + ":" + system + "-" + slug
			}
		}
	}
	for _, local := range localTints {
		if local.source != source {
			continue
		}
		if data, err := local.read(name); err == nil {
			if meta, err := config.ParseBase16SchemeMeta(data); err == nil && (meta.System == "base16" || meta.System == "base24") {
				return source + ":" + meta.System + "-" + name
			}
		}
	}
	return ref
}

// formatTintRef shows a reference with a link to its file, on GitHub for one of the
// schemes repo. The built-in ones have none.
func formatTintRef(ref string) string {
	source, name, _ := strings.Cut(CanonicalTintRef(ref), ":")
	slug, systems := splitTintName(name)
	switch {
	case source == "file":
		return console.FormatFilePath(name)
	case source == "user":
		folder := paths.GetTintsDir()
		file := filepath.Join(folder, name+".yaml")
		if _, err := os.Stat(file); err != nil {
			file = filepath.Join(folder, slug+".yaml")
		}
		return console.FormatUserFilePath(folder, file)
	case source == "repo" && len(systems) == 1:
		return console.FormatLink("Var", console.Literal(ref), repoTintURL(systems[0], slug))
	}
	return "{{|Var|}}" + console.Literal(ref) + "{{[-]}}"
}
