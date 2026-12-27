package update

import (
	"slices"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"

	"DockSTARTer2/internal/version"
)

func TestChannelVersions(t *testing.T) {
	refs := remoteRefs{tags: map[string]plumbing.Hash{}}
	for _, tag := range []string{
		"v2.20261224.9", "v2.20261224.10", "v2.20261225.0", "archive",
		"v2.20260419.9-Prerelease", "v2.20260419.13-Prerelease",
	} {
		refs.tags[tag] = plumbing.ZeroHash
	}
	tests := []struct {
		channel string
		want    []string
	}{
		{"stable", []string{"v2.20261225.0", "v2.20261224.10", "v2.20261224.9"}},
		{"prerelease", []string{"v2.20260419.13-Prerelease", "v2.20260419.9-Prerelease"}},
		{"gone", nil},
	}
	for _, tt := range tests {
		if got := channelVersions(refs, tt.channel); !slices.Equal(got, tt.want) {
			t.Errorf("channelVersions(%q) = %q, want %q", tt.channel, got, tt.want)
		}
	}
}

func TestVersionLinks(t *testing.T) {
	oldRepo := version.SourceRepo
	t.Cleanup(func() { version.SourceRepo = oldRepo })
	version.SourceRepo = ""

	const official, fork = "https://github.com/GhostWriters/", "https://github.com/someuser/"
	tests := []struct {
		name, got   string
		text, url   string
		withoutLink bool
	}{
		{name: "official version", got: AppVersionLink("v2.1"), text: "v2.1", url: official + "DockSTARTer2/releases/tag/v2.1"},
		{name: "version of a fork", got: AppVersionLinkForRepo("v2.1", "someuser/DockSTARTer2"), text: "someuser@v2.1", url: fork + "DockSTARTer2/releases/tag/v2.1"},
		{name: "stable channel", got: AppBranchLinkForRepo("stable", ""), text: "stable", url: official + "DockSTARTer2/tree/main"},
		{name: "templates release", got: TmplVersionLinkForRepo("v1.2", ""), text: "v1.2", url: official + "DockSTARTer-Templates/releases/tag/v1.2"},
		{name: "templates commit", got: TmplVersionLinkForRepo("main commit abc1234", "someuser/other"), text: "someuser/other@main commit abc1234", url: fork + "other/commit/abc1234"},
		{name: "unknown templates", got: TmplVersionLinkForRepo("Unknown Version", ""), text: "Unknown Version", withoutLink: true},
	}
	for _, tt := range tests {
		if !strings.Contains(tt.got, tt.text) || !strings.Contains(tt.got, tt.url) {
			t.Errorf("%s: got %q, want text %q and link %q", tt.name, tt.got, tt.text, tt.url)
		}
		if tt.withoutLink && strings.Contains(tt.got, "https://") {
			t.Errorf("%s: got %q, want no link", tt.name, tt.got)
		}
	}

	version.SourceRepo = "someuser/DockSTARTer2"
	if got := AppVersionLink("v2.1"); !strings.Contains(got, "someuser@v2.1") {
		t.Errorf("a build of a fork shows %q, want its owner", got)
	}
}

func TestEngineURL(t *testing.T) {
	for ver, tag := range map[string]string{
		"29.10.2":        "docker-v29.10.2",
		"30.0.0":         "docker-v30.0.0",
		"28.5.2":         "v28.5.2",
		"28.2.2+dfsg1":   "v28.2.2",
		"29.1.3-0ubuntu": "docker-v29.1.3",
	} {
		if want, got := "https://github.com/moby/moby/releases/tag/"+tag, engineURL(ver); got != want {
			t.Errorf("engineURL(%q) = %q, want %q", ver, got, want)
		}
	}
}
