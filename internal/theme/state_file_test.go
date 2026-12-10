package theme

import (
	"os"
	"path/filepath"
	"testing"

	"DockSTARTer2/internal/paths"
)

func TestEnsureThemeExtractedReturnsSource(t *testing.T) {
	origState, origReader := paths.StateHomeOverride, EmbeddedThemeReader
	t.Cleanup(func() { paths.StateHomeOverride, EmbeddedThemeReader = origState, origReader })
	paths.StateHomeOverride = t.TempDir()
	source := []byte("[styles]\nScreen = \"{{[green:black]}}\"\n")
	EmbeddedThemeReader = func(string) ([]byte, error) { return source, nil }

	// Another process's copy of the theme sits in the shared state file.
	stateFile := paths.GetActiveThemeFile()
	if err := os.MkdirAll(filepath.Dir(stateFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stateFile, []byte("[styles]\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	path, data, err := ensureThemeExtracted("Test")
	if err != nil {
		t.Fatal(err)
	}
	if path != stateFile || string(data) != string(source) {
		t.Errorf("got %q, %q; want %q and the source", path, data, stateFile)
	}
	if got, _ := os.ReadFile(stateFile); string(got) != string(source) {
		t.Errorf("state file %q, want the source", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(stateFile))
	if len(entries) != 1 {
		t.Errorf("state folder holds %d entries, want only the theme file", len(entries))
	}
}
