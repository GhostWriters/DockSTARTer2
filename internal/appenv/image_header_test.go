package appenv

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/constants"
	"DockSTARTer2/internal/paths"
)

// TestImageHeaderLines checks the "### Image:" heading: every image source with
// "*" on the chosen one, instance names filled in, one line without variants,
// and a multi-service app whole or limited to one service.
func TestImageHeaderLines(t *testing.T) {
	origState, origTemplates := paths.StateHomeOverride, paths.TemplatesDirOverride
	paths.StateHomeOverride, paths.TemplatesDirOverride = t.TempDir(), t.TempDir()
	defer func() { paths.StateHomeOverride, paths.TemplatesDirOverride = origState, origTemplates }()

	arch := config.HostArch()
	apps := filepath.Join(paths.GetTemplatesDir(), constants.TemplatesDirName)
	write := func(app, name, content string) {
		dir := filepath.Join(apps, app)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	image := func(app, img string) string {
		return "services:\n  " + app + "<__instance>:\n    image: " + img + ":${" + strings.ToUpper(app) + "<__INSTANCE>__TAG?}\n"
	}
	write("qbit", "qbit."+arch+".yml", image("qbit", "lscr.io/linuxserver/qbit"))
	write("qbit", "qbit."+arch+"-lsio.yml", image("qbit", "lscr.io/linuxserver/qbit"))
	write("qbit", "qbit."+arch+"-hotio.yml", image("qbit", "ghcr.io/hotio/qbit"))
	write("sonarr", "sonarr."+arch+".yml", image("sonarr", "lscr.io/linuxserver/sonarr"))
	write("vonly", "vonly."+arch+"-hotio.yml", image("vonly", "ghcr.io/hotio/vonly"))
	write("immich", "immich."+arch+".yml", "services:\n"+
		"  immich<__instance>:\n    image: ghcr.io/immich-app/immich-server:${IMMICH<__INSTANCE>__TAG?}\n"+
		"  immich<__instance>-postgres:\n    image: ghcr.io/immich-app/postgres:${IMMICH<__INSTANCE>___POSTGRES__TAG?}\n")

	for _, tc := range []struct {
		name, app, source, service string
		want                       []string
	}{
		{"default chosen", "QBIT", "", "", []string{
			"### Image:",
			"###    * Default: lscr.io/linuxserver/qbit:${QBIT__TAG}",
			"###      hotio:   ghcr.io/hotio/qbit:${QBIT__TAG}",
			"###      lsio:    lscr.io/linuxserver/qbit:${QBIT__TAG}",
		}},
		{"hotio chosen, instance", "QBIT__4K", "hotio", "", []string{
			"### Image:",
			"###      Default: lscr.io/linuxserver/qbit:${QBIT__4K__TAG}",
			"###    * hotio:   ghcr.io/hotio/qbit:${QBIT__4K__TAG}",
			"###      lsio:    lscr.io/linuxserver/qbit:${QBIT__4K__TAG}",
		}},
		{"no variants", "SONARR", "", "", []string{
			"### Image: lscr.io/linuxserver/sonarr:${SONARR__TAG}",
		}},
		{"multi-service", "IMMICH", "", "", []string{
			"### Image:",
			"###    immich:          ghcr.io/immich-app/immich-server:${IMMICH__TAG}",
			"###    immich-postgres: ghcr.io/immich-app/postgres:${IMMICH___POSTGRES__TAG}",
		}},
		{"one service", "IMMICH", "", imageHeaderService("IMMICH", ".env.app.*___postgres"), []string{
			"### Image: ghcr.io/immich-app/postgres:${IMMICH___POSTGRES__TAG}",
		}},
		{"only a variant on this arch", "VONLY", "hotio", "", []string{
			"### Image:",
			"###    * hotio: ghcr.io/hotio/vonly:${VONLY__TAG}",
		}},
		{"no arch file", "MISSING", "", "", nil},
	} {
		if got := imageHeaderLines(context.Background(), tc.app, tc.source, tc.service); !slices.Equal(got, tc.want) {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}
