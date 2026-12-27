package dockerlayout

import (
	"testing"

	"github.com/GhostWriters/semstyle"
)

func TestImageURLs(t *testing.T) {
	for _, tt := range []struct{ name, url, tagURL string }{
		{"nginx", "https://hub.docker.com/_/nginx", "https://hub.docker.com/layers/library/nginx/1"},
		{"docker.io/library/nginx", "https://hub.docker.com/_/nginx", "https://hub.docker.com/layers/library/nginx/1"},
		{"plexinc/pms", "https://hub.docker.com/r/plexinc/pms", "https://hub.docker.com/layers/plexinc/pms/1"},
		{"lscr.io/linuxserver/sonarr", "https://docs.linuxserver.io/images/docker-sonarr/", "https://hub.docker.com/layers/linuxserver/sonarr/1"},
		{"ghcr.io/hotio/sonarr", "https://hotio.dev/containers/sonarr", "https://ghcr.io/hotio/sonarr?tag=1"},
		{"hotio/sonarr", "https://hotio.dev/containers/sonarr", ""},
		{"ghcr.io/a/b", "https://ghcr.io/a/b", "https://ghcr.io/a/b?tag=1"},
		{"registry.example.com/a/b", "", ""},
		{"localhost:5000/b", "", ""},
	} {
		if got := imageRefURL(tt.name); got != tt.url {
			t.Errorf("imageRefURL(%q) = %q, want %q", tt.name, got, tt.url)
		}
		if got := ImageTagURL(tt.name, "1"); got != tt.tagURL {
			t.Errorf("ImageTagURL(%q) = %q, want %q", tt.name, got, tt.tagURL)
		}
	}
}

func TestStyleImageRefKeepsText(t *testing.T) {
	for _, ref := range []string{"nginx", "nginx:1", "localhost:5000/a", "localhost:5000/a:1", "a/b:1@sha256:abc", "sha256:abc"} {
		if got := semstyle.ToPlain(StyleImageRef(ref)); got != ref {
			t.Errorf("StyleImageRef(%q) reads %q", ref, got)
		}
	}
}
