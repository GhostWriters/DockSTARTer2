package appenv

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStampLastWritten(t *testing.T) {
	original := []string{fileHeaderLines("/home/user/.config/compose/.env", time.Time{})[0], "", "ALLOW_CORS=1"}
	lines := stampLastWritten(original, time.Date(2026, 8, 29, 1, 23, 45, 0, time.Local))

	if len(lines) != 4 {
		t.Fatalf("expected one line inserted, got: %v", lines)
	}
	if lines[0] != original[0] {
		t.Errorf("lines[0] (File:) must be unchanged, got %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "### Last written: ") {
		t.Errorf("lines[1] should be the new Last written line, got %q", lines[1])
	}
	if lines[2] != "" || lines[3] != "ALLOW_CORS=1" {
		t.Errorf("everything after the inserted line should shift down unchanged, got: %v", lines)
	}
	// original must not be mutated.
	if len(original) != 3 {
		t.Errorf("stampLastWritten must not mutate its input, got: %v", original)
	}
}

func TestStampLastWritten_EmptyLines(t *testing.T) {
	var lines []string
	result := stampLastWritten(lines, time.Now()) // must not panic
	if len(result) != 0 {
		t.Errorf("expected empty result for empty input, got: %v", result)
	}
}

func TestStampLastWritten_AlignsWithFileLine(t *testing.T) {
	lines := fileHeaderLines("/home/user/.config/compose/.env", time.Time{})
	lines = stampLastWritten(lines, time.Date(2026, 8, 29, 1, 23, 45, 0, time.Local))

	fileIdx := strings.Index(lines[0], "/home")
	writtenIdx := strings.Index(lines[1], "20") // year prefix of the timestamp
	if fileIdx != writtenIdx {
		t.Errorf("values should start at the same column: File value at %d, Last written value at %d\nline0=%q\nline1=%q", fileIdx, writtenIdx, lines[0], lines[1])
	}
}

func TestWithoutLastWritten(t *testing.T) {
	stamp := "### Last written:   2026-08-29 01:23:45"
	for _, tt := range []struct{ lines, want []string }{
		{[]string{"### File:", stamp, "", "A=1"}, []string{"### File:", "", "A=1"}},
		{[]string{"### File:", "", "A=1"}, []string{"### File:", "", "A=1"}},
		{[]string{"### File:"}, []string{"### File:"}},
		{nil, nil},
	} {
		if got := withoutLastWritten(tt.lines); !slices.Equal(got, tt.want) {
			t.Errorf("withoutLastWritten(%q) = %q, want %q", tt.lines, got, tt.want)
		}
	}
}

// TestLastWrittenIsNoChange checks that a file's lines are the same without the time in
// them, so that Update leaves a file alone that nothing changed in.
func TestLastWrittenIsNoChange(t *testing.T) {
	lines := []string{fileHeaderLines("/path/.env", time.Time{})[0], "", "ALLOW_CORS=1"}
	stamped := stampLastWritten(lines, time.Date(2026, 8, 29, 1, 23, 45, 0, time.Local))
	if got := withoutLastWritten(stamped); !slices.Equal(got, lines) {
		t.Errorf("got %q, want %q", got, lines)
	}
}
