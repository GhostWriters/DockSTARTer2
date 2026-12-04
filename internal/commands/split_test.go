package commands

import (
	"errors"
	"slices"
	"testing"
)

func TestSplitLine(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"-l", []string{"-l"}},
		{"  -c   up  sonarr ", []string{"-c", "up", "sonarr"}},
		{"\t-c\tup", []string{"-c", "up"}},
		{`--env-set=var,"=literal"`, []string{"--env-set=var,=literal"}},
		{`--env-set A="x y"`, []string{"--env-set", "A=x y"}},
		{`--env-set A='x "y" $Z'`, []string{"--env-set", `A=x "y" $Z`}},
		{`--env-set A="${DOCKER_CONFIG_FOLDER}/appdata"`, []string{"--env-set", "A=${DOCKER_CONFIG_FOLDER}/appdata"}},
		{`--env-set A=$HOME`, []string{"--env-set", "A=$HOME"}},
		{`"a \"b\" c\\d \e"`, []string{`a "b" c\d \e`}},
		{`'a \" b'`, []string{`a \" b`}},
		{`a\ b c`, []string{"a b", "c"}},
		{`a\"b`, []string{`a"b`}},
		{`a\`, []string{`a\`}},
		{`--env-get ""`, []string{"--env-get", ""}},
		{`--env-get '' -l`, []string{"--env-get", "", "-l"}},
		{`x"y"'z'w`, []string{"xyzw"}},
		{"héllo wörld", []string{"héllo", "wörld"}},
	} {
		got, err := SplitLine(tc.in)
		if err != nil {
			t.Errorf("SplitLine(%q): %v", tc.in, err)
			continue
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("SplitLine(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSplitLineUnclosedQuote(t *testing.T) {
	for _, in := range []string{`"abc`, `'abc`, `a "b`, `a 'b" c`, `"a\"`} {
		if _, err := SplitLine(in); !errors.Is(err, ErrUnclosedQuote) {
			t.Errorf("SplitLine(%q) error = %v, want ErrUnclosedQuote", in, err)
		}
	}
}

// QuoteWord leaves plain words alone and quotes the rest so SplitLine reads them back.
func TestQuoteWordRoundTrips(t *testing.T) {
	for _, w := range []string{"-c", "sonarr", "A=1", "${X}/y", "", "a b", `a"b`, `a\b`, `a'b`, "a\tb", `\"`, `"=literal"`} {
		q := QuoteWord(w)
		got, err := SplitLine(q)
		if err != nil || len(got) != 1 || got[0] != w {
			t.Errorf("QuoteWord(%q) = %s, splits back to %q (%v)", w, q, got, err)
		}
	}
	for _, w := range []string{"-c", "sonarr", "A=1", "${X}/y"} {
		if q := QuoteWord(w); q != w {
			t.Errorf("QuoteWord(%q) = %s, want it unquoted", w, q)
		}
	}
}
