package commands

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"DockSTARTer2/internal/assets"
	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/paths"
)

// TintEntry is a scheme that can be a tint.
type TintEntry struct {
	Source                                   string // "embedded", "user", or "repo"
	Slug, Name, Variant, Author, Description string // see config.Base16SchemeMeta
	HasBase16, HasBase24                     bool   // the systems it has a file for
	Hues                                     []string
	Kind                                     string // TintKindMonochrome or TintKindMultiColor
}

// Ref returns the reference that selects e (see config.AnsiElementColors), its base24
// file if it has one.
func (e TintEntry) Ref() string { return e.RefFor("") }

// RefFor returns the reference that selects e's file for a system, "base16" or
// "base24", or Ref's if it has none for that.
func (e TintEntry) RefFor(system string) string {
	return e.Source + ":" + e.system(system) + "-" + e.Slug
}

// Selects reports whether ref selects one of e's files, whichever system.
func (e TintEntry) Selects(ref string) bool {
	return e.HasBase24 && ref == e.RefFor("base24") || e.HasBase16 && ref == e.RefFor("base16")
}

// system returns the system of the file RefFor selects.
func (e TintEntry) system(system string) string {
	if e.HasBase24 && (system != "base16" || !e.HasBase16) {
		return "base24"
	}
	return "base16"
}

// SourceURLFor returns the page on GitHub of the file that RefFor selects, or "" for
// one that isn't from the schemes repo.
func (e TintEntry) SourceURLFor(system string) string {
	if e.Source != "repo" {
		return ""
	}
	return repoTintURL(e.system(system), e.Slug)
}

// describe adds what the scheme's file says.
func (e *TintEntry) describe(data []byte) error {
	meta, err := config.ParseBase16SchemeMeta(data)
	if err != nil {
		return fmt.Errorf("the scheme '%s:%s' can't be read: %w", e.Source, e.Slug, err)
	}
	e.Name, e.Variant, e.Author, e.Description = meta.Name, meta.Variant, meta.Author, meta.Description
	if !e.HasBase16 && !e.HasBase24 {
		e.HasBase24 = meta.System == "base24"
		e.HasBase16 = !e.HasBase24
	}
	e.Hues, e.Kind = tintHues(e.Slug, data)
	return nil
}

// TintRefSlug returns the scheme name in a reference, as TintEntry.Slug has it:
// "alien-blood" for "repo:base24-alien-blood". Any other form comes back as it is.
func TintRefSlug(ref string) string {
	if _, name, ok := strings.Cut(ref, ":"); ok {
		if slug, systems := splitTintName(name); len(systems) == 1 {
			return slug
		}
	}
	return ref
}

// tintEntries returns the schemes of a source, sorted by slug. The error is about what
// can't be read of them, which is left out. Those of the schemes repo, which is
// downloaded if needed, only have their description with describe: there are hundreds
// of files to read for it.
func tintEntries(ctx context.Context, source string, describe bool) ([]TintEntry, error) {
	if source == "repo" {
		return repoTintEntries(ctx, describe)
	}
	slugs, err := assets.ListTintThemes()
	read := assets.GetTintTheme
	if source == "user" {
		folder := paths.GetTintsDir()
		slugs, err = schemeFiles(folder)
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		read = func(slug string) ([]byte, error) { return os.ReadFile(filepath.Join(folder, slug+".yaml")) }
	}
	problems := []error{err}
	slices.Sort(slugs)
	var entries []TintEntry
	for _, slug := range slugs {
		e := TintEntry{Source: source, Slug: slug}
		data, err := read(slug)
		if err == nil {
			err = e.describe(data)
		}
		if err != nil {
			problems = append(problems, err)
			continue
		}
		entries = append(entries, e)
	}
	return entries, errors.Join(problems...)
}

func repoTintEntries(ctx context.Context, describe bool) ([]TintEntry, error) {
	if err := DownloadTintRepo(ctx); err != nil {
		return nil, err
	}
	found := map[string]*TintEntry{}
	var problems []error
	for _, system := range []string{"base16", "base24"} {
		slugs, err := schemeFiles(filepath.Join(paths.GetTintedThemingSchemesDir(), system))
		problems = append(problems, err)
		for _, slug := range slugs {
			if found[slug] == nil {
				found[slug] = &TintEntry{Source: "repo", Slug: slug}
			}
			if system == "base16" {
				found[slug].HasBase16 = true
			} else {
				found[slug].HasBase24 = true
			}
		}
	}
	entries := make([]TintEntry, 0, len(found))
	for _, slug := range slices.Sorted(maps.Keys(found)) {
		e := *found[slug]
		if describe {
			data, err := os.ReadFile(repoTintFile(e.system(""), slug))
			if err == nil {
				err = e.describe(data)
			}
			if err != nil {
				problems = append(problems, err)
				continue
			}
		}
		entries = append(entries, e)
	}
	return entries, errors.Join(problems...)
}

// schemeFiles returns the names of the scheme files in a folder, without ".yaml".
func schemeFiles(folder string) ([]string, error) {
	files, err := os.ReadDir(folder)
	var names []string
	for _, file := range files {
		if name, ok := strings.CutSuffix(file.Name(), ".yaml"); ok && !file.IsDir() {
			names = append(names, name)
		}
	}
	return names, err
}

// tintsOf returns the schemes of some sources (see tintEntries).
func tintsOf(ctx context.Context, sources []string, describe bool) ([]TintEntry, error) {
	var all []TintEntry
	var problems []error
	for _, source := range sources {
		entries, err := tintEntries(ctx, source, describe)
		all = append(all, entries...)
		problems = append(problems, err)
	}
	return all, errors.Join(problems...)
}

// TintCatalog returns the built-in schemes, the user's, and those of the schemes repo
// if that's been downloaded. The error is about what can't be read of them, which is
// left out.
func TintCatalog(ctx context.Context) ([]TintEntry, error) {
	sources := []string{"embedded", "user"}
	if TintRepoCloned() {
		sources = append(sources, "repo")
	}
	return tintsOf(ctx, sources, true)
}

// wordSearch is a search for words, all of which must be found.
type wordSearch struct {
	terms []string // in lower case
	// partial has them found anywhere in a text, not only as whole words.
	partial bool
}

// newWordSearch returns a search for the words in query, separated by commas.
func newWordSearch(query string, partial bool) wordSearch {
	search := wordSearch{partial: partial}
	for _, term := range strings.Split(query, ",") {
		if !partial {
			term = strings.Join(textWords(term), " ")
		}
		if term = strings.ToLower(strings.TrimSpace(term)); term != "" {
			search.terms = append(search.terms, term)
		}
	}
	return search
}

// textWords returns the words in text: "ayu" is one of "Ayu-Dark", but not of "Mayush".
func textWords(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// matches reports whether each term is in one of texts. The words of a term such as
// "ayu-dark" have to be there next to each other.
func (s wordSearch) matches(texts ...string) bool {
	searched := make([]string, len(texts))
	for i, text := range texts {
		if !s.partial {
			text = " " + strings.Join(textWords(text), " ") + " "
		}
		searched[i] = strings.ToLower(text)
	}
	for _, term := range s.terms {
		if !s.partial {
			term = " " + term + " "
		}
		if !slices.ContainsFunc(searched, func(text string) bool { return strings.Contains(text, term) }) {
			return false
		}
	}
	return true
}

// WordMatcher returns whether some texts have all words in query, which are separated
// by commas: as whole words, or anywhere if partial.
func WordMatcher(query string, partial bool) func(texts ...string) bool {
	return newWordSearch(query, partial).matches
}

// TintSearch is a search for schemes: those with all words in Query, separated by
// commas, somewhere in what's known about them.
type TintSearch struct {
	Query   string
	Partial bool   // finds the words anywhere, not only as whole words
	Variant string // "light" or "dark", "" for any
	System  string // "base16" or "base24", which can also be a word in Query; "" for any
}

// Matcher returns whether a scheme is one the search finds. The error is about a query
// that no scheme can match.
func (s TintSearch) Matcher() (func(TintEntry) bool, error) {
	words, system, err := s.split()
	if err != nil {
		return nil, err
	}
	return func(e TintEntry) bool {
		return e.has(system) && (s.Variant == "" || strings.EqualFold(e.Variant, s.Variant)) &&
			words.matches(e.Slug, e.Name, e.Variant, e.Author, e.Description)
	}, nil
}

// split returns the words to look for, and the system that Query or System names.
func (s TintSearch) split() (words wordSearch, system string, err error) {
	words, system = newWordSearch(s.Query, s.Partial), s.System
	words.terms = slices.DeleteFunc(words.terms, func(term string) bool {
		if term != "base16" && term != "base24" {
			return false
		}
		if system != "" && system != term {
			err = errors.New("a scheme can't be both base16 and base24")
		}
		system = term
		return true
	})
	return words, system, err
}

// has reports whether e has a file for a system, "" being any.
func (e TintEntry) has(system string) bool {
	return system == "" || system == "base24" && e.HasBase24 || system == "base16" && e.HasBase16
}

// tintSources are the sources that --tint-list and --tint-table show.
var tintSources = []string{"embedded", "repo", "user"}

// parseTintQuery returns the sources that the arguments of --tint-list and
// --tint-table name, such as "user:", and the search for the other words in them.
func parseTintQuery(args []string) (sources []string, search TintSearch, err error) {
	var words []string
	for _, word := range strings.Split(strings.Join(args, ","), ",") {
		word = strings.TrimSpace(word)
		source, ok := strings.CutSuffix(word, ":")
		switch {
		case !ok:
			words = append(words, word)
		case source == "all" || slices.Contains(tintSources, source):
			sources = append(sources, source)
		default:
			return nil, search, fmt.Errorf("unknown source '%s': it must be repo:, user:, embedded:, or all:", word)
		}
	}
	if len(sources) == 0 {
		sources = []string{"all"}
	}
	return inOrder(tintSources, sources), TintSearch{Query: strings.Join(words, ",")}, nil
}
