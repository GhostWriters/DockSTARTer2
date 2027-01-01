//go:build !windows

package sessionlocks

import (
	"io"
	"testing"
	"time"
)

func TestCollectAnswers(t *testing.T) {
	const (
		name   = "\x1bP>|WezTerm 20240203\x1b\\"
		conPTY = "\x1b[?61;6;7;22;23;24;28;32;42c"
		other  = "\x1b[?65;4;6;18;22c"
	)
	for _, tc := range []struct {
		desc string
		in   []string
		want terminalAnswers
	}{
		{"a terminal of its own", []string{name + other}, terminalAnswers{"WezTerm 20240203", false}},
		{"one that doesn't say its name", []string{other}, terminalAnswers{"", false}},
		{"answers in pieces", []string{name[:7], name[7:] + other[:5], other[5:]}, terminalAnswers{"WezTerm 20240203", false}},
		{"behind ConPTY, which answers first", []string{conPTY, name}, terminalAnswers{"WezTerm 20240203", true}},
		{"behind ConPTY, the name in time", []string{name + conPTY}, terminalAnswers{"WezTerm 20240203", true}},
		{"behind ConPTY, the name in pieces", []string{conPTY + name[:9], name[9 : len(name)-1], name[len(name)-1:]}, terminalAnswers{"WezTerm 20240203", true}},
		{"ConPTY without a name", []string{conPTY}, terminalAnswers{"", true}},
		{"no answer", nil, terminalAnswers{}},
	} {
		r, w := io.Pipe()
		sent := make(chan struct{})
		go func() {
			defer close(sent)
			for _, s := range tc.in {
				_, _ = io.WriteString(w, s)
			}
		}()
		if got := collectAnswers(r, 50*time.Millisecond); got != tc.want {
			t.Errorf("%s: %+v; want %+v", tc.desc, got, tc.want)
		}
		select {
		case <-sent:
		case <-time.After(time.Second):
			t.Errorf("%s: an answer was left unread", tc.desc)
		}
		r.Close()
	}
}
