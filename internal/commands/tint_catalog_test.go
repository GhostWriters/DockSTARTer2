package commands

import (
	"slices"
	"testing"
)

func TestTintSearchMatcher(t *testing.T) {
	dracula := TintEntry{Slug: "dracula", Name: "Dracula", Variant: "dark", Author: "clach04", HasBase16: true, HasBase24: true}
	alucard := TintEntry{Slug: "alucard", Name: "Alucard", Variant: "light", Author: "clach04", Description: "Alucard Classic - Dracula light", HasBase24: true}
	light := TintEntry{Slug: "github", Name: "Github", Variant: "light", Author: "Defman21", HasBase16: true}
	tests := []struct {
		name   string
		search TintSearch
		entry  TintEntry
		want   bool
	}{
		{"whole word", TintSearch{Query: "dracula"}, dracula, true},
		{"partial off", TintSearch{Query: "drac"}, dracula, false},
		{"partial on", TintSearch{Query: "drac", Partial: true}, dracula, true},
		{"partial every term", TintSearch{Query: "drac, zzz", Partial: true}, dracula, false},
		{"description word", TintSearch{Query: "dracula"}, alucard, true},
		{"description partial", TintSearch{Query: "drac", Partial: true}, alucard, true},
		{"description partial off", TintSearch{Query: "drac"}, alucard, false},
		{"description with variant", TintSearch{Query: "dracula", Variant: "dark"}, alucard, false},
		{"variant match", TintSearch{Variant: "dark"}, dracula, true},
		{"variant mismatch", TintSearch{Variant: "light"}, dracula, false},
		{"system base24", TintSearch{System: "base24"}, dracula, true},
		{"system base24 missing", TintSearch{System: "base24"}, light, false},
		{"system agrees with query", TintSearch{Query: "base16", System: "base16"}, light, true},
	}
	for _, tt := range tests {
		match, err := tt.search.Matcher()
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := match(tt.entry); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
	for _, search := range []TintSearch{{Query: "base16", System: "base24"}, {Query: "base16,base24"}} {
		if _, err := search.Matcher(); err == nil {
			t.Errorf("%+v: no error about a scheme of two systems", search)
		}
	}
}

func TestWordMatcher(t *testing.T) {
	for _, tt := range []struct {
		query   string
		partial bool
		want    bool
	}{
		{"", false, true},
		{" , ", false, true},
		{"ayu", false, true},
		{"AYU, dark", false, true},
		{"ayu-dark", false, true},
		{"dark ayu", false, false},
		{"dark ayu", true, false},
		{"yu", false, false},
		{"yu", true, true},
		{"yu-d", true, true},
		{"a theme", true, true},
		{"ayu, light", false, false},
	} {
		if got := WordMatcher(tt.query, tt.partial)("Ayu-Dark", "It's a theme."); got != tt.want {
			t.Errorf("WordMatcher(%q, %v) = %v, want %v", tt.query, tt.partial, got, tt.want)
		}
	}
}

func TestParseTintQuery(t *testing.T) {
	for _, tt := range []struct {
		args    []string
		sources []string
		query   string
	}{
		{nil, tintSources, ""},
		{[]string{"all:"}, tintSources, ""},
		{[]string{"user:", "ayu"}, []string{"user"}, "ayu"},
		{[]string{"ayu,user:,dark", "embedded:"}, []string{"embedded", "user"}, "ayu,dark"},
	} {
		sources, search, err := parseTintQuery(tt.args)
		if err != nil || !slices.Equal(sources, tt.sources) || search.Query != tt.query {
			t.Errorf("parseTintQuery(%q) = %v, %q, %v; want %v, %q", tt.args, sources, search.Query, err, tt.sources, tt.query)
		}
	}
	if _, _, err := parseTintQuery([]string{"tinty:"}); err == nil {
		t.Error("no error for an unknown source")
	}
}

func TestTintEntrySourceURL(t *testing.T) {
	cases := []struct {
		e            TintEntry
		system, want string
	}{
		{TintEntry{Source: "repo", Slug: "dracula", HasBase16: true, HasBase24: true}, "", repoTintURL("base24", "dracula")},
		{TintEntry{Source: "repo", Slug: "dracula", HasBase16: true, HasBase24: true}, "base16", repoTintURL("base16", "dracula")},
		{TintEntry{Source: "repo", Slug: "mocha", HasBase16: true}, "base24", repoTintURL("base16", "mocha")},
		{TintEntry{Source: "user", Slug: "mine", HasBase16: true}, "", ""},
		{TintEntry{Source: "embedded", Slug: "ansi", HasBase16: true}, "", ""},
	}
	for _, c := range cases {
		if got := c.e.SourceURLFor(c.system); got != c.want {
			t.Errorf("%s:%s SourceURLFor(%q) = %q, want %q", c.e.Source, c.e.Slug, c.system, got, c.want)
		}
	}
}

func TestTintEntryRefFor(t *testing.T) {
	both := TintEntry{Source: "repo", Slug: "dracula", HasBase16: true, HasBase24: true}
	only16 := TintEntry{Source: "repo", Slug: "old", HasBase16: true}
	user := TintEntry{Source: "user", Slug: "mine", HasBase16: true}
	tests := []struct {
		e      TintEntry
		system string
		want   string
	}{
		{both, "", "repo:base24-dracula"},
		{both, "base16", "repo:base16-dracula"},
		{both, "base24", "repo:base24-dracula"},
		{only16, "", "repo:base16-old"},
		{only16, "base24", "repo:base16-old"},
		{user, "base16", "user:base16-mine"},
	}
	for _, tt := range tests {
		if got := tt.e.RefFor(tt.system); got != tt.want {
			t.Errorf("%s RefFor(%q) = %q; want %q", tt.e.Slug, tt.system, got, tt.want)
		}
	}
	for ref, want := range map[string]bool{
		"repo:base24-dracula": true,
		"repo:base16-dracula": true,
		"repo:dracula":        false,
		"user:dracula":        false,
	} {
		if got := both.Selects(ref); got != want {
			t.Errorf("Selects(%q) = %v; want %v", ref, got, want)
		}
	}
	if only16.Selects("repo:base24-old") {
		t.Error("Selects(repo:base24-old) for a base16-only scheme = true")
	}
}

func TestCanonicalTintRefEmbedded(t *testing.T) {
	for ref, want := range map[string]string{
		"embedded:ansi":         "embedded:base24-ansi",
		"embedded:base24-ansi":  "embedded:base24-ansi",
		"embedded:nonexistent":  "embedded:nonexistent",
		"file:/some/scheme.yml": "file:/some/scheme.yml",
	} {
		if got := CanonicalTintRef(ref); got != want {
			t.Errorf("CanonicalTintRef(%q) = %q; want %q", ref, got, want)
		}
	}
	if _, err := ReadTint(t.Context(), "embedded:base24-ansi"); err != nil {
		t.Errorf("ReadTint(embedded:base24-ansi): %v", err)
	}
}

// TestTintRefSlug checks a reference gives back the scheme name the Tint
// list shows, for each system, and other forms come back unchanged.
func TestTintRefSlug(t *testing.T) {
	for ref, want := range map[string]string{
		"repo:base24-alien-blood": "alien-blood",
		"embedded:base16-ansi":    "ansi",
		"user:base24-mine":        "mine",
		"repo:other-x":            "repo:other-x",
		"plain":                   "plain",
	} {
		if got := TintRefSlug(ref); got != want {
			t.Errorf("TintRefSlug(%q) = %q, want %q", ref, got, want)
		}
	}
	e := TintEntry{Source: "repo", Slug: "alien-blood", HasBase24: true}
	if got := TintRefSlug(e.Ref()); got != e.Slug {
		t.Errorf("TintRefSlug(Ref()) = %q, want %q", got, e.Slug)
	}
}
