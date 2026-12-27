package classic

import (
	"testing"

	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"

	"DockSTARTer2/internal/theme"
)

func TestStripHyperlinks(t *testing.T) {
	const (
		bel = "\x07"
		st  = "\x1b\\"
	)

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no hyperlink, unchanged",
			input: "plain text with no links",
			want:  "plain text with no links",
		},
		{
			name:  "simple hyperlink, BEL terminator",
			input: "\x1b]8;;https://dockstarter.com" + bel + "label" + "\x1b]8;;" + bel,
			want:  "label",
		},
		{
			name:  "simple hyperlink, ST terminator",
			input: "\x1b]8;;https://dockstarter.com" + st + "label" + "\x1b]8;;" + st,
			want:  "label",
		},
		{
			name:  "styled label keeps its SGR codes",
			input: "\x1b]8;;file:///etc/dockstarter/docker-compose.yml" + bel + "\x1b[31mdocker-compose.yml\x1b[0m" + "\x1b]8;;" + bel,
			want:  "\x1b[31mdocker-compose.yml\x1b[0m",
		},
		{
			name:  "surrounding plain text preserved",
			input: "See " + "\x1b]8;;file:///a.yml" + bel + "a.yml" + "\x1b]8;;" + bel + " for details.",
			want:  "See a.yml for details.",
		},
		{
			name: "multiple hyperlinks in one string",
			input: "\x1b]8;;file:///a.yml" + bel + "a.yml" + "\x1b]8;;" + bel +
				" and " +
				"\x1b]8;;file:///b.env" + bel + "b.env" + "\x1b]8;;" + bel,
			want: "a.yml and b.env",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := StripHyperlinks(tt.input)
			if got != tt.want {
				t.Errorf("StripHyperlinks(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestStyleWithFallbackHonorsHardReset(t *testing.T) {
	theme.StylesChanged() // earlier tests may have cached Dialog
	semstyle.RegisterThemeTagRaw("dialog", "black:cyan:")
	fallback := SemanticRawStyle("Dialog")

	t.Run("unset channel inherits fallback", func(t *testing.T) {
		theme.StylesChanged()
		semstyle.RegisterThemeTagRaw("item", "white::")
		got := styleWithFallback("Item", fallback)
		if _, noBG := got.GetBackground().(lipgloss.NoColor); noBG {
			t.Error("expected an unset background to inherit fallback's, got NoColor")
		}
		if got.GetBackground() != fallback.GetBackground() {
			t.Errorf("background = %v, want fallback's %v", got.GetBackground(), fallback.GetBackground())
		}
	})

	t.Run("explicit hard reset stays unset", func(t *testing.T) {
		theme.StylesChanged()
		semstyle.RegisterThemeTagRaw("item", "~:~:")
		got := styleWithFallback("Item", fallback)
		if _, noBG := got.GetBackground().(lipgloss.NoColor); !noBG {
			t.Errorf("expected an explicit ~ background to stay unset, got %v (fallback's own)", got.GetBackground())
		}
		if _, noFG := got.GetForeground().(lipgloss.NoColor); !noFG {
			t.Errorf("expected an explicit ~ foreground to stay unset, got %v (fallback's own)", got.GetForeground())
		}
	})
}

func TestFindHitUnderLinks(t *testing.T) {
	regions := HitRegions{
		{ID: "item-app-select-3", X: 0, Y: 5, Width: 40, Height: 1, ZOrder: 10},
		{ID: LinkHitPrefix + "https://example.com/sonarr", X: 8, Y: 5, Width: 6, Height: 1, ZOrder: 60},
	}
	if got := regions.FindHit(10, 5); got == nil || got.ID != LinkHitPrefix+"https://example.com/sonarr" {
		t.Fatalf("FindHit on the name = %v; want the link", got)
	}
	if got := regions.FindHitUnderLinks(10, 5); got == nil || got.ID != "item-app-select-3" {
		t.Fatalf("FindHitUnderLinks on the name = %v; want the row", got)
	}
	if got := regions.FindHitUnderLinks(50, 5); got != nil {
		t.Fatalf("FindHitUnderLinks off the row = %v; want nil", got)
	}
}
