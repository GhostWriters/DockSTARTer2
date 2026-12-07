package appenv

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/paths"
)

func TestNormalizeImageSource(t *testing.T) {
	for in, want := range map[string]string{
		"":          "",
		"  ":        "",
		"default":   "",
		" Default ": "",
		"DEFAULT":   "",
		"hotio":     "hotio",
		" HOTIO ":   "hotio",
		"Lsio":      "lsio",
	} {
		if got := NormalizeImageSource(in); got != want {
			t.Errorf("NormalizeImageSource(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestVariantSuffix checks each file's variant: a copy replaces the untagged
// file, an empty copy skips it, other files fall back to the untagged file, and a
// missing arch file means the image isn't on that arch.
func TestVariantSuffix(t *testing.T) {
	origTemplates := paths.TemplatesDirOverride
	paths.TemplatesDirOverride = t.TempDir()
	defer func() { paths.TemplatesDirOverride = origTemplates }()

	dir := filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName, "qbit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"qbit.yml":                 "services: {}\n",
		"qbit-hotio.yml":           "services: {}\n",
		"qbit.x86_64.yml":          "services: {}\n",
		"qbit.x86_64-hotio.yml":    "services: {}\n",
		"qbit.aarch64.yml":         "services: {}\n",
		"qbit.armv7l.yml":          "services: {}\n",
		"qbit.armv7l-hotio.yml":    "",
		"qbit.ports.yml":           "services: {}\n",
		"qbit.devices.yml":         "services: {}\n",
		"qbit.devices-hotio.yml":   "",
		"qbit.hostname.yml":        "services: {}\n",
		"qbit.hostname-hotio.yml":  "services: {}\n",
		".env.app.qbit-database":   "",
		".env.app.qbit___postgres": "",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if !HasImageSource("qbit", "hotio") || !HasImageSource("QBIT__4K", "hotio") {
		t.Error("HasImageSource(hotio) = false, want true")
	}
	if HasImageSource("qbit", "lsio") || HasImageSource("qbit", "database") {
		t.Error("HasImageSource found a source with no .yml variant files")
	}
	for _, bad := range []string{"*", "h?tio", "../hotio", "hot-io", "Hotio"} {
		if HasImageSource("qbit", bad) {
			t.Errorf("HasImageSource(%q) = true, want false for a name that isn't lowercase letters and digits", bad)
		}
	}

	for _, tc := range []struct {
		app, suffix, source string
		isArch              bool
		want                string
		skip                bool
		err                 error
	}{
		{"qbit", "*.yml", "", false, "*.yml", false, nil},
		{"qbit", "*.x86_64.yml", "", true, "*.x86_64.yml", false, nil},
		{"qbit", "*.yml", "hotio", false, "*-hotio.yml", false, nil},
		{"QBIT__4K", "*.yml", "hotio", false, "*-hotio.yml", false, nil},
		{"qbit", "*.x86_64.yml", "hotio", true, "*.x86_64-hotio.yml", false, nil},
		{"qbit", "*.aarch64.yml", "hotio", true, "", false, ErrImageNotForArch},
		{"qbit", "*.armv7l.yml", "hotio", true, "", false, ErrImageNotForArch},
		{"qbit", "*.ports.yml", "hotio", false, "*.ports.yml", false, nil},
		{"qbit", "*.hostname.yml", "hotio", false, "*.hostname-hotio.yml", false, nil},
		{"qbit", "*.devices.yml", "hotio", false, "", true, nil},
	} {
		got, skip, err := VariantSuffix(tc.app, tc.suffix, tc.source, tc.isArch)
		if got != tc.want || skip != tc.skip || !errors.Is(err, tc.err) {
			t.Errorf("VariantSuffix(%q, %q, %q, %v) = %q, %v, %v; want %q, %v, %v",
				tc.app, tc.suffix, tc.source, tc.isArch, got, skip, err, tc.want, tc.skip, tc.err)
		}
	}
}
