package console

import (
	"path/filepath"
	"strings"
	"testing"
)

func contains(s, part string) bool { return strings.Contains(s, part) }

// nativePath joins segments to an absolute path of this system.
func nativePath(segments ...string) string {
	return string(filepath.Separator) + filepath.Join(segments...)
}

func TestFormatFileNameWithoutPath(t *testing.T) {
	if got, want := FormatFileName(".env", ""), "{{|File|}}.env{{[-]}}"; got != want {
		t.Errorf("FormatFileName without a path = %q, want %q", got, want)
	}
}
