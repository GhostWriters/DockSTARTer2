package tui

import (
	"context"
	"testing"

	"DockSTARTer2/internal/paths"
)

// TestVarValueOptionsUseDefault checks that Set Value offers the variable's
// default after the original value, not the original value twice.
func TestVarValueOptionsUseDefault(t *testing.T) {
	tempDir := t.TempDir()
	origState, origTemplates := paths.StateHomeOverride, paths.TemplatesDirOverride
	paths.StateHomeOverride, paths.TemplatesDirOverride = tempDir, tempDir
	defer func() {
		paths.StateHomeOverride, paths.TemplatesDirOverride = origState, origTemplates
	}()

	opts := varValueOptions(context.Background(), "", "NONEXISTENTAPP", "NONEXISTENTAPP__PORT_8080", "'9999'", nil)
	if len(opts) < 2 {
		t.Fatalf("got %d options; want at least 2", len(opts))
	}
	if opts[0].Display != "Original Value" || opts[0].Value != "'9999'" {
		t.Errorf("opts[0] = %q %q; want Original Value '9999'", opts[0].Display, opts[0].Value)
	}
	if opts[1].Display != "Default Value" || opts[1].Value != "'8080'" {
		t.Errorf("opts[1] = %q %q; want Default Value '8080'", opts[1].Display, opts[1].Value)
	}
}
