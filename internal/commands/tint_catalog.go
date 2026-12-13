package commands

import (
	"context"
	"os"
	"strings"

	"DockSTARTer2/internal/paths"
)

// TintEntry is one scheme a tint picker can offer.
type TintEntry struct {
	Source                                   string // "embedded", "user", or "repo"
	Slug, Name, Variant, Author, Description string
	HasBase16, HasBase24                     bool
	// Hues are the hues it's known by (see TintHueNames), and Kind its
	// colors' kind (TintKindMonochrome or TintKindMultiColor).
	Hues []string
	Kind string
}

// Ref returns the config.AnsiElementColors.Tint reference that selects e:
// its base24 file when it has one (see RefFor).
func (e TintEntry) Ref() string { return e.RefFor("") }

// RefFor returns the reference that selects e's file for system ("base16"
// or "base24"), or Ref's choice when system is "" or e has no file for it,
// naming the system the way tinty does, e.g. "repo:base24-dracula".
func (e TintEntry) RefFor(system string) string {
	return e.Source + ":" + e.system(system) + "-" + e.Slug
}

// TintRefSlug returns the scheme name a reference selects, as the Tint list
// shows it: "alien-blood" for "repo:base24-alien-blood". Any other form
// comes back as it is.
func TintRefSlug(ref string) string {
	_, rest, ok := strings.Cut(ref, ":")
	if !ok {
		return ref
	}
	for _, system := range []string{"base16-", "base24-"} {
		if slug, found := strings.CutPrefix(rest, system); found {
			return slug
		}
	}
	return ref
}

// Selects reports whether ref selects one of e's files, whichever system.
func (e TintEntry) Selects(ref string) bool {
	return e.HasBase24 && ref == e.Source+":base24-"+e.Slug || e.HasBase16 && ref == e.Source+":base16-"+e.Slug
}

// system returns the system of the file RefFor(system) selects.
func (e TintEntry) system(system string) string {
	switch {
	case system == "base16" && e.HasBase16:
		return "base16"
	case system == "base24" && e.HasBase24:
		return "base24"
	case e.HasBase24:
		return "base24"
	}
	return "base16"
}

// SourceURL returns the upstream GitHub URL of the repo scheme file Ref
// selects, or "" for any other source.
func (e TintEntry) SourceURL() string { return e.SourceURLFor("") }

// SourceURLFor returns the upstream GitHub URL of the repo scheme file
// RefFor(system) selects, or "" for any other source.
func (e TintEntry) SourceURLFor(system string) string {
	if e.Source != "repo" {
		return ""
	}
	return tintSchemeURL(e.system(system), e.Slug)
}

// TintRepoCloned reports whether the tinted-theming schemes repo has
// already been downloaded.
func TintRepoCloned() bool {
	_, err := os.Stat(paths.GetTintedThemingSchemesDir())
	return err == nil
}

// DownloadTintRepo downloads the tinted-theming schemes repo if it isn't
// already present.
func DownloadTintRepo(ctx context.Context) error {
	_, err := ensureTintedThemingSchemesRepo(ctx)
	return err
}

// TintCatalog returns every bundled and user scheme, plus the repo's when it
// has already been downloaded (it is never downloaded here), each source
// sorted by slug.
func TintCatalog(ctx context.Context) ([]TintEntry, error) {
	sources := []string{"embedded", "user"}
	if TintRepoCloned() {
		sources = append(sources, "repo")
	}
	var entries []TintEntry
	for _, source := range sources {
		rows, err := tintTableRows(ctx, source, tintFilter{})
		if err != nil {
			return entries, err
		}
		for _, r := range rows {
			entries = append(entries, TintEntry(r))
		}
	}
	return entries, nil
}

// TintMatcher parses query the way --tint-list and --tint-table parse their
// search argument and returns whether an entry matches it.
func TintMatcher(query string) (func(TintEntry) bool, error) {
	return TintSearch{Query: query}.Matcher()
}

// TintSearch is a scheme search: Query as --tint-list parses it, narrowed
// to Variant ("light" or "dark") and System ("base16" or "base24") when
// set. Partial matches each term anywhere in a field rather than as whole
// words.
type TintSearch struct {
	Query, Variant, System string
	Partial                bool
}

// Matcher returns whether an entry matches the search.
func (q TintSearch) Matcher() (func(TintEntry) bool, error) {
	f, err := parseTintFilter(q.Query)
	if err != nil {
		return nil, err
	}
	if q.System != "" {
		if f.System != "" && f.System != q.System {
			return func(TintEntry) bool { return false }, nil
		}
		f.System = q.System
	}
	return func(e TintEntry) bool {
		if q.Variant != "" && !strings.EqualFold(e.Variant, q.Variant) {
			return false
		}
		if !f.matchesSystem(e.HasBase16, e.HasBase24) {
			return false
		}
		if q.Partial {
			return f.containsTerms(e.Slug, e.Name, e.Variant, e.Author, e.Description)
		}
		return f.matchesTerms(e.Slug, e.Name, e.Variant, e.Author, e.Description)
	}, nil
}

// WordMatcher returns whether an entry's fields match query: every
// comma-separated term in some field, as whole words, or anywhere in a word
// when partial -- TintSearch's matching without its scheme options.
func WordMatcher(query string, partial bool) func(fields ...string) bool {
	var f tintFilter
	for _, term := range strings.Split(query, ",") {
		if term = strings.ToLower(strings.TrimSpace(term)); term != "" {
			f.Terms = append(f.Terms, term)
		}
	}
	if partial {
		return f.containsTerms
	}
	return f.matchesTerms
}
