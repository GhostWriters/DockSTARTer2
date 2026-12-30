package appenv

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/paths"
)

// warnCapture records the messages of warnings, one per line logged.
type warnCapture struct{ got []string }

func (h *warnCapture) Enabled(context.Context, slog.Level) bool { return true }
func (h *warnCapture) Handle(_ context.Context, r slog.Record) error {
	if r.Level == slog.LevelWarn {
		h.got = append(h.got, r.Message)
	}
	return nil
}
func (h *warnCapture) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *warnCapture) WithGroup(string) slog.Handler      { return h }

// TestNoteImageSource checks the switch warning: none on the first merge, none
// while the source stays the same, none for an empty config folder, and one
// when the source changes and the config folder holds files, also from no
// record, which counts as the default image. An app without a .folders file, as here, has
// it too, and each instance has its own.
func TestNoteImageSource(t *testing.T) {
	origState, origTemplates := paths.StateHomeOverride, paths.TemplatesDirOverride
	paths.StateHomeOverride, paths.TemplatesDirOverride = t.TempDir(), t.TempDir()
	defer func() { paths.StateHomeOverride, paths.TemplatesDirOverride = origState, origTemplates }()
	capture := &warnCapture{}
	prev := slog.Default()
	slog.SetDefault(slog.New(capture))
	defer slog.SetDefault(prev)

	compose := t.TempDir()
	appdata := filepath.Join(compose, "appdata")
	setConfigFolder := func(folder string) {
		if err := os.WriteFile(filepath.Join(compose, constants.EnvFileName), []byte("DOCKER_VOLUME_CONFIG='"+filepath.ToSlash(folder)+"'\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	setConfigFolder(appdata)
	tmpl := filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, "qbit")
	if err := os.MkdirAll(tmpl, 0o755); err != nil {
		t.Fatal(err)
	}
	conf := config.AppConfig{ComposeDir: compose}
	ctx := context.Background()
	// note merges app with source and returns the switch warnings: other warnings,
	// such as SetPermissions' about the temp folder being outside home on
	// Linux, don't count.
	note := func(app, source string) int {
		capture.got = nil
		NoteImageSource(ctx, app, source, conf)
		capture.got = slices.DeleteFunc(capture.got, func(msg string) bool { return !strings.Contains(msg, " now runs ") })
		return len(capture.got)
	}

	if n := note("QBIT", ""); n != 0 {
		t.Errorf("first merge warned %d times, want 0", n)
	}
	if n := note("QBIT", ""); n != 0 {
		t.Errorf("unchanged source warned %d times, want 0", n)
	}
	if err := os.MkdirAll(filepath.Join(appdata, "qbit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if n := note("QBIT", "hotio"); n != 0 {
		t.Errorf("switch with an empty config folder warned %d times, want 0", n)
	}
	if err := os.WriteFile(filepath.Join(appdata, "qbit", "settings.conf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := note("QBIT", ""); n != 1 {
		t.Fatalf("switch with settings warned %d times, want 1", n)
	}
	if msg := capture.got[0]; !strings.Contains(msg, "its default image instead of the 'hotio' image") {
		t.Errorf("warning = %q, want it to name both images", msg)
	}
	if n := note("QBIT", ""); n != 0 {
		t.Errorf("warned again for the same source: %d times", n)
	}
	// Before image sources every app ran its default image, so no record yet
	// counts as that.
	if err := os.Remove(filepath.Join(paths.GetInstanceDir("qbit"), imageSourceFile)); err != nil {
		t.Fatal(err)
	}
	if n := note("QBIT", "hotio"); n != 1 {
		t.Fatalf("first record with settings warned %d times, want 1", n)
	}
	if msg := capture.got[0]; !strings.Contains(msg, "the 'hotio' image instead of its default image") {
		t.Errorf("warning = %q, want it to name both images", msg)
	}
	if n := note("QBIT__4K", "hotio"); n != 0 {
		t.Errorf("an instance without settings warned %d times, want 0", n)
	}
	if err := os.MkdirAll(filepath.Join(appdata, "qbit__4k", "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if n := note("QBIT__4K", ""); n != 1 {
		t.Errorf("an instance with settings warned %d times, want 1", n)
	}
	setConfigFolder("")
	if n := note("QBIT", ""); n != 1 {
		t.Errorf("switch without a known config folder warned %d times, want 1", n)
	}
}
