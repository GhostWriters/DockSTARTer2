package appenv

import "testing"

func TestStripFrontMatter(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"front matter", "---\nstatus: deprecated\n---\n# Airsonic\n\nText\n", "# Airsonic\n\nText\n"},
		{"blank lines after", "---\na: b\n---\n\n\n# Title\n", "# Title\n"},
		{"dots close", "---\na: b\n...\n# Title\n", "# Title\n"},
		{"CRLF", "---\r\na: b\r\n---\r\n# Title\r\n", "# Title\r\n"},
		{"none", "# Title\n\n---\n\nMore\n", "# Title\n\n---\n\nMore\n"},
		{"unclosed", "---\na: b\n# Title\n", "---\na: b\n# Title\n"},
		{"rule later only", "Intro\n---\nx\n---\n", "Intro\n---\nx\n---\n"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		if got := stripFrontMatter(tt.in); got != tt.want {
			t.Errorf("%s: stripFrontMatter(%q) = %q; want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestLinkAppDocs(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"templates repo", "for [Sonarr](../sonarr/README.md).", "for [Sonarr](https://dockstarter.com/apps/sonarr/)."},
		{"documentation site", "Use [Gluetun](gluetun.md):", "Use [Gluetun](https://dockstarter.com/apps/gluetun/):"},
		{"several", "[A](../a1/README.md)/[B](b.md)", "[A](https://dockstarter.com/apps/a1/)/[B](https://dockstarter.com/apps/b/)"},
		{"section", "[SWAG](../swag/README.md#examples)", "[SWAG](https://dockstarter.com/apps/swag/#examples)"},
		{"same page", "[Choosing an Image](#choosing-an-image)", "[Choosing an Image](#choosing-an-image)"},
		{"full address", "[docs](https://example.com/readme.md)", "[docs](https://example.com/readme.md)"},
		{"another file", "[notes](docs/notes.md)", "[notes](docs/notes.md)"},
		{"no link", "edit sonarr.md (../sonarr/README.md)", "edit sonarr.md (../sonarr/README.md)"},
	}
	for _, tt := range tests {
		if got := linkAppDocs(tt.in); got != tt.want {
			t.Errorf("%s: linkAppDocs(%q) = %q; want %q", tt.name, tt.in, got, tt.want)
		}
	}
}
