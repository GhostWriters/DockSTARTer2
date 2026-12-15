package classic

import (
	"os"
	"path/filepath"
	"testing"

	"DockSTARTer2/internal/paths"
)

// TestMain draws the status bar the same on every machine: a fixed
// hostname, and no templates, so the template version is "Unknown Version"
// as on CI.
func TestMain(m *testing.M) {
	osHostname = func() (string, error) { return "testhost01", nil }
	dir, err := os.MkdirTemp("", "classic-test")
	if err != nil {
		panic(err)
	}
	paths.TemplatesDirOverride = filepath.Join(dir, "none")
	paths.InvalidateTemplatesVersionCache()
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
